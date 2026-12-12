// Package surface is stage 4: upsample the tectonic terrain to the surface
// grid and add detail noise.
package surface

import (
	"context"
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/noise"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/rng"
	"planet/internal/sculpt"
	"planet/internal/stages/sealevel"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string   { return "surface" }
func (Stage) Version() int   { return 3 }
func (Stage) Deps() []string { return []string{"drift"} }
func (Stage) ParamKeys() []string {
	return []string{"surfaceLevel", "detailAmplitude", "detailOctaves", "coastDetail", "sketch", "brushes",
		"continents", "fragmentation", "archipelagos", "inlandSeas"}
}

const (
	// Coastline detail at full strength, in tectonic cell spacings.
	softenRadius = 0.45 // radius the tectonic terrain is averaged over
	warpReach    = 1.4  // warp amplitude of the coarsest octave (typical shift is about a third of it)
	warpFeature  = 3.0  // size of the coarsest warp feature
	warpGain     = 0.6  // each finer octave moves the terrain this much less
)

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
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

// softOffsets is a ring of six tangent directions used to average the
// tectonic terrain around a point.
var softOffsets = func() (o [6][2]float64) {
	for k := range o {
		a := float64(k) * math.Pi / 3
		o[k] = [2]float64{math.Cos(a), math.Sin(a)}
	}
	return o
}()

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	dr := in.Get("drift").(*world.Drift)
	gt := grid.Get(dr.Level)
	level := max(p.SurfaceLevel, dr.Level)
	gs := grid.Get(level)
	seed := p.MasterSeed()
	warp := noise.New(rng.Derive(seed, "surface/warp"))
	detail := noise.New(rng.Derive(seed, "surface/detail"))
	ridge := noise.New(rng.Derive(seed, "surface/ridge"))
	amp := p.DetailAmplitude

	// Coastline detail. The tectonic terrain is one value per ~110 km cell,
	// and a continent's edge is a cliff between two cells, so left alone the
	// shoreline is a staircase along cell edges. Two things break that up:
	// averaging the terrain over a small ring rounds the staircase off, and a
	// fractal warp (each octave half the size of the last, down to the
	// surface grid's own resolution) bends what is left into bays and capes.
	coast := math.Max(0, math.Min(1, p.CoastDetail))
	soften := coast * softenRadius * gt.Spacing
	var coastWarp []noise.Noise
	if coast > 0 {
		octaves := 1 + int(math.Floor(math.Log2(warpFeature*gt.Spacing/(1.5*gs.Spacing))))
		for o := 0; o < max(1, min(8, octaves)); o++ {
			coastWarp = append(coastWarp, noise.New(rng.Derive(seed, "surface/coast")+int64(o)*7919))
		}
	}

	// Volcanic islands are a single tectonic cell: a cone too narrow for the
	// surface grid to catch once the terrain is warped. Around such a cell
	// the summit height holds out to ~40 % of the way to its neighbours, so
	// an island keeps a body the surface grid can resolve.
	volcanic := make([]bool, gt.N)
	for c := range volcanic {
		volcanic[c] = dr.Crust[c] == world.Oceanic &&
			(dr.Orogeny[c] == world.OroIslandArc || dr.Orogeny[c] == world.OroHotspot)
	}
	// tect is the terrain the surface is drawn from and cone the cells of
	// it raised as islands: the drift's, or the drift's as the settings
	// shaped it. build sets both before it draws.
	tect := dr.Elevation
	var cone []bool
	isCone := func(c int32) bool { return volcanic[c] || (cone != nil && cone[c]) }
	sample := func(q geo.Vec3) float64 {
		t, w := gt.Locate(q)
		v := gt.Tris[t]
		e := float64(tect[v[0]])*w[0] + float64(tect[v[1]])*w[1] + float64(tect[v[2]])*w[2]
		for k := 0; k < 3; k++ {
			if top := float64(tect[v[k]]); isCone(v[k]) && top > e {
				e += (top - e) * smoothstep(0.25, 0.6, w[k])
			}
		}
		return e
	}

	// What was drawn by hand: a land sketch, and brush strokes.
	sketch, err := sculpt.ParseSketch(p.Sketch)
	if err != nil {
		sketch = nil
	}
	brushes := sculpt.PrepareBrushes(p.Brushes)
	crest := noise.New(rng.Derive(seed, "surface/brush"))

	// build draws the surface from the drift's terrain, or from what the
	// shaping made of it.
	build := func(sh *shaped) []float32 {
		tect, cone = dr.Elevation, nil
		if sh != nil {
			tect, cone = sh.elev, sh.cone
		}
		elev := make([]float32, gs.N)
		par.For(gs.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				pos := gs.Pos[i]
				// A broad domain warp hides the tectonic triangles.
				q := pos
				if amp > 0 {
					q = warp.Warp(pos, 10, 0.5*gt.Spacing*math.Min(1, amp))
				}
				freq := 1 / (warpFeature * gt.Spacing)
				reach := coast * warpReach * gt.Spacing
				for _, n := range coastWarp {
					q = n.Warp(q, freq, reach)
					freq *= 2
					reach *= warpGain
				}
				e := sample(q)
				if soften > 0 {
					ex, ey := geo.East(q), geo.North(q)
					ring := 0.0
					for _, o := range softOffsets {
						ring += sample(q.Add(ex.Scale(o[0] * soften)).Add(ey.Scale(o[1] * soften)).Norm())
					}
					// Rounding only ever fills in: a lone peak (a volcanic
					// island is one tectonic cell wide) keeps its height.
					e = math.Max(e, 0.25*e+0.125*ring)
				}
				h := e
				if amp > 0 {
					// Rougher the higher the ground stands above the sea, read
					// against drift's provisional sea level rather than the datum,
					// so plains stay plains wherever the datum puts them.
					rel := e - float64(dr.SeaLevel)
					n := detail.FBM(pos, 5, p.DetailOctaves, 2, 0.5)
					h += amp * n * (200 + 500*smoothstep(0, 2500, rel))
					if m := smoothstep(500, 3000, rel); m > 0 {
						h += amp * 900 * m * (ridge.Ridged(pos, 16, 5, 2, 0.5) - 0.45)
					}
				}
				if sketch != nil || brushes != nil {
					lon, lat := geo.LonLat(pos)
					if sketch != nil {
						h = sketch.Shape(h, float64(dr.SeaLevel), lon, lat)
					}
					if brushes != nil {
						h += brushes.Offset(pos, crest.Ridged(pos, 30, 4, 2, 0.5))
					}
				}
				elev[i] = float32(h)
			}
		})
		return elev
	}

	// The continents as the settings shape them: so many of them, broken up
	// so far, with island chains and inland seas. Whether the count asked
	// for holds is read off the finished surface, at the sea level it will
	// be given, and where it does not the shaping is done again: with a
	// wider margin about the sea, and for one continent more or fewer.
	sh := shapeContinents(dr, p, p.Continents, shapeMargin)
	out := &world.Surface{Level: level, Elevation: build(sh)}
	if sh != nil {
		count := func(elev []float32) int {
			var ocean []uint8
			if p.HoldSeaLevel != 0 {
				ocean, _ = sealevel.Mask(gs, elev, dr.SeaLevel)
			} else {
				_, ocean, _ = sealevel.Fit(gs, elev, p.LandTarget())
			}
			return Continents(gs, ocean, p.RadiusKm())
		}
		got := count(out.Elevation)
		if want := p.Continents; want > 0 {
			aim, margin, best := want, shapeMargin, got
			for try := 1; try < shapeTries && best != want; try++ {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				progress(float64(try)/shapeTries, "shaping the continents again")
				aim, margin = max(1, aim+sign(want-got)), margin*1.5
				again := shapeContinents(dr, p, aim, margin)
				elev := build(again)
				if got = count(elev); abs(got-want) < abs(best-want) {
					best, sh, out.Elevation = got, again, elev
				}
			}
			got = best
		}
		sh.stats.Continents = got
		out.Shape = &sh.stats
	}
	progress(1, "done")
	return out, ctx.Err()
}
