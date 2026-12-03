package region

import (
	"planet/internal/grid"
	"planet/internal/hydro"
	"planet/internal/noise"
	"planet/internal/pq"
)

// flooder is a priority-flood like hydro's, with one change for a fine
// raster: the small step that keeps a filled hollow draining grows by a
// different amount on every pixel. With an even step the water leaves a
// flat along dead-straight lines from its spill point; with an uneven one it
// finds a winding way, as a river across a marsh does.
type flooder struct {
	g      *grid.Grid
	mask   []uint8 // 1 = outlet: the sea and the raster's edge
	step   []float64
	shore  []int32
	closed []bool
	heap   *pq.MinHeap
	out    hydro.Flood
}

func newFlooder(g *grid.Grid, mask []uint8, seed int64) *flooder {
	n := g.N
	fl := &flooder{g: g, mask: mask, closed: make([]bool, n), heap: pq.New(n / 8), step: make([]float64, n)}
	land := 0
	for i := 0; i < n; i++ {
		if mask[i] == 0 {
			land++
			continue
		}
		for _, j := range g.Neighbors(i) {
			if mask[j] == 0 {
				fl.shore = append(fl.shore, int32(i))
				break
			}
		}
	}
	// Corridors at a few scales, and a little grain on every pixel.
	nz := noise.New(seed)
	f0 := 1 / (40 * g.Spacing)
	for i := range fl.step {
		c := nz.FBM(g.Pos[i], f0, 4, 2.2, 0.6)
		u := uint32(i)*2654435761 ^ uint32(seed)
		grain := float64(u>>8&0xffff) / 65535
		fl.step[i] = floodEps * (0.05 + 3*c*c + 0.6*grain)
	}
	fl.out = hydro.Flood{Filled: make([]float64, n), Parent: make([]int32, n), Order: make([]int32, 0, land)}
	return fl
}

// flood floods the surface h. The result is overwritten by the next call.
func (fl *flooder) flood(h []float64) *hydro.Flood {
	g, mask, f, heap := fl.g, fl.mask, &fl.out, fl.heap
	copy(f.Filled, h)
	f.Order = f.Order[:0]
	heap.Reset()
	for i := range fl.closed {
		fl.closed[i] = mask[i] != 0
		f.Parent[i] = -1
	}
	for _, i := range fl.shore {
		heap.Push(pq.Item{Key: h[i], Idx: i})
	}
	for heap.Len() > 0 {
		c := heap.Pop().Idx
		if mask[c] == 0 {
			f.Order = append(f.Order, c)
		}
		for _, j := range g.Neighbors(int(c)) {
			if fl.closed[j] {
				continue
			}
			fl.closed[j] = true
			v := max(h[j], f.Filled[c]+fl.step[j])
			f.Filled[j] = v
			f.Parent[j] = c
			heap.Push(pq.Item{Key: v, Idx: j})
		}
	}
	return f
}
