package planetfile

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// A .world file is a .planet file with everything else beside it: every
// stage's output down to the last array and the last line of its history,
// all the drift frames, the grids the arrays run over, and whatever finished
// documents it is handed (the gazetteer, the maps, the flags). It is for
// taking a world apart elsewhere, and it still opens here: the entries a
// .planet has are in it under the same names, and Read reads those.

// WorldFormat is the manifest's format for a .world file.
const WorldFormat = "world"

// StageOutput is one stage's output under the stage's name.
type StageOutput struct {
	Name string
	Out  pipeline.Output
}

// Extra is a finished document that goes into a .world as it is.
type Extra struct {
	File  string // its path in the archive, such as "texts/gazetteer.md"
	About string // one line for the manifest and the README
	Data  []byte
}

// Everything is what a .world file is written from.
type Everything struct {
	Params pipeline.Params
	// Stages are the outputs to store, in run order. The drift, the surface
	// and the erosion must be among them: they are what opens the file again.
	Stages  []StageOutput
	Preview []byte // PNG thumbnail
	Extras  []Extra
}

// StageRow says where a stage's data lies in a .world file.
type StageRow struct {
	Name  string `json:"name"`
	Key   string `json:"key,omitempty"`
	Level int    `json:"level,omitempty"` // the grid its arrays run over
	// Data is the JSON document of everything that is not a raw array, and
	// Fields the names of its arrays in the field index.
	Data   string   `json:"data"`
	Fields []string `json:"fields"`
}

// FileRow is one finished document in a .world file.
type FileRow struct {
	File  string `json:"file"`
	About string `json:"about"`
}

type entry struct {
	name  string
	bytes func() []byte
}

// gridFields are the arrays that say where the cells of a grid level lie.
func gridFields(level int) ([]Field, []entry) {
	g := grid.Get(level)
	dir := fmt.Sprintf("grid/%d/", level)
	name := fmt.Sprintf("grid.%d.", level)
	fields := []Field{
		{Name: name + "lonlat", Dtype: "float32", Length: g.N, Components: 2, File: dir + "lonlat.bin", Level: level},
		{Name: name + "neighbors", Dtype: "int32", Length: g.N, Components: 6, File: dir + "neighbors.bin", Level: level},
		{Name: name + "area", Dtype: "float32", Length: g.N, File: dir + "area.bin", Level: level},
	}
	entries := []entry{
		{dir + "lonlat.bin", func() []byte {
			f := make([]float32, 2*g.N)
			for i, p := range g.Pos {
				lon, lat := geo.LonLat(p)
				f[2*i], f[2*i+1] = float32(lon*180/math.Pi), float32(lat*180/math.Pi)
			}
			return world.F32Bytes(f)
		}},
		{dir + "neighbors.bin", func() []byte {
			f := make([]int32, 6*g.N)
			for i := 0; i < g.N; i++ {
				ring := g.Neighbors(i)
				for k := 0; k < 6; k++ {
					f[6*i+k] = -1
					if k < len(ring) {
						f[6*i+k] = ring[k]
					}
				}
			}
			return world.I32Bytes(f)
		}},
		{dir + "area.bin", func() []byte { return world.F32Bytes(g.Area) }},
	}
	return fields, entries
}

// WriteWorld stores everything of a world as a .world ZIP.
func WriteWorld(w io.Writer, ev *Everything, keys map[string]string) error {
	var drift *world.Drift
	var surface *world.Surface
	var erosion *world.Erosion
	for _, s := range ev.Stages {
		switch o := s.Out.(type) {
		case *world.Drift:
			drift = o
		case *world.Surface:
			surface = o
		case *world.Erosion:
			erosion = o
		}
	}
	if drift == nil || surface == nil || erosion == nil {
		return fmt.Errorf("a .world file needs the drift, the surface and the erosion of its world")
	}
	man := newManifest(WorldFormat, &World{Params: ev.Params, Drift: drift, Surface: surface, SeaLevel: erosion.SeaLevel}, keys)

	// What goes in, worked out before anything is written: the manifest
	// comes first in the archive and lists it all.
	var entries []entry
	taken := map[string]bool{"manifest.json": true, "README.txt": true, "preview.png": true}
	take := func(name string) error {
		if taken[name] || frameName.MatchString(name) {
			return fmt.Errorf("planetfile: two entries named %q", name)
		}
		taken[name] = true
		return nil
	}
	levels := map[int]bool{}
	for _, s := range ev.Stages {
		arrays, data, level, err := encodeStage(s.Out)
		if err != nil {
			return fmt.Errorf("%s: %w", s.Name, err)
		}
		row := StageRow{Name: s.Name, Key: keys[s.Name], Level: level, Data: s.Name + "/data.json", Fields: []string{}}
		cells := -1
		if level >= 0 && level <= grid.MaxLevel {
			cells = grid.CellCount(level)
		}
		for _, a := range arrays {
			f := Field{Name: s.Name + "." + a.key, Dtype: a.dtype, Length: a.n, File: s.Name + "/" + a.key + ".bin", Stage: s.Name}
			if a.n == cells {
				f.Level = level
				levels[level] = true
			}
			if err := take(f.File); err != nil {
				return err
			}
			man.Fields = append(man.Fields, f)
			row.Fields = append(row.Fields, f.Name)
			entries = append(entries, entry{f.File, a.bytes})
		}
		if err := take(row.Data); err != nil {
			return err
		}
		entries = append(entries, entry{row.Data, func() []byte { return data }})
		man.Stages = append(man.Stages, row)
	}
	// The arrays a .planet has must have come out under a .planet's names.
	index := map[string]Field{}
	for _, f := range man.Fields {
		index[f.Name] = f
	}
	for _, l := range layout {
		if f, ok := index[l.name]; !ok || f.Dtype != l.dtype || f.File != l.file {
			return fmt.Errorf("planetfile: %s did not come out as %s in %s", l.name, l.dtype, l.file)
		}
	}
	for level := 0; level <= grid.MaxLevel; level++ {
		if !levels[level] {
			continue
		}
		fields, files := gridFields(level)
		for _, f := range fields {
			if err := take(f.File); err != nil {
				return err
			}
		}
		man.Fields = append(man.Fields, fields...)
		entries = append(entries, files...)
	}
	for i, f := range drift.Frames {
		man.Frames = append(man.Frames, FrameRow{File: fmt.Sprintf("frames/%04d.bin", i), Myr: f.Myr, SeaLevel: f.SeaLevel})
		entries = append(entries, entry{man.Frames[i].File, func() []byte { return frameBytes(f) }})
	}
	if len(ev.Preview) > 0 {
		man.Files = append(man.Files, FileRow{File: "preview.png", About: "the world seen whole, a small picture"})
	}
	for _, x := range ev.Extras {
		if err := take(x.File); err != nil {
			return err
		}
		man.Files = append(man.Files, FileRow{File: x.File, About: x.About})
		entries = append(entries, entry{x.File, func() []byte { return x.Data }})
	}
	man.Files = append(man.Files, FileRow{File: "README.txt", About: "how this file is laid out"})

	zw := zip.NewWriter(w)
	put := func(name string, b []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if strings.HasSuffix(name, ".png") {
			h.Method = zip.Store // packed already
		}
		f, err := zw.CreateHeader(h)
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
	if err := put("README.txt", []byte(readme(&man))); err != nil {
		return err
	}
	if len(ev.Preview) > 0 {
		if err := put("preview.png", ev.Preview); err != nil {
			return err
		}
	}
	for _, e := range entries {
		if err := put(e.name, e.bytes()); err != nil {
			return err
		}
	}
	return zw.Close()
}

// readme explains a .world file to whoever unzips one.
func readme(man *Manifest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%q, a world grown from a seed.\n", man.Seed)
	b.WriteString(`
This .world file is a ZIP archive holding everything that was generated for
the world: every stage of its making, from the first supercontinent to the
trade of today, with all its arrays, tables, names and texts.

It opens again in the app that made it (Open…), which reads the terrain from
it and works the rest out again from the settings.


WHAT IS WHERE

  manifest.json      the index of this file: the seed, the settings ("params"),
                     the stages, every array ("fields"), the drift frames and
                     the documents ("files")
  preview.png        the world seen whole
  <stage>/data.json  everything a stage made that is not an array over the
                     grid: its tables, its statistics, its names and texts
  <stage>/<x>.bin    one array of a stage, raw
  grid/<level>/      where the cells of a grid lie
  frames/NNNN.bin    the drift, snapshot by snapshot
  texts/, maps/, flags/
                     finished documents, listed under "files" in the manifest

The stages, in the order they ran:

`)
	for _, s := range man.Stages {
		arrays := "arrays"
		if len(s.Fields) == 1 {
			arrays = "array"
		}
		fmt.Fprintf(&b, "  %-15s %d %s", s.Name, len(s.Fields), arrays)
		if s.Level > 0 {
			fmt.Fprintf(&b, ", grid level %d", s.Level)
		}
		b.WriteString("\n")
	}
	b.WriteString(`
"climate1" and "trade1" are first passes: the climate before erosion shaped
the land, and the trade before the countries' quarrels closed any road.
"climate" and "trade" are the finished ones.


ARRAYS

Each array is listed in the manifest's "fields" with its name
("climate.tempWarm"), its file, its dtype (uint8, uint16, int16, int32 or
float32), its length and, when it has one value for every cell of a grid,
that grid's "level". The file is the values one after another, little-endian,
with no header. An array with "components": k has k values to an entry, so
k × length values in all. Arrays that come in a set are numbered from 0:
"climate.tempMonth.0" … "climate.tempMonth.11" are the twelve months, and of
a wind or a current ".0" blows east and ".1" north.


THE GRID

The world is a sphere of cells: an icosahedron subdivided "level" times, with
10 × 4^level + 2 cells, all but twelve of them hexagons. The tectonic stages
(supercontinent, plates, drift) run on a coarse grid and the rest on a fine
one. For each level used here:

  grid/<level>/lonlat.bin     float32 × 2: each cell's longitude and latitude,
                              degrees
  grid/<level>/neighbors.bin  int32 × 6: the cells around each cell,
                              counter-clockwise seen from outside; -1 fills
                              the sixth place of the twelve cells with five
  grid/<level>/area.bin       float32: each cell's area in steradians; times
                              the radius squared it is km²

A "cell" anywhere in a data.json is an index into the arrays of that stage's
grid. Heights are metres against a fixed datum, not against the sea: take
"seaLevel" away to get the height above the sea.


DRIFT FRAMES

The manifest's "frames" gives each snapshot's file, its time in Myr and its
sea level. A frame is three arrays on the tectonic grid, one after another:
elevation (int16, m), plate (uint16) and crust (uint8, 1 = continental).


HISTORY

history/province.bin gives each cell's province (-1 water, -2 land in no
province). In history/data.json each era's "owner" lists who held every
province then, by polity id, and "events" what happened. The faiths' steps and
the chronicle's disputes and dialects are stored the same way, by province.
texts/history.md tells the same history in words.
`)
	if len(man.Files) > 0 {
		b.WriteString("\n\nDOCUMENTS\n\n")
		for _, f := range man.Files {
			fmt.Fprintf(&b, "  %s\n      %s\n", f.File, f.About)
		}
	}
	fmt.Fprintf(&b, "\n\nWritten by engine %s (%s), file format %d.\n", man.Engine, man.Arch, man.FormatVersion)
	return b.String()
}
