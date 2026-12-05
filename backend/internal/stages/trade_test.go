package stages_test

import (
	"math"
	"testing"

	"planet/internal/stages/stagetest"
	"planet/internal/stages/trade"
	"planet/internal/world"
)

func TestTradeRunsFromSurplusToNeed(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "trade")
	tr := out["trade"].(*world.Trade)
	co := out["countries"].(*world.Countries)
	n := len(co.Table)
	if len(tr.Countries) != n {
		t.Fatalf("%d trade rows for %d countries", len(tr.Countries), n)
	}
	if len(tr.Flows) == 0 {
		t.Fatalf("no trade on a world of %d countries", n)
	}
	supply := trade.Supply(out["erosion"].(*world.Erosion), out["biomes"].(*world.Biomes),
		out["habitability"].(*world.Habitability), out["resources"].(*world.Resources), co)
	people := 0.0
	for _, c := range co.Table {
		people += c.Population
	}
	goods := map[string]int{}
	for k, g := range world.TradeGoods {
		goods[g.Key] = k
	}
	sold := map[string]float64{}
	for _, f := range tr.Flows {
		if f.From == f.To || f.From < 1 || f.To < 1 || f.From > n || f.To > n {
			t.Fatalf("a flow from %d to %d", f.From, f.To)
		}
		k, ok := goods[f.Good]
		if !ok {
			t.Fatalf("an unknown good %q", f.Good)
		}
		// Sellers have more than their people need; buyers less.
		share := co.Table[f.From-1].Population / people
		if supply[k][f.From-1] <= share {
			t.Errorf("%s sells %s without a surplus", co.Table[f.From-1].Name, f.Good)
		}
		if supply[k][f.To-1] >= co.Table[f.To-1].Population/people {
			t.Errorf("%s buys %s it has enough of", co.Table[f.To-1].Name, f.Good)
		}
		sold[f.Good] += f.Amount
	}
	for good, v := range sold {
		if math.Abs(v-tr.Stats.TradedPct[good]) > 0.5 {
			t.Errorf("%s: flows add to %.2f%%, stats say %.2f%%", good, v, tr.Stats.TradedPct[good])
		}
	}
	for _, l := range tr.Links {
		if l.A == l.B || len(l.Points) < 2 || l.Volume <= 0 || l.Good == "" {
			t.Fatalf("a bad leg: %+v", l)
		}
	}
	for c, ct := range tr.Countries {
		sum := 0.0
		for _, e := range ct.Exports {
			sum += e.Amount
		}
		for _, e := range ct.Imports {
			sum -= e.Amount
		}
		if math.Abs(sum-ct.Balance) > 0.05 {
			t.Errorf("country %d: balance %.2f, goods %.2f", c+1, ct.Balance, sum)
		}
	}
}

func TestWealthFollowsTheLandAndTheTrade(t *testing.T) {
	out := stagetest.Run(t, stagetest.Small(), "trade")
	tr := out["trade"].(*world.Trade)
	co := out["countries"].(*world.Countries)
	n := len(co.Table)

	// The index has the world's mean at about 100, weighed by people.
	people, sum := 0.0, 0.0
	for c, ct := range tr.Countries {
		pop := co.Table[c].Population
		if pop > 0 && (ct.Wealth < 15 || ct.Wealth > world.WealthMax) {
			t.Errorf("%s: wealth %.0f is out of bounds", co.Table[c].Name, ct.Wealth)
		}
		people += pop
		sum += pop * ct.Wealth
	}
	if mean := sum / people; mean < 85 || mean > 115 {
		t.Errorf("the world's mean wealth is %.1f, want about 100", mean)
	}
	if tr.Stats.Richest < 1 || tr.Stats.Poorest < 1 ||
		tr.Countries[tr.Stats.Richest-1].Wealth < tr.Countries[tr.Stats.Poorest-1].Wealth {
		t.Errorf("richest %d and poorest %d do not fit the table", tr.Stats.Richest, tr.Stats.Poorest)
	}
	if tr.Countries[tr.Stats.Richest-1].Wealth == tr.Countries[tr.Stats.Poorest-1].Wealth {
		t.Error("every country is as rich as every other")
	}

	// One row per town, by site; a town is never poorer than its country.
	if len(tr.Towns) != n+len(co.Cities) {
		t.Fatalf("%d town rows for %d capitals and %d cities", len(tr.Towns), n, len(co.Cities))
	}
	hubs, busiest, quietHub := 0, 0.0, math.Inf(1)
	for s, town := range tr.Towns {
		if town.Site != s || town.Capital != (s < n) {
			t.Fatalf("town %d: %+v", s, town)
		}
		if s < n && town.Name != co.Table[s].CapitalName {
			t.Fatalf("site %d is %q, the capital is %q", s, town.Name, co.Table[s].CapitalName)
		}
		if town.Country >= 1 && town.Wealth < tr.Countries[town.Country-1].Wealth {
			t.Errorf("%s (%.0f) is poorer than its country (%.0f)", town.Name, town.Wealth, tr.Countries[town.Country-1].Wealth)
		}
		busiest = math.Max(busiest, town.Traffic)
		if town.Hub {
			hubs++
			quietHub = math.Min(quietHub, town.Traffic)
		}
	}
	if hubs == 0 || hubs != tr.Stats.Hubs {
		t.Fatalf("%d hubs, stats say %d", hubs, tr.Stats.Hubs)
	}
	for _, town := range tr.Towns {
		if !town.Hub && town.Traffic > quietHub {
			t.Errorf("%s carries %.2f and is no hub, yet a hub carries %.2f", town.Name, town.Traffic, quietHub)
		}
		if town.Traffic > 0 && town.Good == "" {
			t.Errorf("%s carries goods but names none", town.Name)
		}
	}
	// Goods that cross a border pass through some town that is not a capital.
	passed := 0
	for _, town := range tr.Towns[n:] {
		if town.Traffic > 0 {
			passed++
		}
	}
	if passed == 0 {
		t.Error("no town but the capitals sees any trade")
	}

	// The layer: nothing on water, the country's index at least on its land.
	if len(tr.Wealth) != len(co.Country) || tr.Level != co.Level {
		t.Fatalf("a wealth layer of %d cells at level %d for %d cells at level %d", len(tr.Wealth), tr.Level, len(co.Country), co.Level)
	}
	for i, c := range co.Country {
		w := float64(tr.Wealth[i])
		switch {
		case c == world.CountryWater || c == world.CountryUnclaimed:
			if w != 0 {
				t.Fatalf("cell %d is not in a country and has wealth %.0f", i, w)
			}
		case w < tr.Countries[c-1].Wealth-0.01:
			t.Fatalf("cell %d of %s has wealth %.1f, under the country's %.0f", i, co.Table[c-1].Name, w, tr.Countries[c-1].Wealth)
		}
	}
}

func TestWealthIsTheSameEveryTime(t *testing.T) {
	// The first pass is the trade of open borders, which Build works out alone.
	a := stagetest.Run(t, stagetest.Small(), "trade1")["trade1"].(*world.Trade)
	p := stagetest.Small()
	out := stagetest.Run(t, p, "countries")
	b, err := trade.Build(t.Context(), out["erosion"].(*world.Erosion), out["biomes"].(*world.Biomes),
		out["habitability"].(*world.Habitability), out["resources"].(*world.Resources), out["countries"].(*world.Countries), p.RadiusKm())
	if err != nil {
		t.Fatal(err)
	}
	for s := range a.Towns {
		if a.Towns[s] != b.Towns[s] {
			t.Fatalf("town %d differs between two runs: %+v and %+v", s, a.Towns[s], b.Towns[s])
		}
	}
}

// between adds up what two countries sell each other, by their ids.
func between(tr *world.Trade, a, b int) float64 {
	sum := 0.0
	for _, f := range tr.Flows {
		if (f.From == a && f.To == b) || (f.From == b && f.To == a) {
			sum += f.Amount
		}
	}
	return sum
}

// Two neighbours that trade much are set against each other by hand: they
// trade far less, the road between them closes, and both still sell what
// they have over.
func TestRivalsTradeLessAndTheirRoadCloses(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "trade1")
	open := out["trade1"].(*world.Trade)
	co := out["countries"].(*world.Countries)
	// The neighbours joined by a road that trade the most with each other.
	a, b, most := 0, 0, 0.0
	for _, l := range open.Links {
		if l.Sea {
			continue
		}
		if v := between(open, l.Ends[0], l.Ends[1]); v > most {
			a, b, most = l.Ends[0], l.Ends[1], v
		}
	}
	if a == 0 {
		t.Skip("no two neighbours trade over a road on this world")
	}
	dip := &world.Diplomacy{
		Relations: []world.Relation{{A: a, B: b, Score: -80, Kind: world.RelationRival}},
		Disputes:  []world.Dispute{{ID: 1, Holder: a, Claimant: b, Name: "Old Ford"}},
	}
	build := func(d *world.Diplomacy) *world.Trade {
		tr, err := trade.BuildUnder(t.Context(), out["erosion"].(*world.Erosion), out["biomes"].(*world.Biomes),
			out["habitability"].(*world.Habitability), out["resources"].(*world.Resources), co, d, p.RadiusKm())
		if err != nil {
			t.Fatal(err)
		}
		return tr
	}
	shut := build(dip)
	if got := between(shut, a, b); got > 0.6*most {
		t.Errorf("%s and %s traded %.2f with open borders and %.2f as rivals", co.Table[a-1].Name, co.Table[b-1].Name, most, got)
	}
	if len(shut.Closed) != 1 || shut.Closed[0].Ends != [2]int{a, b} || shut.Closed[0].Over != "Old Ford" || len(shut.Closed[0].Points) < 2 {
		t.Fatalf("closed roads: %+v", shut.Closed)
	}
	for _, l := range shut.Links {
		if !l.Sea && l.Ends == [2]int{a, b} {
			t.Errorf("goods still run along the closed road: %+v", l)
		}
	}
	ca, cb := shut.Countries[a-1], shut.Countries[b-1]
	if len(ca.Shunned) != 1 || ca.Shunned[0] != b || len(cb.Shunned) != 1 || cb.Shunned[0] != a || len(ca.Closed) != 1 || ca.Closed[0] != b || len(cb.Closed) != 1 || cb.Closed[0] != a {
		t.Errorf("the two do not name each other: %+v and %+v", ca, cb)
	}
	if shut.Stats.Rivalries != 1 || shut.Stats.ClosedRoads != 1 {
		t.Errorf("stats: %+v", shut.Stats)
	}
	// What they do not sell each other they sell elsewhere: the world trades about as much as before.
	for _, g := range world.TradeGoods {
		if was, is := open.Stats.TradedPct[g.Key], shut.Stats.TradedPct[g.Key]; was > 1 && (is < 0.85*was || is > 1.15*was) {
			t.Errorf("%s: %.2f%% of the world's output crossed a border, now %.2f%%", g.Key, was, is)
		}
	}
	// A quarrel changes the trade; none leaves it as it was, and so does one between strangers to the world.
	same := build(&world.Diplomacy{})
	far := build(&world.Diplomacy{Relations: []world.Relation{{A: 0, B: 999, Kind: world.RelationRival}}})
	for _, tr := range []*world.Trade{same, far} {
		if len(tr.Flows) != len(open.Flows) || len(tr.Closed) != 0 || tr.Stats.DetourPct != 0 {
			t.Fatalf("a diplomacy of nothing changed the trade: %d flows for %d, %+v", len(tr.Flows), len(open.Flows), tr.Stats)
		}
		for k := range tr.Flows {
			if tr.Flows[k] != open.Flows[k] {
				t.Fatalf("flow %d: %+v, with open borders %+v", k, tr.Flows[k], open.Flows[k])
			}
		}
	}
	// Goods that kept going the same way are not said to go round; some now do, or the two had no one between them.
	round := 0
	for _, f := range shut.Flows {
		if f.Round {
			round++
		}
	}
	if (round > 0) != (shut.Stats.DetourPct > 0) {
		t.Errorf("%d flows go round, %.2f%% of the volume", round, shut.Stats.DetourPct)
	}
}

// The trade of today reads the diplomacy the chronicle wrote: it counts the
// same rivals, closes roads only where land is disputed, and the rivals of
// the world trade less with each other than with every border open.
func TestTradeReadsTheDiplomacy(t *testing.T) {
	out := stagetest.Run(t, stagetest.Small(), "trade")
	open, now := out["trade1"].(*world.Trade), out["trade"].(*world.Trade)
	ch := out["chronicle"].(*world.Chronicle)
	co := out["countries"].(*world.Countries)
	if open.Diplomatic || !now.Diplomatic {
		t.Fatalf("the first pass is diplomatic: %v, the second: %v", open.Diplomatic, now.Diplomatic)
	}
	if len(open.Closed) != 0 || open.Stats.Rivalries != 0 || open.Stats.DetourPct != 0 {
		t.Fatalf("the trade of open borders knows of quarrels: %+v", open.Stats)
	}
	rivals := map[[2]int]bool{}
	for _, r := range ch.Diplomacy.Relations {
		if r.Kind == world.RelationRival {
			rivals[[2]int{r.A, r.B}] = true
		}
	}
	if now.Stats.Rivalries != len(rivals) {
		t.Errorf("%d rivalries in the trade, %d in the chronicle", now.Stats.Rivalries, len(rivals))
	}
	disputed := map[[2]int]bool{}
	for _, q := range ch.Diplomacy.Disputes {
		disputed[[2]int{min(q.Holder, q.Claimant), max(q.Holder, q.Claimant)}] = true
	}
	for _, c := range now.Closed {
		if !disputed[c.Ends] || c.Over == "" {
			t.Errorf("a road is closed where no land is disputed: %+v", c)
		}
		neighbours := false
		for _, nb := range co.Table[c.Ends[0]-1].Neighbours {
			neighbours = neighbours || nb == c.Ends[1]
		}
		if !neighbours {
			t.Errorf("a road is closed between countries that do not touch: %+v", c)
		}
	}
	if now.Stats.ClosedRoads != len(now.Closed) {
		t.Errorf("%d closed roads counted, %d listed", now.Stats.ClosedRoads, len(now.Closed))
	}
	for _, l := range now.Links {
		for _, c := range now.Closed {
			if !l.Sea && l.Ends == c.Ends {
				t.Errorf("goods run along the closed road %+v", c)
			}
		}
	}
	was, is := 0.0, 0.0
	for pair := range rivals {
		was += between(open, pair[0], pair[1])
		is += between(now, pair[0], pair[1])
	}
	if len(rivals) == 0 || len(ch.Diplomacy.Disputes) == 0 {
		t.Fatalf("the small world has %d rivalries and %d disputes: nothing is put to the test", len(rivals), len(ch.Diplomacy.Disputes))
	}
	if was > 0 && is >= was {
		t.Errorf("rivals traded %.2f with open borders and %.2f today", was, is)
	}
	t.Logf("%d rivalries, %d roads closed, rivals' trade %.2f -> %.2f, %.1f%% of the volume goes round", len(rivals), len(now.Closed), was, is, now.Stats.DetourPct)
	// Each country names its rivals and its closed roads as the lists do.
	for _, c := range now.Countries {
		for _, o := range c.Shunned {
			if !rivals[[2]int{min(c.ID, o), max(c.ID, o)}] {
				t.Errorf("country %d shuns %d, which is no rival", c.ID, o)
			}
		}
		for _, o := range c.Closed {
			if !disputed[[2]int{min(c.ID, o), max(c.ID, o)}] {
				t.Errorf("country %d has a closed road to %d without a dispute", c.ID, o)
			}
		}
	}
	// Every flow is still between two countries of the world, and the wealth is in bounds.
	for _, c := range now.Countries {
		if c.Wealth != 0 && (c.Wealth < 15 || c.Wealth > world.WealthMax) {
			t.Errorf("country %d has wealth %.0f", c.ID, c.Wealth)
		}
	}
}
