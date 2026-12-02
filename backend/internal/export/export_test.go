package export

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

const deg = 180 / math.Pi

// A small world that is awkward on a flat map:
//   - country 1 covers the south pole, with a lake in it;
//   - countries 2 and 3 share an island that straddles the antimeridian;
//   - country 4 covers the north pole;
//   - one more island belongs to no one.
var (
	lakeAt     = geo.FromLonLat(1.0, -1.3)
	straddleAt = geo.FromLonLat(math.Pi, 0.3)
	emptyAt    = geo.FromLonLat(0.5, 0.6)
)

func awkward() *Map {
	g := grid.Get(5)
	m := &Map{Seed: "test <world>", Level: 5, Ocean: make([]uint8, g.N), Lake: make([]uint8, g.N)}
	co := &world.Countries{Level: 5, Country: make([]uint8, g.N)}
	for i, p := range g.Pos {
		lon, _ := geo.LonLat(p)
		m.Ocean[i] = 1
		switch {
		case geo.Dist(p, lakeAt) < 0.1:
			m.Ocean[i], m.Lake[i] = 0, 1
		case geo.Dist(p, geo.Vec3{Z: -1}) < 0.5:
			m.Ocean[i], co.Country[i] = 0, 1
		case geo.Dist(p, straddleAt) < 0.4 && lon > 0:
			m.Ocean[i], co.Country[i] = 0, 2
		case geo.Dist(p, straddleAt) < 0.4:
			m.Ocean[i], co.Country[i] = 0, 3
		case geo.Dist(p, geo.Vec3{Z: 1}) < 0.3:
			m.Ocean[i], co.Country[i] = 0, 4
		case geo.Dist(p, emptyAt) < 0.3:
			m.Ocean[i], co.Country[i] = 0, world.CountryUnclaimed
		}
	}
	for id := 1; id <= 4; id++ {
		co.Table = append(co.Table, world.CountryInfo{ID: id, Name: "Land" + strconv.Itoa(id), CapitalName: "Seat" + strconv.Itoa(id),
			CapitalLon: 179.5, CapitalLat: 17, LabelLon: -179, LabelLat: 17, Color: id + 8, AreaKm2: 1e6, Population: 2e6, CapitalPopulation: 1e5})
	}
	co.Cities = []world.City{{Name: "Tom & Jerry", Lon: 30, Lat: 35, Country: 0, Population: 900}, {Name: "Port", Lon: -179.2, Lat: 16, Country: 3, Population: 5000}}
	co.Sights = []world.Sight{{Kind: world.SightVolcano, Name: "Mount Ash", Lon: 178, Lat: 18, Note: "3,000 m · a volcano over a hotspot", Major: true}}
	co.Cultures = []world.CultureInfo{{ID: 1, Name: "Vethan"}}
	co.Table[0].Culture = 1
	co.Features = []world.Feature{{Kind: world.PlaceOcean, Name: "Wide Ocean", Lon: 0, Lat: 0, Size: 3e8}, {Kind: world.PlaceRiver, Name: "Flow", Lon: 170, Lat: 20, Size: 900}}
	// A road and a river that both step across the antimeridian.
	co.Roads = []world.Road{{Points: [][2]float32{{176, 16}, {179, 17}, {-178, 18}, {-175, 17}}}}
	m.Rivers = []world.River{{Order: 2, Points: [][3]float32{{177, 20, 400}, {179.5, 21, 500}, {-179, 22, 600}}}, {Order: 1, Points: [][3]float32{{28, 34, 300}, {29, 35, 350}}}}
	m.Countries = co
	return m
}

func TestGeoJSONHoldsEveryKindAndNoLineCrossesTheEdge(t *testing.T) {
	raw, err := GeoJSON(awkward())
	if err != nil {
		t.Fatal(err)
	}
	var fc struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Features []struct {
			Type       string         `json:"type"`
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
	if fc.Type != "FeatureCollection" || fc.Name != "test <world>" {
		t.Fatalf("collection %q named %q", fc.Type, fc.Name)
	}
	kinds := map[string]int{}
	for _, f := range fc.Features {
		kind, _ := f.Properties["kind"].(string)
		kinds[kind]++
		switch f.Geometry.Type {
		case "Point":
			var p [2]float64
			if err := json.Unmarshal(f.Geometry.Coordinates, &p); err != nil || math.Abs(p[0]) > 180 || math.Abs(p[1]) > 90 {
				t.Fatalf("%s point %s: %v", kind, f.Geometry.Coordinates, err)
			}
		case "MultiLineString":
			var parts [][][2]float64
			if err := json.Unmarshal(f.Geometry.Coordinates, &parts); err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
			if len(parts) == 0 && kind != "border" {
				t.Fatalf("%s has no lines", kind)
			}
			for _, part := range parts {
				if len(part) < 2 {
					t.Fatalf("%s has a line of %d points", kind, len(part))
				}
				for k, p := range part {
					if math.Abs(p[0]) > 180 || math.Abs(p[1]) > 90 {
						t.Fatalf("%s point %v is off the map", kind, p)
					}
					if k > 0 && math.Abs(p[0]-part[k-1][0]) > 180 {
						t.Fatalf("%s line jumps across the map from %v to %v", kind, part[k-1], p)
					}
				}
			}
		default:
			t.Fatalf("%s has geometry %q", kind, f.Geometry.Type)
		}
	}
	want := map[string]int{"coast": 1, "lakeshore": 1, "country": 4, "border": 1, "river": 2, "road": 1, "capital": 4, "city": 2, "place": 2, "sight": 1}
	for kind, n := range want {
		if kinds[kind] != n {
			t.Fatalf("%d features of kind %s, want %d (all: %v)", kinds[kind], kind, n, kinds)
		}
	}
	// The road was cut in two at the antimeridian, with a point on each edge.
	for _, f := range fc.Features {
		if f.Properties["kind"] != "road" {
			continue
		}
		var parts [][][2]float64
		json.Unmarshal(f.Geometry.Coordinates, &parts)
		if len(parts) != 2 || parts[0][len(parts[0])-1][0] != 180 || parts[1][0][0] != -180 {
			t.Fatalf("road parts: %v", parts)
		}
	}
}

var pathOf = regexp.MustCompile(`<path id="([^"]+)"[^>]* d="([^"]*)"`)

// inside tests a point against SVG path data made of M, L, H, V and Z, under
// the even-odd rule.
func inside(t *testing.T, d string, x, y float64) bool {
	t.Helper()
	tokens := regexp.MustCompile(`[MLHVZ]|-?[0-9.]+`).FindAllString(d, -1)
	var poly [][2]float64
	odd := false
	closeUp := func() {
		for i := range poly {
			a, b := poly[i], poly[(i+1)%len(poly)]
			if (a[1] > y) != (b[1] > y) && x < a[0]+(y-a[1])/(b[1]-a[1])*(b[0]-a[0]) {
				odd = !odd
			}
		}
		poly = nil
	}
	num := func(i int) float64 {
		v, err := strconv.ParseFloat(tokens[i], 64)
		if err != nil {
			t.Fatalf("path data: %v", err)
		}
		return v
	}
	cx, cy := 0.0, 0.0
	for i := 0; i < len(tokens); i++ {
		switch tokens[i] {
		case "M", "L":
			cx, cy = num(i+1), num(i+2)
			i += 2
		case "H":
			cx = num(i + 1)
			i++
		case "V":
			cy = num(i + 1)
			i++
		case "Z":
			closeUp()
			continue
		}
		poly = append(poly, [2]float64{cx, cy})
	}
	return odd
}

func TestSVGFillsTheRightSideOfEveryOutline(t *testing.T) {
	svg := string(SVG(awkward()))
	paths := map[string]string{}
	for _, m := range pathOf.FindAllStringSubmatch(svg, -1) {
		paths[m[1]] = m[2]
	}
	at := func(p geo.Vec3) (float64, float64) {
		lon, lat := geo.LonLat(p)
		return (lon*deg + 180) * 10, (90 - lat*deg) * 10
	}
	lonLat := geo.FromLonLat
	places := []struct {
		name  string
		p     geo.Vec3
		in    []string // paths that must cover the point
		notIn []string
	}{
		{"near the south pole", lonLat(0.3, -1.45), []string{"land", "country-1"}, []string{"lakes", "country-2", "country-3", "country-4"}},
		{"far side of the south cap", lonLat(-2.5, -1.2), []string{"land", "country-1"}, []string{"lakes", "country-4"}},
		{"in the lake", lakeAt, []string{"land", "lakes"}, []string{"country-1"}},
		{"east of the antimeridian", lonLat(-math.Pi+0.15, 0.3), []string{"land", "country-3"}, []string{"country-2", "country-1"}},
		{"west of the antimeridian", lonLat(math.Pi-0.15, 0.3), []string{"land", "country-2"}, []string{"country-3", "country-4"}},
		{"near the north pole", lonLat(2, 1.45), []string{"land", "country-4"}, []string{"country-1", "lakes"}},
		{"the unclaimed island", emptyAt, []string{"land"}, []string{"country-1", "country-2", "country-3", "country-4"}},
		{"open sea", lonLat(0, 0), nil, []string{"land", "lakes", "country-1", "country-2", "country-3", "country-4"}},
		{"open sea in the south", lonLat(-1, -0.8), nil, []string{"land", "country-1"}},
	}
	for _, pl := range places {
		x, y := at(pl.p)
		for _, id := range pl.in {
			if !inside(t, paths[id], x, y) {
				t.Errorf("%s should be filled by %s", pl.name, id)
			}
		}
		for _, id := range pl.notIn {
			if inside(t, paths[id], x, y) {
				t.Errorf("%s should not be filled by %s", pl.name, id)
			}
		}
	}
}

func TestSVGIsWellFormedAndGrouped(t *testing.T) {
	svg := SVG(awkward())
	dec := xml.NewDecoder(strings.NewReader(string(svg)))
	ids := map[string]bool{}
	texts := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("the SVG is not well-formed XML: %v", err)
		}
		if el, ok := tok.(xml.StartElement); ok {
			if el.Name.Local == "text" {
				texts++
			}
			for _, a := range el.Attr {
				if a.Name.Local == "id" {
					ids[a.Value] = true
				}
			}
		}
	}
	for _, id := range []string{"sea", "land", "countries", "country-1", "lakes", "rivers", "coast", "lakeshores", "roads", "borders", "towns",
		"sights", "names", "country-names", "capital-names", "city-names", "ocean-names", "river-names"} {
		if !ids[id] {
			t.Errorf("the SVG has no element with id %q", id)
		}
	}
	// 4 countries, 4 capitals, 2 cities, 2 places, 1 sight.
	if texts != 13 {
		t.Errorf("%d names in the SVG, want 13", texts)
	}
	if !strings.Contains(string(svg), "Tom &amp; Jerry") || !strings.Contains(string(svg), "<title>test &lt;world&gt;</title>") {
		t.Error("names are not escaped")
	}
}

func TestExportsCopeWithAWorldWithoutCountries(t *testing.T) {
	g := grid.Get(4)
	m := &Map{Seed: "bare", Level: 4, Ocean: make([]uint8, g.N), Lake: make([]uint8, g.N),
		Countries: &world.Countries{Level: 4, Country: make([]uint8, g.N)}}
	for i := range m.Ocean {
		m.Ocean[i] = 1 // nothing but sea
	}
	if raw, err := GeoJSON(m); err != nil || !json.Valid(raw) {
		t.Fatalf("geojson of an empty world: %v", err)
	}
	if svg := SVG(m); !strings.Contains(string(svg), "</svg>") || inside(t, pathOf.FindStringSubmatch(string(svg))[2], 100, 100) {
		t.Fatal("svg of an empty world is broken or has land")
	}
}
