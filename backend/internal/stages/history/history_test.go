package history_test

import (
	"crypto/sha256"
	"math/rand/v2"
	"strings"
	"testing"

	"planet/internal/grid"
	"planet/internal/stages/history"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func present(t *testing.T) *world.Countries {
	t.Helper()
	return stagetest.Run(t, stagetest.Small(), "countries")["countries"].(*world.Countries)
}

func write(co *world.Countries, eras int, turmoil float64, seed uint64) *world.History {
	return history.Write(co, eras, turmoil, rand.New(rand.NewPCG(seed, 7)))
}

// The story ends on the map of today, and land is held exactly from the era
// it was settled in.
func TestHistoryEndsOnThePresent(t *testing.T) {
	co := present(t)
	h := write(co, 40, 0.5, 1)
	if len(h.Eras) != 41 || h.Stats.Eras != 40 || h.Stats.Years != 40*history.StepYears {
		t.Fatalf("got %d eras, stats %+v", len(h.Eras), h.Stats)
	}
	if len(h.Provinces) != len(co.Table)+countIn(co.Cities) {
		t.Fatalf("%d provinces for %d capitals and %d cities in countries", len(h.Provinces), len(co.Table), countIn(co.Cities))
	}
	last := h.Eras[len(h.Eras)-1]
	if last.YearsAgo != 0 || h.Eras[0].YearsAgo != 40*history.StepYears {
		t.Fatalf("years ago: first %d, last %d", h.Eras[0].YearsAgo, last.YearsAgo)
	}
	for k, p := range h.Provinces {
		if last.Owner[k] != p.Country {
			t.Fatalf("province %s is held by %d today, not by its country %d", p.Name, last.Owner[k], p.Country)
		}
		for e, era := range h.Eras {
			if held := era.Owner[k] > 0; held != (p.Settled <= e) {
				t.Fatalf("province %s settled in era %d is held=%v in era %d", p.Name, p.Settled, held, e)
			}
		}
	}
	// Every cell of a country lies in a province of that country.
	for i, id := range co.Country {
		k := h.Province[i]
		switch {
		case id == world.CountryWater:
			if k != world.ProvinceWater {
				t.Fatalf("water cell %d in province %d", i, k)
			}
		case id == world.CountryUnclaimed:
			if k != world.ProvinceNone {
				t.Fatalf("unclaimed cell %d in province %d", i, k)
			}
		case h.Provinces[k].Country != int(id):
			t.Fatalf("cell %d of country %d lies in a province of %d", i, id, h.Provinces[k].Country)
		}
	}
}

func countIn(cities []world.City) int {
	n := 0
	for _, c := range cities {
		if c.Country > 0 {
			n++
		}
	}
	return n
}

// Each era's states are numbered 1…n, each polity lives in one run of eras,
// and no two states that ever touch share a colour.
func TestHistoryStatesAndPolities(t *testing.T) {
	co := present(t)
	h := write(co, 30, 1, 2)
	if h.Stats.Empires == 0 || h.Stats.Polities <= len(co.Table) {
		t.Fatalf("full turmoil made no states of the past: %+v", h.Stats)
	}
	for e, era := range h.Eras {
		seen := map[int]bool{}
		for i, s := range era.States {
			if s.ID != i+1 || s.ID > 254 {
				t.Fatalf("era %d: state %d has id %d", e, i, s.ID)
			}
			if seen[s.Polity] {
				t.Fatalf("era %d lists polity %d twice", e, s.Polity)
			}
			seen[s.Polity] = true
			if era.Owner[s.Capital] != s.Polity {
				t.Fatalf("era %d: %s sits in a province it does not hold", e, h.Polities[s.Polity-1].Name)
			}
			if s.AreaKm2 <= 0 || s.Provinces <= 0 {
				t.Fatalf("era %d: empty state %+v", e, s)
			}
		}
		for _, o := range era.Owner {
			if o > 0 && !seen[o] {
				t.Fatalf("era %d: polity %d holds land but is not listed", e, o)
			}
		}
		// The layer agrees with the table.
		ids := h.EraIDs(e)
		for i, k := range h.Province {
			if k >= 0 && era.Owner[k] > 0 && int(ids[i]) != era.States[indexOf(era.States, era.Owner[k])].ID {
				t.Fatalf("era %d: cell %d drawn as %d", e, i, ids[i])
			}
		}
	}
	for _, p := range h.Polities {
		if p.Name == "" || p.From < 0 || p.To < p.From {
			t.Fatalf("polity %+v", p)
		}
		for e := p.From; e <= p.To; e++ {
			if indexOf(h.Eras[e].States, p.ID) < 0 {
				t.Fatalf("%s vanishes in era %d between %d and %d", p.Name, e, p.From, p.To)
			}
		}
		if p.Country > 0 && p.To != len(h.Eras)-1 {
			t.Fatalf("today's %s ends in era %d", p.Name, p.To)
		}
		if p.Country == 0 && p.To == len(h.Eras)-1 {
			t.Fatalf("%s of the past lasts to today", p.Name)
		}
	}
	// Neighbours never share a colour, in any era.
	cellsOf := func(e int) []uint8 { return h.EraIDs(e) }
	for e, era := range h.Eras {
		ids := cellsOf(e)
		colour := map[uint8]int{}
		for _, s := range era.States {
			colour[uint8(s.ID)] = h.Polities[s.Polity-1].Color
		}
		g := gridOf(h)
		for i, a := range ids {
			if a == world.CountryWater || a == world.CountryUnclaimed {
				continue
			}
			for _, j := range g.Neighbors(i) {
				if b := ids[j]; b != a && b != world.CountryWater && b != world.CountryUnclaimed && colour[a] == colour[b] {
					t.Fatalf("era %d: neighbours %d and %d share colour %d", e, a, b, colour[a])
				}
			}
		}
	}
}

func gridOf(h *world.History) *grid.Grid { return grid.Get(h.Level) }

func indexOf(states []world.EraState, polity int) int {
	for i, s := range states {
		if s.Polity == polity {
			return i
		}
	}
	return -1
}

// Without turmoil states only rise and spread; with none of it every event
// is one of those, and every event names its states.
func TestHistoryWithoutTurmoilOnlyGrows(t *testing.T) {
	co := present(t)
	h := write(co, 20, 0, 3)
	if h.Stats.Empires != 0 {
		t.Fatalf("%d empires without turmoil", h.Stats.Empires)
	}
	for _, era := range h.Eras {
		for _, ev := range era.Events {
			if ev.Kind != world.EventRise && ev.Kind != world.EventSettle && ev.Kind != world.EventUnite {
				t.Fatalf("without turmoil: %s %q", ev.Kind, ev.Text)
			}
		}
	}
	busy := write(co, 20, 1, 3)
	kinds := map[string]int{}
	for _, era := range busy.Eras {
		for _, ev := range era.Events {
			kinds[ev.Kind]++
			if len(ev.Polities) == 0 || !strings.HasSuffix(ev.Text, ".") || strings.Contains(ev.Text, " Empire of") && !strings.Contains(ev.Text, "he Empire of") {
				t.Fatalf("event %+v", ev)
			}
		}
	}
	for _, k := range []string{world.EventConquest, world.EventSplit, world.EventCollapse, world.EventSettle, world.EventRise} {
		if kinds[k] == 0 {
			t.Errorf("full turmoil over 20 eras had no %s event: %v", k, kinds)
		}
	}
}

// No centuries, no history: only the present.
func TestHistoryOfNoCenturies(t *testing.T) {
	h := write(present(t), 0, 0.5, 4)
	if len(h.Eras) != 1 || len(h.Eras[0].Events) != 0 || len(h.Eras[0].States) == 0 {
		t.Fatalf("eras %d, events %d, states %d", len(h.Eras), len(h.Eras[0].Events), len(h.Eras[0].States))
	}
}

// The same world and seed write the same history.
func TestHistoryIsReproducible(t *testing.T) {
	co := present(t)
	hash := func(h *world.History) [32]byte {
		s := sha256.New()
		h.HashTo(s)
		var out [32]byte
		copy(out[:], s.Sum(nil))
		return out
	}
	if hash(write(co, 20, 0.5, 5)) != hash(write(co, 20, 0.5, 5)) {
		t.Fatal("two runs differ")
	}
	if hash(write(co, 20, 0.5, 5)) == hash(write(co, 20, 0.5, 6)) {
		t.Fatal("another seed wrote the same history")
	}
}
