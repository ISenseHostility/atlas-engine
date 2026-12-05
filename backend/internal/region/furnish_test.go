package region_test

import (
	"encoding/xml"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"planet/internal/region"
)

// A furnished region: villages on the land, fields around the settlements,
// a track from each village toward a town or a road, bridges on the rivers.
func TestRegionIsFurnished(t *testing.T) {
	w, _, _ := coastWorld(t)
	// The middle of the most crowded country's capital is settled land.
	best := w.Countries.Table[0]
	for _, c := range w.Countries.Table {
		if c.CapitalPopulation > best.CapitalPopulation {
			best = c
		}
	}
	req := region.Request{Lon: best.CapitalLon, Lat: best.CapitalLat, SizeKm: 800, Size: 512}
	r := build(t, w, req)
	wd := r.Size
	if os.Getenv("REGION_DUMP") != "" {
		t.Logf("%d towns, %d villages, %d tracks, %d bridges, %g km² of fields", len(r.Towns), len(r.Villages), len(r.Tracks), len(r.Bridges), r.Stats.FarmKm2)
		for _, v := range r.Villages {
			t.Logf("  %s (%s) %.0f people at %.0f, %.0f", v.Name, v.Country, v.Population, v.X, v.Y)
		}
	}
	if len(r.Villages) == 0 {
		t.Fatal("a region around a capital has no village")
	}
	if len(r.Villages) > 48 || r.Stats.Villages != len(r.Villages) || r.Stats.Bridges != len(r.Bridges) {
		t.Fatalf("%d villages, stats %+v", len(r.Villages), r.Stats)
	}
	names := map[string]bool{}
	for _, town := range r.Towns {
		names[town.Name] = true
	}
	for k, v := range r.Villages {
		i := int(v.Y)*wd + int(v.X)
		if !r.Inside(v.X, v.Y) || r.Ocean[i] != 0 || r.Lake[i] != 0 {
			t.Errorf("%s stands in the water or off the raster", v.Name)
		}
		if v.Name == "" || names[v.Name] {
			t.Errorf("village %d is called %q, a name taken or none", k, v.Name)
		}
		names[v.Name] = true
		if v.Population < 120 || v.Population > 9000 || v.Country == "" {
			t.Errorf("%s: %g people in %q", v.Name, v.Population, v.Country)
		}
		for _, o := range r.Villages[:k] {
			if math.Hypot(o.X-v.X, o.Y-v.Y) < 10 {
				t.Errorf("%s and %s stand on top of each other", o.Name, v.Name)
			}
		}
		for _, town := range r.Towns {
			if math.Hypot(town.X-v.X, town.Y-v.Y) < 10 {
				t.Errorf("%s stands inside %s", v.Name, town.Name)
			}
		}
	}

	// Fields lie on dry land, and every settlement on arable ground has some.
	farm := 0
	for i, f := range r.Farm {
		if f != 0 {
			farm++
			if r.Ocean[i] != 0 || r.Lake[i] != 0 {
				t.Fatalf("a field in the water at pixel %d", i)
			}
		}
	}
	if farm == 0 || math.Abs(r.Stats.FarmKm2-float64(farm)*r.KmPerPixel*r.KmPerPixel) > 1 {
		t.Errorf("%d pixels of fields, %g km² in the figures", farm, r.Stats.FarmKm2)
	}
	if farm > wd*wd/2 {
		t.Errorf("fields cover %d of %d pixels", farm, wd*wd)
	}

	// A track starts at a village, or comes in over the edge from one
	// outside, and stays on the raster.
	if len(r.Tracks) == 0 {
		t.Fatalf("no tracks for %d villages", len(r.Villages))
	}
	started := 0
	for _, line := range r.Tracks {
		start := false
		for _, v := range r.Villages {
			start = start || (float64(line[0][0]) == v.X && float64(line[0][1]) == v.Y)
		}
		if start {
			started++
		}
		edge := func(p [2]float32) bool {
			return p[0] < 3 || p[1] < 3 || p[0] > float32(wd-3) || p[1] > float32(wd-3)
		}
		if len(line) < 2 || (!start && !edge(line[0]) && !edge(line[len(line)-1])) {
			t.Errorf("a track of %d points starts at no village and at no edge: %v … %v", len(line), line[0], line[len(line)-1])
		}
		for _, p := range line[1:] {
			x, y := int(p[0]), int(p[1])
			if x < 0 || y < 0 || x >= wd || y >= wd {
				t.Fatalf("a track leaves the raster at %v", p)
			}
		}
	}
	if started < len(r.Villages)/2 {
		t.Errorf("%d of %d villages have a track", started, len(r.Villages))
	}
	for _, b := range r.Bridges {
		if !r.Inside(b.X, b.Y) || b.Flow <= 0 {
			t.Errorf("a bridge at %g, %g over %g m³/s", b.X, b.Y, b.Flow)
		}
	}

	// The same square is furnished the same way.
	again := build(t, w, req)
	if len(again.Villages) != len(r.Villages) || len(again.Bridges) != len(r.Bridges) || again.Stats.FarmKm2 != r.Stats.FarmKm2 {
		t.Fatal("a second build furnished the region differently")
	}
	for k := range r.Villages {
		if again.Villages[k] != r.Villages[k] {
			t.Fatalf("village %d differs: %+v and %+v", k, r.Villages[k], again.Villages[k])
		}
	}
	// The fields are a picture of their own, clear where there are none.
	if _, err := r.Picture("farmland"); err != nil {
		t.Fatal(err)
	}
}

// A region's atlas page: one SVG in each style, with what furnishes it.
func TestRegionAtlasPages(t *testing.T) {
	w, _, _ := coastWorld(t)
	best := w.Countries.Table[0]
	for _, c := range w.Countries.Table {
		if c.CapitalPopulation > best.CapitalPopulation {
			best = c
		}
	}
	r := build(t, w, region.Request{Lon: best.CapitalLon, Lat: best.CapitalLat, SizeKm: 800, Size: 512})
	for _, style := range region.AtlasStyles {
		svg, err := r.Atlas(region.AtlasOptions{Style: style, Title: `Around <the> "capital" & more`})
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		page := string(svg)
		for _, want := range []string{"<svg ", "</svg>", "Around &lt;the&gt; &#34;capital&#34; &amp; more", "800 km across", best.CapitalName, r.Villages[0].Name, ">Village<", ">River<", " km</text>"} {
			if !strings.Contains(page, want) {
				t.Errorf("the %s page lacks %q", style, want)
			}
		}
		if err := xml.Unmarshal(svg, new(any)); err != nil {
			t.Errorf("the %s page is not well-formed: %v", style, err)
		}
		if hex := strings.Contains(page, "1 hex = 25 km"); hex != (style == region.AtlasHex) {
			t.Errorf("the %s page: hex scale stated is %v", style, hex)
		}
		if img := strings.Contains(page, "data:image/png;base64,"); img == (style == region.AtlasHex) {
			t.Errorf("the %s page: a painted ground is %v", style, img)
		}
		if os.Getenv("REGION_DUMP") != "" {
			_ = os.WriteFile(os.Getenv("REGION_DUMP")+"-"+style+".svg", svg, 0o644)
		}
	}
	if _, err := r.Atlas(region.AtlasOptions{Style: "watercolour"}); err == nil {
		t.Error("an unknown style drew a page")
	}
	// A hex is a whole number of km: the smallest round one with at most 32 down the page, unless one is asked for.
	for _, c := range []struct{ size, asked, want float64 }{{800, 0, 25}, {100, 0, 5}, {3000, 0, 100}, {600, 10, 10}, {600, 1, 7.5}, {600, 500, 100}, {600, math.NaN(), 20}} {
		if got := region.HexKmFor(c.size, c.asked); got != c.want {
			t.Errorf("a %g km region asked for %g km hexes gets %g, want %g", c.size, c.asked, got, c.want)
		}
	}
	page, _ := r.Atlas(region.AtlasOptions{Style: region.AtlasHex, HexKm: 40})
	if !strings.Contains(string(page), "1 hex = 40 km") || !strings.Contains(string(page), ">0101<") {
		t.Error("a hex page of 40 km hexes does not say so, or is not numbered")
	}
}

// Two regions that overlap agree: the villages of the ground they share
// are the same ones, with the same names and people, and the same tracks
// run between them.
func TestOverlappingRegionsAgree(t *testing.T) {
	w, _, _ := coastWorld(t)
	best := w.Countries.Table[0]
	for _, c := range w.Countries.Table {
		if c.CapitalPopulation > best.CapitalPopulation {
			best = c
		}
	}
	a := build(t, w, region.Request{Lon: best.CapitalLon, Lat: best.CapitalLat, SizeKm: 600, Size: 512})
	// The same size, moved a third of its width to the east and a little north.
	lon, lat := a.LonLat(float64(a.Size)*5/6, float64(a.Size)*0.4)
	b := build(t, w, region.Request{Lon: lon, Lat: lat, SizeKm: 600, Size: 512})
	if len(a.Villages) < 4 || len(b.Villages) < 4 {
		t.Fatalf("%d and %d villages", len(a.Villages), len(b.Villages))
	}
	// Where a spot of one raster lies on the other.
	across := func(from, to *region.Region, x, y float64) (float64, float64, bool) {
		lon, lat := from.LonLat(x, y)
		px, py, ok := to.PixelDeg(lon, lat)
		return px, py, ok && px >= 6 && py >= 6 && px < float64(to.Size-6) && py < float64(to.Size-6)
	}
	shared, same := 0, 0
	for _, v := range a.Villages {
		x, y, ok := across(a, b, v.X, v.Y)
		if !ok {
			continue
		}
		shared++
		for _, u := range b.Villages {
			if math.Hypot(u.X-x, u.Y-y) <= 4.5 {
				if u.Name != v.Name || u.Population != v.Population || u.Country != v.Country {
					t.Errorf("%s (%g people) of one region is %s (%g) in the other", v.Name, v.Population, u.Name, u.Population)
				}
				same++
				break
			}
		}
	}
	if shared < 3 {
		t.Fatalf("only %d villages on the shared ground", shared)
	}
	// A village may be under water at one region's detail and not the other's; few are.
	if same < shared*8/10 {
		t.Fatalf("%d of the %d villages on the shared ground are in both regions", same, shared)
	}
	// And none stands on the shared ground in the second only.
	extra := 0
	for _, u := range b.Villages {
		x, y, ok := across(b, a, u.X, u.Y)
		if !ok {
			continue
		}
		found := false
		for _, v := range a.Villages {
			found = found || math.Hypot(v.X-x, v.Y-y) <= 4.5
		}
		if !found {
			extra++
		}
	}
	if extra > shared/5 {
		t.Fatalf("%d villages of the second region are missing from the first, of %d shared", extra, shared)
	}
	// The tracks: a point of a track of one region lies on a track of the other.
	on := func(r *region.Region, x, y float64) bool {
		for _, line := range r.Tracks {
			for k := 1; k < len(line); k++ {
				ax, ay, bx, by := float64(line[k-1][0]), float64(line[k-1][1]), float64(line[k][0]), float64(line[k][1])
				ex, ey := bx-ax, by-ay
				u := 0.0
				if l2 := ex*ex + ey*ey; l2 > 0 {
					u = math.Max(0, math.Min(1, ((x-ax)*ex+(y-ay)*ey)/l2))
				}
				if math.Hypot(x-ax-ex*u, y-ay-ey*u) <= 3 {
					return true
				}
			}
		}
		return false
	}
	points, joined := 0, 0
	for _, line := range a.Tracks {
		for _, p := range line {
			x, y, ok := across(a, b, float64(p[0]), float64(p[1]))
			if !ok {
				continue
			}
			points++
			if on(b, x, y) {
				joined++
			}
		}
	}
	if points < 20 || joined < points*8/10 {
		t.Fatalf("%d of %d track points on the shared ground lie on a track of the other region", joined, points)
	}
	t.Logf("%d villages shared, %d the same; %d of %d track points agree", shared, same, joined, points)
}

// The key to the hex map names the hexes the page numbers, and what stands in them.
func TestRegionHexKey(t *testing.T) {
	w, _, _ := coastWorld(t)
	best := w.Countries.Table[0]
	for _, c := range w.Countries.Table {
		if c.CapitalPopulation > best.CapitalPopulation {
			best = c
		}
	}
	r := build(t, w, region.Request{Lon: best.CapitalLon, Lat: best.CapitalLat, SizeKm: 800, Size: 512})
	rows := r.HexKey(0)
	svg, err := r.Atlas(region.AtlasOptions{Style: region.AtlasHex})
	if err != nil {
		t.Fatal(err)
	}
	page := string(svg)
	if len(rows) < 500 {
		t.Fatalf("%d hexes in the key", len(rows))
	}
	seen := map[string]bool{}
	var capital, village, river, road, track, sea, sight, bridge int
	for _, h := range rows {
		if seen[h.Hex] || len(h.Hex) != 4 || h.Terrain == "" || h.Sights == nil {
			t.Fatalf("hex %+v", h)
		}
		seen[h.Hex] = true
		if !strings.Contains(page, ">"+h.Hex+"</text>") {
			t.Fatalf("hex %s of the key has no number on the page", h.Hex)
		}
		if x, y, ok := r.PixelDeg(h.Lon, h.Lat); !ok || !r.Inside(x, y) {
			t.Fatalf("hex %s lies at %g, %g, off the region", h.Hex, h.Lon, h.Lat)
		}
		water := h.Terrain == "Sea" || h.Terrain == "Lake"
		if water && (h.Country != "" || h.Fields || h.Relief != "") {
			t.Errorf("water hex %+v", h)
		}
		if (h.Settlement == "") != (h.Kind == "") || (h.Settlement != "" && h.People <= 0) {
			t.Errorf("settlement of hex %+v", h)
		}
		switch h.Kind {
		case "capital":
			capital++
			if h.Settlement != best.CapitalName {
				t.Errorf("the capital in hex %s is %s, not %s", h.Hex, h.Settlement, best.CapitalName)
			}
		case "village":
			village++
		}
		if h.River > 0 {
			river++
		}
		switch h.Road {
		case "road":
			road++
		case "track":
			track++
		case "":
		default:
			t.Errorf("road %q in hex %s", h.Road, h.Hex)
		}
		if water {
			sea++
		}
		if h.Bridge {
			bridge++
		}
		sight += len(h.Sights)
	}
	if got := strings.Count(page, "</text>"); got < len(rows) {
		t.Errorf("%d hexes in the key, %d texts on the page", len(rows), got)
	}
	if capital != 1 || village < 5 || river < 10 || track < 5 {
		t.Fatalf("%d capitals, %d villages, %d river hexes, %d road and %d track hexes, %d of sea", capital, village, river, road, track, sea)
	}
	if len(r.Roads) > 0 && road == 0 {
		t.Errorf("%d roads and no hex with one", len(r.Roads))
	}
	if len(r.Sights) > 0 && sight == 0 {
		t.Errorf("%d sights and none in the key", len(r.Sights))
	}
	if len(r.Bridges) > 0 && bridge == 0 {
		t.Errorf("%d bridges and none in the key", len(r.Bridges))
	}
	// Larger hexes, fewer rows; and the same key every time.
	if big := r.HexKey(100); len(big) == 0 || len(big) >= len(rows)/4 {
		t.Errorf("%d hexes of 100 km, %d of 25", len(big), len(rows))
	}
	if again := r.HexKey(0); !reflect.DeepEqual(again, rows) {
		t.Error("the key differs the second time")
	}
}
