package stages_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func chronicleOf(t *testing.T, disasters float64) (map[string]any, *world.Chronicle) {
	t.Helper()
	p := stagetest.Small()
	p.Disasters = disasters
	out := stagetest.Run(t, p, "chronicle")
	all := map[string]any{}
	for k, v := range out {
		all[k] = v
	}
	return all, out["chronicle"].(*world.Chronicle)
}

func TestChronicleTiesTheHistoryToThePresent(t *testing.T) {
	all, ch := chronicleOf(t, 0.5)
	co, h, fa := all["countries"].(*world.Countries), all["history"].(*world.History), all["faiths"].(*world.Faiths)
	last := len(h.Eras) - 1
	if last < 2 {
		t.Fatalf("the history has %d eras", last)
	}
	span := h.Eras[0].YearsAgo

	// Every country has a lineage that agrees with the history.
	if len(ch.Lineage) != len(co.Table) {
		t.Fatalf("%d lineages for %d countries", len(ch.Lineage), len(co.Table))
	}
	origins := map[string]int{}
	for i, l := range ch.Lineage {
		c, p := co.Table[i], h.Polities[i]
		origins[l.Origin]++
		if l.Country != c.ID || l.FoundedYearsAgo != h.Eras[p.From].YearsAgo {
			t.Fatalf("%s: founded %d years ago, its polity rose in era %d (%d years ago)", c.Name, l.FoundedYearsAgo, p.From, h.Eras[p.From].YearsAgo)
		}
		if !strings.HasPrefix(l.Text, c.Name+" ") || !strings.HasSuffix(l.Text, ".") {
			t.Fatalf("%s: lineage reads %q", c.Name, l.Text)
		}
		if (l.Origin == world.OriginSplit || l.Origin == world.OriginCollapse) != (l.Parent > 0) {
			t.Fatalf("%s: origin %s with parent %d", c.Name, l.Origin, l.Parent)
		}
		if l.Parent > 0 && !strings.Contains(l.Text, h.Polities[l.Parent-1].Name) {
			t.Fatalf("%s: %q does not name its parent %s", c.Name, l.Text, h.Polities[l.Parent-1].Name)
		}
		if (l.Origin == world.OriginDawn) != (p.From == 0) {
			t.Fatalf("%s: origin %s, risen in era %d", c.Name, l.Origin, p.From)
		}
		// It holds its own capital today, and the holders run forward in time.
		if n := len(l.Seat); n == 0 || l.Seat[n-1].Polity != c.ID || l.Seat[n-1].ToYearsAgo != 0 {
			t.Fatalf("%s: the holders of its capital end with %+v", c.Name, l.Seat)
		}
		for k, hd := range l.Seat {
			if hd.FromYearsAgo < hd.ToYearsAgo || (k > 0 && hd.FromYearsAgo >= l.Seat[k-1].ToYearsAgo) {
				t.Fatalf("%s: holders out of order: %+v", c.Name, l.Seat)
			}
		}
		if l.NowPct <= 0 || l.PeakPct < l.NowPct || l.PeakPct > 100 {
			t.Fatalf("%s: holds %v%% of the land now, %v%% at its height", c.Name, l.NowPct, l.PeakPct)
		}
		for _, ev := range l.Events {
			if ev.Era < 1 || ev.Era > last || ev.YearsAgo != h.Eras[ev.Era].YearsAgo {
				t.Fatalf("%s: event %+v", c.Name, ev)
			}
		}
	}
	if origins[world.OriginDawn] == len(co.Table) || origins[world.OriginSplit]+origins[world.OriginCollapse] == 0 {
		t.Fatalf("origins: %v", origins)
	}

	// Every town has a past.
	if len(ch.Towns) != len(h.Provinces) {
		t.Fatalf("%d pasts for %d towns", len(ch.Towns), len(h.Provinces))
	}
	taken := 0
	for k, town := range ch.Towns {
		if town.Name != h.Provinces[k].Name || !strings.HasPrefix(town.Text, town.Name+" ") {
			t.Fatalf("town %d: %q, %q", k, town.Name, town.Text)
		}
		if town.FoundedYearsAgo < 0 || town.FoundedYearsAgo > span || len(town.Holders) == 0 {
			t.Fatalf("%s: founded %d years ago, holders %+v", town.Name, town.FoundedYearsAgo, town.Holders)
		}
		if now := town.Holders[len(town.Holders)-1]; now.Polity != town.Country || now.ToYearsAgo != 0 {
			t.Fatalf("%s lies in country %d and is held by %+v", town.Name, town.Country, now)
		}
		if len(town.Holders) > 1 {
			taken++
		}
		for _, d := range town.Disasters {
			if ch.Disasters[d].Province != k || !strings.Contains(town.Text, ch.Disasters[d].Text) {
				t.Fatalf("%s: disaster %d is not its own", town.Name, d)
			}
		}
	}
	if taken == 0 {
		t.Fatal("no town ever changed hands")
	}

	// Disasters strike held towns, in the years of their era, and the ruins they leave lie on land.
	if len(ch.Disasters) < 5 {
		t.Fatalf("only %d disasters in %d years", len(ch.Disasters), span)
	}
	tied := 0
	for i, d := range ch.Disasters {
		if d.Era < 1 || d.Era > last || d.YearsAgo <= h.Eras[d.Era].YearsAgo || d.YearsAgo > h.Eras[d.Era-1].YearsAgo {
			t.Fatalf("disaster %d of era %d struck %d years ago", i, d.Era, d.YearsAgo)
		}
		if d.Polity == 0 || h.Eras[d.Era-1].Owner[d.Province] != d.Polity || d.Severity <= 0 || d.Severity > 1 {
			t.Fatalf("disaster %+v", d)
		}
		if !strings.Contains(d.Text, d.Town) || !strings.HasSuffix(d.Text, ".") {
			t.Fatalf("disaster %d reads %q", i, d.Text)
		}
		told := strings.Contains(d.Text, "never recovered") || strings.Contains(d.Text, "broke away from") || strings.Contains(d.Text, "did not outlast") ||
			strings.Contains(d.Text, "too weak to hold")
		if told != (d.Outcome != "") {
			t.Fatalf("disaster %d brought %q and reads %q", i, d.Outcome, d.Text)
		}
		if told {
			tied++
		}
		if d.Ruin >= 0 && (ch.Ruins[d.Ruin].Kind != world.RuinDisaster || ch.Ruins[d.Ruin].Province != d.Province) {
			t.Fatalf("disaster %d left ruin %+v", i, ch.Ruins[d.Ruin])
		}
	}
	if tied == 0 {
		t.Error("no disaster is tied to the fall of a state")
	}
	cells := map[int32]bool{}
	for _, p := range h.Provinces {
		cells[p.Town] = true
	}
	for _, r := range ch.Ruins {
		if co.Country[r.Cell] == world.CountryWater || cells[r.Cell] || r.Name == "" || r.Note == "" {
			t.Fatalf("ruin %+v", r)
		}
		cells[r.Cell] = true
	}
	if ch.Stats.Ruins == 0 {
		t.Error("no ruins")
	}

	// Every living faith has its holy city where it began, and ways lead there.
	living, cities := 0, 0
	for _, f := range fa.Faiths {
		if f.Provinces > 0 {
			living++
		}
	}
	for _, p := range ch.Holy {
		f := fa.Faiths[p.Faith-1]
		if p.Kind == world.HolyCity {
			cities++
			if p.Province != f.Hearth || p.Name != h.Provinces[f.Hearth].Name {
				t.Fatalf("the holy city of %s is %+v, it began in province %d", f.Name, p, f.Hearth)
			}
		}
		if !strings.Contains(p.Note, f.Name) {
			t.Fatalf("holy place %+v does not name %s", p, f.Name)
		}
	}
	if cities != living || len(ch.Holy) <= cities {
		t.Fatalf("%d holy cities and %d holy places for %d living faiths", cities, len(ch.Holy), living)
	}
	if len(ch.Routes) == 0 {
		t.Fatal("no pilgrim routes")
	}
	for _, r := range ch.Routes {
		if r.Km <= 0 || len(r.Points) < 2 || r.From == r.To {
			t.Fatalf("pilgrim route %s to %s: %v km, %d points", r.From, r.To, r.Km, len(r.Points))
		}
	}

	// Every people names the months, each in words of its own.
	if len(ch.Months) != len(co.Cultures) || len(ch.Months) == 0 {
		t.Fatalf("%d calendars for %d cultures", len(ch.Months), len(co.Cultures))
	}
	for _, m := range ch.Months {
		if len(m.Names) != 12 {
			t.Fatalf("culture %d names %d months", m.Culture, len(m.Names))
		}
		seen := map[string]bool{}
		for _, name := range m.Names {
			if name.Name == "" || seen[name.Name] || !strings.HasSuffix(name.Meaning, " moon") {
				t.Fatalf("culture %d: month %+v among %+v", m.Culture, name, m.Names)
			}
			seen[name.Name] = true
		}
	}
	for k := 1; k < len(ch.Tides); k++ {
		if ch.Tides[k].RangeM > ch.Tides[k-1].RangeM {
			t.Fatalf("the tides of the harbours are out of order: %+v", ch.Tides)
		}
	}
	if os.Getenv("CHRONICLE_DUMP") != "" {
		for _, l := range ch.Lineage[:min(6, len(ch.Lineage))] {
			fmt.Println("LINEAGE", l.Text)
		}
		for _, d := range ch.Disasters {
			fmt.Println("DISASTER", d.Era, d.Kind, d.Severity, d.Text)
		}
		for _, r := range ch.Ruins {
			fmt.Println("RUIN", r.Name, "|", r.Note)
		}
		for _, p := range ch.Holy {
			fmt.Println("HOLY", p.Kind, p.Name, "|", p.Note)
		}
		for _, r := range ch.Routes {
			fmt.Printf("ROUTE %s -> %s %.0f km (%.0f by sea), %d points\n", r.From, r.To, r.Km, r.SeaKm, len(r.Points))
		}
		for _, m := range ch.Months[:min(2, len(ch.Months))] {
			fmt.Println("MONTHS", m.Culture, m.Names)
		}
		best := 0
		for k, town := range ch.Towns {
			if town.Storied > ch.Towns[best].Storied {
				best = k
			}
		}
		fmt.Println("TOWN", ch.Towns[best].Text)
		fmt.Println("TIDES", ch.Tides)
		fmt.Printf("STATS %+v\n", ch.Stats)
	}
}

func TestDisastersFollowTheirSetting(t *testing.T) {
	sum := func(c *world.Chronicle) string {
		h := sha256.New()
		c.HashTo(h)
		return hex.EncodeToString(h.Sum(nil))
	}
	_, none := chronicleOf(t, 0)
	_, some := chronicleOf(t, 0.5)
	_, many := chronicleOf(t, 1)
	_, again := chronicleOf(t, 0.5)
	if sum(some) != sum(again) {
		t.Fatal("the same recipe wrote two chronicles")
	}
	if len(none.Disasters) != 0 || len(some.Disasters) == 0 || len(many.Disasters) <= len(some.Disasters) {
		t.Fatalf("%d, %d and %d disasters at 0, 0.5 and 1", len(none.Disasters), len(some.Disasters), len(many.Disasters))
	}
	for _, r := range none.Ruins {
		if r.Kind == world.RuinDisaster {
			t.Fatalf("a ruin of a disaster without disasters: %+v", r)
		}
	}
	// Disasters are part of the history now: it is written again with them,
	// and so is all that reads it, the trade of today among it; nothing
	// before it is, and not the trade of open borders the history reads.
	got := keysChangedIn(t, classic(), "disasters", 0.9)
	if len(got) != 4 || !got["history"] || !got["faiths"] || !got["chronicle"] || !got["trade"] {
		t.Fatalf("disasters changed the keys of %v", got)
	}
	// Where the history makes the map, the map follows them too.
	got = keysChanged(t, "disasters", 0.9)
	if len(got) != 6 || !got["countries"] || !got["trade1"] || !got["history"] {
		t.Fatalf("with the history making the map, disasters changed the keys of %v", got)
	}
}

// The land shapes the history: states fight over deposits, trading states
// found colonies over the sea, mining towns stand until the seams give out,
// and a grave disaster brings a change on the state it struck.
func TestTradeAndDisastersShapeTheHistory(t *testing.T) {
	p := stagetest.Small()
	p.Disasters, p.HistoryTurmoil = 1, 1
	out := stagetest.Run(t, p, "history")
	h, co := out["history"].(*world.History), out["countries"].(*world.Countries)
	last := len(h.Eras) - 1
	holds := func(e, id int) bool {
		for _, o := range h.Eras[e].Owner {
			if o == id {
				return true
			}
		}
		return false
	}
	event := func(e int, kind string, polities ...int) bool {
		for _, ev := range h.Eras[e].Events {
			if ev.Kind != kind || len(ev.Polities) < len(polities) {
				continue
			}
			same := true
			for i, id := range polities {
				same = same && ev.Polities[i] == id
			}
			if same {
				return true
			}
		}
		return false
	}
	wars, colonies, mineEvents := 0, 0, 0
	for e := 1; e <= last; e++ {
		for _, ev := range h.Eras[e].Events {
			switch ev.Kind {
			case world.EventWar:
				wars++
				// The winner may be a country that rose in this very era; the loser lives on.
				a, b := ev.Polities[0], ev.Polities[1]
				if !holds(e, a) || !holds(e, b) || !holds(e-1, b) {
					t.Fatalf("era %d: %q, and the winner is not there after it or the loser not before and after", e, ev.Text)
				}
				moved := 0
				for k := range h.Provinces {
					if h.Eras[e-1].Owner[k] == b && h.Eras[e].Owner[k] == a {
						moved++
					}
				}
				if moved == 0 {
					t.Fatalf("era %d: %q moved no province", e, ev.Text)
				}
			case world.EventColony:
				colonies++
				if !holds(e, ev.Polities[0]) || !strings.Contains(ev.Text, "over the sea") {
					t.Fatalf("era %d: colony %q", e, ev.Text)
				}
			case world.EventMine:
				mineEvents++
			}
		}
	}
	mines := 0
	for _, town := range h.Lost {
		if town.Cause != world.LostMine {
			continue
		}
		mines++
		if town.What == "" || town.From < 1 || town.To <= town.From || town.To >= last || town.Peak < 100 || town.Name == "" {
			t.Fatalf("mine %+v", town)
		}
		if co.Country[town.Cell] == world.CountryWater || int(h.Province[town.Cell]) != town.Province {
			t.Fatalf("the mine %s lies outside its province", town.Name)
		}
	}
	if wars == 0 || mines == 0 || mineEvents != 2*mines {
		t.Fatalf("%d wars, %d mines told by %d events", wars, mines, mineEvents)
	}
	if h.Stats.Wars != wars || h.Stats.Colonies != colonies || h.Stats.Mines != mines {
		t.Fatalf("stats %+v against %d wars, %d colonies, %d mines", h.Stats, wars, colonies, mines)
	}
	// Disasters strike whoever held the town before the era, and what one brought is in the era's events.
	felled := 0
	for i, d := range h.Disasters {
		if d.Era < 1 || d.Era > last || d.Polity == 0 || h.Eras[d.Era-1].Owner[d.Province] != d.Polity {
			t.Fatalf("disaster %d: %+v", i, d)
		}
		if i > 0 && d.YearsAgo > h.Disasters[i-1].YearsAgo {
			t.Fatalf("disaster %d is told before an older one", i)
		}
		ok := true
		switch d.Outcome {
		case "":
			continue
		case world.EventConquest:
			ok = event(d.Era, world.EventConquest, d.Other, d.Polity) && !holds(d.Era, d.Polity)
		case world.EventWar:
			ok = event(d.Era, world.EventWar, d.Other, d.Polity) && h.Eras[d.Era].Owner[d.Province] == d.Other && d.Taken == h.Provinces[d.Province].Name
		case world.EventSplit:
			ok = event(d.Era, world.EventSplit, d.Other, d.Polity) && h.Eras[d.Era].Owner[d.Province] == d.Other
		case world.EventCollapse:
			ok = event(d.Era, world.EventCollapse, d.Polity) && !holds(d.Era, d.Polity)
		default:
			ok = false
		}
		if !ok {
			t.Fatalf("disaster %d brought %q on %d (other %d) in era %d, and the era does not say so", i, d.Outcome, d.Polity, d.Other, d.Era)
		}
		felled++
	}
	if felled == 0 || h.Stats.Felled != felled {
		t.Fatalf("%d disasters brought a change, the stats say %d", felled, h.Stats.Felled)
	}
	// Without disasters there are none, and without turmoil no wars.
	p.Disasters, p.HistoryTurmoil = 0, 0
	calm := stagetest.Run(t, p, "history")["history"].(*world.History)
	if len(calm.Disasters) != 0 || calm.Stats.Wars != 0 || calm.Stats.Felled != 0 {
		t.Fatalf("a calm history has %d disasters and %d wars", len(calm.Disasters), calm.Stats.Wars)
	}
	if os.Getenv("HISTORY_DUMP") != "" {
		for e := 1; e <= last; e++ {
			for _, ev := range h.Eras[e].Events {
				if ev.Kind == world.EventWar || ev.Kind == world.EventColony || ev.Kind == world.EventMine || strings.Contains(ev.Text, "colony") {
					fmt.Println("EVENT", e, ev.Kind, ev.Text)
				}
			}
		}
		for _, d := range h.Disasters {
			if d.Outcome != "" {
				fmt.Printf("FELL %d %s at %s: %s (other %d)\n", d.Era, d.Kind, d.Town, d.Outcome, d.Other)
			}
		}
		fmt.Printf("STATS %+v, %d disasters\n", h.Stats, len(h.Disasters))
	}
}

// Diplomacy is read off the world: every pair listed has its reasons, the
// kinds follow the scores, allies stand in one bloc, and disputed land is
// held by one country and claimed by a neighbour.
func TestDiplomacyFollowsTheWorld(t *testing.T) {
	all, ch := chronicleOf(t, 0.5)
	co := all["countries"].(*world.Countries)
	d := ch.Diplomacy
	n := len(co.Table)
	if len(d.Countries) != n || len(d.Relations) == 0 {
		t.Fatalf("%d stances and %d relations for %d countries", len(d.Countries), len(d.Relations), n)
	}
	kinds := map[string]int{}
	seen := map[[2]int]bool{}
	for _, r := range d.Relations {
		if r.A < 1 || r.B > n || r.A >= r.B || seen[[2]int{r.A, r.B}] || len(r.Why) == 0 || r.Score < -100 || r.Score > 100 {
			t.Fatalf("relation %+v", r)
		}
		seen[[2]int{r.A, r.B}] = true
		kinds[r.Kind]++
		switch r.Kind {
		case world.RelationAlly:
			if r.Score < 45 || !contains(d.Countries[r.A-1].Allies, r.B) || !contains(d.Countries[r.B-1].Allies, r.A) {
				t.Fatalf("allies %+v", r)
			}
		case world.RelationRival, world.RelationTense:
			// No bloc holds two countries at odds.
			if r.Score > -20 || d.Countries[r.A-1].Bloc != 0 && d.Countries[r.A-1].Bloc == d.Countries[r.B-1].Bloc {
				t.Fatalf("%+v, both in bloc %d", r, d.Countries[r.A-1].Bloc)
			}
		}
	}
	// Neighbours always have dealings.
	for _, c := range co.Table {
		for _, o := range c.Neighbours {
			if !seen[[2]int{min(c.ID, o), max(c.ID, o)}] {
				t.Fatalf("%s and its neighbour %s have no relation", c.Name, co.Table[o-1].Name)
			}
		}
	}
	if kinds[world.RelationAlly] == 0 || kinds[world.RelationRival]+kinds[world.RelationTense] == 0 {
		t.Fatalf("relations by kind: %v", kinds)
	}
	if ch.Stats.Allies != kinds[world.RelationAlly] || ch.Stats.Rivals != kinds[world.RelationRival] || ch.Stats.Blocs != len(d.Blocs) || ch.Stats.Disputes != len(d.Disputes) {
		t.Fatalf("stats %+v for %v, %d blocs, %d disputes", ch.Stats, kinds, len(d.Blocs), len(d.Disputes))
	}
	for i, b := range d.Blocs {
		if b.ID != i+1 || len(b.Members) < 2 || b.Name == "" {
			t.Fatalf("bloc %+v", b)
		}
		for _, m := range b.Members {
			if d.Countries[m-1].Bloc != b.ID || len(d.Countries[m-1].Allies) == 0 || !strings.Contains(d.Countries[m-1].Text, b.Name) {
				t.Fatalf("%s is in bloc %d without allies: %+v", co.Table[m-1].Name, b.ID, d.Countries[m-1])
			}
		}
	}
	for i, c := range d.Countries {
		if c.ID != i+1 || !strings.HasPrefix(c.Text, co.Table[i].Name+" ") || !strings.HasSuffix(c.Text, ".") {
			t.Fatalf("stance %+v", c)
		}
	}
	// Disputed land.
	layer := ch.DiplomacyIDs()
	if len(layer) != len(co.Country) {
		t.Fatalf("a layer of %d cells for %d", len(layer), len(co.Country))
	}
	drawn := map[uint8]int{}
	for i, id := range layer {
		if int(id) > n && id != world.CountryUnclaimed {
			drawn[id]++
			if co.Country[i] == world.CountryWater || co.Country[i] == world.CountryUnclaimed {
				t.Fatalf("cell %d is disputed and belongs to nobody", i)
			}
		} else if id != co.Country[i] {
			t.Fatalf("cell %d: %d on the diplomacy layer, %d on the country layer", i, id, co.Country[i])
		}
	}
	if len(d.Disputes) == 0 {
		t.Fatal("no land is disputed")
	}
	for _, q := range d.Disputes {
		if q.Holder == q.Claimant || len(q.Provinces) == 0 || q.Name == "" || q.Reason == "" || q.People <= 0 {
			t.Fatalf("dispute %+v", q)
		}
		if q.ID <= n || q.ID > 254 || drawn[uint8(q.ID)] == 0 {
			t.Fatalf("dispute %d over %s is not on the layer", q.ID, q.Name)
		}
		if r := seen[[2]int{min(q.Holder, q.Claimant), max(q.Holder, q.Claimant)}]; !r {
			t.Fatalf("%s and %s dispute %s and have no relation", co.Table[q.Holder-1].Name, co.Table[q.Claimant-1].Name, q.Name)
		}
	}
	if os.Getenv("CHRONICLE_DUMP") != "" {
		for _, r := range d.Relations {
			fmt.Println("RELATION", co.Table[r.A-1].Name, co.Table[r.B-1].Name, r.Score, r.Kind, r.Why)
		}
		for _, q := range d.Disputes {
			fmt.Printf("DISPUTE %+v\n", q)
		}
		for _, b := range d.Blocs {
			fmt.Printf("BLOC %+v\n", b)
		}
		for _, c := range d.Countries[:min(8, n)] {
			fmt.Println("STANCE", c.Text)
		}
		fmt.Println("KINDS", kinds)
	}
}

func contains(ids []int, id int) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// Who speaks what: the shares of a country's languages add up, a minority
// region speaks another language than its country, and a dialect differs
// from the standard in a few words.
func TestMinoritiesAndDialects(t *testing.T) {
	all, ch := chronicleOf(t, 0.5)
	co := all["countries"].(*world.Countries)
	tg := ch.Tongues
	n := len(co.Table)
	if len(tg.Countries) != n || len(ch.Dialect) != len(co.Country) {
		t.Fatalf("%d countries' languages for %d, a layer of %d cells", len(tg.Countries), n, len(ch.Dialect))
	}
	mixed := 0
	for i, c := range tg.Countries {
		row := co.Table[i]
		if c.ID != row.ID || len(c.Languages) == 0 || !strings.HasPrefix(c.Text, row.Name+" speaks ") {
			t.Fatalf("%s: %+v", row.Name, c)
		}
		sum := 0.0
		for k, l := range c.Languages {
			sum += l.Pct
			if l.Culture < 1 || l.Culture > len(co.Cultures) || l.People <= 0 || (k > 0 && l.People > c.Languages[k-1].People) {
				t.Fatalf("%s: languages %+v", row.Name, c.Languages)
			}
			if l.Dialect < 1 || l.Dialect > len(tg.Dialects) || tg.Dialects[l.Dialect-1].Culture != l.Culture {
				t.Fatalf("%s: %+v speaks dialect %d", row.Name, l, l.Dialect)
			}
		}
		if sum < 97 || sum > 100.5 {
			t.Fatalf("%s: the shares of its languages add up to %v%%", row.Name, sum)
		}
		if len(c.Languages) > 1 {
			mixed++
		}
	}
	if mixed == 0 {
		t.Fatal("no country speaks more than one language")
	}
	// Dialects: one standard per language spoken, the others a few words off.
	standards, shifted := map[int]int{}, 0
	names := map[string]bool{}
	for i, d := range tg.Dialects {
		if d.ID != i+1 || d.Name == "" || names[d.Name] || d.Speakers <= 0 || d.Note == "" {
			t.Fatalf("dialect %+v", d)
		}
		names[d.Name] = true
		if d.Standard {
			standards[d.Culture]++
			if len(d.Words) != 0 {
				t.Fatalf("the standard %s differs from itself: %+v", d.Name, d.Words)
			}
			continue
		}
		if !strings.Contains(d.Name, co.Cultures[d.Culture-1].Name) || !strings.Contains(d.Name, co.Table[d.Country-1].Name) {
			t.Fatalf("dialect %q of %s in %s", d.Name, co.Cultures[d.Culture-1].Name, co.Table[d.Country-1].Name)
		}
		for _, word := range d.Words {
			if word.Local == word.Standard || word.Local == "" || !strings.Contains(d.Note, word.Local) {
				t.Fatalf("%s: word %+v, note %q", d.Name, word, d.Note)
			}
		}
		if len(d.Words) > 0 {
			shifted++
		}
	}
	for u, k := range standards {
		if k != 1 {
			t.Fatalf("culture %d has %d standards", u, k)
		}
	}
	if shifted == 0 {
		t.Fatalf("none of the %d dialects says a word its own way", len(tg.Dialects))
	}
	// The layer: water is 0, and a cell's dialect is of its culture.
	for i, id := range ch.Dialect {
		water := co.Country[i] == world.CountryWater
		if water != (id == 0) {
			t.Fatalf("cell %d: country %d, dialect %d", i, co.Country[i], id)
		}
		if id != 0 && id != 255 && (int(id) > len(tg.Dialects) || tg.Dialects[id-1].Culture != int(co.Culture[i])) {
			t.Fatalf("cell %d of culture %d speaks dialect %d", i, co.Culture[i], id)
		}
	}
	// Minority regions.
	if len(tg.Minorities) == 0 || ch.Stats.Minorities != len(tg.Minorities) || ch.Stats.Dialects != len(tg.Dialects) || ch.Stats.MinorityPct <= 0 {
		t.Fatalf("%d minority regions, stats %+v", len(tg.Minorities), ch.Stats)
	}
	for _, m := range tg.Minorities {
		row := co.Table[m.Country-1]
		if m.Name == "" || names[m.Name] || m.Culture == row.Culture || int(co.Country[m.Cell]) != m.Country || int(co.Culture[m.Cell]) != m.Culture {
			t.Fatalf("minority %+v in %s, which speaks culture %d", m, row.Name, row.Culture)
		}
		names[m.Name] = true
		if m.People <= 0 || m.Pct < 1.5 || m.Pct > 100 || !strings.Contains(m.Note, row.Name) {
			t.Fatalf("minority %+v", m)
		}
	}
	if os.Getenv("CHRONICLE_DUMP") != "" {
		for _, c := range tg.Countries[:min(10, n)] {
			fmt.Println("TONGUES", c.Text)
		}
		for _, d := range tg.Dialects {
			fmt.Println("DIALECT", d.ID, d.Name, int(d.Speakers), "|", d.Note)
		}
		for _, m := range tg.Minorities {
			fmt.Println("MINORITY", m.Name, m.Pct, "|", m.Note)
		}
		fmt.Printf("STATS %+v\n", ch.Stats)
	}
}
