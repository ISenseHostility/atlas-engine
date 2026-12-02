package erosion

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
)

func TestReboundFollowsTheRegionNotTheValley(t *testing.T) {
	g := grid.Get(7)
	const deg = math.Pi / 180
	before := make([]float64, g.N)
	after := make([]float64, g.N)
	var plain, valley, shoulder, far []int
	for i, p := range g.Pos {
		lon, lat := geo.LonLat(p)
		lon, lat = lon/deg, lat/deg
		before[i] = 1000
		after[i] = 1000
		switch {
		case math.Abs(lat-40) < 12 && math.Abs(lon) < 12:
			// A region 2600 km across that lost 100 m everywhere.
			after[i] = 900
			if math.Abs(lat-40) < 5 && math.Abs(lon) < 5 {
				plain = append(plain, i)
			}
		case math.Abs(lat+40) < 12 && math.Abs(lon) < 0.4:
			// A valley one or two cells wide, cut 100 m into a plateau.
			after[i] = 900
			valley = append(valley, i)
		case math.Abs(lat+40) < 10 && math.Abs(lon) > 0.6 && math.Abs(lon) < 1.2:
			shoulder = append(shoulder, i)
		case math.Abs(lon) > 120:
			far = append(far, i)
		}
	}
	up := rebound(g, before, after)
	mean := func(cells []int) float64 {
		if len(cells) == 0 {
			t.Fatal("no cells selected")
		}
		s := 0.0
		for _, i := range cells {
			s += float64(up[i])
		}
		return s / float64(len(cells))
	}
	if m := mean(plain); math.Abs(m-82) > 4 {
		t.Fatalf("a wide region that lost 100 m floats up %v m, want about 82", m)
	}
	v, s := mean(valley), mean(shoulder)
	if v > 30 || v <= 0 {
		t.Fatalf("a narrow valley cut 100 m floats up %v m: it should rise with its region, a little", v)
	}
	if s <= 0 || math.Abs(s-v) > 0.5*v {
		t.Fatalf("the valley rises %v m and the plateau beside it %v m: they should rise together", v, s)
	}
	if m := mean(far); m != 0 {
		t.Fatalf("land a third of the planet away moved %v m", m)
	}
}
