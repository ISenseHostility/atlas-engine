package export

import (
	"bytes"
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

// atlasWorld is the awkward world with ground under it: land 400 m up, a
// range of mountains around the south pole, and the default biome names.
func atlasWorld() *AtlasWorld {
	m := awkward()
	g := grid.Get(m.Level)
	aw := &AtlasWorld{Map: *m, Elevation: make([]float32, g.N), Biome: make([]uint8, g.N), RadiusKm: 6371,
		Biomes: []world.BiomeDef{{ID: 0, Name: "Ocean"}, {ID: 4, Name: "Ice sheet"}, {ID: 11, Name: "Tropical rainforest"},
			{ID: 14, Name: "Boreal forest"}, {ID: 7, Name: "Hot desert"}, {ID: 18, Name: "Temperate grassland"}}}
	for i, p := range g.Pos {
		switch {
		case m.Ocean[i] != 0:
			aw.Elevation[i] = -3000
		case geo.Dist(p, geo.Vec3{Z: -1}) < 0.3:
			aw.Elevation[i], aw.Biome[i] = 3500, 18
		case p.Z > 0.8:
			aw.Elevation[i], aw.Biome[i] = 300, 14
		case p.Y > 0:
			aw.Elevation[i], aw.Biome[i] = 400, 7
		default:
			aw.Elevation[i], aw.Biome[i] = 400, 11
		}
	}
	return aw
}

// wellFormed parses an SVG and returns the ids it holds and its texts.
func wellFormed(t *testing.T, svg []byte) (map[string]bool, []string) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(svg))
	ids := map[string]bool{}
	var texts []string
	inText := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("the atlas page is not well-formed XML: %v", err)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "text" {
				inText++
				texts = append(texts, "")
			}
			for _, a := range el.Attr {
				if a.Name.Local == "id" {
					if ids[a.Value] {
						t.Fatalf("the id %q is used twice", a.Value)
					}
					ids[a.Value] = true
				}
			}
		case xml.EndElement:
			if el.Name.Local == "text" {
				inText--
			}
		case xml.CharData:
			if inText > 0 {
				texts[len(texts)-1] += string(el)
			}
		}
	}
	return ids, texts
}

func TestAtlasStylesAreWellFormedAndComplete(t *testing.T) {
	aw := atlasWorld()
	want := map[string][]string{
		StyleParchment: {"paper", "sea", "map", "ground", "land", "washes", "ribbons", "lakes", "graticule", "marks", "lines", "rivers", "roads", "borders", "towns", "names", "compass", "frame", "title", "scale", "credit", "key", "grain", "rim", "hatch", "coast"},
		StyleInk:       {"paper", "sea", "map", "ground", "land", "lakes", "graticule", "marks", "lines", "rivers", "roads", "borders", "towns", "names", "compass", "frame", "title", "scale", "credit", "key"},
		StyleHex:       {"paper", "map", "hexes", "grid", "icons", "numbers", "lines", "rivers", "roads", "towns", "names", "title", "scale", "credit", "key"},
	}
	for style, ids := range want {
		svg, err := Atlas(aw, AtlasOptions{Style: style, Paper: "a2"})
		if err != nil {
			t.Fatal(err)
		}
		got, texts := wellFormed(t, svg)
		for _, id := range ids {
			if !got[id] {
				t.Errorf("%s: no element with id %q", style, id)
			}
		}
		if style == StyleInk && (got["washes"] || got["ribbons"] || got["grain"]) {
			t.Errorf("the ink page has colour washes, ribbons or grain")
		}
		all := strings.Join(texts, "|")
		for _, name := range []string{"TEST <WORLD>", "A map of the whole world", "Seed: test <world>", "WIDE OCEAN"} {
			if style == StyleHex && name == "A map of the whole world" {
				continue
			}
			if !strings.Contains(all, name) {
				t.Errorf("%s: the page does not say %q: %s", style, name, all)
			}
		}
		if !bytes.Contains(svg, []byte(`width="594mm" height="420mm" viewBox="0 0 594 420"`)) {
			t.Errorf("%s: not an A2 landscape page", style)
		}
	}
}

func TestAtlasIsTheSameEveryTime(t *testing.T) {
	aw := atlasWorld()
	for _, style := range []string{StyleParchment, StyleInk, StyleHex} {
		a, _ := Atlas(aw, AtlasOptions{Style: style, Paper: "a4"})
		b, _ := Atlas(aw, AtlasOptions{Style: style, Paper: "a4"})
		if !bytes.Equal(a, b) {
			t.Errorf("%s: two drawings of the same world differ", style)
		}
	}
}

func TestAtlasPaperAndOrientation(t *testing.T) {
	aw := atlasWorld()
	size := regexp.MustCompile(`width="([0-9.]+)mm" height="([0-9.]+)mm"`)
	for _, c := range []struct {
		o    AtlasOptions
		w, h string
	}{
		{AtlasOptions{Paper: "a0"}, "1189", "841"},                                           // the whole world is wide: landscape
		{AtlasOptions{Paper: "a4", Orient: "portrait"}, "210", "297"},                        // as asked
		{AtlasOptions{Paper: "poster", BBox: &[4]float64{0, -60, 30, 60}}, "609.6", "914.4"}, // a tall window: portrait
		{AtlasOptions{Paper: "Letter", Orient: "landscape", BBox: &[4]float64{0, -60, 30, 60}}, "279.4", "215.9"},
	} {
		svg, err := Atlas(aw, c.o)
		if err != nil {
			t.Fatal(err)
		}
		m := size.FindSubmatch(svg)
		if m == nil || string(m[1]) != c.w || string(m[2]) != c.h {
			t.Errorf("%+v: page %s × %s mm, want %s × %s", c.o, m[1], m[2], c.w, c.h)
		}
	}
}

func TestAtlasRejectsBadOptions(t *testing.T) {
	for _, o := range []AtlasOptions{
		{Style: "oil"}, {Paper: "b5"}, {Orient: "diagonal"}, {Hexes: 7}, {Hexes: 201},
		{Title: strings.Repeat("x", 61)},
		{BBox: &[4]float64{0, 10, 20, 5}},    // south above north
		{BBox: &[4]float64{0, 0, 1, 10}},     // too narrow
		{BBox: &[4]float64{-200, 0, 20, 10}}, // off the map
		{BBox: &[4]float64{0, -95, 20, 10}},  // off the map
	} {
		if _, err := Atlas(atlasWorld(), o); err == nil {
			t.Errorf("%+v was accepted", o)
		}
	}
	if _, err := Atlas(nil, AtlasOptions{}); err != ErrNoWorld {
		t.Errorf("good options without a world: %v, want ErrNoWorld", err)
	}
	for _, s := range []string{"", "1,2,3", "a,b,c,d", "1,2,3,NaN"} {
		if _, err := ParseBBox(s); err == nil {
			t.Errorf("bbox %q was accepted", s)
		}
	}
	if b, err := ParseBBox(" 170, -40,-150 ,10"); err != nil || *b != [4]float64{170, -40, -150, 10} {
		t.Errorf("bbox: %v %v", b, err)
	}
}

// A window across the antimeridian is drawn from a world turned to keep it
// off the cut: one copy of each group, its lines and names inside the frame.
func TestAtlasAcrossTheAntimeridian(t *testing.T) {
	aw := atlasWorld()
	svg, err := Atlas(aw, AtlasOptions{BBox: &[4]float64{150, -10, -150, 50}, Paper: "a3"})
	if err != nil {
		t.Fatal(err)
	}
	_, texts := wellFormed(t, svg)
	all := strings.Join(texts, "|")
	// The fixture's countries share one label spot (179°W) and one capital
	// (179.5°E): the first of each fits, on either side of the cut.
	for _, name := range []string{"LAND1", "Seat1", "Flow", "180°", "170°W", "160°E", "A map of the lands about Land"} {
		if !strings.Contains(all, name) {
			t.Errorf("the page across the antimeridian does not say %q: %s", name, all)
		}
	}
	if bytes.Contains(svg, []byte("<use xlink:href=\"#ground\"")) {
		t.Error("the world is drawn twice")
	}
	// The world group is moved so that 180° lands in the middle of the frame.
	m := regexp.MustCompile(`<g id="ground" transform="matrix\(([0-9.e-]+) 0 0 [0-9.e-]+ ([0-9.-]+) ([0-9.-]+)\)">`).FindSubmatch(svg)
	if m == nil {
		t.Fatal("no world group")
	}
	sc, _ := strconv.ParseFloat(string(m[1]), 64)
	tx, _ := strconv.ParseFloat(string(m[2]), 64)
	frame := regexp.MustCompile(`<clipPath id="frame-clip"><rect x="([0-9.]+)" y="[0-9.]+" width="([0-9.]+)"`).FindSubmatch(svg)
	fx, _ := strconv.ParseFloat(string(frame[1]), 64)
	fw, _ := strconv.ParseFloat(string(frame[2]), 64)
	// In the turned world the window's middle, 180°, is at 0°: x = 1800 units.
	if mid := tx + sc*1800; math.Abs(mid-(fx+fw/2)) > 0.05 {
		t.Errorf("180° is drawn at %.2f mm, want the middle of the frame at %.2f", mid, fx+fw/2)
	}
}

func TestHexGridNumbersAndTerrain(t *testing.T) {
	aw := atlasWorld()
	svg, err := Atlas(aw, AtlasOptions{Style: StyleHex, Paper: "a3", Hexes: 20})
	if err != nil {
		t.Fatal(err)
	}
	_, texts := wellFormed(t, svg)
	numbers := map[string]bool{}
	num := regexp.MustCompile(`^\d{4}$`)
	for _, s := range texts {
		if num.MatchString(s) {
			numbers[s] = true
		}
	}
	if !numbers["0101"] || !numbers["2001"] || numbers["2101"] {
		t.Errorf("hexes are not numbered column by column from 0101 to 20xx: %d numbers", len(numbers))
	}
	all := strings.Join(texts, "|")
	if !strings.Contains(all, "A hex map, 20 hexes across · one hex is ") {
		t.Errorf("the subtitle does not give the hex size: %s", all)
	}
	// The key lists the terrains the map has: the sea, the desert and jungle,
	// and the mountains around the south pole.
	for _, name := range []string{"Deep sea", "Desert", "Jungle", "Mountains", "Capital"} {
		if !strings.Contains(all, name) {
			t.Errorf("the key has no %q", name)
		}
	}
	if strings.Contains(all, "Marsh") {
		t.Error("the key lists a terrain the map does not have")
	}
	// Borders run along the sides of hexes: every border segment is one side
	// long. Lands 2 and 3 meet at the antimeridian, so look across it.
	svg, err = Atlas(aw, AtlasOptions{Style: StyleHex, Paper: "a3", Hexes: 24, BBox: &[4]float64{130, -40, -130, 60}})
	if err != nil {
		t.Fatal(err)
	}
	wellFormed(t, svg)
	m := regexp.MustCompile(`<path id="borders"[^>]* d="([^"]+)"`).FindSubmatch(svg)
	if m == nil {
		t.Fatal("no hex borders")
	}
	side := -1.0
	for _, seg := range regexp.MustCompile(`M([0-9.]+),([0-9.]+)L([0-9.]+),([0-9.]+)`).FindAllSubmatch(m[1], -1) {
		v := make([]float64, 4)
		for k := range v {
			v[k], _ = strconv.ParseFloat(string(seg[k+1]), 64)
		}
		l := math.Hypot(v[2]-v[0], v[3]-v[1])
		if side < 0 {
			side = l
		}
		if math.Abs(l-side) > 0.02 {
			t.Fatalf("a border segment is %.3f mm, the hex side %.3f", l, side)
		}
	}
}

func TestBiomeTerrainReadsNames(t *testing.T) {
	for name, want := range map[string]terrain{
		"Ocean": terWater, "Perennial sea ice": terWater, "Continental shelf": terWater, "Lake": terLake,
		"Ice sheet": terIce, "Alpine": terTundra, "Tundra": terTundra, "Hot desert": terDesert, "Cold desert": terDesert,
		"Steppe": terGrass, "Wetland": terSwamp, "Tropical rainforest": terJungle, "Tropical seasonal forest": terForest,
		"Savanna": terGrass, "Boreal forest": terConifer, "Mediterranean shrubland": terGrass, "Temperate rainforest": terForest,
		"Temperate forest": terForest, "Temperate grassland": terGrass, "Mangrove swamp": terSwamp, "Something new": terGrass,
	} {
		if got := biomeTerrain(name); got != want {
			t.Errorf("%q reads as %s, want %s", name, terrainNames[got], terrainNames[want])
		}
	}
}

func TestPlacerKeepsNamesApart(t *testing.T) {
	p := placer{frame: box{0, 0, 100, 100}}
	if !p.fits(box{10, 10, 20, 20}) {
		t.Fatal("an empty frame has no room")
	}
	p.take(box{10, 10, 20, 20})
	if p.fits(box{15, 15, 25, 25}) || p.fits(box{-1, 50, 5, 60}) || !p.fits(box{20, 10, 30, 20}) {
		t.Error("the placer lets names overlap, spill off the frame, or refuses one that only touches")
	}
}

func TestAtlasFlagsOverCountryNames(t *testing.T) {
	aw := atlasWorld()
	if len(aw.Countries.Table) == 0 {
		t.Skip("the test world has no countries")
	}
	flag := `<rect width="60" height="40" fill="#c0262d"/>`
	// The test world's names stand at the edge of the map: move them in.
	co := *aw.Countries
	co.Table = append([]world.CountryInfo(nil), co.Table...)
	for k := range co.Table {
		co.Table[k].LabelLon, co.Table[k].LabelLat = -120+float64(k)*70, 20
	}
	aw.Countries = &co
	for _, style := range []string{StyleParchment, StyleInk, StyleHex} {
		plain, _ := Atlas(aw, AtlasOptions{Style: style, Paper: "a2"})
		if bytes.Contains(plain, []byte(`class="flag"`)) {
			t.Fatalf("%s: flags without asking", style)
		}
		aw.Flags = make([]string, len(aw.Countries.Table))
		for k := range aw.Flags {
			aw.Flags[k] = flag
		}
		with, err := Atlas(aw, AtlasOptions{Style: style, Paper: "a2", Flags: true})
		aw.Flags = nil
		if err != nil {
			t.Fatal(err)
		}
		wellFormed(t, with)
		if n := bytes.Count(with, []byte(`class="flag"`)); n == 0 {
			t.Fatalf("%s: no flag set over any of %d countries", style, len(aw.Countries.Table))
		}
	}
}

// The thematic pages colour the land by the chronicle or the climate, keep
// the map's lines and names, and give the colours a key.
func TestAtlasThematicPages(t *testing.T) {
	aw := atlasWorld()
	co := aw.Countries
	g := grid.Get(aw.Level)
	ch := &world.Chronicle{Country: co.Country, Province: make([]int32, g.N), Disputed: []uint8{0, 5}, Dialect: make([]uint8, g.N)}
	for i, c := range co.Country {
		// Land2 is province 1, which Land1 claims; everything else province 0.
		if c == 2 {
			ch.Province[i] = 1
		}
		switch c {
		case 1, 2:
			ch.Dialect[i] = 1
		case 3:
			ch.Dialect[i] = 2
		case 4:
			ch.Dialect[i] = 255
		}
	}
	ch.Diplomacy = world.Diplomacy{
		Blocs:     []world.Bloc{{ID: 1, Name: "League of <Two>", Members: []int{1, 3}}},
		Disputes:  []world.Dispute{{ID: 5, Holder: 2, Claimant: 1, Provinces: []int{1}}},
		Countries: []world.CountryDiplomacy{{ID: 1, Bloc: 1}, {ID: 2}, {ID: 3, Bloc: 1}, {ID: 4}},
	}
	ch.Tongues.Dialects = []world.Dialect{
		{ID: 1, Culture: 1, Country: 1, Name: "Vethan", Speakers: 3e6, Standard: true},
		{ID: 2, Culture: 1, Country: 3, Name: "Vethan of Land3", Speakers: 1e6},
	}
	cl := &world.Climate{Swing: make([]float32, g.N)}
	for i, p := range g.Pos {
		cl.Swing[i] = float32(3 + 20*math.Abs(p.Y))
	}
	for _, c := range []struct {
		style string
		theme *AtlasTheme
		key   []string
		fills int
	}{
		{StyleDiplomacy, DiplomacyTheme(co, ch), []string{"The League of <Two>: Land1, Land3", "In no bloc", "Disputed land"}, 3},
		{StyleLanguages, LanguagesTheme(co, ch), []string{"Vethan (4 million, 2 dialects)"}, 2},
		{StyleSwing, SwingTheme(cl), []string{"under 4 °C", "7 to 10 °C", "over 20 °C"}, 4},
	} {
		if c.theme == nil {
			t.Fatalf("%s: no theme", c.style)
		}
		aw.Theme = c.theme
		svg, err := Atlas(aw, AtlasOptions{Style: c.style, Paper: "a2"})
		if err != nil {
			t.Fatalf("%s: %v", c.style, err)
		}
		got, texts := wellFormed(t, svg)
		for _, id := range []string{"paper", "sea", "map", "ground", "land", "theme", "lakes", "graticule", "lines", "rivers", "borders", "towns", "names", "frame", "title", "scale", "credit", "key", "coast"} {
			if !got[id] {
				t.Errorf("%s: no element with id %q", c.style, id)
			}
		}
		if got["washes"] || got["marks"] || got["grain"] {
			t.Errorf("%s: the page is drawn in mountains and trees, or on old paper", c.style)
		}
		all := strings.Join(texts, "|")
		for _, want := range append(c.key, "TEST <WORLD>", c.theme.Title+" · a map of the whole world", "WIDE OCEAN") {
			if !strings.Contains(all, want) {
				t.Errorf("%s: the page does not say %q: %s", c.style, want, all)
			}
		}
		from := bytes.Index(svg, []byte(`<g id="theme"`))
		body := svg[from : from+bytes.Index(svg[from:], []byte("</g>"))]
		if n := bytes.Count(body, []byte("<path fill=")); n < c.fills {
			t.Errorf("%s: %d colours on the land, want at least %d", c.style, n, c.fills)
		}
		again, _ := Atlas(aw, AtlasOptions{Style: c.style, Paper: "a2"})
		if !bytes.Equal(svg, again) {
			t.Errorf("%s: the page is not the same every time", c.style)
		}
	}
	// A thematic page of a world without the theme is refused, not drawn plain.
	aw.Theme = nil
	if _, err := Atlas(aw, AtlasOptions{Style: StyleDiplomacy}); err != ErrNoTheme {
		t.Errorf("a diplomacy page with no chronicle: %v, want ErrNoTheme", err)
	}
	if DiplomacyTheme(co, nil) != nil || LanguagesTheme(co, &world.Chronicle{}) != nil || SwingTheme(&world.Climate{}) != nil {
		t.Error("a theme was made from nothing")
	}
}
