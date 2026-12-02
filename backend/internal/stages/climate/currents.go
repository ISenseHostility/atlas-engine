package climate

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/world"
)

const (
	currentLevel     = 6  // the Stommel solve runs on this grid, then upsamples
	minLandmassCells = 4  // smaller islands are dropped so water flows through them
	maxLandmasses    = 24 // keeps the island-rule system small
	openBandBoost    = 4.0
	currentCap       = 3.0 // fastest current kept, in units of a strong one
)

// operator is the discretised Stommel operator r∇²ψ + β ∂ψ/∂x on the ocean
// cells of a grid, with ψ fixed on land. β = cos(lat) in units of 2Ω/R.
type operator struct {
	g     *grid.Grid
	label []int16
	r     []float64 // friction per cell
	a     []float64 // per ring entry: coefficient of (ψ_j - ψ_i)
	diag  []float64
	ocean []int32 // the cells to solve, in sweep order
}

func newOperator(g *grid.Grid, label []int16) *operator {
	op := &operator{g: g, label: label, r: make([]float64, g.N),
		a: make([]float64, len(g.Nbr)), diag: make([]float64, g.N)}

	// Linear friction overestimates circumpolar transport, so friction is
	// raised in latitude bands with no land barrier.
	const bins = 90
	hasLand := make([]bool, bins)
	bin := func(p geo.Vec3) int {
		_, lat := geo.LonLat(p)
		b := int((lat/math.Pi + 0.5) * bins)
		return max(0, min(bins-1, b))
	}
	for i, l := range label {
		if l >= 0 {
			hasLand[bin(g.Pos[i])] = true
		}
	}
	open := make([]float64, bins)
	for b := range open {
		n, s := 0, 0.0
		for d := -2; d <= 2; d++ {
			if k := b + d; k >= 0 && k < bins {
				n++
				if !hasLand[k] {
					s++
				}
			}
		}
		open[b] = s / float64(n)
	}
	// r/β stays above the half-cell limit that keeps the scheme monotone,
	// and gives a western boundary layer about 1.5 cells wide at the equator.
	r0 := 1.5 * g.Spacing
	for i := range op.r {
		op.r[i] = r0 * (1 + openBandBoost*open[bin(g.Pos[i])])
	}

	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if label[i] >= 0 {
				continue
			}
			p := g.Pos[i]
			ex := geo.East(p)
			ey := p.Cross(ex)
			o, e := int(g.NbrOff[i]), int(g.NbrOff[i+1])
			// Least-squares east-derivative weights for this ring.
			var sxx, sxy, syy float64
			var xs, ys [6]float64
			for k := o; k < e; k++ {
				t := geo.Tangent(p, g.Pos[g.Nbr[k]]).Norm().Scale(float64(g.Dist[k]))
				xs[k-o], ys[k-o] = t.Dot(ex), t.Dot(ey)
				sxx += xs[k-o] * xs[k-o]
				sxy += xs[k-o] * ys[k-o]
				syy += ys[k-o] * ys[k-o]
			}
			det := sxx*syy - sxy*sxy
			beta := math.Sqrt(math.Max(0, 1-p.Z*p.Z))
			d := 0.0
			for k := o; k < e; k++ {
				j := g.Nbr[k]
				east := (xs[k-o]*syy - ys[k-o]*sxy) / det
				a := 0.5*(op.r[i]+op.r[j])*float64(g.EdgeLen[k])/float64(g.Dist[k])/float64(g.Area[i]) + beta*east
				if a < 0 {
					a = 0
				}
				op.a[k] = a
				d += a
			}
			op.diag[i] = d
		}
	})
	for i, l := range label {
		if l < 0 {
			op.ocean = append(op.ocean, int32(i))
		}
	}
	// The sweeps run from east to west. That is the way the β term carries
	// a change across an ocean, so one sweep takes it the whole way where a
	// sweep in any other order would move it a cell or two.
	lon := make([]float64, g.N)
	for i, p := range g.Pos {
		lon[i], _ = geo.LonLat(p)
	}
	sort.SliceStable(op.ocean, func(a, b int) bool { return lon[op.ocean[a]] > lon[op.ocean[b]] })
	return op
}

// solve finds ψ with Σ a_ij (ψ_j - ψ_i) = rhs_i on ocean cells and
// ψ = bc(landmass) on land, by SOR.
func (op *operator) solve(rhs []float64, bc func(l int16) float64) []float64 {
	g := op.g
	psi := make([]float64, g.N)
	for i, l := range op.label {
		if l >= 0 {
			psi[i] = bc(l)
		}
	}
	// The β term makes the operator lopsided, and heavy over-relaxation
	// then slows the sweeps down instead of speeding them up.
	const omega, maxIter, tol = 1.2, 4000, 2e-5
	for it := 0; it < maxIter; it++ {
		maxDelta, maxAbs := 0.0, 0.0
		for _, i := range op.ocean {
			if op.diag[i] == 0 {
				continue
			}
			s := 0.0
			for k := g.NbrOff[i]; k < g.NbrOff[i+1]; k++ {
				s += op.a[k] * psi[g.Nbr[k]]
			}
			if rhs != nil {
				s -= rhs[i]
			}
			v := psi[i] + omega*(s/op.diag[i]-psi[i])
			if d := math.Abs(v - psi[i]); d > maxDelta {
				maxDelta = d
			}
			if av := math.Abs(v); av > maxAbs {
				maxAbs = av
			}
			psi[i] = v
		}
		if maxDelta <= tol*maxAbs || maxAbs == 0 {
			break
		}
	}
	return psi
}

// BuildBasis labels the landmasses of an ocean mask and solves one unit
// streamfunction per landmass. It depends only on the land mask, so it is
// computed alongside sea level and reused by every climate tweak.
func BuildBasis(level int, ocean []uint8) *world.CurrentBasis {
	gs := grid.Get(level)
	gc := grid.Get(min(currentLevel, level))
	land := make([]float32, gs.N)
	for i, o := range ocean {
		if o == 0 {
			land[i] = 1
		}
	}
	lc := grid.Restrict(gs, gc, land)

	comp := make([]int32, gc.N)
	for i := range comp {
		comp[i] = -1
	}
	type cinfo struct {
		id, size, first int32
	}
	var comps []cinfo
	var stack []int32
	for s := 0; s < gc.N; s++ {
		if lc[s] <= 0.5 || comp[s] >= 0 {
			continue
		}
		id := int32(len(comps))
		size := int32(0)
		comp[s] = id
		stack = append(stack[:0], int32(s))
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			size++
			for _, j := range gc.Neighbors(int(i)) {
				if lc[j] > 0.5 && comp[j] < 0 {
					comp[j] = id
					stack = append(stack, j)
				}
			}
		}
		comps = append(comps, cinfo{id, size, int32(s)})
	}
	sort.Slice(comps, func(a, b int) bool {
		if comps[a].size != comps[b].size {
			return comps[a].size > comps[b].size
		}
		return comps[a].first < comps[b].first
	})
	rank := make([]int16, len(comps))
	k := 0
	for _, c := range comps {
		if c.size >= minLandmassCells && k < maxLandmasses {
			rank[c.id] = int16(k)
			k++
		} else {
			rank[c.id] = -1
		}
	}
	b := &world.CurrentBasis{Level: gc.Level, Label: make([]int16, gc.N), K: k, Psi: make([][]float32, k)}
	for i := range b.Label {
		b.Label[i] = -1
		if comp[i] >= 0 {
			b.Label[i] = rank[comp[i]]
		}
	}
	if k > 1 {
		op := newOperator(gc, b.Label)
		par.Do(k-1, func(n int) {
			m := int16(n + 1)
			sol := op.solve(nil, func(l int16) float64 {
				if l == m {
					return 1
				}
				return 0
			})
			f := make([]float32, len(sol))
			for i, v := range sol {
				f[i] = float32(v)
			}
			b.Psi[m] = f
		})
	}
	return b
}

// solveCurrents solves the Stommel model for the wind stress tau (3D tangent
// vectors on the basis grid) and returns the surface current per cell,
// scaled so strong currents are about 1. The narrow boundary currents run
// faster than that, up to currentCap.
//
// ψ is constant along each coast, with one constant per landmass. The
// constants come from the island rule: around each landmass friction
// balances wind, r·∮u·dl = ∮τ·dl. With ψ = ψ₀ + Σ c_k ψ_k that is a small
// K×K linear system.
func solveCurrents(b *world.CurrentBasis, tau []geo.Vec3) []geo.Vec3 {
	g := grid.Get(b.Level)
	op := newOperator(g, b.Label)

	// circ is τ integrated along the Voronoi edge between i and ring entry k,
	// counter-clockwise around i.
	circ := func(i int, k int32) float64 {
		j := g.Nbr[k]
		p := g.Pos[i]
		n := geo.Tangent(p, g.Pos[j]).Norm()
		mid := tau[i].Add(tau[j]).Scale(0.5)
		return float64(g.EdgeLen[k]) * mid.Dot(p.Cross(n))
	}

	rhs := make([]float64, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if b.Label[i] >= 0 {
				continue
			}
			s := 0.0
			for k := g.NbrOff[i]; k < g.NbrOff[i+1]; k++ {
				s += circ(i, k)
			}
			rhs[i] = s / float64(g.Area[i])
		}
	})
	psi := op.solve(rhs, func(int16) float64 { return 0 })

	if n := b.K - 1; n > 0 {
		m := make([][]float64, n)
		for k := range m {
			m[k] = make([]float64, n+1)
		}
		for i := 0; i < g.N; i++ {
			l := int(b.Label[i])
			if l < 1 {
				continue
			}
			row := m[l-1]
			for k := g.NbrOff[i]; k < g.NbrOff[i+1]; k++ {
				j := g.Nbr[k]
				if b.Label[j] >= 0 {
					continue
				}
				w := 0.5 * (op.r[i] + op.r[j]) * float64(g.EdgeLen[k]) / float64(g.Dist[k])
				row[l-1] -= w
				for q := 1; q < b.K; q++ {
					row[q-1] += w * float64(b.Psi[q][j])
				}
				row[n] += circ(i, k) - w*psi[j]
			}
		}
		c := gaussSolve(m)
		for i := range psi {
			if l := b.Label[i]; l >= 1 {
				psi[i] = c[l-1]
				continue
			} else if l == 0 {
				continue
			}
			for q := 1; q < b.K; q++ {
				psi[i] += c[q-1] * float64(b.Psi[q][i])
			}
		}
	}

	psi32 := make([]float32, g.N)
	for i, v := range psi {
		psi32[i] = float32(v)
	}
	cur := make([]geo.Vec3, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if b.Label[i] < 0 {
				cur[i] = g.Pos[i].Cross(g.Gradient(psi32, i)) // u = ẑ × ∇ψ
			}
		}
	})
	var speeds []float64
	for i, v := range cur {
		if b.Label[i] < 0 {
			speeds = append(speeds, v.Len())
		}
	}
	if len(speeds) == 0 {
		return cur
	}
	sort.Float64s(speeds)
	ref := speeds[len(speeds)*98/100]
	if ref <= 0 {
		return cur
	}
	for i, v := range cur {
		v = v.Scale(1 / ref)
		if s := v.Len(); s > currentCap {
			v = v.Scale(currentCap / s)
		}
		cur[i] = v
	}
	return cur
}

// gaussSolve solves the augmented system m·x = last column, with partial pivoting.
func gaussSolve(m [][]float64) []float64 {
	n := len(m)
	for c := 0; c < n; c++ {
		piv := c
		for r := c + 1; r < n; r++ {
			if math.Abs(m[r][c]) > math.Abs(m[piv][c]) {
				piv = r
			}
		}
		m[c], m[piv] = m[piv], m[c]
		if m[c][c] == 0 {
			continue
		}
		for r := c + 1; r < n; r++ {
			f := m[r][c] / m[c][c]
			if f == 0 {
				continue
			}
			for k := c; k <= n; k++ {
				m[r][k] -= f * m[c][k]
			}
		}
	}
	x := make([]float64, n)
	for r := n - 1; r >= 0; r-- {
		s := m[r][n]
		for k := r + 1; k < n; k++ {
			s -= m[r][k] * x[k]
		}
		if m[r][r] != 0 {
			x[r] = s / m[r][r]
		}
	}
	return x
}
