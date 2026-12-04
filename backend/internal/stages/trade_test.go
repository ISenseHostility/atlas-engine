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
	a := stagetest.Run(t, stagetest.Small(), "trade")["trade"].(*world.Trade)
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
