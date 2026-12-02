package countries

import (
	"math/rand/v2"
	"strings"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

// Names come from made-up languages. Each language is a small set of sounds
// drawn from the pools below, so its names share a look; neighbouring
// countries share a language, and a country's cities are named in it.

var (
	plainOnsets   = []string{"b", "d", "f", "g", "h", "k", "l", "m", "n", "p", "r", "s", "t", "v", "z", "y", "w"}
	clusterOnsets = []string{"br", "dr", "kr", "tr", "st", "sk", "th", "sh", "ch", "vr", "kh", "gl", "zh", "pr", "fl"}
	plainVowels   = []string{"a", "e", "i", "o", "u"}
	otherVowels   = []string{"ae", "ai", "ei", "ou", "ia", "io", "ua", "oa", "au", "ea", "ie"}
	codaPool      = []string{"n", "r", "l", "s", "th", "m", "k", "sh", "nd", "rn", "st", "t", "d", "ng", "rk"}
	countryEnds   = []string{"ia", "or", "eth", "ar", "un", "is", "en", "os", "ai", "und", "mar", "ora", "ya", "an", "ir", "um", "esh", "ova", "aly", "ene"}
	placeEnds     = []string{"a", "o", "i", "en", "ar", "os", "um", "eth", "an", "is", "or", "el", "ak", "ir", "on", "ur", "ey", "ad", "im", "ow"}
	maxNameRunes  = 14
)

type language struct {
	onsets, vowels, codas  []string
	countryEnds, placeEnds []string
}

// some returns n of the pool's entries, in an order the generator picks.
func some(r *rand.Rand, pool []string, n int) []string {
	out := make([]string, 0, n)
	for _, k := range r.Perm(len(pool))[:n] {
		out = append(out, pool[k])
	}
	return out
}

func newLanguage(r *rand.Rand) language {
	return language{
		onsets:      append(some(r, plainOnsets, 6), some(r, clusterOnsets, 2)...),
		vowels:      append(some(r, plainVowels, 3), some(r, otherVowels, 2)...),
		codas:       some(r, codaPool, 5),
		countryEnds: some(r, countryEnds, 3),
		placeEnds:   some(r, placeEnds, 4),
	}
}

func pick(r *rand.Rand, from []string) string { return from[r.IntN(len(from))] }

// word strings syllables together. Only the first syllable may start with a
// vowel, so two vowels never run into each other; only the last may end in a
// consonant, so consonants never pile up; a word holds at most one double
// vowel, and never the same syllable twice in a row.
func (lg language) word(r *rand.Rand, syllables int) string {
	var b strings.Builder
	prev, double := "", false
	for k := 0; k < syllables; k++ {
		syl, doubled := "", false
		for try := 0; try < 4; try++ {
			syl, doubled = "", false
			if k > 0 || syllables == 1 || r.Float64() < 0.8 {
				syl = pick(r, lg.onsets)
			}
			if !double && r.Float64() < 0.2 {
				syl += pick(r, lg.vowels[3:])
				doubled = true
			} else {
				syl += pick(r, lg.vowels[:3])
			}
			if k == syllables-1 && r.Float64() < 0.45 {
				syl += pick(r, lg.codas)
			}
			if syl != prev {
				break
			}
		}
		b.WriteString(syl)
		prev, double = syl, double || doubled
	}
	return b.String()
}

func isVowel(c byte) bool { return strings.IndexByte("aeiou", c) >= 0 }

// join puts an ending on a root. Where a vowel would meet a vowel, the root
// drops its last vowels; a root too short for that gets an n in between.
func join(root, end string) string {
	if isVowel(end[0]) && isVowel(root[len(root)-1]) {
		if trimmed := strings.TrimRight(root, "aeiou"); len(trimmed) >= 2 {
			root = trimmed
		} else {
			root += "n"
		}
	}
	return root + end
}

func title(s string) string {
	parts := strings.Split(s, " ")
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

// country is a root with one of the language's country endings.
func (lg language) country(r *rand.Rand) string {
	return title(join(lg.word(r, 1+r.IntN(2)), pick(r, lg.countryEnds)))
}

// place names a capital or a city: a word of two or three syllables,
// sometimes with an ending, now and then two words.
func (lg language) place(r *rand.Rand) string {
	switch p := r.Float64(); {
	case p < 0.12:
		return title(lg.word(r, 1) + " " + lg.word(r, 2))
	case p < 0.5:
		return title(join(lg.word(r, 1+r.IntN(2)), pick(r, lg.placeEnds)))
	}
	return title(lg.word(r, 2+r.IntN(2)))
}

// namer hands out names, never the same one twice.
type namer struct {
	r    *rand.Rand
	used map[string]bool
}

// unique draws names until one is new and of a sensible length. After many
// tries it lengthens the last one, which always ends the search.
func (n *namer) unique(draw func(*rand.Rand) string, lg language) string {
	name := ""
	for try := 0; try < 40; try++ {
		name = draw(n.r)
		if runes := len([]rune(name)); runes >= 3 && runes <= maxNameRunes && !n.used[name] {
			n.used[name] = true
			return name
		}
	}
	if len([]rune(name)) > maxNameRunes-2 {
		name = name[:maxNameRunes-2]
	}
	for n.used[name] || len(name) < 3 {
		name += pick(n.r, lg.vowels[:3])
	}
	n.used[name] = true
	return name
}

// tongues is who speaks what, kept after the countries are named so that the
// seas and mountains around them can be named in the same languages.
type tongues struct {
	langs    []language // one per culture; a world without cultures has one
	culture  []uint8    // per cell, as in land; nil without cultures
	fam      []int      // language of each country, by table row
	capitals []geo.Vec3 // by table row
	names    namer
}

// at is the language spoken on a cell: that of the culture living there, or
// where no culture lives, that of the nearest capital.
func (t *tongues) at(g *grid.Grid, cell int32) language {
	if t.culture != nil {
		if c := int(t.culture[cell]); c >= 1 && c <= len(t.langs) {
			return t.langs[c-1]
		}
	}
	return t.near(g.Pos[cell])
}

// near is the language of the capital nearest to a point, for the sea and
// for land no culture lives on.
func (t *tongues) near(p geo.Vec3) language {
	if len(t.capitals) == 0 {
		return t.langs[0]
	}
	near := 0
	for j, c := range t.capitals {
		if geo.Dist(p, c) < geo.Dist(p, t.capitals[near]) {
			near = j
		}
	}
	return t.langs[t.fam[near]]
}

var peopleEnds = []string{"an", "ic", "ish", "i", "ese", "ian", "ar", "ite"}

// people names a culture and its language: a root with an ending such as
// -an or -ish.
func (lg language) people(r *rand.Rand) string {
	return title(join(lg.word(r, 1+r.IntN(2)), pick(r, peopleEnds)))
}

// nameWorld names every culture, country, capital and city. Each culture has
// a language of its own; a country speaks the language of the culture its
// capital stands in, and a city that of its own ground, so a country may hold
// towns of another tongue. The order of draws is fixed (languages, cultures,
// then countries in id order with their capitals, then cities in pick order),
// so one seed always gives the same names.
func nameWorld(r *rand.Rand, l *land, out *world.Countries) *tongues {
	g := l.g
	t := &tongues{names: namer{r: r, used: map[string]bool{}}, culture: l.culture}
	t.langs = make([]language, max(1, len(out.Cultures)))
	for i := range t.langs {
		t.langs[i] = newLanguage(r)
	}
	for i := range out.Cultures {
		out.Cultures[i].Name = t.names.unique(t.langs[i].people, t.langs[i])
	}
	n := len(out.Table)
	t.fam = make([]int, n)
	t.capitals = make([]geo.Vec3, n)
	for i := range out.Table {
		c := &out.Table[i]
		if c.Culture >= 1 && c.Culture <= len(t.langs) {
			t.fam[i] = c.Culture - 1
		}
		lg := t.langs[t.fam[i]]
		c.Name = t.names.unique(lg.country, lg)
		c.CapitalName = t.names.unique(lg.place, lg)
		t.capitals[i] = g.Pos[c.Capital]
	}
	for i := range out.Cities {
		city := &out.Cities[i]
		lg := t.at(g, city.Cell)
		city.Name = t.names.unique(lg.place, lg)
	}
	return t
}
