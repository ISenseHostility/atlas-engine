package countries

import (
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// When the history makes the map, this stage draws twice. First as it always
// has: capitals, cities, cultures and the countries grown from the capitals,
// which is the ground the history is played on. Then, when the history has
// run and its last era is known, once more: the states that last to the end
// are the countries, on the land they hold, each with the seat it ended in
// as its capital.

// Final is the map a history ended on: who holds each cell, and for each
// country, in id order, the cell its capital stands on and its name.
type Final struct {
	Country []uint8
	Seats   []int32
	Names   []string
}

// lonely is the size, in cells, under which a piece of a town's land that
// does not hold the town joins the land around it.
const lonely = 6

// TownLands parts the land the countries hold among their towns. Every town
// spreads over the ground as a capital does, all at one pace, and takes what
// it reaches first: so a town's land ends on a crest, a great river or the
// edge of a people, as a country's does, and a border the history draws
// between two towns runs where a border would. Each cell gets the cell of
// its town, or -1 where no country holds land.
func (Stage) TownLands(in pipeline.Inputs, p pipeline.Params, co *world.Countries) []int32 {
	l, _ := landOf(in, p)
	s := settingsFrom(p)
	s.heartland, s.cityPullKm = 0, 0
	l.culture = co.Culture
	l.findBasins()
	g := l.g
	var caps []capital
	for _, c := range co.Table {
		caps = append(caps, capital{cell: c.Capital})
	}
	for _, c := range co.Cities {
		if c.Country > 0 && c.Country <= len(co.Table) {
			caps = append(caps, capital{cell: c.Cell})
		}
	}
	lands := make([]int32, g.N)
	for i := range lands {
		lands[i] = -1
	}
	if len(caps) == 0 {
		return lands
	}
	owner := growCities(l, s, caps, nil, 0)
	held := func(i int) bool { return isCountry(co.Country[i]) }
	for i := 0; i < g.N; i++ {
		if !held(i) {
			continue
		}
		if o := owner[i]; o >= 0 {
			lands[i] = caps[o].cell
			continue
		}
		// Out of every town's reach across the water: the nearest as the crow flies.
		best, near := -1, -2.0
		for k, c := range caps {
			if d := g.Pos[i].Dot(g.Pos[c.cell]); d > near {
				best, near = k, d
			}
		}
		lands[i] = caps[best].cell
	}
	// A sliver cut off from its town goes to the land beside it.
	seen := make([]bool, g.N)
	solid := make([]bool, g.N)
	var patch, stack, loose []int32
	for start := 0; start < g.N; start++ {
		if seen[start] || lands[start] < 0 {
			continue
		}
		town, home := lands[start], false
		patch, stack = patch[:0], append(stack[:0], int32(start))
		seen[start] = true
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			patch = append(patch, i)
			home = home || i == town
			for _, j := range g.Neighbors(int(i)) {
				if !seen[j] && lands[j] == town {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
		if home || len(patch) >= lonely {
			for _, i := range patch {
				solid[i] = true
			}
		} else {
			loose = append(loose, patch...)
		}
	}
	type change struct{ cell, town int32 }
	for len(loose) > 0 {
		var ring []change
		rest := loose[:0]
		for _, i := range loose {
			best := int32(-1)
			for _, j := range g.Neighbors(int(i)) {
				if solid[j] && (best < 0 || lands[j] < best) {
					best = lands[j]
				}
			}
			if best >= 0 {
				ring = append(ring, change{i, best})
			} else {
				rest = append(rest, i)
			}
		}
		if len(ring) == 0 {
			break // an islet with no solid land beside it keeps the town it has
		}
		for _, c := range ring {
			lands[c.cell], solid[c.cell] = c.town, true
		}
		loose = rest
	}
	return lands
}

// Redraw draws the map again as a history left it. The towns, the peoples
// and their languages are the first drawing's; who holds what, which towns
// are capitals and what the countries are called is the history's. People,
// roads, ports, the names of the geography, the deposits and the facts of
// each country then follow from the new map as they did from the old. r is
// the stream the first drawing drew its names from, so that every town, sea
// and range keeps the name the history knows it by.
func (Stage) Redraw(in pipeline.Inputs, p pipeline.Params, draft *world.Countries, f Final, r *rand.Rand) *world.Countries {
	l, level := landOf(in, p)
	s := settingsFrom(p)
	l.culture = draft.Culture
	l.findBasins()
	g := l.g

	// The first drawing's names, drawn again the same way: the languages and
	// the names already taken are then as they were.
	ghost := &world.Countries{Level: level, RadiusKm: l.km,
		Table:    append([]world.CountryInfo(nil), draft.Table...),
		Cities:   append([]world.City(nil), draft.Cities...),
		Cultures: append([]world.CultureInfo(nil), draft.Cultures...),
		Families: append([]world.FamilyInfo(nil), draft.Families...)}
	added := make([]bool, len(draft.Table))
	for k, c := range draft.Table {
		added[k] = c.Pinned && c.Origin == c.Capital
	}
	speech := nameWorld(r, l, ghost, added)

	type town struct {
		key, name, meaning string
		origin             int32
		pinned, placed     bool
	}
	towns := map[int32]town{}
	for _, c := range draft.Cities {
		towns[c.Cell] = town{key: c.Key, name: c.Name, meaning: c.Meaning, origin: c.Cell, placed: c.Placed}
	}
	for _, c := range draft.Table {
		towns[c.Capital] = town{key: c.CapitalKey, name: c.CapitalName, meaning: c.CapitalMeaning, origin: c.Origin, pinned: c.Pinned}
	}

	caps := make([]capital, len(f.Seats))
	seat := map[int32]bool{}
	for k, c := range f.Seats {
		caps[k] = capital{cell: c}
		seat[c] = true
	}
	out := &world.Countries{Level: level, RadiusKm: l.km, Country: f.Country}
	describe(l, caps, out)
	for k := range out.Table {
		row := &out.Table[k]
		t, ok := towns[row.Capital]
		if !ok {
			t = town{key: townKey(row.Capital), origin: row.Capital}
		}
		row.Origin, row.Pinned = t.origin, t.pinned
		row.Key, row.CapitalKey = countryKey(t.origin), t.key
		row.CapitalName, row.CapitalMeaning = t.name, t.meaning
		if k < len(f.Names) {
			row.Name = f.Names[k]
		}
		s.rename(row.Key, &row.Name)
		if l.culture != nil {
			if c := int(l.culture[row.Origin]); c >= 1 && c <= len(draft.Cultures) {
				row.Culture = c
			}
		}
	}

	// A capital the history passed over is a town like any other.
	deg := 180 / math.Pi
	city := func(cell int32) {
		if seat[cell] {
			return
		}
		t := towns[cell]
		lon, lat := geo.LonLat(g.Pos[cell])
		c := world.City{Key: t.key, Name: t.name, Meaning: t.meaning, Cell: cell, Lon: lon * deg, Lat: lat * deg, Placed: t.placed}
		if id := f.Country[cell]; isCountry(id) {
			c.Country = int(id)
		}
		out.Cities = append(out.Cities, c)
	}
	for _, c := range draft.Table {
		city(c.Capital)
	}
	for _, c := range draft.Cities {
		city(c.Cell)
	}
	if out.Cities == nil {
		out.Cities = []world.City{}
	}
	out.Stats.Cities = len(out.Cities)
	placeLabels(l, out)

	out.Culture = draft.Culture
	out.Cultures = append([]world.CultureInfo(nil), draft.Cultures...)
	out.Families = draft.Families
	out.Languages = draft.Languages
	out.Stats.Cultures = draft.Stats.Cultures
	furnish(l, s, out, speech)
	return out
}
