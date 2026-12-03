package countries

import (
	"math"

	"planet/internal/geo"
	"planet/internal/world"
)

// Ports. A harbour is land beside the sea; a town with one close by is a port.
const (
	// A town is a port when a harbour lies within this many rings of cells.
	portRings = 2
	// A road network with no port, or a town with no road, looks this far for
	// the sea.
	farPortRings = 12
	// A harbour's shelter is the share of land and lake within this many rings,
	// counting from nothing at shelterOpen up to full at shelterClosed.
	shelterRings  = 3
	shelterOpen   = 0.3
	shelterClosed = 0.75
	// What a harbour's quality is made of.
	shelterWeight = 0.7
	riverWeight   = 0.3
)

// onSea reports whether cell i is land beside the sea.
func (l *land) onSea(i int32) bool {
	if l.water[i] {
		return false
	}
	for _, j := range l.g.Neighbors(int(i)) {
		if l.isSea(j) {
			return true
		}
	}
	return false
}

// harbourQuality is how good a harbour cell i is, 0…1: sheltered water, and
// a river to bring goods down. 0 on land without a score.
func harbourQuality(l *land, i int32) float64 {
	if !l.scored[i] {
		return 0
	}
	near := ringsAround(l, i, shelterRings, false)
	open := 0
	for _, r := range near[1:] {
		if l.isSea(r.cell) {
			open++
		}
	}
	closed := 1 - float64(open)/float64(max(1, len(near)-1))
	shelter := clamp01((closed - shelterOpen) / (shelterClosed - shelterOpen))
	return shelterWeight*shelter + riverWeight*big(l.discharge[i])
}

// reach is a cell found by ringsAround: how many rings out it lies, and the
// cell it was reached from (-1 for the start).
type reach struct {
	cell, from int32
	ring       int
}

// ringsAround lists the cells within n rings of start, ring by ring, the
// start first. With overLand it only steps from land to land.
func ringsAround(l *land, start int32, n int, overLand bool) []reach {
	out := []reach{{cell: start, from: -1}}
	seen := map[int32]bool{start: true}
	for lo := 0; lo < len(out); lo++ {
		at := out[lo]
		if at.ring == n {
			continue
		}
		for _, j := range l.g.Neighbors(int(at.cell)) {
			if !seen[j] && !(overLand && l.water[j]) {
				seen[j] = true
				out = append(out, reach{cell: j, from: at.cell, ring: at.ring + 1})
			}
		}
	}
	return out
}

// harbourNear is the harbour a town at cell would use, within n rings over
// land: with nearest false the best one (the nearer, then the lower cell on a
// tie), with nearest true the nearest one (the better, then the lower cell
// on a tie). It returns the harbour's place in the rings, its quality, and
// false when there is none.
func harbourNear(l *land, rings []reach, n int, nearest bool) (int, float64, bool) {
	best, bestQ := -1, 0.0
	for k, r := range rings {
		if r.ring > n || !l.onSea(r.cell) {
			continue
		}
		q := harbourQuality(l, r.cell)
		if best < 0 {
			best, bestQ = k, q
			continue
		}
		b := rings[best]
		var better bool
		switch {
		case nearest && r.ring != b.ring:
			better = r.ring < b.ring
		case q != bestQ:
			better = q > bestQ
		case r.ring != b.ring:
			better = r.ring < b.ring
		default:
			better = r.cell < b.cell
		}
		if better {
			best, bestQ = k, q
		}
	}
	return best, bestQ, best >= 0
}

// findPorts makes a port of every town with a harbour within portRings rings
// over land; it uses the best one. A road network that so gets no port, and a
// town with no road at all, gets one from its town nearest the sea, looking
// up to farPortRings rings. steps is the road network. It returns the ports in
// site order, marks the port towns in out, and gives the spurs of road from
// each port town to its harbour, as steps. With no roads only the towns with
// a harbour close by are ports, and no spur is laid.
func findPorts(l *land, s settings, out *world.Countries, steps [][2]int32) ([]world.Port, [][2]int32) {
	g := l.g
	sites := siteCells(out)
	type found struct {
		rings   []reach
		at      int // the harbour's place in rings; -1 for none
		quality float64
	}
	ports := make([]found, len(sites))
	for k, c := range sites {
		rings := ringsAround(l, c, portRings, true)
		at, q, ok := harbourNear(l, rings, portRings, false)
		if !ok {
			at = -1
		}
		ports[k] = found{rings, at, q}
	}

	if s.roads > 0 {
		// Group the towns by the road network they stand on; a town with no
		// road is a group of its own.
		up := map[int32]int32{}
		var root func(c int32) int32
		root = func(c int32) int32 {
			p, ok := up[c]
			if !ok || p == c {
				return c
			}
			r := root(p)
			up[c] = r
			return r
		}
		for _, st := range steps {
			a, b := root(st[0]), root(st[1])
			if a != b {
				up[max(a, b)] = min(a, b)
			}
		}
		groups := map[int32][]int{}
		var order []int32
		for k, c := range sites {
			r := root(c)
			if len(groups[r]) == 0 {
				order = append(order, r)
			}
			groups[r] = append(groups[r], k)
		}
		for _, r := range order {
			has := false
			for _, k := range groups[r] {
				has = has || ports[k].at >= 0
			}
			if has {
				continue
			}
			best, bestRing := -1, 0
			var bestFound found
			for _, k := range groups[r] {
				rings := ringsAround(l, sites[k], farPortRings, true)
				at, q, ok := harbourNear(l, rings, farPortRings, true)
				if ok && (best < 0 || rings[at].ring < bestRing) {
					best, bestRing, bestFound = k, rings[at].ring, found{rings, at, q}
				}
			}
			if best >= 0 {
				ports[best] = bestFound
			}
		}
	}

	const deg = 180 / math.Pi
	var list []world.Port
	var spurs [][2]int32
	n := len(out.Table)
	for k, f := range ports {
		if f.at < 0 {
			continue
		}
		h := f.rings[f.at].cell
		lon, lat := geo.LonLat(g.Pos[h])
		list = append(list, world.Port{Site: k, Town: sites[k], Cell: h, Lon: lon * deg, Lat: lat * deg,
			Harbour: math.Round(100*f.quality) / 100})
		if k < n {
			out.Table[k].CapitalPort = true
		} else {
			out.Cities[k-n].Port = true
		}
		if !(s.roads > 0) {
			continue
		}
		// The spur: back from the harbour the way the rings reached it.
		from := map[int32]int32{}
		for _, r := range f.rings {
			from[r.cell] = r.from
		}
		for c := h; from[c] >= 0; c = from[c] {
			spurs = append(spurs, [2]int32{min(c, from[c]), max(c, from[c])})
		}
	}
	return list, spurs
}
