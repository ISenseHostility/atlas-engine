package stages_test

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/sculpt"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func TestASketchSetsTheLand(t *testing.T) {
	// Two round continents, one in each hemisphere.
	s := &sculpt.Sketch{}
	a, b := geo.FromLonLat(-60*math.Pi/180, 20*math.Pi/180), geo.FromLonLat(80*math.Pi/180, -25*math.Pi/180)
	for r := 0; r < sculpt.H; r++ {
		for c := 0; c < sculpt.W; c++ {
			p := geo.FromLonLat((-180+2*(float64(c)+0.5))*math.Pi/180, (90-2*(float64(r)+0.5))*math.Pi/180)
			s.Land[r*sculpt.W+c] = geo.Dist(p, a) < 0.5 || geo.Dist(p, b) < 0.4
		}
	}
	p := stagetest.Small()
	p.Sketch = s.Text()
	p.Brushes = `[{"k":"mountains","r":2.5,"s":3500,"p":[[-70,15],[-50,25]]}]`
	p = pipeline.Normalize(p)
	out := stagetest.Run(t, p, "erosion")
	er := out["erosion"].(*world.Erosion)
	g := grid.Get(er.Level)
	want := s.LandFrac()
	if math.Abs(er.LandFrac-want) > 0.02 {
		t.Fatalf("land %.3f, the sketch draws %.3f", er.LandFrac, want)
	}
	agree, all := 0, 0
	high := 0.0
	for i := range g.N {
		lon, lat := geo.LonLat(g.Pos[i])
		v := s.At(lon, lat)
		if v > 0.2 && v < 0.8 {
			continue // the coast itself may wander
		}
		all++
		if (v >= 0.5) == (er.Ocean[i] == 0) {
			agree++
		}
		if geo.Dist(g.Pos[i], geo.FromLonLat(-60*math.Pi/180, 20*math.Pi/180)) < 0.1 {
			high = math.Max(high, float64(er.Elevation[i]-er.SeaLevel))
		}
	}
	if f := float64(agree) / float64(all); f < 0.97 {
		t.Fatalf("only %.3f of the land and sea away from the coasts follows the sketch", f)
	}
	if high < 1500 {
		t.Fatalf("the mountain stroke rose only to %.0f m", high)
	}
}
