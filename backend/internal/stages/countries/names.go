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
	maxFamilies   = 8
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

// families gives each point a language family, 0…k-1. The family homes are
// picked from the points, the first point and then whichever is farthest
// from the homes so far; every point joins its nearest home. So points close
// together share a family.
func families(pos []geo.Vec3, k int) []int {
	fam := make([]int, len(pos))
	if len(pos) == 0 || k <= 1 {
		return fam
	}
	homes := []int{0}
	for len(homes) < min(k, len(pos)) {
		far, most := -1, -1.0
		for i, p := range pos {
			near := 4.0
			for _, h := range homes {
				near = min(near, geo.Dist(p, pos[h]))
			}
			if near > most {
				far, most = i, near
			}
		}
		homes = append(homes, far)
	}
	for i, p := range pos {
		best := 0
		for f, h := range homes {
			if geo.Dist(p, pos[h]) < geo.Dist(p, pos[homes[best]]) {
				best = f
			}
		}
		fam[i] = best
	}
	return fam
}

// languageCount is how many languages a world of n countries speaks: about
// the square root, so 40 countries speak six.
func languageCount(n int) int {
	k := 1
	for k < maxFamilies && (k+1)*(k+1) <= n {
		k++
	}
	return k
}

// tongues is who speaks what, kept after the countries are named so that the
// seas and mountains around them can be named in the same languages.
type tongues struct {
	langs    []language
	fam      []int      // language of each country, by table row
	capitals []geo.Vec3 // by table row
	names    namer
}

// near is the language spoken around a point: that of the nearest capital. A
// world without countries still gets one language, made on first use.
func (t *tongues) near(p geo.Vec3) language {
	if len(t.langs) == 0 {
		t.langs = []language{newLanguage(t.names.r)}
	}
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

// nameWorld names every country, capital and city. The order of draws is
// fixed (languages, then countries in id order with their capitals, then
// cities in pick order), so one seed always gives the same names.
func nameWorld(r *rand.Rand, g *grid.Grid, out *world.Countries) *tongues {
	t := &tongues{names: namer{r: r, used: map[string]bool{}}}
	n := len(out.Table)
	if n == 0 && len(out.Cities) == 0 {
		return t
	}
	k := languageCount(n)
	t.langs = make([]language, k)
	for i := range t.langs {
		t.langs[i] = newLanguage(r)
	}
	t.capitals = make([]geo.Vec3, n)
	for i, c := range out.Table {
		t.capitals[i] = g.Pos[c.Capital]
	}
	t.fam = families(t.capitals, k)

	for i := range out.Table {
		lg := t.langs[t.fam[i]]
		out.Table[i].Name = t.names.unique(lg.country, lg)
		out.Table[i].CapitalName = t.names.unique(lg.place, lg)
	}
	for i := range out.Cities {
		city := &out.Cities[i]
		lg := t.langs[0]
		if city.Country > 0 {
			lg = t.langs[t.fam[city.Country-1]]
		} else {
			// A city no country holds speaks like the nearest capital.
			lg = t.near(g.Pos[city.Cell])
		}
		city.Name = t.names.unique(lg.place, lg)
	}
	return t
}
