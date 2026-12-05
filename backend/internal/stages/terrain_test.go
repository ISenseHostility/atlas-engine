package stages_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/biomes"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func TestSurfaceUpsamplesAndAddsDetail(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "surface")
	sf := out["surface"].(*world.Surface)
	dr := out["drift"].(*world.Drift)
	gs, gt := grid.Get(p.SurfaceLevel), grid.Get(p.TectonicLevel)
	if sf.Level != p.SurfaceLevel || len(sf.Elevation) != gs.N {
		t.Fatalf("surface has %d cells at level %d", len(sf.Elevation), sf.Level)
	}
	smooth := grid.Prolong(gt, gs, dr.Elevation)
	diff := 0.0
	for i := range smooth {
		diff += math.Abs(float64(sf.Elevation[i] - smooth[i]))
	}
	if diff /= float64(gs.N); diff > 700 || diff < 10 {
		t.Fatalf("surface differs from the upsampled drift terrain by %v m on average", diff)
	}
	q := p
	q.DetailAmplitude = 0
	flat := stagetest.Run(t, q, "surface")["surface"].(*world.Surface)
	// Roughness inside the continents, away from the coastal cliffs.
	rough := func(e []float32) float64 {
		s := 0.0
		for i := 0; i < gs.N; i++ {
			for _, j := range gs.Neighbors(i) {
				if flat.Elevation[i] > 0 && flat.Elevation[j] > 0 {
					s += math.Abs(float64(e[i] - e[j]))
				}
			}
		}
		return s
	}
	if rough(sf.Elevation) < 1.2*rough(flat.Elevation) {
		t.Fatal("detail amplitude does not add relief")
	}
}

func TestSeaLevelHitsLandPercent(t *testing.T) {
	for _, land := range []float64{20, 29, 45} {
		p := stagetest.Small()
		p.LandPct = land
		out := stagetest.Run(t, p, "sealevel")
		sl := out["sealevel"].(*world.SeaLevel)
		sf := out["surface"].(*world.Surface)
		if math.Abs(sl.LandFrac-land/100) > 0.001 {
			t.Fatalf("land %% target %v, got %v", land, 100*sl.LandFrac)
		}
		g := grid.Get(sf.Level)
		area := 0.0
		for i, e := range sf.Elevation {
			if msg := oceanMaskWrong(g, sf.Elevation, sl.SeaLevel, sl.Ocean, i); msg != "" {
				t.Fatalf("ocean mask disagrees with sea level at %d (%v m, sea %v): %s", i, e, sl.SeaLevel, msg)
			}
			if sl.Ocean[i] == 0 {
				area += float64(g.Area[i])
			}
		}
		if math.Abs(area/(4*math.Pi)-sl.LandFrac) > 1e-6 {
			t.Fatal("reported land fraction does not match the mask")
		}
		if sl.Basis == nil || sl.Basis.K < 1 || len(sl.Basis.Label) != grid.CellCount(sl.Basis.Level) {
			t.Fatalf("current basis missing: %+v", sl.Basis)
		}
	}
}

func pits(g *grid.Grid, e []float32, ocean []uint8) int {
	n := 0
	for i := 0; i < g.N; i++ {
		if ocean[i] == 1 {
			continue
		}
		low := true
		for _, j := range g.Neighbors(i) {
			if e[j] < e[i] {
				low = false
				break
			}
		}
		if low {
			n++
		}
	}
	return n
}

func TestErosionCarvesValleysAndKeepsLandPercent(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "erosion")
	er := out["erosion"].(*world.Erosion)
	sf := out["surface"].(*world.Surface)
	sl := out["sealevel"].(*world.SeaLevel)
	g := grid.Get(er.Level)
	if math.Abs(er.LandFrac-p.LandPct/100) > 0.001 {
		t.Fatalf("land %% after erosion %v", 100*er.LandFrac)
	}
	changed, lowered, filled, deltas := 0, 0.0, 0, 0
	for i := range er.Elevation {
		if sl.Ocean[i] == 1 {
			// Sediment may shoal the sea floor, but never above the old
			// surface, and nothing digs the sea floor out.
			switch d := er.Elevation[i] - sf.Elevation[i]; {
			case d < 0 || d > 0 && er.Elevation[i] > sl.SeaLevel-1:
				t.Fatalf("ocean cell %d went from %v to %v (sea level %v)", i, sf.Elevation[i], er.Elevation[i], sl.SeaLevel)
			case d > 0:
				deltas++
			}
			continue
		}
		// Count what was cut, not the net change: the basins that once
		// spilled are filled in, which can outweigh it.
		if d := float64(sf.Elevation[i] - er.Elevation[i]); d != 0 {
			changed++
			if d > 0 {
				lowered += d
			}
			if d < -1 {
				filled++
			}
		}
		if msg := oceanMaskWrong(g, er.Elevation, er.SeaLevel, er.Ocean, i); msg != "" {
			t.Fatalf("eroded ocean mask disagrees with the re-fitted sea level at %d: %s", i, msg)
		}
	}
	if changed == 0 || lowered <= 0 {
		t.Fatalf("erosion did nothing: %d cells changed, %v m cut", changed, lowered)
	}
	if filled == 0 || deltas == 0 {
		t.Fatalf("no sediment laid down: %d land cells filled, %d sea-floor cells built up", filled, deltas)
	}
	if before, after := pits(g, sf.Elevation, sl.Ocean), pits(g, er.Elevation, sl.Ocean); after*2 > before {
		t.Fatalf("pits before %d, after %d: erosion should drain most of them", before, after)
	}
	q := p
	q.ErosionIterations = 0
	same := stagetest.Run(t, q, "erosion")["erosion"].(*world.Erosion)
	for i := range same.Elevation {
		if same.Elevation[i] != sf.Elevation[i] {
			t.Fatal("zero iterations must leave the terrain untouched")
		}
	}
}

func TestEveryRiverEndsInOceanOrLake(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "hydrology")
	hy := out["hydrology"].(*world.Hydrology)
	er := out["erosion"].(*world.Erosion)
	g := grid.Get(hy.Level)
	if hy.Stats.Undrained != 0 {
		t.Fatalf("%d undrained land cells", hy.Stats.Undrained)
	}
	if len(hy.Rivers) == 0 || hy.Stats.Rivers != len(hy.Rivers) {
		t.Fatalf("rivers: %d (stats %+v)", len(hy.Rivers), hy.Stats)
	}
	for n, r := range hy.Rivers {
		if r.Order < 1 || len(r.Points) < 2 {
			t.Fatalf("river %d: order %d, %d points", n, r.Order, len(r.Points))
		}
		for _, pt := range r.Points {
			if pt[0] < -180 || pt[0] > 180 || pt[1] < -90 || pt[1] > 90 || pt[2] < 0 {
				t.Fatalf("river %d has a bad vertex %v", n, pt)
			}
		}
	}
	// Follow every land cell downstream: it must stop at the ocean or a lake.
	for i := 0; i < g.N; i++ {
		if er.Ocean[i] == 1 {
			continue
		}
		c, steps := int32(i), 0
		for er.Ocean[c] == 0 && hy.Lake[c] == 0 {
			c = hy.Receiver[c]
			if c < 0 {
				t.Fatalf("cell %d drains into a dead end", i)
			}
			if steps++; steps > g.N {
				t.Fatalf("cell %d drains in a loop", i)
			}
		}
	}
	// Each polyline's last vertex sits on water or on a larger river cell.
	ends := 0
	for _, r := range hy.Rivers {
		last := r.Points[len(r.Points)-1]
		c := g.Nearest(geo.FromLonLat(float64(last[0])*math.Pi/180, float64(last[1])*math.Pi/180))
		if er.Ocean[c] == 1 || hy.Lake[c] == 1 {
			ends++
		} else if float64(hy.Discharge[c]) < p.RiverThreshold {
			t.Fatalf("river ends on dry land at cell %d (discharge %v)", c, hy.Discharge[c])
		}
	}
	if ends == 0 {
		t.Fatal("no river reaches the sea or a lake")
	}
	q := p
	q.RiverThreshold *= 4
	fewer := stagetest.Run(t, q, "hydrology")["hydrology"].(*world.Hydrology)
	if fewer.Stats.RiverCells >= hy.Stats.RiverCells {
		t.Fatalf("a higher threshold must give fewer river cells: %d vs %d", fewer.Stats.RiverCells, hy.Stats.RiverCells)
	}
}

// Flat continental interiors used to come out of erosion with basins a
// thousand km across, which the water balance filled into lakes of 1-2.5 M
// km², several times the Caspian, and lakes covered 3-6 % of the land.
func TestNoInlandSeaSizedLakes(t *testing.T) {
	for _, seed := range []string{"terra", "aurora", "vesper"} {
		p := stagetest.Small()
		p.Seed = seed
		out := stagetest.Run(t, p, "hydrology")
		hy := out["hydrology"].(*world.Hydrology)
		g := grid.Get(hy.Level)
		km2 := p.RadiusKm() * p.RadiusKm()
		land, lakes, largest := 0.0, 0.0, 0.0
		seen := make([]bool, g.N)
		for s := 0; s < g.N; s++ {
			if hy.Ocean[s] != 0 {
				continue
			}
			land += float64(g.Area[s]) * km2
			if hy.Lake[s] == 0 || seen[s] {
				continue
			}
			area, stack := 0.0, []int32{int32(s)}
			seen[s] = true
			for len(stack) > 0 {
				i := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				area += float64(g.Area[i]) * km2
				for _, j := range g.Neighbors(int(i)) {
					if hy.Lake[j] != 0 && !seen[j] {
						seen[j] = true
						stack = append(stack, j)
					}
				}
			}
			lakes += area
			largest = max(largest, area)
		}
		if lakes > 0.02*land || largest > 6e5 {
			t.Errorf("%s: lakes cover %.1f%% of the land, the largest %.2f M km²", seed, 100*lakes/land, largest/1e6)
		}
	}
}

func TestBiomesClassifyEveryCell(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "biomes")
	bi := out["biomes"].(*world.Biomes)
	er := out["erosion"].(*world.Erosion)
	names := map[int]string{}
	for _, b := range bi.Table {
		names[b.ID] = b.Name
	}
	seen := map[uint8]bool{}
	sum := 0.0
	for _, s := range bi.Share {
		sum += s
	}
	if math.Abs(sum-1) > 1e-6 {
		t.Fatalf("biome shares sum to %v", sum)
	}
	for i, b := range bi.Biome {
		if _, ok := names[int(b)]; !ok {
			t.Fatalf("cell %d has unknown biome %d", i, b)
		}
		seen[b] = true
		water := b <= 3 // ocean, shelf and the two sea-ice biomes
		if water != (er.Ocean[i] == 1) {
			t.Fatalf("cell %d: ocean=%d but biome %q", i, er.Ocean[i], names[int(b)])
		}
	}
	if len(seen) < 8 {
		t.Fatalf("only %d distinct biomes on a default world", len(seen))
	}
}

func TestCustomBiomeTableChangesOnlyTheBiomeKey(t *testing.T) {
	p := stagetest.Small()
	pipe := stages.New()
	k0 := pipe.Keys(p)
	q := p
	q.BiomeTable = json.RawMessage(`{"version":1,"biomes":[{"id":7,"name":"Everything","color":"#ff0000","when":[]}]}`)
	k1 := pipe.Keys(q)
	if k0["biomes"] == k1["biomes"] || k0["hydrology"] != k1["hydrology"] {
		t.Fatal("the table hash must change the biome key and nothing upstream")
	}
	bi := stagetest.Run(t, q, "biomes")["biomes"].(*world.Biomes)
	for _, b := range bi.Biome {
		if b != 7 {
			t.Fatalf("custom table ignored: biome %d", b)
		}
	}
	bad := p
	bad.BiomeTable = json.RawMessage(`{"version":1,"biomes":[{"id":1,"name":"x","color":"#fff","when":[{"var":"nope","op":"<","value":1}]}]}`)
	if _, err := stagetest.Runner().Compute(context.Background(), bad, "biomes"); err == nil {
		t.Fatal("a table with an unknown variable must be rejected")
	}
	if _, err := biomes.ParseTable(biomes.DefaultTable()); err != nil {
		t.Fatalf("built-in table does not parse: %v", err)
	}
}

func TestWholePipelineIsDeterministic(t *testing.T) {
	p := stagetest.Small()
	p.DriftSteps = 20
	sum := func() []byte {
		r := pipeline.NewRunner(stages.New(), pipeline.NewCache(1<<30), 1, nil)
		if err := computeAll(context.Background(), r, p); err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		keys := r.Pipeline().Keys(p)
		for _, name := range r.Pipeline().Order() {
			e, ok := r.Cache().Get(keys[name])
			if !ok {
				t.Fatalf("stage %s missing", name)
			}
			e.Out.HashTo(h)
		}
		return h.Sum(nil)
	}
	if !bytes.Equal(sum(), sum()) {
		t.Fatal("two runs of the same recipe differ")
	}
}

// coastStats measures a world's shoreline: its length in cell edges, and how
// many of those edges lie exactly on a tectonic cell boundary's staircase
// (both cells nearest to different tectonic cells).
func coastStats(t *testing.T, detail float64) (edges int, land float64, keys map[string]string) {
	t.Helper()
	p := stagetest.Small()
	p.SurfaceLevel = 7
	p.CoastDetail = detail
	out := stagetest.Run(t, p, "sealevel")
	sl := out["sealevel"].(*world.SeaLevel)
	g := grid.Get(p.SurfaceLevel)
	for i := 0; i < g.N; i++ {
		for _, j := range g.Neighbors(i) {
			if int(j) > i && sl.Ocean[i] != sl.Ocean[j] {
				edges++
			}
		}
	}
	return edges, sl.LandFrac, stages.New().Keys(p)
}

func TestCoastlineDetailRoughensTheCoast(t *testing.T) {
	plain, landPlain, k0 := coastStats(t, 0)
	rough, landRough, k1 := coastStats(t, 1)
	if float64(rough) < 1.2*float64(plain) {
		t.Fatalf("coastline is %d cell edges long without detail and %d with full detail: no rougher", plain, rough)
	}
	// Each fit can miss by the size of a shut-in sea that floods at once.
	if math.Abs(landPlain-landRough) > 0.006 {
		t.Fatalf("coast detail changed the land share: %v vs %v", landPlain, landRough)
	}
	if k0["drift"] != k1["drift"] || k0["surface"] == k1["surface"] {
		t.Fatal("coast detail must rerun the surface stage and nothing before it")
	}
	found := false
	for _, s := range pipeline.Schema() {
		if s.Key == "coastDetail" {
			found = s.Stage == "surface" && s.Min == 0 && s.Max == 1
		}
	}
	if !found {
		t.Fatal("coastDetail is missing from the settings schema")
	}
}

// oceanMaskWrong says what is wrong with cell i of an ocean mask, or "": the
// ocean lies below sea level, and ground below sea level that stays land is
// a basin the ocean does not reach, so it has no ocean next to it.
func oceanMaskWrong(g *grid.Grid, elev []float32, sea float32, ocean []uint8, i int) string {
	if ocean[i] != 0 {
		if elev[i] >= sea {
			return "ocean above sea level"
		}
		return ""
	}
	if elev[i] < sea {
		for _, j := range g.Neighbors(i) {
			if ocean[j] != 0 {
				return "land below sea level next to the ocean"
			}
		}
	}
	return ""
}
