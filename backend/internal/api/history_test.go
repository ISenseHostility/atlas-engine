package api_test

import (
	"archive/zip"
	"bytes"
	"net/http"
	"strings"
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

	// The atlas of the past: a page of one era, which says when it shows the world.
	atlas := ts.URL + "/api/export/atlas?paper=a4&key=" + keys["history"]
	r, page := get(t, atlas+"&era=0&flags=1")
	if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Disposition"), "terra-parchment-a4-era0.svg") || !bytes.Contains(page, []byte("500 years ago")) {
		t.Fatalf("the page of era 0: %d, %q", r.StatusCode, r.Header.Get("Content-Disposition"))
	}
	if bytes.Contains(page, []byte(`id="roads"`)) {
		t.Error("the page of era 0 has roads")
	}
	// And every era in one ZIP, the oldest first and the map of today last.
	r, zipped := get(t, atlas+"&style=ink&era=all")
	if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Disposition"), "terra-ink-a4-eras.zip") {
		t.Fatalf("the pages of every era: %d, %q", r.StatusCode, r.Header.Get("Content-Disposition"))
	}
	zr, err := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 11 || zr.File[0].Name != "01-500-years-ago.svg" || zr.File[9].Name != "10-50-years-ago.svg" || zr.File[10].Name != "11-today.svg" {
		var names []string
		for _, f := range zr.File {
			names = append(names, f.Name)
		}
		t.Fatalf("the ZIP holds %v", names)
	}
	for _, bad := range []string{"&era=10", "&era=-1", "&era=old", "&era=0&style=diplomacy", "&era=all&style=swing"} {
		if r, _ := get(t, atlas+bad); r.StatusCode != 400 {
			t.Errorf("atlas%s answered %d", bad, r.StatusCode)
		}
	}
}
