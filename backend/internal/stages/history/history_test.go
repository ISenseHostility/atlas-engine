package history_test

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"planet/internal/grid"
	"planet/internal/stages/history"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func present(t *testing.T) *world.Countries {
	t.Helper()
	// The map as it is drawn first: these histories are fitted to it.
	p := stagetest.Small()
	p.FreeHistory = 0
	return stagetest.Run(t, p, "countries")["countries"].(*world.Countries)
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

// The history is played forward and only its ending is fixed: states of the
// past hold land that is wild today, countries of today hold land that is
// another's now and lose their own for a while, and most of them rise late,
// out of the states before them.
func TestThePastIsNotBoundToTodaysBorders(t *testing.T) {
	co := present(t)
	h := write(co, 40, 0.8, 9)
	last := len(h.Eras) - 1
	if len(h.Marches) == 0 || h.Stats.Marches != len(h.Marches) || len(h.March) != len(co.Country) {
		t.Fatalf("%d marches, stats %+v", len(h.Marches), h.Stats)
	}
	cells := make([]int, len(h.Marches))
	for i, m := range h.March {
		if m < 0 {
			continue
		}
		if co.Country[i] != world.CountryUnclaimed || h.Province[i] != world.ProvinceNone || int(m) >= len(h.Marches) {
			t.Fatalf("cell %d of march %d is held by country %d today", i, m, co.Country[i])
		}
		cells[m]++
	}
	drawn := false
	for j, m := range h.Marches {
		if m.Name == "" || cells[j] == 0 || m.AreaKm2 <= 0 || m.From < 1 || m.To < m.From || m.To >= last {
			t.Fatalf("march %+v of %d cells", m, cells[j])
		}
		for e, era := range h.Eras {
			if len(era.Marches) != len(h.Marches) {
				t.Fatalf("era %d lists %d marches of %d", e, len(era.Marches), len(h.Marches))
			}
			o := era.Marches[j]
			if (o > 0) != (e >= m.From && e <= m.To) {
				t.Fatalf("march %s is held from era %d to %d, and by %d in era %d", m.Name, m.From, m.To, o, e)
			}
			if o > 0 && indexOf(era.States, o) < 0 {
				t.Fatalf("era %d: march %s is held by %d, which holds no province", e, m.Name, o)
			}
		}
		// The era's layer draws it in the colour of its state.
		ids := h.EraIDs(m.From)
		drawn = drawn || ids[m.Cell] != world.CountryUnclaimed && ids[m.Cell] != world.CountryWater
	}
	if !drawn {
		t.Error("no march is drawn in the era it was first held in")
	}
	// A state's land counts its marches.
	for e, era := range h.Eras {
		for _, s := range era.States {
			area := 0.0
			for k, o := range era.Owner {
				if o == s.Polity {
					area += h.Provinces[k].AreaKm2
				}
			}
			for j, o := range era.Marches {
				if o == s.Polity {
					area += h.Marches[j].AreaKm2
				}
			}
			if s.AreaKm2 != area {
				t.Fatalf("era %d: %s holds %v km², its land adds up to %v", e, h.Polities[s.Polity-1].Name, s.AreaKm2, area)
			}
		}
	}
	// Today's countries beyond their borders of today, and inside them late.
	abroad, absent, late, out := 0, 0, 0, 0
	for e, era := range h.Eras[:last] {
		for k, o := range era.Owner {
			p := h.Provinces[k]
			switch {
			case o >= 1 && o <= len(co.Table) && o != p.Country:
				abroad++
			case o > 0 && o != p.Country && h.Polities[p.Country-1].From <= e:
				absent++
			}
		}
	}
	for _, p := range h.Polities[:len(co.Table)] {
		if p.From > last/2 {
			late++
		}
	}
	for e, era := range h.Eras {
		for _, ev := range era.Events {
			if (ev.Kind == world.EventSplit || ev.Kind == world.EventCollapse) && len(ev.Polities) >= 2 {
				for _, id := range ev.Polities {
					if id <= len(co.Table) && e > 0 && h.Polities[id-1].From == e {
						out++
					}
				}
			}
		}
	}
	if abroad == 0 || absent == 0 || late == 0 || out == 0 || h.Stats.Risen == 0 {
		t.Fatalf("%d province-eras held by a country of today that are not its own now, %d its own held by another while it stood, %d countries risen in the second half, %d out of a state before them, stats %+v",
			abroad, absent, late, out, h.Stats)
	}
	// Without turmoil nothing reaches into the wild, and no state is gone.
	calm := write(co, 40, 0, 9)
	if len(calm.Marches) != 0 || calm.March != nil || len(calm.Polities) != len(co.Table) {
		t.Fatalf("without turmoil: %d marches, %d polities for %d countries", len(calm.Marches), len(calm.Polities), len(co.Table))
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

// Towns are founded once their land is settled and before a state sits in
// them, grow to their size of today, and the people of an era are those of
// its provinces. Lost towns stand for a while and are gone before the
// present.
func TestTownsAndPeopleChangeThroughTheHistory(t *testing.T) {
	co := present(t)
	h := write(co, 40, 0.8, 9)
	last := len(h.Eras) - 1
	today := map[int32]float64{}
	for _, c := range co.Cities {
		today[c.Cell] = c.Population
	}
	for _, c := range co.Table {
		today[c.Capital] = c.CapitalPopulation
	}
	late, larger := 0, 0
	for k, p := range h.Provinces {
		if p.Founded < p.Settled || p.Founded > last {
			t.Fatalf("%s: settled in era %d, founded in era %d", p.Name, p.Settled, p.Founded)
		}
		if p.Founded > p.Settled {
			late++
		}
		for e, era := range h.Eras {
			town, people := era.Towns[k], era.People[k]
			if (town > 0) != (e >= p.Founded) || (people > 0) != (e >= p.Settled) {
				t.Fatalf("%s in era %d: %v in the town, %v on the land (settled %d, founded %d)", p.Name, e, town, people, p.Settled, p.Founded)
			}
			if town > people {
				t.Fatalf("%s in era %d: %v in the town of %v on its land", p.Name, e, town, people)
			}
			if town > today[p.Town] && e < last {
				larger++
			}
		}
		if h.Eras[last].Towns[k] != today[p.Town] || h.Eras[last].People[k] != p.People {
			t.Fatalf("%s ends on %v people of %v, today it has %v of %v", p.Name, h.Eras[last].Towns[k], h.Eras[last].People[k], today[p.Town], p.People)
		}
	}
	if late == 0 || larger == 0 {
		t.Fatalf("%d towns founded after their land was settled, %d town-eras larger than today", late, larger)
	}
	for e, era := range h.Eras {
		for _, s := range era.States {
			if era.Towns[s.Capital] <= 0 {
				t.Fatalf("era %d: %s sits in %s, which is not founded until era %d", e, h.Polities[s.Polity-1].Name, h.Provinces[s.Capital].Name, h.Provinces[s.Capital].Founded)
			}
			if s.People <= 0 {
				t.Fatalf("era %d: nobody lives in %s", e, h.Polities[s.Polity-1].Name)
			}
		}
		if e > 0 && era.Total < h.Eras[e-1].Total {
			t.Fatalf("the world shrank from %v to %v people in era %d", h.Eras[e-1].Total, era.Total, e)
		}
	}
	if h.Eras[0].Total <= 0 || h.Eras[0].Total > 0.5*h.Eras[last].Total || h.Stats.FirstPeople != h.Eras[0].Total {
		t.Fatalf("%v people at the start, %v today", h.Eras[0].Total, h.Eras[last].Total)
	}

	if len(h.Lost) == 0 || h.Stats.LostTowns != len(h.Lost) {
		t.Fatalf("%d lost towns, stats say %d", len(h.Lost), h.Stats.LostTowns)
	}
	g := grid.Get(h.Level)
	_ = g
	taken := map[int32]bool{}
	names := map[string]bool{}
	for _, p := range h.Provinces {
		taken[p.Town] = true
		names[p.Name] = true
	}
	sacked, outposts := 0, 0
	for _, l := range h.Lost {
		if l.Name == "" || names[l.Name] || taken[l.Cell] {
			t.Fatalf("lost town %+v", l)
		}
		taken[l.Cell], names[l.Name] = true, true
		if l.To <= l.From || l.To >= last || l.Peak <= 0 {
			t.Fatalf("lost town %s stood from era %d to %d of %d", l.Name, l.From, l.To, last)
		}
		if l.Cause == world.LostMarch {
			// An outpost in the wild: it stood in a march, and whoever gave the march up is named.
			outposts++
			if h.Province[l.Cell] != world.ProvinceNone || h.March[l.Cell] < 0 || l.Of < 1 || h.Holder(l.To, int(l.Cell)) != l.Of || h.Holder(l.To+1, int(l.Cell)) != 0 {
				t.Fatalf("outpost %+v", l)
			}
			continue
		}
		if h.Province[l.Cell] != int32(l.Province) || l.From < h.Provinces[l.Province].Settled {
			t.Fatalf("lost town %+v in a province settled in era %d", l, h.Provinces[l.Province].Settled)
		}
		if l.Cause == world.LostWar {
			sacked++
			if l.By == l.Of || h.Eras[l.To+1].Owner[l.Province] != l.By || h.Eras[l.To].Owner[l.Province] != l.Of {
				t.Fatalf("%s was sacked by %d from %d, but the land went from %d to %d", l.Name, l.By, l.Of, h.Eras[l.To].Owner[l.Province], h.Eras[l.To+1].Owner[l.Province])
			}
		}
	}
	if sacked == 0 {
		t.Error("no lost town fell in a war")
	}
	if outposts == 0 {
		t.Error("no outpost was left in the wild")
	}
}

// Every state has a ruler for every year it stands, the reigns follow one
// another without a gap, and the events name the rulers.
func TestEveryStateHasItsRulers(t *testing.T) {
	co := present(t)
	h := write(co, 40, 0.8, 9)
	last := len(h.Eras) - 1
	if len(h.Reigns) != len(h.Polities) {
		t.Fatalf("%d reign lists for %d polities", len(h.Reigns), len(h.Polities))
	}
	epithets, houses, women := map[string]int{}, 0, 0
	for k, p := range h.Polities {
		list := h.Reigns[k]
		if len(list) == 0 || p.Reigns != len(list) || p.Ruler != list[len(list)-1].Styled() {
			t.Fatalf("%s: %d reigns, the polity says %d and names %q", p.Name, len(list), p.Reigns, p.Ruler)
		}
		if got := list[0].FromYearsAgo; got < h.Eras[p.From].YearsAgo {
			t.Fatalf("%s holds land %d years ago, its first ruler comes %d years ago", p.Name, h.Eras[p.From].YearsAgo, got)
		}
		end := list[len(list)-1].ToYearsAgo
		if (p.To == last) != (end == 0) || end > h.Eras[p.To].YearsAgo {
			t.Fatalf("%s lasts to era %d of %d, its last reign ends %d years ago", p.Name, p.To, last, end)
		}
		seen := map[string]bool{}
		for i, r := range list {
			if r.Name == "" || r.Title == "" || r.FromYearsAgo <= r.ToYearsAgo || seen[r.Name] {
				t.Fatalf("%s: reign %d is %+v", p.Name, i, r)
			}
			seen[r.Name] = true
			if i > 0 && r.FromYearsAgo != list[i-1].ToYearsAgo {
				t.Fatalf("%s: a gap between %+v and %+v", p.Name, list[i-1], r)
			}
			if p.Empire && r.Title != "Emperor" && r.Title != "Empress" {
				t.Fatalf("%s is ruled by a %s", p.Name, r.Title)
			}
			if r.Epithet != "" {
				epithets[r.Epithet]++
			}
			if i > 0 && r.House != list[i-1].House {
				houses++
			}
			if r.Title == "Queen" || r.Title == "Empress" || r.Title == "Princess" || r.Title == "Duchess" || r.Title == "High Queen" || r.Title == "Grand Duchess" || r.Title == "Lady" {
				women++
			}
		}
	}
	if houses == 0 || women == 0 || epithets["the Conqueror"] == 0 || epithets["the Founder"] == 0 || epithets["the Last"] == 0 {
		t.Fatalf("%d changes of house, %d women, epithets %v", houses, women, epithets)
	}
	// Each state of each era is ruled by the one whose reign holds that year.
	for e, era := range h.Eras {
		for _, s := range era.States {
			if s.Ruler == "" || s.Ruler != history.RulerAt(h, s.Polity, era.YearsAgo) {
				t.Fatalf("era %d: %s is ruled by %q", e, h.Polities[s.Polity-1].Name, s.Ruler)
			}
		}
	}
	// A conquest names the conqueror and the last ruler of the conquered.
	told := 0
	for _, era := range h.Eras[1:] {
		for _, ev := range era.Events {
			if ev.Kind != world.EventConquest {
				continue
			}
			a, b := ev.Polities[0], ev.Polities[1]
			lost := h.Reigns[b-1][len(h.Reigns[b-1])-1]
			if !strings.Contains(ev.Text, lost.Styled()+" was its last") || !strings.Contains(ev.Text, h.Polities[a-1].Name+" ") || !strings.Contains(ev.Text, " of ") {
				t.Fatalf("conquest reads %q; %s was the last of %s", ev.Text, lost.Styled(), h.Polities[b-1].Name)
			}
			told++
		}
	}
	if told == 0 {
		t.Fatal("no conquest to tell")
	}
	if os.Getenv("HISTORY_DUMP") != "" {
		for _, era := range h.Eras[len(h.Eras)-6:] {
			for _, ev := range era.Events {
				fmt.Println("EVENT", ev.Kind, "|", ev.Text)
			}
		}
		for _, r := range h.Reigns[0] {
			fmt.Printf("REIGN %s %s %s | %s | %d-%d %v\n", r.Title, r.Name, r.Epithet, r.House, r.FromYearsAgo, r.ToYearsAgo, r.Deeds)
		}
		fmt.Println("EPITHETS", epithets)
	}
}
