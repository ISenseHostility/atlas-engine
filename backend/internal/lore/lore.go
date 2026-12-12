// Package lore reads what a finished world's past meant: which event came
// of which, what each people learned and from whom, how each country is
// ruled, what its people believe, wear, eat and build, what it lives on,
// whom it is bound to, and who its great men and women were. Nothing here
// is a stage of the pipeline: the lore is read off the history, the
// faiths, the chronicle and the trade when it is first asked for, and the
// same world always has the same.
package lore

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"planet/internal/folk"
	"planet/internal/stages/countries"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// Input is what the lore is read from. The countries and the history are
// needed; what else is missing leaves its part of the lore thinner.
type Input struct {
	Seed      uint64
	Countries *world.Countries
	History   *world.History
	Faiths    *world.Faiths
	Chronicle *world.Chronicle
	Trade     *world.Trade
	Climate   *world.Climate
	Biomes    *world.Biomes
	// Bestiary is the beasts and plants of the world, and Peoples what race
	// each culture is; nil for a world of humans.
	Bestiary *wildlife.Bestiary
	Peoples  []folk.Folk
}

// Lore is everything told of a world beyond its map and its chronicle.
type Lore struct {
	// Moments are the events of the past, each with what it came of and
	// what came of it, the oldest first, and Sagas the chains of them that
	// read as one story.
	Moments []Moment `json:"moments"`
	Sagas   []Saga   `json:"sagas"`

	// Tech is what each people knows how to do, and how it came to.
	Tech *Tech `json:"tech"`
	// Governments is how each country is ruled, by country id - 1.
	Governments []Government `json:"governments"`
	// Religions is what each faith holds, by faith id - 1.
	Religions []Religion `json:"religions"`
	// Cultures is how each people lives, by culture id - 1.
	Cultures []Customs `json:"cultures"`
	// Economies is what each country lives by, by country id - 1, and
	// Markets the trade in each good across the world.
	Economies []Economy `json:"economies"`
	Markets   []Market  `json:"markets"`
	// Nature is the beasts and plants as living things among each other;
	// nil for a world whose bestiary is not known.
	Nature *wildlife.Nature `json:"nature"`
	// Kindreds is the races of the world's peoples, the humans first; none
	// in a world of humans alone.
	Kindreds []Kindred `json:"kindreds"`
	// Monsters is what is known of each kind of monster, the deadliest first.
	Monsters []MonsterLore `json:"monsters"`
	// Figures is the people the past is remembered by, by id - 1.
	Figures []Figure `json:"figures"`
	// Settlements is what each town is, by province.
	Settlements []Settlement `json:"settlements"`
	// Diplomacy is what the countries have signed, and what divides them.
	Diplomacy *Diplomacy `json:"diplomacy"`

	Stats Stats `json:"stats"`

	in Input
	an *annals
	gr *ground
	// by is the moments each state was part of, in order.
	by map[int][]int
	// ofCulture and ofCountry are the lie of each one's land, by id.
	ofCulture, ofCountry []profile
	// rel is how each pair of countries stands, the lower id first.
	rel    map[[2]int]*world.Relation
	namer  *countries.StateNamer
	tongue []countries.Tongue // by culture id - 1
	spoken []bool
}

// Stats counts what the lore holds.
type Stats struct {
	Moments int `json:"moments"`
	// Linked is how many moments came of an earlier one.
	Linked int `json:"linked"`
	Sagas  int `json:"sagas"`
}

// Chapter is one part of the lore as a book has it: a heading, a line on
// what it is, and its entries.
type Chapter struct {
	Key     string  `json:"key"`
	Title   string  `json:"title"`
	Intro   string  `json:"intro"`
	Entries []Entry `json:"entries"`
}

// Entry is one thing a chapter tells of.
type Entry struct {
	Title string `json:"title"`
	// Sub is a line under the title: what the thing is, and when.
	Sub   string      `json:"sub,omitempty"`
	Facts [][2]string `json:"facts,omitempty"`
	Lines []string    `json:"lines,omitempty"`
	// Country is the country it belongs to, 0 for none, and Lon and Lat
	// where it lies, when it lies somewhere.
	Country int      `json:"country,omitempty"`
	Lon     *float64 `json:"lon,omitempty"` // degrees
	Lat     *float64 `json:"lat,omitempty"`
}

// Section is what one chapter says of one country.
type Section struct {
	Key   string      `json:"key"`
	Title string      `json:"title"`
	Facts [][2]string `json:"facts,omitempty"`
	Lines []string    `json:"lines,omitempty"`
}

// Build reads the lore of a world; nil without its countries or its history.
func Build(in Input) *Lore {
	if in.Countries == nil || in.History == nil || len(in.History.Eras) == 0 {
		return nil
	}
	l := &Lore{in: in}
	l.namer = countries.NewStateNamer(in.Countries, in.Seed^0x6c6f7265)
	for _, lang := range in.Countries.Languages {
		t, ok := countries.TongueOf(lang)
		l.tongue = append(l.tongue, t)
		l.spoken = append(l.spoken, ok)
	}
	l.an = newAnnals(in.History)
	l.gr = newGround(in.History, in.Countries)
	l.profiles()
	if in.Bestiary != nil {
		l.Nature = wildlife.Study(in.Bestiary, in.Seed, in.History)
	}
	l.tellSagas()
	l.tellTech()
	l.tellGovernments()
	l.tellReligions()
	l.tellCustoms()
	l.tellEconomies()
	l.tellDiplomacy()
	l.tellSettlements()
	l.tellFigures()
	l.tellMonsters()
	l.tellKindreds()
	l.Stats.Moments, l.Stats.Sagas = len(l.Moments), len(l.Sagas)
	return l
}

// Chapters is the whole lore, a chapter a subject.
func (l *Lore) Chapters() []Chapter {
	if l == nil {
		return nil
	}
	var out []Chapter
	for _, c := range []Chapter{l.sagaChapter(), l.figuresChapter(), l.governChapter(), l.pactsChapter(), l.mythChapter(), l.kinChapter(), l.customsChapter(), l.economyChapter(), l.burgsChapter(), l.techChapter(), l.kindsChapter(), l.ecologyChapter(), l.monstersChapter()} {
		if len(c.Entries) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// Chapter is one chapter by its key; false when the lore has none such.
func (l *Lore) Chapter(key string) (Chapter, bool) {
	for _, c := range l.Chapters() {
		if c.Key == key {
			return c, true
		}
	}
	return Chapter{}, false
}

// Country is what the lore says of one country, a section a subject.
func (l *Lore) Country(id int) []Section {
	if l == nil || id < 1 || id > len(l.in.Countries.Table) {
		return nil
	}
	var out []Section
	for _, s := range []Section{l.governSection(id), l.pactsSection(id), l.mythSection(id), l.kinSection(id), l.customsSection(id), l.economySection(id), l.burgsSection(id), l.techSection(id), l.lifeSection(id), l.monstersSection(id), l.figuresSection(id), l.sagaSection(id)} {
		if len(s.Facts)+len(s.Lines) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// rand is a stream of the world's own for one thing: what it is and which.
func (l *Lore) rand(what string, id int) *rand.Rand {
	h := uint64(14695981039346656037)
	for i := 0; i < len(what); i++ {
		h = (h ^ uint64(what[i])) * 1099511628211
	}
	return rand.New(rand.NewPCG(l.in.Seed, h^uint64(id)*0x9e3779b97f4a7c15))
}

// polity is a state of the past by its id; nil for none.
func (l *Lore) polity(id int) *world.Polity {
	if id < 1 || id > len(l.in.History.Polities) {
		return nil
	}
	return &l.in.History.Polities[id-1]
}

// name is a state's name, "no state" for none.
func (l *Lore) name(id int) string {
	if p := l.polity(id); p != nil {
		return p.Name
	}
	return "no state"
}

// country is a country of today by its id; nil for none.
func (l *Lore) country(id int) *world.CountryInfo {
	if id < 1 || id > len(l.in.Countries.Table) {
		return nil
	}
	return &l.in.Countries.Table[id-1]
}

// CountryName is a country's name, "" for none.
func (l *Lore) CountryName(id int) string { return l.countryName(id) }

// countryName is a country's name, "" for none.
func (l *Lore) countryName(id int) string {
	if c := l.country(id); c != nil {
		return c.Name
	}
	return ""
}

// polityOf is the state of the past a country of today is, 0 for none.
func (l *Lore) polityOf(country int) int {
	for i := range l.in.History.Polities {
		if p := &l.in.History.Polities[i]; p.Country == country && country != 0 {
			return p.ID
		}
	}
	return 0
}

// cultureName is a culture's name, "" for none.
func (l *Lore) cultureName(id int) string {
	if id < 1 || id > len(l.in.Countries.Cultures) {
		return ""
	}
	return l.in.Countries.Cultures[id-1].Name
}

// at is a place for an entry.
func at(lon, lat float64) (*float64, *float64) { return &lon, &lat }

// listOf joins names as a sentence does: "a, b and c".
func listOf(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// span says how long a stretch of years is: "40 years", "1,200 years".
func span(years int) string {
	if years == 1 {
		return "a year"
	}
	return commas(years) + " years"
}

// ago says how long ago something was.
func ago(years int) string {
	if years <= 0 {
		return "in living memory"
	}
	return "some " + span(years) + " ago"
}

// commas writes a whole number with its thousands apart.
func commas(n int) string {
	s := fmt.Sprint(n)
	if n < 0 {
		return s
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// upper and lower set the case of a sentence's first letter.
func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// lowerStart puts a sentence in the middle of another: its first word goes
// in lower case when it is no name.
func lowerStart(s string) string {
	for _, w := range []string{"The ", "In ", "A ", "An ", "After ", "At ", "On ", "When ", "Its ", "It ", "That ", "Having ", "Before ", "Once "} {
		if strings.HasPrefix(s, w) {
			return strings.ToLower(s[:1]) + s[1:]
		}
	}
	return s
}

// pick draws one of some words.
func pick[T any](r *rand.Rand, of []T) T { return of[r.IntN(len(of))] }
