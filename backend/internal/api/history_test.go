package api_test

import (
	"bytes"
	"net/http"
	"testing"

	"planet/internal/stages/stagetest"
)

// The history stage's manifest lists its eras with their states and events,
// and every era has a layer drawn like the country layer.
func TestHistoryManifestAndEraLayers(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.HistoryCenturies = 5
	keys, events := runJob(t, ts, p, "history")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}
	var m struct {
		Stage  string `json:"stage"`
		Layers []struct {
			Name string `json:"name"`
		} `json:"layers"`
		History struct {
			StepYears int `json:"stepYears"`
			Provinces []struct {
				Name    string `json:"name"`
				Country int    `json:"country"`
			} `json:"provinces"`
			Polities []struct {
				ID   int    `json:"id"`
				Name string `json:"name"`
			} `json:"polities"`
			Eras []struct {
				YearsAgo int `json:"yearsAgo"`
				States   []struct {
					ID     int `json:"id"`
					Polity int `json:"polity"`
				} `json:"states"`
				Events []struct {
					Kind string `json:"kind"`
					Text string `json:"text"`
				} `json:"events"`
			} `json:"eras"`
		} `json:"history"`
		Stats struct {
			Eras int `json:"eras"`
		} `json:"stats"`
	}
	resp, err := http.Get(ts.URL + "/api/stages/" + keys["history"] + "/manifest")
	getJSON(t, resp, err, &m)
	h := m.History
	if m.Stage != "history" || h.StepYears != 50 || len(h.Eras) != 11 || m.Stats.Eras != 10 || len(m.Layers) != 11 || m.Layers[0].Name != "era00" {
		t.Fatalf("manifest: stage %s, step %d, %d eras, stats %d, %d layers", m.Stage, h.StepYears, len(h.Eras), m.Stats.Eras, len(m.Layers))
	}
	if len(h.Provinces) == 0 || len(h.Polities) == 0 || h.Eras[0].YearsAgo != 500 || h.Eras[10].YearsAgo != 0 || len(h.Eras[0].Events) != 1 {
		t.Fatalf("history: %d provinces, %d polities, first era %+v", len(h.Provinces), len(h.Polities), h.Eras[0])
	}
	if r, png := get(t, ts.URL+"/api/stages/"+keys["history"]+"/layers/era03?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("era layer: %d", r.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["history"]+"/layers/era11?size=256"); r.StatusCode != 404 {
		t.Fatalf("an era past the last: %d", r.StatusCode)
	}
}
