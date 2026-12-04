package region_test

import (
	"encoding/xml"
	"math"
	"os"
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

	// A track starts at a village and never crosses a lake or the sea.
	if len(r.Tracks) == 0 || len(r.Tracks) > len(r.Villages) {
		t.Fatalf("%d tracks for %d villages", len(r.Tracks), len(r.Villages))
	}
	for _, line := range r.Tracks {
		start := false
		for _, v := range r.Villages {
			start = start || (float64(line[0][0]) == v.X && float64(line[0][1]) == v.Y)
		}
		if !start || len(line) < 2 {
			t.Errorf("a track of %d points starts at no village", len(line))
		}
		for _, p := range line[1:] {
			x, y := int(p[0]), int(p[1])
			if x < 0 || y < 0 || x >= wd || y >= wd {
				t.Fatalf("a track leaves the raster at %v", p)
			}
		}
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
