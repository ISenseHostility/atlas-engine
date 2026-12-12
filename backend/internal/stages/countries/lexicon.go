package countries

import (
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/world"
)

// A language has words as well as sounds: a root for each of a few dozen
// plain ideas, a colour, a size, water, a mountain, a ford. The names of the
// geography and of about half the towns are two such roots put together, so
// a name means something ("black water") and the names of one language share
// their parts. Languages of one family come from one proto-language through
// sound shifts, so their words for the same thing stay alike.

// The ideas a language has a root for: what a place is like, and what it is.
var (
	descriptorIdeas = []string{"black", "white", "red", "green", "blue", "golden", "grey", "silver", "great", "little",
		"old", "new", "high", "deep", "long", "cold", "warm", "dry", "bitter", "stone", "iron", "storm", "still", "far",
		"holy", "broken", "twin", "misty", "wild", "bright"}
	nounIdeas = []string{"water", "sea", "lake", "river", "mountain", "hill", "land", "sand", "island", "ford", "bridge",
		"town", "fort", "haven", "field", "wood", "rock", "mouth", "spring", "pass", "falls", "fire", "home", "market",
		"gate", "crown", "moon"}
)

// A root is one syllable: what it starts with, its vowel and what it ends on.
type root [3]string

func (rt root) String() string { return rt[0] + rt[1] + rt[2] }

// digraphs are two letters that stand for one sound.
var digraphs = map[string]bool{"th": true, "sh": true, "ch": true, "kh": true, "zh": true, "ng": true}

// sounds counts the consonant sounds in a run of consonants.
func sounds(s string) int {
	if digraphs[s] {
		return 1
	}
	return len(s)
}

// lexicon draws a root for every idea, no two alike. A descriptor ends on a
// consonant less often than a noun, so the two run together easily.
func (lg language) lexicon(r *rand.Rand) map[string]root {
	words := make(map[string]root, len(descriptorIdeas)+len(nounIdeas))
	used := map[string]bool{}
	draw := func(coda float64) root {
		var rt root
		for try := 0; try < 60; try++ {
			rt = root{pick(r, lg.onsets), pick(r, lg.vowels[:3]), ""}
			if r.Float64() < 0.15 {
				rt[1] = pick(r, lg.vowels[3:])
			}
			if r.Float64() < coda {
				rt[2] = pick(r, lg.codas)
			}
			if !used[rt.String()] {
				break
			}
		}
		used[rt.String()] = true
		return rt
	}
	for _, idea := range descriptorIdeas {
		words[idea] = draw(0.4)
	}
	for _, idea := range nounIdeas {
		words[idea] = draw(0.6)
	}
	return words
}

// A sound shift turns one sound into another wherever it stands.
type shift struct {
	from, to string
	vowel    bool
}

var shifts = []shift{
	{"k", "g", false}, {"g", "k", false}, {"p", "b", false}, {"b", "p", false}, {"t", "d", false}, {"d", "t", false},
	{"p", "f", false}, {"b", "v", false}, {"t", "th", false}, {"d", "z", false}, {"s", "sh", false}, {"sh", "s", false},
	{"z", "s", false}, {"s", "z", false}, {"k", "kh", false}, {"h", "kh", false}, {"r", "l", false}, {"l", "r", false},
	{"v", "w", false}, {"w", "v", false}, {"f", "h", false}, {"y", "zh", false}, {"m", "n", false}, {"ch", "sh", false},
	{"th", "t", false}, {"zh", "z", false}, {"kh", "h", false}, {"n", "m", false},
	{"a", "e", true}, {"a", "o", true}, {"e", "i", true}, {"i", "e", true}, {"o", "u", true}, {"u", "o", true},
	{"e", "a", true}, {"ae", "e", true}, {"ai", "e", true}, {"ei", "i", true}, {"ou", "u", true}, {"au", "o", true},
	{"oa", "o", true}, {"ea", "e", true}, {"ie", "i", true},
}

// apply puts one sound through a shift. A cluster shifts with its first
// sound when that leaves a cluster of two letters.
func (s shift) apply(seg string, vowel bool) string {
	if vowel != s.vowel || seg == "" {
		return seg
	}
	if seg == s.from {
		return s.to
	}
	if !vowel && len(seg) == 2 && !digraphs[seg] && seg[:1] == s.from && len(s.to) == 1 && s.to != seg[1:] {
		return s.to + seg[1:]
	}
	return seg
}

func (s shift) pool(in []string, vowel bool) []string {
	out := make([]string, len(in))
	for i, seg := range in {
		out[i] = s.apply(seg, vowel)
	}
	return out
}

// derive is a daughter language: this one after n sound shifts, with one country ending and one place ending of its own.
// Its words are this language's words through the same shifts.
func (lg language) derive(r *rand.Rand, n int) language {
	out := language{
		onsets: append([]string(nil), lg.onsets...), vowels: append([]string(nil), lg.vowels...),
		codas:       append([]string(nil), lg.codas...),
		countryEnds: append([]string(nil), lg.countryEnds...), placeEnds: append([]string(nil), lg.placeEnds...),
		words: make(map[string]root, len(lg.words)),
	}
	for idea, rt := range lg.words {
		out.words[idea] = rt
	}
	// A shift that changes several words first; one that only changes the
	// sounds new names are made of when no such shift is left.
	order := r.Perm(len(shifts))
	for _, least := range []int{3, 0} {
		for _, k := range order {
			if n == 0 {
				break
			}
			s := shifts[k]
			changed := 0
			for _, rt := range out.words {
				if s.apply(rt[0], false) != rt[0] || s.apply(rt[1], true) != rt[1] || s.apply(rt[2], false) != rt[2] {
					changed++
				}
			}
			inPool := has(out.vowels, s.from)
			if !s.vowel {
				inPool = has(out.onsets, s.from) || has(out.codas, s.from)
			}
			if changed < least || (changed == 0 && !inPool) {
				continue
			}
			n--
			if s.vowel {
				out.vowels = s.pool(out.vowels, true)
			} else {
				out.onsets, out.codas = s.pool(out.onsets, false), s.pool(out.codas, false)
			}
			for idea, rt := range out.words {
				out.words[idea] = root{s.apply(rt[0], false), s.apply(rt[1], true), s.apply(rt[2], false)}
			}
		}
	}
	out.countryEnds[r.IntN(len(out.countryEnds))] = pick(r, countryEnds)
	out.placeEnds[r.IntN(len(out.placeEnds))] = pick(r, placeEnds)
	return out
}

func has(pool []string, seg string) bool {
	for _, s := range pool {
		if s == seg {
			return true
		}
	}
	return false
}

// compound is a descriptor and a noun run together into one word. Where a
// vowel would meet a vowel the first root drops its own; where three or more
// consonant sounds would pile up, the language's first vowel goes between.
func (lg language) compound(desc, noun string) string {
	a, b := lg.words[desc], lg.words[noun]
	first := a.String()
	switch {
	case a[2] == "" && b[0] == "":
		first = a[0]
		if first == "" {
			first = a[1] + "n"
		}
	case a[2] != "" && sounds(a[2])+sounds(b[0]) >= 3:
		first += lg.vowels[0]
	}
	return title(first + b.String())
}

// ended puts one of the language's place endings on a compound. Where a
// vowel would meet a vowel, the first sound of the language's first coda
// goes between, so the roots stay whole.
func (lg language) ended(word, end string) string {
	if isVowel(word[len(word)-1]) && isVowel(end[0]) {
		word += lg.codas[0][:1]
	}
	return word + end
}

// glossary is the language's words in a fixed order: the descriptors, then
// the nouns.
func (lg language) glossary() []world.Word {
	out := make([]world.Word, 0, len(lg.words))
	for _, idea := range descriptorIdeas {
		if rt, ok := lg.words[idea]; ok {
			out = append(out, world.Word{Root: rt.String(), Means: idea})
		}
	}
	for _, idea := range nounIdeas {
		if rt, ok := lg.words[idea]; ok {
			out = append(out, world.Word{Root: rt.String(), Means: idea})
		}
	}
	return out
}

// What a thing is called after: the nouns that say what it is and the
// descriptors that suit it best. A word listed twice is picked twice as often.
type wording struct{ nouns, descs []string }

var wordings = map[string]wording{
	world.PlaceOcean:  {[]string{"sea", "water"}, []string{"great", "deep", "far", "storm", "still", "blue", "grey", "wild"}},
	world.PlaceSea:    {[]string{"sea", "water"}, []string{"black", "white", "red", "green", "blue", "grey", "storm", "still", "deep", "bitter", "misty", "silver"}},
	world.PlaceLake:   {[]string{"lake", "water"}, []string{"still", "deep", "long", "blue", "green", "silver", "holy", "bright", "misty", "little"}},
	world.PlaceRiver:  {[]string{"river", "water"}, []string{"long", "great", "black", "white", "red", "golden", "wild", "old", "green", "bright"}},
	world.PlaceRange:  {[]string{"mountain", "rock", "crown"}, []string{"high", "white", "grey", "great", "iron", "stone", "broken", "storm", "far", "misty"}},
	world.PlaceDesert: {[]string{"sand", "land"}, []string{"dry", "dry", "red", "golden", "white", "great", "far", "bitter", "broken"}},
	world.PlaceIsland: {[]string{"island", "rock", "land"}, []string{"green", "far", "little", "long", "twin", "storm", "misty", "holy", "new", "bright"}},

	world.SightPeak:      {[]string{"mountain", "crown"}, []string{"high", "white", "great", "grey", "storm", "old", "holy"}},
	world.SightVolcano:   {[]string{"fire", "mountain"}, []string{"red", "black", "great", "old", "broken", "wild"}},
	world.SightTrench:    {[]string{"water", "gate"}, []string{"deep", "deep", "black", "far", "still"}},
	world.SightWaterfall: {[]string{"falls", "water"}, []string{"great", "white", "high", "misty", "wild", "bright", "twin"}},
	world.SightCanyon:    {[]string{"gate", "rock"}, []string{"deep", "red", "broken", "long", "dry", "great"}},
	world.SightStrait:    {[]string{"gate", "mouth"}, []string{"storm", "long", "little", "cold", "far", "grey"}},
	world.SightPass:      {[]string{"pass", "gate"}, []string{"high", "cold", "storm", "old", "iron", "stone"}},
	world.SightDelta:     {[]string{"mouth", "field"}, []string{"great", "green", "golden", "long", "twin"}},

	"town":    {[]string{"town", "town", "home", "field", "market", "wood", "spring", "gate"}, []string{"new", "old", "little", "great", "white", "red", "green", "golden", "holy", "stone", "long", "bright"}},
	"hill":    {[]string{"mountain", "crown", "hill"}, []string{"high", "white", "great", "grey", "storm", "old", "stone"}},
	"deposit": {[]string{"rock", "hill", "field"}, []string{"old", "deep", "red", "grey", "broken", "far"}},
}

// ground is what is known of a place when it is named.
type ground struct {
	lat    float64 // degrees
	height float64 // m above the sea
	river  bool    // a big river runs through it
	coast  bool    // it stands on the sea
	salt   bool
	what   string // of a deposit: "ore", "coal" or "salt"
}

// wordsFor is the wording of a kind of thing at a site: the kind's own, and
// what the site adds.
func wordsFor(kind string, at ground) wording {
	base, ok := wordings[kind]
	if !ok {
		base = wordings["town"]
	}
	// Any descriptor may turn up, the fitting ones four times as often: the
	// more names a language can make, the less often two things draw the same.
	w := wording{nouns: append([]string(nil), base.nouns...), descs: append([]string(nil), descriptorIdeas...)}
	for k := 0; k < 3; k++ {
		w.descs = append(w.descs, base.descs...)
	}
	lat := math.Abs(at.lat)
	switch {
	case lat >= 55:
		w.descs = append(w.descs, "cold", "cold", "cold", "cold", "white", "white")
	case lat <= 20:
		w.descs = append(w.descs, "warm", "warm", "warm", "green")
	}
	if at.height >= 3000 {
		w.descs = append(w.descs, "high", "high", "high", "white", "white")
	}
	if at.salt {
		w.descs = append(w.descs, "bitter", "bitter", "bitter", "white", "white")
	}
	switch at.what {
	case "ore":
		w.descs = append(w.descs, "iron", "iron", "iron", "iron", "golden", "golden", "silver", "silver")
	case "coal":
		w.descs = append(w.descs, "black", "black", "black", "black", "black", "black", "black", "black")
	case "salt":
		w.descs = append(w.descs, "bitter", "bitter", "bitter", "white", "white", "white", "white")
	}
	if kind == "town" {
		if at.river {
			w.nouns = append(w.nouns, "ford", "ford", "bridge")
		}
		if at.coast {
			w.nouns = append(w.nouns, "haven", "haven")
			if at.river {
				w.nouns = append(w.nouns, "mouth", "mouth")
			}
		}
		if at.height >= 1200 {
			w.nouns = append(w.nouns, "fort", "fort", "hill")
			w.descs = append(w.descs, "high", "high", "high", "high")
		}
	}
	return w
}

// meaningful draws a name that is new: with the given chance two of the
// language's words put together, else a word that is only a sound, from
// plain. It returns what the name means, "" for a mere sound. A language
// without words always draws from plain.
func (n *namer) meaningful(r *rand.Rand, lg language, chance float64, w wording, plain func(*rand.Rand) string) (name, meaning string) {
	means := map[string]string{}
	name = n.unique(r, func(r *rand.Rand) string {
		if len(lg.words) == 0 || r.Float64() >= chance {
			return plain(r)
		}
		desc, noun := pick(r, w.descs), pick(r, w.nouns)
		word := lg.compound(desc, noun)
		if r.Float64() < 0.5 {
			word = lg.ended(word, pick(r, lg.placeEnds))
		}
		means[word] = desc + " " + noun
		return word
	}, lg)
	return name, means[name]
}

// How often a name is made of words rather than of sounds alone.
const (
	placeMeans = 0.7
	townMeans  = 0.45
)

// ---- families -----------------------------------------------------------------

// culturesPerFamily is about how many cultures share a language family.
const culturesPerFamily = 3.0

// The first people to leave a family's homeland did so about this long ago,
// in years, and each later one this much after the one before.
const (
	firstSplitYears = 1000
	splitStepYears  = 600
)

// groupCultures gathers the cultures into families by how near their hearths
// lie: the two nearest groups join until about one family per three cultures
// is left. In a family the first culture (its hearth was picked first, on the
// best land) is the homeland; every other attaches to the nearest culture
// already attached, the nearest first, and that one is its parent. It fills
// in the family, the parent and the time of the split of every culture, and
// returns the families with their cultures in the order they attached.
func groupCultures(cultures []world.CultureInfo, km func(a, b int32) float64) []world.FamilyInfo {
	n := len(cultures)
	if n == 0 {
		return nil
	}
	want := max(1, int(math.Round(float64(n)/culturesPerFamily)))
	group := make([]int, n)
	for k := range group {
		group[k] = k
	}
	find := func(k int) int {
		for group[k] != k {
			group[k] = group[group[k]]
			k = group[k]
		}
		return k
	}
	type pair struct {
		a, b int
		d    float64
	}
	var pairs []pair
	for a := 0; a < n; a++ {
		for b := a + 1; b < n; b++ {
			pairs = append(pairs, pair{a, b, km(cultures[a].Hearth, cultures[b].Hearth)})
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].d < pairs[j].d })
	groups := n
	for _, p := range pairs {
		if groups <= want {
			break
		}
		if a, b := find(p.a), find(p.b); a != b {
			// The lower index stays the head: its hearth was picked first.
			group[max(a, b)] = min(a, b)
			groups--
		}
	}
	var families []world.FamilyInfo
	for head := 0; head < n; head++ {
		if find(head) != head {
			continue
		}
		fam := world.FamilyInfo{ID: len(families) + 1, Homeland: head + 1, Cultures: []int{head + 1}}
		var rest []int
		for k := head + 1; k < n; k++ {
			if find(k) == head {
				rest = append(rest, k)
			}
		}
		cultures[head].Family = fam.ID
		members := len(rest) + 1
		for len(rest) > 0 {
			best, parent, near := -1, 0, math.Inf(1)
			for i, k := range rest {
				for _, id := range fam.Cultures {
					if d := km(cultures[k].Hearth, cultures[id-1].Hearth); d < near {
						best, parent, near = i, id, d
					}
				}
			}
			k := rest[best]
			rest = append(rest[:best], rest[best+1:]...)
			cultures[k].Family, cultures[k].Parent = fam.ID, parent
			cultures[k].SplitYearsAgo = firstSplitYears + splitStepYears*(members-len(fam.Cultures))
			fam.Cultures = append(fam.Cultures, k+1)
		}
		families = append(families, fam)
	}
	return families
}

// ---- months ---------------------------------------------------------------------

// What a month may be called after, by the season it falls in: spring,
// summer, autumn, winter.
var monthWords = [4][]string{
	{"green", "new", "bright", "wild", "little", "misty"},
	{"warm", "golden", "long", "high", "dry", "great"},
	{"red", "storm", "old", "grey", "broken", "bitter"},
	{"cold", "white", "still", "deep", "far", "iron", "black", "silver"},
}

// MaxMonthNames is the most months a people has names for; a year of more
// months numbers the rest.
const MaxMonthNames = 24

// splitRoot takes a root as the glossary spells it apart again: the
// consonants it begins with, its vowels, and the consonants it ends on.
func splitRoot(s string) root {
	a := 0
	for a < len(s) && !isVowel(s[a]) {
		a++
	}
	b := a
	for b < len(s) && isVowel(s[b]) {
		b++
	}
	return root{s[:a], s[a:b], s[b:]}
}

// DialectWords are a language's words as a dialect of it says them: the
// glossary, in its order, after n sound shifts drawn from seed. A word the
// shifts leave alone comes back as it was.
func DialectWords(lang world.Language, seed uint64, n int) []world.Word {
	lg := language{onsets: lang.Onsets, vowels: lang.Vowels, codas: lang.Codas, countryEnds: lang.CountryEnds, placeEnds: lang.PlaceEnds, words: map[string]root{}}
	for _, w := range lang.Words {
		lg.words[w.Means] = splitRoot(w.Root)
	}
	if len(lg.words) == 0 || len(lg.countryEnds) == 0 || len(lg.placeEnds) == 0 {
		return append([]world.Word(nil), lang.Words...)
	}
	return lg.derive(rand.New(rand.NewPCG(seed, 0x6469616c)), n).glossary()
}

// MonthNames names the first months of a year of n in a language, each after
// what its season is like: "cold moon", "green moon". The year begins at the
// northern spring equinox; south says the people live south of the equator,
// where that is autumn. Where there is no moon to count by, a month is a
// gate of the year. seed tells the peoples apart, so two of them with the
// same words for things still pick different ones.
func MonthNames(lang world.Language, n int, south, moon bool, seed uint64) []world.MonthName {
	lg := language{onsets: lang.Onsets, vowels: lang.Vowels, codas: lang.Codas, words: map[string]root{}}
	for _, w := range lang.Words {
		lg.words[w.Means] = splitRoot(w.Root)
	}
	noun := "moon"
	if !moon {
		noun = "gate"
	}
	if _, ok := lg.words[noun]; !ok || len(lg.vowels) == 0 {
		return []world.MonthName{}
	}
	n = min(n, MaxMonthNames)
	r := rand.New(rand.NewPCG(seed, 0x6d6f6f6e))
	var order [4][]string
	for s := range order {
		order[s] = append([]string(nil), monthWords[s]...)
		r.Shuffle(len(order[s]), func(i, j int) { order[s][i], order[s][j] = order[s][j], order[s][i] })
	}
	rest := append([]string(nil), descriptorIdeas...)
	used := map[string]bool{}
	names := map[string]bool{}
	out := make([]world.MonthName, 0, n)
	for m := 0; m < n; m++ {
		season := int(4*(float64(m)+0.5)/float64(n)) % 4
		if south {
			season = (season + 2) % 4
		}
		desc := ""
		for _, list := range [][]string{order[season], rest} {
			for _, d := range list {
				if _, ok := lg.words[d]; ok && !used[d] && !names[lg.compound(d, noun)] {
					desc = d
					break
				}
			}
			if desc != "" {
				break
			}
		}
		if desc == "" {
			break
		}
		used[desc] = true
		name := lg.compound(desc, noun)
		names[name] = true
		out = append(out, world.MonthName{Name: name, Meaning: desc + " " + noun})
	}
	return out
}

// Speaker puts the words of one finished language together, for what is
// named after the map is drawn: the figures a people sees in its stars.
type Speaker struct{ lg language }

// NewSpeaker reads a language of a finished map.
func NewSpeaker(lang world.Language) *Speaker {
	lg := language{onsets: lang.Onsets, vowels: lang.Vowels, codas: lang.Codas, countryEnds: lang.CountryEnds, placeEnds: lang.PlaceEnds, words: map[string]root{}}
	for _, w := range lang.Words {
		lg.words[w.Means] = splitRoot(w.Root)
	}
	return &Speaker{lg}
}

// Compound is the language's word for a thing and what it is like, run
// together as its place names are: "black" and "gate". It reports false
// where the language has no word for one of the two.
func (s *Speaker) Compound(desc, noun string) (string, bool) {
	if _, ok := s.lg.words[desc]; !ok || len(s.lg.vowels) == 0 {
		return "", false
	}
	if _, ok := s.lg.words[noun]; !ok {
		return "", false
	}
	return s.lg.compound(desc, noun), true
}

// Descriptors and Nouns are the ideas every language has a word for.
func Descriptors() []string { return append([]string(nil), descriptorIdeas...) }
func Nouns() []string       { return append([]string(nil), nounIdeas...) }
