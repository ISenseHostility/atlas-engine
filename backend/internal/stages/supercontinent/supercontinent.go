// Package supercontinent is stage 1: one landmass of continental crust,
// built around a few cratons, covering an exact share of the sphere.
package supercontinent

import (
	"context"
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/noise"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/pq"
	"planet/internal/rng"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string   { return "supercontinent" }
func (Stage) Version() int   { return 2 }
func (Stage) Deps() []string { return nil }
func (Stage) ParamKeys() []string {
	return []string{"seed", "importId", "planetRadius", "tectonicLevel", "continentalPct", "cratonCount", "coastRoughness"}
}

func smoothstep(a, b, x float64) float64 {
	t := (x - a) / (b - a)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// randomInCap picks a point uniformly inside the spherical cap of angular
// radius r around c.
func randomInCap(r *rand.Rand, c geo.Vec3, radius float64) geo.Vec3 {
	cosT := 1 - r.Float64()*(1-math.Cos(radius))
	sinT := math.Sqrt(math.Max(0, 1-cosT*cosT))
	phi := r.Float64() * 2 * math.Pi
	e, n := geo.East(c), geo.North(c)
	return c.Scale(cosT).Add(e.Scale(sinT * math.Cos(phi))).Add(n.Scale(sinT * math.Sin(phi))).Norm()
}

func (s Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	g := grid.Get(p.TectonicLevel)
	frac := p.ContinentalPct() / 100
	seed := p.MasterSeed()

	// 1. Craton centres inside one cap, Poisson-disc spaced.
	z := 2*r.Float64() - 1
	phi := r.Float64() * 2 * math.Pi
	center := geo.Vec3{X: math.Sqrt(1-z*z) * math.Cos(phi), Y: math.Sqrt(1-z*z) * math.Sin(phi), Z: z}
	capR := math.Acos(1 - 2*frac) // a cap of this radius holds the target area
	type craton struct {
		c geo.Vec3
		r float64
	}
	var cratons []craton
	minDist := 1.3 * capR / math.Sqrt(float64(p.CratonCount))
	for fails := 0; len(cratons) < p.CratonCount; {
		c := randomInCap(r, center, 0.8*capR)
		ok := true
		for _, o := range cratons {
			if geo.Dist(c, o.c) < minDist {
				ok = false
				break
			}
		}
		if !ok {
			if fails++; fails%30 == 0 {
				minDist *= 0.9
			}
			continue
		}
		cratons = append(cratons, craton{c, capR * (0.28 + 0.14*r.Float64())})
	}
	progress(0.1, "cratons placed")

	// 2. Continentalness: smooth caps plus domain-warped fBm.
	rough := p.CoastRoughness
	nz := noise.New(rng.Derive(seed, "supercontinent/shape"))
	wz := noise.New(rng.Derive(seed, "supercontinent/warp"))
	s2 := make([]float32, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			pos := g.Pos[i]
			v := 0.9 * (1 - smoothstep(0, 1.25*capR, geo.Dist(pos, center)))
			for _, c := range cratons {
				v = math.Max(v, 1-smoothstep(0, 0.8*capR, geo.Dist(pos, c.c)))
			}
			w := wz.Warp(pos, 1.5, 0.25*rough)
			v += (0.12 + 0.45*rough) * nz.FBM(w, 2.2, 5, 2, 0.5)
			s2[i] = float32(v)
		}
	})

	// 3. Percentile threshold, keep the main component, then grow it
	// best-first until the area is exact.
	order := make([]int32, g.N)
	for i := range order {
		order[i] = int32(i)
	}
	sort.Slice(order, func(a, b int) bool {
		if s2[order[a]] != s2[order[b]] {
			return s2[order[a]] > s2[order[b]]
		}
		return order[a] < order[b]
	})
	target := frac * 4 * math.Pi
	above := make([]bool, g.N)
	acc := 0.0
	for _, i := range order {
		if acc >= target {
			break
		}
		above[i] = true
		acc += float64(g.Area[i])
	}
	comp := make([]int32, g.N)
	for i := range comp {
		comp[i] = -1
	}
	bestComp, bestArea, nComp := int32(-1), 0.0, int32(0)
	var stack []int32
	for s0 := 0; s0 < g.N; s0++ {
		if !above[s0] || comp[s0] >= 0 {
			continue
		}
		id := nComp
		nComp++
		area := 0.0
		comp[s0] = id
		stack = append(stack[:0], int32(s0))
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			area += float64(g.Area[i])
			for _, j := range g.Neighbors(int(i)) {
				if above[j] && comp[j] < 0 {
					comp[j] = id
					stack = append(stack, j)
				}
			}
		}
		if area > bestArea {
			bestComp, bestArea = id, area
		}
	}
	land := make([]bool, g.N)
	queued := make([]bool, g.N)
	heap := pq.New(1024)
	area := 0.0
	push := func(i int32) {
		for _, j := range g.Neighbors(int(i)) {
			if !land[j] && !queued[j] {
				queued[j] = true
				heap.Push(pq.Item{Key: -float64(s2[j]), Idx: j})
			}
		}
	}
	for i := 0; i < g.N; i++ {
		if comp[i] == bestComp {
			land[i] = true
			area += float64(g.Area[i])
		}
	}
	for i := 0; i < g.N; i++ {
		if land[i] {
			push(int32(i))
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		a := float64(g.Area[it.Idx])
		if area+a/2 > target {
			break
		}
		land[it.Idx] = true
		area += a
		push(it.Idx)
	}
	progress(0.6, "coastline fixed")

	// 4. Initial crust.
	coastDist := make([]int32, g.N)
	for i := range coastDist {
		coastDist[i] = -1
	}
	var queue []int32
	for i := 0; i < g.N; i++ {
		if !land[i] {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if !land[j] {
				coastDist[i] = 0
				queue = append(queue, int32(i))
				break
			}
		}
	}
	for h := 0; h < len(queue); h++ {
		i := queue[h]
		for _, j := range g.Neighbors(int(i)) {
			if land[j] && coastDist[j] < 0 {
				coastDist[j] = coastDist[i] + 1
				queue = append(queue, j)
			}
		}
	}
	out := &world.Supercontinent{
		Level: g.Level, Center: center, Fraction: area / (4 * math.Pi),
		Crust: make([]uint8, g.N), Thickness: make([]float32, g.N),
		Elevation: make([]float32, g.N), Craton: make([]float32, g.N),
	}
	en := noise.New(rng.Derive(seed, "supercontinent/elevation"))
	km := g.SpacingKm(p.RadiusKm())
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if !land[i] {
				out.Crust[i] = world.Oceanic
				out.Thickness[i] = 7
				out.Elevation[i] = -4000
				continue
			}
			pos := g.Pos[i]
			cr := 0.0
			for _, c := range cratons {
				cr = math.Max(cr, 1-smoothstep(0.55, 1.0, geo.Dist(pos, c.c)/c.r))
			}
			dKm := float64(coastDist[i]) * km
			interior := smoothstep(0, 900, dKm)
			n := en.FBM(pos, 5, 4, 2, 0.5)
			out.Crust[i] = world.Continental
			out.Craton[i] = float32(cr)
			// The crust thickens inland and under the cratons, and thins
			// toward the coast, a rifted margin from an older break-up. Its
			// height follows from its thickness.
			thick := math.Min(35+3*interior+6*cr+1.5*n, world.MarginThickness(dKm))
			out.Thickness[i] = float32(thick)
			out.Elevation[i] = float32(world.CrustElevation(thick) + 40*n)
		}
	})
	progress(1, "done")
	return out, ctx.Err()
}
