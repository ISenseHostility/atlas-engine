package export

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/vector"
)

// polygons turns the rings round one class, as vector.Outlines gives them
// (each with its class on the left), into polygons in lon/lat degrees: each
// an outer ring followed by its holes. Outer rings run anticlockwise and holes
// clockwise, every ring repeats its first point at the end, and every point
// lies within ±180° and ±90°.
//
// Each ring is unrolled so its longitudes run on without a jump, then cut at
// the antimeridian into pieces that end on the map's left or right edge. The
// pieces are joined anticlockwise along the map's edge, which also closes a
// ring that runs right round the planet along the pole on its class's side,
// and joins the two rings of a band round the planet into one. What stays
// closed is an outer ring when it runs anticlockwise (the class on its left is
// inside) and a hole when it runs clockwise. A hole goes to the smallest outer
// ring around it; holes with none get the whole map as outer ring.
//
// southInside matters only when there are no rings: then the class covers
// the whole planet or none of it.
func polygons(rings [][]geo.Vec3, southInside bool) [][][][2]float64 {
	out := [][][][2]float64{}
	if len(rings) == 0 {
		if southInside {
			out = append(out, [][][2]float64{wholeMap()})
		}
		return out
	}
	var closed, arcs [][][2]float64
	for _, ring := range rings {
		if len(ring) < 4 {
			continue
		}
		c, a := pieces(unroll(vector.LonLat(ring)))
		if c != nil {
			closed = append(closed, c)
		}
		arcs = append(arcs, a...)
	}
	closed = append(closed, joinAlongEdge(arcs)...)

	type part struct {
		pts  [][2]float64
		area float64
	}
	var outers, holes []part
	for _, r := range closed {
		r = clean(r)
		if r == nil {
			continue
		}
		switch a := area(r); {
		case a > 0:
			outers = append(outers, part{r, a})
		case a < 0:
			holes = append(holes, part{r, a})
		}
	}
	// Outer rings smallest first, to find the one right round each hole.
	bySize := make([]int, len(outers))
	for i := range bySize {
		bySize[i] = i
	}
	sort.SliceStable(bySize, func(a, b int) bool { return outers[bySize[a]].area < outers[bySize[b]].area })
	polys := make([][][][2]float64, len(outers))
	for i, o := range outers {
		polys[i] = [][][2]float64{o.pts}
	}
	var orphans [][][2]float64
	for _, h := range holes {
		home := -1
		for _, i := range bySize {
			if contains(outers[i].pts, h.pts[0]) {
				home = i
				break
			}
		}
		if home < 0 {
			orphans = append(orphans, h.pts)
		} else {
			polys[home] = append(polys[home], h.pts)
		}
	}
	out = append(out, polys...)
	if len(orphans) > 0 {
		out = append(out, append([][][2]float64{wholeMap()}, orphans...))
	}
	return out
}

// wholeMap is the outer ring of the whole map, anticlockwise.
func wholeMap() [][2]float64 {
	return [][2]float64{{-180, -90}, {180, -90}, {180, 90}, {-180, 90}, {-180, -90}}
}

// unroll changes a ring's longitudes so they run on without a jump: a ring
// that runs right round the planet ends a full turn from where it began. A
// point right on the antimeridian is moved a hair west of it, so no point
// lies where the ring is cut.
func unroll(ll [][2]float64) [][2]float64 {
	for k := range ll {
		if math.Abs(ll[k][0]) == 180 {
			ll[k][0] = 180 - 1e-9
		}
	}
	prev := ll[0][0]
	for k := 1; k < len(ll); k++ {
		lon := ll[k][0]
		d := lon - prev
		d -= 360 * math.Round(d/360)
		prev = lon
		ll[k][0] = ll[k-1][0] + d
	}
	return ll
}

// sheet is the copy of the map an unrolled longitude falls on: 0 for
// −180…180, 1 for 180…540, and so on.
func sheet(lon float64) float64 { return math.Floor((lon + 180) / 360) }

// pieces cuts an unrolled ring wherever it crosses the antimeridian and moves
// every piece onto the map, so each ends on its left or right edge. A ring
// that never crosses comes back whole, moved onto the map, as closed.
func pieces(ll [][2]float64) (closed [][2]float64, arcs [][][2]float64) {
	w := sheet(ll[0][0])
	var cur [][2]float64
	add := func(lon, lat float64) { cur = append(cur, [2]float64{lon - 360*w, lat}) }
	add(ll[0][0], ll[0][1])
	for k := 1; k < len(ll); k++ {
		a, b := ll[k-1], ll[k]
		if wb := sheet(b[0]); wb != w {
			// A step is shorter than half a turn, so it crosses one edge at most.
			edge := 180 + 360*math.Min(w, wb)
			lat := a[1] + (edge-a[0])/(b[0]-a[0])*(b[1]-a[1])
			add(edge, lat)
			arcs = append(arcs, cur)
			cur, w = nil, wb
			add(edge, lat)
		}
		add(b[0], b[1])
	}
	if len(arcs) == 0 {
		return cur, nil
	}
	// The ring ends where it began, a whole number of turns on: the last piece
	// runs on into the first.
	arcs[0] = append(cur, arcs[0][1:]...)
	return nil, arcs
}

// edgePos is how far a point on the map's left or right edge lies along the
// edge of the map, going anticlockwise from the south-west corner: the south
// edge is 0…360, the east edge 360…540, the north edge 540…900, the west edge
// 900…1080.
func edgePos(p [2]float64) float64 {
	if p[0] > 0 {
		return 360 + p[1] + 90
	}
	return 900 + 90 - p[1]
}

// joinAlongEdge closes pieces that end on the map's edges into rings. The
// class lies on the left of every piece, so from where one piece ends the
// ring follows the map's edge anticlockwise, round any corners, to where the
// next piece begins.
func joinAlongEdge(arcs [][][2]float64) [][][2]float64 {
	corners := []struct {
		at float64
		p  [2]float64
	}{{0, [2]float64{-180, -90}}, {360, [2]float64{180, -90}}, {540, [2]float64{180, 90}}, {900, [2]float64{-180, 90}}}
	ahead := func(from, to float64) float64 {
		d := to - from
		if d <= 0 {
			d += 1080
		}
		return d
	}
	var rings [][][2]float64
	used := make([]bool, len(arcs))
	for first := range arcs {
		if used[first] {
			continue
		}
		var ring [][2]float64
		for cur := first; ; {
			used[cur] = true
			ring = append(ring, arcs[cur]...)
			end := edgePos(arcs[cur][len(arcs[cur])-1])
			next, gap := -1, 0.0
			for j, a := range arcs {
				if d := ahead(end, edgePos(a[0])); next < 0 || d < gap {
					next, gap = j, d
				}
			}
			var passed []int
			for c := range corners {
				if ahead(end, corners[c].at) < gap {
					passed = append(passed, c)
				}
			}
			sort.Slice(passed, func(a, b int) bool {
				return ahead(end, corners[passed[a]].at) < ahead(end, corners[passed[b]].at)
			})
			for _, c := range passed {
				ring = append(ring, corners[c].p)
			}
			if used[next] {
				break
			}
			cur = next
		}
		rings = append(rings, append(ring, ring[0]))
	}
	return rings
}

// clean rounds a ring to four decimals, drops repeated points and closes it;
// nil if fewer than three corners are left.
func clean(r [][2]float64) [][2]float64 {
	out := make([][2]float64, 0, len(r)+1)
	for _, p := range r {
		q := [2]float64{round4(p[0]), round4(p[1])}
		if len(out) == 0 || q != out[len(out)-1] {
			out = append(out, q)
		}
	}
	for len(out) > 1 && out[len(out)-1] == out[0] {
		out = out[:len(out)-1]
	}
	if len(out) < 3 {
		return nil
	}
	return append(out, out[0])
}

// area is a closed ring's area on the flat map, positive when it runs
// anticlockwise.
func area(r [][2]float64) float64 {
	sum := 0.0
	for k := 1; k < len(r); k++ {
		sum += r[k-1][0]*r[k][1] - r[k][0]*r[k-1][1]
	}
	return sum / 2
}

// contains reports whether a point lies inside a closed ring on the flat map.
func contains(r [][2]float64, p [2]float64) bool {
	in := false
	for k := 1; k < len(r); k++ {
		a, b := r[k-1], r[k]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(p[1]-a[1])/(b[1]-a[1])*(b[0]-a[0]) {
			in = !in
		}
	}
	return in
}
