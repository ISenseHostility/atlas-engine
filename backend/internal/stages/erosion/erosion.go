// Package erosion is stage 7: rivers, glaciers and scree reshape the surface
// grid, driven by the first-pass climate.
//
// Rivers cut by stream power, faster through soft rock than hard. What they
// cut travels downstream: small streams drop their load quickly, big rivers
// carry it far, and whatever reaches the coast builds a delta. The crust
// floats back up where a region loses rock, so the valleys deepen while the
// range between them stays high. Where the land
// was under ice in the last cold spell, glaciers scour the main valleys and
// cut them below sea level, which leaves fjords and lake basins behind.
package erosion

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/hydro"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/rng"
	"planet/internal/stages/climate"
	"planet/internal/stages/sealevel"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string   { return "erosion" }
func (Stage) Version() int   { return 6 }
func (Stage) Deps() []string { return []string{"drift", "surface", "sealevel", "climate1"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "erosionIterations", "erodibility", "erosionM", "talusAngle", "seaLevelShift",
		"iceSeaLevel", "lakeEvaporation", "holdSeaLevel"}
}

const (
	floodEps   = 1e-3  // m
	flatCells  = 12.0  // cells across the widest corridors water winds along on a flat
	baseK      = 0.005 // F per iteration for one cell of drainage at K = 1
	siltRate   = 0.04  // share of a pit's depth filled per iteration
	minGrade   = 0.1   // m/km: rivers keep at least this fall, so lowlands still slope to the sea
	shallowPit = 15.0  // m; pits shallower than this are filled at the end
	pitDepth   = 0.5   // m of standing water that counts as a pit (above the epsilon ramp)

	// Sediment. A river drops a share of its load in every cell it crosses:
	// settle ÷ its drainage, counted in cells at 1000 mm of runoff. A stream
	// draining a few cells drops most of it at once; a river draining a few
	// hundred carries it to the sea.
	settle     = 2.0
	deltaShare = 0.35 // of the load reaching the coast; the rest is lost to deep water
	deltaTop   = 1.0  // m below sea level a delta builds up to, at least
	deltaReach = 3    // cells a delta can advance per iteration

	// Glaciers. The last cold spell had summers iceAge °C colder than now and
	// its ice reached that much further. Under the ice a valley is scoured
	// harder the more ice drains through it, while ground with little ice
	// moving over it is protected.
	iceAge       = 6.0   // °C
	iceAgeFade   = 3.0   // °C over which the old ice margin fades out
	glacierScour = 5.0   // extra cutting in a trunk valley, × the river rate
	glacierGuard = 0.5   // share of the river rate lost under slow ice
	trunkFrom    = 0.15  // drainage where a valley starts to count as a trunk
	trunkFull    = 2.5   // … and fully does
	fjordDepth   = 500.0 // m below sea level a trunk glacier can cut
)

func smoothstep(a, b, x float64) float64 {
	t := math.Max(0, math.Min(1, (x-a)/(b-a)))
	return t * t * (3 - 2*t)
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	sf := in.Get("surface").(*world.Surface)
	sl := in.Get("sealevel").(*world.SeaLevel)
	cl := in.Get("climate1").(*world.Climate)
	dr := in.Get("drift").(*world.Drift)
	g := grid.Get(sf.Level)
	n := g.N
	ocean := sl.Ocean
	sea := float64(sl.SeaLevel)

	radiusKm := p.RadiusKm()

	if p.ErosionIterations == 0 {
		out := &world.Erosion{Level: sf.Level, Elevation: append([]float32(nil), sf.Elevation...),
			SeaLevel: sl.SeaLevel, Ocean: append([]uint8(nil), ocean...), LandFrac: sl.LandFrac, Basis: sl.Basis,
			RadiusKm: radiusKm}
		if shiftSea(g, out, p.SeaLevelShift-iceDrop(g, out, cl, p)) {
			out.Basis = climate.BuildBasis(sf.Level, out.Ocean)
		}
		return out, nil
	}

	r2 := radiusKm * radiusKm
	rock := rockErodibility(g, dr, p.MasterSeed())
	h := make([]float64, n)
	weight := make([]float64, n)  // runoff-weighted cell area, km² at 1000 mm/yr
	glacial := make([]float64, n) // 0…1: how firmly the cell was under ice
	// The water balance of the last cold spell, in the unit of weight: the
	// runoff then, and what a lake surface lost.
	coldRunoff := make([]float64, n)
	coldEvap := make([]float64, n)
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			h[i] = float64(sf.Elevation[i])
			pr := float64(cl.PrecipA[i] + cl.PrecipB[i])
			t := 0.5 * float64(cl.TempA[i]+cl.TempB[i])
			weight[i] = hydro.Runoff(pr, t) / 1000 * float64(g.Area[i]) * r2
			if ocean[i] != 0 {
				continue
			}
			coldRunoff[i] = hydro.Runoff(pr, t-iceAge) / 1000 * float64(g.Area[i]) * r2
			coldEvap[i] = hydro.LakeEvaporation(pr, t-iceAge, p.LakeEvaporation) / 1000 * float64(g.Area[i]) * r2
			if cl.Ice != nil && cl.Ice[i] > 0 {
				glacial[i] = 1
			} else {
				above := float64(max(cl.TempA[i], cl.TempB[i])) - climate.SnowLine(pr)
				glacial[i] = math.Max(0, math.Min(1, (iceAge-above)/iceAgeFade))
			}
		}
	})
	// One cell is the reference drainage unit, so K means the same at every
	// grid level.
	refArea := 4 * math.Pi * r2 / float64(n)
	talus := math.Tan(p.TalusAngle * math.Pi / 180)
	area := make([]float64, n)
	delta := make([]float64, n)
	cut := make([]float64, n)   // m each cell lost to its river or glacier this iteration
	load := make([]float64, n)  // sediment arriving from upstream, m × cell area
	room := make([]float64, n)  // highest a cell can be filled without damming what drains into it
	was := make([]float64, n)   // the surface as the iteration found it
	lenKm := make([]float64, n) // distance to the receiver
	steps := hydro.FlatSteps(g, FlatSeed(p), flatCells)
	flooder := hydro.NewFlooder(g, ocean, steps)
	fillOpenBasins(g, h, ocean, steps, coldRunoff, coldEvap)
	// Nothing is cut below the sea, or below the floor of a basin that
	// already lies under sea level without the ocean reaching it.
	floor := make([]float64, n)
	for i := range floor {
		floor[i] = min(sea-glacial[i]*fjordDepth, h[i])
	}

	// settleAt builds a delta: the load fills the river-mouth cell to just
	// under the surface and what is left over moves on to the shallowest
	// water next to it. No two cells fill to quite the same depth (between
	// one and two deltaTop), so the re-fitted sea level never has to choose
	// between a whole delta plain being land or sea.
	top := func(c int32) float64 {
		_, frac := math.Modf(float64(c) * 0.6180339887498949)
		return sea - deltaTop*(1+frac)
	}
	settleAt := func(c int32, vol float64) {
		for hop := 0; hop < deltaReach && vol > 0; hop++ {
			a := float64(g.Area[c])
			if d := min(top(c)-h[c], vol/a); d > 0 {
				h[c] += d
				vol -= d * a
			}
			next := int32(-1)
			for _, j := range g.Neighbors(int(c)) {
				if ocean[j] != 0 && h[j] < top(j) && (next < 0 || h[j] > h[next]) {
					next = j
				}
			}
			if next < 0 {
				return
			}
			c = next
		}
	}

	for it := 0; it < p.ErosionIterations; it++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		copy(was, h)
		// 1–3. Remove pits, find receivers, order cells from outlets upstream.
		fl := flooder.Flood(h, floodEps)
		rec := hydro.Receivers(g, fl, ocean)
		par.For(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if r := rec[i]; r >= 0 {
					lenKm[i] = geo.Dist(g.Pos[i], g.Pos[r]) * radiusKm
				}
			}
		})
		// 4. Drainage: runoff accumulated downstream.
		copy(area, weight)
		for k := len(fl.Order) - 1; k >= 0; k-- {
			i := fl.Order[k]
			if r := rec[i]; r >= 0 && ocean[r] == 0 {
				area[r] += area[i]
			}
		}
		// 5. Implicit stream power, walking from the outlets: stable for any step.
		clear(cut)
		for _, i := range fl.Order {
			r := rec[i]
			if r < 0 {
				continue
			}
			gl := glacial[i]
			// A glacier keeps cutting a trough the sea will flood: only a
			// basin above sea level counts as a pit.
			if fl.Filled[i]-h[i] > pitDepth && (gl == 0 || fl.Filled[i] > sea) {
				// Under water in a pit: it silts up instead of incising. A
				// basin a glacier dug is left alone and becomes a lake.
				if gl < 0.5 {
					h[i] += siltRate * (fl.Filled[i] - h[i])
				}
				continue
			}
			drain := area[i] / refArea
			lenKm := lenKm[i]
			f := baseK * p.Erodibility * rock[i] * math.Pow(drain, p.ErosionM) * math.Sqrt(refArea) / lenKm
			low := sea // the lowest this cell may be cut
			if gl > 0 {
				trunk := smoothstep(trunkFrom, trunkFull, drain)
				f *= 1 + gl*(glacierScour*trunk-glacierGuard*(1-trunk))
				low = sea - gl*trunk*fjordDepth
			}
			hr := h[r]
			if ocean[r] != 0 {
				hr = low // base level
			}
			hr = max(hr+minGrade*lenKm, low)
			if h[i] <= hr {
				continue
			}
			was := h[i]
			h[i] = (h[i] + f*hr) / (1 + f)
			cut[i] = was - h[i]
		}
		// 6. Sediment, walking from the headwaters: every cell passes on what
		// arrives plus what it lost, less what settles.
		clear(load)
		for i := range room {
			room[i] = math.Inf(1)
		}
		for k := len(fl.Order) - 1; k >= 0; k-- {
			i := fl.Order[k]
			a := float64(g.Area[i])
			arriving := load[i]
			if arriving > 0 && glacial[i] < 0.5 { // ice carries its load to the margin
				want := settle * arriving * r2 / max(area[i], 1e-9)
				if d := fl.Filled[i] - h[i]; d > pitDepth {
					want = d // a lake keeps everything
				}
				if d := min(min(want, arriving/a), room[i]-h[i]); d > 0 {
					h[i] += d
					arriving -= d * a
				}
			}
			r := rec[i]
			if r < 0 {
				continue
			}
			arriving += cut[i] * a
			if ocean[r] != 0 {
				settleAt(r, deltaShare*arriving)
				continue
			}
			load[r] += arriving
			room[r] = min(room[r], h[i]-minGrade*lenKm[i])
		}
		// 7. Thermal erosion: slopes steeper than the talus angle shed material.
		clear(delta)
		for i := 0; i < n; i++ {
			if ocean[i] != 0 {
				continue
			}
			o := int(g.NbrOff[i])
			best, bestDrop, bestLen := int32(-1), 0.0, 0.0
			for k, j := range g.Neighbors(i) {
				lenM := float64(g.Dist[o+k]) * radiusKm * 1000
				if drop := h[i] - h[j] - talus*lenM; drop > bestDrop {
					best, bestDrop, bestLen = j, drop, lenM
				}
			}
			if best >= 0 && bestLen > 0 {
				move := 0.25 * bestDrop
				delta[i] -= move
				if ocean[best] == 0 {
					delta[best] += move
				}
			}
		}
		for i := range h {
			if ocean[i] == 0 {
				h[i] = max(h[i]+delta[i], floor[i])
			}
		}
		// 8. The crust floats back up where the region lost rock, and sinks
		// under what was laid down.
		up := rebound(g, was, h)
		par.For(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if ocean[i] == 0 {
					h[i] = max(h[i]+float64(up[i]), floor[i])
				}
			}
		})
		progress(float64(it+1)/float64(p.ErosionIterations+1), fmt.Sprintf("iteration %d/%d", it+1, p.ErosionIterations))
	}

	// Fill the shallow pits that are left; deeper ones stay to become lakes.
	fl := flooder.Flood(h, floodEps)
	out := &world.Erosion{Level: sf.Level, Elevation: make([]float32, n), RadiusKm: radiusKm}
	for i := range h {
		if ocean[i] == 0 {
			if d := fl.Filled[i] - h[i]; d > 0 && d < shallowPit {
				h[i] = fl.Filled[i]
			}
		}
		out.Elevation[i] = float32(h[i])
	}
	// 9. Re-fit sea level so land % stays exact, or keep the held one. Either
	// way fjords cut below the sea flood here, and a delta that reached the
	// surface becomes land.
	if p.HoldSeaLevel != 0 && p.Sketch == "" {
		out.SeaLevel = sl.SeaLevel
		out.Ocean, out.LandFrac = sealevel.Mask(g, out.Elevation, out.SeaLevel)
	} else {
		out.SeaLevel, out.Ocean, out.LandFrac = sealevel.Fit(g, out.Elevation, p.LandTarget())
	}
	// 10. The sea level change, on the finished terrain.
	shiftSea(g, out, p.SeaLevelShift-iceDrop(g, out, cl, p))
	out.Basis = climate.BuildBasis(sf.Level, out.Ocean)
	progress(1, "done")
	return out, ctx.Err()
}

// fillOpenBasins fills the hollows the terrain arrives with up to their spill
// height, wherever the last cold spell overflowed them. Drift and the detail
// noise leave basins a thousand km across on flat ground, far wider than the
// iterations can silt up or drain: the crust sinks under the silt over a
// region that wide, and an outlet hundreds of km from the sea cannot be cut
// below the basin floor. In nature such a basin was graded long ago, as a
// lake that spills cuts its outlet down and its rivers fill it in, so it is
// a plain now. The cold spell, when lakes evaporated less, is the test: a
// humid basin that only just holds its water today spilled then. Only a basin
// dry enough to stay closed through it keeps its hollow, for a salt lake or
// a playa; and the glaciers still dig their lake basins in the iterations.
// runoff and evap are per cell, in one unit of flow.
func fillOpenBasins(g *grid.Grid, h []float64, ocean []uint8, steps, runoff, evap []float64) {
	bs := hydro.Balance(g, h, ocean, steps, runoff, evap, floodEps, pitDepth)
	for _, d := range bs.List {
		if !d.Closed {
			for _, i := range d.Cells {
				h[i] = bs.Flood.Filled[i]
			}
		}
	}
}

// FlatSeed seeds the flood steps (hydro.FlatSteps) of the world's grid.
// Hydrology floods with the same ones, so its rivers keep to the channels
// erosion cut across the plains.
func FlatSeed(p pipeline.Params) int64 { return rng.Derive(p.MasterSeed(), "flats") }

// Ice that lowers the sea. Ice is this much lighter than the water it melts
// to, and however much ice there is the sea falls no further than iceDropMax.
const (
	iceDensity = 0.917
	iceDropMax = 300.0 // m
)

// iceDrop is how far the water held in the ice sheets lowers the sea, in
// metres, where the setting asks for it; 0 otherwise. The ice is that of the
// first climate pass: its volume as water, spread over the sea as it stands.
// It is noted on the output.
func iceDrop(g *grid.Grid, out *world.Erosion, cl *world.Climate, p pipeline.Params) float64 {
	if p.IceSeaLevel == 0 || len(cl.Ice) != g.N {
		return 0
	}
	water, sea := 0.0, 0.0
	for i := 0; i < g.N; i++ {
		a := float64(g.Area[i])
		if out.Ocean[i] != 0 {
			sea += a
		} else {
			water += iceDensity * float64(cl.Ice[i]) * a
		}
	}
	if sea <= 0 {
		return 0
	}
	// To the nearest metre: the figure is shown, and a metre is finer than the model.
	drop := math.Min(iceDropMax, math.Round(water/sea))
	out.IceDropM = float32(drop)
	return drop
}

// shiftSea is the sea level change: it moves the sea by shift metres on the
// finished terrain and redoes the ocean mask and the land fraction, which
// then no longer matches land %. It reports whether anything moved: a shift
// of 0 leaves everything as it is. The current basis is the caller's to redo.
func shiftSea(g *grid.Grid, out *world.Erosion, shift float64) bool {
	if shift == 0 {
		return false
	}
	out.SeaLevel += float32(shift)
	out.Ocean, out.LandFrac = sealevel.Mask(g, out.Elevation, out.SeaLevel)
	return true
}
