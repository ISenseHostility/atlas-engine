// Package trade is the stage after countries that works out what the
// countries sell each other. Each country's land yields grain, timber, fish,
// ore, coal and salt; its people need each in proportion to their number.
// Where the land yields more than the people need there is a surplus to
// sell, and a gravity model sends it to the countries short of it: the more
// to near partners, and over the sea more cheaply than over land. Nothing
// later reads it, so it leaves the history as it was. From the trade it
// works out who is well off: see wealth.go.
package trade

import (
	"cmp"
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

const (
	// A km by sea costs this share of one over land, and every lane adds the
	// cost of loading and unloading.
	seaFactor = 0.35
	portKm    = 150.0
	// The gravity: trade between two partners falls with the cost between
	// them as 1 / (1 + (cost/reach)²).
	reachKm = 1500.0
	// A flow under this share of a good's world output is left out.
	minFlow = 0.05
	// Fishing grounds: sea at most this deep, beside a country's coast.
	shelfM = 200.0
)

type Stage struct{}

func (Stage) Name() string   { return "trade" }
func (Stage) Version() int   { return 2 }
func (Stage) Deps() []string { return []string{"erosion", "biomes", "habitability", "resources", "countries"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius"}
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	return Build(ctx, in.Get("erosion").(*world.Erosion), in.Get("biomes").(*world.Biomes),
		in.Get("habitability").(*world.Habitability), in.Get("resources").(*world.Resources),
		in.Get("countries").(*world.Countries), p.RadiusKm())
}

// Supply returns each country's share of the world's output of each good,
// by good and then by country id - 1; the countries' shares add up to 1
// where any of them yields the good.
func Supply(er *world.Erosion, bi *world.Biomes, ha *world.Habitability, rs *world.Resources, co *world.Countries) [][]float64 {
	g := grid.Get(co.Level)
	n := len(co.Table)
	out := make([][]float64, len(world.TradeGoods))
	for k := range out {
		out[k] = make([]float64, n)
	}
	forest := make([]bool, 256)
	for _, b := range bi.Table {
		if b.ID >= 0 && b.ID < 256 {
			name := strings.ToLower(b.Name)
			forest[b.ID] = strings.Contains(name, "forest") && !strings.Contains(name, "ice")
		}
	}
	sea := float64(er.SeaLevel)
	for i := 0; i < g.N; i++ {
		id := int(co.Country[i])
		if id == int(world.CountryWater) {
			// A shallow sea feeds the country whose coast it lies beside.
			if er.Ocean[i] == 0 || sea-float64(er.Elevation[i]) > shelfM {
				continue
			}
			for _, j := range g.Neighbors(i) {
				if c := int(co.Country[j]); c != int(world.CountryWater) && c != int(world.CountryUnclaimed) && c <= n {
					out[2][c-1]++
					break
				}
			}
			continue
		}
		if id == int(world.CountryUnclaimed) || id > n {
			continue
		}
		c := id - 1
		out[0][c] += float64(ha.Score[i]) * (0.5 + float64(rs.Soil[i]))
		if forest[bi.Biome[i]] {
			out[1][c]++
		}
		out[3][c] += float64(rs.Ore[i])
		out[4][c] += float64(rs.Coal[i])
		out[5][c] += float64(rs.Salt[i])
	}
	for _, s := range out {
		total := 0.0
		for _, v := range s {
			total += v
		}
		if total > 0 {
			for c := range s {
				s[c] /= total
			}
		}
	}
	return out
}

// edge is one way from a country to a neighbour in the trade network.
type edge struct {
	to   int // country index
	cost float64
	link int // index into the links
}

// Build works out the trade of a finished world.
func Build(ctx context.Context, er *world.Erosion, bi *world.Biomes, ha *world.Habitability, rs *world.Resources,
	co *world.Countries, radiusKm float64) (*world.Trade, error) {
	n := len(co.Table)
	out := &world.Trade{Flows: []world.TradeFlow{}, Links: []world.TradeLink{}, Countries: make([]world.CountryTrade, n)}
	out.Stats.TradedPct = map[string]float64{}
	for c := range out.Countries {
		out.Countries[c] = world.CountryTrade{ID: c + 1, Exports: []world.GoodAmount{}, Imports: []world.GoodAmount{}, Partners: []int{}}
	}
	g := grid.Get(co.Level)
	supply := Supply(er, bi, ha, rs, co)
	people := 0.0
	for _, c := range co.Table {
		people += c.Population
	}
	goodCount := len(world.TradeGoods)
	// What each country sells each other of each good, and what crosses each
	// on its way elsewhere: the wealth is worked out from them.
	var pair [][]float64
	transit := make([]float64, n)
	finish := func() (*world.Trade, error) {
		enrich(out, co, g, supply, people, pair, transit, radiusKm)
		return out, nil
	}
	if n < 2 {
		return finish()
	}

	// The network: roads between neighbours' capitals, and the sea lanes
	// between ports of different countries, the shortest for each pair.
	adj := make([][]edge, n)
	capital := func(c int) geo.Vec3 { return g.Pos[co.Table[c].Capital] }
	addLink := func(a, b int, sea bool, cost float64, pts [][2]float32) {
		for k, e := range adj[a] {
			if e.to == b {
				if cost >= e.cost {
					return
				}
				// A cheaper way between the same two: it replaces the other.
				l := &out.Links[e.link]
				l.Sea, l.Points = sea, pts
				adj[a][k].cost = cost
				for m, f := range adj[b] {
					if f.to == a {
						adj[b][m].cost = cost
					}
				}
				return
			}
		}
		out.Links = append(out.Links, world.TradeLink{A: a + 1, B: b + 1, Ends: [2]int{a + 1, b + 1}, Sea: sea, Points: pts})
		adj[a] = append(adj[a], edge{to: b, cost: cost, link: len(out.Links) - 1})
		adj[b] = append(adj[b], edge{to: a, cost: cost, link: len(out.Links) - 1})
	}
	for a, c := range co.Table {
		for _, nb := range c.Neighbours {
			b := nb - 1
			if b <= a || b >= n {
				continue
			}
			pa, pb := capital(a), capital(b)
			addLink(a, b, false, geo.Dist(pa, pb)*radiusKm, arc(pa, pb))
		}
	}
	for k, path := range co.LanePaths {
		if len(path) < 2 || k >= len(co.Lanes) {
			continue
		}
		a, b := int(co.Country[path[0]])-1, int(co.Country[path[len(path)-1]])-1
		if a == b || a < 0 || b < 0 || a >= n || b >= n {
			continue
		}
		km := 0.0
		for i := 1; i < len(path); i++ {
			km += geo.Dist(g.Pos[path[i-1]], g.Pos[path[i]]) * radiusKm
		}
		if a > b {
			a, b = b, a
		}
		addLink(a, b, true, km*seaFactor+portKm, co.Lanes[k].Points)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// The cheapest way between every two countries, and the legs it takes.
	cost := make([][]float64, n)
	prev := make([][]int, n) // the link the cheapest way arrives by, -1 at the start
	for s := range n {
		cost[s], prev[s] = dijkstra(adj, s)
	}

	if people <= 0 {
		return finish()
	}
	pair = make([][]float64, n)
	for c := range pair {
		pair[c] = make([]float64, n*goodCount)
	}
	exports := make([]map[string]float64, n)
	imports := make([]map[string]float64, n)
	partner := make([]map[int]float64, n)
	for c := range n {
		exports[c], imports[c], partner[c] = map[string]float64{}, map[string]float64{}, map[int]float64{}
	}
	linkGood := make([]map[string]float64, len(out.Links))
	for k := range linkGood {
		linkGood[k] = map[string]float64{}
	}
	seaVolume, allVolume := 0.0, 0.0

	for gi, good := range world.TradeGoods {
		// Surplus and need, in shares of the world's output.
		over, short := make([]float64, n), make([]float64, n)
		any := false
		for c := range n {
			d := supply[gi][c] - co.Table[c].Population/people
			if supply[gi][c] > 0 {
				any = true
			}
			if d > 0 {
				over[c] = d
			} else {
				short[c] = -d
			}
		}
		if !any {
			continue
		}
		flows := gravity(over, short, cost)
		traded := 0.0
		for i := range n {
			for j := range n {
				amount := 100 * flows[i][j]
				if amount < minFlow {
					continue
				}
				amount = math.Round(amount*100) / 100
				traded += amount
				out.Flows = append(out.Flows, world.TradeFlow{From: i + 1, To: j + 1, Good: good.Key, Amount: amount})
				exports[i][good.Key] += amount
				imports[j][good.Key] += amount
				partner[i][j+1] += amount
				partner[j][i+1] += amount
				pair[i][j*goodCount+gi] += amount
				// Every leg of the way carries it.
				sea := false
				for at := j; at != i; {
					k := prev[i][at]
					if k < 0 {
						break
					}
					l := &out.Links[k]
					l.Volume += amount
					linkGood[k][good.Key] += amount
					sea = sea || l.Sea
					if l.A-1 == at {
						at = l.B - 1
					} else {
						at = l.A - 1
					}
					if at != i {
						transit[at] += amount
					}
				}
				allVolume += amount
				if sea {
					seaVolume += amount
				}
			}
		}
		out.Stats.TradedPct[good.Key] = math.Round(traded*100) / 100
	}

	// Each leg's main good; legs nothing runs along are dropped.
	kept := out.Links[:0]
	for k, l := range out.Links {
		if l.Volume < minFlow {
			continue
		}
		best := 0.0
		for _, good := range world.TradeGoods {
			if v := linkGood[k][good.Key]; v > best {
				best, l.Good = v, good.Key
			}
		}
		l.Volume = math.Round(l.Volume*100) / 100
		kept = append(kept, l)
	}
	out.Links = kept

	for c := range n {
		t := &out.Countries[c]
		t.Exports, t.Imports = sorted(exports[c]), sorted(imports[c])
		for _, e := range t.Exports {
			t.Balance += e.Amount
		}
		for _, e := range t.Imports {
			t.Balance -= e.Amount
		}
		t.Balance = math.Round(t.Balance*100) / 100
		for id := range partner[c] {
			t.Partners = append(t.Partners, id)
		}
		slices.SortFunc(t.Partners, func(a, b int) int {
			if d := cmp.Compare(partner[c][b], partner[c][a]); d != 0 {
				return d
			}
			return cmp.Compare(a, b)
		})
		if len(t.Partners) > 5 {
			t.Partners = t.Partners[:5]
		}
	}
	out.Stats.Flows, out.Stats.Links = len(out.Flows), len(out.Links)
	if allVolume > 0 {
		out.Stats.SeaPct = math.Round(10000*seaVolume/allVolume) / 100
	}
	return finish()
}

// sorted lists the goods of a map, the most first.
func sorted(m map[string]float64) []world.GoodAmount {
	out := []world.GoodAmount{}
	for _, good := range world.TradeGoods {
		if v := m[good.Key]; v > 0 {
			out = append(out, world.GoodAmount{Good: good.Key, Amount: math.Round(v*100) / 100})
		}
	}
	slices.SortStableFunc(out, func(a, b world.GoodAmount) int { return cmp.Compare(b.Amount, a.Amount) })
	return out
}

// gravity shares the surpluses out among the countries short of the good:
// a doubly constrained gravity model, solved by iterative proportional
// fitting, so each seller sells about its surplus and each buyer buys about
// its need. Countries with no way between them do not trade.
func gravity(over, short []float64, cost [][]float64) [][]float64 {
	n := len(over)
	t := make([][]float64, n)
	for i := range n {
		t[i] = make([]float64, n)
		if over[i] <= 0 {
			continue
		}
		for j := range n {
			if short[j] <= 0 || i == j || math.IsInf(cost[i][j], 1) {
				continue
			}
			r := cost[i][j] / reachKm
			t[i][j] = over[i] * short[j] / (1 + r*r)
		}
	}
	for range 40 {
		for i := range n {
			sum := 0.0
			for j := range n {
				sum += t[i][j]
			}
			if sum > 0 {
				f := over[i] / sum
				for j := range n {
					t[i][j] *= f
				}
			}
		}
		for j := range n {
			sum := 0.0
			for i := range n {
				sum += t[i][j]
			}
			if sum > 0 {
				f := short[j] / sum
				for i := range n {
					t[i][j] *= f
				}
			}
		}
	}
	return t
}

// dijkstra finds the cheapest way from country s to every other, and the
// link each way arrives by (-1 for none).
func dijkstra(adj [][]edge, s int) ([]float64, []int) {
	n := len(adj)
	dist := make([]float64, n)
	prev := make([]int, n)
	done := make([]bool, n)
	for i := range dist {
		dist[i], prev[i] = math.Inf(1), -1
	}
	dist[s] = 0
	for {
		u := -1
		for i := range n {
			if !done[i] && !math.IsInf(dist[i], 1) && (u < 0 || dist[i] < dist[u]) {
				u = i
			}
		}
		if u < 0 {
			return dist, prev
		}
		done[u] = true
		for _, e := range adj[u] {
			if d := dist[u] + e.cost; d < dist[e.to] {
				dist[e.to], prev[e.to] = d, e.link
			}
		}
	}
}

// arc is the great circle from a to b as lon°, lat° points.
func arc(a, b geo.Vec3) [][2]float32 {
	const steps = 8
	pts := make([][2]float32, 0, steps+1)
	for k := 0; k <= steps; k++ {
		t := float64(k) / steps
		p := a.Scale(1 - t).Add(b.Scale(t)).Norm()
		lon, lat := geo.LonLat(p)
		pts = append(pts, [2]float32{float32(lon * 180 / math.Pi), float32(lat * 180 / math.Pi)})
	}
	return pts
}
