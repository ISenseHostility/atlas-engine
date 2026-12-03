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
