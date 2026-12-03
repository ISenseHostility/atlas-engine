package sealevel

import (
	"math"
	"testing"

	"planet/internal/grid"
)

// A world half ocean floor, half land with one hollow below sea level far
// from the coast: the hollow stays land, and the land share is still met.
func TestBasinInlandStaysLand(t *testing.T) {
	g := grid.Get(5)
	elev := make([]float32, g.N)
	var basin []int
	for i, p := range g.Pos {
		switch {
		case p.Z < 0:
			elev[i] = -4000 - 100*float32(-p.Z) // deep sea floor
		case p.Z > 0.985: // under 1% of the sphere
			elev[i] = -300 + 50*float32(1-p.Z) // a closed hollow at the pole
			basin = append(basin, i)
		default:
			elev[i] = 200 + 300*float32(p.Z)
		}
	}
	if len(basin) == 0 {
		t.Fatal("no basin cells")
	}
	const landPct = 45.0
	sea, ocean, land := Fit(g, elev, landPct)
	for _, i := range basin {
		if elev[i] < sea && ocean[i] != 0 {
			t.Fatalf("the inland hollow at cell %d (%v m, sea %v) became ocean", i, elev[i], sea)
		}
	}
	for i, o := range ocean {
		if o != 0 && elev[i] >= sea {
			t.Fatalf("ocean above sea level at cell %d", i)
		}
	}
	// One cell of slack either way.
	if math.Abs(land-landPct/100) > 2*float64(g.Area[0])/(4*math.Pi) {
		t.Fatalf("land %.4f, want %.4f", land, landPct/100)
	}
	// With a plain percentile the hollow would have counted as sea, and the
	// sea level would sit lower.
	if _, l := Mask(g, elev, sea); l != land {
		t.Fatalf("Mask gives %v, Fit %v", l, land)
	}
}

// A hollow the size of a sea is part of the ocean even when it is cut off.
func TestBigHollowIsSea(t *testing.T) {
	g := grid.Get(5)
	elev := make([]float32, g.N)
	for i, p := range g.Pos {
		switch {
		case p.Z < 0:
			elev[i] = -4000
		case p.Z > 0.8: // a tenth of the sphere
			elev[i] = -500
		default:
			elev[i] = 500
		}
	}
	ocean, _ := Mask(g, elev, 0)
	for i, p := range g.Pos {
		if p.Z > 0.8 && ocean[i] == 0 {
			t.Fatalf("cell %d of the cut-off sea is land", i)
		}
	}
}
