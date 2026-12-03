package countries

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// editWorld builds the seaBelt world of named with the given edits text.
func editWorld(t *testing.T, edits string) (*land, *world.Countries) {
	t.Helper()
	l := seaBelt()
	s := defaults()
	s.count, s.cities = 20, 60
	s.edits = pipeline.ParseEdits(edits)
	return l, buildWith(l, s, 5, testRand(1))
}

func rowByKey(out *world.Countries, key string) *world.CountryInfo {
	for k := range out.Table {
		if out.Table[k].Key == key {
			return &out.Table[k]
		}
	}
	return nil
}

// sameNamesBut fails unless every country, capital, city, culture, place and
// sight that a and b both hold under one key has the same name in both, but
// for the keys in skip. It returns how many countries they share.
func sameNamesBut(t *testing.T, a, b *world.Countries, skip map[string]bool) int {
	t.Helper()
	names := func(out *world.Countries) map[string]string {
		m := map[string]string{}
		for _, c := range out.Table {
			m[c.Key], m[c.CapitalKey] = c.Name, c.CapitalName
		}
		for _, c := range out.Cities {
			m[c.Key] = c.Name
		}
		for _, c := range out.Cultures {
			m[c.Key] = c.Name
		}
		for _, f := range out.Features {
			m[f.Key] = f.Name
		}
		for _, s := range out.Sights {
			m[s.Key] = s.Name
		}
		return m
	}
	na, nb := names(a), names(b)
	for key, name := range na {
		if other, ok := nb[key]; ok && !skip[key] && other != name {
			t.Fatalf("%s is %q in one world and %q in the other", key, name, other)
		}
	}
	shared := 0
	for _, c := range a.Table {
		if rowByKey(b, c.Key) != nil {
			shared++
		}
	}
	return shared
}

func capitalEdit(lon, lat float64, from *world.CountryInfo) string {
	if from == nil {
		return fmt.Sprintf(`{"capitals":[{"lon":%.3f,"lat":%.3f}]}`, lon, lat)
	}
	return fmt.Sprintf(`{"capitals":[{"lon":%.3f,"lat":%.3f,"from":[%.3f,%.3f]}]}`, lon, lat, from.CapitalLon, from.CapitalLat)
}

func TestMovingACapitalRenamesNothingElse(t *testing.T) {
	l, base := editWorld(t, "")
	if len(base.Table) < 10 {
		t.Fatalf("only %d countries", len(base.Table))
	}
	row := base.Table[3]
	// Move it to the farthest of its own cities.
	target, most := world.City{}, -1.0
	for _, c := range base.Cities {
		if d := kmBetween(l.g, c.Cell, row.Capital); c.Country == row.ID && d > most {
			target, most = c, d
		}
	}
	if most < 0 {
		t.Fatalf("%s has no city to move its capital to", row.Name)
	}
	_, moved := editWorld(t, capitalEdit(target.Lon, target.Lat, &row))
	now := rowByKey(moved, row.Key)
	if now == nil {
		t.Fatalf("the country %s (%s) is gone", row.Name, row.Key)
	}
	if now.Capital != target.Cell || !now.Pinned || now.CapitalKey != row.CapitalKey {
		t.Fatalf("the capital should stand on cell %d, pinned, keyed %s: %+v", target.Cell, row.CapitalKey, now)
	}
	if now.Name != row.Name || now.CapitalName != row.CapitalName || now.Culture != row.Culture {
		t.Fatalf("moved, %s with capital %s (culture %d) became %s with %s (culture %d)",
			row.Name, row.CapitalName, row.Culture, now.Name, now.CapitalName, now.Culture)
	}
	for _, c := range moved.Table {
		if c.Key != row.Key && c.Pinned {
			t.Fatalf("%s is pinned, but only %s was moved", c.Name, row.Name)
		}
	}
	if shared := sameNamesBut(t, base, moved, nil); shared < len(base.Table)-2 {
		t.Fatalf("only %d of %d countries are left after moving one capital", shared, len(base.Table))
	}
}

func TestAddingACapitalAddsACountry(t *testing.T) {
	l, base := editWorld(t, "")
	// The city farthest from every capital.
	target, most := world.City{}, -1.0
	for _, c := range base.Cities {
		near := math.Inf(1)
		for _, r := range base.Table {
			near = math.Min(near, kmBetween(l.g, c.Cell, r.Capital))
		}
		if near > most {
			target, most = c, near
		}
	}
	_, added := editWorld(t, capitalEdit(target.Lon, target.Lat, nil))
	key := countryKey(target.Cell)
	row := rowByKey(added, key)
	if row == nil || row.Capital != target.Cell || !row.Pinned || row.CapitalKey != townKey(target.Cell) {
		t.Fatalf("want a country %s with its capital on cell %d, got %+v", key, target.Cell, row)
	}
	if len(added.Table) < len(base.Table) {
		t.Fatalf("%d countries before, %d after adding one", len(base.Table), len(added.Table))
	}
	for _, c := range added.Cities {
		if c.Key == row.CapitalKey {
			t.Fatalf("a city stands where the new capital stands")
		}
	}
	// The town that stood there is now the capital, under its own name; the
	// rest keep theirs.
	if row.CapitalName != target.Name {
		t.Fatalf("the town %s became the capital %s", target.Name, row.CapitalName)
	}
	if shared := sameNamesBut(t, base, added, nil); shared < len(base.Table)-2 {
		t.Fatalf("only %d of %d countries are left after adding one", shared, len(base.Table))
	}
}

func sameWorld(t *testing.T, what string, a, b *world.Countries) {
	t.Helper()
	if !bytes.Equal(a.Country, b.Country) || !reflect.DeepEqual(a.Table, b.Table) || !reflect.DeepEqual(a.Cities, b.Cities) ||
		!reflect.DeepEqual(a.Features, b.Features) || !reflect.DeepEqual(a.Sights, b.Sights) {
		t.Fatalf("%s changed the world", what)
	}
}

func TestEditsThatMatchNothingAreLeftOut(t *testing.T) {
	_, base := editWorld(t, "")
	first, second := base.Table[0], base.Table[1]
	for what, edits := range map[string]string{
		"unreadable text":              `{"capitals":[{"lon":1`,
		"edits of the wrong shape":     `{"names":["x"],"capitals":{"lon":1,"lat":2}}`,
		"a capital with no position":   `{"capitals":[{"lon":"12","lat":3},{"lat":3},null,7]}`,
		"a name for nothing":           `{"names":{"c99999999":"Nowhere","p-sea-1":"Gone Sea"}}`,
		"a pin on a capital":           capitalEdit(first.CapitalLon, first.CapitalLat, nil),
		"a move onto another capital":  capitalEdit(second.CapitalLon, second.CapitalLat, &first),
		"a move from where none stood": `{"capitals":[{"lon":0,"lat":10,"from":[90,0]}]}`,
	} {
		_, out := editWorld(t, edits)
		sameWorld(t, what, base, out)
	}
}

func TestAPinInTheSeaFarFromLandIsDropped(t *testing.T) {
	// Half the world is ocean; a pin in the middle of it has no land within reach.
	build := func(edits string) *world.Countries {
		l := flatLand()
		for i := 0; i < l.g.N; i++ {
			if l.g.Pos[i].X < 0 {
				l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
			}
		}
		s := defaults()
		s.count, s.cities = 8, 20
		s.edits = pipeline.ParseEdits(edits)
		return buildWith(l, s, 5, testRand(1))
	}
	base := build("")
	sameWorld(t, "a pin far out at sea", base, build(capitalEdit(180, 0, nil)))
	// Just off the coast it comes ashore, unless a capital stands there already.
	for lat := -60.0; lat <= 60; lat += 10 {
		out := build(capitalEdit(-95, lat, nil))
		if reflect.DeepEqual(out.Table, base.Table) {
			continue // it fell on a capital
		}
		pinned := 0
		for _, c := range out.Table {
			if c.Pinned {
				pinned++
				if math.Abs(c.CapitalLon) > 90 || math.Abs(c.CapitalLat-lat) > 10 {
					t.Fatalf("a pin at -95, %v landed at %v, %v", lat, c.CapitalLon, c.CapitalLat)
				}
			}
		}
		if pinned != 1 {
			t.Fatalf("one pin, %d pinned capitals", pinned)
		}
		return
	}
	t.Fatal("no pin just off the coast came ashore")
}

func TestACapitalPutByHandIsNeverDissolved(t *testing.T) {
	l := seaBelt()
	g := l.g
	// A barren islet in the middle of the strait, out of everyone's reach.
	islet := g.Nearest(geo.Vec3{Y: 1})
	l.water[islet], l.height[islet], l.scored[islet], l.score[islet] = false, 100, true, 0
	s := defaults()
	s.count, s.cities = 20, 40
	lon, lat := geo.LonLat(g.Pos[islet])
	s.edits = pipeline.ParseEdits(capitalEdit(lon*180/math.Pi, lat*180/math.Pi, nil))
	out := buildWith(l, s, 5, testRand(1))
	row := rowByKey(out, countryKey(islet))
	if row == nil || !row.Pinned || row.Capital != islet {
		t.Fatalf("the capital put on a barren islet was dissolved: %+v", row)
	}
	if row.AreaKm2 >= l.minCountryKm2(0) {
		t.Fatalf("the test wants a country under the minimum size, got %.0f km²", row.AreaKm2)
	}
	checkIDRules(t, l, out)
}

// highWorld is flatLand with a river along the equator into a sea cell and
// a range across the north pole, highest on its centre line.
func highWorld() (l *land, river []int32, ridge func(i int32) bool) {
	l = flatLand()
	g := l.g
	river = walk(g, g.Nearest(geo.FromLonLat(0, 0)), geo.FromLonLat(1.2, 0))
	for k, c := range river[:len(river)-1] {
		l.receiver[c], l.discharge[c] = river[k+1], float32(2000+50*k)
	}
	mouth := river[len(river)-1]
	l.water[mouth], l.scored[mouth], l.score[mouth], l.height[mouth] = true, false, 0, 0
	ridge = func(i int32) bool { p := g.Pos[i]; return p.Z > 0.5 && math.Abs(p.X) < 0.06 }
	for i := int32(0); i < int32(g.N); i++ {
		if ridge(i) {
			l.height[i] = float32(3000 - 15000*math.Abs(g.Pos[i].X))
		}
	}
	return l, river, ridge
}

func buildHigh(edits string) (*land, []int32, func(int32) bool, *world.Countries) {
	l, river, ridge := highWorld()
	s := defaults()
	s.count, s.cities = 14, 30
	s.edits = pipeline.ParseEdits(edits)
	return l, river, ridge, buildWith(l, s, 5, testRand(2))
}

func oneOf(t *testing.T, out *world.Countries, kind string) world.Feature {
	t.Helper()
	found := ofKind(out.Features, kind)
	if len(found) != 1 {
		t.Fatalf("want one %s, got %d", kind, len(found))
	}
	return found[0]
}

func TestARenameShowsWhereverTheNameIsQuoted(t *testing.T) {
	_, stem, _, base := buildHigh("")
	rng, river := oneOf(t, base, world.PlaceRange), oneOf(t, base, world.PlaceRiver)
	var hill, top *world.CountryInfo // a country whose highest point is no sight, and the one holding the range's top
	for k := range base.Table {
		c := &base.Table[k]
		if c.Peak != nil && c.Peak.Range != "" && top == nil {
			top = c
		}
		if c.Peak != nil && c.Peak.Range == "" && hill == nil {
			hill = c
		}
	}
	if top == nil || hill == nil || len(base.Cities) == 0 || len(base.Cultures) == 0 {
		t.Fatal("the test needs a country on the range, one off it, a city and a culture")
	}
	city, culture, country := base.Cities[0], base.Cultures[0], base.Table[0]
	names := map[string]string{
		rng.Key: "Grey Wall", river.Key: "Long Water", hill.Peak.Key: "Lookout", city.Key: "Harbour Town",
		culture.Key: "Valley Folk", country.Key: "Old Kingdom", country.CapitalKey: "Seat",
	}
	var parts []string
	for k, v := range names {
		parts = append(parts, fmt.Sprintf("%q:%q", k, v))
	}
	_, _, _, out := buildHigh(`{"names":{` + strings.Join(parts, ",") + `}}`)

	if got := oneOf(t, out, world.PlaceRange); got.Name != "Grey Wall" {
		t.Fatalf("the range is %q", got.Name)
	}
	if got := oneOf(t, out, world.PlaceRiver); got.Name != "Long Water" {
		t.Fatalf("the river is %q", got.Name)
	}
	if out.Cities[0].Name != "Harbour Town" || out.Cultures[0].Name != "Valley Folk" ||
		out.Table[0].Name != "Old Kingdom" || out.Table[0].CapitalName != "Seat" {
		t.Fatalf("renames by key: city %q, culture %q, country %q with capital %q",
			out.Cities[0].Name, out.Cultures[0].Name, out.Table[0].Name, out.Table[0].CapitalName)
	}
	if p := rowByKey(out, top.Key).Peak; p.Range != "Grey Wall" {
		t.Fatalf("%s's highest point stands in the %q", top.Name, p.Range)
	}
	if p := rowByKey(out, hill.Key).Peak; p.Name != "Lookout" {
		t.Fatalf("%s's highest point is %q", hill.Name, p.Name)
	}
	rivers := 0
	for _, c := range out.Table {
		if c.River != nil {
			rivers++
			if c.River.Name != "Long Water" {
				t.Fatalf("%s's river is the %q", c.Name, c.River.Name)
			}
		}
	}
	quoted := false
	for _, s := range out.Sights {
		if s.Kind == world.SightDelta {
			quoted = s.Name == "Long Water Delta" && strings.Contains(s.Note, "the Long Water")
		}
	}
	if rivers == 0 || !quoted {
		t.Fatalf("the renamed river shows on %d country cards; its delta quotes it: %v", rivers, quoted)
	}
	// Renaming leaves everything else as it was.
	sameNamesBut(t, base, out, map[string]bool{rng.Key: true, river.Key: true, city.Key: true, culture.Key: true,
		country.Key: true, country.CapitalKey: true, sightKey(world.SightDelta, stem[len(stem)-2]): true})
	if !bytes.Equal(base.Country, out.Country) {
		t.Fatal("a rename moved a border")
	}
	// A name another thing already has is kept as asked.
	_, _, _, twice := buildHigh(fmt.Sprintf(`{"names":{%q:%q}}`, city.Key, country.Name))
	if twice.Cities[0].Name != country.Name {
		t.Fatalf("a city renamed after a country is %q", twice.Cities[0].Name)
	}
}

func checkKeysUnique(t *testing.T, out *world.Countries) {
	t.Helper()
	seen := map[string]bool{}
	add := func(key string) {
		if key == "" || seen[key] {
			t.Fatalf("key %q is empty or given twice", key)
		}
		seen[key] = true
	}
	for _, c := range out.Table {
		add(c.Key)
		add(c.CapitalKey)
		if c.Peak != nil {
			add(c.Peak.Key)
		}
	}
	for _, c := range out.Cities {
		add(c.Key)
	}
	for _, c := range out.Cultures {
		add(c.Key)
	}
	for _, f := range out.Features {
		add(f.Key)
	}
	for _, s := range out.Sights {
		add(s.Key)
	}
	for _, d := range out.Deposits {
		add(d.Key)
	}
}

func TestKeysAreUnique(t *testing.T) {
	_, _, _, high := buildHigh("")
	checkKeysUnique(t, high)
	_, base := editWorld(t, "")
	checkKeysUnique(t, base)
	// A capital moved away leaves its cell free, and a city may well be
	// picked there; it is left out rather than share the capital's key.
	row := base.Table[0]
	edits := fmt.Sprintf(`{"capitals":[{"lon":%.3f,"lat":%.3f,"from":[%.3f,%.3f]},{"lon":%.3f,"lat":%.3f}]}`,
		base.Cities[0].Lon, base.Cities[0].Lat, row.CapitalLon, row.CapitalLat, base.Cities[1].Lon, base.Cities[1].Lat)
	_, edited := editWorld(t, edits)
	checkKeysUnique(t, edited)
	pinned := 0
	for _, c := range edited.Table {
		if c.Pinned {
			pinned++
		}
	}
	if pinned != 2 {
		t.Fatalf("one capital moved and one added: %d pinned", pinned)
	}
}

func TestNamesRunAlongTheirRiverAndRange(t *testing.T) {
	l, river, ridge, out := buildHigh("")
	g := l.g
	near := func(lonLat [2]float64, cells []int32) bool {
		p := geo.FromLonLat(lonLat[0]*math.Pi/180, lonLat[1]*math.Pi/180)
		for _, c := range cells {
			if geo.Dist(p, g.Pos[c]) <= g.Spacing {
				return true
			}
		}
		return false
	}
	var ranged []int32
	sum := 0.0
	for i := int32(0); i < int32(g.N); i++ {
		if ridge(i) && l.height[i] >= rangeLowest {
			ranged = append(ranged, i)
			sum += float64(l.height[i])
		}
	}
	for _, f := range out.Features {
		switch f.Kind {
		case world.PlaceRiver, world.PlaceRange:
		default:
			if f.Path != nil {
				t.Fatalf("a %s has a path", f.Kind)
			}
			continue
		}
		if len(f.Path) < 2 || len(f.Path) > maxPathPoints {
			t.Fatalf("the %s's path has %d points", f.Kind, len(f.Path))
		}
		cells := river
		if f.Kind == world.PlaceRange {
			cells = ranged
		}
		high := 0.0
		for _, p := range f.Path {
			if !near(p, cells) {
				t.Fatalf("a point of the %s's path, %v, is off it", f.Kind, p)
			}
			high += float64(l.height[g.Nearest(geo.FromLonLat(p[0]*math.Pi/180, p[1]*math.Pi/180))])
		}
		if f.Kind == world.PlaceRange {
			if mean, along := sum/float64(len(ranged)), high/float64(len(f.Path)); !(along > mean+100) {
				t.Fatalf("the range's path runs %.0f m high on average, the range %.0f m", along, mean)
			}
			// The middle 70 % of a crest about 2 rad long.
			if km := pathKm(f.Path); km < 0.5*2*geo.EarthRadiusKm || km > 1.6*geo.EarthRadiusKm {
				t.Fatalf("the range's path is %.0f km long", km)
			}
		} else if km := pathKm(f.Path); km < 0.4*f.Size || km > 0.62*f.Size {
			// The middle 60 %, a little shorter for the zigzag smoothed away.
			t.Fatalf("the river's path is %.0f km of %.0f", km, f.Size)
		}
	}
	oneOf(t, out, world.PlaceRange)
	oneOf(t, out, world.PlaceRiver)
}

func pathKm(path [][2]float64) float64 {
	km := 0.0
	for k := 1; k < len(path); k++ {
		a := geo.FromLonLat(path[k-1][0]*math.Pi/180, path[k-1][1]*math.Pi/180)
		b := geo.FromLonLat(path[k][0]*math.Pi/180, path[k][1]*math.Pi/180)
		km += geo.Dist(a, b) * geo.EarthRadiusKm
	}
	return km
}
