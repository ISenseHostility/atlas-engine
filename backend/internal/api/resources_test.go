package api_test

import (
	"bytes"
	"net/http"
	"regexp"
	"testing"

	"planet/internal/pipeline"
	"planet/internal/stages/stagetest"
)

func TestResourcesManifestAndLayers(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.DriftSteps = 20
	keys, events := runJob(t, ts, p, "resources")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}

	var man struct {
		Stage    string  `json:"stage"`
		Level    int     `json:"level"`
		RadiusKm float64 `json:"radiusKm"`
		Layers   []struct {
			Name        string  `json:"name"`
			Format      string  `json:"format"`
			Min         float64 `json:"min"`
			Max         float64 `json:"max"`
			Categorical bool    `json:"categorical"`
		} `json:"layers"`
		Resources []struct {
			ID    int    `json:"id"`
			Key   string `json:"key"`
			Name  string `json:"name"`
			Color string `json:"color"`
		} `json:"resources"`
		Stats struct {
			SharePct map[string]float64 `json:"sharePct"`
			Sites    int                `json:"sites"`
		} `json:"stats"`
	}
	resp, err := http.Get(ts.URL + "/api/stages/" + keys["resources"] + "/manifest")
	getJSON(t, resp, err, &man)
	if man.Stage != "resources" || man.Level != pipeline.Normalize(p).SurfaceLevel || man.RadiusKm != p.RadiusKm() {
		t.Fatalf("resources manifest: %+v", man)
	}
	names := []string{"resource", "ore", "coal", "salt", "soil"}
	if len(man.Layers) != len(names) {
		t.Fatalf("resource layers: %+v", man.Layers)
	}
	for k, l := range man.Layers {
		scalar := k > 0
		if l.Name != names[k] || l.Categorical == scalar || scalar && (l.Format != "gray16" || l.Min != 0 || l.Max != 1) {
			t.Fatalf("layer %d: %+v", k, l)
		}
	}
	// The table the legend is drawn from: ids as in the resource layer.
	want := [][2]string{{"ore", "Metal ores"}, {"coal", "Coal"}, {"salt", "Salt"}, {"soil", "Fertile soil"}}
	if len(man.Resources) != len(want) {
		t.Fatalf("resource table: %+v", man.Resources)
	}
	colour := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	seen := map[string]bool{}
	for k, r := range man.Resources {
		if r.ID != k+1 || r.Key != want[k][0] || r.Name != want[k][1] || !colour.MatchString(r.Color) || seen[r.Color] {
			t.Fatalf("resource row %d: %+v", k, r)
		}
		seen[r.Color] = true
		if _, ok := man.Stats.SharePct[r.Key]; !ok {
			t.Fatalf("no share of the land for %s: %v", r.Key, man.Stats.SharePct)
		}
	}
	if len(man.Stats.SharePct) != 4 || man.Stats.SharePct["ore"] <= 0 || man.Stats.Sites <= 0 {
		t.Fatalf("resource stats: %+v", man.Stats)
	}
	for _, layer := range names {
		r, png := get(t, ts.URL+"/api/stages/"+keys["resources"]+"/layers/"+layer+"?size=256")
		if r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
			t.Fatalf("layer %s: %d", layer, r.StatusCode)
		}
		// Bit depth 8 for the ids, 16 for a richness; both greyscale.
		if depth := byte(16); layer == "resource" && png[24] != 8 || layer != "resource" && png[24] != depth || png[25] != 0 {
			t.Fatalf("layer %s: bit depth %d, colour type %d", layer, png[24], png[25])
		}
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["resources"]+"/layers/elevation"); r.StatusCode != 404 {
		t.Fatalf("elevation from the resources stage: %d, want 404", r.StatusCode)
	}
	// The schema lists the stage and its setting.
	var schema struct {
		Params []struct {
			Key   string `json:"key"`
			Stage string `json:"stage"`
		} `json:"params"`
		Stages []string `json:"stages"`
	}
	resp, err = http.Get(ts.URL + "/api/schema")
	getJSON(t, resp, err, &schema)
	at := map[string]int{}
	for k, s := range schema.Stages {
		at[s] = k + 1
	}
	if at["resources"] != at["habitability"]+1 || at["countries"] != at["resources"]+1 {
		t.Fatalf("stages: %v", schema.Stages)
	}
	listed := false
	for _, s := range schema.Params {
		listed = listed || s.Key == "resourceAbundance" && s.Stage == "resources"
	}
	if !listed {
		t.Fatal("the schema does not list resourceAbundance")
	}
}
