package drift

import (
	"context"
	"crypto/sha256"
	"math"
	"testing"
	"time"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/rng"
	"planet/internal/stages/plates"
	"planet/internal/stages/supercontinent"
	"planet/internal/world"
)

func upstream(t testing.TB, p pipeline.Params) *world.Plates {
	t.Helper()
	nop := func(float64, string) {}
	s1 := supercontinent.Stage{}
	sc, err := s1.Run(context.Background(), pipeline.NewInputs(nil), p, rng.ForStage(p.MasterSeed(), s1.Name(), s1.Version()), nop)
	if err != nil {
		t.Fatal(err)
	}
	s2 := plates.Stage{}
	pl, err := s2.Run(context.Background(), pipeline.NewInputs(map[string]pipeline.Output{"supercontinent": sc}), p,
		rng.ForStage(p.MasterSeed(), s2.Name(), s2.Version()), nop)
	if err != nil {
		t.Fatal(err)
	}
	return pl.(*world.Plates)
}

func runDrift(t testing.TB, p pipeline.Params, pl *world.Plates) *world.Drift {
	t.Helper()
	st := Stage{}
	out, err := st.Run(context.Background(), pipeline.NewInputs(map[string]pipeline.Output{"plates": pl}), p,
		rng.ForStage(p.MasterSeed(), st.Name(), st.Version()), func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	return out.(*world.Drift)
}

func params() pipeline.Params {
	p := pipeline.Defaults()
	p.TectonicLevel = 5
	return p
}

var cached *world.Drift
var cachedPlates *world.Plates

func defaultRun(t *testing.T) (*world.Plates, *world.Drift) {
	if cached == nil {
		p := params()
		cachedPlates = upstream(t, p)
		cached = runDrift(t, p, cachedPlates)
	}
	return cachedPlates, cached
}

func contFraction(g *grid.Grid, crust []uint8) float64 {
	a := 0.0
	for i, c := range crust {
		if c == world.Continental {
			a += float64(g.Area[i])
		}
	}
	return a / (4 * math.Pi)
}

func TestParticleCountStaysNearCellCount(t *testing.T) {
	_, d := defaultRun(t)
	n := float64(d.Stats.Cells)
	if float64(d.Stats.MinParticles) < 0.9*n || float64(d.Stats.MaxParticles) > 1.1*n {
		t.Fatalf("particles ranged %d…%d for %d cells (stats %+v)", d.Stats.MinParticles, d.Stats.MaxParticles, d.Stats.Cells, d.Stats)
	}
	if d.Stats.Spawned == 0 || d.Stats.Subducted == 0 {
		t.Fatalf("no crust created or destroyed: %+v", d.Stats)
	}
}

func TestContinentsDisperseAndCrustIsRoughlyConserved(t *testing.T) {
	pl, d := defaultRun(t)
	g := grid.Get(d.Level)
	before, after := contFraction(g, pl.Crust), contFraction(g, d.Crust)
	if after < 0.7*before || after > 1.1*before {
		t.Fatalf("continental fraction went %v -> %v", before, after)
	}
	spread := func(crust []uint8) float64 {
		s, w := 0.0, 0.0
		for i, c := range crust {
			if c == world.Continental {
				s += geo.Dist(g.Pos[i], pl.Center) * float64(g.Area[i])
				w += float64(g.Area[i])
			}
		}
		return s / w
	}
	if b, a := spread(pl.Crust), spread(d.Crust); a < 1.15*b {
		t.Fatalf("continents did not move apart: mean distance from the old centre %v -> %v", b, a)
	}
}

func TestBoundaryFeaturesAppear(t *testing.T) {
	_, d := defaultRun(t)
	var andean, collision, arc int
	maxCont, minOcean := float32(-1e9), float32(1e9)
	youngShallow := false
	for i := range d.Crust {
		switch d.Orogeny[i] {
		case world.OroAndean:
			andean++
		case world.OroCollision:
			collision++
		case world.OroIslandArc:
			arc++
		}
		if d.Crust[i] == world.Continental {
			maxCont = max(maxCont, d.Elevation[i])
		} else {
			minOcean = min(minOcean, d.Elevation[i])
			if d.Age[i] < 3 && d.Elevation[i] > -3300 {
				youngShallow = true
			}
			if d.Age[i] < 0 {
				t.Fatalf("negative ocean age at %d", i)
			}
		}
	}
	if andean == 0 {
		t.Fatal("no Andean margins")
	}
	if maxCont < 2500 {
		t.Fatalf("no mountains: highest continental cell is %v m", maxCont)
	}
	if minOcean > -6600 {
		t.Fatalf("no trenches: deepest ocean cell is %v m", minOcean)
	}
	if !youngShallow {
		t.Fatal("no shallow young crust: mid-ocean ridges are missing")
	}
	t.Logf("andean=%d collision=%d arc=%d maxCont=%.0f minOcean=%.0f stats=%+v", andean, collision, arc, maxCont, minOcean, d.Stats)
}

func TestMountainsSitOnConvergentMargins(t *testing.T) {
	_, d := defaultRun(t)
	g := grid.Get(d.Level)
	// Mean elevation of continental cells within two rings of a convergent
	// boundary must clearly exceed the continental mean elsewhere.
	near := make([]bool, g.N)
	for i := 0; i < g.N; i++ {
		if d.Boundary[i] != world.BoundConvergent {
			continue
		}
		near[i] = true
		for _, j := range g.Neighbors(i) {
			near[j] = true
			for _, k := range g.Neighbors(int(j)) {
				near[k] = true
			}
		}
	}
	var sn, nn, sf, nf float64
	for i := 0; i < g.N; i++ {
		if d.Crust[i] != world.Continental {
			continue
		}
		if near[i] {
			sn += float64(d.Elevation[i])
			nn++
		} else {
			sf += float64(d.Elevation[i])
			nf++
		}
	}
	if nn == 0 || nf == 0 {
		t.Fatalf("degenerate split near=%v far=%v", nn, nf)
	}
	if sn/nn < sf/nf+200 {
		t.Fatalf("convergent margins average %v m, interiors %v m", sn/nn, sf/nf)
	}
}

func TestFramesCoverTheRun(t *testing.T) {
	p := params()
	p.DriftSteps = 12
	p.SnapshotInterval = 4
	pl := upstream(t, p)
	var live []int
	st := Stage{}
	in := pipeline.NewInputs(map[string]pipeline.Output{"plates": pl})
	in.Frame = func(n int, myr float64, f any) {
		if _, ok := f.(*world.Frame); !ok {
			t.Errorf("frame %d has type %T", n, f)
		}
		live = append(live, n)
	}
	out, err := st.Run(context.Background(), in, p, rng.ForStage(p.MasterSeed(), st.Name(), st.Version()), func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	d := out.(*world.Drift)
	if len(d.Frames) != 4 || len(live) != 4 { // t=0 plus steps 4, 8, 12
		t.Fatalf("got %d frames, %d live", len(d.Frames), len(live))
	}
	if d.Frames[0].Myr != 0 || d.Frames[3].Myr != 24 {
		t.Fatalf("frame times %v … %v", d.Frames[0].Myr, d.Frames[3].Myr)
	}
	g := grid.Get(p.TectonicLevel)
	for _, f := range d.Frames {
		if len(f.Elevation) != g.N || len(f.Plate) != g.N || len(f.Crust) != g.N {
			t.Fatal("frame arrays have the wrong length")
		}
	}
	// The last frame is the final state.
	for i := range d.Elevation {
		if math.Abs(float64(d.Frames[3].Elevation[i])-float64(d.Elevation[i])) > 1 || d.Frames[3].Plate[i] != d.Plate[i] {
			t.Fatalf("last frame differs from the final fields at %d", i)
		}
	}
}

func TestDriftIsDeterministic(t *testing.T) {
	p := params()
	p.DriftSteps = 30
	pl := upstream(t, p)
	sum := func() [32]byte {
		h := sha256.New()
		runDrift(t, p, pl).HashTo(h)
		var out [32]byte
		copy(out[:], h.Sum(nil))
		return out
	}
	if sum() != sum() {
		t.Fatal("two identical runs differ")
	}
}

func TestCancelStopsBetweenSubsteps(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	ctx, cancel := context.WithCancel(context.Background())
	st := Stage{}
	steps := 0
	_, err := st.Run(ctx, pipeline.NewInputs(map[string]pipeline.Output{"plates": pl}), p,
		rng.ForStage(p.MasterSeed(), st.Name(), st.Version()), func(float64, string) {
			if steps++; steps == 3 {
				cancel()
			}
		})
	if err == nil {
		t.Fatal("cancelled run returned no error")
	}
	if steps > 6 {
		t.Fatalf("ran %d more steps after cancel", steps-3)
	}
}

func TestLevel6RunUnderAMinute(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	p := pipeline.Defaults()
	pl := upstream(t, p)
	t0 := time.Now()
	d := runDrift(t, p, pl)
	el := time.Since(t0)
	t.Logf("level 6, %.0f Myr: %s, stats %+v", d.Stats.TotalMyr, el, d.Stats)
	if el > time.Minute {
		t.Fatalf("200 Myr at level 6 took %s", el)
	}
	n := float64(d.Stats.Cells)
	if float64(d.Stats.MinParticles) < 0.9*n || float64(d.Stats.MaxParticles) > 1.1*n {
		t.Fatalf("particle count out of ±10%%: %+v", d.Stats)
	}
}

// Island height scales how far hotspot and island-arc volcanoes build. At 0
// nothing volcanic may reach the surface; at the top of the range there must
// be clear islands, and none higher than the cap.
func TestIslandHeightRaisesVolcanicIslands(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	peaks := func(k float64) (above int, top float32) {
		q := p
		q.IslandHeight = k
		d := runDrift(t, q, pl)
		top = -1e9
		for i := range d.Crust {
			if d.Crust[i] != world.Oceanic {
				continue
			}
			top = max(top, d.Elevation[i])
			if d.Elevation[i] > 300 { // a fixed mark; real sea level is fitted later and is usually higher
				above++
			}
		}
		return above, top
	}
	none, topNone := peaks(0)
	if none != 0 || topNone > 0 {
		t.Fatalf("island height 0: %d ocean cells above +300 m, highest %v m", none, topNone)
	}
	low, _ := peaks(1)
	many, topMany := peaks(3)
	if many < 8 || many <= low {
		t.Fatalf("island height 3 gives %d ocean cells above +300 m (height 1 gives %d)", many, low)
	}
	if topMany > 4500 {
		t.Fatalf("an island reached %v m, above the cap", topMany)
	}
}
