package drift

import (
	"testing"

	"planet/internal/grid"
	"planet/internal/rng"
	"planet/internal/world"
)

// setOceanAge gives every particle of ocean floor one age.
func setOceanAge(s *sim, age float32) {
	for i := range s.age {
		if s.crust[i] == world.Oceanic {
			s.age[i] = age
		}
	}
}

// fronts counts the cells with an active trench, and checks each one: the
// sinking side is another plate than the one above it.
func fronts(t *testing.T, s *sim) int {
	t.Helper()
	n := 0
	for c, ttl := range s.frontTTL {
		if ttl <= 0 {
			continue
		}
		n++
		if s.frontSub[c] == s.frontOver[c] {
			t.Fatalf("the trench at cell %d has plate %d on both sides", c, s.frontSub[c])
		}
	}
	return n
}

// Young sea floor stays where it is; floor past the sinking age starts a
// trench along the plate boundaries it lies on.
func TestOldFloorStartsTrenches(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	s := newSim(pl, p, rng.ForStage(p.MasterSeed(), "drift", 0))
	setOceanAge(s, 20)
	s.initiate(0)
	if n := fronts(t, s); n != 0 || s.stats.Trenches != 0 {
		t.Fatalf("young floor started %d trench cells", n)
	}
	setOceanAge(s, float32(p.SinkAge)+40)
	s.initiate(0)
	n := fronts(t, s)
	if n == 0 || s.stats.Trenches == 0 {
		t.Fatal("old floor started no trench")
	}
	for c, ttl := range s.frontTTL {
		if ttl > 0 && s.tf.Crust[c] != world.Oceanic {
			t.Fatalf("a trench was seeded on continental crust at cell %d", c)
		}
	}
	// The trenches pull: plates with one start to move toward it.
	for i := range s.omega {
		s.omega[i] = s.omega[i].Scale(0)
	}
	s.balance(1)
	moving := 0
	for i, w := range s.omega {
		if s.alive[i] && world.CmPerYr(w.Len(), s.radiusKm) > 0.2 {
			moving++
		}
	}
	if moving == 0 {
		t.Fatal("no plate is pulled by the new trenches")
	}
}

// Old floor off a continent of its own plate (a passive margin) tears loose
// as a new plate, with a trench along the margin it sinks under.
func TestOldPassiveMarginFails(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	g := grid.Get(pl.Level)
	s := newSim(pl, p, rng.ForStage(p.MasterSeed(), "drift", 0))
	// Join a continent's plate with an ocean plate beside it: the coast
	// between them becomes a passive margin.
	cont, ocean := -1, -1
	for c := 0; c < g.N && cont < 0; c++ {
		if s.crust[c] != world.Continental {
			continue
		}
		for _, j := range g.Neighbors(c) {
			if s.crust[j] == world.Oceanic && s.plate[j] != s.plate[c] {
				cont, ocean = int(s.plate[c]), int(s.plate[j])
			}
		}
	}
	if cont < 0 {
		t.Fatal("no coast with a plate boundary along it")
	}
	s.merge(uint16(cont), uint16(ocean), s.omega[cont])
	before := len(s.q)
	setOceanAge(s, 20)
	s.initiate(0)
	if s.stats.MarginsFailed != 0 {
		t.Fatal("a margin with young floor off it failed")
	}
	setOceanAge(s, float32(p.SinkAge)+40)
	s.initiate(0)
	if s.stats.MarginsFailed == 0 || len(s.q) == before {
		t.Fatalf("the old margin held: %+v", s.stats)
	}
	// The new plate is ocean floor only, and sinks under the continent's.
	// (Its far side may sink under other plates too: it is old floor.)
	born := uint16(before)
	seeded := 0
	for c, ttl := range s.frontTTL {
		if ttl > 0 && s.frontSub[c] == born && s.frontOver[c] == uint16(cont) {
			seeded++
		}
	}
	if float64(seeded)*s.spacingKm < minMarginKm {
		t.Fatalf("the torn-off floor sinks under its continent along %d cells only", seeded)
	}
	for i := range s.plate {
		if s.plate[i] == born && s.crust[i] != world.Oceanic {
			t.Fatal("the torn-off plate took continental crust with it")
		}
	}
	if s.cells[born] == 0 || s.cells[cont] == 0 {
		t.Fatalf("cells: new plate %d, old plate %d", s.cells[born], s.cells[cont])
	}
	// It keeps its margins for a while after losing one.
	failed := s.stats.MarginsFailed
	s.initiate(1)
	if s.stats.MarginsFailed != failed {
		t.Fatal("the plate lost a second margin at once")
	}
}

// oldFloor is the share of the ocean floor older than `age` Myr.
func oldFloor(g *grid.Grid, d *world.Drift, age float32) float64 {
	old, all := 0.0, 0.0
	for i, c := range d.Crust {
		if c != world.Oceanic {
			continue
		}
		all += float64(g.Area[i])
		if d.Age[i] > age {
			old += float64(g.Area[i])
		}
	}
	return old / all
}

// Sea floor does not grow old without limit: over a long run almost none of
// it outlives the sinking age by much.
func TestSeaFloorIsRecycled(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: a 500 Myr run")
	}
	p := params()
	p.DriftSteps = 250 // 500 Myr
	pl := upstream(t, p)
	g := grid.Get(p.TectonicLevel)
	d := runDrift(t, p, pl)
	mark := float32(p.SinkAge) + 60
	got := oldFloor(g, d, mark)
	t.Logf("floor older than %v Myr: %.1f%% of the ocean; stats %+v", mark, 100*got, d.Stats)
	if d.Stats.Trenches == 0 {
		t.Fatal("no trench was started by old floor")
	}
	if got > 0.05 {
		t.Fatalf("%.1f%% of the ocean floor is older than %v Myr", 100*got, mark)
	}
}
