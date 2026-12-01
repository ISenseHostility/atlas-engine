package surface

import (
	"context"
	"testing"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// A volcanic island is one tectonic cell wide. Rounding off the coastline
// staircase must not also flatten it back under the sea.
func TestSingleCellPeakSurvivesUpsampling(t *testing.T) {
	const tect, surf = 5, 7
	g := grid.Get(tect)
	dr := &world.Drift{Level: tect, Elevation: make([]float32, g.N), Crust: make([]uint8, g.N), Orogeny: make([]uint8, g.N)}
	for i := range dr.Elevation {
		dr.Elevation[i] = -4500
	}
	const peak = 777 // any cell
	dr.Elevation[peak] = 1500
	dr.Orogeny[peak] = world.OroHotspot
	for _, detail := range []float64{0, 0.6, 1} {
		p := pipeline.Defaults()
		p.TectonicLevel, p.SurfaceLevel = tect, surf
		p.DetailAmplitude = 0
		p.CoastDetail = detail
		out, err := Stage{}.Run(context.Background(), pipeline.NewInputs(map[string]pipeline.Output{"drift": dr}), p, nil, func(float64, string) {})
		if err != nil {
			t.Fatal(err)
		}
		top := float32(-1e9)
		for _, e := range out.(*world.Surface).Elevation {
			top = max(top, e)
		}
		if top < 700 {
			t.Fatalf("coast detail %v: a 1500 m island came out %v m high", detail, top)
		}
	}
}
