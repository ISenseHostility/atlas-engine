package region_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/region"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func TestFrameRoundTrip(t *testing.T) {
	for _, c := range []struct{ lon, lat float64 }{{0, 0}, {170, 45}, {-179.9, -60}, {33, 89.9}} {
		req := region.Request{Lon: c.lon, Lat: c.lat, SizeKm: 1200, Size: 512}.Normalize(6371)
		f := region.NewFrame(req, 6371)
		for _, p := range [][2]float64{{0.5, 0.5}, {256, 256}, {511.5, 3.25}, {100, 400}} {
			x, y, ok := f.Pixel(f.Dir(p[0], p[1]))
			if !ok || math.Abs(x-p[0]) > 1e-6 || math.Abs(y-p[1]) > 1e-6 {
				t.Errorf("(%g, %g) at %v came back as (%g, %g, %v)", p[0], p[1], c, x, y, ok)
			}
		}
		lon, lat := f.LonLat(256, 256)
		if geo.Dist(geo.FromLonLat(lon*math.Pi/180, lat*math.Pi/180), geo.FromLonLat(req.Lon*math.Pi/180, req.Lat*math.Pi/180)) > 1e-6 {
			t.Errorf("the middle of the raster is at %g, %g, not %g, %g", lon, lat, req.Lon, req.Lat)
		}
		// The point opposite the centre has no pixel.
		if _, _, ok := f.Pixel(f.Dir(256, 256).Scale(-1)); ok {
			t.Errorf("the far side of the planet got a pixel")
		}
		// x runs east and y south.
		east, _ := f.LonLat(400, 256)
		_, north := f.LonLat(256, 100)
		if dl := math.Mod(east-req.Lon+540, 360) - 180; dl <= 0 && math.Abs(req.Lat) < 89 {
			t.Errorf("x does not run east at %v", c)
		}
		if north <= lat && math.Abs(req.Lat) < 80 {
			t.Errorf("y does not run south at %v", c)
		}
	}
}

func TestNormalizeClamps(t *testing.T) {
	r := region.Request{Lon: 190, Lat: 95, SizeKm: 99999, Size: 300}.Normalize(6371)
	if r.Lon != -170 || r.Lat != 90 || r.SizeKm != region.MaxSizeKm || r.Size != region.DefaultSize {
		t.Errorf("got %+v", r)
	}
	small := region.Request{SizeKm: 5, Size: 1024}.Normalize(3000)
	if small.SizeKm != region.MinSizeKm || small.Size != 1024 {
		t.Errorf("got %+v", small)
	}
	if got := (region.Request{SizeKm: 3000}).Normalize(3000).SizeKm; got != 1500 {
		t.Errorf("a 3,000 km planet allows a region of %g km, want 1,500", got)
	}
}

// coastWorld is the small test world, and a coastal spot on it.
func coastWorld(t *testing.T) (region.World, float64, float64) {
	t.Helper()
	p := stagetest.Small()
	out := stagetest.Run(t, p, "countries")
	w, err := region.Assemble(p, func(stage string) pipeline.Output { return out[stage] })
	if err != nil {
		t.Fatal(err)
	}
	er := w.Erosion
	g := grid.Get(er.Level)
	// The coastal land cell with the most sea around it within a few cells
	// still leaves land on the raster: the cell nearest half land, half sea.
	best, bestScore := -1, math.Inf(1)
	for i := 0; i < g.N; i++ {
		if er.Ocean[i] != 0 {
			continue
		}
		sea, all := 0, 0
		for _, j := range g.Neighbors(i) {
			for _, k := range g.Neighbors(int(j)) {
				all++
				if er.Ocean[k] != 0 {
					sea++
				}
			}
		}
		if score := math.Abs(float64(sea)/float64(all) - 0.5); sea > 0 && score < bestScore {
			best, bestScore = i, score
		}
	}
	lon, lat := geo.LonLat(g.Pos[best])
	return w, lon * 180 / math.Pi, lat * 180 / math.Pi
}

func build(t *testing.T, w region.World, req region.Request) *region.Region {
	t.Helper()
	r, err := region.Build(context.Background(), w, req, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRegionKeepsTheWorldAndAddsDetail(t *testing.T) {
	w, lon, lat := coastWorld(t)
	req := region.Request{Lon: lon, Lat: lat, SizeKm: 1500, Size: 512}
	r := build(t, w, req)
	n := r.Size * r.Size
	if len(r.Height) != n || len(r.Biome) != n || len(r.Precip) != n || len(r.Country) != n {
		t.Fatalf("fields of the wrong size")
	}
	for i := 0; i < n; i++ {
		for _, v := range []float32{r.Height[i], r.Surface[i], r.TempMean[i], r.Precip[i], r.Discharge[i]} {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatalf("pixel %d holds %v", i, v)
			}
		}
	}

	// At the world's scale the region is the world: blocks a world cell
	// across have the world's mean height, give or take.
	g := grid.Get(w.Erosion.Level)
	f := r.Frame
	block := max(4, int(r.WorldKm/r.KmPerPixel))
	var diff, spread float64
	cnt := 0
	for by := 0; by+block <= r.Size; by += block {
		for bx := 0; bx+block <= r.Size; bx += block {
			var fine, coarse float64
			for y := by; y < by+block; y++ {
				for x := bx; x < bx+block; x++ {
					fine += float64(r.Height[y*r.Size+x])
					coarse += g.Sample(w.Erosion.Elevation, f.Dir(float64(x)+0.5, float64(y)+0.5)) - float64(w.Erosion.SeaLevel)
				}
			}
			k := float64(block * block)
			diff += math.Abs(fine/k - coarse/k)
			spread += math.Abs(coarse / k)
			cnt++
		}
	}
	if diff/float64(cnt) > 0.2*spread/float64(cnt)+60 {
		t.Errorf("blocks a world cell across differ from the world by %.0f m on average (the world's own heights average %.0f m)",
			diff/float64(cnt), spread/float64(cnt))
	}
	if math.Abs(r.Stats.LandPct-r.Stats.WorldLandPct) > 12 {
		t.Errorf("the region is %.1f%% land, the world's map of it %.1f%%", r.Stats.LandPct, r.Stats.WorldLandPct)
	}

	// Finer than the world: the coast runs further on the region's raster
	// than the world's own coastline drawn on it.
	coast := func(sea func(i int) bool) int {
		c := 0
		for i := 0; i < n; i++ {
			if sea(i) {
				continue
			}
			x, y := i%r.Size, i/r.Size
			if (x > 0 && sea(i-1)) || (x < r.Size-1 && sea(i+1)) || (y > 0 && sea(i-r.Size)) || (y < r.Size-1 && sea(i+r.Size)) {
				c++
			}
		}
		return c
	}
	fineCoast := coast(func(i int) bool { return r.Ocean[i] != 0 })
	worldCoast := coast(func(i int) bool {
		return g.Sample(w.Erosion.Elevation, f.Dir(float64(i%r.Size)+0.5, float64(i/r.Size)+0.5)) < float64(w.Erosion.SeaLevel)
	})
	// (How much further depends on the coast: a steep one, under a mountain
	// arc, has less to show than a flat one.)
	if worldCoast == 0 || float64(fineCoast) < 1.1*float64(worldCoast) {
		t.Errorf("the coast is %d pixels long on the region and %d on the world's map: no finer", fineCoast, worldCoast)
	}
	if r.Stats.Finer < 10 {
		t.Errorf("only %.1f pixels to a world cell", r.Stats.Finer)
	}

	// Every river ends in the sea, a lake, at the edge, where it joins
	// another river, or where it runs on under an ice sheet (50 m of ice
	// hides a river).
	ends := map[[2]int]bool{}
	for _, rv := range r.Rivers {
		p := rv.Points[0]
		ends[[2]int{int(p[0]), int(p[1])}] = true
	}
	for _, rv := range r.Rivers {
		p := rv.Points[len(rv.Points)-1]
		x, y := int(p[0]), int(p[1])
		i := y*r.Size + x
		if r.Ocean[i] == 0 && r.Lake[i] == 0 && r.Ice[i] < 50 && x > 0 && y > 0 && x < r.Size-1 && y < r.Size-1 && !ends[[2]int{x, y}] {
			t.Fatalf("a river ends on dry land at %d, %d", x, y)
		}
		for k := 1; k < len(rv.Points); k++ {
			if rv.Points[k][2] < rv.Points[0][2]*0.999 {
				t.Fatalf("a river loses water downstream")
			}
		}
	}
	if len(r.Rivers) == 0 {
		t.Errorf("no rivers")
	}
	fine := 0
	for _, s := range r.Sights {
		if s.Fine {
			fine++
			if s.Name == "" || s.Note == "" || !r.Inside(s.X, s.Y) {
				t.Errorf("sight %+v", s)
			}
		}
	}
	if fine == 0 || fine != r.Stats.FineSights {
		t.Errorf("%d fine sights, stats say %d", fine, r.Stats.FineSights)
	}

	// The same request gives the same region.
	again := build(t, w, req)
	for i := range r.Height {
		if r.Height[i] != again.Height[i] || r.Biome[i] != again.Biome[i] {
			t.Fatalf("pixel %d differs between two builds", i)
		}
	}
	if len(again.Sights) != len(r.Sights) || again.Sights[0].Name != r.Sights[0].Name {
		t.Errorf("the sights differ between two builds")
	}
}

func TestRegionPicturesAndProbe(t *testing.T) {
	w, lon, lat := coastWorld(t)
	r := build(t, w, region.Request{Lon: lon, Lat: lat, SizeKm: 800, Size: 512})
	for _, layer := range region.Layers {
		raw, err := r.Picture(layer)
		if err != nil {
			t.Fatalf("%s: %v", layer, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil || img.Bounds().Dx() != 512 || img.Bounds().Dy() != 512 {
			t.Fatalf("%s: %v, %v", layer, err, img.Bounds())
		}
	}
	if _, err := r.Picture("nonsense"); err == nil {
		t.Errorf("an unknown layer drew")
	}
	hm, err := r.Heightmap()
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(hm))
	if err != nil {
		t.Fatal(err)
	}
	if g16, ok := img.(*image.Gray16); !ok || g16.Bounds().Dx() != r.Size {
		t.Errorf("the heightmap is a %T of %v", img, img.Bounds())
	}
	land, sea := false, false
	for y := 0; y < r.Size; y += 16 {
		for x := 0; x < r.Size; x += 16 {
			p, ok := r.At(x, y)
			if !ok {
				t.Fatalf("no probe at %d, %d", x, y)
			}
			if p.Biome == "" {
				t.Fatalf("no biome at %d, %d", x, y)
			}
			if p.Water == "sea" {
				sea = true
				if p.Depth < 0 {
					t.Errorf("sea without depth: %+v", p)
				}
			} else if p.Water == "" {
				land = true
				if p.Height < 0 && p.Height < -50 {
					t.Errorf("dry land %.0f m below the sea: %+v", p.Height, p)
				}
			}
		}
	}
	if !land || !sea {
		t.Errorf("a coast region should show land and sea (land %v, sea %v)", land, sea)
	}
	if _, ok := r.At(-1, 0); ok {
		t.Errorf("a pixel off the raster was read")
	}
	if c := w.Countries; c != nil && len(c.Table) > 0 {
		named := false
		for _, l := range r.Labels {
			named = named || l.Kind == "country"
		}
		claimed := false
		for _, id := range r.Country {
			claimed = claimed || (id != world.CountryWater && id != world.CountryUnclaimed)
		}
		if claimed && !named {
			t.Errorf("countries on the region but no country names")
		}
	}
}
