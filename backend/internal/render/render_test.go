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
	b, err := Render(s, "elevation", 256)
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
	b, _ := Render(s, "elevation", 512)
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
	b, err := Render(d, "plate", 256)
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
	if _, err := Render(s, "biome", 64); err == nil {
		t.Fatal("unknown layer must be an error")
	}
	if _, err := Render(s, "elevation", 3); err == nil {
		t.Fatal("silly size must be an error")
	}
	b, _ := Render(s, "normals", 64)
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
	b := Preview(64, s.Level, s.Elevation, 0, nil, nil, nil)
	img := decode(t, b)
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 32 {
		t.Fatalf("preview size %v", img.Bounds())
	}
}
