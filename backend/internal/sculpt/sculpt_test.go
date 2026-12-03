package sculpt

import (
	"math"
	"strings"
	"testing"

	"planet/internal/geo"
)

// disc is a sketch of one round continent at lon0, lat0, r degrees across.
func disc(lon0, lat0, r float64) *Sketch {
	s := &Sketch{}
	c := geo.FromLonLat(lon0*math.Pi/180, lat0*math.Pi/180)
	for row := 0; row < H; row++ {
		for col := 0; col < W; col++ {
			lon := (-180 + cellDeg*(float64(col)+0.5)) * math.Pi / 180
			lat := (90 - cellDeg*(float64(row)+0.5)) * math.Pi / 180
			s.Land[row*W+col] = geo.Dist(geo.FromLonLat(lon, lat), c) < r*math.Pi/180
		}
	}
	return s
}

func TestSketchTextRoundTrips(t *testing.T) {
	s := disc(30, 10, 40)
	text := s.Text()
	if !strings.HasPrefix(text, "s1:") || len(text) > 2000 {
		t.Fatalf("sketch text %d long: %.40s", len(text), text)
	}
	back, err := ParseSketch(text)
	if err != nil || back.Land != s.Land {
		t.Fatalf("the sketch did not come back: %v", err)
	}
	if Canonical(text) != text || Canonical("nonsense") != "" || Canonical("") != "" {
		t.Fatal("canonical forms")
	}
	if (&Sketch{}).Text() != "" {
		t.Fatal("an empty sketch should write as no sketch")
	}
	if _, err := ParseSketch("s1:zzzzzz"); err == nil {
		t.Fatal("a run past the end was read")
	}
	// A cap of 40° holds (1 - cos 40°)/2 of the sphere.
	if f, want := s.LandFrac(), (1-math.Cos(40*math.Pi/180))/2; math.Abs(f-want) > 0.01 {
		t.Fatalf("land fraction %.4f, want %.4f", f, want)
	}
}

func TestSketchShapesTheGround(t *testing.T) {
	s := disc(0, 0, 30)
	in, out := s.At(0, 0), s.At(math.Pi, 0)
	if in < 0.99 || out > 0.01 {
		t.Fatalf("inside %.2f, outside %.2f", in, out)
	}
	if h := s.Shape(-4000, 0, 0, 0); h <= 0 {
		t.Fatalf("deep sea under drawn land stays %v", h)
	}
	if h := s.Shape(3000, 0, 0, 0); h != 3000 {
		t.Fatalf("mountains on drawn land were moved to %v", h)
	}
	if h := s.Shape(2000, 0, math.Pi, 0); h >= 0 {
		t.Fatalf("land in drawn sea stays at %v", h)
	}
}

func TestBrushes(t *testing.T) {
	text := `[{"k":"mountains","r":3,"s":9000,"p":[[10,0],[20,0]]},{"k":"bogus","r":1,"s":1,"p":[[0,0]]},{"k":"lower","r":2,"s":500,"p":[[190,95]]}]`
	strokes := ParseBrushes(text)
	if len(strokes) != 2 || strokes[0].Strength != 6000 || strokes[1].Points[0] != [2]float64{-170, 90} {
		t.Fatalf("strokes %+v", strokes)
	}
	if CanonicalBrushes(CanonicalBrushes(text)) != CanonicalBrushes(text) || CanonicalBrushes("[") != "" {
		t.Fatal("canonical brushes")
	}
	b := PrepareBrushes(text)
	on := b.Offset(geo.FromLonLat(15*math.Pi/180, 0), 0.5)
	off := b.Offset(geo.FromLonLat(15*math.Pi/180, 30*math.Pi/180), 0.5)
	if on < 3000 || off != 0 {
		t.Fatalf("a mountain stroke lifts %v on its path and %v far off", on, off)
	}
	if PrepareBrushes("") != nil || (*Brushes)(nil).Offset(geo.Vec3{Z: 1}, 0) != 0 {
		t.Fatal("no brushes should move nothing")
	}
}
