package stages_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/rng"
	"planet/internal/stages"
	"planet/internal/stages/resources"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// computeAll runs every stage of a recipe, also one the final stage does not
// read.
func computeAll(ctx context.Context, r *pipeline.Runner, p pipeline.Params) error {
	for _, name := range r.Pipeline().Order() {
		if _, err := r.Compute(ctx, p, name); err != nil {
			return err
		}
	}
	return nil
}

// checkResources tests what must hold for the resources of any world: values
// in range, nothing on water, no soil under ice, the drawn kind and the stats
// as the fields say, and sites that are rich, spaced, sorted and within caps.
func checkResources(t *testing.T, out map[string]pipeline.Output, radiusKm float64) *world.Resources {
	t.Helper()
	rs := out["resources"].(*world.Resources)
	er := out["erosion"].(*world.Erosion)
	cl := out["climate"].(*world.Climate)
	hy := out["hydrology"].(*world.Hydrology)
	g := grid.Get(er.Level)
	if rs.Level != er.Level || len(rs.Ore) != g.N || len(rs.Coal) != g.N || len(rs.Salt) != g.N || len(rs.Soil) != g.N || len(rs.Kind) != g.N {
		t.Fatalf("resources at level %d with %d cells, the terrain at level %d with %d", rs.Level, len(rs.Kind), er.Level, g.N)
	}
	var land float64
	var by [5]float64
	for i := 0; i < g.N; i++ {
		v := [...]float32{rs.Ore[i], rs.Coal[i], rs.Salt[i], rs.Soil[i]}
		for k, x := range v {
			if !(x >= 0 && x <= 1) {
				t.Fatalf("cell %d: %s is %v", i, world.ResourceKeys[k+1], x)
			}
		}
		if er.Ocean[i] != 0 || hy.Lake[i] != 0 {
			if v != [4]float32{} || rs.Kind[i] != world.ResourceNone {
				t.Fatalf("water cell %d holds %v, kind %d", i, v, rs.Kind[i])
			}
			continue
		}
		if cl.Ice[i] > 0 && rs.Soil[i] != 0 {
			t.Fatalf("cell %d lies under ice but has soil %v", i, rs.Soil[i])
		}
		want := world.ResourceNone
		most := float32(0)
		for k, x := range v[:3] {
			if x >= resources.RichFrom && x > most {
				want, most = uint8(k+1), x
			}
		}
		if want == world.ResourceNone && rs.Soil[i] >= resources.SoilFrom {
			want = world.ResourceSoil
		}
		if rs.Kind[i] != want {
			t.Fatalf("cell %d holds %v and is drawn as %d, want %d", i, v, rs.Kind[i], want)
		}
		land += float64(g.Area[i])
		by[want] += float64(g.Area[i])
	}
	if len(rs.Stats.SharePct) != 4 || rs.Stats.Sites != len(rs.Sites) {
		t.Fatalf("stats %+v with %d sites", rs.Stats, len(rs.Sites))
	}
	for id := world.ResourceOre; id <= world.ResourceSoil; id++ {
		key := world.ResourceKeys[id]
		got, ok := rs.Stats.SharePct[key]
		want := 0.0
		if land > 0 {
			want = 100 * by[id] / land
		}
		if !ok || math.Abs(got-want) > 0.006 || got != math.Round(got*100)/100 {
			t.Fatalf("share of %s is %v, want %.4f rounded to two decimals", key, got, want)
		}
	}

	order := map[string]int{"ore": 0, "coal": 1, "salt": 2}
	metal := map[string]bool{"iron": true, "copper": true, "gold": true, "silver": true, "tin": true}
	count := map[string]int{}
	for k, s := range rs.Sites {
		rank, known := order[s.Kind]
		if !known {
			t.Fatalf("site %d is of kind %q", k, s.Kind)
		}
		count[s.Kind]++
		if s.Kind == "ore" && !metal[s.What] || s.Kind != "ore" && s.What != s.Kind {
			t.Fatalf("%s site %d yields %q", s.Kind, k, s.What)
		}
		i := int(s.Cell)
		if i < 0 || i >= g.N || er.Ocean[i] != 0 || hy.Lake[i] != 0 {
			t.Fatalf("%s site %d is not on land", s.Kind, k)
		}
		if f := rs.Field(uint8(rank + 1))[i]; f < resources.RichFrom {
			t.Fatalf("%s site %d stands on ground of richness %v", s.Kind, k, f)
		}
		if !(s.Richness > 0 && s.Richness <= 1) {
			t.Fatalf("%s site %d has richness %v", s.Kind, k, s.Richness)
		}
		lon, lat := geo.LonLat(g.Pos[i])
		if math.Abs(s.Lon-lon*180/math.Pi) > 1e-9 || math.Abs(s.Lat-lat*180/math.Pi) > 1e-9 {
			t.Fatalf("%s site %d at %v, %v is not where its cell is", s.Kind, k, s.Lon, s.Lat)
		}
		if k > 0 {
			prev := rs.Sites[k-1]
			before := order[prev.Kind] < rank || prev.Kind == s.Kind &&
				(prev.Richness > s.Richness || prev.Richness == s.Richness && prev.Cell < s.Cell)
			if !before {
				t.Fatalf("sites %d and %d are out of order: %+v, %+v", k-1, k, prev, s)
			}
		}
		for _, o := range rs.Sites[:k] {
			if o.Kind != s.Kind {
				continue
			}
			if d := geo.Dist(g.Pos[o.Cell], g.Pos[i]) * radiusKm; d < resources.SiteSpacingKm {
				t.Fatalf("two %s sites lie %.0f km apart", s.Kind, d)
			}
		}
	}
	for kind, n := range count {
		if n > resources.SiteCaps[kind] {
			t.Fatalf("%d %s sites, at most %d allowed", n, kind, resources.SiteCaps[kind])
		}
	}
	return rs
}

func TestResourcesLieOnLandInPatches(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "resources")
	rs := checkResources(t, out, p.RadiusKm())
	// An Earth-like world has some of everything, and none of it everywhere.
	for key, most := range map[string]float64{"ore": 15, "coal": 12, "salt": 8, "soil": 25} {
		if share := rs.Stats.SharePct[key]; share < 0.3 || share > most {
			t.Fatalf("%s is drawn on %v %% of the land: %v", key, share, rs.Stats.SharePct)
		}
	}
	kinds := map[string]int{}
	for _, s := range rs.Sites {
		kinds[s.Kind]++
	}
	if kinds["ore"] < 5 || kinds["coal"] < 3 || kinds["salt"] == 0 {
		t.Fatalf("sites: %v", kinds)
	}
	// Each field has rich cores and empty gaps: much of the land holds
	// nothing worth drawing, and some of it is as rich as can be. Fertile
	// soil is the commonest: across seeds 45–60% of the land is bare of it,
	// so it gets a lower bar than the others.
	er := out["erosion"].(*world.Erosion)
	hy := out["hydrology"].(*world.Hydrology)
	for id := world.ResourceOre; id <= world.ResourceSoil; id++ {
		poor, rich, land := 0, 0, 0
		for i, v := range rs.Field(id) {
			if er.Ocean[i] != 0 || hy.Lake[i] != 0 {
				continue
			}
			land++
			if v < 0.1 {
				poor++
			}
			if v > 0.8 {
				rich++
			}
		}
		bare := land / 2
		if id == world.ResourceSoil {
			bare = land * 2 / 5
		}
		if poor < bare || rich == 0 {
			t.Fatalf("%s: %d of %d land cells hold next to nothing and %d are rich", world.ResourceKeys[id], poor, land, rich)
		}
	}
}

func TestOreFollowsTheMountainBelts(t *testing.T) {
	out := stagetest.Run(t, stagetest.Small(), "resources")
	rs := out["resources"].(*world.Resources)
	dr := out["drift"].(*world.Drift)
	er := out["erosion"].(*world.Erosion)
	hy := out["hydrology"].(*world.Hydrology)
	g, tect := grid.Get(er.Level), grid.Get(dr.Level)
	var belt, plain, beltArea, plainArea float64
	for i := 0; i < g.N; i++ {
		if er.Ocean[i] != 0 || hy.Lake[i] != 0 {
			continue
		}
		// The drift's coarser grid, read at the tectonic cell nearest by.
		at := int32(i)
		if i >= tect.N {
			at = tect.Nearest(g.Pos[i])
		}
		a := float64(g.Area[i])
		switch o := dr.Orogeny[at]; {
		case o == world.OroAndean || o == world.OroCollision:
			belt, beltArea = belt+a*float64(rs.Ore[i]), beltArea+a
		case o == world.OroNone && dr.Crust[at] == world.Continental:
			plain, plainArea = plain+a*float64(rs.Ore[i]), plainArea+a
		}
	}
	if beltArea == 0 || plainArea == 0 {
		t.Fatalf("the small world has %v of mountain belt and %v of quiet continent", beltArea, plainArea)
	}
	if belt, plain = belt/beltArea, plain/plainArea; belt < 3*plain || belt < 0.05 {
		t.Fatalf("mean ore %v in the mountain belts and %v on the quiet continent", belt, plain)
	}
}

func TestClosedBasinsHoldSalt(t *testing.T) {
	out := stagetest.Run(t, stagetest.Small(), "resources")
	rs := out["resources"].(*world.Resources)
	er := out["erosion"].(*world.Erosion)
	hy := out["hydrology"].(*world.Hydrology)
	g := grid.Get(er.Level)
	basins, salty := 0, 0
	for i := 0; i < g.N; i++ {
		// The bottom of a closed basin: a lake cell that drains nowhere.
		if hy.Lake[i] == 0 || hy.Receiver[i] >= 0 {
			continue
		}
		shores := 0
		best := float32(0)
		for _, j := range g.Neighbors(i) {
			if er.Ocean[j] == 0 && hy.Lake[j] == 0 {
				shores++
				best = max(best, rs.Salt[j])
				if rs.Salt[j] <= 0 {
					t.Fatalf("cell %d beside the bottom of a closed basin holds no salt", j)
				}
			}
		}
		if shores == 0 {
			continue
		}
		basins++
		if best >= resources.RichFrom {
			salty++
		}
	}
	if basins == 0 {
		t.Skip("this small world has no closed basin; the stage's own tests build one")
	}
	if salty == 0 {
		t.Fatalf("none of the %d closed basins has salt worth drawing at its bottom", basins)
	}
}

func TestAbundanceDrawsMoreLand(t *testing.T) {
	base := stagetest.Small()
	scarce, plenty := base, base
	scarce.ResourceAbundance, plenty.ResourceAbundance = 0.5, 2
	pipe := stages.New()
	k0, k1 := pipe.Keys(base), pipe.Keys(plenty)
	for stage := range k0 {
		// The countries and the trade read the resources, and the history and the faiths the countries; nothing else does.
		downstream := stage == "countries" || stage == "trade1" || stage == "trade" || stage == "history" || stage == "faiths" || stage == "chronicle"
		if changed := k0[stage] != k1[stage]; !downstream && changed != (stage == "resources") {
			t.Fatalf("stage %s: key changed = %v after a change of abundance", stage, changed)
		}
	}
	few := checkResources(t, stagetest.Run(t, scarce, "resources"), base.RadiusKm())
	many := checkResources(t, stagetest.Run(t, plenty, "resources"), base.RadiusKm())
	for key, share := range many.Stats.SharePct {
		if less := few.Stats.SharePct[key]; share < 1.5*less || share <= 0 {
			t.Fatalf("%s is drawn on %v %% of the land at abundance 2 and %v %% at 0.5", key, share, less)
		}
	}
	if len(many.Sites) < len(few.Sites) {
		t.Fatalf("%d sites at abundance 2, %d at 0.5", len(many.Sites), len(few.Sites))
	}
}

func TestResourcesAreDeterministic(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "resources")
	st := resources.Stage{}
	run := func(p pipeline.Params) *world.Resources {
		o, err := st.Run(context.Background(), pipeline.NewInputs(out), p,
			rng.ForStage(p.MasterSeed(), st.Name(), st.Version()), func(float64, string) {})
		if err != nil {
			t.Fatal(err)
		}
		return o.(*world.Resources)
	}
	sum := func(o pipeline.Output) []byte {
		h := sha256.New()
		o.HashTo(h)
		return h.Sum(nil)
	}
	a, b := run(p), run(p)
	if !bytes.Equal(sum(a), sum(b)) || !bytes.Equal(sum(a), sum(out["resources"])) {
		t.Fatal("two runs of the same recipe give different resources")
	}
	if len(a.Sites) == 0 {
		t.Fatal("no sites to compare")
	}
	// On the same world another seed moves the patches, and with them the sites.
	q := p
	q.Seed = "another"
	c := run(q)
	if bytes.Equal(a.Kind, c.Kind) || bytes.Equal(sum(a), sum(c)) {
		t.Fatal("two seeds give the same resources")
	}
}

func TestResourcesComeBeforeCountries(t *testing.T) {
	at := map[string]int{}
	for k, name := range stages.New().Order() {
		at[name] = k + 1
	}
	if at["resources"] == 0 || at["resources"] != at["habitability"]+1 || at["countries"] != at["resources"]+1 {
		t.Fatalf("stage order: %v", stages.New().Order())
	}
	st, _ := stages.New().Stage("resources")
	if st.Version() != 1 {
		t.Fatalf("resources stage is at version %d", st.Version())
	}
	deps := map[string]bool{}
	for _, d := range st.Deps() {
		deps[d] = true
	}
	for _, d := range []string{"drift", "erosion", "climate", "hydrology", "biomes"} {
		if !deps[d] {
			t.Fatalf("the resources stage does not read %s: %v", d, st.Deps())
		}
	}
	if len(deps) != 5 {
		t.Fatalf("the resources stage reads %v", st.Deps())
	}
}
