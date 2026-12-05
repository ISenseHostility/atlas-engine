package countries

import (
	"math"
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
	// words is its root for each idea; nil for a language read back without them.
	words map[string]root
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
	// base seeds the stream each named thing draws from; see of.
	base uint64
	used map[string]bool
}

// What a named thing is, for the stream its name is drawn from: a thing of
// one kind and a thing of another on the same cell draw different names.
const (
	streamCountry = 1
	streamCapital = 2
	streamCity    = 3
	streamPeak    = 4 // a country's highest point that is not a sight
	streamPlace   = 10
	streamSight   = 30
	streamDeposit = 50
)

var (
	placeStreams = map[string]uint64{world.PlaceOcean: 0, world.PlaceSea: 1, world.PlaceLake: 2, world.PlaceRiver: 3,
		world.PlaceRange: 4, world.PlaceDesert: 5, world.PlaceIsland: 6, world.PlaceContinent: 7}
	sightStreams = map[string]uint64{world.SightPeak: 0, world.SightVolcano: 1, world.SightTrench: 2, world.SightWaterfall: 3,
		world.SightCanyon: 4, world.SightStrait: 5, world.SightPass: 6, world.SightDelta: 7, world.SightLake: 8}
)

// of is the stream the name of one thing is drawn from: what it is, and the
// cell it goes by. A thing's name so depends on nothing but the seed, the
// thing itself and its language, and moving one capital renames nothing else.
func (n *namer) of(kind uint64, cell int32) *rand.Rand {
	return rand.New(rand.NewPCG(n.base, kind<<32|uint64(uint32(cell))))
}

// unique draws names from r until one is new and of a sensible length. After
// many tries it lengthens the last one, which always ends the search.
func (n *namer) unique(r *rand.Rand, draw func(*rand.Rand) string, lg language) string {
	name := ""
	for try := 0; try < 40; try++ {
		name = draw(r)
		if runes := len([]rune(name)); runes >= 3 && runes <= maxNameRunes && !n.used[name] {
			n.used[name] = true
			return name
		}
	}
	if len([]rune(name)) > maxNameRunes-2 {
		name = name[:maxNameRunes-2]
	}
	for n.used[name] || len(name) < 3 {
		name += pick(r, lg.vowels[:3])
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
	capitals []geo.Vec3 // where each capital was generated, by table row
	added    []bool     // by table row: the capital was added by hand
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
// for land no culture lives on. Capitals count where they were generated,
// and one added by hand only when there is no other, so hand edits rename no sea.
func (t *tongues) near(p geo.Vec3) language {
	near := -1
	for _, hand := range []bool{false, true} {
		for j, c := range t.capitals {
			if (j < len(t.added) && t.added[j]) == hand && (near < 0 || geo.Dist(p, c) < geo.Dist(p, t.capitals[near])) {
				near = j
			}
		}
		if near >= 0 {
			return t.langs[t.fam[near]]
		}
	}
	return t.langs[0]
}

var peopleEnds = []string{"an", "ic", "ish", "i", "ese", "ian", "ar", "ite"}

// people names a culture and its language: a root with an ending such as
// -an or -ish.
func (lg language) people(r *rand.Rand) string {
	return title(join(lg.word(r, 1+r.IntN(2)), pick(r, peopleEnds)))
}

// speak makes the languages: one proto-language per family, with its words,
// and for each culture the language of the culture it branched from put
// through a few sound shifts of its own (the homeland's: the proto-language
// through one). A world without cultures has one language. It names the
// families after a word of their proto-language.
func speak(r *rand.Rand, out *world.Countries) []language {
	if len(out.Cultures) == 0 {
		lg := newLanguage(r)
		lg.words = lg.lexicon(r)
		return []language{lg}
	}
	langs := make([]language, len(out.Cultures))
	done := make([]bool, len(out.Cultures))
	for f := range out.Families {
		fam := &out.Families[f]
		proto := newLanguage(r)
		proto.words = proto.lexicon(r)
		fam.Name = title(join(proto.word(r, 1+r.IntN(2)), "ic"))
		for _, id := range fam.Cultures {
			from, n := proto, 1
			if p := out.Cultures[id-1].Parent; p >= 1 && p <= len(langs) && done[p-1] {
				from, n = langs[p-1], 3
			}
			langs[id-1], done[id-1] = from.derive(r, n), true
		}
	}
	for k := range langs {
		if !done[k] { // a culture no family lists: a language of its own
			langs[k] = newLanguage(r)
			langs[k].words = langs[k].lexicon(r)
		}
	}
	return langs
}

// groundOf is what a town's name may speak of: its height, its river, its shore.
func groundOf(l *land, cell int32) ground {
	_, lat := geo.LonLat(l.g.Pos[cell])
	return ground{lat: lat * 180 / math.Pi, height: float64(l.height[cell]), river: big(l.discharge[cell]) >= 0.5, coast: l.onSea(cell)}
}

// town names a capital or a city: about half the time two words of the
// language put together, else a mere sound.
func (t *tongues) town(l *land, r *rand.Rand, lg language, cell int32) (name, meaning string) {
	return t.names.meaningful(r, lg, townMeans, wordsFor("town", groundOf(l, cell)), lg.place)
}

// nameWorld names every culture, country, capital and city. Each culture has
// a language of its own; a country speaks the language of the culture its
// capital was generated in, and a city that of its own ground, so a country
// may hold towns of another tongue. The languages and the cultures' names
// come from r in a fixed order; every later name from a stream of its own
// (see namer.of), handed out in a fixed order (countries in id order with
// their capitals, then cities in pick order) so a name already taken is
// drawn again the same way. One seed so always gives the same names. added
// says, by table row, which capitals were added by hand; nil for none.
func nameWorld(r *rand.Rand, l *land, out *world.Countries, added []bool) *tongues {
	g := l.g
	t := &tongues{names: namer{used: map[string]bool{}}, culture: l.culture, added: added}
	t.langs = speak(r, out)
	for i := range out.Cultures {
		out.Cultures[i].Name = t.names.unique(r, t.langs[i].people, t.langs[i])
	}
	t.names.base = r.Uint64()
	n := len(out.Table)
	t.fam = make([]int, n)
	t.capitals = make([]geo.Vec3, n)
	for i := range out.Table {
		c := &out.Table[i]
		if c.Culture >= 1 && c.Culture <= len(t.langs) {
			t.fam[i] = c.Culture - 1
		}
		lg := t.langs[t.fam[i]]
		c.Name = t.names.unique(t.names.of(streamCountry, c.Origin), lg.country, lg)
		// A capital put on a town by hand keeps the town's name.
		capital := uint64(streamCapital)
		if i < len(added) && added[i] {
			capital = streamCity
		}
		c.CapitalName, c.CapitalMeaning = t.town(l, t.names.of(capital, c.Origin), lg, c.Origin)
		t.capitals[i] = g.Pos[c.Origin]
	}
	for i := range out.Cities {
		city := &out.Cities[i]
		lg := t.at(g, city.Cell)
		city.Name, city.Meaning = t.town(l, t.names.of(streamCity, city.Cell), lg, city.Cell)
	}
	out.Languages = make([]world.Language, len(t.langs))
	for i, lg := range t.langs {
		out.Languages[i] = world.Language{Onsets: lg.onsets, Vowels: lg.vowels, Codas: lg.codas, CountryEnds: lg.countryEnds, PlaceEnds: lg.placeEnds, Words: lg.glossary()}
	}
	return t
}

// StateNamer names the states of a world's past in the languages of its
// present, never with a name the present already uses.
type StateNamer struct {
	langs []language
	names namer
}

// NewStateNamer reads the languages of a finished map. base seeds the names.
func NewStateNamer(out *world.Countries, base uint64) *StateNamer {
	sn := &StateNamer{names: namer{base: base, used: map[string]bool{}}}
	for _, w := range out.Languages {
		sn.langs = append(sn.langs, language{onsets: w.Onsets, vowels: w.Vowels, codas: w.Codas, countryEnds: w.CountryEnds, placeEnds: w.PlaceEnds})
	}
	if len(sn.langs) == 0 {
		sn.langs = []language{newLanguage(rand.New(rand.NewPCG(base, 1)))}
	}
	taken := func(s string) {
		for _, word := range strings.Fields(s) {
			sn.names.used[word] = true
		}
		sn.names.used[s] = true
	}
	for _, c := range out.Table {
		taken(c.Name)
		taken(c.CapitalName)
	}
	for _, c := range out.Cities {
		taken(c.Name)
	}
	for _, c := range out.Cultures {
		taken(c.Name)
	}
	return sn
}

// Taken marks names as used, so Place never hands them out.
func (sn *StateNamer) Taken(names ...string) {
	for _, s := range names {
		sn.names.used[s] = true
	}
}

// Place draws a place name, such as that of a lake or a summit too small for
// the world's map, in a culture's language (0 or out of range: the first).
// stream says what kind of thing it is and id which one, so the same thing
// always draws the same name.
func (sn *StateNamer) Place(culture int, stream uint64, id int32) string {
	lg := sn.langs[0]
	if culture >= 1 && culture <= len(sn.langs) {
		lg = sn.langs[culture-1]
	}
	return sn.names.unique(sn.names.of(200+stream, id), lg.place, lg)
}

// Person draws a given name in a culture's language (0 or out of range: the
// first) from r: two syllables, now and then three. A woman's name ends in
// the language's first vowel. Names are not kept apart: two people may
// bear the same one.
func (sn *StateNamer) Person(culture int, r *rand.Rand, female bool) string {
	lg := sn.langs[0]
	if culture >= 1 && culture <= len(sn.langs) {
		lg = sn.langs[culture-1]
	}
	name := ""
	for try := 0; try < 8; try++ {
		name = lg.word(r, 2+r.IntN(4)/3)
		if n := len([]rune(name)); n >= 3 && n <= 10 {
			break
		}
	}
	if female {
		root := strings.TrimRight(name, "aeiou")
		if len(root) < 2 {
			root = name + "n"
		}
		name = root + lg.vowels[0]
	}
	return title(name)
}

// Name draws a new state's name in a culture's language (0 or out of range:
// the first), from a stream of its own: what the state is and the cell and
// moment it rose at.
func (sn *StateNamer) Name(culture int, cell int32, moment int) string {
	lg := sn.langs[0]
	if culture >= 1 && culture <= len(sn.langs) {
		lg = sn.langs[culture-1]
	}
	r := sn.names.of(uint64(70+moment), cell)
	return sn.names.unique(r, lg.country, lg)
}
