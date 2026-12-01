package world

import (
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
)

// ClassifyBoundaries marks every cell that touches another plate as
// convergent, divergent or transform, from the plates' relative velocity
// across the boundary. omega is indexed by plate id (rad/Myr).
func ClassifyBoundaries(g *grid.Grid, plate []uint16, omega []geo.Vec3) []uint8 {
	out := make([]uint8, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			a := plate[i]
			p := g.Pos[i]
			var n geo.Vec3
			other := -1
			for _, j := range g.Neighbors(i) {
				if plate[j] != a {
					n = n.Add(geo.Tangent(p, g.Pos[j]).Norm())
					if other < 0 {
						other = int(plate[j])
					}
				}
			}
			if other < 0 {
				continue
			}
			if int(a) >= len(omega) || other >= len(omega) {
				out[i] = BoundTransform
				continue
			}
			v := omega[a].Sub(omega[other]).Cross(p) // velocity of this plate relative to the other
			speed := v.Len()
			nl := n.Len()
			if speed < 1e-9 || nl < 1e-9 {
				out[i] = BoundTransform
				continue
			}
			c := v.Dot(n) / nl
			switch {
			case c > 0.2*speed:
				out[i] = BoundConvergent
			case c < -0.2*speed:
				out[i] = BoundDivergent
			default:
				out[i] = BoundTransform
			}
		}
	})
	return out
}

// Percentile returns the value v such that the cells with f < v hold `frac`
// of the total area (serial, ties broken by index, so it is deterministic).
// It also returns the area fraction actually below v.
func Percentile(f []float32, area []float32, frac float64) (float32, float64) {
	idx := make([]int32, len(f))
	for i := range idx {
		idx[i] = int32(i)
	}
	sort.Slice(idx, func(a, b int) bool {
		fa, fb := f[idx[a]], f[idx[b]]
		if fa != fb {
			return fa < fb
		}
		return idx[a] < idx[b]
	})
	total := 0.0
	for _, a := range area {
		total += float64(a)
	}
	target := frac * total
	acc := 0.0
	for k, i := range idx {
		a := float64(area[i])
		if acc+a/2 > target {
			// Everything before k is below the threshold.
			if k == 0 {
				return f[i], 0
			}
			lo := f[idx[k-1]]
			v := lo + (f[i]-lo)/2
			if v <= lo { // equal neighbours: cut exactly at this value
				v = f[i]
			}
			return v, acc / total
		}
		acc += a
	}
	last := f[idx[len(idx)-1]]
	return last + 1, 1
}
