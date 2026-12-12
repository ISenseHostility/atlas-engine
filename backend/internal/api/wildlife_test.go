package api_test

import (
	"bytes"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

// checkWildlife asks a world generated through its countries for its
// beasts and plants: all of them, those of a place and of a country, and
// the layer of the realms.
func checkWildlife(t *testing.T, ts *httptest.Server, keys map[string]string) {
	t.Helper()
	type species struct {
		ID                              int
		Name, Common, Kind, Use, People string
		Habitat                         string
		Plant, Monster                  bool
		Realms, Countries               []int
		AreaKm2                         float64
		Domestic, Hunted                bool
		Kept                            []int
	}
	type lair struct {
		ID, Species, Danger     int
		Name, Title, Tale, Ruin string
		Monster, Called         string
		Lon, Lat                float64
	}
	var all struct {
		Realms []struct {
			ID      int
			Name    string
			Sea     bool
			Species int
		}
		Habitats []struct{ Key, Name string }
		Species  []species
		Stock    []species
		Lairs    []lair
	}
	at := ts.URL + "/api/stages/" + keys["countries"] + "/wildlife"
	resp, err := http.Get(at)
	if resp != nil && !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("the bestiary is sent with Cache-Control %q", resp.Header.Get("Cache-Control"))
	}
	getJSON(t, resp, err, &all)
	if len(all.Realms) < 3 || len(all.Habitats) < 15 || len(all.Species) < 40 {
		t.Fatalf("the bestiary: %d realms, %d habitats, %d kinds", len(all.Realms), len(all.Habitats), len(all.Species))
	}
	for _, s := range all.Species {
		if s.Name == "" || s.Common == "" || s.Kind == "" || s.Use == "" || s.Habitat == "" || len(s.Realms) == 0 || s.Countries == nil {
			t.Fatalf("a kind is not whole: %+v", s)
		}
	}
	// The herds and crops the peoples keep, and the lairs of the monsters.
	if len(all.Stock) < 5 || len(all.Lairs) == 0 {
		t.Fatalf("%d herds and crops, %d lairs", len(all.Stock), len(all.Lairs))
	}
	for _, s := range all.Stock {
		if !s.Domestic || len(s.Kept) == 0 || s.Name == "" || s.Common == "" || s.Use == "" || (s.Kind != "herd" && s.Kind != "crop") || s.Realms == nil || s.Countries == nil {
			t.Fatalf("a herd or crop is not whole: %+v", s)
		}
	}
	for _, l := range all.Lairs {
		if l.Name == "" || l.Tale == "" || l.Monster == "" || !strings.HasPrefix(l.Title, "the ") || l.Species < 1 || l.Species > len(all.Species) || l.Danger < 2 {
			t.Fatalf("a lair is not whole: %+v", l)
		}
	}
	var tame struct {
		Stock []species
		Lairs []lair
	}
	resp, err = http.Get(at + "?monsters=0")
	getJSON(t, resp, err, &tame)
	if tame.Lairs == nil || len(tame.Lairs) != 0 || len(tame.Stock) != len(all.Stock) {
		t.Fatalf("without monsters: %d lairs, %d herds and crops of %d", len(tame.Lairs), len(tame.Stock), len(all.Stock))
	}
	// A place has the kinds of its realm and habitat; the sea has its own.
	var here struct {
		Lon, Lat       *float64
		Realm, Habitat string
		Species        []species
		Stock, Gone    []species
		Lairs          []lair
	}
	found, plants := 0, 0
	for lon := -170.0; lon < 180; lon += 20 {
		for lat := -70.0; lat <= 70; lat += 20 {
			here.Species, here.Stock, here.Gone, here.Lairs = nil, nil, nil, nil
			resp, err = http.Get(at + "?lon=" + ftoa(lon) + "&lat=" + ftoa(lat))
			getJSON(t, resp, err, &here)
			if here.Lon == nil || here.Realm == "" || here.Habitat == "" || here.Species == nil || here.Stock == nil || here.Gone == nil || here.Lairs == nil {
				t.Fatalf("at %v, %v: %+v", lon, lat, here)
			}
			for _, s := range here.Gone {
				if !s.Hunted {
					t.Fatalf("%s is hunted out at %v, %v and is not a kind people hunt", s.Common, lon, lat)
				}
			}
			for _, s := range here.Species {
				found++
				if s.Plant {
					plants++
				}
				if s.Habitat != here.Habitat {
					t.Fatalf("%s of %s at a place of %s", s.Name, s.Habitat, here.Habitat)
				}
			}
		}
	}
	if found < 100 || plants == 0 {
		t.Errorf("%d kinds met at the places asked, %d of them plants", found, plants)
	}
	// A country has the kinds of its land, the widest ranging first.
	var of struct {
		Country int
		Species []species
	}
	resp, err = http.Get(at + "?country=1")
	getJSON(t, resp, err, &of)
	if of.Country != 1 || len(of.Species) < 3 {
		t.Fatalf("country 1 has %d kinds", len(of.Species))
	}
	for _, bad := range []string{"country=x", "country=0", "lon=1", "lon=x&lat=2", "lon=0&lat=91"} {
		if r, _ := get(t, at+"?"+bad); r.StatusCode != 400 {
			t.Errorf("%s: status %d", bad, r.StatusCode)
		}
	}
	// The realms as a layer: every realm is somewhere on it.
	r, data := get(t, at+"/layer?size=256")
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("the realm layer: status %d, %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != 256 {
		t.Fatalf("the realm layer: %v", err)
	}
	seen := map[uint32]bool{}
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < 256; x++ {
			v, _, _, _ := img.At(x, y).RGBA()
			seen[v>>8] = true
		}
	}
	if len(seen) < len(all.Realms)-1 || seen[0] {
		t.Errorf("the realm layer shows %d ids of %d realms; none: %v", len(seen), len(all.Realms), seen[0])
	}
	if r, _ := get(t, at+"/layer?size=100"); r.StatusCode != 400 {
		t.Errorf("a layer of size 100: status %d", r.StatusCode)
	}

	// A world has monsters unless it is asked for without, and its beasts
	// and plants are the same either way.
	monsters := 0
	for _, s := range all.Species {
		if s.Monster {
			monsters++
			if s.Kind != "monster" || s.Plant {
				t.Errorf("the monster %s is a %s", s.Common, s.Kind)
			}
		}
	}
	plain := all
	plain.Species = nil
	resp, err = http.Get(at + "?monsters=0")
	getJSON(t, resp, err, &plain)
	if monsters < 20 || len(plain.Species) != len(all.Species)-monsters {
		t.Fatalf("%d monsters among %d kinds, and %d kinds without", monsters, len(all.Species), len(plain.Species))
	}
	for i, s := range plain.Species {
		if s.Monster || s.Name != all.Species[i].Name || s.Common != all.Species[i].Common {
			t.Fatalf("without monsters kind %d is %s (%s), with them %s (%s)", i+1, s.Name, s.Common, all.Species[i].Name, all.Species[i].Common)
		}
	}

	// A world has twice the kinds to a place it once had, unless it is
	// asked for with fewer or with more.
	few, most := all, all
	few.Species, most.Species = nil, nil
	resp, err = http.Get(at + "?kinds=1")
	getJSON(t, resp, err, &few)
	resp, err = http.Get(at + "?kinds=40")
	getJSON(t, resp, err, &most)
	if n := len(all.Species); len(few.Species) == 0 || 4*len(few.Species) > 3*n || 4*n > 3*len(most.Species) {
		t.Errorf("%d kinds at one to a place, %d as the world comes, %d at the most", len(few.Species), n, len(most.Species))
	}

	// The cultures are of several races, the humans among them, unless the
	// world is asked for without.
	var folk struct {
		Races []struct {
			Key, Name, Plural, Adjective, Stature, Homes, Known string
			Years                                               int
		}
		Peoples []struct {
			Culture    int
			Name, Race string
		}
	}
	folkAt := ts.URL + "/api/stages/" + keys["countries"] + "/peoples"
	resp, err = http.Get(folkAt)
	getJSON(t, resp, err, &folk)
	if len(folk.Peoples) < 2 || len(folk.Races) < 2 || folk.Races[0].Key != "human" {
		t.Fatalf("the peoples: %d cultures of %d races: %+v", len(folk.Peoples), len(folk.Races), folk.Peoples)
	}
	known := map[string]bool{}
	for _, r := range folk.Races {
		if r.Name == "" || r.Plural == "" || r.Adjective == "" || r.Stature == "" || r.Homes == "" || r.Known == "" || r.Years <= 0 {
			t.Errorf("a race is not whole: %+v", r)
		}
		known[r.Key] = true
	}
	for i, f := range folk.Peoples {
		if f.Culture != i+1 || f.Name == "" || !known[f.Race] {
			t.Errorf("people %d: %+v", i+1, f)
		}
	}
	// The history made this world's map, and the races had a hand in it:
	// they are the world's own, and asking for it without them changes nothing.
	races := len(folk.Races)
	folk.Races, folk.Peoples = nil, nil
	resp, err = http.Get(folkAt + "?races=0")
	getJSON(t, resp, err, &folk)
	if len(folk.Races) != races {
		t.Fatalf("asked for without its races, a world whose history made its map has %d of %d", len(folk.Races), races)
	}
}

// Where the map is drawn first the races are only told of it: the same
// world can be asked for as one of humans.
func TestRacesAreToldOfAMapDrawnFirst(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.FreeHistory = 0
	keys, events := runJob(t, ts, p, "countries")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}
	var folk struct {
		Races   []struct{ Key string }
		Peoples []struct{ Name, Race string }
	}
	resp, err := http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/peoples?races=0")
	getJSON(t, resp, err, &folk)
	if len(folk.Races) != 1 || folk.Races[0].Key != "human" || len(folk.Peoples) < 2 {
		t.Fatalf("a world of humans has %d races and %d peoples", len(folk.Races), len(folk.Peoples))
	}
	for _, f := range folk.Peoples {
		if f.Race != "human" {
			t.Errorf("%s are %s in a world of humans", f.Name, f.Race)
		}
	}
	// And as one with peoples of its own in place of those of the tales:
	// the same cultures, each race made for this world and whole.
	var own struct {
		Races []struct {
			Key, Name, Plural, Stature, Cradle, Senses, Diet, Breeding string
			Made                                                       bool
			Adaptations                                                []string
		}
		Peoples []struct{ Name, Race string }
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/peoples?races=2")
	getJSON(t, resp, err, &own)
	if len(own.Races) < 2 || own.Races[0].Key != "human" || len(own.Peoples) != len(folk.Peoples) {
		t.Fatalf("a world with peoples of its own has %d races and %d peoples", len(own.Races), len(own.Peoples))
	}
	known := map[string]bool{}
	for _, r := range own.Races[1:] {
		if !r.Made || !strings.HasPrefix(r.Key, "kin") || r.Name == "" || r.Stature == "" || r.Cradle == "" || r.Senses == "" || r.Diet == "" || r.Breeding == "" || len(r.Adaptations) == 0 {
			t.Errorf("a race made for the world is not whole: %+v", r)
		}
		known[r.Key] = true
	}
	others := 0
	for _, f := range own.Peoples {
		if f.Race != "human" {
			others++
			if !known[f.Race] {
				t.Errorf("%s are %q, a race the world does not list", f.Name, f.Race)
			}
		}
	}
	if others == 0 {
		t.Error("asked for peoples of its own, the world is one of humans")
	}
	// The book tells of them by name.
	_, book := get(t, ts.URL+"/api/export/gazetteer?format=md&races=2&key="+keys["countries"])
	if !strings.Contains(strings.ToLower(string(book)), own.Races[1].Plural) {
		t.Errorf("the book says nothing of the %s", own.Races[1].Plural)
	}
}
