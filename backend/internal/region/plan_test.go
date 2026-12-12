package region_test

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"planet/internal/region"
)

// Every town of a region has a street plan, shaped by its size and its
// ground: blocks inside the square, a market in the middle, walls with a
// gate for a town of some size, a quay and piers on the water, a bridge
// where a river runs through, and the same plan every time.
func TestTownsHaveStreetPlans(t *testing.T) {
	w, _, _ := coastWorld(t)
	plans, walled, onWater, bridged, castles := 0, 0, 0, 0, 0
	seen := map[string]bool{}
	for _, c := range w.Countries.Table {
		if plans >= 14 {
			break
		}
		r := build(t, w, region.Request{Lon: c.CapitalLon, Lat: c.CapitalLat, SizeKm: 400, Size: 512})
		for n, town := range r.Towns {
			if seen[town.Name] {
				continue
			}
			seen[town.Name] = true
			p, ok := r.Plan(n)
			if !ok {
				t.Fatalf("%s has no plan", town.Name)
			}
			plans++
			if p.Name != town.Name || p.Population != town.Population || p.SizeM < 300 || p.SizeM > 5000 || !strings.HasPrefix(p.Note, town.Name+" is ") {
				t.Fatalf("%s: %+v", town.Name, p)
			}
			in := func(q region.Point, slack float64) bool {
				return q[0] >= -slack && q[1] >= -slack && q[0] <= p.SizeM+slack && q[1] <= p.SizeM+slack
			}
			if len(p.Blocks) < 6 || len(p.Streets) == 0 || p.MarketM <= 0 || !in(p.Market, 0) {
				t.Fatalf("%s: %d blocks, %d streets, market %v", town.Name, len(p.Blocks), len(p.Streets), p.Market)
			}
			total := 0
			for _, b := range p.Blocks {
				total++
				if len(b.Points) < 3 || b.District == "" {
					t.Fatalf("%s: block %+v", town.Name, b)
				}
				// No block lies on the market square, and all lie on the plan.
				for _, q := range b.Points {
					if !in(q, 1) {
						t.Fatalf("%s: a block reaches off the plan at %v", town.Name, q)
					}
					if b.District != region.DistrictSuburb && math.Hypot(q[0]-p.Market[0], q[1]-p.Market[1]) < p.MarketM-1 {
						t.Fatalf("%s: a block stands on the market", town.Name)
					}
				}
			}
			sum := 0
			for _, c := range p.Districts {
				sum += c
			}
			if sum != total {
				t.Fatalf("%s: %d blocks, %d counted by district", town.Name, total, sum)
			}
			kinds := map[string]int{}
			for _, pl := range p.Places {
				kinds[pl.Kind]++
				if pl.Name == "" || !in(region.Point{pl.X, pl.Y}, 1) {
					t.Fatalf("%s: place %+v", town.Name, pl)
				}
			}
			if kinds["market"] != 1 || kinds["temple"] == 0 || kinds["bridge"] != len(p.Bridges) {
				t.Fatalf("%s: places %v, %d bridges", town.Name, kinds, len(p.Bridges))
			}
			if p.Walls != "" {
				walled++
				if len(p.Wall) == 0 || kinds["gate"] == 0 {
					t.Fatalf("%s is walled without a wall or a gate", town.Name)
				}
			} else if len(p.Wall) != 0 || len(p.Towers) != 0 {
				t.Fatalf("%s is open and has a wall", town.Name)
			}
			if p.Water != "" {
				onWater++
				if len(p.Shore) < 10 || len(p.Piers) == 0 || kinds["harbour"] != 1 || p.Districts[region.DistrictHarbour] == 0 {
					t.Fatalf("%s lies on the %s: %d shore points, %d piers, %v", town.Name, p.Water, len(p.Shore), len(p.Piers), p.Districts)
				}
			} else if len(p.Shore) != 0 || len(p.Piers) != 0 {
				t.Fatalf("%s has a shore and no water", town.Name)
			}
			if len(p.River) > 0 {
				bridged++
				if len(p.Bridges) == 0 || p.RiverM <= 0 {
					t.Fatalf("%s has a river and no bridge", town.Name)
				}
			}
			if town.Capital && kinds["keep"] != 1 {
				t.Fatalf("the capital %s has no palace", town.Name)
			}
			castles += kinds["keep"]
			// The same plan every time.
			again, _ := r.Plan(n)
			a, _ := json.Marshal(p)
			b, _ := json.Marshal(again)
			if string(a) != string(b) {
				t.Fatalf("%s got two plans", town.Name)
			}
			if os.Getenv("REGION_DUMP") != "" {
				t.Logf("%s (%.0f): %s %v", town.Name, town.Population, p.Note, p.Districts)
			}
		}
		if _, ok := r.Plan(len(r.Towns)); ok {
			t.Fatal("a plan for a town that is not there")
		}
	}
	if plans < 8 || walled == 0 || onWater == 0 || castles == 0 {
		t.Fatalf("%d plans: %d walled, %d on the water, %d with a river, %d castles", plans, walled, onWater, bridged, castles)
	}
	t.Logf("%d plans: %d walled, %d on the water, %d with a river", plans, walled, onWater, bridged)
}

// A town has one plan: it is laid out on the world's ground at the town, so
// a square of another size and another centre shows the very same streets.
func TestATownHasOnePlanInEveryRegion(t *testing.T) {
	w, _, _ := coastWorld(t)
	compared, onWater, rivers := 0, 0, 0
	for _, c := range w.Countries.Table {
		if compared >= 12 {
			break
		}
		near := build(t, w, region.Request{Lon: c.CapitalLon, Lat: c.CapitalLat, SizeKm: 400, Size: 512})
		wide := build(t, w, region.Request{Lon: c.CapitalLon + 0.8, Lat: c.CapitalLat - 0.6, SizeKm: 900, Size: 768})
		plans := map[int]string{}
		for n, town := range near.Towns {
			if p, ok := near.Plan(n); ok {
				b, _ := json.Marshal(p)
				plans[town.Site] = string(b)
			}
		}
		for n, town := range wide.Towns {
			want, ok := plans[town.Site]
			if !ok {
				continue
			}
			p, ok := wide.Plan(n)
			if !ok {
				t.Fatalf("%s has a plan in one region and none in the other", town.Name)
			}
			b, _ := json.Marshal(p)
			if string(b) != want {
				t.Fatalf("%s is laid out differently in a square of 900 km than in one of 400 km:\n%s\n%s", town.Name, want, b)
			}
			compared++
			if p.Water != "" {
				onWater++
			}
			if len(p.River) > 0 {
				rivers++
			}
		}
	}
	if compared < 4 || onWater == 0 {
		t.Fatalf("%d towns compared: %d on the water, %d on a river", compared, onWater, rivers)
	}
	t.Logf("%d towns compared: %d on the water, %d on a river", compared, onWater, rivers)
}
