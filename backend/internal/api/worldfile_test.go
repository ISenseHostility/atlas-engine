package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"

	"planet/internal/pipeline"
	"planet/internal/planetfile"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
)

func unzipWorld(t *testing.T, raw []byte) (map[string][]byte, planetfile.Manifest) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name], err = io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
	}
	var man planetfile.Manifest
	if err := json.Unmarshal(files["manifest.json"], &man); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	return files, man
}

// The .world file: everything generated, in one download, that opens again.
func TestExportWorldHoldsEverythingAndOpensAgain(t *testing.T) {
	a, _ := newServer(t)
	p := stagetest.Small()
	keys, events := runJob(t, a, p, stages.Final)
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	notes := `[{"lon":10,"lat":20,"title":"Here be dragons","text":"Seen from the ship."}]`
	r, file := get(t, a.URL+"/api/export?kind=world&key="+keys[stages.Final]+"&notes="+url.QueryEscape(notes))
	if r.StatusCode != 200 || !bytes.HasPrefix(file, []byte("PK")) {
		t.Fatalf("export: %d %s", r.StatusCode, file[:min(300, len(file))])
	}
	if !strings.Contains(r.Header.Get("Content-Disposition"), `.world"`) {
		t.Fatalf("should download as a .world file: %q", r.Header.Get("Content-Disposition"))
	}
	files, man := unzipWorld(t, file)
	if man.Format != planetfile.WorldFormat || man.Params.ImportID != "" {
		t.Fatalf("manifest: %q, import id %q", man.Format, man.Params.ImportID)
	}

	// Every stage of the pipeline, each under the key it has on the server.
	order := stages.New().Order()
	if len(man.Stages) != len(order) {
		t.Fatalf("%d stages in the file, %d in the pipeline", len(man.Stages), len(order))
	}
	for i, s := range man.Stages {
		if s.Name != order[i] || s.Key != keys[s.Name] || len(files[s.Data]) < 10 {
			t.Fatalf("stage %d: %+v", i, s)
		}
	}
	// The drift frames, though nobody asked for them.
	var drift struct {
		Frames struct {
			Count int `json:"count"`
		} `json:"frames"`
	}
	resp, body := get(t, a.URL+"/api/stages/"+keys["drift"]+"/manifest")
	if err := json.Unmarshal(body, &drift); err != nil || resp.StatusCode != 200 {
		t.Fatal(err)
	}
	if len(man.Frames) != drift.Frames.Count || drift.Frames.Count == 0 || len(files["frames/0001.bin"]) == 0 {
		t.Fatalf("%d frames in the file, the drift has %d", len(man.Frames), drift.Frames.Count)
	}

	// The documents: the same ones the other exports give.
	for _, name := range []string{"README.txt", "preview.png", "recipe.planet.json", "maps/heightmap.png", "maps/map.svg", "maps/map.geojson",
		"texts/gazetteer.html", "texts/gazetteer.md", "texts/history.md"} {
		if len(files[name]) == 0 {
			t.Errorf("%s is missing", name)
		}
	}
	listed := map[string]bool{}
	for _, f := range man.Files {
		listed[f.File] = true
		if f.About == "" {
			t.Errorf("%s has no line about it", f.File)
		}
	}
	for _, name := range []string{"texts/history.md", "maps/map.svg", "README.txt", "preview.png"} {
		if !listed[name] {
			t.Errorf("%s is not listed in the manifest", name)
		}
	}
	_, svg := get(t, a.URL+"/api/export/vector?format=svg&key="+keys[stages.Final])
	if !bytes.Equal(files["maps/map.svg"], svg) {
		t.Error("the map in the file is not the one the map export gives")
	}
	_, md := get(t, a.URL+"/api/export/gazetteer?format=md&key="+keys[stages.Final]+"&notes="+url.QueryEscape(notes))
	if !bytes.Equal(files["texts/gazetteer.md"], md) {
		t.Error("the gazetteer in the file is not the one the gazetteer export gives")
	}
	// The notes on screen come along, in the settings and in the book.
	if !strings.Contains(man.Params.Notes, "Here be dragons") || !bytes.Contains(files["texts/gazetteer.md"], []byte("Here be dragons")) {
		t.Error("the notes did not come along")
	}
	if p, _, err := planetfile.ReadRecipe(files["recipe.planet.json"]); err != nil || p.Seed != man.Seed {
		t.Errorf("the recipe in the file does not open: %v", err)
	}

	// A flag for every country and for every state that is gone.
	var countries struct {
		Table []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"table"`
	}
	var history struct {
		Polities []struct {
			Name    string `json:"name"`
			Country int    `json:"country"`
		} `json:"polities"`
		Eras []struct {
			Events []struct {
				Text string `json:"text"`
			} `json:"events"`
		} `json:"eras"`
	}
	if err := json.Unmarshal(files["countries/data.json"], &countries); err != nil || len(countries.Table) == 0 {
		t.Fatalf("countries/data.json: %v", err)
	}
	if err := json.Unmarshal(files["history/data.json"], &history); err != nil || len(history.Eras) == 0 {
		t.Fatalf("history/data.json: %v", err)
	}
	flags, past := 0, 0
	for name := range files {
		if strings.HasPrefix(name, "flags/countries/") {
			flags++
		}
		if strings.HasPrefix(name, "flags/states/") {
			past++
		}
	}
	gone := 0
	for _, st := range history.Polities {
		if st.Country == 0 {
			gone++
		}
	}
	if flags != len(countries.Table) || past != gone {
		t.Fatalf("%d country flags for %d countries, %d state flags for %d states of the past", flags, len(countries.Table), past, gone)
	}
	_, flag := get(t, a.URL+"/api/stages/"+keys["countries"]+"/flags/1.svg?w=240")
	if first := fmt.Sprintf("flags/countries/%03d-", countries.Table[0].ID); !func() bool {
		for name, data := range files {
			if strings.HasPrefix(name, first) {
				return bytes.Equal(data, flag)
			}
		}
		return false
	}() {
		t.Error("the first country's flag is not the one the app shows")
	}

	// The history in words tells what the history's data holds.
	text := string(files["texts/history.md"])
	told := 0
	for _, e := range history.Eras {
		for _, ev := range e.Events {
			if !strings.Contains(text, ev.Text) {
				t.Fatalf("texts/history.md leaves out %q", ev.Text)
			}
			told++
		}
	}
	if told == 0 || !strings.Contains(text, "## The states") || !strings.Contains(text, countries.Table[0].Name) {
		t.Fatalf("texts/history.md tells too little (%d events)", told)
	}

	// It opens on a cold server as a .planet does: the terrain is restored,
	// the rest is worked out again and comes out the same.
	b, _ := newServer(t)
	resp, raw := upload(t, b.URL+"/api/import", "world.world", file)
	if resp.StatusCode != 200 {
		t.Fatalf("import: %d %s", resp.StatusCode, raw)
	}
	var imp struct {
		Kind string              `json:"kind"`
		Plan pipeline.PlanResult `json:"plan"`
	}
	json.Unmarshal(raw, &imp)
	if imp.Kind != "full" || !imp.Plan.Cached["drift"] || !imp.Plan.Cached["surface"] || !imp.Plan.Cached["erosion"] || imp.Plan.Cached["climate"] {
		t.Fatalf("after import: %+v", imp.Plan.Cached)
	}
	if !strings.Contains(imp.Plan.Params.Notes, "Here be dragons") {
		t.Error("the notes were lost on the way back")
	}
	bkeys := imp.Plan.Keys
	if _, events = runJob(t, b, imp.Plan.Params, "biomes"); events[len(events)-1].Type != "finished" {
		t.Fatal("generation after import failed")
	}
	for _, e := range events {
		if e.Type == "started" && (e.Stage == "drift" || e.Stage == "erosion" || e.Stage == "surface") {
			t.Fatalf("stage %s was recomputed after opening a .world", e.Stage)
		}
	}
	for _, l := range [][2]string{{"erosion", "elevation"}, {"biomes", "biome"}} {
		_, x := get(t, a.URL+fmt.Sprintf("/api/stages/%s/layers/%s?size=256", keys[l[0]], l[1]))
		rb, y := get(t, b.URL+fmt.Sprintf("/api/stages/%s/layers/%s?size=256", bkeys[l[0]], l[1]))
		if rb.StatusCode != 200 || !bytes.Equal(x, y) {
			t.Fatalf("%s/%s differs after export → import", l[0], l[1])
		}
	}
}

// A world generated part of the way gives a .world of that part.
func TestExportWorldOfAnUnfinishedWorld(t *testing.T) {
	ts, _ := newServer(t)
	keys, events := runJob(t, ts, stagetest.Small(), "biomes")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	r, file := get(t, ts.URL+"/api/export?kind=world&key="+keys["biomes"])
	if r.StatusCode != 200 {
		t.Fatalf("export: %d %s", r.StatusCode, file[:min(300, len(file))])
	}
	files, man := unzipWorld(t, file)
	if last := man.Stages[len(man.Stages)-1].Name; last != "biomes" {
		t.Fatalf("the file runs through %s, the world through biomes", last)
	}
	if len(files["biomes/biome.bin"]) == 0 || len(files["maps/heightmap.png"]) == 0 {
		t.Fatal("the biomes or the heightmap are missing")
	}
	for _, name := range []string{"texts/gazetteer.md", "texts/history.md", "maps/map.svg", "countries/data.json"} {
		if _, ok := files[name]; ok {
			t.Errorf("%s is in the file of a world without countries", name)
		}
	}
	if _, _, err := planetfile.Read(bytes.NewReader(file), int64(len(file))); err != nil {
		t.Fatalf("it does not open: %v", err)
	}
	// Before there is terrain there is nothing to open again.
	if r, body := get(t, ts.URL+"/api/export?kind=world&key="+keys["drift"]); r.StatusCode != 409 {
		t.Fatalf("a .world of the drift alone: %d %s", r.StatusCode, body[:min(200, len(body))])
	}
}
