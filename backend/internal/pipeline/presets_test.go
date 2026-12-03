package pipeline

import (
	"encoding/json"
	"net/url"
	"reflect"
	"testing"
)

func TestPresetsOnlySetRealSettingsWithinRange(t *testing.T) {
	byKey := map[string]ParamSpec{}
	for _, s := range Schema() {
		byKey[s.Key] = s
	}
	seen := map[string]bool{}
	for _, pre := range Presets() {
		if pre.ID == "" || pre.Name == "" || pre.About == "" || seen[pre.ID] {
			t.Fatalf("preset %+v", pre)
		}
		seen[pre.ID] = true
		for key, v := range pre.Params {
			spec, ok := byKey[key]
			if !ok || spec.Kind == "text" {
				t.Fatalf("preset %s sets %q, which is not a numeric setting", pre.ID, key)
			}
			var f float64
			switch n := v.(type) {
			case int:
				f = float64(n)
			case float64:
				f = n
				if spec.Kind == "int" {
					t.Fatalf("preset %s gives the whole-number setting %s a float", pre.ID, key)
				}
			default:
				t.Fatalf("preset %s: %s is a %T", pre.ID, key, v)
			}
			if f < spec.Min || f > spec.Max {
				t.Fatalf("preset %s: %s = %v is outside %v…%v", pre.ID, key, f, spec.Min, spec.Max)
			}
			if def, _ := json.Marshal(spec.Default); string(def) == string(mustJSON(v)) {
				t.Fatalf("preset %s sets %s to its default", pre.ID, key)
			}
		}
	}
	if len(seen) < 5 {
		t.Fatalf("want at least five presets, got %d", len(seen))
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func TestQueryCarriesARecipeThereAndBack(t *testing.T) {
	if q := Defaults().Query(); q != "" {
		t.Fatalf("the default recipe should need no query, got %q", q)
	}
	p := Defaults()
	p.Seed = "tide & moon"
	p.LandPct = 8
	p.CountryCount = 14
	p.StarStrength = 0.92
	q := p.Query()
	if q != "seed=tide+%26+moon&landPct=8&starStrength=0.92&countryCount=14" {
		t.Fatalf("query %q", q)
	}
	values, err := url.ParseQuery(q)
	if err != nil {
		t.Fatal(err)
	}
	back, given := FromQuery(values)
	if !given || !reflect.DeepEqual(back, p) {
		t.Fatalf("read back %+v", back)
	}
}

func TestQueryIgnoresWhatIsNotASetting(t *testing.T) {
	values, _ := url.ParseQuery("utm_source=chat&landPct=lots&importId=abcdef0123456789&biomeTable=x")
	p, given := FromQuery(values)
	if given || !reflect.DeepEqual(p, Defaults()) {
		t.Fatalf("given=%v, recipe %+v", given, p)
	}
	// Out of range is clamped, as everywhere else.
	values, _ = url.ParseQuery("landPct=400&countryCount=3.7")
	p, given = FromQuery(values)
	if !given || p.LandPct != 95 || p.CountryCount != 4 {
		t.Fatalf("given=%v land %v countries %v", given, p.LandPct, p.CountryCount)
	}
}
