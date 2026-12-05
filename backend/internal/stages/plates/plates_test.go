package plates

import (
	"context"
	"crypto/sha256"
	"math"
	"sort"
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

// pieces counts the connected pieces of every label.
func pieces(g *grid.Grid, label []uint16, n int, skip func(i int) bool) []int {
	seen := make([]bool, g.N)
	comps := make([]int, n)
	for s := 0; s < g.N; s++ {
		if seen[s] || skip(s) {
			continue
		}
		comps[label[s]]++
		stack := []int32{int32(s)}
		seen[s] = true
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, j := range g.Neighbors(int(i)) {
				if !seen[j] && !skip(int(j)) && label[j] == label[s] {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
	}
	return comps
}

// The supercontinent starts as one plate, plate 0, with the ocean plates
// round it; every plate is in one piece.
func TestTheSupercontinentIsOnePlate(t *testing.T) {
	for _, seed := range []string{"terra", "a", "b", "c"} {
		p := params()
		p.Seed = seed
		sc, pl := run(t, p)
		g := grid.Get(p.TectonicLevel)
		k := 1 + p.OceanicPlates
		if len(pl.Table) != k {
			t.Fatalf("%s: plate table has %d rows, want %d", seed, len(pl.Table), k)
		}
		inland := 0
		for i := 0; i < g.N; i++ {
			if int(pl.Plate[i]) >= k {
				t.Fatalf("%s: cell %d has plate %d", seed, i, pl.Plate[i])
			}
			if sc.Crust[i] == world.Continental && pl.Plate[i] != 0 {
				t.Fatalf("%s: continental cell %d is on plate %d", seed, i, pl.Plate[i])
			}
			if sc.Crust[i] == world.Oceanic && pl.Plate[i] == 0 {
				inland++ // a sea shut in by the land goes with it
			}
			if pl.Crust[i] != sc.Crust[i] || pl.Thickness[i] != sc.Thickness[i] || pl.Orogeny[i] != world.OroNone {
				t.Fatalf("%s: cell %d of the crust was changed: nothing has rifted yet", seed, i)
			}
		}
		if inland > g.N/50 {
			t.Fatalf("%s: %d cells of ocean floor are on the supercontinent's plate", seed, inland)
		}
		for id, row := range pl.Table {
			if row.ID != id || !row.Alive || row.Continental != (id == 0) || row.Cells == 0 {
				t.Fatalf("%s: bad plate row %+v", seed, row)
			}
		}
		// Ocean plates are whole; the supercontinent may come with islands.
		for id, c := range pieces(g, pl.Plate, k, func(i int) bool { return pl.Plate[i] == 0 }) {
			if id > 0 && c != 1 {
				t.Fatalf("%s: ocean plate %d has %d connected pieces", seed, id, c)
			}
		}
	}
}

// The supercontinent is welded out of as many blocks as asked for, each in
// one piece and none dwarfing the others: a block as big as half the
// continent could never be broken up.
func TestBlocksAreWholeAndOfLikeSize(t *testing.T) {
	for _, seed := range []string{"terra", "a", "b", "c"} {
		for _, k := range []int{1, 6, 12} {
			p := params()
			p.Seed = seed
			p.ContinentalPlates = k
			sc, pl := run(t, p)
			g := grid.Get(p.TectonicLevel)
			area := make([]float64, k+1)
			total := 0.0
			for i := 0; i < g.N; i++ {
				b := int(pl.Block[i])
				if (b != 0) != (sc.Crust[i] == world.Continental) || b > k {
					t.Fatalf("%s/%d: cell %d of crust %d has block %d", seed, k, i, sc.Crust[i], b)
				}
				if b != 0 {
					area[b] += float64(g.Area[i])
					total += float64(g.Area[i])
				}
			}
			// The main body of every block is one piece; islands off the
			// supercontinent go with the first block.
			for b := 1; b <= k; b++ {
				if share := area[b] / total * float64(k); share < 0.4 || share > 2.2 {
					t.Errorf("%s/%d: block %d holds %.2f of an even share of the supercontinent", seed, k, b, share)
				}
			}
			comps := pieces(g, pl.Block, k+1, func(i int) bool { return pl.Block[i] == 0 })
			for b := 2; b <= k; b++ {
				if comps[b] > 2 {
					t.Errorf("%s/%d: block %d is in %d pieces", seed, k, b, comps[b])
				}
			}
		}
	}
}

// Welds run round the old cratons, not through them: craton cores must sit
// on a weld far less often than ordinary continental crust.
func TestWeldsAvoidCratons(t *testing.T) {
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
			onWeld := false
			for _, j := range g.Neighbors(i) {
				if pl.Block[j] != 0 && pl.Block[j] != pl.Block[i] {
					onWeld = true
				}
			}
			switch {
			case sc.Craton[i] > 0.8:
				coreN++
				if onWeld {
					coreB++
				}
			case sc.Craton[i] < 0.2:
				plainN++
				if onWeld {
					plainB++
				}
			}
		}
	}
	core, plain := float64(coreB)/float64(coreN), float64(plainB)/float64(plainN)
	if core > 0.5*plain {
		t.Fatalf("craton cores on a weld %.3f of the time vs %.3f for plain crust", core, plain)
	}
}

// Ocean plates come in very different sizes, as Earth's do.
func TestOceanPlatesAreOfUnevenSize(t *testing.T) {
	ratio := 0.0
	seeds := []string{"terra", "a", "b", "c"}
	for _, seed := range seeds {
		p := params()
		p.Seed = seed
		_, pl := run(t, p)
		var cells []int
		for _, row := range pl.Table[1:] {
			cells = append(cells, row.Cells)
		}
		sort.Ints(cells)
		big, small := float64(cells[len(cells)-1]), float64(cells[0])
		t.Logf("%s: ocean plates of %v cells", seed, cells)
		if big < 2.5*small {
			t.Errorf("%s: the largest ocean plate is only %.1f times the smallest", seed, big/small)
		}
		ratio += big / small / float64(len(seeds))
	}
	if ratio < 4 {
		t.Fatalf("the largest ocean plate is on average %.1f times the smallest, want at least 4", ratio)
	}
}

// Nothing is aimed: the plates start at the rates the forces on them
// balance at. Ocean plates with old floor against the supercontinent sink
// under it, and so head for it; the supercontinent, pulled from every side,
// hardly moves.
func TestPlatesStartInBalance(t *testing.T) {
	for _, seed := range []string{"terra", "a", "b", "c"} {
		p := params()
		p.Seed = seed
		_, pl := run(t, p)
		fast, inward := 0, 0
		for _, row := range pl.Table {
			if row.SpeedCmYr < 0 || row.SpeedCmYr > p.SpeedMax+1e-9 {
				t.Fatalf("%s: plate %d moves at %v cm/yr, beyond the fastest slab's %v", seed, row.ID, row.SpeedCmYr, p.SpeedMax)
			}
			if math.Abs(row.Axis.Len()-1) > 1e-9 {
				t.Fatalf("%s: plate %d pole not unit", seed, row.ID)
			}
			if row.ID == 0 {
				if row.SpeedCmYr > 0.5*p.SpeedMax {
					t.Errorf("%s: the supercontinent starts out at %.1f cm/yr", seed, row.SpeedCmYr)
				}
				continue
			}
			if row.SpeedCmYr < 0.5*p.SpeedMax {
				continue
			}
			fast++
			toward := geo.Tangent(row.Centroid, pl.Center)
			if toward.Len() > 0.05 && row.Omega().Cross(row.Centroid).Dot(toward.Norm()) > 0 {
				inward++
			}
		}
		if fast < 2 {
			t.Errorf("%s: only %d ocean plates are pulled along by a slab", seed, fast)
		}
		if 3*inward < 2*fast {
			t.Errorf("%s: %d of the %d fast ocean plates head for the supercontinent", seed, inward, fast)
		}
	}
}

// The ocean round a supercontinent is old near the land and young at the
// ridges out in the ocean, and as deep as its age makes it.
func TestOceanFloorAgesTowardTheLand(t *testing.T) {
	p := params()
	sc, pl := run(t, p)
	g := grid.Get(p.TectonicLevel)
	var coast, ridge, nCoast, nRidge float64
	for i := 0; i < g.N; i++ {
		if pl.Crust[i] != world.Oceanic {
			continue
		}
		if pl.Age[i] < 0 || pl.Age[i] > maxOceanAge {
			t.Fatalf("ocean age %v", pl.Age[i])
		}
		if want := -world.OceanDepth(float64(pl.Age[i])); math.Abs(float64(pl.Elevation[i])-want) > 1 {
			t.Fatalf("ocean elevation %v does not follow the cooling model (%v)", pl.Elevation[i], want)
		}
		for _, j := range g.Neighbors(i) {
			if sc.Crust[j] == world.Continental {
				coast += float64(pl.Age[i])
				nCoast++
				break
			}
		}
		if pl.Age[i] == 0 {
			ridge++
		}
		nRidge++
	}
	if ridge == 0 {
		t.Fatal("no ridge anywhere in the ocean")
	}
	if mean := coast / nCoast; mean < 120 {
		t.Fatalf("the floor against the supercontinent is %.0f Myr old on average", mean)
	}
	_ = nRidge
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
