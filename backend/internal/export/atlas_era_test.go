package export

import (
	"bytes"
	"strings"
	"testing"

	"planet/internal/world"
)

// pastOf is a history for the awkward world: each of its four countries is a
// province, and long ago one realm held the first two, another the third,
// and no one the fourth. A town stood then that is gone today.
func pastOf(co *world.Countries) *world.History {
	h := &world.History{Level: co.Level, Province: make([]int32, len(co.Country)), StepYears: 600}
	for i, id := range co.Country {
		switch id {
		case world.CountryWater:
			h.Province[i] = world.ProvinceWater
		case world.CountryUnclaimed:
			h.Province[i] = world.ProvinceNone
		default:
			h.Province[i] = int32(id) - 1
		}
	}
	for k, c := range co.Table {
		h.Provinces = append(h.Provinces, world.Province{Town: int32(100 + k), Name: c.CapitalName, Lon: 10 * float64(k), Lat: -5, Country: c.ID})
		h.Polities = append(h.Polities, world.Polity{ID: k + 1, Name: c.Name, Country: c.ID, Color: c.Color})
	}
	h.Polities = append(h.Polities, world.Polity{ID: 5, Name: "Old Realm", Color: 3, Empire: true, To: 0})
	h.Eras = []world.Era{
		{YearsAgo: 1200, Owner: []int{5, 5, 3, 0}, Towns: []float64{4000, 0, 900, 0},
			States: []world.EraState{{ID: 7, Polity: 5, Capital: 0, LabelLon: 3, LabelLat: -60, AreaKm2: 2e6, People: 5e5}, {ID: 2, Polity: 3, Capital: 2, LabelLon: -179, LabelLat: 17, AreaKm2: 1e6, People: 1e5}}},
		{YearsAgo: 0, Owner: []int{1, 2, 3, 4}, Towns: []float64{9000, 5000, 4000, 3000}},
	}
	h.Lost = []world.LostTown{{Name: "Gonehaven", Cell: 7, Lon: 12, Lat: -62, Province: 1, From: 0, To: 0, Peak: 3000},
		{Name: "Not Yet", Cell: 8, Lon: 14, Lat: -62, Province: 0, From: 1, To: 1, Peak: 500}}
	return h
}

func TestEraCountriesAreTheStatesOfThen(t *testing.T) {
	co := awkward().Countries
	h := pastOf(co)
	then, polities, err := EraCountries(co, h, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(then.Table) != 2 || then.Table[0].Name != "Old Realm" || then.Table[0].ID != 1 || then.Table[1].ID != 2 || len(polities) != 2 || polities[0] != 5 || polities[1] != 3 {
		t.Fatalf("table %+v, polities %v", then.Table, polities)
	}
	if c := then.Table[0]; c.CapitalName != "Seat1" || c.CapitalPopulation != 4000 || c.Population != 5e5 || c.Color != 3 {
		t.Errorf("the realm's row is %+v", c)
	}
	// The realm holds what are two countries today; the fourth is no one's.
	for i, id := range co.Country {
		want := uint8(world.CountryWater)
		switch id {
		case 1, 2:
			want = 1
		case 3:
			want = 2
		case 4, world.CountryUnclaimed:
			want = world.CountryUnclaimed
		}
		if then.Country[i] != want {
			t.Fatalf("cell %d of country %d is %d on the map of then, want %d", i, id, then.Country[i], want)
		}
	}
	// Towns: the lost one that stood, not the one founded later, and no town of a province not yet founded.
	var names []string
	for _, c := range then.Cities {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); got != "Gonehaven" {
		t.Errorf("the towns of then are %q", got)
	}
	if len(then.Roads)+len(then.Lanes)+len(then.Ports)+len(then.Deposits) != 0 || len(then.Features) != len(co.Features) {
		t.Error("the past has roads, lanes, ports or deposits, or lost the names of its seas")
	}
	if _, _, err := EraCountries(co, h, 2); err == nil {
		t.Error("an era the history does not have was drawn")
	}
	if got := EraWhen(h, 0); got != "1,200 years ago" {
		t.Errorf("when: %q", got)
	}
}

func TestAtlasOfThePast(t *testing.T) {
	aw := atlasWorld()
	h := pastOf(aw.Countries)
	then, _, err := EraCountries(aw.Countries, h, 0)
	if err != nil {
		t.Fatal(err)
	}
	past := *aw
	past.Countries, past.When = then, EraWhen(h, 0)
	for _, style := range []string{StyleParchment, StyleInk, StyleHex} {
		page, err := Atlas(&past, AtlasOptions{Style: style, Paper: "a4"})
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		ids, _ := wellFormed(t, page)
		if !bytes.Contains(page, []byte("1,200 years ago")) {
			t.Errorf("%s: the page does not say when it shows the world", style)
		}
		if ids["roads"] || ids["sea-routes"] {
			t.Errorf("%s: the page of the past has roads or sea routes", style)
		}
		if bytes.Contains(page, []byte(">Road<")) {
			t.Errorf("%s: the key explains roads the page does not have", style)
		}
		today, err := Atlas(aw, AtlasOptions{Style: style, Paper: "a4"})
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(today, []byte("years ago")) || !bytes.Contains(today, []byte(">Road<")) {
			t.Errorf("%s: the page of today speaks of the past, or its key leaves out the roads", style)
		}
	}
}
