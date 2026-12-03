package countries

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/pq"
	"planet/internal/world"
)

// When a sea lane is weighed against the way by land, a km of road counts as
// this many km at sea.
const laneRoadWeight = 2.0

// buildLanes links the ports by sea and returns the lanes as lines, the same
// lanes as paths of cells (a harbour, the sea cells, the other harbour), and
// their length in km.
//
// One shortest-path sweep over the sea from every harbour at once splits the
// sea into the waters of each. Where the waters of two harbours touch, the
// shortest meeting gives the lane between them. The lanes are then built
// shortest first, and one is left out when the lanes already built and the
// roads, at laneRoadWeight times their km, connect its ends without too long
// a detour: roadStretch of the sea routes setting times its length. A setting
// of 0 builds none.
func buildLanes(l *land, s settings, out *world.Countries) ([]world.Road, [][]int32, float64) {
	g := l.g
	if !(s.sea > 0) {
		return nil, nil, 0
	}
	// The harbours, each once, in port order: two towns may share one.
	var harbours []int32
	harbourAt := map[int32]int32{}
	for _, p := range out.Ports {
		if _, ok := harbourAt[p.Cell]; !ok {
			harbourAt[p.Cell] = int32(len(harbours))
			harbours = append(harbours, p.Cell)
		}
	}
	if len(harbours) < 2 {
		return nil, nil, 0
	}

	owner := make([]int32, g.N)
	from := make([]int32, g.N) // the cell this one was reached from; a harbour for the first sea cell
	dist := make([]float64, g.N)
	for i := range owner {
		owner[i], from[i], dist[i] = -1, -1, math.Inf(1)
	}
	step := func(i int32, k int) float64 { return float64(g.Dist[int(g.NbrOff[i])+k]) * l.km }
	heap := pq.New(4096)
	reach := func(i, j int32, d float64, h int32) {
		if d < dist[j] || (d == dist[j] && h < owner[j]) {
			dist[j], owner[j], from[j] = d, h, i
			heap.Push(pq.Item{Key: d, Idx: j, Tag: h})
		}
	}
	for h, c := range harbours {
		for k, j := range g.Neighbors(int(c)) {
			if l.isSea(j) {
				reach(c, j, step(c, k), int32(h))
			}
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := it.Idx
		if it.Key != dist[i] || it.Tag != owner[i] {
			continue
		}
		for k, j := range g.Neighbors(int(i)) {
			if l.isSea(j) {
				reach(i, j, dist[i]+step(i, k), it.Tag)
			}
		}
	}

	// The shortest meeting of every pair of neighbouring waters: two sea
	// cells, or a harbour and the sea beside it. i lies on a's side, j on b's.
	best := map[[2]int32]link{}
	meet := func(i, j, a, b int32, km float64) {
		if a > b {
			a, b, i, j = b, a, j, i
		}
		key := [2]int32{a, b}
		if old, ok := best[key]; !ok || km < old.effort {
			best[key] = link{a: a, b: b, i: i, j: j, effort: km}
		}
	}
	for i := int32(0); i < int32(g.N); i++ {
		if owner[i] < 0 {
			continue
		}
		for k, j := range g.Neighbors(int(i)) {
			if j < i || owner[j] < 0 || owner[j] == owner[i] {
				continue
			}
			meet(i, j, owner[i], owner[j], dist[i]+dist[j]+step(i, k))
		}
	}
	for h, c := range harbours {
		for k, j := range g.Neighbors(int(c)) {
			if l.isSea(j) && owner[j] >= 0 && owner[j] != int32(h) {
				meet(c, j, int32(h), owner[j], step(c, k)+dist[j])
			}
		}
	}
	links := make([]link, 0, len(best))
	for _, lk := range best {
		links = append(links, lk)
	}
	sort.Slice(links, func(x, y int) bool {
		p, q := links[x], links[y]
		if p.effort != q.effort {
			return p.effort < q.effort
		}
		if p.a != q.a {
			return p.a < q.a
		}
		return p.b < q.b
	})

	// The way by land: the roads, cut into stretches between their ends,
	// their junctions and the harbours. Harbour h is node h.
	type hop struct {
		to int32
		km float64
	}
	node := map[int32]int32{}
	var net [][]hop
	nodeOf := func(c int32) int32 {
		if n, ok := node[c]; ok {
			return n
		}
		n := int32(len(net))
		node[c] = n
		net = append(net, nil)
		return n
	}
	for _, c := range harbours {
		nodeOf(c)
	}
	join := func(a, b int32, km float64) {
		net[a] = append(net[a], hop{b, km})
		net[b] = append(net[b], hop{a, km})
	}
	for _, path := range out.RoadPaths {
		if len(path) < 2 {
			continue
		}
		last, km := nodeOf(path[0]), 0.0
		for k := 1; k < len(path); k++ {
			km += geo.Dist(g.Pos[path[k-1]], g.Pos[path[k]]) * l.km
			if _, ok := harbourAt[path[k]]; ok || k == len(path)-1 {
				n := nodeOf(path[k])
				join(last, n, laneRoadWeight*km)
				last, km = n, 0
			}
		}
	}
	far := make([]float64, len(net))
	// along is the way from a to b by the roads and the lanes built so far,
	// or +Inf when it is over the limit.
	along := func(a, b int32, limit float64) float64 {
		for i := range far {
			far[i] = math.Inf(1)
		}
		far[a] = 0
		heap.Reset()
		heap.Push(pq.Item{Key: 0, Idx: a})
		for heap.Len() > 0 {
			it := heap.Pop()
			if it.Key != far[it.Idx] {
				continue
			}
			if it.Idx == b {
				return it.Key
			}
			for _, h := range net[it.Idx] {
				if d := it.Key + h.km; d < far[h.to] && d <= limit {
					far[h.to] = d
					heap.Push(pq.Item{Key: d, Idx: h.to})
				}
			}
		}
		return math.Inf(1)
	}

	stretch := roadStretch(s.sea)
	side := func(c int32) []int32 {
		var cells []int32
		for ; c >= 0; c = from[c] {
			cells = append(cells, c)
		}
		return cells
	}
	var paths [][]int32
	for _, lk := range links {
		if along(lk.a, lk.b, stretch*lk.effort) <= stretch*lk.effort {
			continue
		}
		join(lk.a, lk.b, lk.effort)
		path := side(lk.i)
		for x, y := 0, len(path)-1; x < y; x, y = x+1, y-1 {
			path[x], path[y] = path[y], path[x]
		}
		paths = append(paths, append(path, side(lk.j)...))
	}
	lanes, km := lines(l, paths)
	return lanes, paths, km
}
