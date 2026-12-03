package plates

import (
	"context"
	"crypto/sha256"
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/rng"
	"planet/internal/stages/supercontinent"
	"planet/internal/world"
)

func run(t *testing.T, p pipeline.Params) (*world.Supercontinent, *world.Plates) {
	t.Helper()
	nop := func(float64, string) {}
	s1 := supercontinent.Stage{}
	sc, err := s1.Run(context.Background(), pipeline.NewInputs(nil), p, rng.ForStage(p.MasterSeed(), s1.Name(), s1.Version()), nop)
	if err != nil {
		t.Fatal(err)
	}
	s2 := Stage{}
	out, err := s2.Run(context.Background(), pipeline.NewInputs(map[string]pipeline.Output{"supercontinent": sc}), p,
		rng.ForStage(p.MasterSeed(), s2.Name(), s2.Version()), nop)
	if err != nil {
		t.Fatal(err)
	}
	return sc.(*world.Supercontinent), out.(*world.Plates)
}

func params() pipeline.Params {
	p := pipeline.Defaults()
	p.TectonicLevel = 5
	return p
}

func TestEveryCellBelongsToAConnectedPlate(t *testing.T) {
	p := params()
	_, pl := run(t, p)
	g := grid.Get(p.TectonicLevel)
	k := p.ContinentalPlates + p.OceanicPlates
	if len(pl.Table) != k {
		t.Fatalf("plate table has %d rows, want %d", len(pl.Table), k)
	}
	seen := make([]bool, g.N)
	comps := make([]int, k)
	for s := 0; s < g.N; s++ {
		if int(pl.Plate[s]) >= k {
			t.Fatalf("cell %d has plate %d", s, pl.Plate[s])
		}
		if seen[s] {
			continue
		}
		comps[pl.Plate[s]]++
		stack := []int32{int32(s)}
		seen[s] = true
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, j := range g.Neighbors(int(i)) {
				if !seen[j] && pl.Plate[j] == pl.Plate[s] {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
	}
	for id, c := range comps {
		if c != 1 {
			t.Fatalf("plate %d has %d connected pieces", id, c)
		}
	}
}

func TestRiftsAvoidCratons(t *testing.T) {
	// Averaged over a few seeds: craton cores must sit on plate boundaries far
	// less often than ordinary continental crust.
	coreB, coreN, plainB, plainN := 0, 0, 0, 0
	for _, seed := range []string{"a", "b", "c", "d"} {
		p := params()
		p.Seed = seed
		sc, pl := run(t, p)
		g := grid.Get(p.TectonicLevel)
		for i := 0; i < g.N; i++ {
			if sc.Crust[i] != world.Continental {
				continue
			}
			onBoundary := false
			for _, j := range g.Neighbors(i) {
				if pl.Plate[j] != pl.Plate[i] {
					onBoundary = true
				}
			}
			switch {
			case sc.Craton[i] > 0.8:
				coreN++
				if onBoundary {
					coreB++
				}
			case sc.Craton[i] < 0.2:
				plainN++
				if onBoundary {
					plainB++
				}
			}
		}
	}
	core, plain := float64(coreB)/float64(coreN), float64(plainB)/float64(plainN)
	if core > 0.5*plain {
		t.Fatalf("craton cores on a boundary %.3f of the time vs %.3f for plain crust", core, plain)
	}
}

func TestPlateMotion(t *testing.T) {
	p := params()
	_, pl := run(t, p)
	for _, row := range pl.Table {
		if row.SpeedCmYr < p.SpeedMin-1e-9 || row.SpeedCmYr > p.SpeedMax+1e-9 {
			t.Fatalf("plate %d speed %v outside [%v, %v]", row.ID, row.SpeedCmYr, p.SpeedMin, p.SpeedMax)
		}
		if math.Abs(row.Axis.Len()-1) > 1e-9 {
			t.Fatalf("plate %d pole not unit", row.ID)
		}
		toward := geo.Tangent(row.Centroid, pl.Center)
		if toward.Len() < 0.05 {
			continue // centroid on top of (or opposite) the centre: direction is free
		}
		v := row.Omega().Cross(row.Centroid)
		along := v.Dot(toward.Norm())
		if row.Continental && along >= 0 {
			t.Fatalf("continental plate %d moves toward the supercontinent centre", row.ID)
		}
		if !row.Continental && along <= 0 {
			t.Fatalf("oceanic plate %d moves away from the supercontinent", row.ID)
		}
	}
}

// Neighbouring continental pieces must start out parting, not closing on
// each other: pieces that close at once collide and fuse within a few Myr,
// and the map ends with few, blobby continents. Oceanic plates head into the
// supercontinent, so they must hold none of it.
func TestContinentalNeighboursStartApart(t *testing.T) {
	for _, seed := range []string{"terra", "a", "b", "c"} {
		for _, k := range []int{6, 17} {
			p := params()
			p.Seed = seed
			p.ContinentalPlates = k
			_, pl := run(t, p)
			g := grid.Get(p.TectonicLevel)
			type acc struct{ sum, n float64 }
			pairs := map[[2]uint16]*acc{}
			for i := 0; i < g.N; i++ {
				if pl.Crust[i] != world.Continental {
					continue
				}
				if !pl.Table[pl.Plate[i]].Continental {
					t.Fatalf("%s/%d: continental cell %d is on oceanic plate %d", seed, k, i, pl.Plate[i])
				}
				for _, j32 := range g.Neighbors(i) {
					j := int(j32)
					a, b := pl.Plate[i], pl.Plate[j]
					if j <= i || a == b || pl.Crust[j] != world.Continental {
						continue
					}
					n := g.Pos[j].Sub(g.Pos[i]).Norm()
					va := pl.Table[a].Omega().Cross(g.Pos[i])
					vb := pl.Table[b].Omega().Cross(g.Pos[j])
					key := [2]uint16{min(a, b), max(a, b)}
					if pairs[key] == nil {
						pairs[key] = &acc{}
					}
					pairs[key].sum += world.CmPerYr(va.Sub(vb).Dot(n), p.RadiusKm()) // + = closing
					pairs[key].n++
				}
			}
			for key, a := range pairs {
				if closing := a.sum / a.n; closing > 1.5 {
					t.Errorf("%s/%d: continental plates %d and %d start out closing at %.1f cm/yr", seed, k, key[0], key[1], closing)
				}
			}
		}
	}
}

func TestOceanAgesAndRifts(t *testing.T) {
	p := params()
	sc, pl := run(t, p)
	g := grid.Get(p.TectonicLevel)
	rift := 0
	for i := 0; i < g.N; i++ {
		if pl.Crust[i] != sc.Crust[i] {
			t.Fatal("rifting must not change crust type")
		}
		if pl.Crust[i] == world.Oceanic {
			if pl.Age[i] < 0 || pl.Age[i] > 180 {
				t.Fatalf("ocean age %v", pl.Age[i])
			}
			if want := -world.OceanDepth(float64(pl.Age[i])); math.Abs(float64(pl.Elevation[i])-want) > 1 {
				t.Fatalf("ocean elevation %v does not follow the cooling model (%v)", pl.Elevation[i], want)
			}
			for _, j := range g.Neighbors(i) {
				if pl.Crust[j] == world.Oceanic && pl.Plate[j] != pl.Plate[i] && pl.Age[i] != 0 {
					t.Fatalf("ridge cell %d has age %v", i, pl.Age[i])
				}
			}
			continue
		}
		if pl.Orogeny[i] == world.OroRift {
			rift++
			// A rift is a stretched margin: no thicker than the margin
			// profile allows there, and sunk by what it lost.
			most := float32(world.MarginThickness(riftWidthKm / 2))
			if pl.Thickness[i] > min(sc.Thickness[i], most)+1e-3 || pl.Elevation[i] > sc.Elevation[i] {
				t.Fatalf("rift cell %d was not thinned and lowered: %v km, %v m (was %v km, %v m)",
					i, pl.Thickness[i], pl.Elevation[i], sc.Thickness[i], sc.Elevation[i])
			}
		}
	}
	if rift == 0 {
		t.Fatal("no rift valleys inside the supercontinent")
	}
}

func TestSameSeedSameHash(t *testing.T) {
	sum := func() [32]byte {
		_, pl := run(t, params())
		h := sha256.New()
		pl.HashTo(h)
		var out [32]byte
		copy(out[:], h.Sum(nil))
		return out
	}
	if sum() != sum() {
		t.Fatal("same seed gave different plates")
	}
}
