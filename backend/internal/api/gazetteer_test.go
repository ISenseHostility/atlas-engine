package api_test

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

func TestGazetteerExport(t *testing.T) {
	ts, _ := newServer(t)
	recipe := stagetest.Small()
	recipe.Notes = `[{"lon":10,"lat":20,"title":"Dragon's lair","text":"Do not go."}]`
	keys, events := runJob(t, ts, recipe, "faiths")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	r, page := get(t, ts.URL+"/api/export/gazetteer?key="+keys["faiths"])
	if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("html: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	text := string(page)
	for _, want := range []string{"<section id=\"c1\">", "<svg", "Capital", "Climate at the capital", "Faith", "Exports",
		"Wealth", "<h2>Market towns</h2>", "<h2>Languages</h2>", " family",
		"History", "<h2>Calendar</h2>", " moon)", "<h2>Disasters</h2>", "<h2>Holy places</h2>", "Pilgrims of ", "<h2>Ruins</h2>", "<h2>Towns with a past</h2>",
		"<h2>Notes</h2>", "Dragon&#39;s lair", "Do not go."} {
		if !strings.Contains(text, want) {
			t.Errorf("the gazetteer lacks %q", want)
		}
	}
	// With the history and the chronicle cached, every country has its reign list and its harbours their tides.
	all, events := runJob(t, ts, recipe, "chronicle")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	_, full := get(t, ts.URL+"/api/export/gazetteer?key="+all["chronicle"])
	for _, want := range []string{"<summary>Its rulers (", "<dt>Ruler</dt>", " to rule it", "<h3>Tides at its harbours</h3>", " m from low water to high", "The rhythm of the tides", "<h2>Ruling houses</h2>"} {
		if !strings.Contains(string(full), want) {
			t.Errorf("the gazetteer of a world with a chronicle lacks %q", want)
		}
	}
	// And its lore, chapter by chapter.
	checkLore(t, ts, all, string(full))
	// The trade the gazetteer tells of is the last pass, which read the diplomacy: it says what the quarrels cost.
	for _, want := range []string{"<dt>Trade barred</dt>", "go a longer way round because of it", "closed by a quarrel over land"} {
		if !strings.Contains(string(full), want) {
			t.Errorf("the gazetteer of a finished world lacks %q", want)
		}
	}
	var last struct {
		Trade struct {
			Diplomatic bool `json:"diplomatic"`
			Closed     []struct {
				Ends   [2]int       `json:"ends"`
				Points [][2]float64 `json:"points"`
				Over   string       `json:"over"`
			} `json:"closed"`
			Stats struct {
				Rivalries   int `json:"rivalries"`
				ClosedRoads int `json:"closedRoads"`
			} `json:"stats"`
		} `json:"trade"`
	}
	resp, err := http.Get(ts.URL + "/api/stages/" + all["trade"] + "/manifest")
	getJSON(t, resp, err, &last)
	if !last.Trade.Diplomatic || len(last.Trade.Closed) == 0 || last.Trade.Stats.ClosedRoads != len(last.Trade.Closed) || len(last.Trade.Closed[0].Points) < 2 {
		t.Errorf("the manifest of the last trade: diplomatic %v, %d closed roads, stats %+v", last.Trade.Diplomatic, len(last.Trade.Closed), last.Trade.Stats)
	}
	var first struct {
		Trade struct {
			Diplomatic bool       `json:"diplomatic"`
			Closed     []struct{} `json:"closed"`
		} `json:"trade"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + all["trade1"] + "/manifest")
	getJSON(t, resp, err, &first)
	if first.Trade.Diplomatic || len(first.Trade.Closed) != 0 {
		t.Errorf("the trade of open borders is diplomatic: %+v", first.Trade)
	}
	if n := strings.Count(string(full), "<details class=\"reigns\">"); n < 3 {
		t.Errorf("%d countries have a reign list", n)
	}
	_, fullMD := get(t, ts.URL+"/api/export/gazetteer?format=md&key="+all["chronicle"])
	for _, want := range []string{"**Its rulers** (", "**Tides at its harbours**", " years ago", "## Beasts and plants", "- **Beasts:** the ", "- **Plants:** the ",
		"## Monsters", "- **Monsters:** the ", "## Peoples", "- **Race:** ", "**Humans**: ", "## Herds and crops", "- **Herds and crops:** ", "## Lairs", " First kept by the ",
		// What is in each capital, how the world writes, and what it sees in its stars.
		"- **Inns of ", "- **Shops of ", "- **Temples of ", "- **People of ", "## Writing", " Written by the ", "## The night sky", ": the figures of their kin, which they call ", " The pale band across the sky is "} {
		if !strings.Contains(string(fullMD), want) {
			t.Errorf("the Markdown gazetteer lacks %q", want)
		}
	}
	// Asked for without monsters, the book has none, nor their lairs. The
	// races had a hand in the history that made this map, and stay.
	_, plainMD := get(t, ts.URL+"/api/export/gazetteer?format=md&monsters=0&races=0&key="+all["chronicle"])
	if !strings.Contains(string(plainMD), "## Peoples") {
		t.Error("asked for without its races, the book of a world whose history made its map lost them")
	}
	for _, not := range []string{"## Monsters", "- **Monsters:** ", "## Lairs", "- **Lairs:** "} {
		if strings.Contains(string(plainMD), not) {
			t.Errorf("the plain Markdown gazetteer has %q", not)
		}
	}
	if !strings.Contains(string(plainMD), "## Beasts and plants") {
		t.Error("the plain Markdown gazetteer has no beasts and plants")
	}
	// The same chronicle colours the thematic pages of the atlas, and the climate the daily swing.
	for style, want := range map[string]string{"diplomacy": "In no bloc", "languages": "Languages: who speaks what", "swing": "The daily swing"} {
		r, svg := get(t, ts.URL+"/api/export/atlas?paper=a4&style="+style+"&key="+all["chronicle"])
		if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Disposition"), "-"+style+"-a4.svg") || !strings.Contains(string(svg), want) || !strings.Contains(string(svg), `<g id="theme"`) {
			t.Errorf("the %s page: status %d, %q, says %q: %v", style, r.StatusCode, r.Header.Get("Content-Disposition"), want, strings.Contains(string(svg), want))
		}
	}
	// And its ruins fill a column of the key to the hex map.
	_, keyCSV := get(t, ts.URL+"/api/export/hexkey?hexes=60&key="+all["chronicle"])
	hexes, err := csv.NewReader(bytes.NewReader(keyCSV)).ReadAll()
	if err != nil || len(hexes) < 2 {
		t.Fatalf("the hex key: %d rows, %v", len(hexes), err)
	}
	ruinCol, minorityCol := slices.Index(hexes[0], "ruin"), slices.Index(hexes[0], "minority")
	// With the whole world in the cache the tables know its hazards, quarrels and trade.
	var threatened, quarrelled, traded, told, alive, met int
	for _, row := range hexes[1:] {
		// The beasts of a hex are in its key, and now and then among its encounters.
		if k, e := slices.Index(hexes[0], "wildlife"), slices.Index(hexes[0], "encounters"); k >= 0 && e >= 0 && row[k] != "" {
			for _, kind := range strings.Split(row[k], "; ") {
				if strings.Contains(row[e], kind) {
					met++
					break
				}
			}
		}
		for col, n := range map[string]*int{"hazards": &threatened, "dispute": &quarrelled, "trade": &traded, "rumours": &told, "wildlife": &alive} {
			if k := slices.Index(hexes[0], col); k >= 0 && row[k] != "" {
				*n++
			}
		}
	}
	if threatened == 0 || traded == 0 || told == 0 {
		t.Errorf("of %d hexes %d are threatened, %d quarrelled over, %d on a trade route, %d have rumours", len(hexes)-1, threatened, quarrelled, traded, told)
	}
	if alive < (len(hexes)-1)*8/10 || met < alive/2 {
		t.Errorf("of %d hexes %d have beasts or plants, and in %d one of them is met", len(hexes)-1, alive, met)
	}
	var ruined, mixed int
	for _, row := range hexes[1:] {
		if ruinCol >= 0 && row[ruinCol] != "" {
			ruined++
		}
		if minorityCol >= 0 && row[minorityCol] != "" {
			mixed++
		}
	}
	if ruined == 0 || mixed == 0 {
		t.Errorf("the hex key of a world with a chronicle: %d hexes with a ruin, %d with a minority", ruined, mixed)
	}
	// Notes written after the world was drawn come with the request.
	_, later := get(t, ts.URL+"/api/export/gazetteer?key="+keys["faiths"]+"&notes="+url.QueryEscape(`[{"lon":1,"lat":2,"title":"A later pin"}]`))
	if !strings.Contains(string(later), "A later pin") || strings.Contains(string(later), "Do not go.") {
		t.Error("the gazetteer does not print the notes it was asked with")
	}
	if _, none := get(t, ts.URL+"/api/export/gazetteer?key="+keys["faiths"]+"&notes="); strings.Contains(string(none), "<h2>Notes</h2>") {
		t.Error("the gazetteer prints notes that were taken away")
	}
	if !strings.Contains(r.Header.Get("Content-Disposition"), "gazetteer.html") {
		t.Fatalf("download name %q", r.Header.Get("Content-Disposition"))
	}
	r, md := get(t, ts.URL+"/api/export/gazetteer?format=md&key="+keys["countries"])
	if r.StatusCode != 200 || !strings.Contains(string(md), "## ") {
		t.Fatalf("markdown: %d", r.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/export/gazetteer?format=pdf&key="+keys["faiths"]); r.StatusCode != 400 {
		t.Fatalf("a bad format answered %d", r.StatusCode)
	}
}
