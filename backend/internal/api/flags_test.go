package api_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

func TestFlags(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.DriftSteps = 20
	keys, events := runJob(t, ts, p, "history")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}
	svg := func(stage string, id int, want int) string {
		t.Helper()
		resp, raw := get(t, ts.URL+"/api/stages/"+keys[stage]+"/flags/"+strconv.Itoa(id)+".svg?w=90")
		if resp.StatusCode != want {
			t.Fatalf("%s flag %d: status %d %s", stage, id, resp.StatusCode, raw)
		}
		if want == 200 && (resp.Header.Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(string(raw), "<svg") || !strings.Contains(string(raw), `width="90"`)) {
			t.Fatalf("%s flag %d: %s %s", stage, id, resp.Header.Get("Content-Type"), raw)
		}
		return string(raw)
	}
	var man struct {
		Countries []struct{ ID int } `json:"countries"`
	}
	resp, err := http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/manifest")
	getJSON(t, resp, err, &man)
	if len(man.Countries) < 2 {
		t.Fatalf("too few countries to compare flags: %d", len(man.Countries))
	}
	seen := map[string]bool{}
	for _, c := range man.Countries {
		seen[svg("countries", c.ID, 200)] = true
	}
	if len(seen) < len(man.Countries)*3/4 {
		t.Fatalf("%d countries share %d flags", len(man.Countries), len(seen))
	}
	// A state that lasts to the present flies its country's flag.
	var hist struct {
		History struct {
			Polities []struct {
				ID      int `json:"id"`
				Country int `json:"country"`
			} `json:"polities"`
		} `json:"history"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["history"] + "/manifest")
	getJSON(t, resp, err, &hist)
	for _, pol := range hist.History.Polities {
		f := svg("history", pol.ID, 200)
		if pol.Country > 0 && f != svg("countries", pol.Country, 200) {
			t.Fatalf("polity %d is country %d but flies another flag", pol.ID, pol.Country)
		}
	}
	svg("countries", len(man.Countries)+1, 404)
	svg("countries", 0, 400)
	svg("climate", 1, 404)
	_ = json.Valid
}
