// Package climate computes temperature, winds, ocean currents, precipitation
// and ice sheets for two half-year seasons: A (the half that is warm in the
// north) and B (the half that is cold there). Each step feeds the next:
// sunlight → energy balance → pressure and winds → currents and upwelling →
// sea-surface anomalies → energy balance again → moisture → ice.
//
// It runs twice in the pipeline: a first pass to drive erosion, on a coarser
// grid, and a final pass on the eroded terrain. The final pass also stores the
// temperature and the rain of each of the twelve months.
package climate

import (
	"context"
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/hydro"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/world"
)

const (
	moistLevel = 7 // moisture and temperature run here, then upsample
	draftLevel = 6 // … or here, for the pass before erosion

	solarConstant = 1361.0
	lapseRate     = 6.5   // °C per km
	sstFalloffKm  = 600.0 // how far inland the wind carries a warm or cold coast
	aridHeat      = 5.0   // °C a bone-dry summer is hotter than a wet one: no water to evaporate

	windRef = 8.0 // m/s that crosses cfl cells per iteration
	cfl     = 1.2

	// The planet the constants of this package were fitted to.
	earthRadiusKm = geo.EarthRadiusKm
	earthDay      = 24.0 // hours
)

// planet is what the settings say about the planet itself.
type planet struct {
	radiusKm  float64
	metres    float64 // per radian
	size      float64 // radius ÷ Earth's
	coriolis2 float64 // 2Ω, 1/s
	cells     int     // wind cells per hemisphere
	spread    float64 // heat spread by the atmosphere, relative to Earth's
}

func newPlanet(p pipeline.Params) planet {
	day := p.DayLength
	if day <= 0 {
		day = earthDay
	}
	r := p.RadiusKm()
	return planet{
		radiusKm:  r,
		metres:    r * 1000,
		size:      r / earthRadiusKm,
		coriolis2: coriolis2 * (earthDay / day),
		cells:     windCells(day, r),
		spread:    heatSpread(day, r),
	}
}

// heatSpread is how freely the atmosphere evens out heat, relative to Earth:
// a slow planet evens it out, a fast or a large one keeps cold poles.
func heatSpread(dayHours, radiusKm float64) float64 {
	k := earthRadiusKm / radiusKm
	return math.Max(0.4, math.Min(2.5, math.Sqrt(dayHours/earthDay)*k*k))
}

// Terrain is what climate needs from upstream, whichever pass it is.
type Terrain struct {
	Level     int
	Elevation []float32
	SeaLevel  float32
	Ocean     []uint8
	Basis     *world.CurrentBasis
	// Draft runs the moisture and temperature one grid level coarser. That
	// is several times quicker and enough for the first pass, which only
	// tells erosion where the rain falls and where the ice lay.
	Draft bool
}

// Insolation is the daily-mean top-of-atmosphere flux at a latitude and
// solar declination (radians), W/m². cos h0 is clamped to cover polar day
// and polar night.
func Insolation(lat, decl, s0 float64) float64 {
	const lim = math.Pi/2 - 1e-6
	lat = math.Max(-lim, math.Min(lim, lat))
	x := -math.Tan(lat) * math.Tan(decl)
	x = math.Max(-1, math.Min(1, x))
	h0 := math.Acos(x)
	q := s0 / math.Pi * (h0*math.Sin(lat)*math.Sin(decl) + math.Cos(lat)*math.Cos(decl)*math.Sin(h0))
	return math.Max(0, q)
}

const latSteps = 360

func smoothstep(a, b, x float64) float64 {
	t := (x - a) / (b - a)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// ---- vector helpers ---------------------------------------------------------

type comps [3][]float32

func toComps(v []geo.Vec3) comps {
	var c comps
	for k := range c {
		c[k] = make([]float32, len(v))
	}
	for i, p := range v {
		c[0][i], c[1][i], c[2][i] = float32(p.X), float32(p.Y), float32(p.Z)
	}
	return c
}

func (c comps) vecs(g *grid.Grid) []geo.Vec3 {
	v := make([]geo.Vec3, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			v[i] = geo.Tangent(g.Pos[i], geo.Vec3{X: float64(c[0][i]), Y: float64(c[1][i]), Z: float64(c[2][i])})
		}
	})
	return v
}

func (c comps) resample(from, to *grid.Grid) comps {
	var out comps
	for k := range c {
		if to.Level >= from.Level {
			out[k] = grid.Prolong(from, to, c[k])
		} else {
			out[k] = grid.Restrict(from, to, c[k])
		}
	}
	return out
}

// eastNorth projects a 3-component field onto the local east/north frame.
func (c comps) eastNorth(g *grid.Grid) [2][]float32 {
	out := [2][]float32{make([]float32, g.N), make([]float32, g.N)}
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			p := g.Pos[i]
			v := geo.Vec3{X: float64(c[0][i]), Y: float64(c[1][i]), Z: float64(c[2][i])}
			out[0][i] = float32(v.Dot(geo.East(p)))
			out[1][i] = float32(v.Dot(geo.North(p)))
		}
	})
	return out
}

func neighbourMean(g *grid.Grid, f []float32, i int) float32 {
	nb := g.Neighbors(i)
	s := float32(0)
	for _, j := range nb {
		s += f[j]
	}
	return s / float32(len(nb))
}

// ---- semi-Lagrangian advection ---------------------------------------------

// advector stores, per cell, where the air (or water) arriving there came
// from one iteration ago: an enclosing triangle and barycentric weights.
type advector struct {
	v    [][3]int32
	w    [][3]float32
	disp []float32 // distance travelled, radians
}

// newAdvector traces every cell upstream along vel. step is radians of
// travel per unit of velocity.
func newAdvector(g *grid.Grid, vel []geo.Vec3, step float64) *advector {
	a := &advector{v: make([][3]int32, g.N), w: make([][3]float32, g.N), disp: make([]float32, g.N)}
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			d := vel[i].Scale(step)
			t, wt := g.Locate(g.Pos[i].Sub(d).Norm())
			a.v[i] = g.Tris[t]
			a.w[i] = [3]float32{float32(wt[0]), float32(wt[1]), float32(wt[2])}
			a.disp[i] = float32(d.Len())
		}
	})
	return a
}

// apply interpolates src at each cell's upstream point. Cells where skip is
// set are not sampled: an upstream vertex that is skipped contributes the
// cell's own value instead (so ocean water never mixes with land values).
func (a *advector) apply(dst, src []float32, skip []bool) {
	par.For(len(dst), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			v, w := a.v[i], a.w[i]
			s := float32(0)
			for k := 0; k < 3; k++ {
				val := src[v[k]]
				if skip != nil && skip[v[k]] {
					val = src[i]
				}
				s += w[k] * val
			}
			dst[i] = s
		}
	})
}

// ---- the model -------------------------------------------------------------

type model struct {
	g      *grid.Grid // moisture grid
	ocean  []bool
	height []float32 // metres above sea level, 0 over ocean
	lat    []float64
	// scale is the iteration length relative to the reference grid on an
	// Earth-size planet: an iteration is the time to cross a cell, and a cell
	// of a larger planet is wider.
	scale float64
	pl    planet
}

func (m *model) steady(n int) int { return max(8, int(math.Round(float64(n)/m.scale))) }

// rate converts a per-iteration rate at the reference grid to this grid.
func (m *model) rate(k float64) float32 { return float32(1 - math.Exp(-k*m.scale)) }

// Compute runs the whole climate model.
func Compute(ctx context.Context, t Terrain, p pipeline.Params, progress func(float64, string)) (*world.Climate, error) {
	gs := grid.Get(t.Level)
	gm := grid.Get(min(moistLevel, t.Level))
	if t.Draft && gm.Level > draftLevel {
		gm = grid.Get(draftLevel)
	}
	gc := grid.Get(t.Basis.Level)
	ref := grid.Get(moistLevel)
	pl := newPlanet(p)

	landF := make([]float32, gs.N)
	for i, o := range t.Ocean {
		if o == 0 {
			landF[i] = 1
		}
	}
	landM := grid.Restrict(gs, gm, landF)
	elevM := grid.Restrict(gs, gm, t.Elevation)
	m := &model{g: gm, ocean: make([]bool, gm.N), height: make([]float32, gm.N), lat: make([]float64, gm.N),
		scale: gm.Spacing / ref.Spacing * pl.size, pl: pl}
	land := make([]bool, gm.N)
	for i := range land {
		land[i] = landM[i] > 0.5
		m.ocean[i] = !land[i]
		landM[i] = 0
		if land[i] {
			landM[i] = 1
			m.height[i] = max(0, elevM[i]-t.SeaLevel)
		}
		_, m.lat[i] = geo.LonLat(gm.Pos[i])
	}

	// A first energy balance, without winds or currents, gives the land–sea
	// contrast the pressure field needs.
	in := ebmInput{level: gm.Level, land: landM, height: m.height, sun: newSunTable(p.AxialTilt, p.StarStrength, OrbitOf(p)),
		radiusKm: pl.radiusKm, spread: pl.spread}
	first := solveEBM(in)
	base := make([]float32, gm.N)
	tempA, tempB := make([]float32, gm.N), make([]float32, gm.N)
	for i := range base {
		a, b := first.seasons(i)
		base[i], tempA[i], tempB[i] = float32(first.annual(i)), float32(a), float32(b)
	}
	progress(0.1, "energy balance")
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Winds for both seasons. The season's declination is the half-year mean.
	decl := p.AxialTilt * 2 / math.Pi
	circA := windField(gm, pl, m.height, land, tempA, decl, p.Monsoon)
	circB := windField(gm, pl, m.height, land, tempB, -decl, p.Monsoon)
	progress(0.18, "winds")
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Ocean currents and upwelling from the annual-mean wind stress.
	stress := make([]geo.Vec3, gm.N)
	east := make([]float32, gm.N)
	for i := range stress {
		a, b := circA.wind[i], circB.wind[i]
		stress[i] = windStress(a).Add(windStress(b)).Scale(0.5)
		east[i] = float32(0.5 * a.Add(b).Dot(geo.East(gm.Pos[i])))
	}
	tau := toComps(stress).resample(gm, gc).vecs(gc)
	curC := solveCurrents(t.Basis, tau)
	curM := toComps(curC).resample(gc, gm).vecs(gm)
	for i := range curM {
		if !m.ocean[i] {
			curM[i] = geo.Vec3{}
		}
	}
	anom := m.sstAnomaly(curM, upwelling(gm, pl, m.ocean, stress), base)
	progress(0.3, "currents")
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// The energy balance again, now with the wind carrying heat east and
	// west and with the currents deciding where the sea freezes.
	in.wind, in.anom = east, anom
	bal := solveEBM(in)
	// How far the warmest and the coldest month stand out from their
	// half-year's mean. Everything below shifts a whole half-year, so the
	// months keep this distance from it.
	overWarm, underCold := make([]float32, gm.N), make([]float32, gm.N)
	for i := range overWarm {
		a, b := bal.seasons(i)
		warm, cold := bal.extremes(i)
		overWarm[i] = float32(max(0, warm-max(a, b)))
		underCold[i] = float32(max(0, min(a, b)-cold))
	}
	progress(0.4, "energy balance")
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	step := cfl * gm.Spacing / windRef
	type season struct {
		circ   circulation
		tSea   []float32 // sea-level temperature
		precip []float32
	}
	seasons := []*season{{circ: circA}, {circ: circB}}
	share := 0.25 // of the progress bar, per moisture run
	if !t.Draft {
		share = 0.5 / 3
	}
	for k, s := range seasons {
		carried := m.carryInland(newAdvector(gm, s.circ.wind, step), anom)
		ts := make([]float32, gm.N)
		air := make([]float32, gm.N)
		for i := range ts {
			a, b := bal.seasons(i)
			if k == 1 {
				a = b
			}
			ts[i] = float32(a) + carried[i]
			air[i] = ts[i] - lapseRate*m.height[i]/1000
		}
		moist, gather := m.moistWind(s.circ, step)
		s.precip = m.precipitation(newAdvector(gm, moist, step), gather, s.circ, anom, ts, air)
		// Dry ground cannot cool itself by evaporation, so a rainless warm
		// season runs hotter than the energy balance alone gives.
		for i := range ts {
			if m.ocean[i] {
				continue
			}
			need := 0.5 * hydro.PET(float64(air[i]))
			dry := 1 - math.Min(1, float64(s.precip[i])/need)
			ts[i] += float32(aridHeat * dry * smoothstep(8, 22, float64(air[i])))
		}
		s.tSea = ts
		progress(0.4+share*float64(k+1), "moisture")
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	// The final pass also stores the twelve months. Their rain needs a third
	// state, the one between the two seasons: the sun over the equator and the
	// year's mean temperature.
	var equinox *season
	if !t.Draft {
		circ := windField(gm, pl, m.height, land, base, 0, p.Monsoon)
		carried := m.carryInland(newAdvector(gm, circ.wind, step), anom)
		ts := make([]float32, gm.N)
		air := make([]float32, gm.N)
		for i := range ts {
			ts[i] = float32(bal.annual(i)) + carried[i]
			air[i] = ts[i] - lapseRate*m.height[i]/1000
		}
		moist, gather := m.moistWind(circ, step)
		equinox = &season{circ: circ, tSea: ts,
			precip: m.precipitation(newAdvector(gm, moist, step), gather, circ, anom, ts, air)}
		progress(0.4+share*3, "moisture")
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	// Upsample to the surface grid; the lapse rate uses the fine terrain.
	out := &world.Climate{Level: gs.Level}
	ground := make([]float32, gs.N) // m above sea level, 0 over water
	par.For(gs.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if t.Ocean[i] == 0 {
				ground[i] = max(0, t.Elevation[i]-t.SeaLevel)
			}
		}
	})
	fine := func(s *season) ([]float32, []float32, [2][]float32) {
		temp := grid.Prolong(gm, gs, s.tSea)
		par.For(gs.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				temp[i] -= lapseRate * ground[i] / 1000
			}
		})
		wind := toComps(s.circ.wind).resample(gm, gs)
		rain := grid.Prolong(gm, gs, s.precip)
		sharpenRain(gm, gs, pl.radiusKm, rain, wind, ground)
		return temp, rain, wind.eastNorth(gs)
	}
	out.TempA, out.PrecipA, out.WindA = fine(seasons[0])
	out.TempB, out.PrecipB, out.WindB = fine(seasons[1])
	out.TempWarm, out.TempCold = grid.Prolong(gm, gs, overWarm), grid.Prolong(gm, gs, underCold)
	par.For(gs.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			out.TempWarm[i] += max(out.TempA[i], out.TempB[i])
			out.TempCold[i] = min(out.TempA[i], out.TempB[i]) - out.TempCold[i]
		}
	})
	if equinox != nil {
		// The equinox rain is sharpened like the seasons', so that the months
		// follow the same relief as the half-years they add up to.
		rain := grid.Prolong(gm, gs, equinox.precip)
		sharpenRain(gm, gs, pl.radiusKm, rain, toComps(equinox.circ.wind).resample(gm, gs), ground)
		out.PrecipMonth = monthlyRain(out.PrecipA, out.PrecipB, rain)
		seaMonths := monthlySea(bal, seasons[0].tSea, seasons[1].tSea)
		out.TempMonth = monthlyTemp(gm, gs, seaMonths, ground)
		if p.MonthlyRain != 0 {
			// Each month on its own: its sun, its temperatures, its winds and
			// the rain they bring. The smooth curve above only says how wet a
			// month is from the two half-years; here a monsoon breaks in the
			// month its winds turn.
			runs := make([][]float32, months)
			for mo := range runs {
				ts := seaMonths[mo]
				circ := windField(gm, pl, m.height, land, ts, decl*yearWave[mo], p.Monsoon)
				air := make([]float32, gm.N)
				for i := range air {
					air[i] = ts[i] - lapseRate*m.height[i]/1000
				}
				moist, gather := m.moistWind(circ, step)
				run := grid.Prolong(gm, gs, m.precipitation(newAdvector(gm, moist, step), gather, circ, anom, ts, air))
				sharpenRain(gm, gs, pl.radiusKm, run, toComps(circ.wind).resample(gm, gs), ground)
				runs[mo] = run
				progress(0.9+0.08*float64(mo+1)/months, "the rain of each month")
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			modelledRain(out.PrecipMonth, runs, out.PrecipA, out.PrecipB)
		}
	}
	out.Ice = iceSheets(gs, pl.radiusKm, t.Ocean, out)
	if out.TempMonth != nil {
		iceMonths(out)
	}
	// The daily swing is read off what is already worked out, and draws on
	// no chance: the stage keeps its version, and with it every world its
	// seed made before.
	out.Swing = dailySwing(gs, pl.radiusKm, t, out)
	// The drawn current tops out at 1; the heat transport above used the full range.
	for i, v := range curC {
		if s := v.Len(); s > 1 {
			curC[i] = v.Scale(1 / s)
		}
	}
	out.Current = toComps(curC).resample(gc, gs).eastNorth(gs)
	for i, o := range t.Ocean {
		if o == 0 {
			out.Current[0][i], out.Current[1][i] = 0, 0
		}
	}

	var sumT, sumP, sumLandP, area, landArea, iceArea float64
	for i := 0; i < gs.N; i++ {
		a := float64(gs.Area[i])
		pr := float64(out.PrecipA[i] + out.PrecipB[i])
		sumT += 0.5 * float64(out.TempA[i]+out.TempB[i]) * a
		sumP += pr * a
		area += a
		if t.Ocean[i] == 0 {
			sumLandP += pr * a
			landArea += a
			if out.Ice[i] > 0 {
				iceArea += a
			}
		}
	}
	out.Stats = world.ClimateStats{MeanTemp: sumT / area, MeanPrecip: sumP / area, Landmasses: t.Basis.K}
	if landArea > 0 {
		out.Stats.MeanLandPrecip = sumLandP / landArea
		out.Stats.IcePct = 100 * iceArea / landArea
	}
	progress(1, "done")
	return out, nil
}

// Stage is the climate stage. First selects the pre-erosion pass.
type Stage struct{ First bool }

func (s Stage) Name() string {
	if s.First {
		return "climate1"
	}
	return "climate"
}
func (s Stage) Version() int {
	if s.First {
		return 3
	}
	return 4 // the final pass stores the months
}
func (s Stage) Deps() []string {
	if s.First {
		return []string{"surface", "sealevel"}
	}
	return []string{"erosion"}
}
func (s Stage) ParamKeys() []string {
	keys := []string{"planetRadius", "dayLength", "axialTilt", "starStrength", "monsoon", "eccentricity", "perihelion"}
	if !s.First {
		// Only the final pass stores the months.
		keys = append(keys, "monthlyRain")
	}
	return keys
}

func (s Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	var t Terrain
	if s.First {
		sf := in.Get("surface").(*world.Surface)
		sl := in.Get("sealevel").(*world.SeaLevel)
		t = Terrain{Level: sf.Level, Elevation: sf.Elevation, SeaLevel: sl.SeaLevel, Ocean: sl.Ocean, Basis: sl.Basis, Draft: true}
	} else {
		er := in.Get("erosion").(*world.Erosion)
		t = Terrain{Level: er.Level, Elevation: er.Elevation, SeaLevel: er.SeaLevel, Ocean: er.Ocean, Basis: er.Basis}
	}
	return Compute(ctx, t, p, progress)
}
