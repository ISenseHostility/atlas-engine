package hydro

import (
	"sort"

	"planet/internal/grid"
)

// Lake evaporation: open water loses about this much per °C of mean
// temperature, less what falls on it.
const LakeEvapMM = 70.0 // mm/yr per °C

// LakeEvaporation is the net loss from a lake surface, mm/yr, for a yearly
// precipitation (mm), mean temperature (°C) and a scale on evaporation.
func LakeEvaporation(precip, temp, scale float64) float64 {
	return max(0, LakeEvapMM*max(0, temp)*scale-precip)
}

// A Basin is a closed hollow: land cells that stand under water once the
// surface is flooded from the ocean.
type Basin struct {
	Cells   []int32
	Outlet  int32   // the cell outside that the basin spills into; -1 if none
	Inflow  float64 // all that reaches the basin, its own runoff included
	Outflow float64 // what spills over when it is full
	Closed  bool    // endorheic: evaporation takes everything before it fills
	roots   int     // members flooded from outside; all inflow passes through them
	first   int     // flood order of the first root
}

// Basins is the water balance of a surface: every hollow, whether the climate
// fills it, and the discharge with full basins spilling downstream.
type Basins struct {
	Flood    *Flood
	Receiver []int32 // downstream cell; inside a basin the way to its spill point, and the basin's way out is its outlet
	Basin    []int32 // basin id per cell, -1 outside every basin
	List     []*Basin
	Q        []float64 // discharge, in the units of runoff
	Lake     []uint8   // 1 where the balance leaves standing water
}

// Balance finds the basins of h deeper than depth and settles each one when
// all its inflow has arrived: a basin whose inflow outdoes the evaporation
// over its whole floor fills to its spill height and overflows; any other
// holds a lake that grows from the bottom until evaporation takes all that
// arrives. runoff and evap are per cell, in one unit of flow; steps is as for
// PriorityFlood.
func Balance(g *grid.Grid, h []float64, ocean []uint8, steps, runoff, evap []float64, eps, depth float64) *Basins {
	n := g.N
	fl := PriorityFlood(g, h, ocean, steps, eps)
	rec := Receivers(g, fl, ocean)
	pos := make([]int32, n) // flood order index per land cell
	for k, i := range fl.Order {
		pos[i] = int32(k)
	}
	dep := make([]int32, n)
	for i := range dep {
		dep[i] = -1
	}
	wet := func(i int32) bool { return ocean[i] == 0 && fl.Filled[i]-h[i] > depth }
	var deps []*Basin
	var stack []int32
	for _, s := range fl.Order {
		if !wet(s) || dep[s] >= 0 {
			continue
		}
		id := int32(len(deps))
		d := &Basin{Outlet: -1, first: n}
		dep[s] = id
		stack = append(stack[:0], s)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			d.Cells = append(d.Cells, i)
			for _, j := range g.Neighbors(int(i)) {
				if wet(j) && dep[j] < 0 {
					dep[j] = id
					stack = append(stack, j)
				}
			}
		}
		deps = append(deps, d)
	}
	// Inside a basin water follows the flood tree to the spill point.
	for _, d := range deps {
		for _, i := range d.Cells {
			up := fl.Parent[i]
			rec[i] = up
			if up < 0 || dep[up] != dep[i] {
				d.roots++
				if int(pos[i]) < d.first {
					d.first, d.Outlet = int(pos[i]), up
				}
			}
		}
	}

	// Discharge accumulated downstream; each basin is balanced when all of
	// its inflow has arrived.
	lake := make([]uint8, n)
	q := append([]float64(nil), runoff...)
	rootsLeft := make([]int, len(deps))
	for k, d := range deps {
		rootsLeft[k] = d.roots
	}
	settle := func(d *Basin) {
		full := 0.0
		for _, i := range d.Cells {
			full += evap[i]
		}
		if d.Inflow >= full {
			// The lake fills to its spill height and overflows.
			for _, i := range d.Cells {
				lake[i] = 1
			}
			d.Outflow = d.Inflow - full
			return
		}
		// Endorheic: the lake only grows until evaporation balances inflow.
		d.Closed = true
		cells := append([]int32(nil), d.Cells...)
		sort.Slice(cells, func(a, b int) bool {
			if h[cells[a]] != h[cells[b]] {
				return h[cells[a]] < h[cells[b]]
			}
			return cells[a] < cells[b]
		})
		left := d.Inflow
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
			d.Inflow += q[i]
			if rootsLeft[id]--; rootsLeft[id] == 0 {
				settle(d)
				if d.Outlet >= 0 && ocean[d.Outlet] == 0 {
					q[d.Outlet] += d.Outflow
				}
			}
			continue
		}
		if r >= 0 && ocean[r] == 0 {
			q[r] += q[i]
		}
	}
	// Roots of one basin may spill toward different neighbours; route them
	// all to the single outlet so nothing flows twice.
	for _, d := range deps {
		for _, i := range d.Cells {
			if r := rec[i]; r < 0 || dep[r] != dep[i] {
				rec[i] = d.Outlet
			}
		}
	}
	return &Basins{Flood: fl, Receiver: rec, Basin: dep, List: deps, Q: q, Lake: lake}
}
