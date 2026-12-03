// Package plates is stage 2: rift the supercontinent into plates, give each
// an Euler pole, and age the ocean floor.
package plates

import (
	"context"
	"math"
	"math/rand/v2"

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

func (Stage) Name() string   { return "plates" }
func (Stage) Version() int   { return 1 }
func (Stage) Deps() []string { return []string{"supercontinent"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "continentalPlates", "oceanicPlates", "riftWiggle", "speedMin", "speedMax"}
}

const (
	maxOceanAge = 180.0 // Myr
	riftWidthKm = 150.0
	wCraton     = 3.0
)

// pickSeeds dart-throws k cells out of set, at least minDist from every seed
// placed so far; the distance relaxes when the darts keep missing.
func pickSeeds(r *rand.Rand, g *grid.Grid, set []int32, k int, taken *[]geo.Vec3) []int32 {
	if len(set) == 0 || k <= 0 {
		return nil
	}
	if k > len(set) {
		k = len(set)
	}
	area := 0.0
	for _, i := range set {
		area += float64(g.Area[i])
	}
	minDist := 0.9 * math.Sqrt(area/float64(k))
	used := map[int32]bool{}
	var out []int32
	for fails := 0; len(out) < k; {
		c := set[r.IntN(len(set))]
		ok := !used[c]
		if ok {
			for _, t := range *taken {
				if geo.Dist(g.Pos[c], t) < minDist {
					ok = false
					break
				}
			}
		}
		if !ok {
			if fails++; fails%40 == 0 {
				minDist *= 0.93
			}
			continue
		}
		used[c] = true
		out = append(out, c)
		*taken = append(*taken, g.Pos[c])
	}
	return out
}

func randomTangent(r *rand.Rand, p geo.Vec3) geo.Vec3 {
	a := r.Float64() * 2 * math.Pi
	return geo.East(p).Scale(math.Cos(a)).Add(geo.North(p).Scale(math.Sin(a)))
}

func (s Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	sc := in.Get("supercontinent").(*world.Supercontinent)
	g := grid.Get(sc.Level)
	seed := p.MasterSeed()
	radiusKm := p.RadiusKm()

	// 1. Seeds: Kc inside the supercontinent, Ko in the ocean.
	var cont, ocean []int32
	for i := 0; i < g.N; i++ {
		if sc.Crust[i] == world.Continental {
			cont = append(cont, int32(i))
		} else {
			ocean = append(ocean, int32(i))
		}
	}
	var taken []geo.Vec3
	contSeeds := pickSeeds(r, g, cont, p.ContinentalPlates, &taken)
	oceanSeeds := pickSeeds(r, g, ocean, p.OceanicPlates, &taken)
	seeds := append(append([]int32{}, contSeeds...), oceanSeeds...)
	nPlates := len(seeds)

	// 2. Grow plates with a multi-source Dijkstra. Old cratons are cheap to
	// cross, so one plate swallows each of them whole and the rift lines end up
	// routed around the cores; the noise term makes them wiggle.
	nz := noise.New(rng.Derive(seed, "plates/rift"))
	cost := make([]float64, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			n01 := 0.5 + 0.5*nz.FBM(g.Pos[i], 6, 4, 2, 0.5)
			cost[i] = (1 + 4*p.RiftWiggle*n01) / (1 + wCraton*float64(sc.Craton[i]))
		}
	})
	plate := make([]uint16, g.N)
	done := make([]bool, g.N)
	best := make([]float64, g.N)
	for i := range best {
		best[i] = math.Inf(1)
	}
	heap := pq.New(4096)
	for id, c := range seeds {
		best[c] = 0
		heap.Push(pq.Item{Key: 0, Idx: c, Tag: int32(id)})
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := int(it.Idx)
		if done[i] {
			continue
		}
		done[i] = true
		plate[i] = uint16(it.Tag)
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			if done[j] {
				continue
			}
			d := it.Key + float64(g.Dist[o+k])*0.5*(cost[i]+cost[j])
			if d < best[j] {
				best[j] = d
				heap.Push(pq.Item{Key: d, Idx: j, Tag: it.Tag})
			}
		}
	}
	progress(0.4, "plates grown")

	// 3–4. Euler poles: continental plates leave the supercontinent centre,
	// oceanic plates close in on it.
	table := make([]world.PlateInfo, nPlates)
	sums := make([]geo.Vec3, nPlates)
	sumsAll := make([]geo.Vec3, nPlates)
	for i := 0; i < g.N; i++ {
		id := plate[i]
		table[id].Cells++
		w := g.Pos[i].Scale(float64(g.Area[i]))
		sumsAll[id] = sumsAll[id].Add(w)
		if sc.Crust[i] == world.Continental {
			sums[id] = sums[id].Add(w)
		}
	}
	for id := range table {
		row := &table[id]
		row.ID = id
		row.Alive = true
		row.Continental = id < len(contSeeds)
		c := sumsAll[id]
		if row.Continental && sums[id].Len() > 0 {
			c = sums[id]
		}
		if c.Len() == 0 {
			c = g.Pos[seeds[id]]
		}
		c = c.Norm()
		row.Centroid = c
		dir := geo.Tangent(c, sc.Center) // toward the supercontinent
		if dir.Len() < 1e-6 {
			dir = randomTangent(r, c)
		} else if row.Continental {
			dir = dir.Scale(-1)
		}
		dir = dir.Norm()
		// Jitter the heading, then tilt the pole toward the centroid so the
		// plate also spins a little.
		heading := (r.Float64()*2 - 1) * 35 * math.Pi / 180
		dir = geo.AxisAngle(c, heading).Rotate(dir)
		tilt := (r.Float64()*2 - 1) * 25 * math.Pi / 180
		axis := c.Cross(dir).Norm()
		axis = axis.Scale(math.Cos(tilt)).Add(c.Scale(math.Sin(tilt))).Norm()
		speed := p.SpeedMin + r.Float64()*(p.SpeedMax-p.SpeedMin)
		row.Axis = axis
		row.Rate = world.RadPerMyr(speed, radiusKm)
		row.FillDerived(radiusKm)
	}

	out := &world.Plates{
		Level: g.Level, Plate: plate, Table: table, Center: sc.Center,
		Crust:     append([]uint8(nil), sc.Crust...),
		Thickness: append([]float32(nil), sc.Thickness...),
		Elevation: append([]float32(nil), sc.Elevation...),
		Craton:    append([]float32(nil), sc.Craton...),
		Age:       make([]float32, g.N),
		Orogeny:   make([]uint8, g.N),
	}

	// 5. Thin the continental crust along rifts inside the supercontinent.
	distFrom := func(sources []int32, crust uint8) []float64 {
		d := make([]float64, g.N)
		for i := range d {
			d[i] = math.Inf(1)
		}
		heap.Reset()
		for _, s := range sources {
			d[s] = 0
			heap.Push(pq.Item{Key: 0, Idx: s})
		}
		for heap.Len() > 0 {
			it := heap.Pop()
			i := int(it.Idx)
			if it.Key > d[i] {
				continue
			}
			o := int(g.NbrOff[i])
			for k, j := range g.Neighbors(i) {
				if sc.Crust[j] != crust {
					continue
				}
				if nd := it.Key + float64(g.Dist[o+k]); nd < d[j] {
					d[j] = nd
					heap.Push(pq.Item{Key: nd, Idx: j})
				}
			}
		}
		return d
	}
	boundaryCells := func(crust uint8) []int32 {
		var cells []int32
		for i := 0; i < g.N; i++ {
			if sc.Crust[i] != crust {
				continue
			}
			for _, j := range g.Neighbors(i) {
				if sc.Crust[j] == crust && plate[j] != plate[i] {
					cells = append(cells, int32(i))
					break
				}
			}
		}
		return cells
	}
	riftDist := distFrom(boundaryCells(world.Continental), world.Continental)
	for i := 0; i < g.N; i++ {
		km := riftDist[i] * radiusKm
		if sc.Crust[i] != world.Continental || km >= riftWidthKm {
			continue
		}
		f := float32(1 - km/riftWidthKm)
		out.Thickness[i] *= 1 - 0.4*f
		out.Elevation[i] -= 900 * f
		if f > 0.5 {
			out.Orogeny[i] = world.OroRift
		}
	}

	// 6. Ocean age = distance to the nearest ocean–ocean boundary ÷ half the
	// spreading rate; depth follows from the cooling model.
	ridgeDist := distFrom(boundaryCells(world.Oceanic), world.Oceanic)
	halfRate := 0.5 * (p.SpeedMin + p.SpeedMax) / 2 * 10 // km/Myr
	for i := 0; i < g.N; i++ {
		if sc.Crust[i] != world.Oceanic {
			continue
		}
		age := maxOceanAge
		if !math.IsInf(ridgeDist[i], 1) {
			age = math.Min(maxOceanAge, ridgeDist[i]*radiusKm/halfRate)
		}
		out.Age[i] = float32(age)
		out.Elevation[i] = float32(-world.OceanDepth(age))
	}

	omega := make([]geo.Vec3, nPlates)
	for id := range table {
		omega[id] = table[id].Omega()
	}
	out.Boundary = world.ClassifyBoundaries(g, plate, omega)
	progress(1, "done")
	return out, ctx.Err()
}
