package countries

import (
	"math"

	"planet/internal/geo"
	"planet/internal/pq"
	"planet/internal/vector"
	"planet/internal/world"
)

// The line a river's or a range's name runs along.
const (
	maxPathPoints = 40
	// The share of a river's stem, and of a range's crest, the line keeps: the
	// middle, away from the ends.
	riverPathShare = 0.6
	rangePathShare = 0.7
	// A step along the crest of a range costs this much at the very top,
	// against 1 + this at its foot.
	crestTop = 0.1
)

// tracePaths gives every river and range the line its name runs along.
func tracePaths(l *land, gy *geography) {
	for k := range gy.spots {
		s := &gy.spots[k]
		var cells []int32
		share := riverPathShare
		switch s.Kind {
		case world.PlaceRiver:
			cells = s.cells
		case world.PlaceRange:
			cells, share = crest(l, s.cells, s.Cell), rangePathShare
		default:
			continue
		}
		s.Path = namePath(l, cells, share)
	}
}

// namePath is the middle share of a line of cells by length, smoothed and
// simplified to at most maxPathPoints points, in degrees; nil when there is
// no line to speak of.
func namePath(l *land, cells []int32, share float64) [][2]float64 {
	g := l.g
	if len(cells) < 2 {
		return nil
	}
	pts := make([]geo.Vec3, len(cells))
	for k, c := range cells {
		pts[k] = g.Pos[c]
	}
	pts = middle(pts, (1-share)/2, (1+share)/2)
	if len(pts) < 2 {
		return nil
	}
	pts = vector.Smooth(pts)
	tol := 0.08 * g.Spacing
	line := vector.Simplify(pts, tol)
	for len(line) > maxPathPoints {
		tol *= 1.5
		line = vector.Simplify(pts, tol)
	}
	out := vector.LonLat(line)
	for k := range out {
		out[k] = [2]float64{math.Round(out[k][0]*1000) / 1000, math.Round(out[k][1]*1000) / 1000}
	}
	return out
}

// middle cuts a line to the stretch from share lo to share hi of its length,
// with a point put in where each cut falls.
func middle(pts []geo.Vec3, lo, hi float64) []geo.Vec3 {
	at := make([]float64, len(pts)) // distance from the start, radians
	for k := 1; k < len(pts); k++ {
		at[k] = at[k-1] + geo.Dist(pts[k-1], pts[k])
	}
	total := at[len(at)-1]
	if !(total > 0) {
		return nil
	}
	// point is where the line is d along it, in segment k.
	point := func(k int, d float64) geo.Vec3 {
		f := (d - at[k-1]) / (at[k] - at[k-1])
		return pts[k-1].Scale(1 - f).Add(pts[k].Scale(f)).Norm()
	}
	from, to := lo*total, hi*total
	var out []geo.Vec3
	for k := 1; k < len(pts); k++ {
		if at[k] <= from || at[k-1] >= to || at[k] == at[k-1] {
			continue
		}
		if len(out) == 0 {
			out = append(out, point(k, math.Max(from, at[k-1])))
		}
		if at[k] < to {
			out = append(out, pts[k])
		} else {
			out = append(out, point(k, to))
			break
		}
	}
	return out
}

// crest is the high line along a range: the cheapest way, over the range's
// own cells, between the two of them farthest apart, where a step costs less
// the higher it runs. The two ends are found by going to the cell farthest
// from the name's cell, then to the cell farthest from that.
func crest(l *land, cells []int32, from int32) []int32 {
	g := l.g
	if len(cells) < 2 {
		return nil
	}
	farthest := func(p int32) int32 {
		best, most := cells[0], -1.0
		for _, c := range cells {
			if d := geo.Dist(g.Pos[p], g.Pos[c]); d > most || d == most && c < best {
				best, most = c, d
			}
		}
		return best
	}
	a := farthest(from)
	b := farthest(a)
	if a == b {
		return nil
	}
	index := make(map[int32]int32, len(cells))
	low, high := math.Inf(1), math.Inf(-1)
	for k, c := range cells {
		index[c] = int32(k)
		h := float64(l.height[c])
		low, high = math.Min(low, h), math.Max(high, h)
	}
	// up is how high a cell stands within the range, 0 at its foot, 1 on top.
	up := func(c int32) float64 {
		if !(high > low) {
			return 1
		}
		return (float64(l.height[c]) - low) / (high - low)
	}
	cost := make([]float64, len(cells))
	prev := make([]int32, len(cells))
	for k := range cost {
		cost[k], prev[k] = math.Inf(1), -1
	}
	heap := pq.New(len(cells))
	cost[index[a]] = 0
	heap.Push(pq.Item{Key: 0, Idx: a})
	for heap.Len() > 0 {
		it := heap.Pop()
		i := it.Idx
		if it.Key != cost[index[i]] {
			continue
		}
		if i == b {
			break
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			kj, in := index[j]
			if !in {
				continue
			}
			miss := 1 - (up(i)+up(j))/2
			if c := it.Key + float64(g.Dist[o+k])*(crestTop+miss*miss); c < cost[kj] {
				cost[kj], prev[kj] = c, i
				heap.Push(pq.Item{Key: c, Idx: j})
			}
		}
	}
	if math.IsInf(cost[index[b]], 1) {
		return nil
	}
	var path []int32
	for c := b; ; c = prev[index[c]] {
		path = append(path, c)
		if c == a {
			break
		}
	}
	return path
}
