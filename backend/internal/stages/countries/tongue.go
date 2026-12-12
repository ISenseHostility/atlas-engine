package countries

import (
	"hash/fnv"
	"math/rand/v2"
	"strings"

	"planet/internal/world"
)

// A Tongue is one of a finished world's languages, for whoever names
// things in it after the map is drawn: the beasts and plants of a land are
// called what its people call them.
type Tongue struct {
	lg language
}

// TongueOf reads a language back from a finished map; ok is false for one
// without sounds to build a word from.
func TongueOf(lang world.Language) (t Tongue, ok bool) {
	if len(lang.Onsets) == 0 || len(lang.Vowels) < 4 || len(lang.Codas) == 0 {
		return t, false
	}
	t.lg = language{onsets: lang.Onsets, vowels: lang.Vowels, codas: lang.Codas, countryEnds: lang.CountryEnds, placeEnds: lang.PlaceEnds, words: map[string]root{}}
	for _, w := range lang.Words {
		t.lg.words[w.Means] = splitRoot(w.Root)
	}
	return t, true
}

// rootFor is the language's root for an idea: the glossary's where it has
// one, and else one made from the language's own sounds, the same each time
// it is asked for.
func (t Tongue) rootFor(idea string) root {
	if rt, ok := t.lg.words[idea]; ok {
		return rt
	}
	h := fnv.New64a()
	for _, part := range [][]string{t.lg.onsets, t.lg.vowels, t.lg.codas} {
		h.Write([]byte(strings.Join(part, ",")))
		h.Write([]byte{0})
	}
	h.Write([]byte(idea))
	r := rand.New(rand.NewPCG(h.Sum64(), 0x726f6f74))
	rt := root{pick(r, t.lg.onsets), pick(r, t.lg.vowels[:3]), ""}
	if r.Float64() < 0.55 {
		rt[2] = pick(r, t.lg.codas)
	}
	t.lg.words[idea] = rt
	return rt
}

// Call names a thing after what it is like and what it is, two ideas run
// together into one word as the names of the map are: "grey" and "horn".
// The name comes back in lower case, with what it says.
func (t Tongue) Call(desc, noun string) (name, meaning string) {
	t.rootFor(desc)
	t.rootFor(noun)
	return strings.ToLower(t.lg.compound(desc, noun)), desc + " " + noun
}

// Word is a word of the language that says nothing: so many syllables of
// its sounds, in lower case.
func (t Tongue) Word(r *rand.Rand, syllables int) string {
	return t.lg.word(r, syllables)
}

// Land names a stretch of country as a country of the language would be
// named.
func (t Tongue) Land(r *rand.Rand) string {
	if len(t.lg.countryEnds) == 0 {
		return title(t.lg.word(r, 2))
	}
	return t.lg.country(r)
}
