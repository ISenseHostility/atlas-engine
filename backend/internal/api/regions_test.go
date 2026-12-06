package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

type regionReply struct {
	ID         string       `json:"id"`
	Size       int          `json:"size"`
	SizeKm     float64      `json:"sizeKm"`
	KmPerPixel float64      `json:"kmPerPixel"`
	WorldKm    float64      `json:"worldKm"`
	Layers     []string     `json:"layers"`
	Corners    [][2]float64 `json:"corners"`
	Rivers     []struct {
		Points [][3]float64 `json:"points"`
	} `json:"rivers"`
	Towns  []json.RawMessage `json:"towns"`
	Sights []struct {
		Name string `json:"name"`
		Fine bool   `json:"fine"`
	} `json:"sights"`
	Stats struct {
		Finer float64 `json:"finer"`
	} `json:"stats"`
}

func TestRegionZoom(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	keys, _ := runJob(t, ts, p, "countries")

	ask := func(body string) (*http.Response, []byte) {
		t.Helper()
		resp, err := http.Post(ts.URL+"/api/regions", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		buf.ReadFrom(resp.Body)
		return resp, buf.Bytes()
	}
	resp, raw := ask(fmt.Sprintf(`{"key":%q,"lon":10,"lat":20,"sizeKm":900,"size":512}`, keys["countries"]))
	if resp.StatusCode != 200 {
		t.Fatalf("status %d: %s", resp.StatusCode, raw)
	}
	var r regionReply
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.ID == "" || r.Size != 512 || r.SizeKm != 900 || r.KmPerPixel <= 0 || len(r.Corners) != 4 || r.Stats.Finer <= 1 {
		t.Fatalf("reply %+v", r)
	}
	// Lists are never null.
	for _, field := range []string{`"rivers":null`, `"towns":null`, `"sights":null`, `"labels":null`, `"roads":null`, `"villages":null`, `"tracks":null`, `"bridges":null`} {
		if bytes.Contains(raw, []byte(field)) {
			t.Errorf("reply holds %s", field)
		}
	}

	// Asking again, by another stage key of the same world, is the same region.
	_, again := ask(fmt.Sprintf(`{"key":%q,"lon":10,"lat":20,"sizeKm":900,"size":512}`, keys["biomes"]))
	var r2 regionReply
	json.Unmarshal(again, &r2)
	if r2.ID != r.ID {
		t.Errorf("the same region has two ids: %s and %s", r.ID, r2.ID)
	}

	for _, layer := range r.Layers {
		resp, body := get(t, ts.URL+"/api/regions/"+r.ID+"/layers/"+layer)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
			t.Fatalf("%s: status %d: %s", layer, resp.StatusCode, body)
		}
		img, err := png.Decode(bytes.NewReader(body))
		if err != nil || img.Bounds().Dx() != 512 {
			t.Fatalf("%s: %v", layer, err)
		}
	}
	if resp, _ := get(t, ts.URL+"/api/regions/"+r.ID+"/layers/nonsense"); resp.StatusCode != 404 {
		t.Errorf("an unknown layer answered %d", resp.StatusCode)
	}

	var probe struct {
		Lon    float64 `json:"lon"`
		Lat    float64 `json:"lat"`
		Biome  string  `json:"biome"`
		Precip float64 `json:"precip"`
	}
	resp2, err := http.Get(ts.URL + "/api/regions/" + r.ID + "/probe?x=256&y=256")
	getJSON(t, resp2, err, &probe)
	if probe.Biome == "" || probe.Lon < 9 || probe.Lon > 11 || probe.Lat < 19 || probe.Lat > 21 {
		t.Errorf("the middle of the region reads %+v", probe)
	}
	if resp, _ := get(t, ts.URL+"/api/regions/"+r.ID+"/probe?x=600&y=0"); resp.StatusCode != 400 {
		t.Errorf("a probe off the raster answered %d", resp.StatusCode)
	}

	resp3, hm := get(t, ts.URL+"/api/regions/"+r.ID+"/heightmap")
	if resp3.StatusCode != 200 || !strings.Contains(resp3.Header.Get("Content-Disposition"), "heightmap.png") {
		t.Fatalf("heightmap: %d %s", resp3.StatusCode, resp3.Header.Get("Content-Disposition"))
	}
	if _, err := png.Decode(bytes.NewReader(hm)); err != nil {
		t.Fatal(err)
	}

	// The surface a relief model is shaped from: the sea flat at 0 m, which
	// the heightmap's 16 bits put at 32768, and nothing under it.
	resp4, sf := get(t, ts.URL+"/api/regions/"+r.ID+"/surface")
	if resp4.StatusCode != 200 || resp4.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("surface: %d %s", resp4.StatusCode, resp4.Header.Get("Content-Type"))
	}
	surface, err := png.Decode(bytes.NewReader(sf))
	if err != nil {
		t.Fatal(err)
	}
	gray, ok := surface.(*image.Gray16)
	if !ok || gray.Bounds().Dx() != 512 {
		t.Fatalf("the surface is a %T of %d pixels", surface, surface.Bounds().Dx())
	}
	sea, land := 0, 0
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			switch v := gray.Gray16At(x, y).Y; {
			case v == 32768:
				sea++
			case v > 32768:
				land++
			}
		}
	}
	if land == 0 {
		t.Error("the surface has no land")
	}
	if below := 512*512 - sea - land; below > 512*512/50 {
		t.Errorf("%d pixels of the surface lie under the sea's level", below)
	}

	// The region as a page for print, in each style.
	for _, style := range []string{"", "parchment", "ink", "hex"} {
		resp, page := get(t, ts.URL+"/api/regions/"+r.ID+"/atlas?style="+style+"&title=The+test+square")
		name := style
		if name == "" {
			name = "parchment"
		}
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/svg+xml" || !strings.Contains(resp.Header.Get("Content-Disposition"), "900km-"+name+".svg") {
			t.Fatalf("atlas %q: %d %s %s", style, resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Disposition"))
		}
		if !bytes.Contains(page, []byte("The test square")) || !bytes.Contains(page, []byte("900 km across")) {
			t.Errorf("atlas %q does not carry its title and size", style)
		}
	}
	if _, page := get(t, ts.URL+"/api/regions/"+r.ID+"/atlas?style=hex&hexKm=50"); !bytes.Contains(page, []byte("1 hex = 50 km")) {
		t.Error("a hex page of 50 km hexes does not say so")
	}
	for _, bad := range []string{"style=oil", "style=hex&hexKm=wide", "style=hex&hexKm=-3"} {
		if resp, _ := get(t, ts.URL+"/api/regions/"+r.ID+"/atlas?"+bad); resp.StatusCode != 400 {
			t.Errorf("atlas?%s answered %d", bad, resp.StatusCode)
		}
	}
	if resp, _ := get(t, ts.URL+"/api/regions/0123456789abcdef/atlas"); resp.StatusCode != 404 {
		t.Errorf("the atlas of an unknown region answered %d", resp.StatusCode)
	}

	if resp, _ := get(t, ts.URL+"/api/regions/0123456789abcdef/layers/terrain"); resp.StatusCode != 404 {
		t.Errorf("an unknown region answered %d", resp.StatusCode)
	}
	if resp, _ := ask(`{"key":"nope","lon":0,"lat":0}`); resp.StatusCode != 404 {
		t.Errorf("a region of an unknown world answered %d", resp.StatusCode)
	}
	if resp, _ := ask(`{not json`); resp.StatusCode != 400 {
		t.Errorf("a bad body answered %d", resp.StatusCode)
	}
}
