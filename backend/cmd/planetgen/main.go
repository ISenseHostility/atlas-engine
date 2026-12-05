// Command planetgen runs the pipeline headless and writes coloured PNGs of
// every layer. It is the quickest way to eyeball a stage without the browser.
//
//	go run ./cmd/planetgen -seed terra -through biomes -out out
//
// With -atlas it also draws atlas pages (see the export package):
//
//	go run ./cmd/planetgen -seed terra -atlas parchment,hex -paper a2 -bbox -30,-10,40,50
//
// With -timeline it draws the drift as a strip of frames:
//
//	go run ./cmd/planetgen -seed terra -through drift -layers none -timeline 9
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"planet/internal/export"
	"planet/internal/pipeline"
	"planet/internal/region"
	"planet/internal/render"
	"planet/internal/stages"
	"planet/internal/world"
)

func main() {
	seed := flag.String("seed", "terra", "seed text")
	through := flag.String("through", stages.Final, "last stage to run")
	out := flag.String("out", "out", "output directory")
	size := flag.Int("size", 1024, "image width in pixels")
	tect := flag.Int("tect", 0, "tectonic grid level (default from params)")
	surf := flag.Int("surf", 0, "surface grid level (default from params)")
	only := flag.String("layers", "", "comma-separated layer names (default: all)")
	paramsJSON := flag.String("params", "", "JSON object of param overrides")
	regionSpec := flag.String("region", "", "also work out the region lon,lat,km and write its pictures")
	regionSize := flag.Int("region-size", region.DefaultSize, "the region's raster, pixels a side")
	atlasStyles := flag.String("atlas", "", "also draw atlas pages in these styles: parchment, ink, hex (comma-separated)")
	paper := flag.String("paper", "a3", "the atlas pages' paper: a4, a3, a2, a1, a0, letter, tabloid or poster")
	orient := flag.String("orient", "auto", "the atlas pages' orientation: auto, landscape or portrait")
	bbox := flag.String("bbox", "", "the atlas pages' window: west,south,east,north in degrees (default: the whole world)")
	hexes := flag.Int("hexes", 40, "hex columns across a hex page")
	timeline := flag.Int("timeline", 0, "also draw this many drift frames side by side, as drift_timeline.png")
	flag.Parse()

	p := pipeline.Defaults()
	if *paramsJSON != "" {
		if err := json.Unmarshal([]byte(*paramsJSON), &p); err != nil {
			log.Fatalf("bad -params: %v", err)
		}
	}
	p.Seed = *seed
	if *tect > 0 {
		p.TectonicLevel = *tect
	}
	if *surf > 0 {
		p.SurfaceLevel = *surf
	}
	if p.SurfaceLevel < p.TectonicLevel {
		p.SurfaceLevel = p.TectonicLevel
	}

	pipe := stages.New()
	runner := pipeline.NewRunner(pipe, pipeline.NewCache(8<<30), 1, log.New(os.Stderr, "", log.Ltime))
	t0 := time.Now()
	if _, ok := pipe.Stage(*through); !ok {
		log.Fatalf("unknown stage %q", *through)
	}
	// Every stage up to the last one, also those the last one does not read.
	for _, name := range pipe.Order() {
		if _, err := runner.Compute(context.Background(), p, name); err != nil {
			log.Fatal(err)
		}
		if name == *through {
			break
		}
	}
	log.Printf("pipeline through %s: %s", *through, time.Since(t0).Round(time.Millisecond))

	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	want := map[string]bool{}
	for _, l := range strings.Split(*only, ",") {
		if l != "" {
			want[l] = true
		}
	}
	keys := pipe.Keys(p)
	sea := float32(0)
	for _, name := range pipe.Order() {
		e, ok := runner.Cache().Get(keys[name])
		if !ok {
			continue
		}
		switch o := e.Out.(type) {
		case *world.Drift:
			sea = o.SeaLevel
			fmt.Printf("drift: %+v\n", o.Stats)
			if *timeline > 0 {
				writeTimeline(o, *timeline, *out)
			}
		case *world.SeaLevel:
			sea = o.SeaLevel
			fmt.Printf("sealevel: %.1f m, land %.2f%%\n", o.SeaLevel, 100*o.LandFrac)
		case *world.Erosion:
			sea = o.SeaLevel
			fmt.Printf("erosion: sea level %.1f m, land %.2f%%\n", o.SeaLevel, 100*o.LandFrac)
		case *world.Climate:
			fmt.Printf("%s: %+v\n", name, o.Stats)
		case *world.Hydrology:
			fmt.Printf("hydrology: %+v\n", o.Stats)
		case *world.Biomes:
			for _, b := range o.Table {
				if b.ID < len(o.Share) && o.Share[b.ID] > 0 {
					fmt.Printf("  %-26s %5.1f%%\n", b.Name, 100*o.Share[b.ID])
				}
			}
		case *world.Habitability:
			fmt.Printf("habitability: %+v\n", o.Stats)
		case *world.Resources:
			fmt.Printf("resources: %+v\n", o.Stats)
			for _, s := range o.Sites {
				fmt.Printf("  site       %-5s %-7s %7.1f° %6.1f°  richness %.3f\n", s.Kind, s.What, s.Lon, s.Lat, s.Richness)
			}
		case *world.Faiths:
			fmt.Printf("faiths: %+v\n", o.Stats)
			for _, f := range o.Faiths {
				fmt.Printf("  faith      %-32s from %-2d %5d years ago %12.0f people\n", f.Name, f.Parent, f.YearsAgo, f.People)
			}
		case *world.Trade:
			fmt.Printf("trade: %+v\n", o.Stats)
		case *world.Nature:
			fmt.Printf("nature: %+v\n", o.Stats)
		case *world.Countries:
			fmt.Printf("countries: %+v\n", o.Stats)
			for _, c := range o.Cultures {
				fmt.Printf("  culture    %-14s %12.0f km² %12.0f speakers\n", c.Name, c.AreaKm2, c.Speakers)
			}
			for _, s := range o.Sights {
				fmt.Printf("  sight      %-10s %-22s %s\n", s.Kind, s.Name, s.Note)
			}
			for _, d := range o.Deposits {
				fmt.Printf("  deposit    %-10s %-22s %s\n", d.Kind, d.Name, d.Note)
			}
			// The named places, a few of each kind, largest first.
			byKind := map[string][]string{}
			var kinds []string
			for _, f := range o.Features {
				if byKind[f.Kind] == nil {
					kinds = append(kinds, f.Kind)
				}
				byKind[f.Kind] = append(byKind[f.Kind], f.Name)
			}
			for _, kind := range kinds {
				names := byKind[kind]
				more := ""
				if len(names) > 4 {
					more = fmt.Sprintf(" and %d more", len(names)-4)
					names = names[:4]
				}
				fmt.Printf("  %-10s %s%s\n", kind, strings.Join(names, ", "), more)
			}
		case *world.History:
			fmt.Printf("history: %+v\n", o.Stats)
			for _, era := range o.Eras {
				largest := 0.0
				for _, s := range era.States {
					largest = max(largest, s.AreaKm2)
				}
				fmt.Printf("  %5d years ago  %3d states, largest %9.0f km²\n", era.YearsAgo, len(era.States), largest)
				for _, ev := range era.Events {
					fmt.Printf("      %-9s %s\n", ev.Kind, ev.Text)
				}
			}
		}
		for _, l := range render.Layers(e.Out) {
			if len(want) > 0 && !want[l.Name] {
				continue
			}
			png, err := render.DebugPNG(e.Out, p.RadiusKm(), l.Name, *size, sea)
			if err != nil {
				log.Fatal(err)
			}
			path := filepath.Join(*out, name+"_"+l.Name+".png")
			if err := os.WriteFile(path, png, 0o644); err != nil {
				log.Fatal(err)
			}
		}
	}
	// A combined picture: biome colours over shaded relief, with lakes.
	if er, ok := runner.Cache().Get(keys["erosion"]); ok {
		e := er.Out.(*world.Erosion)
		var biome, lake []uint8
		var table []world.BiomeDef
		if b, ok := runner.Cache().Get(keys["biomes"]); ok {
			biome, table = b.Out.(*world.Biomes).Biome, b.Out.(*world.Biomes).Table
		}
		if h, ok := runner.Cache().Get(keys["hydrology"]); ok {
			lake = h.Out.(*world.Hydrology).Lake
		}
		png := render.Preview(*size, e.Level, p.RadiusKm(), e.Elevation, e.SeaLevel, e.Ocean, biome, table, lake)
		if err := os.WriteFile(filepath.Join(*out, "preview.png"), png, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	if *regionSpec != "" {
		writeRegion(runner, p, *regionSpec, *regionSize, *out)
	}
	if *atlasStyles != "" {
		writeAtlas(runner, p, *out, *atlasStyles, export.AtlasOptions{Paper: *paper, Orient: *orient, Hexes: *hexes}, *bbox)
	}
	fmt.Println("wrote", *out)
}

// writeRegion works out the region "lon,lat,km" and writes its pictures,
// with its rivers drawn on the terrain.
func writeRegion(runner *pipeline.Runner, p pipeline.Params, spec string, size int, out string) {
	w, err := region.Assemble(p, func(stage string) pipeline.Output {
		o, err := runner.Compute(context.Background(), p, stage)
		if err != nil {
			return nil
		}
		return o
	})
	if err != nil {
		log.Fatal(err)
	}
	req := region.Request{Size: size, SizeKm: region.DefaultSizeKm}
	if _, err := fmt.Sscanf(spec, "%g,%g,%g", &req.Lon, &req.Lat, &req.SizeKm); err != nil {
		// A name: a sight or a town of the world, and optionally ",km".
		name, sizeKm, _ := strings.Cut(spec, ",")
		if sizeKm != "" {
			fmt.Sscanf(sizeKm, "%g", &req.SizeKm)
		}
		found := false
		if c := w.Countries; c != nil {
			for _, s := range c.Sights {
				if !found && strings.EqualFold(s.Name, name) {
					req.Lon, req.Lat, found = s.Lon, s.Lat, true
				}
			}
			for _, t := range c.Table {
				if !found && strings.EqualFold(t.CapitalName, name) {
					req.Lon, req.Lat, found = t.CapitalLon, t.CapitalLat, true
				}
			}
			for _, t := range c.Cities {
				if !found && strings.EqualFold(t.Name, name) {
					req.Lon, req.Lat, found = t.Lon, t.Lat, true
				}
			}
		}
		if !found {
			log.Fatalf("bad -region %q: want lon,lat,km or the name of a sight or a town", spec)
		}
	}
	t0 := time.Now()
	r, err := region.Build(context.Background(), w, req, nil)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("region %+v: %s", req, time.Since(t0).Round(time.Millisecond))
	fmt.Printf("region: %.2f km/px, world %.1f km, stats %+v\n", r.KmPerPixel, r.WorldKm, r.Stats)
	fmt.Printf("  %d rivers, %d towns, %d roads, %d labels\n", len(r.Rivers), len(r.Towns), len(r.Roads), len(r.Labels))
	for _, s := range r.Sights {
		fmt.Printf("  sight %-9s fine=%-5v %-24s %s\n", s.Kind, s.Fine, s.Name, s.Note)
	}
	for _, layer := range region.Layers {
		png, err := r.Picture(layer)
		if err != nil {
			log.Fatal(err)
		}
		if layer == "terrain" {
			png = withRivers(png, r)
		}
		if err := os.WriteFile(filepath.Join(out, "region_"+layer+".png"), png, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// withRivers draws a region's rivers on a picture of it, for a quick look.
func withRivers(pic []byte, r *region.Region) []byte {
	src, err := png.Decode(bytes.NewReader(pic))
	if err != nil {
		return pic
	}
	img := image.NewNRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, image.Point{}, draw.Src)
	blue := color.NRGBA{40, 90, 200, 255}
	for _, rv := range r.Rivers {
		for k := 1; k < len(rv.Points); k++ {
			a, b := rv.Points[k-1], rv.Points[k]
			steps := int(math.Hypot(float64(b[0]-a[0]), float64(b[1]-a[1]))*2) + 1
			for s := 0; s <= steps; s++ {
				t := float32(s) / float32(steps)
				img.Set(int(a[0]+(b[0]-a[0])*t), int(a[1]+(b[1]-a[1])*t), blue)
			}
		}
	}
	for _, s := range r.Sights {
		for d := -2; d <= 2; d++ {
			img.Set(int(s.X)+d, int(s.Y), color.NRGBA{220, 30, 30, 255})
			img.Set(int(s.X), int(s.Y)+d, color.NRGBA{220, 30, 30, 255})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

// writeAtlas draws an atlas page in each style asked for, as atlas_<style>.svg.
func writeAtlas(runner *pipeline.Runner, p pipeline.Params, out, styles string, o export.AtlasOptions, bbox string) {
	need := func(stage string) pipeline.Output {
		v, err := runner.Compute(context.Background(), p, stage)
		if err != nil {
			log.Fatal(err)
		}
		return v
	}
	if bbox != "" {
		b, err := export.ParseBBox(bbox)
		if err != nil {
			log.Fatalf("bad -bbox: %v", err)
		}
		o.BBox = b
	}
	aw := export.NewAtlasWorld(p.Seed, need("erosion").(*world.Erosion), need("hydrology").(*world.Hydrology),
		need("biomes").(*world.Biomes), need("countries").(*world.Countries))
	for _, style := range strings.Split(styles, ",") {
		o.Style = strings.TrimSpace(style)
		t0 := time.Now()
		svg, err := export.Atlas(aw, o)
		if err != nil {
			log.Fatalf("atlas %s: %v", o.Style, err)
		}
		path := filepath.Join(out, "atlas_"+o.Style+".svg")
		if err := os.WriteFile(path, svg, 0o644); err != nil {
			log.Fatal(err)
		}
		log.Printf("atlas %s: %d KB in %s", o.Style, len(svg)>>10, time.Since(t0).Round(time.Millisecond))
	}
}
