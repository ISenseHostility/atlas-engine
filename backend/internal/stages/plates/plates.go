// Package plates is stage 2: weld the supercontinent out of blocks, lay
// plates over the ocean, age the ocean floor and work out how the forces on
// the plates set them moving.
package plates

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
	"planet/internal/tect"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string   { return "plates" }
func (Stage) Version() int   { return 4 }
func (Stage) Deps() []string { return []string{"supercontinent"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "continentalPlates", "oceanicPlates", "riftWiggle", "speedMin", "speedMax", "sinkAge"}
}

const (
	maxOceanAge  = 200.0  // Myr
	oceanFalloff = 0.9    // the n-th ocean plate is given about 1/n^this of the first one's area
	ridgeClearKm = 3500.0 // no ridge starts out nearer the supercontinent than this
	wCraton      = 8.0
)

// pickSeeds dart-throws k cells out of set, at least minDist from every seed
// placed so far; the distance relaxes when the darts keep missing.
// prefer, when given, is how welcome a cell is as a seed, 0..1.
func pickSeeds(r *rand.Rand, g *grid.Grid, set []int32, k int, taken *[]geo.Vec3, prefer []float32) []int32 {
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
		if ok && prefer != nil && fails < 4000 {
			ok = r.Float64() < 0.05+float64(prefer[c])
		}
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

// mainBody is the largest connected piece of the continental cells: the
// supercontinent without the islands off it.
func mainBody(g *grid.Grid, crust []uint8, cont []int32) []int32 {
	seen := make([]bool, g.N)
	var best []int32
	for _, s := range cont {
		if seen[s] {
			continue
		}
		piece := []int32{s}
		seen[s] = true
		for h := 0; h < len(piece); h++ {
			for _, j := range g.Neighbors(int(piece[h])) {
				if !seen[j] && crust[j] == world.Continental {
					seen[j] = true
					piece = append(piece, j)
				}
			}
		}
		if len(piece) > len(best) {
			best = piece
		}
	}
	sort.Slice(best, func(a, b int) bool { return best[a] < best[b] })
	return best
}

func (s Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	sc := in.Get("supercontinent").(*world.Supercontinent)
	g := grid.Get(sc.Level)
	seed := p.MasterSeed()
	radiusKm := p.RadiusKm()

	// 1. Seeds: Kc blocks inside the supercontinent, Ko plates in the ocean.
	// A block is crust gathered round an old core, so its seed is most
	// likely to fall in a craton.
	var cont, ocean []int32
	for i := 0; i < g.N; i++ {
		if sc.Crust[i] == world.Continental {
			cont = append(cont, int32(i))
		} else {
			ocean = append(ocean, int32(i))
		}
	}
	var taken []geo.Vec3
	contSeeds := pickSeeds(r, g, mainBody(g, sc.Crust, cont), p.ContinentalPlates, &taken, sc.Craton)
	oceanSeeds := pickSeeds(r, g, ocean, p.OceanicPlates, &taken, nil)
	seeds := append(append([]int32{}, contSeeds...), oceanSeeds...)

	// 2. Grow them with a multi-source Dijkstra, blocks over continental
	// crust and ocean plates over ocean floor. The supercontinent is one
	// plate: its blocks are welded together, and the welds are where the
	// drift will rift it, one at a time. Old cratons are cheap to cross, so
	// one block swallows each of them whole and the welds end up routed
	// around the cores; the noise term makes them wiggle.
	nz := noise.New(rng.Derive(seed, "plates/rift"))
	cost := make([]float64, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			n01 := 0.5 + 0.5*nz.FBM(g.Pos[i], 6, 4, 2, 0.5)
			cost[i] = (1 + 4*p.RiftWiggle*n01) / (1 + wCraton*float64(sc.Craton[i]))
		}
	})
	// Left to itself such a growth is lopsided: a block that starts inside a
	// craton races through it and takes half the supercontinent, and nothing
	// can then break that half up. So every seed has a share of its own kind
	// of crust to take, and the seeds take turns: the one furthest behind
	// its share claims the cell that is cheapest for it to reach. Blocks get
	// near-equal shares. Ocean plates do not: as on Earth, where the Pacific
	// plate is a fifth of the globe and the Cocos plate a two-hundredth, one
	// is the giant and the rest fall away in size.
	kc := len(contSeeds)
	share := make([]float64, len(seeds))
	var contShare, oceanShare float64
	for id := range seeds {
		if id < kc {
			share[id] = 0.8 + 0.4*r.Float64()
			contShare += share[id]
		} else {
			share[id] = (0.8 + 0.4*r.Float64()) / math.Pow(float64(id-kc+1), oceanFalloff)
			oceanShare += share[id]
		}
	}
	var contArea, oceanArea float64
	for i := 0; i < g.N; i++ {
		if sc.Crust[i] == world.Continental {
			contArea += float64(g.Area[i])
		} else {
			oceanArea += float64(g.Area[i])
		}
	}
	for id := range share {
		if id < kc {
			share[id] *= contArea / contShare
		} else {
			share[id] *= oceanArea / oceanShare
		}
	}
	const unset = -1
	region := make([]int32, g.N) // the seed each cell grew from
	for i := range region {
		region[i] = unset
	}
	heap := pq.New(4096)
	front := make([]*pq.MinHeap, len(seeds)) // the cells each seed could claim next…
	next := make([]pq.Item, len(seeds))      // …and the cheapest of them
	has := make([]bool, len(seeds))
	got := make([]float64, len(seeds))
	for id, c := range seeds {
		front[id] = pq.New(256)
		front[id].Push(pq.Item{Key: 0, Idx: c})
	}
	for {
		// The seed furthest behind its share that still has somewhere to go.
		id, least := -1, math.Inf(1)
		for k := range seeds {
			if has[k] && region[next[k].Idx] != unset {
				has[k] = false
			}
			for !has[k] && front[k].Len() > 0 {
				if it := front[k].Pop(); region[it.Idx] == unset {
					next[k], has[k] = it, true
				}
			}
			if !has[k] {
				continue
			}
			if fill := got[k] / share[k]; fill < least {
				id, least = k, fill
			}
		}
		if id < 0 {
			break
		}
		it := next[id]
		has[id] = false
		i := int(it.Idx)
		region[i] = int32(id)
		got[id] += float64(g.Area[i])
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			if region[j] == unset && sc.Crust[j] == sc.Crust[i] {
				front[id].Push(pq.Item{Key: it.Key + float64(g.Dist[o+k])*0.5*(cost[i]+cost[j]), Idx: j})
			}
		}
	}
	// A pocket no seed of its own kind reaches (a sea shut in by land, when
	// the ocean has no seed there) goes with whatever lies beside it.
	for left := true; left; {
		left = false
		for i := 0; i < g.N; i++ {
			if region[i] != unset {
				continue
			}
			for _, j := range g.Neighbors(i) {
				if region[j] != unset {
					region[i] = region[j]
					break
				}
			}
			left = left || region[i] == unset
		}
	}
	// Plate 0 carries the supercontinent; the ocean plates follow.
	nPlates := 1 + len(oceanSeeds)
	plate := make([]uint16, g.N)
	block := make([]uint16, g.N)
	for i := 0; i < g.N; i++ {
		id := int(region[i])
		switch {
		case sc.Crust[i] == world.Continental && id < kc:
			block[i] = uint16(id + 1)
		case sc.Crust[i] == world.Continental: // a scrap of land in an ocean plate's pocket
			block[i] = 1
		case id >= kc:
			plate[i] = uint16(id - kc + 1)
		}
	}
	progress(0.4, "plates grown")

	table := make([]world.PlateInfo, nPlates)
	sums := make([]geo.Vec3, nPlates)
	for i := 0; i < g.N; i++ {
		id := plate[i]
		table[id].Cells++
		sums[id] = sums[id].Add(g.Pos[i].Scale(float64(g.Area[i])))
	}
	for id := range table {
		row := &table[id]
		row.ID, row.Alive, row.Continental = id, true, id == 0
		row.Centroid = sc.Center
		if sums[id].Len() > 0 {
			row.Centroid = sums[id].Norm()
		}
	}

	out := &world.Plates{
		Level: g.Level, Plate: plate, Block: block, Table: table, Center: sc.Center,
		Crust:     append([]uint8(nil), sc.Crust...),
		Thickness: append([]float32(nil), sc.Thickness...),
		Elevation: append([]float32(nil), sc.Elevation...),
		Craton:    append([]float32(nil), sc.Craton...),
		Age:       make([]float32, g.N),
		Orogeny:   make([]uint8, g.N),
	}

	// 3. Ocean age. The ocean round a supercontinent is old: its ridges lie
	// far out, where ocean plates part well clear of the land, and the floor
	// has been travelling
	// toward the land ever since. As a first guess every ocean plate heads
	// for the supercontinent; the boundaries that come out divergent are the
	// ridges, and age is the distance to the nearest one ÷ half the spreading
	// rate. Depth follows from the cooling model.
	guess := make([]geo.Vec3, nPlates)
	for id := 1; id < nPlates; id++ {
		c := table[id].Centroid
		if dir := geo.Tangent(c, sc.Center); dir.Len() > 1e-6 {
			guess[id] = c.Cross(dir.Norm())
		}
	}
	bound := world.ClassifyBoundaries(g, plate, guess)
	dist := make([]float64, g.N)
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	// How far every ocean cell is from land: a ridge keeps its distance.
	offshore := make([]float64, g.N)
	for i := range offshore {
		offshore[i] = math.Inf(1)
		if sc.Crust[i] == world.Continental {
			offshore[i] = 0
			heap.Push(pq.Item{Key: 0, Idx: int32(i)})
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := int(it.Idx)
		if it.Key > offshore[i] {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			if nd := it.Key + float64(g.Dist[o+k]); nd < offshore[j] {
				offshore[j] = nd
				heap.Push(pq.Item{Key: nd, Idx: j})
			}
		}
	}
	clear := ridgeClearKm / radiusKm
	for i := 0; i < g.N; i++ {
		if sc.Crust[i] != world.Oceanic || bound[i] != world.BoundDivergent || offshore[i] < clear {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if sc.Crust[j] == world.Oceanic && plate[j] != plate[i] {
				dist[i] = 0
				heap.Push(pq.Item{Key: 0, Idx: int32(i)})
				break
			}
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := int(it.Idx)
		if it.Key > dist[i] {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			if sc.Crust[j] != world.Oceanic {
				continue
			}
			if nd := it.Key + float64(g.Dist[o+k]); nd < dist[j] {
				dist[j] = nd
				heap.Push(pq.Item{Key: nd, Idx: j})
			}
		}
	}
	halfRate := 0.5 * (p.SpeedMin + p.SpeedMax) / 2 * 10 // km/Myr
	for i := 0; i < g.N; i++ {
		if sc.Crust[i] != world.Oceanic {
			continue
		}
		age := maxOceanAge
		if !math.IsInf(dist[i], 1) {
			age = math.Min(maxOceanAge, dist[i]*radiusKm/halfRate)
		}
		out.Age[i] = float32(age)
		out.Elevation[i] = float32(-world.OceanDepth(age))
	}
	progress(0.7, "ocean floor aged")

	// 4. Motion. Nothing is aimed: floor old enough to sink starts a trench
	// where it lies against another plate, mostly along the supercontinent,
	// and every plate turns at the rate at which slab pull, trench suction
	// and ridge push balance the drag under it (see tect). The drift starts
	// from these rates and keeps them in balance as the plates' edges change.
	f := tect.NewField(g, radiusKm, p.SpeedMin, p.SpeedMax)
	copy(f.Plate, plate)
	copy(f.Crust, sc.Crust)
	copy(f.Age, out.Age)
	if p.SinkAge > 0 {
		for _, e := range f.OldEdges(float32(p.SinkAge), tect.MinTrenchKm,
			func(uint16) bool { return true }, func(a, b uint16) (uint16, bool) { return 0, false }) {
			for _, c := range e.Cells {
				f.Seed(c, e.Sub, e.Over, tect.SeedMyr)
			}
		}
	}
	omega := f.Balance(nPlates, make([]geo.Vec3, nPlates))
	for id := range table {
		row := &table[id]
		row.Axis = geo.Vec3{Z: 1}
		if rate := omega[id].Len(); rate > 0 {
			row.Axis, row.Rate = omega[id].Scale(1/rate), rate
		}
		row.FillDerived(radiusKm)
	}
	out.Boundary = world.ClassifyBoundaries(g, plate, omega)
	progress(1, "done")
	return out, ctx.Err()
}
