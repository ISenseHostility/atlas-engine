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
func (Stage) Version() int   { return 3 }
func (Stage) Deps() []string { return []string{"supercontinent"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "continentalPlates", "oceanicPlates", "riftWiggle", "speedMin", "speedMax"}
}

const (
	maxOceanAge = 180.0 // Myr
	riftWidthKm = 150.0
	wCraton     = 8.0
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
	// routed around the cores; the noise term makes them wiggle. Oceanic plates
	// grow over ocean floor only: a slice of coast on a plate that heads into
	// the supercontinent would collide with it at once. The supercontinent is
	// one connected piece, so the continental plates still reach all of it.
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
			if done[j] || (int(it.Tag) >= len(contSeeds) && len(contSeeds) > 0 && sc.Crust[j] == world.Continental) {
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
	// oceanic plates close in on it. The continental pieces spread like an
	// expanding cap: each heads straight out, and the farther out it starts
	// the faster it goes, so neighbours part instead of catching each other up.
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
	centroid := func(id int) geo.Vec3 {
		c := sumsAll[id]
		if id < len(contSeeds) && sums[id].Len() > 0 {
			c = sums[id]
		}
		if c.Len() == 0 {
			c = g.Pos[seeds[id]]
		}
		return c.Norm()
	}
	reach := 0.0 // how far from the centre the outermost continental piece sits
	for id := range contSeeds {
		reach = math.Max(reach, geo.Dist(centroid(id), sc.Center))
	}
	for id := range table {
		row := &table[id]
		row.ID = id
		row.Alive = true
		row.Continental = id < len(contSeeds)
		c := centroid(id)
		row.Centroid = c
		dir := geo.Tangent(c, sc.Center) // toward the supercontinent
		if dir.Len() < 1e-6 {
			dir = randomTangent(r, c)
		} else if row.Continental {
			dir = dir.Scale(-1)
		}
		dir = dir.Norm()
		// Jitter the heading, then tilt the pole toward the centroid so the
		// plate also spins a little. Continental pieces keep close to the
		// outward line: a wide swing or a fast spin drives them into the
		// piece beside them.
		jitter, spin := 35.0, 25.0
		if row.Continental {
			jitter, spin = 12, 8
		}
		heading := (r.Float64()*2 - 1) * jitter * math.Pi / 180
		dir = geo.AxisAngle(c, heading).Rotate(dir)
		tilt := (r.Float64()*2 - 1) * spin * math.Pi / 180
		axis := c.Cross(dir).Norm()
		axis = axis.Scale(math.Cos(tilt)).Add(c.Scale(math.Sin(tilt))).Norm()
		u := r.Float64()
		if row.Continental && reach > 0 {
			// Speed grows with the distance out, with a little noise.
			out := geo.Dist(c, sc.Center) / reach
			u = math.Max(0, math.Min(1, 0.1+0.8*out+0.2*(u-0.5)))
		}
		speed := p.SpeedMin + u*(p.SpeedMax-p.SpeedMin)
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

	// 5. Thin the continental crust along rifts inside the supercontinent:
	// each side becomes a rifted margin, stretched thin and sunk by as much
	// as it lost in thickness.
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
		if sc.Crust[i] != world.Continental || math.IsInf(km, 1) {
			continue
		}
		if t := world.MarginThickness(km); t < float64(out.Thickness[i]) {
			out.Elevation[i] -= float32(world.CrustElevPerKm * (float64(out.Thickness[i]) - t))
			out.Thickness[i] = float32(t)
		}
		if km < riftWidthKm/2 {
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
