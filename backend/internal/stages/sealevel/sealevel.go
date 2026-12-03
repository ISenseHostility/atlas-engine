// Package sealevel is stage 5: pick the sea level by percentile so the land
// share is exact, and precompute what the current solve needs from the mask.
package sealevel

import (
	"context"
	"math"
	"math/rand/v2"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages/climate"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string        { return "sealevel" }
func (Stage) Version() int        { return 1 }
func (Stage) Deps() []string      { return []string{"surface"} }
func (Stage) ParamKeys() []string { return []string{"landPct"} }

// Fit returns the sea level that leaves landPct percent of the area above
// water, the ocean mask and the land fraction achieved.
func Fit(g *grid.Grid, elev []float32, landPct float64) (float32, []uint8, float64) {
	sea, _ := world.Percentile(elev, g.Area, 1-landPct/100)
	ocean, land := Mask(g, elev, sea)
	return sea, ocean, land
}

// Mask returns the ocean mask for a given sea level and the land fraction it
// leaves.
func Mask(g *grid.Grid, elev []float32, sea float32) ([]uint8, float64) {
	ocean := make([]uint8, g.N)
	land := 0.0
	for i, e := range elev {
		if e < sea {
			ocean[i] = 1
		} else {
			land += float64(g.Area[i])
		}
	}
	return ocean, land / (4 * math.Pi)
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	sf := in.Get("surface").(*world.Surface)
	g := grid.Get(sf.Level)
	sea, ocean, land := Fit(g, sf.Elevation, p.LandPct)
	progress(0.3, "sea level fitted")
	out := &world.SeaLevel{Level: sf.Level, SeaLevel: sea, Ocean: ocean, LandFrac: land,
		Basis: climate.BuildBasis(sf.Level, ocean)}
	progress(1, "done")
	return out, ctx.Err()
}
