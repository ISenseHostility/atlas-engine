package tect

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

// cap is a planet with one round continent of the given angular radius,
// centred on +z.
func capCrust(g *grid.Grid, radius float64) []uint8 {
	crust := make([]uint8, g.N)
	pole := geo.Vec3{Z: 1}
	for c := range crust {
		crust[c] = world.Oceanic
		if geo.Dist(g.Pos[c], pole) < radius {
			crust[c] = world.Continental
		}
	}
	return crust
}

// The mantle warms under the middle of a wide continent and stays cold
// under the ocean; crust on the edge of the swell slides outward, crust on
// top of it and far from it stays put.
func TestAWideContinentSwellsAndItsRimSlidesOff(t *testing.T) {
	g := grid.Get(5)
	pole := geo.Vec3{Z: 1}
	crust := capCrust(g, 1.2) // about 7600 km: a supercontinent
	s := NewSwell(g, radiusKm)
	s.Update(crust, g.Area, 0)
	vMax := world.RadPerMyr(8, radiusKm)
	var mid, rim, far, nMid, nRim, nFar float64
	for c := 0; c < g.N; c++ {
		d := geo.Dist(g.Pos[c], pole)
		v := s.slide(c, vMax)
		out := 0.0
		if dir := geo.Tangent(g.Pos[c], g.Pos[c].Sub(pole)); dir.Len() > 1e-6 {
			out = world.CmPerYr(v.Dot(dir.Norm()), radiusKm)
		}
		switch {
		case d < 0.3:
			mid += math.Abs(out)
			nMid++
			if h := s.Heat[s.of[c]]; h < 0.95 {
				t.Fatalf("the mantle under the middle of the continent is only %.2f warm", h)
			}
		case d > 0.85 && d < 1.15:
			rim += out
			nRim++
		case d > 2:
			far += math.Abs(out)
			nFar++
			if h := s.Heat[s.of[c]]; h > 0.01 {
				t.Fatalf("the mantle under the far ocean is %.2f warm", h)
			}
		}
	}
	mid, rim, far = mid/nMid, rim/nRim, far/nFar
	t.Logf("crust slides outward at %.2f cm/yr on the rim, %.2f in the middle, %.2f far away", rim, mid, far)
	if rim < 0.8 || rim > 0.5*8 {
		t.Fatalf("crust on the rim of the swell slides outward at %.2f cm/yr", rim)
	}
	if mid > 0.2*rim || far > 0.05*rim {
		t.Fatalf("crust slides at %.2f cm/yr in the middle and %.2f far away, against %.2f on the rim", mid, far, rim)
	}
}

// A continent the size of Australia blankets too little mantle to matter.
func TestASmallContinentDoesNotSwell(t *testing.T) {
	g := grid.Get(5)
	s := NewSwell(g, radiusKm)
	s.Update(capCrust(g, 0.25), g.Area, 0)
	for i, h := range s.Heat {
		if h > 0.02 {
			t.Fatalf("the mantle under a small continent warmed to %.2f at %d", h, i)
		}
	}
}

// The heat is the mantle's: it builds over a hundred Myr under a continent
// that arrives, and lingers as long where one has left.
func TestTheSwellTakesTimeToBuildAndToFade(t *testing.T) {
	g := grid.Get(5)
	land, sea := capCrust(g, 1.2), capCrust(g, 0)
	top := int(grid.Get(swellLevel).Nearest(geo.Vec3{Z: 1}))
	s := NewSwell(g, radiusKm)
	s.Update(sea, g.Area, 0)
	s.Update(land, g.Area, 20)
	if h := s.Heat[top]; h < 0.1 || h > 0.3 {
		t.Fatalf("20 Myr under a new supercontinent warmed the mantle to %.2f", h)
	}
	for k := 0; k < 30; k++ {
		s.Update(land, g.Area, 20)
	}
	if h := s.Heat[top]; h < 0.99 {
		t.Fatalf("600 Myr under a supercontinent warmed the mantle to %.2f only", h)
	}
	s.Update(sea, g.Area, 50)
	if h := s.Heat[top]; h < 0.5 || h > 0.7 {
		t.Fatalf("50 Myr after the continent left the mantle is %.2f warm", h)
	}
}

// The two halves of a supercontinent that sits on its swell are pushed
// apart: taken as two bodies, each would move away from the other.
func TestTheSwellPullsASupercontinentApart(t *testing.T) {
	g := grid.Get(5)
	f := NewField(g, radiusKm, 2, 8)
	copy(f.Crust, capCrust(g, 1.2))
	for c := range f.Plate {
		if f.Crust[c] == world.Oceanic {
			f.Plate[c] = 1
		}
	}
	halves := func(c int32, plate uint16) int {
		if plate != 0 {
			return -1
		}
		if g.Pos[c].X < 0 {
			return 0
		}
		return 1
	}
	still := f.Sums(2, make([]geo.Vec3, 2), halves)
	if w := still[0].Solve(); w.Len() != 0 {
		t.Fatalf("with no swell half the continent turns at %v", w)
	}
	f.Swell = NewSwell(g, radiusKm)
	f.Swell.Update(f.Crust, g.Area, 0)
	sums := f.Sums(2, make([]geo.Vec3, 2), halves)
	pole := geo.Vec3{Z: 1}
	west := world.CmPerYr(sums[0].Solve().Cross(pole).X, radiusKm)
	east := world.CmPerYr(sums[1].Solve().Cross(pole).X, radiusKm)
	t.Logf("at the weld the west half moves at %.2f cm/yr and the east half at %.2f", west, east)
	if west > -0.2 || east < 0.2 {
		t.Fatalf("the halves do not part: west %.2f cm/yr, east %.2f cm/yr along x", west, east)
	}
	// The whole continent, pushed the same from every side, stays put.
	whole := f.Balance(2, make([]geo.Vec3, 2))
	if v := world.CmPerYr(whole[0].Len(), radiusKm); v > 0.1 {
		t.Fatalf("the swell moves the whole continent at %.2f cm/yr", v)
	}
}
