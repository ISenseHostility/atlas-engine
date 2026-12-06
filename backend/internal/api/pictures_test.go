package api_test

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

// pngSize reads the width, height and colour type out of a PNG's header.
func pngSize(t *testing.T, png []byte) (w, h int, colour byte) {
	t.Helper()
	if len(png) < 26 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("not a PNG: %d bytes", len(png))
	}
	return int(binary.BigEndian.Uint32(png[16:20])), int(binary.BigEndian.Uint32(png[20:24])), png[25]
}

// A client with no shaders of its own, such as the command-line tool, asks
// for pictures it can look at: a layer in colours, the world drawn flat, and
// the planet from space by a stage key.
func TestPicturesForAHeadlessClient(t *testing.T) {
	ts, _ := newServer(t)
	keys, events := runJob(t, ts, stagetest.Small(), "biomes")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}

	// The layer as data is greyscale; as a picture it is in colours.
	layer := ts.URL + "/api/stages/" + keys["climate"] + "/layers/temperatureMean?size=256"
	_, data := get(t, layer)
	if _, _, colour := pngSize(t, data); colour != 0 {
		t.Fatalf("the temperature layer has colour type %d, want greyscale", colour)
	}
	r, pic := get(t, layer+"&picture=1")
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("picture: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	// Colour type 2 is RGB and 6 RGB with alpha: both have the colour bit.
	if w, h, colour := pngSize(t, pic); w != 256 || h != 128 || colour&2 == 0 {
		t.Fatalf("the picture is %d × %d of colour type %d, want 256 × 128 in colours", w, h, colour)
	}
	if bytes.Equal(pic, data) {
		t.Fatal("the picture is the data layer")
	}
	// Both are kept apart in the cache: asking again gives the same bytes.
	if _, again := get(t, layer); !bytes.Equal(again, data) {
		t.Fatal("the data layer changed after its picture was drawn")
	}
	if _, again := get(t, layer+"&picture=1"); !bytes.Equal(again, pic) {
		t.Fatal("the picture changed between two requests")
	}
	// The ground of every stage that has one is drawn against a sea level.
	for _, stage := range []string{"drift", "surface", "erosion"} {
		r, pic := get(t, ts.URL+"/api/stages/"+keys[stage]+"/layers/elevation?size=256&picture=1")
		if r.StatusCode != 200 {
			t.Fatalf("%s elevation picture: %d %s", stage, r.StatusCode, pic)
		}
		pngSize(t, pic)
	}

	// The world drawn flat, from any of its stage keys.
	r, flat := get(t, ts.URL+"/api/export/picture?size=512&key="+keys["drift"])
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("flat picture: %d %s", r.StatusCode, flat)
	}
	if w, h, _ := pngSize(t, flat); w != 512 || h != 256 {
		t.Fatalf("the flat picture is %d × %d, want 512 × 256", w, h)
	}
	if cd := r.Header.Get("Content-Disposition"); !strings.Contains(cd, "terra-map-512.png") {
		t.Fatalf("flat picture file name: %q", cd)
	}
	for url, want := range map[string]int{
		"/api/export/picture?size=1000&key=" + keys["erosion"]: 400,
		"/api/export/picture?key=nope":                         404,
	} {
		if r, _ := get(t, ts.URL+url); r.StatusCode != want {
			t.Fatalf("%s: status %d, want %d", url, r.StatusCode, want)
		}
	}

	// The planet from space by key is the one its recipe gives.
	r, byKey := get(t, ts.URL+"/api/preview.png?key="+keys["biomes"])
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("preview by key: %d %s", r.StatusCode, byKey)
	}
	if w, h, _ := pngSize(t, byKey); w != 1200 || h != 630 {
		t.Fatalf("the preview is %d × %d, want 1200 × 630", w, h)
	}
	if _, byRecipe := get(t, ts.URL+"/api/preview.png?"+stagetest.Small().Query()); !bytes.Equal(byRecipe, byKey) {
		t.Fatal("the preview by key is not the preview of the same recipe")
	}
	if r, _ := get(t, ts.URL+"/api/preview.png?key=nope"); r.StatusCode != 404 {
		t.Fatalf("a preview by an unknown key: %d", r.StatusCode)
	}
}
