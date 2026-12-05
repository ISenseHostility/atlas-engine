package trade

import (
	"cmp"
	"math"
	"slices"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pq"
	"planet/internal/world"
)

// Wealth: who the trade makes rich. A country is as well off as what its
// land yields per head, plus a merchant's margin on what it sells and buys
// and a larger one on what only passes through it. A town is richer than its
// country when it is the capital, has a harbour, or stands on the way the
// goods take: the towns the most goods pass through are the hubs.

const (
	// The margins, as shares of the goods' worth.
	marginOwn     = 0.25
	marginTransit = 0.5
	// The index spreads less widely than the raw figures, and stays in bounds.
	wealthCurve           = 0.6
	wealthLow, wealthHigh = 15.0, 600.0
	// What a town has over its country: for being the capital, for a
	// harbour, and for its share of the busiest town's traffic.
	capitalPremium = 0.15
	portPremium    = 0.10
	trafficPremium = 0.9
	// A town's wealth spreads this many rings of cells into the land around
	// it, each ring keeping this share of the one before.
	spreadRings = 6
	spreadKeep  = 0.7
	// A hub is one of the busiest towns: at least this share of the busiest
	// one's traffic, and among the first one in hubEvery towns (three at least).
	hubShare = 0.15
	hubEvery = 12
	// Goods count in full at a town they pass through, and by this share at
	// the capitals they set out from and arrive at: a hub is a crossroads.
	endShare = 0.5
)

// hop is one step over the roads and the sea lanes, between two nodes.
type hop struct {
	to   int32
	cost float64
}

// enrich fills in the wealth of the countries, the towns and the land.
// supply is each country's share of each good's world output, people the
// world's head count, pair what each country sells each other of each good
// ([from][to*goods+good], percent of the good's world output; nil for no
// trade) and transit what passes through each country on its way elsewhere.
// st is the diplomacy the goods travel under.
func enrich(out *world.Trade, co *world.Countries, g *grid.Grid, supply [][]float64, people float64,
	pair [][]float64, transit []float64, radiusKm float64, st *standing) {
	n := len(co.Table)
	goods := len(world.TradeGoods)
	out.Level = co.Level
	out.Wealth = make([]float32, g.N)
	out.Towns = []world.TownTrade{}

	// The countries: an index with the world's mean at 100.
	index := make([]float64, n)
	yielded := 0
	for gi := range supply {
		for _, v := range supply[gi] {
			if v > 0 {
				yielded++
				break
			}
		}
	}
	mean := 0.0
	for c := range n {
		share := 0.0
		if people > 0 {
			share = co.Table[c].Population / people
		}
		if share <= 0 || yielded == 0 {
			continue
		}
		worth := 0.0
		for gi := range supply {
			worth += supply[gi][c]
		}
		moved := 0.0
		for _, e := range out.Countries[c].Exports {
			moved += e.Amount
		}
		for _, e := range out.Countries[c].Imports {
			moved += e.Amount
		}
		worth += marginOwn*moved/100 + marginTransit*transit[c]/100
		index[c] = math.Pow(worth/(float64(yielded)*share), wealthCurve)
		mean += share * index[c]
	}
	rich, poor := -1, -1
	for c := range n {
		if index[c] <= 0 || mean <= 0 {
			index[c] = 0
			continue
		}
		index[c] = math.Round(math.Min(wealthHigh, math.Max(wealthLow, 100*index[c]/mean)))
		if rich < 0 || index[c] > index[rich] {
			rich = c
		}
		if poor < 0 || index[c] < index[poor] {
			poor = c
		}
		out.Countries[c].Wealth = index[c]
		out.Countries[c].Transit = math.Round(transit[c]*100) / 100
	}
	out.Stats.Richest, out.Stats.Poorest = rich+1, poor+1

	// The towns, by site: the capitals in table order, then the cities.
	sites := n + len(co.Cities)
	if sites == 0 {
		return
	}
	cellOf := func(site int) int32 {
		if site < n {
			return co.Table[site].Capital
		}
		return co.Cities[site-n].Cell
	}
	port := make([]bool, sites)
	for _, p := range co.Ports {
		if p.Site >= 0 && p.Site < sites {
			port[p.Site] = true
		}
	}
	carried := townTraffic(co, g, pair, radiusKm, sites, cellOf, st)
	traffic := make([]float64, sites)
	busiest := 0.0
	for s := range sites {
		for gi := range goods {
			traffic[s] += carried[s*goods+gi]
		}
		busiest = math.Max(busiest, traffic[s])
	}
	order := make([]int, sites)
	for s := range order {
		order[s] = s
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(traffic[b], traffic[a]) })
	hub := make([]bool, sites)
	most := max(3, (sites+hubEvery-1)/hubEvery)
	for k, s := range order {
		if k == most || traffic[s] <= 0 || traffic[s] < hubShare*busiest {
			break
		}
		hub[s] = true
		out.Stats.Hubs++
	}
	for s := range sites {
		t := world.TownTrade{Site: s, Capital: s < n, Port: port[s], Hub: hub[s], Traffic: math.Round(traffic[s]*100) / 100}
		home := 0.0
		if s < n {
			c := co.Table[s]
			t.Country, t.Name, t.Lon, t.Lat = c.ID, c.CapitalName, c.CapitalLon, c.CapitalLat
			home = index[s]
		} else {
			c := co.Cities[s-n]
			t.Country, t.Name, t.Lon, t.Lat = c.Country, c.Name, c.Lon, c.Lat
			if c.Country >= 1 && c.Country <= n {
				home = index[c.Country-1]
			}
		}
		best := 0.0
		for gi, good := range world.TradeGoods {
			if v := carried[s*goods+gi]; v > best {
				best, t.Good = v, good.Key
			}
		}
		premium := 0.0
		if t.Capital {
			premium += capitalPremium
		}
		if t.Port {
			premium += portPremium
		}
		if busiest > 0 {
			premium += trafficPremium * math.Sqrt(traffic[s]/busiest)
		}
		t.Wealth = math.Round(home * (1 + premium))
		out.Towns = append(out.Towns, t)

		// Its wealth spreads into the land around it.
		if home <= 0 || premium <= 0 {
			continue
		}
		seen := map[int32]bool{cellOf(s): true}
		ring := []int32{cellOf(s)}
		keep := 1.0
		for d := 0; d <= spreadRings && len(ring) > 0; d++ {
			var next []int32
			for _, i := range ring {
				if id := int(co.Country[i]); id >= 1 && id <= n {
					if v := float32(index[id-1] * (1 + premium*keep)); v > out.Wealth[i] {
						out.Wealth[i] = v
					}
				}
				for _, j := range g.Neighbors(int(i)) {
					if !seen[j] && co.Country[j] != world.CountryWater {
						seen[j] = true
						next = append(next, j)
					}
				}
			}
			ring, keep = next, keep*spreadKeep
		}
	}
	// The rest of each country's land is as well off as the country.
	for i, c := range co.Country {
		if id := int(c); id >= 1 && id <= n && c != world.CountryUnclaimed {
			if v := float32(index[id-1]); v > out.Wealth[i] {
				out.Wealth[i] = v
			}
		}
	}
}

// townTraffic sends what each country sells each other over the roads and
// the sea lanes, from capital to capital by the cheapest way, and adds up
// what passes through every town: [site*goods+good], in percent of the
// good's world output. The two capitals at the ends count endShare of it.
// Where no way links two capitals the goods are counted at those two alone.
// Under a diplomacy no road crosses a border that a quarrel has closed, and
// a seller's goods keep off the land of its rivals: what it still sells a
// rival is counted at the two capitals.
func townTraffic(co *world.Countries, g *grid.Grid, pair [][]float64, radiusKm float64, sites int, cellOf func(int) int32, st *standing) []float64 {
	n := len(co.Table)
	goods := len(world.TradeGoods)
	carried := make([]float64, sites*goods)
	if pair == nil {
		return carried
	}

	// The net of roads and lanes, cell by cell.
	node := map[int32]int32{}
	var adj [][]hop
	at := func(cell int32) int32 {
		k, ok := node[cell]
		if !ok {
			k = int32(len(adj))
			node[cell] = k
			adj = append(adj, nil)
		}
		return k
	}
	// The country a cell lies in, from 0; -1 for the sea and for no one's land.
	landOf := func(cell int32) int {
		if id := int(co.Country[cell]); id >= 1 && id <= n {
			return id - 1
		}
		return -1
	}
	guarded := st != nil && st.any()
	lay := func(paths [][]int32, sea bool) {
		for _, path := range paths {
			for k := 1; k < len(path); k++ {
				// A road does not cross a border that is closed.
				if guarded && !sea {
					if a, b := landOf(path[k-1]), landOf(path[k]); a >= 0 && b >= 0 && a != b {
						if _, shut := st.closedOver(a, b); shut {
							continue
						}
					}
				}
				cost := geo.Dist(g.Pos[path[k-1]], g.Pos[path[k]]) * radiusKm
				if sea {
					cost *= seaFactor
					// Loading at one end and unloading at the other.
					if k == 1 {
						cost += portKm / 2
					}
					if k == len(path)-1 {
						cost += portKm / 2
					}
				}
				a, b := at(path[k-1]), at(path[k])
				adj[a] = append(adj[a], hop{b, cost})
				adj[b] = append(adj[b], hop{a, cost})
			}
		}
	}
	lay(co.RoadPaths, false)
	lay(co.LanePaths, true)
	town := make([]int32, len(adj)) // the site standing on a node, -1 for none
	for k := range town {
		town[k] = -1
	}
	// The country each node lies in, to keep a seller's goods off its rivals' land.
	var land []int
	if guarded {
		land = make([]int, len(adj))
		for cell, k := range node {
			land[k] = landOf(cell)
		}
	}
	for s := sites - 1; s >= 0; s-- {
		if k, ok := node[cellOf(s)]; ok {
			town[k] = int32(s)
		}
	}

	dist := make([]float64, len(adj))
	prev := make([]int32, len(adj))
	heap := pq.New(1024)
	for i := range n {
		sells := false
		for _, v := range pair[i] {
			if v > 0 {
				sells = true
				break
			}
		}
		if !sells {
			continue
		}
		from, linked := node[cellOf(i)]
		if linked {
			for k := range dist {
				dist[k], prev[k] = math.Inf(1), -1
			}
			dist[from] = 0
			heap.Push(pq.Item{Key: 0, Idx: from})
			for heap.Len() > 0 {
				it := heap.Pop()
				if it.Key != dist[it.Idx] {
					continue
				}
				for _, e := range adj[it.Idx] {
					if land != nil && st.rivals(i, land[e.to]) {
						continue
					}
					if d := it.Key + e.cost; d < dist[e.to] {
						dist[e.to], prev[e.to] = d, it.Idx
						heap.Push(pq.Item{Key: d, Idx: e.to})
					}
				}
			}
		}
		for j := range n {
			amounts := pair[i][j*goods : (j+1)*goods]
			any := false
			for _, v := range amounts {
				any = any || v > 0
			}
			if !any {
				continue
			}
			credit := func(site int, share float64) {
				for gi, v := range amounts {
					carried[site*goods+gi] += share * v
				}
			}
			credit(i, endShare)
			credit(j, endShare)
			to, ok := node[cellOf(j)]
			if !linked || !ok || math.IsInf(dist[to], 1) {
				continue
			}
			for k := prev[to]; k >= 0 && k != from; k = prev[k] {
				if s := town[k]; s >= 0 && int(s) != i && int(s) != j {
					credit(int(s), 1)
				}
			}
		}
	}
	return carried
}
