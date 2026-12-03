package render

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

func decode(t *testing.T, b []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func surface(level int) *world.Surface {
	g := grid.Get(level)
	s := &world.Surface{Level: level, Elevation: make([]float32, g.N)}
	for i := range s.Elevation {
		lon, lat := geo.LonLat(g.Pos[i])
		s.Elevation[i] = float32(3000*math.Sin(lat) + 2000*math.Cos(lon)*math.Cos(lat))
	}
	return s
}

func TestElevationIs16BitAndDecodesWithinOneStep(t *testing.T) {
	s := surface(6)
	b, err := Render(s, geo.EarthRadiusKm, "elevation", 256)
	if err != nil {
		t.Fatal(err)
	}
	img, ok := decode(t, b).(*image.Gray16)
	if !ok {
		t.Fatalf("elevation must be 16-bit gray, got %T", decode(t, b))
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 128 {
		t.Fatalf("size %v", img.Bounds())
	}
	for _, px := range [][2]int{{10, 20}, {128, 64}, {250, 100}} {
		p := grid.PixelDir(px[0], px[1], 256, 128)
		lon, lat := geo.LonLat(p)
		want := 3000*math.Sin(lat) + 2000*math.Cos(lon)*math.Cos(lat)
		got := float64(img.Gray16At(px[0], px[1]).Y)/65535*24000 - 12000
		if math.Abs(got-want) > 15 {
			t.Fatalf("pixel %v: decoded %v m, want %v m", px, got, want)
		}
	}
}

func TestNoSeamAtAntimeridianAndNoPinchAtPoles(t *testing.T) {
	s := surface(6)
	b, _ := Render(s, geo.EarthRadiusKm, "elevation", 512)
	img := decode(t, b).(*image.Gray16)
	for y := 0; y < 256; y += 5 {
		l, r := int(img.Gray16At(0, y).Y), int(img.Gray16At(511, y).Y)
		if d := l - r; d > 300 || d < -300 {
			t.Fatalf("seam at row %d: %d vs %d", y, l, r)
		}
	}
	for _, y := range []int{0, 255} {
		lo, hi := 65535, 0
		for x := 0; x < 512; x++ {
			v := int(img.Gray16At(x, y).Y)
			lo, hi = min(lo, v), max(hi, v)
		}
		if hi-lo > 200 {
			t.Fatalf("pole row %d varies by %d", y, hi-lo)
		}
	}
}

func TestCategoryPixelTakesTheIdWithTheMostWeight(t *testing.T) {
	// Two corners sharing an id outweigh the single nearest corner, so a border
	// runs straight between edge midpoints instead of around each cell.
	if got := majority([3]int{7, 3, 3}, [3]float32{0.4, 0.3, 0.3}); got != 3 {
		t.Fatalf("shared id must win: got %d", got)
	}
	if got := majority([3]int{7, 3, 3}, [3]float32{0.6, 0.2, 0.2}); got != 7 {
		t.Fatalf("a corner with over half the weight must win: got %d", got)
	}
	// Three different ids: the nearest corner.
	if got := majority([3]int{1, 2, 3}, [3]float32{0.3, 0.45, 0.25}); got != 2 {
		t.Fatalf("nearest corner must win among three ids: got %d", got)
	}
}

func TestCategoricalLayersNeverBlendIds(t *testing.T) {
	g := grid.Get(4)
	d := &world.Drift{Level: 4, Plate: make([]uint16, g.N), Crust: make([]uint8, g.N),
		Elevation: make([]float32, g.N), Boundary: make([]uint8, g.N), Orogeny: make([]uint8, g.N), Age: make([]float32, g.N)}
	for i := range d.Plate {
		d.Plate[i] = uint16(i % 7 * 30) // far-apart ids: any blending would produce ids not in the set
	}
	b, err := Render(d, geo.EarthRadiusKm, "plate", 256)
	if err != nil {
		t.Fatal(err)
	}
	img, ok := decode(t, b).(*image.Gray)
	if !ok {
		t.Fatalf("plate must be 8-bit gray, got %T", decode(t, b))
	}
	for _, v := range img.Pix {
		if v%30 != 0 || v > 180 {
			t.Fatalf("blended plate id %d", v)
		}
	}
}

func TestLayersAndUnknownLayer(t *testing.T) {
	s := surface(5)
	names := map[string]bool{}
	for _, l := range Layers(s) {
		names[l.Name] = true
	}
	if !names["elevation"] || !names["normals"] {
		t.Fatalf("surface layers: %v", names)
	}
	if _, err := Render(s, geo.EarthRadiusKm, "biome", 64); err == nil {
		t.Fatal("unknown layer must be an error")
	}
	if _, err := Render(s, geo.EarthRadiusKm, "elevation", 3); err == nil {
		t.Fatal("silly size must be an error")
	}
	b, _ := Render(s, geo.EarthRadiusKm, "normals", 64)
	if _, ok := decode(t, b).(*image.NRGBA); !ok {
		if _, ok := decode(t, b).(*image.RGBA); !ok {
			t.Fatalf("normals must be RGB8, got %T", decode(t, b))
		}
	}
}

func TestFrameRendering(t *testing.T) {
	g := grid.Get(4)
	f := &world.Frame{Elevation: make([]int16, g.N), Plate: make([]uint16, g.N), Crust: make([]uint8, g.N)}
	for i := range f.Elevation {
		f.Elevation[i] = int16(1000 * g.Pos[i].Z)
	}
	b, err := RenderFrame(f, 4, "elevation", 128)
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, b).(*image.Gray16)
	top := float64(img.Gray16At(5, 0).Y)/65535*24000 - 12000
	if top < 800 {
		t.Fatalf("north pole of the frame decodes to %v m", top)
	}
	if _, err := RenderFrame(f, 4, "biome", 128); err == nil {
		t.Fatal("frames only carry elevation, plate and crust")
	}
}

func TestPreviewIsColour(t *testing.T) {
	s := surface(5)
	b := Preview(64, s.Level, geo.EarthRadiusKm, s.Elevation, 0, nil, nil, nil, nil)
	img := decode(t, b)
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 32 {
		t.Fatalf("preview size %v", img.Bounds())
	}
}

func TestHeightmapPutsTheShoreAtMidGrey(t *testing.T) {
	g := grid.Get(4)
	elev := make([]float32, g.N)
	for i, p := range g.Pos {
		elev[i] = 500 + 3000*float32(p.Z) // sea level 500: the equator is the shore
	}
	b, err := Heightmap(4, elev, 500, 256)
	if err != nil {
		t.Fatal(err)
	}
	img, ok := decode(t, b).(*image.Gray16)
	if !ok || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 128 {
		t.Fatalf("want a 256 × 128 16-bit image, got %T %v", decode(t, b), decode(t, b).Bounds())
	}
	// One step is 24000 m / 65535; the rows either side of the equator are within 40 m of the shore.
	for _, y := range []int{63, 64} {
		if v := int(img.Gray16At(100, y).Y); v < 32768-120 || v > 32768+120 {
			t.Fatalf("row %d at the shore reads %d, want about 32768", y, v)
		}
	}
	// 3000 m above the shore: (3000 + 12000) / 24000 of the way from black to white.
	top, bottom := int(img.Gray16At(10, 0).Y), int(img.Gray16At(10, 127).Y)
	if want := 40959; top < want-200 || top > want+200 || bottom > 65535-want+200 {
		t.Fatalf("the poles read %d and %d, want about %d and %d", top, bottom, want, 65535-want)
	}
	if _, err := Heightmap(4, elev, 500, 7); err == nil {
		t.Fatal("silly size must be an error")
	}
}

func TestDerivedAndOptionalLayers(t *testing.T) {
	g := grid.Get(4)
	f := func(v float32) []float32 {
		out := make([]float32, g.N)
		for i := range out {
			out[i] = v
		}
		return out
	}
	// Warm and wet in the north, frozen in the south.
	c := &world.Climate{Level: 4, TempA: f(27), TempB: f(27), TempWarm: f(28), TempCold: f(26), PrecipA: f(1500), PrecipB: f(1500),
		WindA: [2][]float32{f(0), f(0)}, WindB: [2][]float32{f(0), f(0)}, Current: [2][]float32{f(0), f(0)}, Ice: f(0)}
	for i, p := range g.Pos {
		if p.Z < 0 {
			c.TempA[i], c.TempB[i], c.TempWarm[i], c.TempCold[i] = -30, -40, -20, -50
		}
	}
	b, err := Render(c, geo.EarthRadiusKm, "koppen", 64)
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, b).(*image.Gray)
	if north, south := img.GrayAt(5, 2).Y, img.GrayAt(5, 29).Y; north != 1 || south != 30 {
		t.Fatalf("Köppen ids %d in the north and %d in the south, want 1 (Af) and 30 (EF)", north, south)
	}
	if _, err := DebugPNG(c, geo.EarthRadiusKm, "koppen", 64, 0); err != nil {
		t.Fatal(err)
	}

	// A climate with months serves a layer for each, and its Köppen classes
	// are read from them: hot and all but rainless here.
	before := len(Layers(c))
	if _, err := Render(c, geo.EarthRadiusKm, "temperature01", 64); err == nil {
		t.Fatal("a month's layer from a climate without months")
	}
	for m := 0; m < 12; m++ {
		c.TempMonth, c.PrecipMonth = append(c.TempMonth, f(40)), append(c.PrecipMonth, f(5))
	}
	c.PrecipMonth[11] = f(300)
	infos := map[string]LayerInfo{}
	for _, l := range Layers(c) {
		infos[l.Name] = l
	}
	if len(infos) != before+24 {
		t.Fatalf("%d layers with months, %d without", len(infos), before)
	}
	if l := infos["temperature01"]; l.Format != "gray16" || l.Min != TempMin || l.Max != TempMax || l.Unit != "°C" {
		t.Fatalf("temperature01: %+v", l)
	}
	if l := infos["precipitation12"]; l.Format != "gray16" || l.Min != 0 || l.Max != 2000 || l.Unit != "mm/month" {
		t.Fatalf("precipitation12: %+v", l)
	}
	for layer, want := range map[string]int{"temperature03": 49151, "precipitation01": 164, "precipitation12": 9830} {
		b, err := Render(c, geo.EarthRadiusKm, layer, 64)
		if err != nil {
			t.Fatal(err)
		}
		if v := int(decode(t, b).(*image.Gray16).Gray16At(5, 2).Y); v < want-2 || v > want+2 {
			t.Fatalf("%s reads %d, want %d", layer, v, want)
		}
	}
	if b, err = Render(c, geo.EarthRadiusKm, "koppen", 64); err != nil {
		t.Fatal(err)
	}
	if north := decode(t, b).(*image.Gray).GrayAt(5, 2).Y; north != 4 {
		t.Fatalf("Köppen id %d from the months, want 4 (BWh)", north)
	}

	// Countries serve a population layer only once people have been counted.
	names := func(o *world.Countries) []string {
		var n []string
		for _, l := range Layers(o) {
			n = append(n, l.Name)
		}
		return n
	}
	bare := &world.Countries{Level: 4, Country: make([]uint8, g.N)}
	if got := names(bare); len(got) != 1 || got[0] != "country" {
		t.Fatalf("layers without people: %v", got)
	}
	bare.Density = f(100)
	if got := names(bare); len(got) != 2 || got[1] != "population" {
		t.Fatalf("layers with people: %v", got)
	}
	if _, err := Render(bare, geo.EarthRadiusKm, "population", 64); err != nil {
		t.Fatal(err)
	}
}

func TestPostcardShowsTheLandFromSpace(t *testing.T) {
	// One round continent centred on lon 120°, lat 10°; sea everywhere else.
	g := grid.Get(6)
	elev := make([]float32, g.N)
	centre := geo.FromLonLat(120*math.Pi/180, 10*math.Pi/180)
	for i := range elev {
		elev[i] = -3000
		if geo.Dist(g.Pos[i], centre) < 0.6 {
			elev[i] = 400
		}
	}
	b := Postcard(6, geo.EarthRadiusKm, elev, 0, nil, nil, nil, nil)
	img := decode(t, b)
	if img.Bounds().Dx() != PostcardWidth || img.Bounds().Dy() != PostcardHeight {
		t.Fatalf("size %v", img.Bounds())
	}
	at := func(x, y int) (r, g, b float64) {
		cr, cg, cb, _ := img.At(x, y).RGBA()
		return float64(cr) / 65535, float64(cg) / 65535, float64(cb) / 65535
	}
	// The corner is the dark of space, give or take a star.
	if r, g, b := at(3, PostcardHeight-4); r+g+b > 0.25 {
		t.Fatalf("corner is %.2f %.2f %.2f, want near black", r, g, b)
	}
	// The planet is turned so the land faces the viewer: green in the middle…
	if r, g, b := at(PostcardWidth/2, PostcardHeight/2); !(g > b && g > 0.2) || r > g {
		t.Fatalf("middle is %.2f %.2f %.2f, want land", r, g, b)
	}
	// …and sea toward the edge of the disc, on its lit side.
	if r, g, b := at(PostcardWidth/2-200, PostcardHeight/2-60); !(b > g && b > r) {
		t.Fatalf("near the limb is %.2f %.2f %.2f, want sea", r, g, b)
	}
	// Lit from the upper left: the lower right of the disc is in shadow.
	lr, lg, lb := at(PostcardWidth/2-150, PostcardHeight/2-150)
	sr, sg, sb := at(PostcardWidth/2+170, PostcardHeight/2+170)
	if !(lr+lg+lb > 2*(sr+sg+sb)) {
		t.Fatalf("lit side %.2f, far side %.2f", lr+lg+lb, sr+sg+sb)
	}
	if again := Postcard(6, geo.EarthRadiusKm, elev, 0, nil, nil, nil, nil); !bytes.Equal(b, again) {
		t.Fatal("the same world gave another picture")
	}
}
