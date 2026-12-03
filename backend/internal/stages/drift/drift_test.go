package drift

import (
	"context"
	"crypto/sha256"
	"math"
	"sort"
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

// landmasses counts the connected pieces of continental crust holding over
// 1% of it, and gives the largest piece's share.
func landmasses(g *grid.Grid, crust []uint8) (pieces int, largest float64) {
	seen := make([]bool, g.N)
	total := 0.0
	var areas []float64
	for s := 0; s < g.N; s++ {
		if crust[s] != world.Continental || seen[s] {
			continue
		}
		a := 0.0
		stack := []int32{int32(s)}
		seen[s] = true
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			a += float64(g.Area[i])
			for _, j := range g.Neighbors(int(i)) {
				if crust[j] == world.Continental && !seen[j] {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
		total += a
		areas = append(areas, a)
	}
	for _, a := range areas {
		if a > 0.01*total {
			pieces++
		}
		largest = math.Max(largest, a/total)
	}
	return pieces, largest
}

// Every plate turns about a fixed pole, and the plates stage aims every
// continent straight away from the supercontinent: all those paths meet on
// the far side of the planet, so without reorganising the continents gather
// there again. With it they stay apart.
func TestContinentsDoNotGatherAgain(t *testing.T) {
	p := params()
	p.ContinentalPlates = 14
	p.CratonCount = 6
	p.DriftSteps = 150 // 300 Myr
	pl := upstream(t, p)
	g := grid.Get(p.TectonicLevel)

	off := p
	off.PlateReorg = 0
	_, gathered := landmasses(g, runDrift(t, off, pl).Crust)

	d := runDrift(t, p, pl)
	pieces, largest := landmasses(g, d.Crust)
	t.Logf("after %v Myr: %d landmasses, largest %.0f%% of the crust (%.0f%% without reorganising); stats %+v",
		d.Stats.TotalMyr, pieces, 100*largest, 100*gathered, d.Stats)
	if pieces < 4 || largest > 0.5 {
		t.Fatalf("the continents gathered again: %d landmasses, the largest holding %.0f%% of the crust", pieces, 100*largest)
	}
	if gathered < largest+0.15 {
		t.Fatalf("without reorganising the largest landmass holds %.0f%%, with it %.0f%%: the test no longer shows the regathering", 100*gathered, 100*largest)
	}
}

// A plate reorganisation rifts the oversized plates in two; the new plates
// get rows in the plate table, and every plate id on the map has a row.
func TestReorganisationRiftsBigPlates(t *testing.T) {
	p := params()
	p.ContinentalPlates, p.OceanicPlates = 2, 2
	p.DriftSteps = 60 // 120 Myr
	p.PlateReorg = 40
	pl := upstream(t, p)
	d := runDrift(t, p, pl)
	if d.Stats.Reorgs != 2 {
		t.Fatalf("%d reorganisations in %v Myr, want 2", d.Stats.Reorgs, d.Stats.TotalMyr)
	}
	if d.Stats.PlateSplits == 0 || len(d.Table) != len(pl.Table)+d.Stats.PlateSplits {
		t.Fatalf("%d splits, plate table %d rows from %d", d.Stats.PlateSplits, len(d.Table), len(pl.Table))
	}
	cells := make([]int, len(d.Table))
	for i, id := range d.Plate {
		if int(id) >= len(d.Table) {
			t.Fatalf("cell %d is on plate %d, past the table's %d rows", i, id, len(d.Table))
		}
		cells[id]++
	}
	for id, row := range d.Table {
		if row.ID != id || row.Cells != cells[id] || row.Alive != (cells[id] > 0) {
			t.Fatalf("row %d: %+v, %d cells on the map", id, row, cells[id])
		}
	}
	born := 0
	for _, row := range d.Table[len(pl.Table):] {
		if row.Alive {
			born++
		}
	}
	if born == 0 {
		t.Fatal("no plate born in a rift survives")
	}
}

// Two plates that touch only slow toward a common motion; they fuse only
// once they have pressed together for sutureMyr.
func TestBriefContactDoesNotSuture(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	s := newSim(pl, p, rng.ForStage(p.MasterSeed(), "drift", 0))
	s.omega[1] = s.omega[0] // already moving together: only the contact time is missing
	cell := int32(0)
	elapsed := 0.0
	for dt := 1.0; elapsed < sutureMyr-2*dt; elapsed += dt {
		s.pairs = []pairEvent{{a: 0, b: 1, count: 5, cell: cell}}
		s.feedback(dt)
		if !s.alive[0] || !s.alive[1] {
			t.Fatalf("plates sutured after %v Myr of contact", elapsed+dt)
		}
	}
	for k := 0; k < 4; k++ {
		s.pairs = []pairEvent{{a: 0, b: 1, count: 5, cell: cell}}
		s.feedback(1)
	}
	if s.alive[0] && s.alive[1] {
		t.Fatalf("plates still apart after %v Myr pressed together", elapsed+4)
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
	p.PlateReorg = 20 // two reorganisations, with their rifts and random headings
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

// Continental crust settles at the height its thickness holds up: relief
// above it wears away, a shortfall floats back up, and a mountain root
// wears thinner.
func TestCrustSettlesToItsThickness(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	s := newSim(pl, p, rng.ForStage(p.MasterSeed(), "drift", 0))
	var high, low, root int32 = -1, -1, -1
	for i := range s.crust {
		if s.crust[i] != world.Continental {
			continue
		}
		switch {
		case high < 0:
			high = int32(i)
		case low < 0:
			low = int32(i)
		case root < 0:
			root = int32(i)
		}
	}
	if root < 0 {
		t.Fatal("not enough continental crust")
	}
	s.thick[high], s.elev[high] = 35, 4000
	s.thick[low], s.elev[low] = 35, -500
	s.thick[root], s.elev[root] = 60, 3000
	for k := 0; k < 600; k++ {
		s.ageAndErode(1)
	}
	iso := float32(world.CrustElevation(35))
	if d := s.elev[high] - iso; d < 0 || d > 100 {
		t.Errorf("a range on 35 km of crust is %v m above what the crust holds up after 600 Myr", d)
	}
	if d := iso - s.elev[low]; d < 0 || d > 1 {
		t.Errorf("sunken crust is %v m short of what it holds up after 600 Myr", d)
	}
	if s.thick[root] > rootKm+1 || s.thick[root] < rootKm {
		t.Errorf("a 60 km root is %v km thick after 600 Myr, want about %v", s.thick[root], rootKm)
	}
}

// New ocean floor next to a continent stretches its edge thin and sinks it;
// stretching the same margin again changes nothing.
func TestNewOceanStretchesTheMargin(t *testing.T) {
	p := params()
	pl := upstream(t, p)
	s := newSim(pl, p, rng.ForStage(p.MasterSeed(), "drift", 0))
	g := s.g
	// An ocean cell beside thick continental crust.
	born := int32(-1)
	for c := 0; c < g.N && born < 0; c++ {
		if s.crust[c] != world.Oceanic {
			continue
		}
		for _, j := range g.Neighbors(c) {
			if s.crust[j] == world.Continental {
				born = int32(c)
				break
			}
		}
	}
	if born < 0 {
		t.Fatal("no coast")
	}
	for i := range s.thick {
		if s.crust[i] == world.Continental {
			s.thick[i] = 40
			s.elev[i] = float32(world.CrustElevation(40))
		}
	}
	s.stretch([]int32{born})
	thinned := 0
	for _, j := range g.Neighbors(int(born)) {
		if s.crust[j] != world.Continental {
			continue
		}
		if s.thick[j] > 30 {
			t.Errorf("the continental cell next to new ocean floor is still %v km thick", s.thick[j])
		}
		if d := float64(s.elev[j]) - world.CrustElevation(float64(s.thick[j])); math.Abs(d) > 1 {
			t.Errorf("the stretched edge stands %v m off what its crust holds up", d)
		}
		thinned++
	}
	if thinned == 0 {
		t.Fatal("nothing next to the new ocean floor")
	}
	far := 0
	for c := 0; c < g.N; c++ {
		if s.crust[c] == world.Continental && geo.Dist(g.Pos[c], g.Pos[born])*s.radiusKm > 3*world.MarginWidthKm {
			if s.thick[c] != 40 {
				t.Fatalf("cell %d far inland was thinned to %v km", c, s.thick[c])
			}
			far++
		}
	}
	if far == 0 {
		t.Fatal("no crust far inland to check")
	}
	before := append([]float32(nil), s.thick...)
	elev := append([]float32(nil), s.elev...)
	s.stretch([]int32{born})
	for i := range before {
		if s.thick[i] != before[i] || s.elev[i] != elev[i] {
			t.Fatalf("stretching twice changed cell %d", i)
		}
	}
}

// Continents are not bowls: the crust far from any ocean floor stands higher
// than the crust at the margins.
func TestInteriorsStandAboveMargins(t *testing.T) {
	_, d := defaultRun(t)
	g := grid.Get(d.Level)
	radiusKm := params().RadiusKm()
	dist := make([]float64, g.N)
	var queue []int32
	for i := range dist {
		dist[i] = math.Inf(1)
		if d.Crust[i] == world.Oceanic {
			dist[i] = 0
			queue = append(queue, int32(i))
		}
	}
	for k := 0; k < len(queue); k++ {
		i := queue[k]
		o := int(g.NbrOff[i])
		for n, j := range g.Neighbors(int(i)) {
			if nd := dist[i] + float64(g.Dist[o+n])*radiusKm; nd < dist[j] {
				dist[j] = nd
				queue = append(queue, j)
			}
		}
	}
	median := func(lo, hi float64) (float32, int) {
		var v []float32
		for i := range dist {
			if d.Crust[i] == world.Continental && dist[i] >= lo && dist[i] < hi {
				v = append(v, d.Elevation[i])
			}
		}
		if len(v) == 0 {
			return 0, 0
		}
		sort.Slice(v, func(a, b int) bool { return v[a] < v[b] })
		return v[len(v)/2], len(v)
	}
	margin, nm := median(0, 300)
	inland, ni := median(800, math.Inf(1))
	if nm == 0 || ni == 0 {
		t.Fatalf("no margins (%d cells) or interiors (%d cells) to compare", nm, ni)
	}
	if inland < margin+150 {
		t.Fatalf("interiors stand at %v m, margins at %v m: the interiors should be higher", inland, margin)
	}
}
