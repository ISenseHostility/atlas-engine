package planetfile_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/planetfile"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// wholeWorld runs a small world to the end and writes it as a .world file.
func wholeWorld(t *testing.T) (pipeline.Params, map[string]pipeline.Output, []byte) {
	t.Helper()
	p := stagetest.Small()
	p.SurfaceLevel = 7 // files must carry settings the server would accept
	out := stagetest.Run(t, p, stages.Final)
	pl := stages.New()
	ev := &planetfile.Everything{Params: p, Preview: []byte("\x89PNG fake"),
		Extras: []planetfile.Extra{{File: "texts/hello.md", About: "a greeting", Data: []byte("# Hello\n")}}}
	for _, name := range pl.Order() {
		if out[name] == nil {
			t.Fatalf("stage %s did not run", name)
		}
		ev.Stages = append(ev.Stages, planetfile.StageOutput{Name: name, Out: out[name]})
	}
	var buf bytes.Buffer
	if err := planetfile.WriteWorld(&buf, ev, pl.Keys(p)); err != nil {
		t.Fatal(err)
	}
	return p, out, buf.Bytes()
}

func unzip(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if _, dup := files[f.Name]; dup {
			t.Fatalf("two entries named %s", f.Name)
		}
		files[f.Name] = data
	}
	return files
}

var dtypeBytes = map[string]int{"uint8": 1, "uint16": 2, "int16": 2, "int32": 4, "float32": 4}

func TestWorldFileHoldsEverything(t *testing.T) {
	p, out, raw := wholeWorld(t)
	files := unzip(t, raw)
	var man planetfile.Manifest
	if err := json.Unmarshal(files["manifest.json"], &man); err != nil {
		t.Fatal(err)
	}
	if man.Format != planetfile.WorldFormat || man.Seed != p.Seed || !reflect.DeepEqual(man.Params, p) {
		t.Fatalf("manifest: format %q seed %q", man.Format, man.Seed)
	}

	// Every stage is there, with a document that parses and says something.
	order := stages.New().Order()
	if len(man.Stages) != len(order) {
		t.Fatalf("%d stages stored, the pipeline has %d", len(man.Stages), len(order))
	}
	docs := map[string]map[string]json.RawMessage{}
	for i, s := range man.Stages {
		if s.Name != order[i] || s.Key == "" {
			t.Fatalf("stage %d is %+v, want %s", i, s, order[i])
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(files[s.Data], &doc); err != nil {
			t.Fatalf("%s: %v", s.Data, err)
		}
		if _, ok := doc["level"]; !ok {
			t.Fatalf("%s has no level", s.Data)
		}
		docs[s.Name] = doc
	}

	// Every array is listed, is as long as it says, and nothing in the
	// archive goes unlisted.
	listed := map[string]bool{"manifest.json": true}
	for _, s := range man.Stages {
		listed[s.Data] = true
	}
	for _, f := range man.Files {
		listed[f.File] = true
	}
	for _, f := range man.Frames {
		listed[f.File] = true
	}
	index := map[string]planetfile.Field{}
	for _, f := range man.Fields {
		index[f.Name] = f
		listed[f.File] = true
		data, ok := files[f.File]
		c := max(f.Components, 1)
		if !ok || len(data) != f.Length*c*dtypeBytes[f.Dtype] || f.Length == 0 {
			t.Fatalf("%s: %d bytes for %s[%d]×%d", f.File, len(data), f.Dtype, f.Length, c)
		}
		if f.Level != 0 && f.Length != grid.CellCount(f.Level) {
			t.Fatalf("%s claims grid level %d with %d values", f.Name, f.Level, f.Length)
		}
	}
	for name := range files {
		if !listed[name] {
			t.Errorf("%s is in the archive and not in the manifest", name)
		}
	}
	for name := range listed {
		if _, ok := files[name]; !ok {
			t.Errorf("%s is in the manifest and not in the archive", name)
		}
	}

	// The arrays are the stages' own, bit for bit.
	cl := out["climate"].(*world.Climate)
	co := out["countries"].(*world.Countries)
	hi := out["history"].(*world.History)
	dr := out["drift"].(*world.Drift)
	same := func(field string, want []byte) {
		t.Helper()
		f, ok := index[field]
		if !ok {
			t.Fatalf("no field %s", field)
		}
		if !bytes.Equal(files[f.File], want) {
			t.Fatalf("%s is not the stage's array", field)
		}
	}
	same("climate.tempWarm", world.F32Bytes(cl.TempWarm))
	same("climate.tempMonth.11", world.F32Bytes(cl.TempMonth[11]))
	same("climate.windA.1", world.F32Bytes(cl.WindA[1]))
	same("countries.country", co.Country)
	same("history.province", world.I32Bytes(hi.Province))
	same("trade.wealth", world.F32Bytes(out["trade"].(*world.Trade).Wealth))
	same("drift.plate", world.U16Bytes(dr.Plate))
	if f := index["climate.tempWarm"]; f.Level != cl.Level || f.Stage != "climate" {
		t.Fatalf("climate.tempWarm: %+v", f)
	}
	// The cells a road runs over are a list of lists, not an array apiece.
	var roads [][]int32
	if err := json.Unmarshal(docs["countries"]["roadPaths"], &roads); err != nil || !reflect.DeepEqual(roads, co.RoadPaths) || len(roads) == 0 {
		t.Fatalf("road paths: %v", err)
	}
	if _, ok := index["countries.roadPaths.0"]; ok || len(man.Fields) > 150 {
		t.Fatalf("%d arrays in the file: a list of lists was taken for a set of arrays", len(man.Fields))
	}
	if _, ok := index["climate1.tempMonth.0"]; ok {
		t.Fatal("the first climate pass has no months, yet the file lists some")
	}
	// What a solver keeps for itself is not part of the world.
	for name := range index {
		if strings.Contains(name, "basis") || strings.Contains(name, "psi") {
			t.Fatalf("%s should have been left out", name)
		}
	}
	if _, ok := docs["erosion"]["basis"]; ok {
		t.Fatal("erosion/data.json carries the current solver's basis")
	}

	// The grids the arrays run over come with them.
	for _, level := range []int{dr.Level, cl.Level} {
		f, ok := index["grid."+string(rune('0'+level))+".lonlat"]
		if !ok || f.Components != 2 || f.Length != grid.CellCount(level) {
			t.Fatalf("grid level %d: %+v", level, f)
		}
		ll := world.BytesF32(files[f.File])
		for i := 0; i < len(ll); i += 2 {
			if ll[i] < -180 || ll[i] > 180 || ll[i+1] < -90 || ll[i+1] > 90 {
				t.Fatalf("cell %d of level %d lies at %v, %v", i/2, level, ll[i], ll[i+1])
			}
		}
		nb := files[index["grid."+string(rune('0'+level))+".neighbors"].File]
		if len(nb) != 6*4*grid.CellCount(level) {
			t.Fatalf("neighbours of level %d: %d bytes", level, len(nb))
		}
	}

	// All the frames, whether or not anyone asked.
	if len(man.Frames) != len(dr.Frames) || len(dr.Frames) == 0 {
		t.Fatalf("%d frames stored of %d", len(man.Frames), len(dr.Frames))
	}

	// The tables and the texts: names, the fields the API hides, the history.
	var table []map[string]any
	json.Unmarshal(docs["countries"]["table"], &table)
	if len(table) != len(co.Table) || table[0]["name"] != co.Table[0].Name || table[0]["capital"] != co.Table[0].CapitalName {
		t.Fatalf("country table: %v", table[0])
	}
	if cell, ok := table[0]["capitalCell"].(float64); !ok || int32(cell) != co.Table[0].Capital {
		t.Fatalf("the capital's cell is not stored: %v", table[0]["capitalCell"])
	}
	var eras []struct {
		YearsAgo       int       `json:"yearsAgo"`
		Owner          []int     `json:"owner"`
		Events         []any     `json:"events"`
		ProvincePeople []float64 `json:"provincePeople"`
		People         float64   `json:"people"`
	}
	if err := json.Unmarshal(docs["history"]["eras"], &eras); err != nil {
		t.Fatal(err)
	}
	if len(eras) != len(hi.Eras) || len(eras[0].Owner) != len(hi.Provinces) || len(eras[0].ProvincePeople) != len(hi.Provinces) ||
		eras[len(eras)-1].People != hi.Eras[len(eras)-1].Total {
		t.Fatalf("eras: %d of %d", len(eras), len(hi.Eras))
	}
	var reigns [][]world.Reign
	if err := json.Unmarshal(docs["history"]["reigns"], &reigns); err != nil || !reflect.DeepEqual(reigns[0], hi.Reigns[0]) {
		t.Fatalf("reigns changed on the way: %v", err)
	}
	var plates []struct {
		Axis struct{ X, Y, Z float64 }
		Rate float64
	}
	if err := json.Unmarshal(docs["drift"]["table"], &plates); err != nil || len(plates) != len(dr.Table) || plates[0].Rate != dr.Table[0].Rate || plates[0].Axis.X != dr.Table[0].Axis.X {
		t.Fatalf("plate table: %v", err)
	}
	var steps []struct {
		Faith []int `json:"faith"`
	}
	fa := out["faiths"].(*world.Faiths)
	if err := json.Unmarshal(docs["faiths"]["steps"], &steps); err != nil || len(steps) != len(fa.Steps) || len(steps[0].Faith) != len(fa.Steps[0].Faith) {
		t.Fatalf("faith steps: %v", err)
	}
	for _, key := range []string{"lineage", "towns", "disasters", "diplomacy", "tongues", "months"} {
		if len(docs["chronicle"][key]) < 3 {
			t.Errorf("chronicle/data.json has no %s", key)
		}
	}

	// The documents handed in, and the guide.
	if string(files["texts/hello.md"]) != "# Hello\n" || !bytes.Equal(files["preview.png"], []byte("\x89PNG fake")) {
		t.Fatal("a document was lost")
	}
	readme := string(files["README.txt"])
	for _, want := range []string{"texts/hello.md", "a greeting", "chronicle", "grid/"} {
		if !strings.Contains(readme, want) {
			t.Errorf("the README does not mention %q", want)
		}
	}
}

// A .world file opens as the .planet inside it.
func TestWorldFileOpensAsAPlanet(t *testing.T) {
	p, out, raw := wholeWorld(t)
	got, man, err := planetfile.Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	dr, er := out["drift"].(*world.Drift), out["erosion"].(*world.Erosion)
	if man.Format != planetfile.WorldFormat || !reflect.DeepEqual(got.Params, p) {
		t.Fatal("manifest or params changed")
	}
	if !reflect.DeepEqual(got.Drift.Plate, dr.Plate) || !reflect.DeepEqual(got.Drift.Elevation, dr.Elevation) || !reflect.DeepEqual(got.Drift.Boundary, dr.Boundary) ||
		!reflect.DeepEqual(got.Surface.Elevation, out["surface"].(*world.Surface).Elevation) ||
		!reflect.DeepEqual(got.Eroded, er.Elevation) || got.SeaLevel != er.SeaLevel {
		t.Fatal("the terrain changed on the way")
	}
	if len(got.Drift.Frames) != len(dr.Frames) || !reflect.DeepEqual(got.Drift.Frames[1], dr.Frames[1]) {
		t.Fatal("frames changed")
	}
	if len(got.Preview) == 0 {
		t.Fatal("preview lost")
	}
	// Its own arrays are still checked: a .world is no way round the rules.
	short := rezip(t, raw, func(n string, d []byte) (string, []byte, bool) {
		if n == "erosion/elevation.bin" {
			d = d[:len(d)-4]
		}
		return n, d, true
	}, nil)
	if _, _, err := planetfile.Read(bytes.NewReader(short), int64(len(short))); err == nil {
		t.Fatal("a .world with a short array was accepted")
	}
	// And a .planet still may not carry anything else.
	w, keys := smallWorld(t)
	extra := rezip(t, write(t, w, keys, false), func(n string, d []byte) (string, []byte, bool) { return n, d, true },
		map[string][]byte{"climate/tempA.bin": []byte("x")})
	if _, _, err := planetfile.Read(bytes.NewReader(extra), int64(len(extra))); err == nil {
		t.Fatal("a .planet with a stray entry was accepted")
	}
}

func TestWorldFileNeedsTheTerrain(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "drift")
	ev := &planetfile.Everything{Params: p, Stages: []planetfile.StageOutput{{Name: "drift", Out: out["drift"]}}}
	if err := planetfile.WriteWorld(io.Discard, ev, nil); err == nil {
		t.Fatal("a .world without surface and erosion was written")
	}
}
