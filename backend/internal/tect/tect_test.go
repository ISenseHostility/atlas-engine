package tect

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

const radiusKm = 6371.0

// halves is a planet of two plates: plate 0 holds the half with x < 0, plate
// 1 the rest. west and east say what crust each is made of; ocean floor is
// `age` Myr old.
func halves(west, east uint8, age float32) *Field {
	g := grid.Get(4)
	f := NewField(g, radiusKm, 2, 8)
	for c := 0; c < g.N; c++ {
		f.Crust[c], f.Age[c] = west, age
		if g.Pos[c].X >= 0 {
			f.Plate[c], f.Crust[c] = 1, east
		}
	}
	return f
}

// edge lists the cells of plate 0 that touch plate 1.
func edge(f *Field) []int32 {
	var out []int32
	for c := 0; c < f.G.N; c++ {
		if f.Plate[c] != 0 {
			continue
		}
		for _, j := range f.G.Neighbors(c) {
			if f.Plate[j] == 1 {
				out = append(out, int32(c))
				break
			}
		}
	}
	return out
}

// trench makes plate 0 sink under plate 1 along the part of their boundary
// that faces +y, so that the pull has a direction.
func trench(f *Field) (cells []int32) {
	for _, c := range edge(f) {
		if f.G.Pos[c].Y > 0.5 {
			f.FrontTTL[c], f.FrontSub[c], f.FrontOver[c], f.FrontAge[c] = 10, 0, 1, f.Age[c]
			cells = append(cells, c)
		}
	}
	return cells
}

// toward is the mean speed, cm/yr, at which plate `id` moves along the
// trench normal (from plate 0 to plate 1) at the given cells.
func toward(f *Field, w geo.Vec3, cells []int32) float64 {
	sum := 0.0
	for _, c := range cells {
		n, ok := f.Normal(c, 0, 1)
		if !ok {
			continue
		}
		sum += w.Cross(f.G.Pos[c]).Dot(n)
	}
	return world.CmPerYr(sum/float64(len(cells)), radiusKm)
}

func TestNothingMovesWithoutAForce(t *testing.T) {
	f := halves(world.Continental, world.Continental, 0)
	for i, w := range f.Balance(2, make([]geo.Vec3, 2)) {
		if w.Len() != 0 {
			t.Fatalf("plate %d turns at %v with nothing acting on it", i, w)
		}
	}
}

// A plate with old floor going down a trench moves toward it at close to the
// slab's speed; the plate above the trench follows it, but slower.
func TestSlabPullOutrunsTrenchSuction(t *testing.T) {
	f := halves(world.Oceanic, world.Continental, 150)
	cells := trench(f)
	w := f.Balance(2, make([]geo.Vec3, 2))
	sinking, riding := toward(f, w[0], cells), -toward(f, w[1], cells)
	t.Logf("the sinking plate closes at %.2f cm/yr, the continent above the trench at %.2f cm/yr", sinking, riding)
	if sinking < 4 || sinking > 8.001 {
		t.Fatalf("a plate with a long trench of old floor moves at %.2f cm/yr, want close to the slab's 8", sinking)
	}
	if riding <= 0 || riding > sinking/2 {
		t.Fatalf("the continent above the trench moves toward it at %.2f cm/yr against the slab's %.2f", riding, sinking)
	}
}

// Old floor sinks faster than young floor.
func TestOldFloorPullsHarder(t *testing.T) {
	speed := func(age float32) float64 {
		f := halves(world.Oceanic, world.Continental, age)
		cells := trench(f)
		return toward(f, f.Balance(2, make([]geo.Vec3, 2))[0], cells)
	}
	young, old := speed(10), speed(150)
	if old < 1.5*young {
		t.Fatalf("150 Myr floor pulls its plate at %.2f cm/yr, 10 Myr floor at %.2f", old, young)
	}
}

// A continent drags far more than ocean floor: the same trench moves a
// plate of continent much slower.
func TestContinentsAreSlow(t *testing.T) {
	speed := func(crust uint8) float64 {
		f := halves(crust, world.Continental, 150)
		cells := trench(f)
		// Only the trench cells are ocean floor, so the slab is the same.
		for _, c := range cells {
			f.Crust[c] = world.Oceanic
		}
		return toward(f, f.Balance(2, make([]geo.Vec3, 2))[0], cells)
	}
	ocean, cont := speed(world.Oceanic), speed(world.Continental)
	if cont > 0.8*ocean {
		t.Fatalf("a plate of continent moves at %.2f cm/yr, one of ocean floor at %.2f", cont, ocean)
	}
}

// Two plates of young floor with a ridge between them are pushed apart, but
// only slowly.
func TestRidgePushPartsThePlates(t *testing.T) {
	f := halves(world.Oceanic, world.Oceanic, 200)
	cells := edge(f)
	for c := 0; c < f.G.N; c++ {
		if math.Abs(f.G.Pos[c].X) < 0.2 && f.G.Pos[c].Y > 0 {
			f.Age[c] = 0 // a ridge along half the boundary
		}
	}
	var ridge []int32
	for _, c := range cells {
		if f.G.Pos[c].Y > 0.3 {
			ridge = append(ridge, c)
		}
	}
	w := f.Balance(2, make([]geo.Vec3, 2))
	opening := toward(f, w[1], ridge) - toward(f, w[0], ridge)
	t.Logf("the ridge opens at %.2f cm/yr", opening)
	if opening <= 0.05 || opening > 6 {
		t.Fatalf("the ridge opens at %.2f cm/yr", opening)
	}
}

// A collision front holds two plates to nearly one motion.
func TestCollisionHoldsThePlates(t *testing.T) {
	f := halves(world.Oceanic, world.Continental, 150)
	cells := trench(f)
	free := f.Balance(2, make([]geo.Vec3, 2))
	for c := 0; c < f.G.N; c++ {
		if f.Plate[c] == 0 && f.G.Pos[c].Y < -0.5 {
			for _, j := range f.G.Neighbors(c) {
				if f.Plate[j] == 1 {
					f.CollTTL[c], f.CollA[c], f.CollB[c] = 5, 0, 1
				}
			}
		}
	}
	// The plates settle over a few rounds, each reading the other's motion.
	w := make([]geo.Vec3, 2)
	for k := 0; k < 200; k++ {
		next := f.Balance(2, w)
		for i := range w {
			w[i] = w[i].Add(next[i].Sub(w[i]).Scale(0.2))
		}
	}
	before := toward(f, free[0], cells) - toward(f, free[1], cells)
	after := toward(f, w[0], cells) - toward(f, w[1], cells)
	t.Logf("the trench closes at %.2f cm/yr, and at %.2f once the plates collide elsewhere", before, after)
	if after > 0.6*before {
		t.Fatalf("a collision did not hold the plates back: closing %.2f -> %.2f cm/yr", before, after)
	}
}

func TestSolveIsExact(t *testing.T) {
	var s Sum
	want := geo.Vec3{X: 0.01, Y: -0.02, Z: 0.005}
	for _, p := range []geo.Vec3{{X: 1}, {Y: 1}, {Z: 1}, geo.Vec3{X: 1, Y: 1, Z: 1}.Norm()} {
		s.drag(3, p)
		// The torque a drag of 3 at p gives a body turning at `want`.
		s.T = s.T.Add(want.Sub(p.Scale(want.Dot(p))).Scale(3))
	}
	got := s.Solve()
	if got.Sub(want).Len() > 1e-4*want.Len() { // Solve adds a sliver of drag of its own
		t.Fatalf("solved %v, want %v", got, want)
	}
}
