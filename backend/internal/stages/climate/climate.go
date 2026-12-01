// Package climate computes temperature, winds, ocean currents and
// precipitation for two half-year seasons: A (northern summer) and B
// (northern winter). Each step feeds the next: insolation → temperature →
// winds → currents → sea-surface temperature anomalies → moisture.
//
// It runs twice in the pipeline: a first pass to drive erosion and a final
// pass on the eroded terrain.
package climate

import (
	"context"
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/world"
)

const (
	moistLevel = 7 // moisture and temperature run here, then upsample

	solarConstant = 1361.0
	earthTilt     = 23.44
	tEquator      = 27.0  // annual mean at star strength 1
	tPole         = -25.0 //
	tropicFlatten = 0.65  // stands in for poleward heat transport flattening the tropics
	lapseRate     = 6.5   // °C per km
	seasonDamp    = 0.70  // heat capacity damps the raw insolation swing
	oceanSwing    = 0.22  // share of that swing the sea surface follows
	coastSwing    = 0.30  // …and land at the coast; 1.0 deep inland
	iceSwing      = 0.60  // …and ice-covered sea
	inlandKm      = 2000.0
	sstFalloffKm  = 600.0

	windRef = 8.0 // m/s that crosses advectCFL cells per iteration
	cfl     = 1.2

	kBase     = 0.04 // rain-out rate per iteration
	kRise     = 0.11 // extra under rising air
	kOro      = 1.5  // extra per m/s of orographic lift
	kEvap     = 0.12 // relaxation toward saturation over open water
	recycling = 0.6  // share of land rain returned to the air (on Earth roughly 60 %)
	mmPerUnit = 985.0
)

// Terrain is what climate needs from upstream, whichever pass it is.
type Terrain struct {
	Level     int
	Elevation []float32
	SeaLevel  float32
	Ocean     []uint8
	Basis     *world.CurrentBasis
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

// seasonMean averages insolation over part of the year; t in [t0, t1] with
// declination tilt·sin(2πt).
func seasonMean(lat, tilt, s0, t0, t1 float64, samples int) float64 {
	sum := 0.0
	for k := 0; k < samples; k++ {
		t := t0 + (t1-t0)*(float64(k)+0.5)/float64(samples)
		sum += Insolation(lat, tilt*math.Sin(2*math.Pi*t), s0)
	}
	return sum / float64(samples)
}

var qEquator, qPole = seasonMean(0, earthTilt*math.Pi/180, solarConstant, 0, 1, 24),
	seasonMean(math.Pi/2, earthTilt*math.Pi/180, solarConstant, 0, 1, 24)

// seaLevelTemp maps insolation to temperature: T = a + b·Q calibrated so an
// Earth-like planet has 27 °C at the equator and −25 °C at the poles, with
// the tropics flattened.
func seaLevelTemp(q float64) float64 {
	x := (q - qPole) / (qEquator - qPole)
	s := math.Pow(math.Abs(x), tropicFlatten)
	if x < 0 {
		s = -s
	}
	return tPole + (tEquator-tPole)*s
}

const latSteps = 360

type zonal struct{ ann, a, b [latSteps + 1]float64 }

func newZonal(tiltDeg, star float64) *zonal {
	z := &zonal{}
	tilt, s0 := tiltDeg*math.Pi/180, solarConstant*star
	for k := 0; k <= latSteps; k++ {
		lat := -math.Pi/2 + math.Pi*float64(k)/latSteps
		z.ann[k] = seaLevelTemp(seasonMean(lat, tilt, s0, 0, 1, 24))
		z.a[k] = seaLevelTemp(seasonMean(lat, tilt, s0, 0, 0.5, 12))
		z.b[k] = seaLevelTemp(seasonMean(lat, tilt, s0, 0.5, 1, 12))
	}
	return z
}

func lookup(t *[latSteps + 1]float64, lat float64) float64 {
	x := (lat/math.Pi + 0.5) * latSteps
	k := int(x)
	if k < 0 {
		return t[0]
	}
	if k >= latSteps {
		return t[latSteps]
	}
	f := x - float64(k)
	return t[k]*(1-f) + t[k+1]*f
}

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

// ---- winds -----------------------------------------------------------------

// belts gives the zonal-mean wind at x degrees from the ITCZ: three cells per
// hemisphere. u is eastward, poleward is positive away from the ITCZ, rise is
// +1 under rising air (ITCZ, 60°) and −1 under sinking air (30°, pole).
func belts(x float64) (u, poleward, rise float64) {
	switch {
	case x < 30:
		t := math.Sin(math.Pi * math.Pow(x/30, 0.75))
		u, poleward = -6.5*t, -3*t
	case x < 60:
		t := math.Sin(math.Pi * (x - 30) / 30)
		u, poleward = 7.5*t, 2*t
	default:
		t := math.Sin(math.Pi * (math.Min(x, 90) - 60) / 30)
		u, poleward = -3.5*t, -1.2*t
	}
	return u, poleward, math.Cos(math.Pi * x / 30)
}

const lonBins = 24

// itczTable gives the thermal equator's latitude (degrees) per longitude bin:
// 0° shifted toward the summer hemisphere by k·δ, with a larger k over land.
func itczTable(g *grid.Grid, land []bool, declDeg float64) [lonBins]float64 {
	var landA, totA [lonBins]float64
	for i, p := range g.Pos {
		lon, lat := geo.LonLat(p)
		if math.Abs(lat) > math.Pi/6 {
			continue
		}
		b := int((lon/(2*math.Pi)+0.5)*lonBins) % lonBins
		totA[b] += float64(g.Area[i])
		if land[i] {
			landA[b] += float64(g.Area[i])
		}
	}
	var frac, tab [lonBins]float64
	for b := range frac {
		if totA[b] > 0 {
			frac[b] = landA[b] / totA[b]
		}
	}
	for pass := 0; pass < 2; pass++ {
		prev := frac
		for b := range frac {
			frac[b] = 0.25*prev[(b+lonBins-1)%lonBins] + 0.5*prev[b] + 0.25*prev[(b+1)%lonBins]
		}
	}
	for b := range tab {
		tab[b] = declDeg * (0.35 + 0.4*frac[b])
	}
	return tab
}

func itczAt(tab *[lonBins]float64, lon float64) float64 {
	x := (lon/(2*math.Pi)+0.5)*lonBins - 0.5
	k := int(math.Floor(x))
	f := x - float64(k)
	a := tab[((k%lonBins)+lonBins)%lonBins]
	b := tab[(((k+1)%lonBins)+lonBins)%lonBins]
	return a*(1-f) + b*f
}

// windField builds one season's surface wind (m/s, tangent vectors) and the
// vertical-motion flag.
func windField(g *grid.Grid, height []float32, land []bool, landSmooth []float32, declDeg, monsoon float64) ([]geo.Vec3, []float32) {
	tab := itczTable(g, land, declDeg)
	wind := make([]geo.Vec3, g.N)
	rise := make([]float32, g.N)
	const metresPerRadian = geo.EarthRadiusKm * 1000
	summer := 1.0
	if declDeg < 0 {
		summer = -1
	}
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			p := g.Pos[i]
			lon, lat := geo.LonLat(p)
			phi := lat * 180 / math.Pi
			ic := itczAt(&tab, lon)
			var x, h float64
			if phi >= ic {
				x, h = 90*(phi-ic)/(90-ic), 1
			} else {
				x, h = 90*(ic-phi)/(90+ic), -1
			}
			u, pw, r := belts(x)
			e, n := geo.East(p), geo.North(p)
			w := e.Scale(u).Add(n.Scale(h * pw))

			// Monsoon: summer land heats up and draws air onshore; in winter
			// the flow reverses. Coriolis turns it to the right in the north.
			if monsoon > 0 && declDeg != 0 {
				m := monsoon * 4 * math.Tanh(phi*summer/12) * math.Exp(-(phi/38)*(phi/38))
				dir := g.Gradient(landSmooth, i).Scale(0.2)
				if l := dir.Len(); l > 1 {
					dir = dir.Scale(1 / l)
				}
				turn := -35 * math.Pi / 180 * math.Max(-1, math.Min(1, phi/10))
				w = w.Add(geo.AxisAngle(p, turn).Rotate(dir).Scale(m))
				r += 0.5 * (m / 4) * float64(landSmooth[i])
			}

			// Terrain: wind running into a steep slope above ~2 km is
			// partly turned along the contour.
			if height[i] > 0 {
				gh := g.Gradient(height, i)
				if slope := gh.Len() / metresPerRadian; slope > 0 {
					up := gh.Scale(1 / gh.Len())
					if into := w.Dot(up); into > 0 {
						a := 0.7 * smoothstep(1500, 3000, float64(height[i])) * smoothstep(0.002, 0.01, slope)
						w = w.Sub(up.Scale(a * into))
					}
				}
			}
			wind[i] = w
			rise[i] = float32(math.Max(-1, math.Min(1.5, r)))
		}
	})
	return wind, rise
}

// ---- the model -------------------------------------------------------------

type model struct {
	g      *grid.Grid // moisture grid
	ocean  []bool
	height []float32 // metres above sea level, 0 over ocean
	lat    []float64
	z      *zonal
	scale  float64 // iteration length relative to the reference grid
}

func (m *model) steady(n int) int { return max(8, int(math.Round(float64(n)/m.scale))) }

// rate converts a per-iteration rate at the reference grid to this grid.
func (m *model) rate(k float64) float32 { return float32(1 - math.Exp(-k*m.scale)) }

// continentality is how far each land cell sits from the ocean measured
// upwind, 0 at the coast to 1 deep inland.
func (m *model) continentality(adv *advector) []float32 {
	g := m.g
	c := make([]float32, g.N)
	next := make([]float32, g.N)
	perRad := float32(geo.EarthRadiusKm / inlandKm)
	for it := m.steady(160); it > 0; it-- {
		adv.apply(next, c, nil)
		par.For(g.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if m.ocean[i] {
					next[i] = 0
					continue
				}
				v := 0.8*next[i] + 0.2*neighbourMean(g, c, i) + adv.disp[i]*perRad
				next[i] = min(1, v)
			}
		})
		c, next = next, c
	}
	return c
}

// carryInland spreads the coastal SST anomaly over land along the wind, with
// a falloff over a few hundred km.
func (m *model) carryInland(adv *advector, anom []float32) []float32 {
	g := m.g
	a := append([]float32(nil), anom...)
	next := make([]float32, g.N)
	perRad := geo.EarthRadiusKm / sstFalloffKm
	for it := m.steady(60); it > 0; it-- {
		adv.apply(next, a, nil)
		par.For(g.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if m.ocean[i] {
					next[i] = anom[i]
				} else {
					next[i] *= float32(math.Exp(-float64(adv.disp[i]) * perRad))
				}
			}
		})
		a, next = next, a
	}
	return a
}

// sstAnomaly advects the latitude baseline along the currents, relaxing back
// toward the baseline. Warm currents run poleward on western ocean edges,
// cold ones equatorward on eastern edges.
func (m *model) sstAnomaly(current []geo.Vec3) []float32 {
	g := m.g
	base := make([]float32, g.N)
	for i := range base {
		base[i] = float32(lookup(&m.z.ann, m.lat[i]))
	}
	land := make([]bool, g.N)
	for i, o := range m.ocean {
		land[i] = !o
	}
	adv := newAdvector(g, current, g.Spacing) // a full-strength current crosses one cell per iteration
	t := append([]float32(nil), base...)
	next := make([]float32, g.N)
	relax := m.rate(0.06)
	for it := m.steady(140); it > 0; it-- {
		adv.apply(next, t, land)
		for i := range next {
			next[i] += relax * (base[i] - next[i])
		}
		t, next = next, t
	}
	for i := range t {
		if land[i] {
			t[i] = 0
		} else {
			t[i] = max(-9, min(9, t[i]-base[i]))
		}
	}
	return t
}

func qSat(t float32) float32 {
	return 4 * float32(math.Exp(0.07*float64(max(-60, min(45, t)))))
}

// precipitation advects humidity along the wind until it is steady.
func (m *model) precipitation(adv *advector, wind []geo.Vec3, rise []float32, tSea, tAir []float32) []float32 {
	g := m.g
	const metresPerRadian = geo.EarthRadiusKm * 1000
	rain := make([]float32, g.N) // rain-out fraction per iteration
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			lift := 0.0
			if m.height[i] > 0 {
				lift = math.Max(0, wind[i].Dot(g.Gradient(m.height, i))/metresPerRadian)
			}
			r := float64(rise[i])
			dry := 1 - 0.85*math.Max(0, -r)
			rain[i] = m.rate(kBase*dry + kRise*math.Max(0, r) + kOro*lift)
		}
	})
	evap := m.rate(kEvap)
	q := make([]float32, g.N)
	next := make([]float32, g.N)
	acc := make([]float32, g.N)
	total := m.steady(170)
	tail := max(1, total/4)
	for it := 0; it < total; it++ {
		adv.apply(next, q, nil)
		keep := it >= total-tail
		par.For(g.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				v := 0.9*next[i] + 0.1*neighbourMean(g, q, i)
				if m.ocean[i] {
					e := evap
					if tSea[i] < -1.8 {
						e *= 0.1 // sea ice seals the surface
					}
					v += e * max(0, qSat(tSea[i])-v)
				}
				p := v * rain[i]
				if sat := qSat(tAir[i]); v-p > sat {
					p = v - sat
				}
				v -= p
				if !m.ocean[i] {
					v += recycling * p
				}
				next[i] = v
				if keep {
					acc[i] += p
				}
			}
		})
		q, next = next, q
	}
	toMM := float32(mmPerUnit / m.scale / float64(tail))
	for i := range acc {
		acc[i] *= toMM
	}
	return acc
}

// Compute runs the whole climate model.
func Compute(ctx context.Context, t Terrain, p pipeline.Params, progress func(float64, string)) (*world.Climate, error) {
	gs := grid.Get(t.Level)
	gm := grid.Get(min(moistLevel, t.Level))
	gc := grid.Get(t.Basis.Level)
	ref := grid.Get(moistLevel)

	landF := make([]float32, gs.N)
	for i, o := range t.Ocean {
		if o == 0 {
			landF[i] = 1
		}
	}
	landM := grid.Restrict(gs, gm, landF)
	elevM := grid.Restrict(gs, gm, t.Elevation)
	m := &model{g: gm, ocean: make([]bool, gm.N), height: make([]float32, gm.N), lat: make([]float64, gm.N),
		z: newZonal(p.AxialTilt, p.StarStrength), scale: gm.Spacing / ref.Spacing}
	land := make([]bool, gm.N)
	for i := range land {
		land[i] = landM[i] > 0.5
		m.ocean[i] = !land[i]
		if land[i] {
			m.height[i] = max(0, elevM[i]-t.SeaLevel)
		}
		_, m.lat[i] = geo.LonLat(gm.Pos[i])
	}
	// Land-ness smoothed over roughly 600 km, for the monsoon.
	coarse := grid.Get(min(5, gm.Level))
	ls := grid.Restrict(gm, coarse, landM)
	tmp := make([]float32, coarse.N)
	for pass := 0; pass < 6; pass++ {
		for i := range tmp {
			tmp[i] = 0.5*ls[i] + 0.5*neighbourMean(coarse, ls, i)
		}
		ls, tmp = tmp, ls
	}
	landSmooth := grid.Prolong(coarse, gm, ls)

	// Winds for both seasons. The season's declination is the half-year mean.
	decl := p.AxialTilt * 2 / math.Pi
	windA, riseA := windField(gm, m.height, land, landSmooth, decl, p.Monsoon)
	windB, riseB := windField(gm, m.height, land, landSmooth, -decl, p.Monsoon)
	progress(0.1, "winds")
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Ocean currents from the annual-mean wind stress.
	mean := make([]geo.Vec3, gm.N)
	for i := range mean {
		mean[i] = windA[i].Add(windB[i]).Scale(0.5)
	}
	tau := toComps(mean).resample(gm, gc).vecs(gc)
	curC := toComps(solveCurrents(t.Basis, tau))
	curM := curC.resample(gc, gm).vecs(gm)
	for i := range curM {
		if !m.ocean[i] {
			curM[i] = geo.Vec3{}
		}
	}
	anom := m.sstAnomaly(curM)
	progress(0.3, "currents")
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	step := cfl * gm.Spacing / windRef
	type season struct {
		wind   []geo.Vec3
		rise   []float32
		table  *[latSteps + 1]float64
		tSea   []float32 // sea-level temperature
		precip []float32
	}
	seasons := []*season{{wind: windA, rise: riseA, table: &m.z.a}, {wind: windB, rise: riseB, table: &m.z.b}}
	for k, s := range seasons {
		adv := newAdvector(gm, s.wind, step)
		cont := m.continentality(adv)
		carried := m.carryInland(adv, anom)
		ts := make([]float32, gm.N)
		for i := range ts {
			ann := lookup(&m.z.ann, m.lat[i])
			swing := lookup(s.table, m.lat[i]) - ann
			// Frozen seas stop moderating the seasons, so the swing grows
			// where the annual mean is far below freezing.
			frozen := smoothstep(0, 15, -ann)
			f := oceanSwing + (iceSwing-oceanSwing)*frozen
			if !m.ocean[i] {
				coast := math.Max(coastSwing, f)
				f = coast + (1-coast)*smoothstep(0, 1, float64(cont[i]))
			}
			ts[i] = float32(ann + seasonDamp*f*swing + float64(carried[i]))
		}
		// Heat transport: a few smoothing passes.
		buf := make([]float32, gm.N)
		for pass := 0; pass < 3; pass++ {
			par.For(gm.N, func(lo, hi int) {
				for i := lo; i < hi; i++ {
					buf[i] = 0.5*ts[i] + 0.5*neighbourMean(gm, ts, i)
				}
			})
			ts, buf = buf, ts
		}
		air := make([]float32, gm.N)
		for i := range air {
			air[i] = ts[i] - lapseRate*m.height[i]/1000
		}
		s.tSea = ts
		s.precip = m.precipitation(adv, s.wind, s.rise, ts, air)
		progress(0.3+0.3*float64(k+1), "moisture")
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	// Upsample to the surface grid; the lapse rate uses the fine terrain.
	out := &world.Climate{Level: gs.Level}
	fine := func(s *season) ([]float32, []float32, [2][]float32) {
		temp := grid.Prolong(gm, gs, s.tSea)
		par.For(gs.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if t.Ocean[i] == 0 {
					temp[i] -= lapseRate * max(0, t.Elevation[i]-t.SeaLevel) / 1000
				}
			}
		})
		return temp, grid.Prolong(gm, gs, s.precip), toComps(s.wind).resample(gm, gs).eastNorth(gs)
	}
	out.TempA, out.PrecipA, out.WindA = fine(seasons[0])
	out.TempB, out.PrecipB, out.WindB = fine(seasons[1])
	out.Current = curC.resample(gc, gs).eastNorth(gs)
	for i, o := range t.Ocean {
		if o == 0 {
			out.Current[0][i], out.Current[1][i] = 0, 0
		}
	}

	var sumT, sumP, sumLandP, area, landArea float64
	for i := 0; i < gs.N; i++ {
		a := float64(gs.Area[i])
		pr := float64(out.PrecipA[i] + out.PrecipB[i])
		sumT += 0.5 * float64(out.TempA[i]+out.TempB[i]) * a
		sumP += pr * a
		area += a
		if t.Ocean[i] == 0 {
			sumLandP += pr * a
			landArea += a
		}
	}
	out.Stats = world.ClimateStats{MeanTemp: sumT / area, MeanPrecip: sumP / area, Landmasses: t.Basis.K}
	if landArea > 0 {
		out.Stats.MeanLandPrecip = sumLandP / landArea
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
func (Stage) Version() int { return 1 }
func (s Stage) Deps() []string {
	if s.First {
		return []string{"surface", "sealevel"}
	}
	return []string{"erosion"}
}
func (Stage) ParamKeys() []string { return []string{"axialTilt", "starStrength", "monsoon"} }

func (s Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	var t Terrain
	if s.First {
		sf := in.Get("surface").(*world.Surface)
		sl := in.Get("sealevel").(*world.SeaLevel)
		t = Terrain{Level: sf.Level, Elevation: sf.Elevation, SeaLevel: sl.SeaLevel, Ocean: sl.Ocean, Basis: sl.Basis}
	} else {
		er := in.Get("erosion").(*world.Erosion)
		t = Terrain{Level: er.Level, Elevation: er.Elevation, SeaLevel: er.SeaLevel, Ocean: er.Ocean, Basis: er.Basis}
	}
	return Compute(ctx, t, p, progress)
}
