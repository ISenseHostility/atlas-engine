package region

import (
	"math"
	"sort"

	"planet/internal/grid"
)

// riverThreshold is the discharge from which a stream is drawn: the
// strongest riverShare of the land, and never under riverMinFlow.
func riverThreshold(q []float64, r *Region) float64 {
	var land []float64
	for i, v := range q {
		if r.Ocean[i] == 0 && r.Lake[i] == 0 && r.Ice[i] < iceCover {
			land = append(land, v)
		}
	}
	if len(land) == 0 {
		return math.Inf(1)
	}
	sort.Float64s(land)
	k := int(float64(len(land)) * (1 - riverShare))
	return math.Max(riverMinFlow, land[min(k, len(land)-1)])
}

// traceRivers follows river pixels from their sources down to the sea, a
// lake or the edge, and cuts the network into polylines at confluences.
func traceRivers(g *grid.Grid, r *Region, rec []int32, q []float64, ocean, lake, edge []uint8) []River {
	n := g.N
	w := r.Size
	th := riverThreshold(q, r)
	river := make([]bool, n)
	for i := range river {
		river[i] = edge[i] == 0 && lake[i] == 0 && q[i] >= th && r.Ice[i] < iceCover
	}
	donors := make([]uint8, n)
	for i := range river {
		if river[i] {
			if t := rec[i]; t >= 0 && river[t] {
				donors[t]++
			}
		}
	}
	vertex := func(c int32, flow float64) [3]float32 {
		return [3]float32{float32(int(c)%w) + 0.5, float32(int(c)/w) + 0.5, float32(flow)}
	}
	var out []River
	for s := 0; s < n; s++ {
		if !river[s] || donors[s] == 1 {
			continue
		}
		pts := [][3]float32{vertex(int32(s), q[s])}
		c := int32(s)
		for {
			t := rec[c]
			if t < 0 {
				break
			}
			if !river[t] {
				// The mouth: the sea, a lake, or the edge.
				pts = append(pts, vertex(t, q[c]))
				break
			}
			pts = append(pts, vertex(t, q[t]))
			if donors[t] != 1 {
				break
			}
			c = t
		}
		if len(pts) >= 2 {
			out = append(out, River{Points: simplify(smooth(pts), 0.6)})
		}
	}
	return out
}

// smooth relaxes interior vertices toward their neighbours, which takes the
// staircase of eight directions out of a traced path.
func smooth(pts [][3]float32) [][3]float32 {
	if len(pts) < 3 {
		return pts
	}
	out := append([][3]float32(nil), pts...)
	for pass := 0; pass < 2; pass++ {
		prev := append([][3]float32(nil), out...)
		for i := 1; i < len(out)-1; i++ {
			out[i][0] = 0.25*prev[i-1][0] + 0.5*prev[i][0] + 0.25*prev[i+1][0]
			out[i][1] = 0.25*prev[i-1][1] + 0.5*prev[i][1] + 0.25*prev[i+1][1]
		}
	}
	return out
}

// simplify is Douglas–Peucker in pixels.
func simplify(pts [][3]float32, tol float32) [][3]float32 {
	if len(pts) < 3 {
		return pts
	}
	keep := make([]bool, len(pts))
	keep[0], keep[len(pts)-1] = true, true
	var rec func(a, b int)
	rec = func(a, b int) {
		if b <= a+1 {
			return
		}
		ax, ay := pts[a][0], pts[a][1]
		dx, dy := pts[b][0]-ax, pts[b][1]-ay
		l := float32(math.Hypot(float64(dx), float64(dy)))
		worst, wd := -1, tol
		for k := a + 1; k < b; k++ {
			px, py := pts[k][0]-ax, pts[k][1]-ay
			var d float32
			if l == 0 {
				d = float32(math.Hypot(float64(px), float64(py)))
			} else {
				d = float32(math.Abs(float64(px*dy-py*dx))) / l
			}
			if d > wd {
				worst, wd = k, d
			}
		}
		if worst >= 0 {
			keep[worst] = true
			rec(a, worst)
			rec(worst, b)
		}
	}
	rec(0, len(pts)-1)
	out := make([][3]float32, 0, len(pts))
	for i, k := range keep {
		if k {
			out = append(out, pts[i])
		}
	}
	return out
}

// figures fills in the region's stats.
func (r *Region) figures(g *grid.Grid, q []float64) {
	w := r.Size
	land := 0
	r.Stats.Highest = math.Inf(-1)
	for i, h := range r.Height {
		if r.Ocean[i] != 0 {
			r.Stats.Deepest = math.Max(r.Stats.Deepest, -float64(h))
			continue
		}
		land++
		if r.Lake[i] == 0 && float64(h) > r.Stats.Highest {
			r.Stats.Highest = float64(h)
			r.Stats.HighestX, r.Stats.HighestY = float64(i%w)+0.5, float64(i/w)+0.5
		}
	}
	if land == 0 {
		r.Stats.Highest = 0
	}
	r.Stats.LandPct = 100 * float64(land) / float64(len(r.Height))
	r.Stats.BiomePct = map[int]float64{}
	for _, b := range r.Biome {
		r.Stats.BiomePct[int(b)]++
	}
	for id, c := range r.Stats.BiomePct {
		r.Stats.BiomePct[id] = math.Round(1000*c/float64(len(r.Biome))) / 10
	}
	km := 0.0
	for _, rv := range r.Rivers {
		for k := 1; k < len(rv.Points); k++ {
			a, b := rv.Points[k-1], rv.Points[k]
			km += math.Hypot(float64(a[0]-b[0]), float64(a[1]-b[1]))
		}
	}
	r.Stats.RiverKm = math.Round(km * r.KmPerPixel)
	lakes := make([]bool, len(r.Lake))
	for i, v := range r.Lake {
		lakes[i] = v != 0
	}
	_, sizes := parts(lakes, w)
	r.Stats.Lakes = len(sizes) - 1
	isles, _ := islands(r)
	r.Stats.Islands = len(isles)
}

// island is one piece of land wholly inside the region.
type island struct {
	px     int
	top    int // its highest pixel
	sumX   float64
	sumY   float64
	height float32
}

// islands lists the pieces of land that lie wholly inside the region, by
// their size in pixels, the largest first; label gives each pixel's piece.
func islands(r *Region) ([]island, []int32) {
	w := r.Size
	dry := make([]bool, len(r.Ocean))
	for i, v := range r.Ocean {
		dry[i] = v == 0
	}
	label, sizes := parts(dry, w)
	touches := make([]bool, len(sizes))
	all := make([]island, len(sizes))
	for i, l := range label {
		if l == 0 {
			continue
		}
		x, y := i%w, i/w
		if x == 0 || y == 0 || x == w-1 || y == w-1 {
			touches[l] = true
		}
		is := &all[l]
		is.px++
		is.sumX += float64(x) + 0.5
		is.sumY += float64(y) + 0.5
		if is.px == 1 || r.Height[i] > is.height {
			is.top, is.height = i, r.Height[i]
		}
	}
	var out []island
	for l := 1; l < len(all); l++ {
		if !touches[l] {
			out = append(out, all[l])
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].px > out[b].px })
	return out, label
}
