package planetfile_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"planet/internal/pipeline"
	"planet/internal/planetfile"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func smallWorld(t *testing.T) (*planetfile.World, map[string]string) {
	t.Helper()
	p := stagetest.Small()
	p.SurfaceLevel = 7 // files must carry settings the server would accept
	out := stagetest.Run(t, p, "erosion")
	er := out["erosion"].(*world.Erosion)
	return &planetfile.World{
		Params:  p,
		Drift:   out["drift"].(*world.Drift),
		Surface: out["surface"].(*world.Surface),
		Eroded:  er.Elevation, SeaLevel: er.SeaLevel,
		Preview: []byte("\x89PNG fake"),
	}, stages.New().Keys(p)
}

func write(t *testing.T, w *planetfile.World, keys map[string]string, frames bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := planetfile.Write(&buf, w, keys, frames); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFullFileRoundTrip(t *testing.T) {
	w, keys := smallWorld(t)
	raw := write(t, w, keys, true)
	got, man, err := planetfile.Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if man.FormatVersion != planetfile.FormatVersion || man.Seed != w.Params.Seed || man.Keys["drift"] != keys["drift"] {
		t.Fatalf("manifest: %+v", man)
	}
	if !reflect.DeepEqual(got.Params, w.Params) {
		t.Fatal("params changed")
	}
	d, e := got.Drift, w.Drift
	if !reflect.DeepEqual(d.Plate, e.Plate) || !reflect.DeepEqual(d.Crust, e.Crust) || !reflect.DeepEqual(d.Thickness, e.Thickness) ||
		!reflect.DeepEqual(d.Elevation, e.Elevation) || !reflect.DeepEqual(d.Age, e.Age) || !reflect.DeepEqual(d.Orogeny, e.Orogeny) {
		t.Fatal("drift fields changed")
	}
	if !reflect.DeepEqual(d.Boundary, e.Boundary) {
		t.Fatal("boundary layer not rebuilt identically from the plate table")
	}
	if len(d.Frames) != len(e.Frames) || !reflect.DeepEqual(d.Frames[1], e.Frames[1]) {
		t.Fatal("frames changed")
	}
	if !reflect.DeepEqual(got.Surface.Elevation, w.Surface.Elevation) || !reflect.DeepEqual(got.Eroded, w.Eroded) || got.SeaLevel != w.SeaLevel {
		t.Fatal("surface or erosion data changed")
	}
	if !bytes.Equal(got.Preview, w.Preview) {
		t.Fatal("preview lost")
	}
	// Without frames the file is smaller and still loads.
	lean := write(t, w, keys, false)
	if len(lean) >= len(raw) {
		t.Fatal("frames add no size")
	}
	g2, _, err := planetfile.Read(bytes.NewReader(lean), int64(len(lean)))
	if err != nil || len(g2.Drift.Frames) != 0 {
		t.Fatalf("lean file: %v, %d frames", err, len(g2.Drift.Frames))
	}
}

// rezip rebuilds a .planet file, letting the test tamper with entries.
func rezip(t *testing.T, raw []byte, edit func(name string, data []byte) (string, []byte, bool), extra map[string][]byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		name, data, keep := edit(f.Name, data)
		if !keep {
			continue
		}
		w, _ := zw.Create(name)
		w.Write(data)
	}
	for name, data := range extra {
		w, _ := zw.Create(name)
		w.Write(data)
	}
	zw.Close()
	return buf.Bytes()
}

func TestImportValidation(t *testing.T) {
	w, keys := smallWorld(t)
	raw := write(t, w, keys, false)
	keep := func(n string, d []byte) (string, []byte, bool) { return n, d, true }
	cases := map[string][]byte{
		"unknown format version": rezip(t, raw, func(n string, d []byte) (string, []byte, bool) {
			if n == "manifest.json" {
				var m map[string]any
				json.Unmarshal(d, &m)
				m["formatVersion"] = 99
				d, _ = json.Marshal(m)
			}
			return n, d, true
		}, nil),
		"short array": rezip(t, raw, func(n string, d []byte) (string, []byte, bool) {
			if n == "drift/elevation.bin" {
				d = d[:len(d)-4]
			}
			return n, d, true
		}, nil),
		"missing array": rezip(t, raw, func(n string, d []byte) (string, []byte, bool) {
			return n, d, n != "surface/elevation.bin"
		}, nil),
		"unexpected path":   rezip(t, raw, keep, map[string][]byte{"../evil.sh": []byte("x")}),
		"unexpected member": rezip(t, raw, keep, map[string][]byte{"drift/extra.bin": []byte("x")}),
		"plate id out of range": rezip(t, raw, func(n string, d []byte) (string, []byte, bool) {
			if n == "drift/plate.bin" {
				d = append([]byte(nil), d...)
				d[0], d[1] = 0xff, 0xff
			}
			return n, d, true
		}, nil),
		"not a zip": []byte("hello"),
	}
	for name, data := range cases {
		if _, _, err := planetfile.Read(bytes.NewReader(data), int64(len(data))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDecompressedSizeIsCapped(t *testing.T) {
	// A manifest claiming a level whose arrays would blow the budget must be
	// refused before anything is allocated.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("manifest.json")
	f.Write([]byte(`{"format":"planet","formatVersion":1,"tectonicLevel":40,"surfaceLevel":41}`))
	zw.Close()
	if _, _, err := planetfile.Read(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err == nil {
		t.Fatal("absurd grid levels accepted")
	}
	// An entry that inflates past its declared length must be cut off.
	w, keys := smallWorld(t)
	raw := write(t, w, keys, false)
	bomb := rezip(t, raw, func(n string, d []byte) (string, []byte, bool) {
		if n == "drift/crust.bin" {
			d = bytes.Repeat([]byte{0}, 64<<20)
		}
		return n, d, true
	}, nil)
	if _, _, err := planetfile.Read(bytes.NewReader(bomb), int64(len(bomb))); err == nil {
		t.Fatal("oversized entry accepted")
	}
}

func TestRecipeRoundTrip(t *testing.T) {
	p := pipeline.Defaults()
	p.Seed = "héllo wörld"
	p.AxialTilt = 31
	raw := planetfile.WriteRecipe(p)
	if len(raw) > 4096 || !strings.Contains(string(raw), `"axialTilt": 31`) {
		t.Fatalf("recipe should be a small readable JSON file:\n%s", raw)
	}
	got, warn, err := planetfile.ReadRecipe(raw)
	if err != nil || warn != "" || !reflect.DeepEqual(got, p) {
		t.Fatalf("recipe round trip: err=%v warn=%q", err, warn)
	}
	if _, _, err := planetfile.ReadRecipe([]byte(`{"format":"planet-recipe","formatVersion":99,"params":{}}`)); err == nil {
		t.Fatal("unknown recipe version accepted")
	}
	other := strings.Replace(string(raw), `"engine": "`+planetfile.EngineVersion+`"`, `"engine": "0.0.1"`, 1)
	if _, warn, err := planetfile.ReadRecipe([]byte(other)); err != nil || warn == "" {
		t.Fatalf("a recipe from another engine version must load with a warning (err=%v warn=%q)", err, warn)
	}
}

func TestImportRejectsImplausibleManifests(t *testing.T) {
	w, keys := smallWorld(t)
	raw := write(t, w, keys, true) // 4 frames: 60 steps, one every 20
	editManifest := func(edit func(m map[string]any)) []byte {
		return rezip(t, raw, func(n string, d []byte) (string, []byte, bool) {
			if n == "manifest.json" {
				var m map[string]any
				json.Unmarshal(d, &m)
				edit(m)
				d, _ = json.Marshal(m)
			}
			return n, d, true
		}, nil)
	}
	cases := map[string]struct {
		data []byte
		want string
	}{
		"more frames than the run could have made": {editManifest(func(m map[string]any) {
			m["params"].(map[string]any)["snapshotInterval"] = 50 // 60 steps: at most 3 frames
		}), "frames"},
		"params outside their ranges": {editManifest(func(m map[string]any) {
			m["params"].(map[string]any)["driftSteps"] = 1000000
		}), "range"},
	}
	for name, c := range cases {
		_, _, err := planetfile.Read(bytes.NewReader(c.data), int64(len(c.data)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want one mentioning %q", name, err, c.want)
		}
	}
}

// A recipe written before the countries stage existed still opens: the
// settings it lacks take their defaults.
func TestRecipeWithoutCountrySettings(t *testing.T) {
	raw := []byte(`{"format":"planet-recipe","formatVersion":1,"engine":"1.0.0","arch":"amd64","params":{"seed":"old"}}`)
	p, _, err := planetfile.ReadRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Seed != "old" || p.CountryCount != 40 || p.SeaReach != 300 {
		t.Fatalf("an old recipe must take the country defaults: seed %q, count %d, sea reach %v", p.Seed, p.CountryCount, p.SeaReach)
	}
	// It was saved on a map drawn before its history: it keeps that map.
	if p.FreeHistory != 0 || p.HistoryMakesMap() {
		t.Fatal("a recipe that says nothing of the history making the map must open with its map drawn first")
	}
	said := []byte(`{"format":"planet-recipe","formatVersion":1,"engine":"1.0.0","arch":"amd64","params":{"seed":"new","freeHistory":1}}`)
	if p, _, err := planetfile.ReadRecipe(said); err != nil || p.FreeHistory != 1 {
		t.Fatalf("a recipe that asks for the history to make the map must get it (err=%v, freeHistory %d)", err, p.FreeHistory)
	}
}

// A .planet file saved before the countries stage existed still opens, and
// its missing settings take their defaults.
func TestPlanetFileWithoutCountrySettings(t *testing.T) {
	w, keys := smallWorld(t)
	raw := write(t, w, keys, false)
	old := rezip(t, raw, func(n string, d []byte) (string, []byte, bool) {
		if n == "manifest.json" {
			var m map[string]any
			json.Unmarshal(d, &m)
			params := m["params"].(map[string]any)
			for _, k := range []string{"countryCount", "capitalSpread", "wilderness", "mountainBarrier", "riverBarrier",
				"seaReach", "wastelandBarrier", "riverTravel", "heartlandAdvantage"} {
				if _, ok := params[k]; !ok {
					t.Fatalf("the manifest has no %s to strip", k)
				}
				delete(params, k)
			}
			if stageKeys, ok := m["keys"].(map[string]any); ok {
				delete(stageKeys, "countries")
			}
			d, _ = json.Marshal(m)
		}
		return n, d, true
	}, nil)
	got, _, err := planetfile.Read(bytes.NewReader(old), int64(len(old)))
	if err != nil {
		t.Fatalf("a file without country settings must open: %v", err)
	}
	if got.Params.CountryCount != 40 || got.Params.SeaReach != 300 || got.Params.Wilderness != 0.10 {
		t.Fatalf("missing country settings must take their defaults, got count %d, sea reach %v, wilderness %v",
			got.Params.CountryCount, got.Params.SeaReach, got.Params.Wilderness)
	}
}
