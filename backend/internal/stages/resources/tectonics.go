package resources

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/pq"
	"planet/internal/world"
)

// The tectonic settings a deposit can sit in.
const (
	setPlatform  = iota // young, quiet continental crust under sedimentary cover
	setAndean           // mountains over a subduction zone
	setCollision        // mountains where two continents met
	setArc              // a volcanic island arc
	setShield           // the old crystalline core of a continent
	setHotspot
	setRift
	nSettings
)

// A reach is an e-folding distance; past this many of them the effect is
// under 0.1 % and a sweep stops.
const reachCutoff = 7.0

// tectonics is what the drift's history says about each tectonic cell.
type tectonics struct {
	g *grid.Grid
	// set is 1 where a cell is of that setting; old quiet crust is shared
	// between shield and platform by its age.
	set      [nSettings][]float32
	foreland []float32 // nearness to a collision belt, on the quiet crust beside it
	ash      []float32 // nearness to volcanic arcs and hotspots
}

// setting is the tectonics at one point, blended between tectonic cells.
type setting struct {
	set           [nSettings]float64
	foreland, ash float64
}

func readTectonics(gt *grid.Grid, dr *world.Drift, radiusKm float64) *tectonics {
	t := &tectonics{g: gt}
	for k := range t.set {
		t.set[k] = make([]float32, gt.N)
	}
	for c := 0; c < gt.N; c++ {
		switch o := dr.Orogeny[c]; {
		case o == world.OroAndean:
			t.set[setAndean][c] = 1
		case o == world.OroCollision:
			t.set[setCollision][c] = 1
		case o == world.OroIslandArc:
			t.set[setArc][c] = 1
		case o == world.OroHotspot:
			t.set[setHotspot][c] = 1
		case o == world.OroRift:
			t.set[setRift][c] = 1
		case dr.Crust[c] == world.Continental:
			// The drift keeps no age for continents, but their old cores kept
			// their thick crust, and only a collision thickens crust later.
			old := float32(smoothstep(shieldFrom, shieldFull, float64(dr.Thickness[c])))
			t.set[setShield][c], t.set[setPlatform][c] = old, 1-old
		}
	}
	near := func(source func(c int) bool, reachKm float64) []float32 {
		cost := infinite(gt.N)
		for c := range cost {
			if source(c) {
				cost[c] = 0
			}
		}
		spread(gt, radiusKm, cost, nil, reachCutoff*reachKm)
		return nearness(cost, reachKm)
	}
	t.foreland = near(func(c int) bool { return dr.Orogeny[c] == world.OroCollision }, forelandReach)
	for c := range t.foreland {
		if dr.Crust[c] != world.Continental || dr.Orogeny[c] != world.OroNone {
			t.foreland[c] = 0
		}
	}
	t.ash = near(func(c int) bool {
		o := dr.Orogeny[c]
		return o == world.OroAndean || o == world.OroIslandArc || o == world.OroHotspot
	}, ashReach)
	return t
}

// at blends the tectonic cells around p.
func (t *tectonics) at(p geo.Vec3) setting {
	tri, w := t.g.Locate(p)
	v := t.g.Tris[tri]
	mix := func(f []float32) float64 {
		return float64(f[v[0]])*w[0] + float64(f[v[1]])*w[1] + float64(f[v[2]])*w[2]
	}
	var s setting
	for k := range s.set {
		s.set[k] = mix(t.set[k])
	}
	s.foreland, s.ash = mix(t.foreland), mix(t.ash)
	return s
}

// spread is a multi-source shortest-path sweep. cost holds the start cost of
// every source and +Inf elsewhere; on return it holds the cheapest cost to
// reach each cell, in km, up to limit. Cells where open is false are never
// entered (nil = every cell is open).
func spread(g *grid.Grid, radiusKm float64, cost []float64, open []bool, limit float64) {
	heap := pq.New(1024)
	for i, c := range cost {
		if c <= limit {
			heap.Push(pq.Item{Key: c, Idx: int32(i)})
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := int(it.Idx)
		if it.Key > cost[i] {
			continue // a cheaper way here was found after this entry was queued
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			if open != nil && !open[j] {
				continue
			}
			d := it.Key + float64(g.Dist[o+k])*radiusKm
			if d < cost[j] && d <= limit {
				cost[j] = d
				heap.Push(pq.Item{Key: d, Idx: j})
			}
		}
	}
}

func infinite(n int) []float64 {
	c := make([]float64, n)
	for i := range c {
		c[i] = math.Inf(1)
	}
	return c
}

// nearness turns a cost field into exp(-cost/reach): 1 at a source, fading
// with distance, 0 where the sweep never arrived.
func nearness(cost []float64, reachKm float64) []float32 {
	out := make([]float32, len(cost))
	par.For(len(cost), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if !math.IsInf(cost[i], 1) {
				out[i] = float32(math.Exp(-cost[i] / reachKm))
			}
		}
	})
	return out
}

// shoreNearness is how close each land cell lies to the water picked by
// source, measured over land: a shore cell's centre is about half a cell from
// the water.
func shoreNearness(g *grid.Grid, radiusKm float64, land []bool, source func(j int32) bool, reachKm float64) []float32 {
	cost := infinite(g.N)
	for i := 0; i < g.N; i++ {
		if !land[i] {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			if source(j) {
				cost[i] = math.Min(cost[i], 0.5*float64(g.Dist[o+k])*radiusKm)
			}
		}
	}
	spread(g, radiusKm, cost, land, reachCutoff*reachKm)
	return nearness(cost, reachKm)
}

// saltLakes marks the lake cells at the bottom of closed basins, where water
// only leaves by evaporating and so turns salt. Such a lake holds a cell that
// drains nowhere; a dry basin has a playa of one cell.
func saltLakes(g *grid.Grid, hy *world.Hydrology) []bool {
	salt := make([]bool, g.N)
	seen := make([]bool, g.N)
	var cells, stack []int32
	for s := 0; s < g.N; s++ {
		if hy.Lake[s] == 0 || seen[s] {
			continue
		}
		seen[s] = true
		cells, stack = cells[:0], append(stack[:0], int32(s))
		closed := false
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cells = append(cells, i)
			closed = closed || hy.Receiver[i] < 0
			for _, j := range g.Neighbors(int(i)) {
				if hy.Lake[j] != 0 && !seen[j] {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
		if closed {
			for _, i := range cells {
				salt[i] = true
			}
		}
	}
	return salt
}

// bigRiver is how much of a floodplain a river of this discharge (m³/s)
// builds: nothing under about 200, all of it from 5,000.
func bigRiver(discharge float64) float64 {
	if discharge <= 0 {
		return 0
	}
	return smoothstep(2.3, 3.7, math.Log10(discharge))
}

// basinDrop is, for every land cell whose water ends in the salt lake of a
// closed basin, its height in m above the bottom of that basin; -1 for land
// that drains to the sea, and for water.
func basinDrop(g *grid.Grid, er *world.Erosion, hy *world.Hydrology, land, saltLake []bool) []float32 {
	const unknown, visiting, none = -2, -3, -1
	bottom := make([]int32, g.N) // the basin's lowest cell, or none
	for i := range bottom {
		bottom[i] = unknown
	}
	var path []int32
	for i := 0; i < g.N; i++ {
		if bottom[i] != unknown {
			continue
		}
		path = path[:0]
		end := int32(none)
		for c := int32(i); ; {
			if bottom[c] != unknown {
				if bottom[c] != visiting { // a loop ends nowhere
					end = bottom[c]
				}
				break
			}
			if er.Ocean[c] != 0 {
				break
			}
			path = append(path, c)
			bottom[c] = visiting
			next := hy.Receiver[c]
			if next < 0 {
				if saltLake[c] {
					end = c
				}
				break
			}
			c = next
		}
		for _, c := range path {
			bottom[c] = end
		}
	}
	drop := make([]float32, g.N)
	for i := range drop {
		drop[i] = -1
		if b := bottom[i]; land[i] && b >= 0 {
			drop[i] = max(er.Elevation[i]-er.Elevation[b], 0)
		}
	}
	return drop
}
