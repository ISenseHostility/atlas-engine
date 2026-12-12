package api_test

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

// What the history and the chronicle say beyond the borders: the towns and
// the people of each era, the towns that are gone, the rulers, and how the
// countries of today stand to each other.
func TestDeeperHistoryIsServed(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	keys, events := runJob(t, ts, p, "chronicle")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}
	var hist struct {
		History struct {
			Provinces []struct {
				Settled int `json:"settled"`
				Founded int `json:"founded"`
			} `json:"provinces"`
			Polities []struct {
				ID     int    `json:"id"`
				Name   string `json:"name"`
				Ruler  string `json:"ruler"`
				Reigns int    `json:"reigns"`
			} `json:"polities"`
			Eras []struct {
				Towns  []float64 `json:"towns"`
				People float64   `json:"people"`
				States []struct {
					Ruler string `json:"ruler"`
				} `json:"states"`
			} `json:"eras"`
			Lost []struct {
				Name string `json:"name"`
				From int    `json:"from"`
				To   int    `json:"to"`
			} `json:"lost"`
		} `json:"history"`
	}
	resp, err := http.Get(ts.URL + "/api/stages/" + keys["history"] + "/manifest")
	getJSON(t, resp, err, &hist)
	h := hist.History
	if len(h.Eras) < 3 || len(h.Lost) == 0 {
		t.Fatalf("%d eras, %d lost towns", len(h.Eras), len(h.Lost))
	}
	first, last := h.Eras[0], h.Eras[len(h.Eras)-1]
	if len(first.Towns) != len(h.Provinces) || first.People <= 0 || first.People >= last.People || first.States[0].Ruler == "" {
		t.Fatalf("the first era: %d towns for %d provinces, %v people (today %v), ruler %q", len(first.Towns), len(h.Provinces), first.People, last.People, first.States[0].Ruler)
	}
	for _, q := range h.Polities {
		if q.Ruler == "" || q.Reigns == 0 {
			t.Fatalf("polity %+v has no ruler", q)
		}
	}

	// The reign list of a state, the first ruler first.
	var reigns struct {
		Polity int    `json:"polity"`
		Name   string `json:"name"`
		Reigns []struct {
			Name         string `json:"name"`
			Title        string `json:"title"`
			FromYearsAgo int    `json:"fromYearsAgo"`
			ToYearsAgo   int    `json:"toYearsAgo"`
		} `json:"reigns"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["history"] + "/reigns?polity=1")
	getJSON(t, resp, err, &reigns)
	if n := len(reigns.Reigns); reigns.Polity != 1 || reigns.Name != h.Polities[0].Name || n != h.Polities[0].Reigns || reigns.Reigns[n-1].ToYearsAgo != 0 ||
		reigns.Reigns[n-1].Title+" "+reigns.Reigns[n-1].Name != h.Polities[0].Ruler {
		t.Fatalf("reigns of %s: %+v", h.Polities[0].Name, reigns)
	}
	for _, bad := range []string{"0", "x", fmt.Sprint(len(h.Polities) + 1)} {
		if r, _ := get(t, ts.URL+"/api/stages/"+keys["history"]+"/reigns?polity="+bad); r.StatusCode != 404 {
			t.Fatalf("reigns of polity %s: %d", bad, r.StatusCode)
		}
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/reigns?polity=1"); r.StatusCode != 400 {
		t.Fatalf("reigns from the countries stage: %d", r.StatusCode)
	}

	// Diplomacy: in the chronicle's manifest, and as a layer.
	var chron struct {
		Layers []struct {
			Name string `json:"name"`
		} `json:"layers"`
		Chronicle struct {
			Diplomacy struct {
				Relations []struct {
					A, B  int
					Kind  string   `json:"kind"`
					Why   []string `json:"why"`
					Score int      `json:"score"`
				} `json:"relations"`
				Disputes  []struct{ ID int } `json:"disputes"`
				Blocs     []struct{ Name string }
				Countries []struct {
					Text string `json:"text"`
				} `json:"countries"`
			} `json:"diplomacy"`
			Tongues struct {
				Countries []struct {
					Languages []struct {
						Culture int     `json:"culture"`
						Pct     float64 `json:"pct"`
					} `json:"languages"`
				} `json:"countries"`
				Dialects []struct {
					ID   int    `json:"id"`
					Name string `json:"name"`
				} `json:"dialects"`
				Minorities []struct {
					Name string `json:"name"`
				} `json:"minorities"`
			} `json:"tongues"`
		} `json:"chronicle"`
		Stats struct {
			Allies *int `json:"allies"`
		} `json:"stats"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["chronicle"] + "/manifest")
	getJSON(t, resp, err, &chron)
	d := chron.Chronicle.Diplomacy
	if len(d.Relations) == 0 || len(d.Countries) == 0 || d.Countries[0].Text == "" || len(d.Relations[0].Why) == 0 || chron.Stats.Allies == nil {
		t.Fatalf("diplomacy: %d relations, %d countries", len(d.Relations), len(d.Countries))
	}
	layers := map[string]bool{}
	for _, l := range chron.Layers {
		layers[l.Name] = true
	}
	if !layers["diplomacy"] || !layers["dialect"] {
		t.Fatalf("the chronicle lists the layers %v", layers)
	}
	// Who speaks what, and the layer of it.
	tg := chron.Chronicle.Tongues
	if len(tg.Countries) != len(d.Countries) || len(tg.Countries[0].Languages) == 0 || len(tg.Dialects) == 0 || tg.Dialects[0].ID != 1 || tg.Minorities == nil {
		t.Fatalf("tongues: %d countries, %d dialects", len(tg.Countries), len(tg.Dialects))
	}
	if r, png := get(t, ts.URL+"/api/stages/"+keys["chronicle"]+"/layers/dialect?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("dialect layer: %d", r.StatusCode)
	}
	if r, png := get(t, ts.URL+"/api/stages/"+keys["chronicle"]+"/layers/diplomacy?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("diplomacy layer: %d", r.StatusCode)
	}

	// The history has its wars and its mines, and what the disasters brought.
	var stats struct {
		Stats struct {
			Wars   int `json:"wars"`
			Mines  int `json:"mines"`
			Felled int `json:"felled"`
		} `json:"stats"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["history"] + "/manifest")
	getJSON(t, resp, err, &stats)
	if stats.Stats.Wars+stats.Stats.Mines == 0 {
		t.Fatalf("history stats %+v", stats.Stats)
	}

	// A town of a region has a street plan.
	var world struct {
		Countries []struct {
			Lon float64 `json:"lon"`
			Lat float64 `json:"lat"`
		} `json:"countries"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/manifest")
	getJSON(t, resp, err, &world)
	if len(world.Countries) == 0 {
		t.Fatal("the countries are not in the manifest")
	}
	body := fmt.Sprintf(`{"key":%q,"lon":%g,"lat":%g,"sizeKm":300,"size":512}`, keys["chronicle"], world.Countries[0].Lon, world.Countries[0].Lat)
	resp, err = http.Post(ts.URL+"/api/regions", "application/json", strings.NewReader(body))
	var reg struct {
		ID    string `json:"id"`
		Towns []struct {
			Name   string  `json:"name"`
			Wealth float64 `json:"wealth"`
		} `json:"towns"`
	}
	getJSON(t, resp, err, &reg)
	if reg.ID == "" || len(reg.Towns) == 0 || reg.Towns[0].Wealth <= 0 {
		t.Fatalf("region %+v", reg)
	}
	var plan struct {
		Name   string  `json:"name"`
		SizeM  float64 `json:"sizeM"`
		Note   string  `json:"note"`
		Blocks []struct {
			District string       `json:"district"`
			Points   [][2]float64 `json:"points"`
		} `json:"blocks"`
		Streets []struct{}     `json:"streets"`
		Wall    [][][2]float64 `json:"wall"`
		Shore   [][2]float64   `json:"shore"`
	}
	resp, err = http.Get(ts.URL + "/api/regions/" + reg.ID + "/towns/0/plan")
	getJSON(t, resp, err, &plan)
	if plan.Name != reg.Towns[0].Name || plan.SizeM <= 0 || len(plan.Blocks) == 0 || len(plan.Streets) == 0 || plan.Note == "" || plan.Wall == nil || plan.Shore == nil {
		t.Fatalf("plan of %s: %d blocks, %q", plan.Name, len(plan.Blocks), plan.Note)
	}
	if r, _ := get(t, ts.URL+"/api/regions/"+reg.ID+"/towns/999/plan"); r.StatusCode != 404 {
		t.Fatalf("the plan of a town that is not there answered %d", r.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/regions/"+reg.ID+"/towns/x/plan"); r.StatusCode != 400 {
		t.Fatalf("the plan of town x answered %d", r.StatusCode)
	}

	// The key to a hex map comes as CSV or as JSON, for the region and for the world.
	for _, at := range []string{"/api/regions/" + reg.ID + "/hexkey", "/api/export/hexkey?hexes=30&key=" + keys["countries"]} {
		sep := "?"
		if strings.Contains(at, "?") {
			sep = "&"
		}
		r, data := get(t, ts.URL+at)
		if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/csv") || !strings.HasSuffix(r.Header.Get("Content-Disposition"), `-hexkey.csv"`) {
			t.Fatalf("%s: %d %s %s", at, r.StatusCode, r.Header.Get("Content-Type"), r.Header.Get("Content-Disposition"))
		}
		table, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
		if err != nil || len(table) < 100 || table[0][0] != "hex" || !slices.Contains(table[0], "terrain") || !slices.Contains(table[0], "settlement") ||
			!slices.Contains(table[0], "ruin") || !slices.Contains(table[0], "minority") || !slices.Contains(table[0], "encounters") || !slices.Contains(table[0], "rumours") {
			t.Fatalf("%s: %d rows, %v", at, len(table), err)
		}
		// Every hex has its six encounters, in the CSV as in the JSON.
		if enc := table[1][slices.Index(table[0], "encounters")]; strings.Count(enc, " | ") != 5 {
			t.Fatalf("%s: the encounters of the first hex are %q", at, enc)
		}
		var key struct {
			Hexes []struct {
				Hex        string   `json:"hex"`
				Terrain    string   `json:"terrain"`
				Sights     []string `json:"sights"`
				Hazards    []string `json:"hazards"`
				Encounters []string `json:"encounters"`
				Rumours    []string `json:"rumours"`
				Weather    []string `json:"weather"`
			} `json:"hexes"`
			Columns map[string]string `json:"columns"`
		}
		resp, err = http.Get(ts.URL + at + sep + "format=json")
		getJSON(t, resp, err, &key)
		if len(key.Hexes) != len(table)-1 || key.Hexes[0].Hex != table[1][0] || key.Hexes[0].Terrain == "" || key.Hexes[0].Sights == nil || len(key.Columns) == 0 ||
			key.Columns["ruin"] == "" || key.Columns["minority"] == "" || key.Columns["encounters"] == "" {
			t.Fatalf("%s as JSON: %d hexes for %d rows", at, len(key.Hexes), len(table)-1)
		}
		for _, h := range key.Hexes {
			if len(h.Encounters) != 6 || h.Rumours == nil || h.Hazards == nil {
				t.Fatalf("%s: hex %s has %d encounters, rumours %v, hazards %v", at, h.Hex, len(h.Encounters), h.Rumours, h.Hazards)
			}
			// A die of weather for each of the four seasons.
			if len(h.Weather) != 4 || !strings.Contains(h.Weather[0], "(d6): 1") || !strings.Contains(h.Weather[3], "°C by day") {
				t.Fatalf("%s: the weather of hex %s is %q", at, h.Hex, h.Weather)
			}
		}
		// The same tables as a booklet, a heading a hex.
		r, booklet := get(t, ts.URL+at+sep+"format=md")
		if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/markdown") || !strings.HasSuffix(r.Header.Get("Content-Disposition"), `-hex-tables.md"`) ||
			!bytes.HasPrefix(booklet, []byte("# Hex tables of ")) || !bytes.Contains(booklet, []byte("\n6. ")) || !bytes.Contains(booklet, []byte("\n## ")) || !bytes.Contains(booklet, []byte("\nWeather:\n\n- ")) {
			t.Fatalf("%s as a booklet: %d %s %s", at, r.StatusCode, r.Header.Get("Content-Type"), r.Header.Get("Content-Disposition"))
		}
		if r, _ := get(t, ts.URL+at+sep+"format=xml"); r.StatusCode != 400 {
			t.Fatalf("%s as XML answered %d", at, r.StatusCode)
		}
	}
	for at, want := range map[string]int{
		"/api/regions/" + reg.ID + "/hexkey?hexKm=-3":            400,
		"/api/regions/nowhere/hexkey":                            404,
		"/api/export/hexkey?hexes=2&key=" + keys["countries"]:    400,
		"/api/export/hexkey?bbox=1,2,3&key=" + keys["countries"]: 400,
		"/api/export/hexkey?key=nothing":                         404,
	} {
		if r, _ := get(t, ts.URL+at); r.StatusCode != want {
			t.Errorf("%s answered %d, want %d", at, r.StatusCode, want)
		}
	}
}
