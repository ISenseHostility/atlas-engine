package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

// The world as map tiles: a ZIP with the whole pyramid, the page that shows
// it, the lines and names to draw over it and the files that describe it.
func TestTilesExport(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	keys, events := runJob(t, ts, p, "countries")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	unpack := func(at string) map[string][]byte {
		t.Helper()
		r, data := get(t, ts.URL+at)
		if r.StatusCode != 200 || r.Header.Get("Content-Type") != "application/zip" || !strings.Contains(r.Header.Get("Content-Disposition"), "terra-tiles.zip") {
			t.Fatalf("%s: %d %s %s", at, r.StatusCode, r.Header.Get("Content-Type"), r.Header.Get("Content-Disposition"))
		}
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{}
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			files[f.Name], _ = io.ReadAll(rc)
			rc.Close()
			if len(files[f.Name]) == 0 {
				t.Errorf("%s is empty", f.Name)
			}
		}
		return files
	}
	files := unpack("/api/export/tiles?zoom=2&key=" + keys["countries"])
	tiles := 0
	for name, data := range files {
		if !strings.HasPrefix(name, "tiles/") {
			continue
		}
		tiles++
		img, kind, err := image.Decode(bytes.NewReader(data))
		if err != nil || kind != "jpeg" || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
			t.Fatalf("%s: a %s, %v", name, kind, err)
		}
	}
	// 1 + 4 + 16, each where a web map looks for it.
	if tiles != 21 || files["tiles/0/0/0.jpg"] == nil || files["tiles/2/3/3.jpg"] == nil || files["tiles/2/4/0.jpg"] != nil {
		t.Fatalf("%d tiles", tiles)
	}
	// The sea and the land differ: the middle of the world is not one colour.
	whole, _, _ := image.Decode(bytes.NewReader(files["tiles/0/0/0.jpg"]))
	seen := map[uint32]bool{}
	for x := 0; x < 256; x += 8 {
		for y := 32; y < 224; y += 8 {
			r, g, b, _ := whole.At(x, y).RGBA()
			seen[(r>>12)<<8|(g>>12)<<4|b>>12] = true
		}
	}
	if len(seen) < 8 {
		t.Errorf("the tile of the whole world has %d colours", len(seen))
	}
	page := string(files["index.html"])
	for _, want := range []string{"<title>terra</title>", "leaflet@1.9.4", `src="map.js"`, "tiles/{z}/{x}/{y}.", "maxNativeZoom: W.maxZoom"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	js := string(files["map.js"])
	if !strings.HasPrefix(js, "window.ATLAS_MAP = {") || !strings.HasSuffix(js, "};\n") {
		t.Fatalf("map.js starts %q", js[:min(len(js), 40)])
	}
	var data struct {
		Name    string `json:"name"`
		Format  string `json:"format"`
		MaxZoom int    `json:"maxZoom"`
		Lines   struct {
			Features []struct {
				Properties map[string]any `json:"properties"`
			} `json:"features"`
		} `json:"lines"`
		Names []struct {
			Kind, Name string
			Lon, Lat   float64
		} `json:"names"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(js, "window.ATLAS_MAP = "), ";\n")), &data); err != nil {
		t.Fatal(err)
	}
	if data.Name != "terra" || data.Format != "jpg" || data.MaxZoom != 2 {
		t.Errorf("map.js is of %q, %s, zoom %d", data.Name, data.Format, data.MaxZoom)
	}
	lines, names := map[string]int{}, map[string]int{}
	for _, f := range data.Lines.Features {
		lines[f.Properties["kind"].(string)]++
	}
	for _, n := range data.Names {
		names[n.Kind]++
		if n.Name == "" || n.Lon < -180 || n.Lon > 180 || n.Lat < -90 || n.Lat > 90 {
			t.Errorf("a name of the map: %+v", n)
		}
	}
	if lines["border"] == 0 || lines["river"] == 0 || len(lines) > 3 || names["country"] == 0 || names["capital"] == 0 || names["place"] == 0 {
		t.Errorf("over the tiles: lines %v, names %v", lines, names)
	}
	var tj struct {
		TileJSON string    `json:"tilejson"`
		Tiles    []string  `json:"tiles"`
		MaxZoom  int       `json:"maxzoom"`
		Scheme   string    `json:"scheme"`
		Bounds   []float64 `json:"bounds"`
	}
	if err := json.Unmarshal(files["tiles.json"], &tj); err != nil || tj.TileJSON != "3.0.0" || len(tj.Tiles) != 1 || tj.Tiles[0] != "tiles/{z}/{x}/{y}.jpg" || tj.MaxZoom != 2 || tj.Scheme != "xyz" || len(tj.Bounds) != 4 {
		t.Errorf("tiles.json: %+v, %v", tj, err)
	}
	var style struct {
		Version int `json:"version"`
		Sources map[string]struct {
			Type  string   `json:"type"`
			Tiles []string `json:"tiles"`
		} `json:"sources"`
		Layers []map[string]any `json:"layers"`
	}
	if err := json.Unmarshal(files["style.json"], &style); err != nil || style.Version != 8 || style.Sources["world"].Type != "raster" || len(style.Layers) != 1 {
		t.Errorf("style.json: %+v, %v", style, err)
	}
	if readme := string(files["README.txt"]); !strings.Contains(readme, "21 tiles, JPG: zoom 0 to 2") || !strings.Contains(readme, "L.tileLayer('tiles/{z}/{x}/{y}.jpg'") {
		t.Errorf("the README: %s", readme)
	}

	// As PNG, and by the key of an earlier stage of the same world.
	exact := unpack("/api/export/tiles?zoom=1&format=png&key=" + keys["biomes"])
	if _, kind, err := image.Decode(bytes.NewReader(exact["tiles/1/1/1.png"])); err != nil || kind != "png" || len(exact) != 5+5 {
		t.Errorf("a png tile is a %s, one of %d files: %v", kind, len(exact), err)
	}
	if !strings.Contains(string(exact["map.js"]), `"format":"png"`) || !strings.Contains(string(exact["style.json"]), "{y}.png") {
		t.Error("the files beside png tiles name another kind")
	}
	for at, want := range map[string]int{
		"/api/export/tiles?zoom=7&key=" + keys["countries"]:     400,
		"/api/export/tiles?zoom=x&key=" + keys["countries"]:     400,
		"/api/export/tiles?format=gif&key=" + keys["countries"]: 400,
		"/api/export/tiles?key=nothing":                         404,
	} {
		if r, _ := get(t, ts.URL+at); r.StatusCode != want {
			t.Errorf("%s answered %d, want %d", at, r.StatusCode, want)
		}
	}
}
