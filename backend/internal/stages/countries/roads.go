package countries

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/pq"
	"planet/internal/vector"
	"planet/internal/world"
)

// What a road pays for the ground it crosses, in the terms of stepCost. Roads
// keep to low, good land and follow valleys, and a bridge costs far less than
// a river costs a border. These are fixed: tuning where borders settle should
// not move the roads.
var roadGround = settings{mountain: 1.5, river: 0.25, wasteland: 0.5, riverTravel: 0.5}

// roadStretch turns the road setting into how much of a detour the network
// may ask for before a direct road is built: 5 times the direct way when the
// setting is near 0 (trunk roads only), no detour at all at 1.
func roadStretch(density float64) float64 {
	d := clamp01(density)
	return 1 + 4*(1-d)*(1-d)
}

type link struct {
	a, b   int32 // settlements, a < b
	i, j   int32 // the two cells where their surroundings meet
	effort float64
}

// buildRoads links the capitals and cities by road, finds the ports (see
// findPorts) and lays a spur of road from each port town to its harbour. It
// returns the network as lines, the same stretches as paths of cells, and its
// length in km.
func buildRoads(l *land, s settings, out *world.Countries) ([]world.Road, [][]int32, float64) {
	steps := roadSteps(l, s, siteCells(out))
	var spurs [][2]int32
	out.Ports, spurs = findPorts(l, s, out, steps)
	out.Stats.Ports = len(out.Ports)
	laid := make(map[[2]int32]bool, len(steps))
	for _, st := range steps {
		laid[st] = true
	}
	for _, st := range spurs {
		if !laid[st] {
			laid[st] = true
			steps = append(steps, st)
		}
	}
	paths := vector.Chain(steps)
	roads, km := lines(l, paths)
	return roads, paths, km
}

// lines turns paths of cells into smoothed lines in lon/lat degrees, and
// gives their length in km, measured along the cells.
func lines(l *land, paths [][]int32) ([]world.Road, float64) {
	g := l.g
	const deg = 180 / math.Pi
	var roads []world.Road
	km := 0.0
	for _, path := range paths {
		pts := make([]geo.Vec3, len(path))
		for k, c := range path {
			pts[k] = g.Pos[c]
		}
		km += vector.LengthKm(pts, l.km)
		pts = vector.Simplify(vector.Smooth(pts), 0.08*g.Spacing)
		road := world.Road{Points: make([][2]float32, len(pts))}
		for k, p := range pts {
			lon, lat := geo.LonLat(p)
			road.Points[k] = [2]float32{float32(lon * deg), float32(lat * deg)}
		}
		roads = append(roads, road)
	}
	return roads, math.Round(km)
}

// roadSteps works out the road network between the given settlements, as
// steps between neighbouring cells, each listed once.
//
// One shortest-path sweep from every settlement at once splits the land into
// the surroundings of each. Where two surroundings touch, the cheapest
// meeting point gives the road between those two settlements. The roads are
// then built cheapest first, and one is left out when the roads already built
// connect its ends without too long a detour. Roads never cross water.
func roadSteps(l *land, s settings, sites []int32) [][2]int32 {
	g := l.g
	if !(s.roads > 0) || len(sites) < 2 {
		return nil
	}

	owner := make([]int32, g.N)
	from := make([]int32, g.N) // the cell this one was reached from
	effort := make([]float64, g.N)
	for i := range owner {
		owner[i], from[i], effort[i] = -1, -1, math.Inf(1)
	}
	heap := pq.New(4096)
	for k, c := range sites {
		if owner[c] < 0 && !l.water[c] {
			owner[c], effort[c] = int32(k), 0
			heap.Push(pq.Item{Key: 0, Idx: c, Tag: int32(k)})
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := it.Idx
		if it.Key != effort[i] || it.Tag != owner[i] {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if l.water[j] {
				continue
			}
			e := effort[i] + stepCost(l, roadGround, i, j, float64(g.Dist[o+k])*l.km)
			if e < effort[j] || (e == effort[j] && it.Tag < owner[j]) {
				effort[j], owner[j], from[j] = e, it.Tag, i
				heap.Push(pq.Item{Key: e, Idx: j, Tag: it.Tag})
			}
		}
	}

	// The cheapest meeting of every pair of neighbouring surroundings.
	best := map[[2]int32]link{}
	for i := int32(0); i < int32(g.N); i++ {
		if owner[i] < 0 {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if j < i || owner[j] < 0 || owner[j] == owner[i] {
				continue
			}
			d := float64(g.Dist[o+k]) * l.km
			e := effort[i] + effort[j] + math.Min(stepCost(l, roadGround, i, j, d), stepCost(l, roadGround, j, i, d))
			key := [2]int32{min(owner[i], owner[j]), max(owner[i], owner[j])}
			if old, ok := best[key]; !ok || e < old.effort {
				best[key] = link{a: key[0], b: key[1], i: i, j: j, effort: e}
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

	// Build cheapest first; skip a road the network already stands in for.
	type hop struct {
		to     int32
		effort float64
	}
	net := make([][]hop, len(sites))
	reach := make([]float64, len(sites))
	stretch := roadStretch(s.roads)
	// along is the effort from a to b over the roads built so far, or +Inf
	// when it is over the limit.
	along := func(a, b int32, limit float64) float64 {
		for i := range reach {
			reach[i] = math.Inf(1)
		}
		reach[a] = 0
		heap.Reset()
		heap.Push(pq.Item{Key: 0, Idx: a})
		for heap.Len() > 0 {
			it := heap.Pop()
			if it.Key != reach[it.Idx] {
				continue
			}
			if it.Idx == b {
				return it.Key
			}
			for _, h := range net[it.Idx] {
				if e := it.Key + h.effort; e < reach[h.to] && e <= limit {
					reach[h.to] = e
					heap.Push(pq.Item{Key: e, Idx: h.to})
				}
			}
		}
		return math.Inf(1)
	}
	var segs [][2]int32
	laid := map[[2]int32]bool{}
	lay := func(i, j int32) {
		key := [2]int32{min(i, j), max(i, j)}
		if !laid[key] {
			laid[key] = true
			segs = append(segs, key)
		}
	}
	for _, lk := range links {
		if along(lk.a, lk.b, stretch*lk.effort) <= stretch*lk.effort {
			continue
		}
		net[lk.a] = append(net[lk.a], hop{lk.b, lk.effort})
		net[lk.b] = append(net[lk.b], hop{lk.a, lk.effort})
		// The road: from the meeting point back to both settlements. Roads to
		// the same town share their last stretch, which is laid once.
		lay(lk.i, lk.j)
		for _, c := range [2]int32{lk.i, lk.j} {
			for from[c] >= 0 {
				lay(c, from[c])
				c = from[c]
			}
		}
	}
	return segs
}
