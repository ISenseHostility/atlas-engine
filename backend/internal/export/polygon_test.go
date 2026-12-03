package export

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/stages/stagetest"
	"planet/internal/vector"
	"planet/internal/world"
)

// checkPolygons fails unless every ring lies on the map, is closed, has at
// least four points, and runs anticlockwise as an outer ring or clockwise as
// a hole.
func checkPolygons(t *testing.T, what string, polys [][][][2]float64) {
	t.Helper()
	for i, poly := range polys {
		if len(poly) == 0 {
			t.Fatalf("%s: polygon %d has no rings", what, i)
		}
		for k, ring := range poly {
			if len(ring) < 4 || ring[0] != ring[len(ring)-1] {
				t.Fatalf("%s: polygon %d ring %d is open or too short: %d points", what, i, k, len(ring))
			}
			for _, p := range ring {
				if math.Abs(p[0]) > 180 || math.Abs(p[1]) > 90 {
					t.Fatalf("%s: point %v is off the map", what, p)
				}
			}
			if a := area(ring); a == 0 || (k == 0) != (a > 0) {
				t.Fatalf("%s: polygon %d ring %d has area %v (outer rings anticlockwise, holes clockwise)", what, i, k, a)
			}
		}
	}
}

// sphereArea is the area of polygons on the unit sphere, outer rings less
// holes, taking each edge as running evenly in lon/lat.
func sphereArea(polys [][][][2]float64) float64 {
	const rad = math.Pi / 180
	sum := 0.0
	for _, poly := range polys {
		for _, ring := range poly {
			for k := 1; k < len(ring); k++ {
				a, b := ring[k-1], ring[k]
				sum -= (b[0] - a[0]) * rad * (math.Sin(a[1]*rad) + math.Sin(b[1]*rad)) / 2
			}
		}
	}
	return sum
}

// covers reports whether a point in degrees lies in one of the polygons.
func covers(polys [][][][2]float64, p [2]float64) bool {
	for _, poly := range polys {
		if !contains(poly[0], p) {
			continue
		}
		inHole := false
		for _, h := range poly[1:] {
			inHole = inHole || contains(h, p)
		}
		if !inHole {
			return true
		}
	}
	return false
}

// classOf marks the cells of a grid where in holds with class 1.
func classOf(g *grid.Grid, in func(p geo.Vec3) bool) []int32 {
	class := make([]int32, g.N)
	for i, p := range g.Pos {
		if in(p) {
			class[i] = 1
		}
	}
	return class
}

// polysOf runs class 1 through the same steps as an export, and gives its
// polygons and the area of its cells on the unit sphere.
func polysOf(g *grid.Grid, class []int32) ([][][][2]float64, float64) {
	cells := 0.0
	for i, c := range class {
		if c == 1 {
			cells += float64(g.Area[i])
		}
	}
	south := class[g.Nearest(geo.Vec3{Z: -1})] == 1
	return polygons(tidy(g, vector.Outlines(g, class)[1]), south), cells
}

// at is a point in degrees from radians.
func at(lon, lat float64) [2]float64 { return [2]float64{lon * deg, lat * deg} }

// checkShape checks the polygons of class 1, their area against the cells',
// and which points they cover.
func checkShape(t *testing.T, what string, g *grid.Grid, class []int32, tol float64, in, out [][2]float64) [][][][2]float64 {
	t.Helper()
	polys, cells := polysOf(g, class)
	checkPolygons(t, what, polys)
	got := sphereArea(polys)
	t.Logf("%s: %d polygons, area %.4f against %.4f in cells (%+.1f %%)", what, len(polys), got, cells, 100*(got/cells-1))
	if math.Abs(got-cells) > tol*cells {
		t.Errorf("%s: area %.4f, the cells cover %.4f", what, got, cells)
	}
	for _, p := range in {
		if !covers(polys, p) {
			t.Errorf("%s: %v should be inside", what, p)
		}
	}
	for _, p := range out {
		if covers(polys, p) {
			t.Errorf("%s: %v should be outside", what, p)
		}
	}
	return polys
}

// shapeTol is how far the polygons' area may stray from the cells' on the
// coarse grid (spacing about 4°).
const shapeTol = 0.05

func TestPolygonsAcrossTheAntimeridian(t *testing.T) {
	g := grid.Get(4)
	centre := geo.FromLonLat(math.Pi, 0.2)
	class := classOf(g, func(p geo.Vec3) bool { return geo.Dist(p, centre) < 0.4 })
	polys := checkShape(t, "straddling cap", g, class, shapeTol,
		[][2]float64{at(math.Pi-0.1, 0.2), at(-math.Pi+0.1, 0.2)}, [][2]float64{at(0, 0.2), at(2, 0.2), at(-2, 0.2)})
	west, east := false, false
	for _, poly := range polys {
		for _, p := range poly[0] {
			west = west || p[0] == 180
			east = east || p[0] == -180
		}
	}
	if len(polys) != 2 || !west || !east {
		t.Fatalf("want a part on each side of the antimeridian, got %d polygons", len(polys))
	}
}

func TestPolygonsOfPolarCaps(t *testing.T) {
	g := grid.Get(4)
	caps := []struct {
		name   string
		in     func(p geo.Vec3) bool
		pole   float64
		inside [][2]float64
	}{
		{"south cap", func(p geo.Vec3) bool { return p.Z < -0.75 }, -90, [][2]float64{{0, -89.9}, {123, -60}, {-170, -55}}},
		{"north cap", func(p geo.Vec3) bool { return p.Z > 0.75 }, 90, [][2]float64{{0, 89.9}, {-45, 60}, {179, 55}}},
		// Off the pole, so its edge runs north and south as it goes round.
		{"leaning north cap", func(p geo.Vec3) bool { return geo.Dist(p, geo.FromLonLat(2.5, 1.1)) < 0.7 }, 90,
			[][2]float64{{0, 89.9}, {143, 50}, {-130, 75}}},
	}
	for _, c := range caps {
		polys := checkShape(t, c.name, g, classOf(g, c.in), shapeTol, c.inside, [][2]float64{{0, 0}, {0, -c.pole + 0.1}})
		if len(polys) != 1 || len(polys[0]) != 1 {
			t.Fatalf("%s: want one polygon without holes, got %d", c.name, len(polys))
		}
		reaches := false
		for _, p := range polys[0][0] {
			reaches = reaches || p[1] == c.pole
		}
		if !reaches {
			t.Fatalf("%s does not reach %v°", c.name, c.pole)
		}
	}
}

func TestPolygonWithAnEnclave(t *testing.T) {
	g := grid.Get(4)
	centre := geo.FromLonLat(0.5, 0.2)
	class := classOf(g, func(p geo.Vec3) bool { d := geo.Dist(p, centre); return d < 0.7 && d > 0.25 })
	polys := checkShape(t, "ring with an enclave", g, class, shapeTol,
		[][2]float64{at(0.5, 0.2+0.45), at(0.5+0.5, 0.2)}, [][2]float64{at(0.5, 0.2), at(2, 0)})
	if len(polys) != 1 || len(polys[0]) != 2 {
		t.Fatalf("want one polygon with one hole, got %d polygons, the first of %d rings", len(polys), len(polys[0]))
	}
}

func TestPolygonOfEverythingButAPatch(t *testing.T) {
	g := grid.Get(4)
	centre := geo.FromLonLat(1, 0.3)
	class := classOf(g, func(p geo.Vec3) bool { return geo.Dist(p, centre) > 0.25 })
	polys := checkShape(t, "all but a patch", g, class, shapeTol,
		[][2]float64{{0, -89.9}, {0, 89.9}, {-179.9, 0}, {179.9, 0}}, [][2]float64{at(1, 0.3)})
	if len(polys) != 1 || len(polys[0]) != 2 || !reflect.DeepEqual(polys[0][0], wholeMap()) {
		t.Fatalf("want the whole map with one hole, got %v", polys)
	}
	// With the patch on the antimeridian, it is cut out of the map's edges.
	centre = geo.FromLonLat(math.Pi, -0.3)
	class = classOf(g, func(p geo.Vec3) bool { return geo.Dist(p, centre) > 0.25 })
	checkShape(t, "all but a patch on the antimeridian", g, class, shapeTol,
		[][2]float64{{0, -89.9}, {0, 89.9}, {0, 0}}, [][2]float64{at(math.Pi-0.05, -0.3), at(-math.Pi+0.05, -0.3)})
}

func TestPolygonOfABandRoundTheEquator(t *testing.T) {
	g := grid.Get(4)
	edge := math.Sin(0.35)
	band := classOf(g, func(p geo.Vec3) bool { return math.Abs(p.Z) < edge })
	polys := checkShape(t, "band", g, band, shapeTol,
		[][2]float64{{-179.9, 0}, {-90, 5}, {0, -5}, {90, 0}, {179.9, 0}}, [][2]float64{{0, 89.9}, {0, -89.9}, {100, 40}, {-100, -40}})
	if len(polys) != 1 {
		t.Fatalf("want the band as one polygon, got %d", len(polys))
	}
	for _, ring := range polys[0] {
		for _, p := range ring {
			if math.Abs(p[1]) > 0.35*deg+5 {
				t.Fatalf("the band reaches %v", p)
			}
		}
	}
	// A southern half with a hook that reaches over the antimeridian: its edge
	// crosses it three times on its way round.
	hook := classOf(g, func(p geo.Vec3) bool {
		lon, lat := geo.LonLat(p)
		lon, lat = lon*deg, lat*deg
		return lat < 0 || (lon > 160 && lon < 170 && lat < 35) || (lat > 22 && lat < 35 && (lon > 160 || lon < -160))
	})
	checkShape(t, "half with a hook", g, hook, shapeTol,
		[][2]float64{{175, 29}, {-170, 29}, {165, 15}, {0, -45}, {0, -89.9}}, [][2]float64{{175, 12}, {-170, 12}, {0, 45}, {175, 45}, {0, 89.9}})
	if rings := tidy(g, vector.Outlines(g, hook)[1]); len(rings) != 1 {
		t.Fatalf("the hook should have one ring, got %d", len(rings))
	} else if _, arcs := pieces(unroll(vector.LonLat(rings[0]))); len(arcs) != 3 {
		t.Fatalf("the hook's ring should cross the antimeridian 3 times, got %d", len(arcs))
	}
	// Its opposite is two caps.
	caps := classOf(g, func(p geo.Vec3) bool { return math.Abs(p.Z) >= edge })
	polys = checkShape(t, "two caps", g, caps, shapeTol, [][2]float64{{0, 89.9}, {0, -89.9}}, [][2]float64{{0, 0}, {179.9, 0}})
	if len(polys) != 2 {
		t.Fatalf("want two caps, got %d polygons", len(polys))
	}
}

func TestPolygonsOfAllOrNothing(t *testing.T) {
	if got := polygons(nil, true); !reflect.DeepEqual(got, [][][][2]float64{{wholeMap()}}) {
		t.Fatalf("a class over the whole planet gave %v", got)
	}
	if got := polygons(nil, false); got == nil || len(got) != 0 {
		t.Fatalf("an empty class gave %v", got)
	}
}

func TestGeoJSONFillsTheRightSideOfEveryOutline(t *testing.T) {
	raw, err := GeoJSON(awkward())
	if err != nil {
		t.Fatal(err)
	}
	polys := decodePolygons(t, raw)
	lonLat := func(lon, lat float64) [2]float64 { return at(lon, lat) }
	places := []struct {
		name  string
		p     [2]float64
		in    []string
		notIn []string
	}{
		{"near the south pole", lonLat(0.3, -1.45), []string{"land", "country-1"}, []string{"lake", "country-2", "country-3", "country-4"}},
		{"far side of the south cap", lonLat(-2.5, -1.2), []string{"land", "country-1"}, []string{"lake", "country-4"}},
		{"in the lake", lonLat(1.0, -1.3), []string{"land", "lake"}, []string{"country-1"}},
		{"east of the antimeridian", lonLat(-math.Pi+0.15, 0.3), []string{"land", "country-3"}, []string{"country-2", "country-1"}},
		{"west of the antimeridian", lonLat(math.Pi-0.15, 0.3), []string{"land", "country-2"}, []string{"country-3", "country-4"}},
		{"near the north pole", lonLat(2, 1.45), []string{"land", "country-4"}, []string{"country-1", "lake"}},
		{"the unclaimed island", lonLat(0.5, 0.6), []string{"land"}, []string{"country-1", "country-2", "country-3", "country-4"}},
		{"open sea", lonLat(0, 0), nil, []string{"land", "lake", "country-1", "country-2", "country-3", "country-4"}},
		{"open sea in the south", lonLat(-1, -0.8), nil, []string{"land", "country-1"}},
	}
	for _, pl := range places {
		for _, id := range pl.in {
			if !covers(polys[id], pl.p) {
				t.Errorf("%s should be inside %s", pl.name, id)
			}
		}
		for _, id := range pl.notIn {
			if covers(polys[id], pl.p) {
				t.Errorf("%s should not be inside %s", pl.name, id)
			}
		}
	}
}

// decodePolygons reads the MultiPolygons of a GeoJSON export, by kind, and
// countries by "country-<id>".
func decodePolygons(t *testing.T, raw []byte) map[string][][][][2]float64 {
	t.Helper()
	var fc struct {
		Features []struct {
			Properties map[string]any `json:"properties"`
			Geometry   struct {
				Type        string          `json:"type"`
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &fc); err != nil {
		t.Fatal(err)
	}
	out := map[string][][][][2]float64{}
	for _, f := range fc.Features {
		if f.Geometry.Type != "MultiPolygon" {
			continue
		}
		var polys [][][][2]float64
		if err := json.Unmarshal(f.Geometry.Coordinates, &polys); err != nil {
			t.Fatal(err)
		}
		key, _ := f.Properties["kind"].(string)
		if key == "country" {
			key = "country-" + jsonNum(f.Properties["id"])
		}
		out[key] = polys
	}
	return out
}

func jsonNum(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestGeoJSONPolygonsOfARealWorld(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the pipeline")
	}
	out := stagetest.Run(t, stagetest.Small(), "countries")
	er := out["erosion"].(*world.Erosion)
	hy := out["hydrology"].(*world.Hydrology)
	co := out["countries"].(*world.Countries)
	m := &Map{Seed: "real", Level: er.Level, Ocean: er.Ocean, Lake: hy.Lake, Rivers: hy.Rivers, Countries: co}
	raw, err := GeoJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	polys := decodePolygons(t, raw)
	for kind, p := range polys {
		checkPolygons(t, kind, p)
	}
	g := grid.Get(er.Level)
	r2 := co.RadiusKm * co.RadiusKm
	land := 0.0
	cells := map[int]int{}
	for i := 0; i < g.N; i++ {
		if er.Ocean[i] == 0 {
			land += float64(g.Area[i]) * r2
		}
		cells[int(co.Country[i])]++
	}
	got := sphereArea(polys["land"]) * r2
	t.Logf("land: %.0f km² against %.0f km² in cells (%+.2f %%)", got, land, 100*(got/land-1))
	if math.Abs(got-land) > 0.05*land {
		t.Errorf("the land polygons cover %.0f km², the land cells %.0f km²", got, land)
	}
	worst, checked := 0.0, 0
	for _, c := range co.Table {
		if cells[c.ID] < 30 {
			continue
		}
		checked++
		got := sphereArea(polys["country-"+jsonNum(c.ID)]) * r2
		e := got/c.AreaKm2 - 1
		if math.Abs(e) > math.Abs(worst) {
			worst = e
		}
		if math.Abs(e) > 0.12 {
			t.Errorf("country %d (%d cells): polygons cover %.0f km², its area is %.0f km²", c.ID, cells[c.ID], got, c.AreaKm2)
		}
	}
	t.Logf("%d countries checked, worst area error %+.2f %%", checked, 100*worst)
	if checked == 0 {
		t.Fatal("no country of 30 cells or more")
	}
}
