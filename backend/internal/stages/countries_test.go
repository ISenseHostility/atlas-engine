package stages_test

import (
	"encoding/json"
	"math"
	"testing"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// checkCountries fails unless a countries output obeys the id and table
// rules for the world it was made from.
func checkCountries(t *testing.T, out map[string]pipeline.Output) *world.Countries {
	t.Helper()
	co := out["countries"].(*world.Countries)
	er := out["erosion"].(*world.Erosion)
	hy := out["hydrology"].(*world.Hydrology)
	g := grid.Get(co.Level)
	n := len(co.Table)
	if len(co.Country) != g.N || co.Level != er.Level {
		t.Fatalf("level %d with %d cells", co.Level, len(co.Country))
	}
	for i, id := range co.Country {
		water := er.Ocean[i] != 0 || hy.Lake[i] != 0
		if water != (id == world.CountryWater) {
			t.Fatalf("cell %d: water = %v but id %d", i, water, id)
		}
		if !water && int(id) > n && id != world.CountryUnclaimed {
			t.Fatalf("cell %d has id %d with %d countries", i, id, n)
		}
	}
	for i, c := range co.Table {
		if c.ID != i+1 || int(co.Country[c.Capital]) != c.ID {
			t.Fatalf("row %d: id %d, capital cell holds id %d", i, c.ID, co.Country[c.Capital])
		}
		if !(c.AreaKm2 > 0) || !(c.Habitability >= 0 && c.Habitability <= 1) || c.Color < 0 {
			t.Fatalf("country %d: %+v", c.ID, c)
		}
		if c.Name == "" || c.CapitalName == "" {
			t.Fatalf("country %d has no name or no capital name: %+v", c.ID, c)
		}
	}
	for i, a := range co.Country {
		if a == world.CountryWater || a == world.CountryUnclaimed {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if b := co.Country[j]; b != a && b != world.CountryWater && b != world.CountryUnclaimed && co.Table[a-1].Color == co.Table[b-1].Color {
				t.Fatalf("neighbours %d and %d share colour %d", a, b, co.Table[a-1].Color)
			}
		}
	}
	for i, c := range co.Cities {
		water := er.Ocean[c.Cell] != 0 || hy.Lake[c.Cell] != 0
		owner := int(co.Country[c.Cell])
		if owner == int(world.CountryUnclaimed) {
			owner = 0
		}
		if c.Name == "" || water || c.Country != owner {
			t.Fatalf("city %d: %+v (on water: %v, cell belongs to %d)", i, c, water, owner)
		}
	}
	// People: the densities add up to the setting, and nobody lives on water.
	people := 0.0
	for i, d := range co.Density {
		if d < 0 || (d > 0 && (er.Ocean[i] != 0 || hy.Lake[i] != 0)) {
			t.Fatalf("cell %d holds %v people per km²; water: %v", i, d, er.Ocean[i] != 0 || hy.Lake[i] != 0)
		}
		people += float64(d) * float64(g.Area[i]) * co.RadiusKm * co.RadiusKm
	}
	if len(co.Density) != g.N || (n > 0 && math.Abs(people-co.Stats.Population) > 0.001*co.Stats.Population) {
		t.Fatalf("the land holds %.0f people, the stats say %.0f", people, co.Stats.Population)
	}
	// Places: each has a kind and a name of its own, and stands on the right ground.
	names := map[string]bool{}
	for _, c := range co.Table {
		names[c.Name], names[c.CapitalName] = true, true
	}
	for _, c := range co.Cities {
		names[c.Name] = true
	}
	for _, f := range co.Features {
		sea, lake := er.Ocean[f.Cell] != 0, er.Ocean[f.Cell] == 0 && hy.Lake[f.Cell] != 0
		ok := false
		switch f.Kind {
		case world.PlaceOcean, world.PlaceSea:
			ok = sea
		case world.PlaceLake:
			ok = lake
		case world.PlaceRiver, world.PlaceRange, world.PlaceDesert, world.PlaceIsland, world.PlaceContinent:
			ok = !sea && !lake
		}
		if !ok || f.Name == "" || names[f.Name] || !(f.Size > 0) {
			t.Fatalf("place %+v (on sea: %v, on a lake: %v, name taken: %v)", f, sea, lake, names[f.Name])
		}
		names[f.Name] = true
	}
	// Cultures: water has none, every country speaks the culture of its capital.
	if len(co.Culture) != g.N || co.Stats.Cultures != len(co.Cultures) {
		t.Fatalf("%d culture cells, %d cultures, stats %d", len(co.Culture), len(co.Cultures), co.Stats.Cultures)
	}
	for i, c := range co.Culture {
		water := er.Ocean[i] != 0 || hy.Lake[i] != 0
		if water != (c == world.CultureWater) || (!water && c != world.CultureNone && int(c) > len(co.Cultures)) {
			t.Fatalf("cell %d: water = %v but culture %d of %d", i, water, c, len(co.Cultures))
		}
	}
	for _, c := range co.Cultures {
		if c.Name == "" || names[c.Name] {
			t.Fatalf("culture %+v (name taken: %v)", c, names[c.Name])
		}
		names[c.Name] = true
	}
	for _, c := range co.Table {
		if c.Culture != int(co.Culture[c.Origin]) {
			t.Fatalf("country %s speaks culture %d; its capital was generated in %d", c.Name, c.Culture, co.Culture[c.Origin])
		}
	}
	// Keys: every thing with a name has one, and no two the same.
	keys := map[string]bool{}
	key := func(k string) {
		if k == "" || keys[k] {
			t.Fatalf("key %q is empty or given twice", k)
		}
		keys[k] = true
	}
	for _, c := range co.Table {
		key(c.Key)
		key(c.CapitalKey)
		if c.Peak != nil {
			key(c.Peak.Key)
		}
	}
	for _, c := range co.Cities {
		key(c.Key)
	}
	for _, c := range co.Cultures {
		key(c.Key)
	}
	for _, f := range co.Features {
		key(f.Key)
		line := f.Kind == world.PlaceRiver || f.Kind == world.PlaceRange
		if !line && f.Path != nil || len(f.Path) == 1 || len(f.Path) > 40 {
			t.Fatalf("the %s %s runs along a path of %d points", f.Kind, f.Name, len(f.Path))
		}
		for _, p := range f.Path {
			if !(math.Abs(p[0]) <= 180 && math.Abs(p[1]) <= 90) {
				t.Fatalf("the %s %s runs through %v", f.Kind, f.Name, p)
			}
		}
	}
	for _, s := range co.Sights {
		key(s.Key)
	}
	// Sights: named, noted, and on the right ground.
	for _, s := range co.Sights {
		sea := er.Ocean[s.Cell] != 0
		wet := s.Kind == world.SightTrench || s.Kind == world.SightStrait
		if s.Name == "" || s.Note == "" || sea != wet {
			t.Fatalf("sight %+v (at sea: %v)", s, sea)
		}
	}
	if co.Stats.Sights != len(co.Sights) {
		t.Fatalf("stats count %d sights, the list has %d", co.Stats.Sights, len(co.Sights))
	}
	if co.Stats.Places != len(co.Features) {
		t.Fatalf("stats count %d places, the list has %d", co.Stats.Places, len(co.Features))
	}
	for _, r := range co.Roads {
		if len(r.Points) < 2 {
			t.Fatalf("a road of %d points", len(r.Points))
		}
	}
	if co.Stats.Cities != len(co.Cities) {
		t.Fatalf("stats count %d cities, the list has %d", co.Stats.Cities, len(co.Cities))
	}
	st := co.Stats
	if st.Countries != n || math.IsNaN(st.ClaimedPct) || st.ClaimedPct < 0 || st.ClaimedPct > 100 || st.SmallestKm2 > st.LargestKm2 {
		t.Fatalf("stats %+v with %d countries", st, n)
	}
	return co
}

func TestCountriesFollowTheWorld(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "countries")
	co := checkCountries(t, out)
	if n := len(co.Table); n < 2 || n > p.CountryCount {
		t.Fatalf("a default world should hold 2 to %d countries, got %d", p.CountryCount, n)
	}
	if co.Stats.ClaimedPct <= 0 {
		t.Fatalf("no land claimed: %+v", co.Stats)
	}
	// A seat the history passed over is a city of the country that holds it.
	if n := len(co.Cities); n == 0 || n > p.CityCount+p.CountryCount {
		t.Fatalf("a default world should hold up to %d cities, got %d", p.CityCount+p.CountryCount, n)
	}
	if co.Stats.Population != p.WorldPopulation*1e6 || len(co.Roads) == 0 || co.Stats.RoadKm <= 0 {
		t.Fatalf("a default world has people and roads: %+v", co.Stats)
	}
	kinds := map[string]int{}
	for _, f := range co.Features {
		kinds[f.Kind]++
	}
	// Whatever the seed, a default world has open sea, a large landmass, high ground and a great river.
	for _, kind := range []string{world.PlaceOcean, world.PlaceContinent, world.PlaceRange, world.PlaceRiver} {
		if kinds[kind] == 0 {
			t.Fatalf("a default world should have a named %s: %v", kind, kinds)
		}
	}
	if len(co.Cultures) < 2 || len(co.Cultures) > p.CultureCount {
		t.Fatalf("a default world should hold 2 to %d cultures, got %d", p.CultureCount, len(co.Cultures))
	}
	pinned := map[string]int{}
	for _, s := range co.Sights {
		pinned[s.Kind]++
	}
	if pinned[world.SightPeak] == 0 || pinned[world.SightDelta] == 0 {
		t.Fatalf("a default world should have its highest peak and a river mouth pinned: %v", pinned)
	}
	hb := out["habitability"].(*world.Habitability)
	// Ice has no score and stays unclaimed, but for the odd speck of a few
	// cells that tidying merges into the country around it.
	unscored, owned := 0, 0
	for i, id := range co.Country {
		if hb.Limit[i] == world.LimitUnscored {
			unscored++
			if id != world.CountryUnclaimed {
				owned++
			}
		}
	}
	if unscored == 0 {
		t.Fatal("a default world has ice sheets to leave unclaimed")
	}
	if owned > unscored/20 {
		t.Fatalf("%d of %d unscored (ice) cells belong to a country: only specks may", owned, unscored)
	}
}

// with returns the recipe with one setting replaced.
func with(t *testing.T, p pipeline.Params, key string, value float64) pipeline.Params {
	t.Helper()
	raw, _ := json.Marshal(p)
	var m map[string]any
	json.Unmarshal(raw, &m)
	m[key] = value
	raw, _ = json.Marshal(m)
	var q pipeline.Params
	if err := json.Unmarshal(raw, &q); err != nil {
		t.Fatal(err)
	}
	return q
}

func TestCountrySettingsChangeOnlyItsKey(t *testing.T) {
	// The map drawn first: where the history makes it, its settings are the
	// map's too (see TestHistoryMakesTheMap).
	base := classic()
	pipe := stages.New()
	k0 := pipe.Keys(base)
	if k0["countries"] == "" {
		t.Fatal("the pipeline has no countries stage")
	}
	// Hand edits are countries' alone too.
	edited := base
	edited.Edits = `{"names":{"c1":"Monora"}}`
	for stage, k := range pipe.Keys(edited) {
		if changed := k0[stage] != k; changed != (stage == "countries" || stage == "trade1" || stage == "trade" || stage == "history" || stage == "faiths" || stage == "chronicle") {
			t.Fatalf("stage %s: key changed = %v after a hand edit", stage, changed)
		}
	}
	// What the page showed when a link was copied travels with the recipe and draws nothing again.
	seen := base
	seen.View = "Ltides_D12_T750_C3_P12.5x-33.25"
	for stage, k := range pipe.Keys(seen) {
		if k0[stage] != k {
			t.Fatalf("stage %s: the view of a link changed its key", stage)
		}
	}
	settings := 0
	for _, spec := range pipeline.Schema() {
		if spec.Stage != "countries" || spec.Kind == "text" {
			continue
		}
		settings++
		// The monsters, the fantasy races, whether they are the world's own, how many kinds live in a place and the life made for the
		// world are told of a finished world and read by no stage: they draw nothing again.
		told := spec.Key == "monsters" || spec.Key == "fantasyRaces" || spec.Key == "madeRaces" || spec.Key == "speciesRichness" || spec.Key == "strangeLife"
		for _, v := range []float64{spec.Min, spec.Max} {
			k1 := pipe.Keys(with(t, base, spec.Key, v))
			for stage := range k0 {
				if changed := k0[stage] != k1[stage]; changed != (!told && (stage == "countries" || stage == "trade1" || stage == "trade" || stage == "history" || stage == "faiths" || stage == "chronicle")) {
					t.Fatalf("stage %s: key changed = %v after setting %s to %v", stage, changed, spec.Key, v)
				}
			}
		}
	}
	if settings != 23 {
		t.Fatalf("want 23 country settings, got %d", settings)
	}
}

func TestCountriesAtSettingExtremes(t *testing.T) {
	// "max, land left" keeps the default wilderness: at its maximum of 1 almost
	// no land can be claimed, and the other maxima would go untried.
	for _, end := range []string{"min", "max", "max, land left"} {
		p := stagetest.Small()
		for _, spec := range pipeline.Schema() {
			if spec.Stage != "countries" || spec.Kind == "text" || (end == "max, land left" && spec.Key == "wilderness") {
				continue
			}
			v := spec.Min
			if end != "min" {
				v = spec.Max
			}
			p = with(t, p, spec.Key, v)
		}
		co := checkCountries(t, stagetest.Run(t, p, "countries"))
		if end == "max, land left" && len(co.Table) < 20 {
			t.Fatalf("%s: only %d countries; the maxima are not being exercised", end, len(co.Table))
		}
	}
}
