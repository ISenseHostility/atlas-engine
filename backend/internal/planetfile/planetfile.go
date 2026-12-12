// Package planetfile reads and writes the downloads: the full `.planet` save
// (a ZIP with manifest.json plus raw little-endian arrays), the `.world` file
// that holds everything generated beside it, and the tiny `.planet.json`
// recipe.
package planetfile

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"runtime"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

const (
	FormatVersion = 1
	EngineVersion = "1.2.0"

	// MaxDecompressed caps the total bytes a file may inflate to (zip-bomb guard).
	// The largest legitimate file (tectonic level 7, 500 drift frames,
	// surface level 9) is about 440 MB.
	MaxDecompressed = 512 << 20
	maxManifest     = 4 << 20
	maxPreview      = 8 << 20
)

// World is what a full save carries: the expensive stages' outputs.
type World struct {
	Params   pipeline.Params
	Drift    *world.Drift
	Surface  *world.Surface
	Eroded   []float32 // surface/elevation after erosion
	SeaLevel float32   // the re-fitted sea level
	Preview  []byte    // PNG thumbnail
}

type Field struct {
	Name   string `json:"name"`
	Dtype  string `json:"dtype"`
	Length int    `json:"length"`
	File   string `json:"file"`
	// A .world file says more: the stage the array is of, the grid level it
	// has a value for every cell of (0 for an array that runs over something
	// else), and how many values make one entry when that is more than one.
	Stage      string `json:"stage,omitempty"`
	Level      int    `json:"level,omitempty"`
	Components int    `json:"components,omitempty"`
}

type PlateRow struct {
	ID          int        `json:"id"`
	Continental bool       `json:"continental"`
	Alive       bool       `json:"alive"`
	Cells       int        `json:"cells"`
	Axis        [3]float64 `json:"axis"`
	Rate        float64    `json:"rate"` // rad/Myr
	Centroid    [3]float64 `json:"centroid"`
}

type FrameRow struct {
	File     string  `json:"file"`
	Myr      float64 `json:"myr"`
	SeaLevel float32 `json:"seaLevel"`
}

type Manifest struct {
	Format        string            `json:"format"`
	FormatVersion int               `json:"formatVersion"`
	Engine        string            `json:"engine"`
	Arch          string            `json:"arch"`
	Seed          string            `json:"seed"`
	Params        pipeline.Params   `json:"params"`
	Keys          map[string]string `json:"keys"`
	TectonicLevel int               `json:"tectonicLevel"`
	SurfaceLevel  int               `json:"surfaceLevel"`
	SeaLevel      float32           `json:"seaLevel"`
	DriftSeaLevel float32           `json:"driftSeaLevel"`
	DriftStats    world.DriftStats  `json:"driftStats"`
	Plates        []PlateRow        `json:"plates"`
	Fields        []Field           `json:"fields"`
	Frames        []FrameRow        `json:"frames,omitempty"`
	// Only in a .world file: every stage stored, and the finished documents.
	Stages []StageRow `json:"stages,omitempty"`
	Files  []FileRow  `json:"files,omitempty"`
}

var dtypeSize = map[string]int{"uint8": 1, "uint16": 2, "float32": 4}

// layout is the fixed set of arrays in a full file.
var layout = []struct{ name, dtype, file, grid string }{
	{"drift.plate", "uint16", "drift/plate.bin", "tectonic"},
	{"drift.crust", "uint8", "drift/crust.bin", "tectonic"},
	{"drift.thickness", "float32", "drift/thickness.bin", "tectonic"},
	{"drift.elevation", "float32", "drift/elevation.bin", "tectonic"},
	{"drift.age", "float32", "drift/age.bin", "tectonic"},
	{"drift.orogeny", "uint8", "drift/orogeny.bin", "tectonic"},
	{"surface.elevation", "float32", "surface/elevation.bin", "surface"},
	{"erosion.elevation", "float32", "erosion/elevation.bin", "surface"},
}

var frameName = regexp.MustCompile(`^frames/\d{4}\.bin$`)

func vec(v geo.Vec3) [3]float64 { return [3]float64{v.X, v.Y, v.Z} }

// newManifest fills in what the manifest of either kind of file says about
// its world; the fields and the frames are the caller's.
func newManifest(format string, wd *World, keys map[string]string) Manifest {
	d := wd.Drift
	man := Manifest{
		Format: format, FormatVersion: FormatVersion, Engine: EngineVersion, Arch: runtime.GOARCH,
		Seed: wd.Params.Seed, Params: wd.Params, Keys: keys,
		TectonicLevel: d.Level, SurfaceLevel: wd.Surface.Level,
		SeaLevel: wd.SeaLevel, DriftSeaLevel: d.SeaLevel, DriftStats: d.Stats,
	}
	for _, p := range d.Table {
		man.Plates = append(man.Plates, PlateRow{ID: p.ID, Continental: p.Continental, Alive: p.Alive, Cells: p.Cells,
			Axis: vec(p.Axis), Rate: p.Rate, Centroid: vec(p.Centroid)})
	}
	return man
}

// frameBytes is a drift frame as a file stores it: elevation, plate, crust.
func frameBytes(f *world.Frame) []byte {
	return append(append(world.I16Bytes(f.Elevation), world.U16Bytes(f.Plate)...), f.Crust...)
}

// Write stores a world as a .planet ZIP.
func Write(w io.Writer, wd *World, keys map[string]string, withFrames bool) error {
	d := wd.Drift
	nt, ns := len(d.Plate), len(wd.Surface.Elevation)
	man := newManifest("planet", wd, keys)
	data := map[string][]byte{
		"drift/plate.bin":       world.U16Bytes(d.Plate),
		"drift/crust.bin":       d.Crust,
		"drift/thickness.bin":   world.F32Bytes(d.Thickness),
		"drift/elevation.bin":   world.F32Bytes(d.Elevation),
		"drift/age.bin":         world.F32Bytes(d.Age),
		"drift/orogeny.bin":     d.Orogeny,
		"surface/elevation.bin": world.F32Bytes(wd.Surface.Elevation),
		"erosion/elevation.bin": world.F32Bytes(wd.Eroded),
	}
	for _, l := range layout {
		n := nt
		if l.grid == "surface" {
			n = ns
		}
		man.Fields = append(man.Fields, Field{Name: l.name, Dtype: l.dtype, Length: n, File: l.file})
	}
	if withFrames {
		for i, f := range d.Frames {
			man.Frames = append(man.Frames, FrameRow{File: fmt.Sprintf("frames/%04d.bin", i), Myr: f.Myr, SeaLevel: f.SeaLevel})
		}
	}

	zw := zip.NewWriter(w)
	put := func(name string, b []byte) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		return err
	}
	mj, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return err
	}
	if err := put("manifest.json", mj); err != nil {
		return err
	}
	for _, l := range layout {
		if err := put(l.file, data[l.file]); err != nil {
			return err
		}
	}
	for i, row := range man.Frames {
		if err := put(row.File, frameBytes(d.Frames[i])); err != nil {
			return err
		}
	}
	if len(wd.Preview) > 0 {
		if err := put("preview.png", wd.Preview); err != nil {
			return err
		}
	}
	return zw.Close()
}

func readEntry(f *zip.File, want int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	// Read one byte past the expected length so an inflating entry is caught
	// without ever buffering more than declared.
	b, err := io.ReadAll(io.LimitReader(rc, want+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name, err)
	}
	if int64(len(b)) != want {
		return nil, fmt.Errorf("%s: expected %d bytes", f.Name, want)
	}
	return b, nil
}

// Read loads and validates a .planet file: known format version, only the
// expected paths, every array exactly as long as its grid level demands.
//
// It reads a .world file too, as the .planet inside it: the same entries
// under the same names, checked the same way. What else a .world holds is
// not opened, so it costs nothing and can do no harm.
func Read(r io.ReaderAt, size int64) (*World, *Manifest, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, nil, fmt.Errorf("not a .planet file: %w", err)
	}
	files := map[string]*zip.File{}
	var stray []string
	for _, f := range zr.File {
		ok := f.Name == "manifest.json" || f.Name == "preview.png" || frameName.MatchString(f.Name)
		for _, l := range layout {
			ok = ok || f.Name == l.file
		}
		if !ok {
			stray = append(stray, f.Name)
			continue
		}
		if _, dup := files[f.Name]; dup {
			return nil, nil, fmt.Errorf("duplicate entry %q", f.Name)
		}
		files[f.Name] = f
	}
	mf, ok := files["manifest.json"]
	if !ok {
		return nil, nil, fmt.Errorf("manifest.json is missing")
	}
	if mf.UncompressedSize64 > maxManifest {
		return nil, nil, fmt.Errorf("manifest.json is too large")
	}
	mj, err := readEntry(mf, int64(mf.UncompressedSize64))
	if err != nil {
		return nil, nil, err
	}
	// Settings added after a file was saved take their defaults, as they do
	// in a recipe.
	man := Manifest{Params: pipeline.Defaults()}
	if err := json.Unmarshal(mj, &man); err != nil {
		return nil, nil, fmt.Errorf("manifest.json: %w", err)
	}
	asSaved(mj, &man.Params)
	if (man.Format != "planet" && man.Format != WorldFormat) || man.FormatVersion != FormatVersion {
		return nil, nil, fmt.Errorf("unsupported file format %q version %d (this server reads version %d)", man.Format, man.FormatVersion, FormatVersion)
	}
	if man.Format == "planet" && len(stray) > 0 {
		return nil, nil, fmt.Errorf("unexpected entry %q", stray[0])
	}
	if man.TectonicLevel < 1 || man.TectonicLevel > 7 || man.SurfaceLevel < man.TectonicLevel || man.SurfaceLevel > grid.MaxLevel {
		return nil, nil, fmt.Errorf("grid levels %d/%d are out of range", man.TectonicLevel, man.SurfaceLevel)
	}
	// Settings must be ones the server itself would accept, and the frame
	// list no longer than a run with those settings could have produced.
	if !reflect.DeepEqual(pipeline.Normalize(man.Params), man.Params) {
		return nil, nil, fmt.Errorf("the file's settings are outside the allowed ranges")
	}
	if most := man.Params.DriftSteps/man.Params.SnapshotInterval + 2; len(man.Frames) > most {
		return nil, nil, fmt.Errorf("the file lists %d drift frames, more than its settings could have produced (%d)", len(man.Frames), most)
	}
	nt, ns := grid.CellCount(man.TectonicLevel), grid.CellCount(man.SurfaceLevel)
	total := int64(len(mj)) + int64(len(man.Frames))*int64(nt)*5
	index := map[string]Field{}
	for _, f := range man.Fields {
		index[f.Name] = f
	}
	for _, l := range layout {
		n := nt
		if l.grid == "surface" {
			n = ns
		}
		f, ok := index[l.name]
		if !ok || f.Dtype != l.dtype || f.Length != n || f.File != l.file {
			return nil, nil, fmt.Errorf("field index: %s must be %s[%d] in %s", l.name, l.dtype, n, l.file)
		}
		total += int64(n) * int64(dtypeSize[l.dtype])
	}
	if total > MaxDecompressed {
		return nil, nil, fmt.Errorf("file would decompress to more than %d MB", MaxDecompressed>>20)
	}

	load := func(name string, want int) ([]byte, error) {
		f, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("%s is missing", name)
		}
		return readEntry(f, int64(want))
	}
	raw := map[string][]byte{}
	for _, l := range layout {
		n := nt
		if l.grid == "surface" {
			n = ns
		}
		b, err := load(l.file, n*dtypeSize[l.dtype])
		if err != nil {
			return nil, nil, err
		}
		raw[l.file] = b
	}

	d := &world.Drift{Level: man.TectonicLevel,
		Plate: world.BytesU16(raw["drift/plate.bin"]), Crust: raw["drift/crust.bin"],
		Thickness: world.BytesF32(raw["drift/thickness.bin"]), Elevation: world.BytesF32(raw["drift/elevation.bin"]),
		Age: world.BytesF32(raw["drift/age.bin"]), Orogeny: raw["drift/orogeny.bin"],
		Stats: man.DriftStats, SeaLevel: man.DriftSeaLevel}
	if len(man.Plates) == 0 || len(man.Plates) > 65535 {
		return nil, nil, fmt.Errorf("plate table has %d rows", len(man.Plates))
	}
	omega := make([]geo.Vec3, len(man.Plates))
	for i, p := range man.Plates {
		row := world.PlateInfo{ID: p.ID, Continental: p.Continental, Alive: p.Alive, Cells: p.Cells,
			Axis: geo.Vec3{X: p.Axis[0], Y: p.Axis[1], Z: p.Axis[2]}, Rate: p.Rate,
			Centroid: geo.Vec3{X: p.Centroid[0], Y: p.Centroid[1], Z: p.Centroid[2]}}
		if p.ID != i || !finite(p.Rate) || !finite(row.Axis.Len()) || !finite(row.Centroid.Len()) {
			return nil, nil, fmt.Errorf("plate table row %d is invalid", i)
		}
		row.FillDerived(man.Params.RadiusKm())
		d.Table = append(d.Table, row)
		omega[i] = row.Omega()
	}
	for i := range d.Plate {
		if int(d.Plate[i]) >= len(man.Plates) {
			return nil, nil, fmt.Errorf("drift/plate.bin: plate id %d at cell %d is not in the plate table", d.Plate[i], i)
		}
		if d.Crust[i] > world.Continental || d.Orogeny[i] > world.OroHotspot {
			return nil, nil, fmt.Errorf("drift: category out of range at cell %d", i)
		}
	}
	for name, f := range map[string][]float32{"drift/thickness.bin": d.Thickness, "drift/elevation.bin": d.Elevation, "drift/age.bin": d.Age} {
		if err := checkFinite(name, f); err != nil {
			return nil, nil, err
		}
	}
	d.Boundary = world.ClassifyBoundaries(grid.Get(man.TectonicLevel), d.Plate, omega)
	for _, row := range man.Frames {
		if !frameName.MatchString(row.File) {
			return nil, nil, fmt.Errorf("frame file name %q is invalid", row.File)
		}
		b, err := load(row.File, nt*5)
		if err != nil {
			return nil, nil, err
		}
		fr := &world.Frame{Myr: row.Myr, SeaLevel: row.SeaLevel,
			Elevation: world.BytesI16(b[:2*nt]), Plate: world.BytesU16(b[2*nt : 4*nt]), Crust: append([]uint8(nil), b[4*nt:]...)}
		d.Frames = append(d.Frames, fr)
	}

	wd := &World{Params: man.Params, Drift: d, SeaLevel: man.SeaLevel,
		Surface: &world.Surface{Level: man.SurfaceLevel, Elevation: world.BytesF32(raw["surface/elevation.bin"])},
		Eroded:  world.BytesF32(raw["erosion/elevation.bin"])}
	if err := checkFinite("surface/elevation.bin", wd.Surface.Elevation); err != nil {
		return nil, nil, err
	}
	if err := checkFinite("erosion/elevation.bin", wd.Eroded); err != nil {
		return nil, nil, err
	}
	if !finite(float64(man.SeaLevel)) {
		return nil, nil, fmt.Errorf("sea level is not a number")
	}
	if pf, ok := files["preview.png"]; ok && pf.UncompressedSize64 <= maxPreview {
		if b, err := readEntry(pf, int64(pf.UncompressedSize64)); err == nil {
			wd.Preview = b
		}
	}
	return wd, &man, nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func checkFinite(name string, f []float32) error {
	for i, v := range f {
		if !finite(float64(v)) || v < -1e6 || v > 1e6 {
			return fmt.Errorf("%s: value at cell %d is out of range", name, i)
		}
	}
	return nil
}

// asSaved sets a setting a file does not carry to what the engine did before
// the setting existed, where that is not the setting's default. A world
// saved before the history could make the map says nothing of it: it opens
// with its map drawn first, which is the map it was saved with, and not on
// the borders a history played today would leave.
func asSaved(raw []byte, p *pipeline.Params) {
	var f struct {
		Params map[string]json.RawMessage `json:"params"`
	}
	if json.Unmarshal(raw, &f) != nil || f.Params == nil {
		return
	}
	if _, ok := f.Params["freeHistory"]; !ok {
		p.FreeHistory = 0
	}
}

// ---- recipe -----------------------------------------------------------------

type recipe struct {
	Format        string          `json:"format"`
	FormatVersion int             `json:"formatVersion"`
	Engine        string          `json:"engine"`
	Arch          string          `json:"arch"`
	Params        pipeline.Params `json:"params"`
}

// WriteRecipe returns the ~1 KB JSON recipe: seed + params.
func WriteRecipe(p pipeline.Params) []byte {
	b, _ := json.MarshalIndent(recipe{Format: "planet-recipe", FormatVersion: FormatVersion,
		Engine: EngineVersion, Arch: runtime.GOARCH, Params: p}, "", "  ")
	return append(b, '\n')
}

// ReadRecipe parses a recipe. The warning is non-empty when the file came
// from another engine version or CPU architecture, where reruns may differ.
func ReadRecipe(raw []byte) (pipeline.Params, string, error) {
	r := recipe{Params: pipeline.Defaults()}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&r); err != nil {
		return pipeline.Params{}, "", fmt.Errorf("recipe: %w", err)
	}
	if r.Format != "planet-recipe" || r.FormatVersion != FormatVersion {
		return pipeline.Params{}, "", fmt.Errorf("unsupported recipe format %q version %d", r.Format, r.FormatVersion)
	}
	asSaved(raw, &r.Params)
	warn := ""
	if r.Engine != EngineVersion || r.Arch != runtime.GOARCH {
		warn = fmt.Sprintf("This recipe was made by engine %s on %s; this server runs engine %s on %s, so the regenerated world may differ slightly.",
			r.Engine, r.Arch, EngineVersion, runtime.GOARCH)
	}
	return r.Params, warn, nil
}
