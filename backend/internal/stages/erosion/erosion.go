// Package erosion is stage 7: stream-power and thermal erosion on the surface
// grid, driven by the first-pass rainfall. Land cells only; ocean cells stay
// fixed. Sediment deposition is left for later, apart from pits silting up.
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
	"planet/internal/stages/climate"
	"planet/internal/stages/sealevel"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string   { return "erosion" }
func (Stage) Version() int   { return 1 }
func (Stage) Deps() []string { return []string{"surface", "sealevel", "climate1"} }
func (Stage) ParamKeys() []string {
	return []string{"erosionIterations", "erodibility", "erosionM", "talusAngle"}
}

const (
	floodEps   = 1e-3  // m
	baseK      = 0.005 // F per iteration for one cell of drainage at K = 1
	siltRate   = 0.04  // share of a pit's depth filled per iteration
	minGrade   = 0.1   // m/km: rivers keep at least this fall, so lowlands still slope to the sea
	shallowPit = 15.0  // m; pits shallower than this are filled at the end
	pitDepth   = 0.5   // m of standing water that counts as a pit (above the epsilon ramp)
)

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	sf := in.Get("surface").(*world.Surface)
	sl := in.Get("sealevel").(*world.SeaLevel)
	cl := in.Get("climate1").(*world.Climate)
	g := grid.Get(sf.Level)
	n := g.N
	ocean := sl.Ocean
	sea := float64(sl.SeaLevel)

	if p.ErosionIterations == 0 {
		return &world.Erosion{Level: sf.Level, Elevation: append([]float32(nil), sf.Elevation...),
			SeaLevel: sl.SeaLevel, Ocean: append([]uint8(nil), ocean...), LandFrac: sl.LandFrac, Basis: sl.Basis}, nil
	}

	h := make([]float64, n)
	weight := make([]float64, n) // runoff-weighted cell area, km² at 1000 mm/yr
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			h[i] = float64(sf.Elevation[i])
			pr := float64(cl.PrecipA[i] + cl.PrecipB[i])
			t := 0.5 * float64(cl.TempA[i]+cl.TempB[i])
			weight[i] = hydro.Runoff(pr, t) / 1000 * float64(g.Area[i]) * geo.EarthRadiusKm * geo.EarthRadiusKm
		}
	})
	// One cell is the reference drainage unit, so K means the same at every
	// grid level.
	refArea := 4 * math.Pi * geo.EarthRadiusKm * geo.EarthRadiusKm / float64(n)
	talus := math.Tan(p.TalusAngle * math.Pi / 180)
	area := make([]float64, n)
	delta := make([]float64, n)

	for it := 0; it < p.ErosionIterations; it++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// 1–3. Remove pits, find receivers, order cells from outlets upstream.
		fl := hydro.PriorityFlood(g, h, ocean, floodEps)
		rec := hydro.Receivers(g, fl, ocean)
		// 4. Drainage: runoff accumulated downstream.
		copy(area, weight)
		for k := len(fl.Order) - 1; k >= 0; k-- {
			i := fl.Order[k]
			if r := rec[i]; r >= 0 && ocean[r] == 0 {
				area[r] += area[i]
			}
		}
		// 5. Implicit stream power, walking from the outlets: stable for any step.
		for _, i := range fl.Order {
			r := rec[i]
			if r < 0 {
				continue
			}
			if fl.Filled[i]-h[i] > pitDepth {
				// Under water in a pit: it silts up instead of incising.
				h[i] += siltRate * (fl.Filled[i] - h[i])
				continue
			}
			hr := h[r]
			if ocean[r] != 0 {
				hr = sea // base level
			}
			lenKm := geo.Dist(g.Pos[i], g.Pos[r]) * geo.EarthRadiusKm
			hr += minGrade * lenKm
			if h[i] <= hr {
				continue
			}
			f := baseK * p.Erodibility * math.Pow(area[i]/refArea, p.ErosionM) * math.Sqrt(refArea) / lenKm
			h[i] = (h[i] + f*hr) / (1 + f)
		}
		// 6. Thermal erosion: slopes steeper than the talus angle shed material.
		clear(delta)
		for i := 0; i < n; i++ {
			if ocean[i] != 0 {
				continue
			}
			o := int(g.NbrOff[i])
			best, bestDrop, bestLen := int32(-1), 0.0, 0.0
			for k, j := range g.Neighbors(i) {
				lenM := float64(g.Dist[o+k]) * geo.EarthRadiusKm * 1000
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
				h[i] = math.Max(h[i]+delta[i], sea)
			}
		}
		progress(float64(it+1)/float64(p.ErosionIterations+1), fmt.Sprintf("iteration %d/%d", it+1, p.ErosionIterations))
	}

	// Fill the shallow pits that are left; deeper ones stay to become lakes.
	fl := hydro.PriorityFlood(g, h, ocean, floodEps)
	out := &world.Erosion{Level: sf.Level, Elevation: make([]float32, n)}
	for i := range h {
		if ocean[i] == 0 {
			if d := fl.Filled[i] - h[i]; d > 0 && d < shallowPit {
				h[i] = fl.Filled[i]
			}
			out.Elevation[i] = float32(h[i])
		} else {
			out.Elevation[i] = sf.Elevation[i]
		}
	}
	// 7. Re-fit sea level so land % stays exact.
	out.SeaLevel, out.Ocean, out.LandFrac = sealevel.Fit(g, out.Elevation, p.LandPct)
	out.Basis = climate.BuildBasis(sf.Level, out.Ocean)
	progress(1, "done")
	return out, ctx.Err()
}
