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
	if n := len(co.Cities); n == 0 || n > p.CityCount {
		t.Fatalf("a default world should hold up to %d cities, got %d", p.CityCount, n)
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
	base := stagetest.Small()
	pipe := stages.New()
	k0 := pipe.Keys(base)
	if k0["countries"] == "" {
		t.Fatal("the pipeline has no countries stage")
	}
	settings := 0
	for _, spec := range pipeline.Schema() {
		if spec.Stage != "countries" {
			continue
		}
		settings++
		for _, v := range []float64{spec.Min, spec.Max} {
			k1 := pipe.Keys(with(t, base, spec.Key, v))
			for stage := range k0 {
				if changed := k0[stage] != k1[stage]; changed != (stage == "countries") {
					t.Fatalf("stage %s: key changed = %v after setting %s to %v", stage, changed, spec.Key, v)
				}
			}
		}
	}
	if settings != 11 {
		t.Fatalf("want 11 country settings, got %d", settings)
	}
}

func TestCountriesAtSettingExtremes(t *testing.T) {
	// "max, land left" keeps the default wilderness: at its maximum of 1 almost
	// no land can be claimed, and the other maxima would go untried.
	for _, end := range []string{"min", "max", "max, land left"} {
		p := stagetest.Small()
		for _, spec := range pipeline.Schema() {
			if spec.Stage != "countries" || (end == "max, land left" && spec.Key == "wilderness") {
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
