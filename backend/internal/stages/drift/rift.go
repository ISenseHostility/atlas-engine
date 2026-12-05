package drift

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/pq"
	"planet/internal/tect"
	"planet/internal/world"
)

// Rifting. A continent is not one piece of rock: it is a mosaic of blocks
// welded along old sutures, and those are where it tears. Every block is
// pulled its own way by the trenches and ridges on its side of the plate.
// When two parts of a plate would move apart if nothing held them, the
// weld between them stretches; once it has stretched far enough the plate
// rifts there, one cut at a time. Welds are not equally strong, and none
// stretches faster than rock gives, so a supercontinent comes apart over a
// hundred Myr and more: the weak welds first, the strong ones only if the
// pull lasts. Nothing rifts for being large, and a continent with no weld
// in it never rifts at all.

const (
	riftMinKm     = 2.0   // parts of a plate must want to part this fast to stretch the weld, km/Myr
	riftNeedKm    = 100.0 // the stretching the weakest weld takes before it parts…
	weldSpread    = 1.5   // …and how many times more the strongest takes on top of that
	riftMaxKm     = 20.0  // however hard it is pulled, a weld stretches no faster than this, km/Myr
	riftStartKm   = 36.0  // crust in a rift valley is no thicker than this when the weld starts to stretch…
	riftThickKm   = 28.0  // …and is stretched down to this by the time it parts
	riftHealMyr   = 20.0  // a weld no longer under tension heals over about this long
	hotReachKm    = 700.0 // a plume this near a rift weakens it…
	hotWeaken     = 0.3   // …letting it stretch this much faster, per plume, up to two
	minBlock      = 3     // a block of fewer cells goes with the one beside it
	maxRiftBlocks = 14    // a plate of more blocks than this is not searched for rifts
	riftClosing   = 0.5   // a weld parts only when what would close along it is no more than this share of what opens
	riftSmoothKm  = 600.0 // the stretch of weld its facing is read from
)

// riftState is a weld under tension on one plate.
type riftState struct {
	side   []uint16 // the blocks beyond the cut, sorted
	strain float64  // km stretched so far
}

// cutEdge is a pair of neighbouring cells of one plate that lie in
// different blocks.
type cutEdge struct {
	a, b   int32 // cells
	ga, gb int   // their groups
	land   bool  // continental crust on both sides
}

// groups splits plate pl by block: every cell of the plate goes with the
// block of the continental crust nearest to it. It returns the group of
// every cell (-1 off the plate) and the block each group stands for.
func (s *sim) groups(pl uint16) (grp []int32, blocks []uint16) {
	g := s.g
	f := s.tf
	count := map[uint16]int{}
	for c := 0; c < g.N; c++ {
		if f.Plate[c] == pl && f.Crust[c] == world.Continental {
			if b := s.block[s.top(c)]; b != 0 {
				count[b]++
			}
		}
	}
	for b, n := range count {
		if n >= minBlock {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) < 2 {
		return nil, blocks
	}
	sort.Slice(blocks, func(i, j int) bool { return blocks[i] < blocks[j] })
	index := map[uint16]int32{}
	for i, b := range blocks {
		index[b] = int32(i)
	}
	grp = make([]int32, g.N)
	for c := range grp {
		grp[c] = -1
	}
	h := s.heap
	h.Reset()
	s.gen++
	gen := s.gen
	for c := 0; c < g.N; c++ {
		if f.Plate[c] != pl || f.Crust[c] != world.Continental {
			continue
		}
		if i, ok := index[s.block[s.top(c)]]; ok {
			s.dist[c] = 0
			s.stamp[c] = gen
			h.Push(pq.Item{Key: 0, Idx: int32(c), Tag: i})
		}
	}
	for h.Len() > 0 {
		it := h.Pop()
		c := it.Idx
		if grp[c] >= 0 {
			continue
		}
		grp[c] = it.Tag
		o := int(g.NbrOff[c])
		for k, j := range g.Neighbors(int(c)) {
			if grp[j] >= 0 || f.Plate[j] != pl {
				continue
			}
			nd := it.Key + float64(g.Dist[o+k])
			if s.stamp[j] == gen && nd >= s.dist[j] {
				continue
			}
			s.dist[j] = nd
			s.stamp[j] = gen
			h.Push(pq.Item{Key: nd, Idx: j, Tag: it.Tag})
		}
	}
	return grp, blocks
}

// weld is how strong the weld between blocks a and b is: 1 for the weakest,
// 1 + weldSpread for the strongest. It is the same all through a run.
func (s *sim) weld(a, b uint16) float64 {
	if a > b {
		a, b = b, a
	}
	x := s.seed ^ (uint64(a)<<16|uint64(b))*0x9e3779b97f4a7c15
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	u := float64(x>>11) / (1 << 53)
	return 1 + weldSpread*u*u
}

// opening is how fast two bodies would part across the edges between them,
// km/Myr (negative: they would close), were each free to follow the forces
// on it. of says which body a group belongs to.
func (s *sim) opening(edges []cutEdge, of []int, x, y int, wx, wy geo.Vec3) (rate float64, n int) {
	landOnly := false
	for _, e := range edges {
		if e.land && ((of[e.ga] == x && of[e.gb] == y) || (of[e.ga] == y && of[e.gb] == x)) {
			landOnly = true
			break
		}
	}
	sum := 0.0
	for _, e := range edges {
		a, b := e.a, e.b
		switch {
		case of[e.ga] == x && of[e.gb] == y:
		case of[e.ga] == y && of[e.gb] == x:
			a, b = b, a
		default:
			continue
		}
		if landOnly && !e.land {
			continue
		}
		sum += s.edgeOpening(a, b, wx, wy)
		n++
	}
	if n == 0 {
		return 0, 0
	}
	return sum / float64(n) * s.radiusKm, n
}

// edgeOpening is the speed, rad/Myr, at which cell b (turning at wb) leaves
// cell a (turning at wa).
func (s *sim) edgeOpening(a, b int32, wa, wb geo.Vec3) float64 {
	pa, pb := s.g.Pos[a], s.g.Pos[b]
	mid := pa.Add(pb).Norm()
	n := geo.Tangent(mid, pb.Sub(pa)).Norm()
	return wb.Sub(wa).Cross(mid).Dot(n)
}

// rifting looks at every plate that carries more than one block, stretches
// the weld under most tension, and parts the plate along it once it has
// stretched far enough. dt is the time since the last look, Myr.
func (s *sim) rifting(dt float64) {
	s.cellFields()
	k := len(s.q)
	for pl := 0; pl < k; pl++ {
		_, arc := s.arcs[uint16(pl)]
		if !s.alive[pl] || s.cells[pl] == 0 || arc {
			delete(s.rifts, uint16(pl))
			continue
		}
		s.riftPlate(uint16(pl), dt)
	}
}

func (s *sim) riftPlate(pl uint16, dt float64) {
	g := s.g
	f := s.tf
	grp, blocks := s.groups(pl)
	m := len(blocks)
	if m < 2 {
		delete(s.rifts, pl)
		return
	}
	// What acts on each group, were it a plate of its own.
	sums := f.Sums(m, s.omega, func(c int32, plate uint16) int {
		if plate != pl {
			return -1
		}
		if grp[c] >= 0 {
			return int(grp[c])
		}
		for _, j := range g.Neighbors(int(c)) {
			if grp[j] >= 0 {
				return int(grp[j])
			}
		}
		return -1
	})
	var edges []cutEdge
	for c := 0; c < g.N; c++ {
		ga := grp[c]
		if ga < 0 {
			continue
		}
		for _, j := range g.Neighbors(c) {
			if gb := grp[j]; gb > ga {
				edges = append(edges, cutEdge{int32(c), j, int(ga), int(gb),
					f.Crust[c] == world.Continental && f.Crust[j] == world.Continental})
			}
		}
	}
	if len(edges) == 0 {
		delete(s.rifts, pl)
		return
	}

	// of[g] is the side of the cut group g lies on: 0 or 1.
	rateOf := func(of []int) (rate float64, n int, w [2]geo.Vec3) {
		var part [2]tect.Sum
		for i := range of {
			part[of[i]].Add(sums[i])
		}
		w[0], w[1] = tect.Cap(part[0].Solve(), f.VMax), tect.Cap(part[1].Solve(), f.VMax)
		rate, n = s.opening(edges, of, 0, 1, w[0], w[1])
		return rate, n, w
	}

	// How strong the welds a cut runs along are, on average.
	strength := func(of []int) float64 {
		sum, n := 0.0, 0
		for _, e := range edges {
			if of[e.ga] != of[e.gb] {
				sum += s.weld(blocks[e.ga], blocks[e.gb])
				n++
			}
		}
		if n == 0 {
			return 1
		}
		return sum / float64(n)
	}

	st := s.rifts[pl]
	var of []int
	var rate float64
	var w [2]geo.Vec3
	if st != nil {
		// The weld already stretching, as long as its two sides still exist.
		far := map[uint16]bool{}
		for _, b := range st.side {
			far[b] = true
		}
		of = make([]int, m)
		n1 := 0
		for i, b := range blocks {
			if far[b] {
				of[i] = 1
				n1++
			}
		}
		if n1 == 0 || n1 == m {
			st, of = nil, nil
		} else {
			var n int
			if rate, n, w = rateOf(of); n == 0 {
				st, of = nil, nil
			}
		}
	}
	if st == nil || rate < riftMinKm {
		// Look for the weld that will give first: the one under most
		// tension for its strength.
		best := s.weakestCut(edges, m, func(of []int) float64 {
			r, n, _ := rateOf(of)
			if n == 0 {
				return math.Inf(-1)
			}
			return r / strength(of)
		})
		if best != nil {
			if r, n, wb := rateOf(best); n > 0 && r >= riftMinKm && (st == nil || r > rate) {
				var side []uint16
				for i, b := range blocks {
					if best[i] == 1 {
						side = append(side, b)
					}
				}
				st = &riftState{side: side}
				s.rifts[pl] = st
				of, rate, w = best, r, wb
			}
		}
	}
	if st == nil {
		delete(s.rifts, pl)
		return
	}

	if rate < riftMinKm {
		// No longer under tension: the weld heals, and a rift valley that
		// got this far is left as a failed arm.
		if st.strain *= math.Exp(-dt / riftHealMyr); st.strain < 1 {
			delete(s.rifts, pl)
		}
		return
	}

	// The cut, fastest-opening end first: a rift lengthens from there. A
	// weld wiggles, so the way it faces is taken from the stretch of it
	// around each point rather than from one pair of cells.
	type cutCell struct {
		a, b int32
		mid  geo.Vec3
		n    geo.Vec3 // from a's side to b's
		v    float64  // opening speed, rad/Myr
	}
	var cut []cutCell
	for _, e := range edges {
		if of[e.ga] == of[e.gb] {
			continue
		}
		a, b := e.a, e.b
		if of[e.ga] == 1 {
			a, b = b, a
		}
		pa, pb := g.Pos[a], g.Pos[b]
		mid := pa.Add(pb).Norm()
		cut = append(cut, cutCell{a: a, b: b, mid: mid, n: geo.Tangent(mid, pb.Sub(pa)).Norm()})
	}
	near := math.Cos(riftSmoothKm / s.radiusKm)
	for i := range cut {
		var n geo.Vec3
		for j := range cut {
			if cut[i].mid.Dot(cut[j].mid) > near {
				n = n.Add(cut[j].n)
			}
		}
		n = geo.Tangent(cut[i].mid, n)
		if n.Len() < 1e-9 {
			continue
		}
		cut[i].v = w[1].Sub(w[0]).Cross(cut[i].mid).Dot(n.Norm())
	}
	sort.SliceStable(cut, func(i, j int) bool { return cut[i].v > cut[j].v })

	// A plume under the rift weakens it.
	weak := 1.0
	reach := hotReachKm / s.radiusKm
	plumes := 0
	for _, h := range s.hot {
		for _, e := range cut {
			if geo.Dist(h, e.mid) < reach {
				plumes++
				break
			}
		}
	}
	weak += hotWeaken * float64(min(plumes, 2))

	need := riftNeedKm * strength(of)
	st.strain += math.Min(rate, riftMaxKm) * dt * weak
	frac := math.Min(1, st.strain/need)
	open := int(math.Ceil(frac * float64(len(cut))))
	for _, e := range cut[:open] {
		if e.v <= 0 {
			break
		}
		s.stretchRift(e.a, frac)
		s.stretchRift(e.b, frac)
	}
	if st.strain < need {
		return
	}
	// It parts only once most of it opens: where the two sides would close
	// on each other the rift has not arrived yet.
	opens, closes := 0.0, 0.0
	for _, e := range cut {
		if e.v > 0 {
			opens += e.v
		} else {
			closes -= e.v
		}
	}
	if closes > riftClosing*opens {
		st.strain = need
		return
	}

	// The weld parts: the smaller side becomes a plate of its own.
	cells := [2]int{}
	for c := 0; c < g.N; c++ {
		if grp[c] >= 0 {
			cells[of[grp[c]]]++
		}
	}
	far := 1
	if cells[0] < cells[1] {
		far = 0
	}
	mark := make([]bool, g.N)
	for c := 0; c < g.N; c++ {
		mark[c] = grp[c] >= 0 && of[grp[c]] == far
	}
	delete(s.rifts, pl)
	id, ok := s.carve(pl, mark)
	if !ok {
		return
	}
	s.stats.Rifts++
	// Beyond the rift's tip the two plates still hang together: they hold
	// each other there and swing open about it, as a rift unzips.
	for _, e := range cut {
		if e.v <= 0 {
			s.hold(e.a, pl, id)
			s.hold(e.b, pl, id)
		}
	}
}

// stretchRift thins the continental crust of cell c toward a rift valley's:
// frac is how far the weld has stretched, 0..1. A weld that stops stretching
// early leaves only a shallow valley, a failed arm.
func (s *sim) stretchRift(c int32, frac float64) {
	i := s.top(int(c))
	if i < 0 || s.dead[i] || s.crust[i] != world.Continental {
		return
	}
	most := riftStartKm + (riftThickKm-riftStartKm)*frac
	if t := float64(s.thick[i]); t > most {
		s.elev[i] -= float32(world.CrustElevPerKm * (t - most))
		s.thick[i] = float32(most)
	}
	if s.oro[i] == world.OroNone {
		s.oro[i] = world.OroRift
	}
}

// weakestCut splits m groups in two along the weld that will give first: of
// every way to part them that leaves both sides in one piece, the one rate
// scores highest. of[g] is then the side (0 or 1) of group g.
// It returns nil when there is no such way.
func (s *sim) weakestCut(edges []cutEdge, m int, rate func(of []int) float64) []int {
	if m < 2 {
		return nil
	}
	adj := make([]uint32, m)
	if m <= maxRiftBlocks {
		for _, e := range edges {
			adj[e.ga] |= 1 << uint(e.gb)
			adj[e.gb] |= 1 << uint(e.ga)
		}
	}
	whole := func(set uint32) bool {
		if set == 0 {
			return false
		}
		seen := set & -set
		for {
			grown := seen
			for i := 0; i < m; i++ {
				if seen&(1<<uint(i)) != 0 {
					grown |= adj[i] & set
				}
			}
			if grown == seen {
				return seen == set
			}
			seen = grown
		}
	}
	of := make([]int, m)
	var best []int
	bv := math.Inf(-1)
	if m > maxRiftBlocks {
		// Too many ways to part them all: try each block against the rest.
		for far := 0; far < m; far++ {
			for i := range of {
				of[i] = 0
				if (i == far) != (far == 0) {
					of[i] = 1
				}
			}
			if v := rate(of); v > bv {
				bv = v
				best = append(best[:0], of...)
			}
		}
		return best
	}
	all := uint32(1)<<uint(m) - 1
	// Group 0 is always on side 0, so every split is tried once.
	for far := uint32(2); far <= all; far += 2 {
		if !whole(far) || !whole(all&^far) {
			continue
		}
		for i := range of {
			of[i] = int(far >> uint(i) & 1)
		}
		if v := rate(of); v > bv {
			bv = v
			best = append(best[:0], of...)
		}
	}
	return best
}
