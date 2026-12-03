// Command planetgen runs the pipeline headless and writes coloured PNGs of
// every layer. It is the quickest way to eyeball a stage without the browser.
//
//	go run ./cmd/planetgen -seed terra -through biomes -out out
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"planet/internal/pipeline"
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
		png := render.Preview(*size, e.Level, p.RadiusKm(), e.Elevation, e.SeaLevel, biome, table, lake)
		if err := os.WriteFile(filepath.Join(*out, "preview.png"), png, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println("wrote", *out)
}
