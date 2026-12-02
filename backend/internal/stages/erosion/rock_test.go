package erosion

import (
	"math"
	"testing"

	"planet/internal/grid"
	"planet/internal/world"
)

// A planet whose northern continent is old shield and whose southern one is
// young platform, with a mountain belt along the equator.
func rockWorld() *world.Drift {
	gt := grid.Get(4)
	dr := &world.Drift{Level: 4, Crust: make([]uint8, gt.N), Age: make([]float32, gt.N), Orogeny: make([]uint8, gt.N)}
	for c, p := range gt.Pos {
		dr.Crust[c] = world.Continental
		switch {
		case math.Abs(p.Z) < 0.1:
			dr.Orogeny[c] = world.OroCollision
			dr.Age[c] = 50
		case p.Z > 0:
			dr.Age[c] = 2000
		default:
			dr.Age[c] = 200
		}
	}
	return dr
}

func TestRockErodibilityFollowsTheCrust(t *testing.T) {
	g := grid.Get(6)
	dr := rockWorld()
	rock := rockErodibility(g, dr, 42)
	var north, south, belt, nw, sw, bw float64
	for i, p := range g.Pos {
		k := rock[i]
		if math.IsNaN(k) || k < 0.15 || k > 4 {
			t.Fatalf("cell %d: erodibility %v", i, k)
		}
		a := float64(g.Area[i])
		switch {
		case p.Z > 0.4:
			north, nw = north+k*a, nw+a
		case p.Z < -0.4:
			south, sw = south+k*a, sw+a
		case math.Abs(p.Z) < 0.03:
			belt, bw = belt+k*a, bw+a
		}
	}
	north, south, belt = north/nw, south/sw, belt/bw
	if north > 0.6*south {
		t.Fatalf("old shield should be much harder than young platform: %v vs %v", north, south)
	}
	if belt < north || belt > south {
		t.Fatalf("a mountain belt should sit between shield (%v) and platform (%v), got %v", north, south, belt)
	}
	again := rockErodibility(g, dr, 42)
	other := rockErodibility(g, dr, 43)
	differs := false
	for i := range rock {
		if rock[i] != again[i] {
			t.Fatalf("cell %d not reproducible: %v vs %v", i, rock[i], again[i])
		}
		differs = differs || rock[i] != other[i]
	}
	if !differs {
		t.Fatal("another seed must lay the rock out differently")
	}
}
