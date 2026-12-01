// Package hydro holds the flow-routing pieces erosion and hydrology share:
// priority-flood pit removal, receivers and runoff.
package hydro

import (
	"math"

	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/pq"
)

// Flood is the result of a priority-flood from the ocean.
type Flood struct {
	Filled []float64 // water-filled surface: every land cell drains along it
	Order  []int32   // land cells, outlets first: a cell's receiver always comes before it
	Parent []int32   // the cell each land cell was flooded from; -1 for ocean
}

// PriorityFlood fills pits with an epsilon gradient (Barnes, Lehman & Mulla,
// 2014), so every land cell has a strictly lower neighbour on Filled.
func PriorityFlood(g *grid.Grid, h []float64, ocean []uint8, eps float64) *Flood {
	n := g.N
	f := &Flood{Filled: append([]float64(nil), h...), Parent: make([]int32, n)}
	closed := make([]bool, n)
	heap := pq.New(n / 8)
	land := 0
	for i := 0; i < n; i++ {
		f.Parent[i] = -1
		if ocean[i] == 0 {
			land++
			continue
		}
		closed[i] = true
		for _, j := range g.Neighbors(i) {
			if ocean[j] == 0 {
				heap.Push(pq.Item{Key: h[i], Idx: int32(i)})
				break
			}
		}
	}
	f.Order = make([]int32, 0, land)
	for heap.Len() > 0 {
		it := heap.Pop()
		c := it.Idx
		if ocean[c] == 0 {
			f.Order = append(f.Order, c)
		}
		for _, j := range g.Neighbors(int(c)) {
			if closed[j] {
				continue
			}
			closed[j] = true
			v := math.Max(h[j], f.Filled[c]+eps)
			f.Filled[j] = v
			f.Parent[j] = c
			heap.Push(pq.Item{Key: v, Idx: j})
		}
	}
	return f
}

// Receivers gives each land cell its steepest-descent neighbour on the filled
// surface (-1 for ocean cells).
func Receivers(g *grid.Grid, f *Flood, ocean []uint8) []int32 {
	rec := make([]int32, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			rec[i] = -1
			if ocean[i] != 0 {
				continue
			}
			best, bestSlope := f.Parent[i], 0.0
			o := int(g.NbrOff[i])
			for k, j := range g.Neighbors(i) {
				if drop := f.Filled[i] - f.Filled[j]; drop > 0 {
					if s := drop / float64(g.Dist[o+k]); s > bestSlope {
						best, bestSlope = j, s
					}
				}
			}
			rec[i] = best
		}
	})
	return rec
}

// Runoff is yearly runoff in mm from precipitation (mm/yr) and mean
// temperature (°C): P minus Turc's actual evapotranspiration, with a small
// floor so even deserts have a drainage pattern.
func Runoff(precip, temp float64) float64 {
	if precip <= 0 {
		return 0
	}
	t := math.Max(-10, temp)
	l := math.Max(50, 300+25*t+0.05*t*t*t)
	et := precip / math.Sqrt(0.9+(precip/l)*(precip/l))
	return math.Max(precip-math.Min(et, precip), 0.03*precip)
}

// PET is a potential evapotranspiration estimate in mm/yr (Turc's L).
func PET(temp float64) float64 {
	t := math.Max(-10, temp)
	return math.Max(50, 300+25*t+0.05*t*t*t)
}
