// Package hydrology is stage 9: lakes, discharge and river polylines, traced
// on the final terrain with the final climate.
package hydrology

import (
	"context"
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/hydro"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string        { return "hydrology" }
func (Stage) Version() int        { return 1 }
func (Stage) Deps() []string      { return []string{"erosion", "climate"} }
func (Stage) ParamKeys() []string { return []string{"riverThreshold", "lakeEvaporation"} }

const (
	floodEps   = 1e-3
	lakeDepth  = 0.5      // m of standing water that makes a cell part of a depression
	lakeEvapMM = 70.0     // mm/yr of open-water evaporation per °C
	m3sPerMMkm = 3.171e-5 // 1 mm/yr over 1 km² in m³/s
)

type depression struct {
	cells   []int32
	roots   int   // members flooded from outside; all inflow passes through them
	outlet  int32 // the cell outside that the lake spills into
	first   int   // flood order of the first root
	inflow  float64
	outflow float64
	closed  bool // endorheic: evaporation takes everything
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	er := in.Get("erosion").(*world.Erosion)
	cl := in.Get("climate").(*world.Climate)
	g := grid.Get(er.Level)
	n := g.N
	ocean := er.Ocean
	km2 := geo.EarthRadiusKm * geo.EarthRadiusKm

	h := make([]float64, n)
	runoff := make([]float64, n) // m³/s generated in the cell
	evap := make([]float64, n)   // m³/s a lake surface in this cell would lose
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			h[i] = float64(er.Elevation[i])
			if ocean[i] != 0 {
				continue
			}
			pr := float64(cl.PrecipA[i] + cl.PrecipB[i])
			t := 0.5 * float64(cl.TempA[i]+cl.TempB[i])
			a := float64(g.Area[i]) * km2
			runoff[i] = hydro.Runoff(pr, t) * a * m3sPerMMkm
			evap[i] = math.Max(0, lakeEvapMM*math.Max(0, t)*p.LakeEvaporation-pr) * a * m3sPerMMkm
		}
	})

	// 1. Priority-flood again, this time to find depressions.
	fl := hydro.PriorityFlood(g, h, ocean, floodEps)
	rec := hydro.Receivers(g, fl, ocean)
	pos := make([]int32, n) // flood order index per land cell
	for k, i := range fl.Order {
		pos[i] = int32(k)
	}
	dep := make([]int32, n)
	for i := range dep {
		dep[i] = -1
	}
	wet := func(i int32) bool { return ocean[i] == 0 && fl.Filled[i]-h[i] > lakeDepth }
	var deps []*depression
	var stack []int32
	for _, s := range fl.Order {
		if !wet(s) || dep[s] >= 0 {
			continue
		}
		id := int32(len(deps))
		d := &depression{outlet: -1, first: n}
		dep[s] = id
		stack = append(stack[:0], s)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			d.cells = append(d.cells, i)
			for _, j := range g.Neighbors(int(i)) {
				if wet(j) && dep[j] < 0 {
					dep[j] = id
					stack = append(stack, j)
				}
			}
		}
		deps = append(deps, d)
	}
	// Inside a depression water follows the flood tree to the spill point.
	for _, d := range deps {
		for _, i := range d.cells {
			up := fl.Parent[i]
			rec[i] = up
			if up < 0 || dep[up] != dep[i] {
				d.roots++
				if int(pos[i]) < d.first {
					d.first, d.outlet = int(pos[i]), up
				}
			}
		}
	}
	progress(0.3, "depressions found")

	// 2–3. Discharge accumulated downstream; each depression is balanced
	// when all of its inflow has arrived.
	lake := make([]uint8, n)
	q := append([]float64(nil), runoff...)
	stats := world.HydroStats{}
	rootsLeft := make([]int, len(deps))
	for k, d := range deps {
		rootsLeft[k] = d.roots
	}
	settle := func(d *depression) {
		full := 0.0
		for _, i := range d.cells {
			full += evap[i]
		}
		if d.inflow >= full {
			// The lake fills to its spill height and overflows.
			for _, i := range d.cells {
				lake[i] = 1
			}
			d.outflow = d.inflow - full
			return
		}
		// Endorheic: the lake only grows until evaporation balances inflow.
		d.closed = true
		cells := append([]int32(nil), d.cells...)
		sort.Slice(cells, func(a, b int) bool {
			if h[cells[a]] != h[cells[b]] {
				return h[cells[a]] < h[cells[b]]
			}
			return cells[a] < cells[b]
		})
		left := d.inflow
		for _, i := range cells {
			if left < evap[i] {
				break
			}
			left -= evap[i]
			lake[i] = 1
		}
	}
	for k := len(fl.Order) - 1; k >= 0; k-- {
		i := fl.Order[k]
		r := rec[i]
		if id := dep[i]; id >= 0 && (r < 0 || dep[r] != id) {
			d := deps[id]
			d.inflow += q[i]
			if rootsLeft[id]--; rootsLeft[id] == 0 {
				settle(d)
				if d.outlet >= 0 && ocean[d.outlet] == 0 {
					q[d.outlet] += d.outflow
				}
			}
			continue
		}
		if r >= 0 && ocean[r] == 0 {
			q[r] += q[i]
		}
	}
	// Roots of one depression may spill toward different neighbours; route
	// them all to the single outlet so nothing flows twice.
	for _, d := range deps {
		for _, i := range d.cells {
			if r := rec[i]; r < 0 || dep[r] != dep[i] {
				rec[i] = d.outlet
			}
		}
	}

	// Closed basins drain inward, down the real terrain, to the lake at the
	// bottom rather than out through the spill point.
	for id, d := range deps {
		if !d.closed {
			continue
		}
		cells := append([]int32(nil), d.cells...)
		sort.Slice(cells, func(a, b int) bool {
			if h[cells[a]] != h[cells[b]] {
				return h[cells[a]] > h[cells[b]]
			}
			return cells[a] < cells[b]
		})
		// Discharge so far includes flow routed through the flood tree;
		// rebuild it from what entered each member from outside.
		for _, i := range cells {
			q[i] = runoff[i]
		}
		for _, i := range cells {
			for _, j := range g.Neighbors(int(i)) {
				if ocean[j] == 0 && dep[j] != int32(id) && rec[j] == i {
					q[i] += q[j]
				}
			}
		}
		for _, i := range cells {
			best, bestSlope := int32(-1), 0.0
			o := int(g.NbrOff[i])
			for k, j := range g.Neighbors(int(i)) {
				if dep[j] != int32(id) {
					continue
				}
				if drop := h[i] - h[j]; drop > 0 {
					if s := drop / float64(g.Dist[o+k]); s > bestSlope {
						best, bestSlope = j, s
					}
				}
			}
			rec[i] = best
			if best >= 0 {
				q[best] += q[i]
			} else {
				lake[i] = 1 // no undrained pits: the bottom holds a playa or salt lake
			}
		}
		stats.Lakes++
		if d.inflow < 0.5*p.RiverThreshold {
			stats.DryBasins++ // little more than a salt flat
		}
	}
	for _, d := range deps {
		if !d.closed {
			stats.Lakes++
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.6, "discharge accumulated")

	out := &world.Hydrology{Level: er.Level, Ocean: ocean, Receiver: rec, Lake: lake, Discharge: make([]float32, n)}
	for i := range q {
		if ocean[i] == 0 {
			out.Discharge[i] = float32(q[i])
			stats.MaxDischarge = math.Max(stats.MaxDischarge, q[i])
			if lake[i] != 0 {
				stats.LakeCells++
			}
		}
	}

	// Every land cell must reach the ocean or a lake.
	state := make([]uint8, n) // 0 unknown, 1 drains, 2 visiting
	var path []int32
	for i := 0; i < n; i++ {
		if ocean[i] != 0 || state[i] != 0 {
			continue
		}
		path = path[:0]
		c := int32(i)
		ok := true
		for {
			if c < 0 {
				ok = false
				break
			}
			if ocean[c] != 0 || lake[c] != 0 || state[c] == 1 {
				break
			}
			if state[c] == 2 {
				ok = false
				break
			}
			state[c] = 2
			path = append(path, c)
			c = rec[c]
		}
		for _, c := range path {
			state[c] = 1
			if !ok {
				stats.Undrained++
			}
		}
	}

	// 4. Rivers: cells above the discharge threshold, traced into polylines.
	out.Rivers = traceRivers(g, out, q, p.RiverThreshold, fl.Order, &stats)
	stats.Rivers = len(out.Rivers)
	out.Stats = stats
	progress(1, "done")
	return out, ctx.Err()
}

func lonLatDeg(p geo.Vec3) (float32, float32) {
	lon, lat := geo.LonLat(p)
	return float32(lon * 180 / math.Pi), float32(lat * 180 / math.Pi)
}

// traceRivers follows river cells from sources down to the ocean or a lake
// and cuts the network into polylines at confluences. Each polyline carries
// its Strahler order; each vertex its discharge.
func traceRivers(g *grid.Grid, hy *world.Hydrology, q []float64, threshold float64,
	order []int32, stats *world.HydroStats) []world.River {
	n := g.N
	river := make([]bool, n)
	for _, i := range order {
		river[i] = hy.Lake[i] == 0 && q[i] >= threshold
	}
	donors := make([]uint8, n)
	for _, i := range order {
		if river[i] {
			stats.RiverCells++
			if r := hy.Receiver[i]; r >= 0 && river[r] {
				donors[r]++
			}
		}
	}
	// Strahler order needs donors before receivers: sort by discharge is not
	// enough across lakes, so walk upstream-first by repeated relaxation.
	strahler := make([]uint8, n)
	maxIn := make([]uint8, n)
	ties := make([]uint8, n)
	pending := append([]uint8(nil), donors...)
	var ready []int32
	for _, i := range order {
		if river[i] && donors[i] == 0 {
			ready = append(ready, i)
		}
	}
	for len(ready) > 0 {
		i := ready[len(ready)-1]
		ready = ready[:len(ready)-1]
		s := maxIn[i]
		if ties[i] >= 2 {
			s++
		}
		if s == 0 {
			s = 1
		}
		strahler[i] = s
		if int(s) > stats.MaxOrder {
			stats.MaxOrder = int(s)
		}
		r := hy.Receiver[i]
		if r < 0 || !river[r] {
			continue
		}
		if s > maxIn[r] {
			maxIn[r], ties[r] = s, 1
		} else if s == maxIn[r] {
			ties[r]++
		}
		if pending[r]--; pending[r] == 0 {
			ready = append(ready, r)
		}
	}

	var rivers []world.River
	vertex := func(c int32, discharge float64) [3]float32 {
		lon, lat := lonLatDeg(g.Pos[c])
		return [3]float32{lon, lat, float32(discharge)}
	}
	for _, s := range order {
		// A polyline starts at a source or just below a confluence.
		if !river[s] || donors[s] == 1 {
			continue
		}
		pts := [][3]float32{vertex(s, q[s])}
		c := s
		for {
			r := hy.Receiver[c]
			if r < 0 {
				break
			}
			if !river[r] {
				// The mouth: ocean, lake, or a lake's shore.
				if hy.Ocean[r] != 0 || hy.Lake[r] != 0 {
					pts = append(pts, vertex(r, q[c]))
				}
				break
			}
			pts = append(pts, vertex(r, q[r]))
			if donors[r] != 1 {
				break // confluence: the next polyline starts here
			}
			c = r
		}
		if len(pts) < 2 {
			continue
		}
		rivers = append(rivers, world.River{Order: int(strahler[s]), Points: simplify(smooth(pts), 0.08*float32(g.Spacing*180/math.Pi))})
	}
	return rivers
}

// smooth relaxes interior vertices toward their neighbours to take the
// hexagon zig-zag out of a traced path. End points stay put.
func smooth(pts [][3]float32) [][3]float32 {
	if len(pts) < 3 {
		return pts
	}
	out := make([][3]float32, len(pts))
	copy(out, pts)
	for i := 1; i < len(pts)-1; i++ {
		a, b, c := pts[i-1], pts[i], pts[i+1]
		// Skip the antimeridian: averaging longitudes across it is meaningless.
		if math.Abs(float64(a[0]-b[0])) > 180 || math.Abs(float64(c[0]-b[0])) > 180 {
			continue
		}
		out[i][0] = 0.25*a[0] + 0.5*b[0] + 0.25*c[0]
		out[i][1] = 0.25*a[1] + 0.5*b[1] + 0.25*c[1]
	}
	return out
}

// simplify is Douglas–Peucker in lon/lat degrees.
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
		cosLat := float32(math.Cos(float64(pts[a][1]) * math.Pi / 180))
		ax, ay := pts[a][0]*cosLat, pts[a][1]
		bx, by := pts[b][0]*cosLat, pts[b][1]
		dx, dy := bx-ax, by-ay
		l := float32(math.Hypot(float64(dx), float64(dy)))
		worst, wd := -1, tol
		for k := a + 1; k < b; k++ {
			px, py := pts[k][0]*cosLat-ax, pts[k][1]-ay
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
	out := pts[:0:0]
	for i, k := range keep {
		if k {
			out = append(out, pts[i])
		}
	}
	return out
}
