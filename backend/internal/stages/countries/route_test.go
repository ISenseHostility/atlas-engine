package countries

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/world"
)

func crowKm(out *world.Countries, l *land, a, b int) float64 {
	return kmBetween(l.g, siteCell(out, a), siteCell(out, b))
}

func TestRoutesFollowTheRoads(t *testing.T) {
	l := flatLand()
	s := defaults()
	s.count, s.cities = 10, 30
	out := build(l, s, 5)
	n := Sites(out)
	if n != len(out.Table)+len(out.Cities) || n < 20 {
		t.Fatalf("%d towns", n)
	}
	const deg = 180 / math.Pi
	for _, pair := range [][2]int{{0, 1}, {0, n - 1}, {3, n / 2}, {n - 2, n - 1}} {
		r, err := FindRoute(out, pair[0], pair[1])
		if err != nil || !r.Found {
			t.Fatalf("towns %v on one land: %+v, %v", pair, r, err)
		}
		crow := crowKm(out, l, pair[0], pair[1])
		if r.Km < math.Floor(crow) || r.Km > 4*crow+200 {
			t.Fatalf("towns %v: %.0f km by road, %.0f km as the crow flies", pair, r.Km, crow)
		}
		if len(r.Points) < 2 {
			t.Fatalf("towns %v: a route of %d points", pair, len(r.Points))
		}
		// The line starts at one town and ends at the other.
		for k, site := range pair {
			p := r.Points[k*(len(r.Points)-1)]
			at := geo.FromLonLat(p[0]/deg, p[1]/deg)
			if d := geo.Dist(at, l.g.Pos[siteCell(out, site)]) * geo.EarthRadiusKm; d > 1 {
				t.Fatalf("towns %v: the route ends %.0f km from town %d", pair, d, site)
			}
		}
		for _, v := range r.Via {
			if v < 0 || v >= n || v == pair[0] || v == pair[1] {
				t.Fatalf("towns %v pass through %v", pair, r.Via)
			}
		}
		back, _ := FindRoute(out, pair[1], pair[0])
		if back.Km != r.Km || len(back.Via) != len(r.Via) {
			t.Fatalf("towns %v: %.0f km there, %.0f km back", pair, r.Km, back.Km)
		}
	}
	same, err := FindRoute(out, 4, 4)
	if err != nil || !same.Found || same.Km != 0 {
		t.Fatalf("a town to itself: %+v, %v", same, err)
	}
	for _, bad := range [][2]int{{-1, 2}, {0, n}} {
		if _, err := FindRoute(out, bad[0], bad[1]); err == nil {
			t.Fatalf("towns %v are not on the map, yet a route came back", bad)
		}
	}
}

func TestNoRouteAcrossWaterWithoutLanes(t *testing.T) {
	l := seaBelt()
	s := defaults()
	s.count, s.cities, s.sea = 10, 30, 0
	out := build(l, s, 5)
	// The sea lies around the X = 0 circle.
	east, west := -1, -1
	for site := 0; site < Sites(out); site++ {
		if x := l.g.Pos[siteCell(out, site)].X; x > 0 && east < 0 {
			east = site
		} else if x < 0 && west < 0 {
			west = site
		}
	}
	if east < 0 || west < 0 {
		t.Fatal("the test needs a town on each side of the sea")
	}
	r, err := FindRoute(out, east, west)
	if err != nil || r.Found || r.Km != 0 || len(r.Points) != 0 {
		t.Fatalf("a route across the sea: %+v, %v", r, err)
	}
}

func TestNoRoadsNoRoute(t *testing.T) {
	l := flatLand()
	s := defaults()
	s.count, s.cities, s.roads = 6, 10, 0
	out := build(l, s, 5)
	r, err := FindRoute(out, 0, 1)
	if err != nil || r.Found {
		t.Fatalf("a route on a world without roads: %+v, %v", r, err)
	}
}
