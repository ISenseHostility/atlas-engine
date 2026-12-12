package lore_test

import (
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
