// Package vector turns sets of grid cells into lines: the outline around a
// set, the borders between sets, and paths chained from single steps. Points
// are unit vectors until the very end, so the antimeridian and the poles need
// no special care before a line is written out in degrees.
package vector

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
)

// edgeNode is the id of the grid edge between two neighbouring cells: the
// position of the higher cell in the lower one's ring.
func edgeNode(g *grid.Grid, a, b int32) int32 {
	if a > b {
		a, b = b, a
	}
	o := g.NbrOff[a]
	for k, j := range g.Neighbors(int(a)) {
		if j == b {
			return o + int32(k)
		}
	}
	panic("vector: cells are not neighbours")
}

// edgeMid is the midpoint of the grid edge with the given id.
func edgeMid(g *grid.Grid, node int32) geo.Vec3 {
	i := sort.Search(g.N, func(i int) bool { return g.NbrOff[i+1] > node })
	return g.Pos[i].Add(g.Pos[g.Nbr[node]]).Norm()
}

// Chain joins segments, given as pairs of node ids, into paths. A path ends
// at a node that does not have exactly two segments; a closed path repeats its
// first node at the end. Paths come out in the order of their first segment,
// so the same segments always give the same paths.
func Chain(segs [][2]int32) [][]int32 {
	at := make(map[int32][]int32, len(segs)) // node → segments touching it
	for s, sg := range segs {
		at[sg[0]] = append(at[sg[0]], int32(s))
		at[sg[1]] = append(at[sg[1]], int32(s))
	}
	used := make([]bool, len(segs))
	walk := func(from, s int32) []int32 {
		path := []int32{from}
		cur := from
		for {
			used[s] = true
			next := segs[s][0]
			if next == cur {
				next = segs[s][1]
			}
			path = append(path, next)
			cur = next
			touching := at[cur]
			if len(touching) != 2 || cur == from {
				return path
			}
			s = touching[0] + touching[1] - s
			if used[s] {
				return path
			}
		}
	}
	var paths [][]int32
	// Open paths first: each starts at a node that is an end or a junction.
	for s, sg := range segs {
		for _, end := range sg {
			if !used[s] && len(at[end]) != 2 {
				paths = append(paths, walk(end, int32(s)))
			}
		}
	}
	// What is left only has nodes with two segments: closed loops.
	for s, sg := range segs {
		if !used[s] {
			paths = append(paths, walk(sg[0], int32(s)))
		}
	}
	return paths
}

// Outlines returns, for every class id of 1 or more, the closed rings around
// its cells. A ring runs through the midpoints of the grid edges that leave
// the class, straight across each triangle: the line a rendered category
// layer shows. Each ring repeats its first point at the end, and runs with
// its class on the left (seen from outside the planet): anticlockwise round
// an island, clockwise round a hole.
func Outlines(g *grid.Grid, class []int32) map[int32][][]geo.Vec3 {
	segs := map[int32][][2]int32{}
	for _, t := range g.Tris {
		c := [3]int32{class[t[0]], class[t[1]], class[t[2]]}
		if c[0] == c[1] && c[1] == c[2] {
			continue
		}
		for k := 0; k < 3; k++ {
			id := c[k]
			if id < 1 || (k > 0 && c[0] == id) || (k > 1 && c[1] == id) {
				continue // not a class, or handled at an earlier corner
			}
			// The two edges with exactly one end in the class.
			var cut [2]int32
			var mid [2]geo.Vec3
			n := 0
			for e := 0; e < 3; e++ {
				a, b := e, (e+1)%3
				if (c[a] == id) != (c[b] == id) {
					cut[n] = edgeNode(g, t[a], t[b])
					mid[n] = g.Pos[t[a]].Add(g.Pos[t[b]])
					n++
				}
			}
			// Put the class on the segment's left; Chain keeps the direction.
			if mid[0].Cross(mid[1]).Dot(g.Pos[t[k]]) < 0 {
				cut[0], cut[1] = cut[1], cut[0]
			}
			segs[id] = append(segs[id], cut)
		}
	}
	out := make(map[int32][][]geo.Vec3, len(segs))
	for id, list := range segs {
		for _, path := range Chain(list) {
			ring := make([]geo.Vec3, len(path))
			for k, node := range path {
				ring[k] = edgeMid(g, node)
			}
			out[id] = append(out[id], ring)
		}
	}
	return out
}

// Borders returns the lines between cells of two different classes, both 1 or
// more: land against land. Class 0 (water) has no border, so a line ends where
// it meets a coast. Where three classes meet, their lines join at the middle
// of the triangle.
func Borders(g *grid.Grid, class []int32) [][]geo.Vec3 {
	var segs [][2]int32
	centre := map[int32]geo.Vec3{}
	edges := int32(len(g.Nbr))
	for ti, t := range g.Tris {
		var cut [3]int32
		n := 0
		for e := 0; e < 3; e++ {
			a, b := t[e], t[(e+1)%3]
			if class[a] >= 1 && class[b] >= 1 && class[a] != class[b] {
				cut[n] = edgeNode(g, a, b)
				n++
			}
		}
		switch n {
		case 0:
		case 2:
			segs = append(segs, [2]int32{cut[0], cut[1]})
		default:
			// Three classes meet here, or two of them and the water: the lines
			// run to a point inside the triangle. With water at one corner that
			// point lies on the coast line, halfway between its two edges.
			node := edges + int32(ti)
			p := g.Pos[t[0]].Add(g.Pos[t[1]]).Add(g.Pos[t[2]])
			for k := 0; k < 3; k++ {
				if class[t[k]] < 1 {
					p = p.Add(g.Pos[t[k]])
				}
			}
			centre[node] = p.Norm()
			for k := 0; k < n; k++ {
				segs = append(segs, [2]int32{cut[k], node})
			}
		}
	}
	paths := Chain(segs)
	out := make([][]geo.Vec3, len(paths))
	for i, path := range paths {
		line := make([]geo.Vec3, len(path))
		for k, node := range path {
			if node >= edges {
				line[k] = centre[node]
			} else {
				line[k] = edgeMid(g, node)
			}
		}
		out[i] = line
	}
	return out
}

// Closed reports whether a line ends where it starts.
func Closed(pts []geo.Vec3) bool {
	return len(pts) > 2 && pts[0] == pts[len(pts)-1]
}

// Smooth pulls every point a little toward its two neighbours, which takes the
// zigzag of the grid out of a line. The ends of an open line stay put; a
// closed line stays closed.
func Smooth(pts []geo.Vec3) []geo.Vec3 {
	n := len(pts)
	if n < 3 {
		return pts
	}
	out := make([]geo.Vec3, n)
	copy(out, pts)
	blend := func(a, b, c geo.Vec3) geo.Vec3 {
		return a.Scale(0.25).Add(b.Scale(0.5)).Add(c.Scale(0.25)).Norm()
	}
	for i := 1; i < n-1; i++ {
		out[i] = blend(pts[i-1], pts[i], pts[i+1])
	}
	if Closed(pts) {
		out[0] = blend(pts[n-2], pts[0], pts[1])
		out[n-1] = out[0]
	}
	return out
}

// arcDist is the angle from p to the great-circle arc from a to b.
func arcDist(p, a, b geo.Vec3) float64 {
	n := a.Cross(b)
	if n.Len() < 1e-12 {
		return geo.Dist(p, a)
	}
	n = n.Norm()
	off := p.Dot(n)
	foot := p.Sub(n.Scale(off))
	if a.Cross(foot).Dot(n) >= 0 && foot.Cross(b).Dot(n) >= 0 {
		return math.Asin(math.Min(1, math.Abs(off)))
	}
	return math.Min(geo.Dist(p, a), geo.Dist(p, b))
}

// Simplify drops the points a line can do without: Douglas–Peucker with the
// tolerance given as an angle in radians.
func Simplify(pts []geo.Vec3, tol float64) []geo.Vec3 {
	n := len(pts)
	if n < 3 {
		return pts
	}
	keep := make([]bool, n)
	keep[0], keep[n-1] = true, true
	var cut func(a, b int)
	cut = func(a, b int) {
		if b <= a+1 {
			return
		}
		worst, far := -1, tol
		for k := a + 1; k < b; k++ {
			if d := arcDist(pts[k], pts[a], pts[b]); d > far {
				worst, far = k, d
			}
		}
		if worst >= 0 {
			keep[worst] = true
			cut(a, worst)
			cut(worst, b)
		}
	}
	cut(0, n-1)
	out := make([]geo.Vec3, 0, n)
	for i, k := range keep {
		if k {
			out = append(out, pts[i])
		}
	}
	// A ring needs three corners to stay a ring.
	if Closed(pts) && len(out) < 4 {
		return pts
	}
	return out
}

// LengthKm is the length of a line on a planet of the given radius.
func LengthKm(pts []geo.Vec3, radiusKm float64) float64 {
	sum := 0.0
	for i := 1; i < len(pts); i++ {
		sum += geo.Dist(pts[i-1], pts[i])
	}
	return sum * radiusKm
}

// LonLat converts a line to degrees: longitude, latitude.
func LonLat(pts []geo.Vec3) [][2]float64 {
	const deg = 180 / math.Pi
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		lon, lat := geo.LonLat(p)
		out[i] = [2]float64{lon * deg, lat * deg}
	}
	return out
}

// SplitAntimeridian cuts a line in degrees wherever it steps across the ±180°
// meridian, and puts a point on the edge on both sides of each cut, so every
// part can be drawn on a flat map without a stroke running right across it.
func SplitAntimeridian(line [][2]float64) [][][2]float64 {
	var parts [][][2]float64
	var cur [][2]float64
	for i, p := range line {
		if i > 0 {
			a := line[i-1]
			if d := p[0] - a[0]; math.Abs(d) > 180 {
				edge := 180.0
				if a[0] < 0 {
					edge = -180
				}
				// The same step taken the short way round.
				span := d - math.Copysign(360, d)
				lat := a[1]
				if span != 0 {
					lat += (edge - a[0]) / span * (p[1] - a[1])
				}
				cur = append(cur, [2]float64{edge, lat})
				parts = append(parts, cur)
				cur = [][2]float64{{-edge, lat}}
			}
		}
		cur = append(cur, p)
	}
	if len(cur) > 0 {
		parts = append(parts, cur)
	}
	return parts
}
