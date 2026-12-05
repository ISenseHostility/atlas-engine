package chronicle

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/geo"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

// Minorities and dialects. The countries stage grows the peoples first and
// the countries after, so a border need not follow a language: this reads
// off who speaks what in each country, names the pieces of a country where
// another language is spoken, and gives every language a dialect in each
// country it is spoken in, a few sound shifts away from the speech of the
// land it comes from.

const (
	// A piece of a country is a minority region from this share of the
	// country's people and this many cells on; the map names at most maxMinorities.
	minorityShare, minorityCells, maxMinorities = 0.015, 2, 80
	// A language has a dialect of its own in a country where this share of
	// all its speakers live; the layer has room for 254.
	dialectShare, maxDialects = 0.004, 254
	// The words a dialect is told by.
	dialectWords = 4
	// The stream the name of a minority region is drawn from.
	streamMinority = 42
)

// tongues works out the languages of every country.
func (w *writer) tongues() {
	co := w.co
	n := len(co.Table)
	t := &w.out.Tongues
	t.Countries = make([]world.CountryTongues, n)
	t.Minorities, t.Dialects = []world.Minority{}, []world.Dialect{}
	for i := range t.Countries {
		t.Countries[i] = world.CountryTongues{ID: i + 1, Languages: []world.TongueShare{}}
	}
	cells := len(co.Country)
	if n == 0 || len(co.Culture) != cells || len(co.Cultures) == 0 {
		return
	}
	km2 := co.RadiusKm * co.RadiusKm
	people := func(i int) float64 {
		if len(co.Density) != cells {
			return 0
		}
		return float64(co.Density[i]) * float64(w.g.Area[i]) * km2
	}
	cultured := func(i int) int {
		if u := int(co.Culture[i]); u >= 1 && u <= len(co.Cultures) {
			return u
		}
		return 0
	}
	homed := func(i int) int {
		if c := int(co.Country[i]); c >= 1 && c <= n {
			return c
		}
		return 0
	}

	// Who speaks what where.
	type pair struct{ country, culture int }
	spoken := map[pair]float64{}
	total := make([]float64, n+1)
	speakers := make([]float64, len(co.Cultures)+1)
	for i := 0; i < cells; i++ {
		c, u := homed(i), cultured(i)
		if c == 0 {
			continue
		}
		p := people(i)
		total[c] += p
		if u != 0 {
			spoken[pair{c, u}] += p
			speakers[u] += p
		}
	}
	pairs := make([]pair, 0, len(spoken))
	for k := range spoken {
		pairs = append(pairs, k)
	}
	sort.Slice(pairs, func(a, b int) bool {
		if spoken[pairs[a]] != spoken[pairs[b]] {
			return spoken[pairs[a]] > spoken[pairs[b]]
		}
		if pairs[a].country != pairs[b].country {
			return pairs[a].country < pairs[b].country
		}
		return pairs[a].culture < pairs[b].culture
	})

	// The dialects: a language as each country speaks it. The speech of
	// the country the language comes from is the standard.
	home := make([]int, len(co.Cultures)+1)
	for _, u := range co.Cultures {
		if c := homed(int(u.Hearth)); c != 0 && spoken[pair{c, u.ID}] > 0 {
			home[u.ID] = c
		}
	}
	for _, k := range pairs { // the largest first: a language whose hearth lies in no country
		if home[k.culture] == 0 {
			home[k.culture] = k.country
		}
	}
	spread := make([]int, len(co.Cultures)+1) // how many countries speak each language
	for _, k := range pairs {
		if spoken[k] >= dialectShare*speakers[k.culture] {
			spread[k.culture]++
		}
	}
	dialectOf := map[pair]int{}
	standard := make([]int, len(co.Cultures)+1)
	add := func(k pair) {
		if len(t.Dialects) >= maxDialects {
			return
		}
		u, c := co.Cultures[k.culture-1], co.Table[k.country-1]
		d := world.Dialect{ID: len(t.Dialects) + 1, Culture: k.culture, Country: k.country, Speakers: math.Round(spoken[k]), Words: []world.DialectWord{}}
		if k.country == home[k.culture] {
			d.Standard = true
			d.Name = u.Name
			if spread[k.culture] > 1 {
				d.Name = "High " + u.Name
			}
			d.Note = fmt.Sprintf("%s as it is spoken in %s, where it comes from.", u.Name, c.Name)
			standard[k.culture] = d.ID
		} else {
			d.Name = c.Name + " " + u.Name
			shifts := 1 + (k.country+k.culture)%2
			if c.Culture != k.culture {
				shifts++ // a minority's speech drifts further
			}
			if k.culture <= len(co.Languages) {
				lang := co.Languages[k.culture-1]
				local := countries.DialectWords(lang, uint64(k.culture)<<20|uint64(k.country), shifts)
				for j, word := range lang.Words {
					if j < len(local) && local[j].Root != word.Root && len(d.Words) < dialectWords {
						d.Words = append(d.Words, world.DialectWord{Means: word.Means, Standard: word.Root, Local: local[j].Root})
					}
				}
			}
			d.Note = fmt.Sprintf("%s as it is spoken in %s.", u.Name, c.Name)
			if len(d.Words) > 0 {
				said := make([]string, len(d.Words))
				for j, word := range d.Words {
					said[j] = fmt.Sprintf("“%s” for %s (not “%s”)", word.Local, word.Means, word.Standard)
				}
				d.Note = fmt.Sprintf("%s as it is spoken in %s: they say %s.", u.Name, c.Name, list(said, dialectWords))
			}
		}
		dialectOf[k] = d.ID
		t.Dialects = append(t.Dialects, d)
	}
	for _, k := range pairs { // the standards first, so every language has one
		if k.country == home[k.culture] {
			add(k)
		}
	}
	for _, k := range pairs {
		if k.country != home[k.culture] && spoken[k] >= dialectShare*speakers[k.culture] {
			add(k)
		}
	}
	// The layer: a pair too small for a dialect of its own speaks the standard.
	w.out.Dialect = make([]uint8, cells)
	for i := 0; i < cells; i++ {
		switch u := cultured(i); {
		case co.Country[i] == world.CountryWater:
		case u == 0:
			w.out.Dialect[i] = 255
		default:
			id := dialectOf[pair{homed(i), u}]
			if id == 0 {
				id = standard[u]
			}
			if id == 0 {
				id = 255
			}
			w.out.Dialect[i] = uint8(id)
		}
	}

	// The minority regions: the pieces of a country that speak another
	// language than the country's own.
	seen := make([]bool, cells)
	var regions []world.Minority
	for start := 0; start < cells; start++ {
		c, u := homed(start), cultured(start)
		if seen[start] || c == 0 || u == 0 || u == co.Table[c-1].Culture {
			continue
		}
		m := world.Minority{Country: c, Culture: u, Cell: int32(start)}
		best, size := -1.0, 0
		stack := []int32{int32(start)}
		seen[start] = true
		for len(stack) > 0 {
			i := int(stack[len(stack)-1])
			stack = stack[:len(stack)-1]
			size++
			p := people(i)
			m.People += p
			m.AreaKm2 += float64(w.g.Area[i]) * km2
			if p > best && !w.towns[int32(i)] {
				best, m.Cell = p, int32(i)
			}
			for _, j := range w.g.Neighbors(i) {
				if !seen[j] && homed(int(j)) == c && cultured(int(j)) == u {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
		if size >= minorityCells && m.People >= minorityShare*total[c] && m.People > 0 {
			regions = append(regions, m)
		}
	}
	sort.SliceStable(regions, func(a, b int) bool {
		if regions[a].People != regions[b].People {
			return regions[a].People > regions[b].People
		}
		return regions[a].Cell < regions[b].Cell
	})
	// The largest country that has each language for its own.
	kin := make([]int, len(co.Cultures)+1)
	for _, c := range co.Table {
		if u := c.Culture; u >= 1 && u < len(kin) && (kin[u] == 0 || c.Population > co.Table[kin[u]-1].Population) {
			kin[u] = c.ID
		}
	}
	deg := 180 / math.Pi
	for _, m := range regions[:min(len(regions), maxMinorities)] {
		u, c := co.Cultures[m.Culture-1], co.Table[m.Country-1]
		m.Name = w.names.Place(m.Culture, streamMinority, m.Cell)
		lon, lat := geo.LonLat(w.g.Pos[m.Cell])
		m.Lon, m.Lat = lon*deg, lat*deg
		m.Pct = math.Round(1000*m.People/math.Max(total[m.Country], 1)) / 10
		m.People, m.AreaKm2 = math.Round(m.People), math.Round(m.AreaKm2)
		m.Kin = kin[m.Culture]
		m.Note = fmt.Sprintf("A part of %s where %s is spoken, by some %s people.", c.Name, u.Name, whole(int(threeDigits(m.People))))
		switch {
		case m.Kin == 0:
			m.Note += " No country has the language for its own."
		case m.Kin != m.Country:
			m.Note += fmt.Sprintf(" It is the language of %s.", co.Table[m.Kin-1].Name)
		}
		t.Minorities = append(t.Minorities, m)
	}

	// Country by country.
	apart, everyone := 0.0, 0.0
	for _, k := range pairs {
		c := &t.Countries[k.country-1]
		pct := 100 * spoken[k] / math.Max(total[k.country], 1)
		if pct < 0.5 && len(c.Languages) > 0 {
			continue
		}
		id := dialectOf[k]
		if id == 0 {
			id = standard[k.culture]
		}
		c.Languages = append(c.Languages, world.TongueShare{Culture: k.culture, People: math.Round(spoken[k]), Pct: math.Round(10*pct) / 10, Dialect: id})
		everyone += spoken[k]
		if co.Table[k.country-1].Culture != k.culture {
			apart += spoken[k]
		}
	}
	for i := range t.Countries {
		c := &t.Countries[i]
		row := co.Table[i]
		if len(c.Languages) == 0 {
			continue
		}
		var s []string
		main := c.Languages[0]
		name := func(u int) string { return co.Cultures[u-1].Name }
		speech := name(main.Culture)
		if d := main.Dialect; d >= 1 && d <= len(t.Dialects) && !t.Dialects[d-1].Standard && t.Dialects[d-1].Country == row.ID {
			speech = fmt.Sprintf("%s, its own kind of %s", t.Dialects[d-1].Name, name(main.Culture))
		}
		if len(c.Languages) == 1 || main.Pct >= 99.5 {
			s = append(s, fmt.Sprintf("%s speaks %s, and nothing else.", row.Name, speech))
		} else {
			s = append(s, fmt.Sprintf("%s speaks %s: %s of its people do.", row.Name, speech, pctText(main.Pct)))
			var rest []string
			for _, l := range c.Languages[1:] {
				rest = append(rest, fmt.Sprintf("%s (%s)", name(l.Culture), pctText(l.Pct)))
			}
			s = append(s, fmt.Sprintf("The others speak %s.", list(rest, 4)))
		}
		var where []string
		for _, m := range t.Minorities {
			if m.Country == row.ID {
				where = append(where, fmt.Sprintf("%s (%s)", m.Name, name(m.Culture)))
			}
		}
		if len(where) > 0 {
			s = append(s, fmt.Sprintf("Its minorities live in %s.", list(where, 4)))
		}
		c.Text = strings.Join(s, " ")
	}
	w.out.Stats.Minorities, w.out.Stats.Dialects = len(t.Minorities), len(t.Dialects)
	if everyone > 0 {
		w.out.Stats.MinorityPct = math.Round(1000*apart/everyone) / 10
	}
}

// threeDigits rounds a count to its first three digits.
func threeDigits(v float64) float64 {
	if v < 1000 {
		return math.Round(v)
	}
	unit := math.Pow(10, math.Floor(math.Log10(v))-2)
	return math.Round(v/unit) * unit
}

// pctText writes a share: 12%, or 3.4% below ten.
func pctText(v float64) string {
	if v >= 10 {
		return fmt.Sprintf("%.0f%%", v)
	}
	return fmt.Sprintf("%.1f%%", v)
}
