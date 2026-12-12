package lore_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"planet/internal/folk"
	"planet/internal/lore"
	"planet/internal/pipeline"
	"planet/internal/stages/stagetest"
	"planet/internal/wildlife"
	"planet/internal/world"
)

var (
	once  sync.Once
	built *lore.Lore
	input lore.Input
)

// theLore is the lore of one small world, read once for all the tests.
func theLore(t *testing.T) (*lore.Lore, lore.Input) {
	t.Helper()
	once.Do(func() {
		p := stagetest.Small()
		p.Monsters, p.FantasyRaces = 1, 1
		input = inputOf(t, p)
		built = lore.Build(input)
	})
	if built == nil {
		t.Fatal("no lore")
	}
	return built, input
}

func inputOf(t *testing.T, p pipeline.Params) lore.Input {
	out := stagetest.Run(t, p, "trade")
	in := lore.Input{Seed: p.MasterSeed(),
		Countries: out["countries"].(*world.Countries), History: out["history"].(*world.History),
		Faiths: out["faiths"].(*world.Faiths), Chronicle: out["chronicle"].(*world.Chronicle), Trade: out["trade"].(*world.Trade),
		Climate: out["climate"].(*world.Climate), Biomes: out["biomes"].(*world.Biomes)}
	in.Bestiary = wildlife.Build(wildlife.Input{Seed: in.Seed, Biomes: in.Biomes, Erosion: out["erosion"].(*world.Erosion), Climate: in.Climate,
		Countries: in.Countries, History: in.History, Monsters: true})
	in.Peoples = folk.Assign(folk.Input{Seed: in.Seed, Countries: in.Countries, Habitat: in.Bestiary.Habitat})
	return in
}

// Every cause lies before its effect, every effect is listed with its
// cause, and most of what states did came of something.
func TestMomentsComeOfEarlierOnes(t *testing.T) {
	l, in := theLore(t)
	if len(l.Moments) < 50 {
		t.Fatalf("%d moments in %d eras", len(l.Moments), len(in.History.Eras))
	}
	acts, caused := 0, 0
	for i, m := range l.Moments {
		if m.ID != i {
			t.Fatalf("moment %d has id %d", i, m.ID)
		}
		if i > 0 && l.Moments[i-1].Era > m.Era {
			t.Fatalf("moment %d is out of order", i)
		}
		if m.Kind == world.EventWar || m.Kind == world.EventConquest || m.Kind == world.EventSplit || m.Kind == world.EventCollapse {
			acts++
			if len(m.Causes) > 0 {
				caused++
			}
		}
		for _, c := range m.Causes {
			if c.Why == "" {
				t.Errorf("moment %d has a cause without a reason", i)
			}
			if c.Moment < 0 {
				continue
			}
			o := l.Moments[c.Moment]
			if c.Moment >= i || o.Era > m.Era {
				t.Errorf("moment %d (era %d) came of moment %d (era %d)", i, m.Era, c.Moment, o.Era)
			}
			found := false
			for _, e := range o.Effects {
				found = found || e == i
			}
			if !found {
				t.Errorf("moment %d does not list %d among its effects", c.Moment, i)
			}
		}
	}
	if acts == 0 || caused*2 < acts {
		t.Errorf("%d of %d wars, conquests, partings and collapses have a cause", caused, acts)
	}
	t.Logf("%d moments, %d linked; %d of %d acts of state have a cause", len(l.Moments), l.Stats.Linked, caused, acts)
}

// A saga is a line of moments, each a cause of the next, and is told.
func TestSagasFollowTheirCauses(t *testing.T) {
	l, _ := theLore(t)
	if len(l.Sagas) < 3 {
		t.Fatalf("%d sagas", len(l.Sagas))
	}
	for _, s := range l.Sagas {
		if len(s.Moments) < 3 || s.Title == "" || s.Text == "" {
			t.Errorf("saga %d: %d moments, title %q", s.ID, len(s.Moments), s.Title)
		}
		for k := 1; k < len(s.Moments); k++ {
			linked := false
			for _, c := range l.Moments[s.Moments[k]].Causes {
				linked = linked || c.Moment == s.Moments[k-1]
			}
			if !linked {
				t.Errorf("saga %q: moment %d did not come of the one before", s.Title, s.Moments[k])
			}
		}
	}
	t.Logf("%d sagas; the first: %s: %s %s", len(l.Sagas), l.Sagas[0].Title, l.Sagas[0].Text, l.Sagas[0].Legacy)
}

// The same world has the same lore.
func TestTheLoreIsTheSameEachTime(t *testing.T) {
	l, in := theLore(t)
	again := lore.Build(in)
	a, b := l.Chapters(), again.Chapters()
	if len(a) != len(b) {
		t.Fatalf("%d chapters, then %d", len(a), len(b))
	}
	for i := range a {
		if len(a[i].Entries) != len(b[i].Entries) {
			t.Fatalf("chapter %s: %d entries, then %d", a[i].Key, len(a[i].Entries), len(b[i].Entries))
		}
		for k := range a[i].Entries {
			x, y := a[i].Entries[k], b[i].Entries[k]
			if x.Title != y.Title || len(x.Lines) != len(y.Lines) {
				t.Fatalf("chapter %s entry %d: %q, then %q", a[i].Key, k, x.Title, y.Title)
			}
			for n := range x.Lines {
				if x.Lines[n] != y.Lines[n] {
					t.Fatalf("chapter %s entry %q differs: %q / %q", a[i].Key, x.Title, x.Lines[n], y.Lines[n])
				}
			}
		}
	}
}

// Every chapter has entries and every country its sections.
func TestChaptersAndCountries(t *testing.T) {
	l, in := theLore(t)
	for _, c := range l.Chapters() {
		if c.Key == "" || c.Title == "" || c.Intro == "" || len(c.Entries) == 0 {
			t.Errorf("chapter %q (%q): %d entries", c.Key, c.Title, len(c.Entries))
		}
		if got, ok := l.Chapter(c.Key); !ok || got.Title != c.Title {
			t.Errorf("chapter %q is not found by its key", c.Key)
		}
		for _, e := range c.Entries {
			if e.Title == "" || len(e.Lines)+len(e.Facts) == 0 {
				t.Errorf("chapter %s: entry %q says nothing", c.Key, e.Title)
			}
		}
	}
	bare := 0
	for id := 1; id <= len(in.Countries.Table); id++ {
		if len(l.Country(id)) == 0 {
			bare++
		}
	}
	if bare*2 > len(in.Countries.Table) {
		t.Errorf("%d of %d countries have no lore", bare, len(in.Countries.Table))
	}
	if l.Country(0) != nil || l.Country(len(in.Countries.Table)+1) != nil {
		t.Error("a country that is none has lore")
	}
}

// The arts are made somewhere first and travel from there: no step is
// held before it was made, the countries do not all know the same, and
// what a country knows it came by somehow.
func TestTheArtsSpreadUnevenly(t *testing.T) {
	l, in := theLore(t)
	tech := l.Tech
	if tech == nil || len(tech.Fields) != 6 {
		t.Fatal("no arts")
	}
	if len(tech.Advances) < 8 || len(tech.Spreads) < 20 {
		t.Fatalf("%d first steps, %d passed on", len(tech.Advances), len(tech.Spreads))
	}
	first := map[string]int{} // when each step of each art was first made
	level := map[string]int{}
	for _, a := range tech.Advances {
		if a.Level != level[a.Field]+1 {
			t.Errorf("%s: step %d made after step %d", a.Field, a.Level, level[a.Field])
		}
		level[a.Field] = a.Level
		first[a.Field+"/"+a.Name] = a.YearsAgo
		if a.By == "" || a.Why == "" || a.State == "" || a.Name == "" {
			t.Errorf("a first step is not whole: %+v", a)
		}
	}
	for _, s := range tech.Spreads {
		f := tech.Fields[0]
		for _, o := range tech.Fields {
			if o.Key == s.Field {
				f = o
			}
		}
		if made, ok := first[s.Field+"/"+f.Steps[s.Level]]; ok && s.YearsAgo > made {
			t.Errorf("%s step %d passed on %d years ago, and was first made %d years ago", s.Field, s.Level, s.YearsAgo, made)
		}
		if s.From == s.To || s.How == "" {
			t.Errorf("a step passed oddly: %+v", s)
		}
	}
	// The countries of today differ, and each has its arts told.
	sums := map[int]int{}
	told := 0
	for _, c := range tech.Countries {
		if c.Levels == nil {
			continue
		}
		told++
		sum := 0
		for f, lv := range c.Levels {
			sum += lv
			if lv < 0 || lv >= len(tech.Fields[f].Steps) || c.Names[f] != tech.Fields[f].Steps[lv] || c.Via[f] == "" {
				t.Errorf("country %d, %s: level %d, %q, %q", c.Country, tech.Fields[f].Key, lv, c.Names[f], c.Via[f])
			}
		}
		sums[sum]++
		if c.Text == "" {
			t.Errorf("country %d has no word on its arts", c.Country)
		}
	}
	if told*2 < len(in.Countries.Table) || len(sums) < 3 {
		t.Errorf("%d of %d countries have their arts told, at %d different levels", told, len(in.Countries.Table), len(sums))
	}
	ways := map[string]int{}
	for _, s := range tech.Spreads {
		ways[s.How]++
	}
	if ways["border"] == 0 || len(ways) < 3 {
		t.Errorf("the arts travelled only so: %v", ways)
	}
	t.Logf("%d first steps, %d passed on (%v), %d lost; levels reached %v", len(tech.Advances), len(tech.Spreads), ways, len(tech.Lost), level)
	c, _ := l.Chapter("technology")
	t.Logf("%s\n%s\n%v\n%s", c.Entries[1].Title, c.Entries[1].Lines[0], c.Entries[len(c.Entries)-1].Facts, c.Entries[len(c.Entries)-1].Lines[0])
}

// A history of five centuries does not begin with the hoe: the steps it
// has no room for were made before it, and it makes one or two of its own.
func TestAShortHistoryStartsLate(t *testing.T) {
	p := stagetest.Small()
	p.HistoryCenturies = 5
	l := lore.Build(inputOf(t, p))
	if l == nil || l.Tech == nil {
		t.Fatal("no lore")
	}
	for _, a := range l.Tech.Advances {
		if a.Level < 3 {
			t.Errorf("%s was first made %d years ago, in a history of 500", a.Name, a.YearsAgo)
		}
	}
	per := map[string]int{}
	for _, a := range l.Tech.Advances {
		per[a.Field]++
	}
	for field, n := range per {
		if n > 2 {
			t.Errorf("%d steps of %s in five centuries", n, field)
		}
	}
	for _, c := range l.Tech.Countries {
		for f, lv := range c.Levels {
			if lv < 3 {
				t.Errorf("country %d stands at step %d of %s", c.Country, lv, l.Tech.Fields[f].Key)
			}
		}
	}
}

// Every country whose rulers are told has a government read off them: a
// kind, its houses in order, factions with a holder among them, and a word
// on how firmly it stands.
func TestGovernmentsAreReadOffTheRulers(t *testing.T) {
	l, in := theLore(t)
	kinds := map[string]int{}
	told, disputes, stab := 0, 0, map[string]int{}
	for _, g := range l.Governments {
		if g.Kind == "" {
			continue
		}
		told++
		kinds[g.Kind]++
		stab[g.Stability]++
		disputes += len(g.Disputes)
		if g.Form == "" || g.Ruler == "" || g.Succession == "" || g.Text == "" || g.Stability == "" {
			t.Errorf("country %d: the government is not whole: %+v", g.Country, g)
		}
		for k, d := range g.Dynasties {
			if d.Rulers < 1 || d.FromYearsAgo < d.ToYearsAgo || d.House == "" {
				t.Errorf("country %d: dynasty %+v", g.Country, d)
			}
			if k > 0 && g.Dynasties[k-1].FromYearsAgo < d.FromYearsAgo {
				t.Errorf("country %d: its houses are out of order", g.Country)
			}
			if k < len(g.Dynasties)-1 && d.End == "" && !g.Chosen {
				t.Errorf("country %d: the %s ended without a word on how", g.Country, d.House)
			}
		}
		ruling := 0
		for _, f := range g.Factions {
			if f.Name == "" || f.Wants == "" || f.Leader == "" || f.Strength <= 0 || f.Strength > 1 {
				t.Errorf("country %d: faction %+v", g.Country, f)
			}
			if f.Ruling {
				ruling++
			}
		}
		if len(g.Factions) < 2 || len(g.Factions) > 4 || ruling != 1 || g.Struggle == "" {
			t.Errorf("country %d: %d factions, %d of them ruling, struggle %q", g.Country, len(g.Factions), ruling, g.Struggle)
		}
	}
	if told*2 < len(in.Countries.Table) || len(kinds) < 3 || disputes == 0 || len(stab) < 2 {
		t.Errorf("%d of %d governments told, kinds %v, %d disputed successions, stability %v", told, len(in.Countries.Table), kinds, disputes, stab)
	}
	t.Logf("kinds %v, stability %v, %d disputed successions", kinds, stab, disputes)
	c, _ := l.Chapter("politics")
	for _, e := range c.Entries[:2] {
		t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
	}
}

// Every faith has gods, a tale of the beginning, a founder, a book, rites
// and a prophecy; one that parted from another keeps its gods; and what
// happened to the faiths is read off the map.
func TestFaithsHaveWhatAFaithHas(t *testing.T) {
	l, in := theLore(t)
	if len(l.Religions) != len(in.Faiths.Faiths) || len(l.Religions) == 0 {
		t.Fatalf("%d religions for %d faiths", len(l.Religions), len(in.Faiths.Faiths))
	}
	kinds, events := map[string]int{}, map[string]int{}
	creations := map[string]bool{}
	for i, r := range l.Religions {
		f := in.Faiths.Faiths[i]
		kinds[r.Kind]++
		creations[r.Creation] = true
		if r.Kind == "" || r.Creation == "" || len(r.Pantheon) == 0 || len(r.Figures) == 0 || len(r.Texts) == 0 || len(r.Rituals) < 2 || len(r.Prophecies) == 0 || len(r.Events) == 0 {
			t.Errorf("%s is not whole: %d gods, %d figures, %d books, %d rites, %d prophecies, %d events", r.Name, len(r.Pantheon), len(r.Figures), len(r.Texts), len(r.Rituals), len(r.Prophecies), len(r.Events))
		}
		for _, d := range r.Pantheon {
			if d.Name == "" || d.Meaning == "" || d.Domain == "" {
				t.Errorf("%s: a god is not whole: %+v", r.Name, d)
			}
		}
		if f.Parent != 0 && f.Parent != f.ID {
			parent := l.Religions[f.Parent-1]
			names := map[string]bool{}
			for _, d := range parent.Pantheon {
				names[d.Name] = true
			}
			for _, d := range r.Pantheon {
				if !names[d.Name] {
					t.Errorf("%s parted from %s and honours %s, whom the old faith does not know", r.Name, parent.Name, d.Name)
				}
			}
			if len(r.Texts) <= len(parent.Texts) {
				t.Errorf("%s has no book of its own", r.Name)
			}
		}
		for k, e := range r.Events {
			events[e.Kind]++
			if k > 0 && r.Events[k-1].YearsAgo < e.YearsAgo {
				t.Errorf("%s: its past is out of order", r.Name)
			}
		}
		if r.PeakProvinces < f.Provinces {
			t.Errorf("%s holds %d provinces and never held more than %d", r.Name, f.Provinces, r.PeakProvinces)
		}
	}
	if len(kinds) < 2 || len(creations) < 3 || events["founded"] == 0 || events["mission"]+events["conquest"] == 0 {
		t.Errorf("kinds %v, %d tales of the beginning, events %v", kinds, len(creations), events)
	}
	t.Logf("kinds %v, events %v", kinds, events)
	c, _ := l.Chapter("religion")
	e := c.Entries[0]
	t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
	for id := 1; id <= len(in.Countries.Table); id++ {
		for _, s := range l.Country(id) {
			if s.Key == "religion" {
				t.Logf("%v\n%s", s.Facts, strings.Join(s.Lines, "\n"))
				return
			}
		}
	}
	t.Error("no country has a word on what it believes")
}

// Every people has a way of life, whole, and peoples of different lands
// do not live alike.
func TestPeoplesLiveByTheirLand(t *testing.T) {
	l, in := theLore(t)
	if len(l.Cultures) != len(in.Countries.Cultures) || len(l.Cultures) == 0 {
		t.Fatalf("%d ways of life for %d cultures", len(l.Cultures), len(in.Countries.Cultures))
	}
	dress, houses, burial, drink := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	feasts := 0
	for _, c := range l.Cultures {
		if c.Name == "" || c.Land == "" || c.Dress == "" || c.Building == "" || c.Food == "" || c.Drink == "" || c.Hierarchy == "" || c.Burial == "" || len(c.Arts) < 2 || len(c.Customs) == 0 || len(c.Festivals) == 0 {
			t.Errorf("the %s are not whole: %+v", c.Name, c)
		}
		for _, f := range c.Festivals {
			feasts++
			if f.Name == "" || f.Meaning == "" || f.Text == "" {
				t.Errorf("the %s keep a feast that is not whole: %+v", c.Name, f)
			}
		}
		dress[c.Dress], houses[c.Building], burial[c.Burial], drink[c.Drink] = true, true, true, true
	}
	if len(l.Cultures) >= 6 && (len(dress) < 3 || len(houses) < 3 || len(burial) < 3 || len(drink) < 2) {
		t.Errorf("the peoples live too much alike: %d dresses, %d houses, %d burials, %d drinks among %d", len(dress), len(houses), len(burial), len(drink), len(l.Cultures))
	}
	t.Logf("%d cultures: %d dresses, %d houses, %d burials, %d drinks, %d feasts", len(l.Cultures), len(dress), len(houses), len(burial), len(drink), feasts)
	c, _ := l.Chapter("cultures")
	for _, e := range c.Entries[:min(3, len(c.Entries))] {
		t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
	}
	for id := 1; id <= len(in.Countries.Table); id++ {
		for _, s := range l.Country(id) {
			if s.Key == "cultures" {
				return
			}
		}
	}
	t.Error("no country has a word on how its people live")
}

// Every country has an economy that adds up, the countries do not all
// live by the same thing, and what one depends on another for is what
// the trade between them carries.
func TestCountriesLiveByWhatTheyHave(t *testing.T) {
	l, in := theLore(t)
	if len(l.Economies) != len(in.Countries.Table) {
		t.Fatalf("%d economies for %d countries", len(l.Economies), len(in.Countries.Table))
	}
	kinds, fare, trend := map[string]int{}, map[string]int{}, map[string]int{}
	deps, risky, short := 0, 0, 0
	for i, e := range l.Economies {
		c := in.Countries.Table[i]
		kinds[e.Kind]++
		trend[e.Trend]++
		fare[e.Prosperity]++
		sum := 0
		for _, s := range e.Sectors {
			sum += s.Pct
		}
		if sum < 90 || sum > 104 || e.Labour == "" || len(e.Makes) == 0 || e.Prosperity == "" || e.Trend == "" || e.Text == "" {
			t.Errorf("%s: its economy is not whole (sectors sum to %d): %+v", c.Name, sum, e)
		}
		if c.Landlocked {
			for _, s := range e.Sectors {
				if s.Key == "fishing" {
					t.Errorf("%s has no coast and lives by the sea", c.Name)
				}
			}
		}
		short += len(e.Shortages)
		for _, d := range e.Dependencies {
			deps++
			if d.Risk != "" {
				risky++
			}
			found := false
			for _, f := range in.Trade.Flows {
				found = found || (f.Good == d.Good && f.From == d.On && f.To == c.ID)
			}
			if !found || d.Pct < 50 || d.Pct > 100 {
				t.Errorf("%s depends on %d for %s (%d%%), and nothing says so", c.Name, d.On, d.Good, d.Pct)
			}
		}
	}
	if len(kinds) < 3 || len(fare) < 3 || deps == 0 || len(l.Markets) == 0 {
		t.Errorf("kinds %v, prosperity %v, %d dependencies, %d markets", kinds, fare, deps, len(l.Markets))
	}
	for _, m := range l.Markets {
		sum := 0
		for _, s := range m.Sellers {
			sum += s.Pct
		}
		if sum < 90 || sum > 110 || m.Text == "" {
			t.Errorf("the %s market: sellers hold %d%%: %+v", m.Name, sum, m)
		}
	}
	t.Logf("trend %v", trend)
	t.Logf("kinds %v, prosperity %v, %d dependencies (%d on a rival), %d shortages, %d markets", kinds, fare, deps, risky, short, len(l.Markets))
	c, _ := l.Chapter("economy")
	for _, k := range []int{0, 3, len(l.Markets), len(l.Markets) + 5, len(c.Entries) - 1} {
		if k < len(c.Entries) {
			e := c.Entries[k]
			t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
		}
	}
}

// Treaties are between countries that can have signed them: no alliance
// between rivals, no vassal larger than its overlord or under two, no
// treaty older than either party, and a truce only where there was a war.
func TestTreatiesFollowTheRelations(t *testing.T) {
	l, in := theLore(t)
	d := l.Diplomacy
	if d == nil || len(d.Treaties) == 0 {
		t.Fatal("nothing has been signed")
	}
	kind := func(a, b int) string {
		for _, r := range in.Chronicle.Diplomacy.Relations {
			if (r.A == a && r.B == b) || (r.A == b && r.B == a) {
				return r.Kind
			}
		}
		return ""
	}
	kinds, strained, names := map[string]int{}, 0, map[string]bool{}
	overlord := map[int]int{}
	for i, tr := range d.Treaties {
		kinds[tr.Kind]++
		if tr.ID != i+1 || tr.Name == "" || tr.Terms == "" || tr.A == tr.B || tr.YearsAgo < 1 || names[tr.Name] {
			t.Errorf("a treaty is not whole, or its name is taken: %+v", tr)
		}
		names[tr.Name] = true
		if tr.Strain != "" {
			strained++
		}
		for _, c := range []int{tr.A, tr.B} {
			if f := in.Chronicle.Lineage[c-1].FoundedYearsAgo; tr.YearsAgo > f && f > 0 {
				t.Errorf("%s was signed %d years ago by a country founded %d years ago", tr.Name, tr.YearsAgo, f)
			}
			if !slices.Contains(d.Countries[c-1].Treaties, tr.ID) {
				t.Errorf("%s is not among the treaties of country %d", tr.Name, c)
			}
		}
		rel := kind(tr.A, tr.B)
		switch tr.Kind {
		case lore.TreatyAlliance:
			if rel != world.RelationAlly {
				t.Errorf("%s is an alliance between countries that are %q", tr.Name, rel)
			}
		case lore.TreatyDefence:
			if rel != world.RelationFriend || tr.Against == 0 || kind(tr.A, tr.Against) != world.RelationRival || kind(tr.B, tr.Against) != world.RelationRival {
				t.Errorf("%s is a pact against no common rival: %+v", tr.Name, tr)
			}
		case lore.TreatyTrade:
			if rel == world.RelationRival || rel == world.RelationTense {
				t.Errorf("%s is a trade agreement between countries that are %s", tr.Name, rel)
			}
		case lore.TreatyVassal:
			if in.Countries.Table[tr.B-1].Population > in.Countries.Table[tr.A-1].Population || overlord[tr.B] != 0 || d.Countries[tr.B-1].Overlord != tr.A {
				t.Errorf("%s: a vassal larger than its overlord, or under two", tr.Name)
			}
			overlord[tr.B] = tr.A
		case lore.TreatyTruce:
			if rel != world.RelationRival {
				t.Errorf("%s is a truce between countries that are %s", tr.Name, rel)
			}
		}
	}
	for _, rv := range d.Rivalries {
		if len(rv.Causes) == 0 || rv.Text == "" {
			t.Errorf("a rivalry over nothing: %+v", rv)
		}
	}
	binds := map[string]int{}
	for _, lg := range d.Leagues {
		binds[lg.Binds]++
		if lg.Text == "" || len(lg.Members) < 2 {
			t.Errorf("a league that is not whole: %+v", lg)
		}
	}
	posture := map[string]int{}
	for _, st := range d.Countries {
		posture[st.Posture]++
	}
	if kinds[lore.TreatyAlliance]+kinds[lore.TreatyDefence] == 0 || kinds[lore.TreatyTrade] == 0 || len(d.Rivalries) == 0 {
		t.Errorf("treaties %v, %d rivalries", kinds, len(d.Rivalries))
	}
	t.Logf("treaties %v (%d strained), %d rivalries, leagues %v, postures %v", kinds, strained, len(d.Rivalries), binds, posture)
	shown := map[string]bool{}
	for i := range d.Treaties {
		if tr := &d.Treaties[i]; !shown[tr.Kind] {
			shown[tr.Kind] = true
			t.Logf("%s (%s, %d and %d, %d years ago). %s %s | %s", tr.Name, tr.Kind, tr.A, tr.B, tr.YearsAgo, tr.Terms, tr.Strain, tr.Why)
		}
	}
	for k, rv := range d.Rivalries {
		if k < 3 {
			t.Log(rv.Text)
		}
	}
	for _, lg := range d.Leagues {
		t.Log(lg.Text)
	}
}

// Every living town is a place: it has a role, a style, quarters,
// defences, a founding and a growth; every capital is told as one; and the
// towns are not all alike.
func TestTownsArePlaces(t *testing.T) {
	l, in := theLore(t)
	h := in.History
	if len(l.Settlements) != len(h.Provinces) {
		t.Fatalf("%d settlements for %d provinces", len(l.Settlements), len(h.Provinces))
	}
	roles, sizes, styles := map[string]int{}, map[string]int{}, map[string]bool{}
	capitals := map[string]bool{}
	for _, c := range in.Countries.Table {
		capitals[c.CapitalName] = true
	}
	told := 0
	for k, s := range l.Settlements {
		if h.Eras[len(h.Eras)-1].Towns[k] <= 0 {
			continue
		}
		told++
		roles[s.Role]++
		sizes[s.Size]++
		styles[s.Style] = true
		if s.Role == "" || s.Size == "" || s.Style == "" || len(s.Districts) == 0 || s.Defences == "" || s.Founding == "" || s.Growth == "" {
			t.Errorf("%s is not whole: %+v", s.Name, s)
		}
		if capitals[s.Name] && s.Country != 0 && in.Countries.Table[s.Country-1].CapitalName == s.Name && s.Role != "capital" {
			t.Errorf("%s is a capital and is told as a %s", s.Name, s.Role)
		}
		if strings.Contains(s.Role, "port") && !strings.Contains(s.Founding, "landing") && !strings.Contains(s.Founding, "diggings") {
			t.Errorf("%s is a port that did not begin at a landing: %s", s.Name, s.Founding)
		}
	}
	if told == 0 || len(roles) < 4 || len(styles) < 4 {
		t.Errorf("%d towns, roles %v, %d styles", told, roles, len(styles))
	}
	t.Logf("%d towns, roles %v, sizes %v, %d styles", told, roles, sizes, len(styles))
	c, _ := l.Chapter("towns")
	for _, k := range []int{0, 7, len(c.Entries) / 2, len(c.Entries) - 1} {
		e := c.Entries[k]
		t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
	}
}

// The figures are whole, of every kind, born before they died, and tied
// to each other: a ruler's kin who is a figure too is the figure named.
func TestFiguresAreWhole(t *testing.T) {
	l, in := theLore(t)
	if len(l.Figures) == 0 {
		t.Fatal("no one is remembered")
	}
	kinds, ties, linked := map[string]int{}, 0, 0
	for i, f := range l.Figures {
		kinds[f.Kind]++
		if f.ID != i+1 || f.Name == "" || len(f.Nature) != 2 || f.Nature[0] == f.Nature[1] || f.Motive == "" || len(f.Deeds) == 0 || f.Legacy == "" {
			t.Errorf("a figure is not whole: %+v", f)
		}
		if f.BornYearsAgo <= f.DiedYearsAgo {
			t.Errorf("%s was born %d years ago and died %d years ago", f.Name, f.BornYearsAgo, f.DiedYearsAgo)
		}
		for _, k := range f.Family {
			ties++
			if k.Relation == "" || k.Name == "" {
				t.Errorf("%s has a tie that is not whole: %+v", f.Name, k)
			}
			if k.Figure != 0 {
				linked++
				if k.Figure < 1 || k.Figure > len(l.Figures) || !strings.Contains(k.Name, l.Figures[k.Figure-1].Name) {
					t.Errorf("%s is tied to %s, who is not figure %d", f.Name, k.Name, k.Figure)
				}
				if o := l.Figures[k.Figure-1]; strings.HasSuffix(k.Relation, "son of") || strings.HasSuffix(k.Relation, "daughter of") {
					if o.BornYearsAgo <= f.BornYearsAgo && o.Kind == lore.FigureRuler && f.Kind == lore.FigureRuler {
						t.Errorf("%s is the child of %s and no younger", f.Name, o.Name)
					}
				}
			}
		}
	}
	for _, kind := range []string{lore.FigureRuler, lore.FigureCommander, lore.FigureInventor, lore.FigureProphet} {
		if kinds[kind] == 0 {
			t.Errorf("no %s is remembered: %v", kind, kinds)
		}
	}
	// Everyone who rules a country today is among them.
	for _, c := range in.Countries.Table {
		found := false
		for _, f := range l.Figures {
			found = found || (f.Kind == lore.FigureRuler && f.Country == c.ID && f.DiedYearsAgo == 0)
		}
		if !found {
			t.Errorf("the ruler of %s is not among the figures", c.Name)
		}
	}
	t.Logf("%d figures %v, %d ties (%d to other figures)", len(l.Figures), kinds, ties, linked)
	c, _ := l.Chapter("figures")
	shown := map[string]bool{}
	for _, e := range c.Entries {
		kind := strings.SplitN(e.Sub, " · ", 2)[0]
		if !shown[kind] {
			shown[kind] = true
			t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
		}
	}
}

// The living world is told: the kinds one by one with what they eat and
// what eats them, and the world they make together.
func TestTheLivingWorldIsTold(t *testing.T) {
	l, in := theLore(t)
	if l.Nature == nil {
		t.Fatal("the lore knows nothing of the living world")
	}
	kinds, _ := l.Chapter("species")
	web, _ := l.Chapter("ecology")
	if len(kinds.Entries) < 20 || len(web.Entries) < 4 {
		t.Fatalf("%d kinds told and %d entries on how they hang together", len(kinds.Entries), len(web.Entries))
	}
	tied := 0
	for _, e := range kinds.Entries {
		if len(e.Facts) < 4 {
			t.Errorf("%s is told thinly: %v", e.Title, e.Facts)
		}
		for _, line := range e.Lines {
			if strings.HasPrefix(line, "It eats") || strings.HasPrefix(line, "It is eaten") || strings.HasPrefix(line, "Nothing hunts") {
				tied++
			}
		}
	}
	if tied < len(kinds.Entries)/3 {
		t.Errorf("only %d of %d kinds have a place in the food web", tied, len(kinds.Entries))
	}
	titles := map[string]bool{}
	for _, e := range web.Entries {
		titles[strings.SplitN(e.Title, " of ", 2)[0]] = true
	}
	for _, want := range []string{"The great dyings", "The lost giants", "The web", "The line"} {
		if !titles[want] {
			t.Errorf("no entry on %q: %v", want, titles)
		}
	}
	// The giants of a land with towns died with the first fields.
	hunted := false
	for _, x := range l.Nature.Extinctions {
		hunted = hunted || strings.Contains(x.Text, "first fields")
	}
	if !hunted {
		t.Error("no lost giant is laid to the first farmers")
	}
	found := false
	for id := 1; id <= len(in.Countries.Table) && !found; id++ {
		for _, s := range l.Country(id) {
			if s.Key == "species" && len(s.Lines) > 0 {
				found = true
				t.Log(strings.Join(s.Lines, "\n"))
			}
		}
	}
	if !found {
		t.Error("no country is told what lives in it")
	}
	e := kinds.Entries[0]
	t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
	for _, e := range web.Entries {
		if strings.HasPrefix(e.Title, "The web") {
			t.Logf("%s (%s) %v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
			break
		}
	}
}

// Every monster has its place: ground, numbers, prey, a weakness, a word
// on taming and on the hunt, and a legend; the legends of those with lairs
// touch what happened near them.
func TestMonstersBelongToTheWorld(t *testing.T) {
	l, in := theLore(t)
	monsters := 0
	for _, sp := range in.Bestiary.Species {
		if sp.Monster {
			monsters++
		}
	}
	if monsters == 0 || len(l.Monsters) != monsters {
		t.Fatalf("%d monsters told of %d", len(l.Monsters), monsters)
	}
	rarity, weak := map[string]int{}, map[string]bool{}
	tied, believed, hunters := 0, 0, 0
	for k, m := range l.Monsters {
		if m.Territory == "" || m.Rarity == "" || m.Count < 1 || m.Prey == "" || m.Weakness == "" || m.Taming == "" || m.Hunt == "" || len(m.Legends) == 0 {
			t.Errorf("the %s is not whole: %+v", m.Common, m)
		}
		if k > 0 && l.Monsters[k-1].Danger < m.Danger {
			t.Errorf("the %s is told after a lesser monster", m.Common)
		}
		rarity[m.Rarity]++
		weak[m.Weakness] = true
		if m.Belief != "" {
			believed++
		}
		if strings.HasPrefix(m.Prey, "It takes the") {
			hunters++
		}
		for _, tale := range m.Legends {
			if strings.Contains(tale, "is laid to it") {
				tied++
			}
		}
	}
	if len(rarity) < 2 || len(weak) < 5 || believed == 0 || hunters == 0 || tied == 0 {
		t.Errorf("rarity %v, %d weaknesses, %d in the faith, %d that hunt a named beast, %d legends tied to a disaster", rarity, len(weak), believed, hunters, tied)
	}
	t.Logf("%d monsters: rarity %v, %d weaknesses, %d in the faith, %d hunt a named beast, %d legends tied to a disaster", monsters, rarity, len(weak), believed, hunters, tied)
	c, _ := l.Chapter("monsters")
	for _, e := range c.Entries[:2] {
		t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
	}
}

// The races of the peoples are told where they live: every race among the
// peoples, the humans first, with its peoples, its countries and its past;
// and a world with peoples of its own tells of them as it does of the
// peoples of the tales, with what their country made of them.
func TestRacesAreToldWhereTheyLive(t *testing.T) {
	l, in := theLore(t)
	check := func(l *lore.Lore, in lore.Input, made bool) {
		t.Helper()
		among := folk.Among(in.Peoples)
		if len(among) < 2 || len(l.Kindreds) != len(among) || l.Kindreds[0].Race.Key != folk.Human {
			t.Fatalf("%d races told of %d among the peoples", len(l.Kindreds), len(among))
		}
		c, ok := l.Chapter("peoples")
		if !ok || len(c.Entries) != len(among) {
			t.Fatalf("the chapter tells %d races of %d", len(c.Entries), len(among))
		}
		cultures, ruled, branched, states := 0, 0, 0, 0
		for i, k := range l.Kindreds {
			cultures += len(k.Cultures)
			if len(k.Cultures) == 0 || k.People <= 0 || len(k.Past) < 2 {
				t.Errorf("the %s are told thinly: %+v", k.Race.Plural, k)
			}
			if k.Race.Key != folk.Human && k.Race.Made != made {
				t.Errorf("the %s are made: %v, want %v", k.Race.Plural, k.Race.Made, made)
			}
			if k.AtHome < 0 || k.AtHome > 100 {
				t.Errorf("the %s are at home on %d parts in a hundred of their land", k.Race.Plural, k.AtHome)
			}
			ruled += len(k.Rules)
			for _, line := range k.Past {
				if strings.Contains(line, "a branch of") || strings.Contains(line, "took their speech") {
					branched++
				}
				if strings.Contains(line, "the greatest was") {
					states++
				}
				if strings.Contains(line, "  ") || strings.Contains(line, "..") || !strings.HasSuffix(line, ".") {
					t.Errorf("the %s: %q", k.Race.Plural, line)
				}
			}
			want := 4
			if k.Race.Made {
				want = 6
			}
			if e := c.Entries[i]; len(e.Facts) != want || len(e.Lines) != len(k.Past) {
				t.Errorf("%s has %d facts and %d lines", e.Title, len(e.Facts), len(e.Lines))
			}
		}
		if cultures != len(in.Countries.Cultures) || ruled == 0 || states == 0 {
			t.Errorf("%d cultures of %d told, %d countries, %d branchings, %d races with a state", cultures, len(in.Countries.Cultures), ruled, branched, states)
		}
		told := false
		for id := 1; id <= len(in.Countries.Table) && !told; id++ {
			for _, s := range l.Country(id) {
				told = told || (s.Key == "peoples" && len(s.Lines) > 0)
			}
		}
		if !told {
			t.Error("no country is told who its people are")
		}
		e := c.Entries[1]
		t.Logf("%s (%s)\n%v\n%s", e.Title, e.Sub, e.Facts, strings.Join(e.Lines, "\n"))
	}
	check(l, in, false)

	own := in
	own.Peoples = folk.Assign(folk.Input{Seed: in.Seed, Countries: in.Countries, Habitat: in.Bestiary.Habitat, Made: true})
	check(lore.Build(own), own, true)
}
