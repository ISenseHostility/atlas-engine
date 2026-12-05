package drift

import (
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/rng"
	"planet/internal/world"
)

// A continent of one block has no weld to tear along: whatever pulls on it,
// it stays whole.
func TestAContinentOfOneBlockNeverRifts(t *testing.T) {
	p := params()
	p.ContinentalPlates = 1
	pl := upstream(t, p)
	d := runDrift(t, p, pl)
	if d.Stats.Rifts != 0 {
		t.Fatalf("a continent of one block rifted %d times", d.Stats.Rifts)
	}
	if n, largest := landmasses(grid.Get(d.Level), d.Crust); largest < 0.85 {
		t.Fatalf("the one-block continent ended as %d landmasses, the largest %.0f%% of the crust", n, 100*largest)
	}
}

// The supercontinent starts whole and comes apart one rift at a time, over
// tens of Myr: no rift at the start, several by the end, and not all at once.
func TestTheSupercontinentBreaksUpInStages(t *testing.T) {
	seeds := []string{"terra", "aurora", "b", "c"}
	total, staged := 0, 0
	for _, seed := range seeds {
		p := params()
		p.Seed = seed
		pl := upstream(t, p)
		var when []float64
		holding := -1 // plates with continent on them at the first step, arcs aside
		trace = func(s *sim, myr float64) {
			for len(when) < s.stats.Rifts {
				when = append(when, myr)
			}
			if holding < 0 {
				holding = 0
				for _, r := range snapshot(s) {
					if _, arc := s.arcs[uint16(r.id)]; r.contShare > 0.05 && !arc {
						holding++
					}
				}
			}
		}
		d := runDrift(t, p, pl)
		trace = nil
		t.Logf("%s: rifts at %v Myr", seed, when)
		if holding != 1 {
			t.Fatalf("%s: %d plates carry continent at the start, want the supercontinent's alone", seed, holding)
		}
		if len(when) == 0 {
			t.Fatalf("%s: the supercontinent never rifted in %v Myr", seed, d.Stats.TotalMyr)
		}
		if when[0] < 4 {
			t.Fatalf("%s: the first rift parted at %v Myr, before it could have stretched", seed, when[0])
		}
		for k := 1; k < len(when); k++ {
			if k >= 2 && when[k] == when[k-2] {
				t.Fatalf("%s: three rifts parted together at %v Myr", seed, when[k])
			}
		}
		total += len(when)
		if when[len(when)-1]-when[0] >= 20 {
			staged++
		}
		// Rifting made rift valleys, and every plate it made is in the table.
		g := grid.Get(d.Level)
		valleys := 0
		for c := 0; c < g.N; c++ {
			if int(d.Plate[c]) >= len(d.Table) || !d.Table[d.Plate[c]].Alive {
				t.Fatalf("%s: cell %d is on plate %d, which the table does not list as alive", seed, c, d.Plate[c])
			}
			if d.Orogeny[c] == world.OroRift {
				valleys++
			}
		}
		if valleys == 0 {
			t.Fatalf("%s: no rift valley anywhere", seed)
		}
		continents := 0
		for _, row := range d.Table {
			if row.Alive && row.Continental {
				continents++
			}
		}
		if continents < 2 {
			t.Fatalf("%s: %d plates are listed as continental after %d rifts", seed, continents, len(when))
		}
	}
	if total < 3*len(seeds) {
		t.Fatalf("%d rifts in %d worlds: the supercontinents hardly broke up", total, len(seeds))
	}
	if 2*staged < len(seeds) {
		t.Fatalf("in %d of %d worlds the rifts were spread over 20 Myr or more", staged, len(seeds))
	}
}

// A weld under no tension does not stretch; one whose sides are pulled
// apart does, and parts once it has stretched far enough.
func TestAWeldPartsOnlyUnderTension(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	s := newSim(pl, p, rng.ForStage(p.MasterSeed(), "drift", 0))
	s.sample()
	// Nothing acts on the plates: no trench, no swell.
	s.tf.Swell = nil
	for k := 0; k < 30; k++ {
		s.rifting(4)
	}
	if s.stats.Rifts != 0 || len(s.rifts) != 0 {
		t.Fatalf("a continent nothing pulls on rifted %d times, with %d welds stretching", s.stats.Rifts, len(s.rifts))
	}
	// Now a trench all round the supercontinent draws its rim outward.
	g := s.g
	s.cellFields()
	for c := 0; c < g.N; c++ {
		if s.tf.Plate[c] == 0 {
			continue
		}
		for _, j := range g.Neighbors(c) {
			if s.tf.Plate[j] == 0 {
				s.tf.Seed(int32(c), s.tf.Plate[c], 0, 1000)
				s.tf.FrontAge[c] = 200
				break
			}
		}
	}
	before := len(s.q)
	parted := -1
	for k := 0; k < 240 && parted < 0; k++ {
		s.rifting(1)
		if s.stats.Rifts > 0 {
			parted = k
		}
	}
	if parted < 0 {
		t.Fatal("a supercontinent ringed by trenches never rifted")
	}
	if parted == 0 {
		t.Fatal("the weld parted at once, without stretching first")
	}
	if len(s.q) != before+1 || s.cells[before] == 0 || s.cells[0] == 0 {
		t.Fatalf("the rift made %d new plates; cells %d and %d", len(s.q)-before, s.cells[0], s.cells[before])
	}
	// The new plate took whole blocks with it, and continent.
	blocks := map[uint16][2]int{}
	land := 0
	for i := range s.plate {
		if s.dead[i] || s.crust[i] != world.Continental || s.block[i] == 0 {
			continue
		}
		n := blocks[s.block[i]]
		if s.plate[i] == uint16(before) {
			n[1]++
			land++
		} else if s.plate[i] == 0 {
			n[0]++
		}
		blocks[s.block[i]] = n
	}
	if land == 0 {
		t.Fatal("the rifted plate carries no continent")
	}
	for b, n := range blocks {
		if small := min(n[0], n[1]); float64(small) > 0.1*float64(n[0]+n[1]) {
			t.Fatalf("the rift cut through block %d: %d of its cells on one side, %d on the other", b, n[0], n[1])
		}
	}
}

// Where a trench with an old slab outruns the plate above it, the arc tears
// off and follows the trench, and after a while comes home again.
func TestATrenchThatRollsBackTearsOffAnArc(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	s := newSim(pl, p, rng.ForStage(p.MasterSeed(), "drift", 0))
	s.sample()
	s.cellFields()
	g := s.g
	var trench []int32
	for c := 0; c < g.N; c++ {
		if s.tf.Plate[c] != 1 {
			continue
		}
		for _, j := range g.Neighbors(c) {
			if s.tf.Plate[j] == 0 {
				trench = append(trench, int32(c))
				break
			}
		}
	}
	if float64(len(trench))*s.spacingKm < backArcMinKm {
		t.Skipf("ocean plate 1 meets the supercontinent along %d cells only", len(trench))
	}
	clear(s.frontTTL)
	seed := func(age float32) {
		for _, c := range trench {
			s.tf.Seed(c, 1, 0, 1000)
			s.tf.FrontAge[c] = age
		}
	}
	// A young slab does not roll back.
	seed(30)
	s.omega[0] = geo.Vec3{}
	s.backArcs(0)
	if s.stats.BackArcs != 0 {
		t.Fatal("a trench with a young slab tore an arc off")
	}
	// An old one does, when the plate above stands still.
	seed(180)
	before, cells, merges := len(s.q), s.cells[0], s.stats.PlateMerges
	s.backArcs(0)
	if s.stats.BackArcs != 1 || len(s.q) != before+1 {
		t.Fatalf("an old slab under a plate standing still tore off %d arcs", s.stats.BackArcs)
	}
	arc := uint16(before)
	if n := s.cells[arc]; n == 0 || float64(n) > backArcShare*float64(cells) {
		t.Fatalf("the arc holds %d of the plate's %d cells", n, cells)
	}
	// The arc is a strip along the trench, and the trench is now its own.
	reach := (arcWidthKm + 2*s.spacingKm) / s.radiusKm
	for c := 0; c < g.N; c++ {
		if s.tf.Plate[c] != arc {
			continue
		}
		near := false
		for _, tc := range trench {
			if geo.Dist(g.Pos[c], g.Pos[tc]) < reach {
				near = true
				break
			}
		}
		if !near {
			t.Fatalf("cell %d of the arc lies far from the trench", c)
		}
	}
	own := 0
	for _, c := range trench {
		if s.frontTTL[c] > 0 && s.frontOver[c] == arc {
			own++
		}
	}
	if 2*own < len(trench) && float64(own)*s.spacingKm < backArcMinKm {
		t.Fatalf("only %d of the %d trench cells are the arc's", own, len(trench))
	}
	// The arc follows the trench; the plate behind it does not.
	follows := 0.0
	n := 0
	for _, c := range trench {
		if nrm, ok := s.tf.Normal(c, 1, arc); ok && s.frontOver[c] == arc {
			follows -= s.omega[arc].Cross(g.Pos[c]).Dot(nrm)
			n++
		}
	}
	if n == 0 {
		t.Fatal("the arc's trench has no direction")
	}
	if v := world.CmPerYr(follows/float64(n), s.radiusKm); v < 1 {
		t.Fatalf("the arc follows its trench at %.2f cm/yr", v)
	}
	// No second arc is torn off the same plate while the basin opens, and
	// when it has opened long enough the arc is part of its plate again.
	s.backArcs(8)
	if s.stats.BackArcs != 1 {
		t.Fatal("a second arc was torn off while the first basin was opening")
	}
	s.backArcs(backArcMyr + 1)
	if s.alive[arc] || len(s.arcs) != 0 {
		t.Fatal("the arc did not rejoin its plate")
	}
	if s.stats.PlateMerges != merges {
		t.Fatal("an arc coming home was counted as a suture")
	}
}

// Over a run, basins open behind arcs now and then, never many at once.
func TestBackArcBasinsOpenDuringARun(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	most := 0
	trace = func(s *sim, _ float64) { most = max(most, len(s.arcs)) }
	d := runDrift(t, p, pl)
	trace = nil
	if d.Stats.BackArcs == 0 {
		t.Fatalf("no back-arc basin opened in %v Myr", d.Stats.TotalMyr)
	}
	if most > maxBackArcs {
		t.Fatalf("%d basins were opening at once", most)
	}
}
