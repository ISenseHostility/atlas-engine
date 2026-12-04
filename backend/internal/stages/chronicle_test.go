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
		if strings.Contains(d.Text, "never recovered") || strings.Contains(d.Text, "broke away from") || strings.Contains(d.Text, "did not outlast") {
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
	// Turning the setting up adds disasters and moves none.
	at := map[[3]int]bool{}
	for _, d := range many.Disasters {
		at[[3]int{d.Era, d.Province, d.YearsAgo}] = true
	}
	for _, d := range some.Disasters {
		if !at[[3]int{d.Era, d.Province, d.YearsAgo}] {
			t.Fatalf("the %s at %s, %d years ago, is gone at a higher setting", d.Kind, d.Town, d.YearsAgo)
		}
	}
	// The lineage and the holy places do not turn on it, and nothing upstream is drawn again.
	if len(none.Lineage) != len(some.Lineage) || none.Lineage[0].Text != some.Lineage[0].Text || len(none.Holy) != len(some.Holy) {
		t.Fatal("the lineage or the holy places changed with the disasters")
	}
	got := keysChanged(t, "disasters", 0.9)
	if len(got) != 1 || !got["chronicle"] {
		t.Fatalf("disasters changed the keys of %v", got)
	}
}
