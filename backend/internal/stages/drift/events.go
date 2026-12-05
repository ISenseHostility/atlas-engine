package drift

import (
	"planet/internal/pq"
	"planet/internal/tect"
	"planet/internal/world"
)

// Events are the moments a plate boundary is born. They are looked for every
// few Myr, between steps, on the grid: sea floor grown old starts to sink
// (initiate, here), a continent pulled apart rifts (rift.go), and an arc is
// torn off a plate that cannot keep up with its trench (backarc.go).

const (
	eventMyr     = 4.0 // how often events are looked for
	seedMyr      = tect.SeedMyr
	seedSpeedKm  = 20.0 // the convergence a new trench counts as having, km/Myr
	minTrenchKm  = tect.MinTrenchKm
	minMarginKm  = 1200.0 // …and along a continent's own margin this long tears off as a plate
	maxMarginKm  = 4500.0 // the longest stretch of margin that fails at once
	marginGapMyr = 12.0   // a plate that just lost a margin keeps its others this long
	maxPlateIDs  = 1000   // plate ids are never reused; past this many nothing new is born
)

// events looks for new plate boundaries: trenches where the sea floor has
// grown old, and rifts where a continent is being pulled apart. since is the
// time since the last look, Myr.
func (s *sim) events(myr, since float64) {
	// Events read the grid: every cell needs its particle.
	s.compact()
	s.sample()
	s.spawn()
	s.initiate(myr)
	s.tf.Swell.Update(s.tf.Crust, s.g.Area, since)
	if since > 0 {
		s.rifting(since)
	}
	s.backArcs(myr)
}

// carve moves the part of plate pl lying in the marked cells to a new plate,
// which starts out with pl's motion. ok is false when that would leave either
// part empty.
func (s *sim) carve(pl uint16, mark []bool) (id uint16, ok bool) {
	if len(s.q) >= maxPlateIDs {
		return 0, false
	}
	g := s.g
	f := s.tf
	in, out := 0, 0
	for c := 0; c < g.N; c++ {
		if f.Plate[c] == pl {
			if mark[c] {
				in++
			} else {
				out++
			}
		}
	}
	if in == 0 || out == 0 {
		return 0, false
	}
	id = uint16(len(s.q))
	// The new plate keeps pl's frame, so local positions stay as they are.
	s.q = append(s.q, s.q[pl])
	s.omega = append(s.omega, s.omega[pl])
	s.alive = append(s.alive, true)
	s.cells = append(s.cells, in)
	s.cells[pl] = out
	for i := range s.local {
		if s.plate[i] == pl && !s.dead[i] && mark[g.Nearest(s.wpos[i])] {
			s.plate[i] = id
		}
	}
	// Trenches and collision fronts follow the side most of the plate's
	// cells around them went to.
	side := func(c int) uint16 {
		in, out := 0, 0
		count := func(j int) {
			if f.Plate[j] == pl {
				if mark[j] {
					in++
				} else {
					out++
				}
			}
		}
		count(c)
		for _, j := range g.Neighbors(c) {
			count(int(j))
		}
		if in > out {
			return id
		}
		return pl
	}
	for c := 0; c < g.N; c++ {
		if f.FrontTTL[c] > 0 && (f.FrontSub[c] == pl || f.FrontOver[c] == pl) {
			to := side(c)
			if f.FrontSub[c] == pl {
				f.FrontSub[c] = to
			} else {
				f.FrontOver[c] = to
			}
		}
		if f.CollTTL[c] > 0 && (f.CollA[c] == pl || f.CollB[c] == pl) {
			to := side(c)
			if f.CollA[c] == pl {
				f.CollA[c] = to
			} else {
				f.CollB[c] = to
			}
		}
	}
	for c := 0; c < g.N; c++ {
		if f.Plate[c] == pl && mark[c] {
			f.Plate[c] = id
		}
	}
	s.stats.PlateSplits++
	return id, true
}

// seedFront opens a trench at cell c: sub starts to sink under over there.
func (s *sim) seedFront(c int32, sub, over uint16) {
	s.tf.Seed(c, sub, over, seedMyr)
	if s.frontV[c] < seedSpeedKm {
		s.frontV[c] = seedSpeedKm
	}
}

// initiate starts new trenches where sea floor has grown old. Ocean floor
// cools and thickens until it is heavier than the mantle under it; past
// sinkAge it goes down wherever it has an edge to go down at. Along a
// boundary with another plate that makes the boundary a trench. Along a
// continent of its own plate (a passive margin, as round the Atlantic) the
// margin fails: the floor off it tears loose as a plate of its own and
// starts down under the continent. This is what closes an ocean again.
func (s *sim) initiate(myr float64) {
	sinkAge := float32(s.p.SinkAge)
	if sinkAge <= 0 {
		return
	}
	g := s.g
	f := s.tf
	s.cellFields()

	// Between plates.
	edges := f.OldEdges(sinkAge, minTrenchKm, func(pl uint16) bool { return s.alive[pl] },
		func(a, b uint16) (uint16, bool) {
			l, ok := s.polarity[pairKey(a, b)]
			return l, ok
		})
	for _, e := range edges {
		for _, c := range e.Cells {
			s.seedFront(c, e.Sub, e.Over)
		}
		if e.Ocean {
			s.polarity[pairKey(e.Sub, e.Over)] = e.Sub
		}
		s.stats.Trenches++
	}

	// Along a continent's own margin.
	k := len(s.q)
	margin := make([][]int32, k)
	old := make([]int, k)
	for c := 0; c < g.N; c++ {
		if f.Crust[c] != world.Oceanic {
			continue
		}
		pl := f.Plate[c]
		for _, j := range g.Neighbors(c) {
			if f.Plate[j] == pl && f.Crust[j] == world.Continental {
				margin[pl] = append(margin[pl], int32(c))
				if f.Age[c] >= sinkAge {
					old[pl]++
				}
				break
			}
		}
	}
	for pl := 0; pl < k; pl++ {
		if !s.alive[pl] || float64(old[pl])*s.spacingKm < minMarginKm {
			continue
		}
		if last, ok := s.lastMargin[uint16(pl)]; ok && myr-last < marginGapMyr {
			continue
		}
		if _, arc := s.arcs[uint16(pl)]; arc {
			continue
		}
		s.failMargin(uint16(pl), margin[pl], sinkAge, myr)
	}
}

// failMargin tears the ocean floor off the oldest stretch of plate pl's
// passive margin and starts it down under the continent.
func (s *sim) failMargin(pl uint16, margin []int32, sinkAge float32, myr float64) {
	g := s.g
	f := s.tf
	// The stretch: outward along the margin from its oldest cell, through
	// old floor only, up to the longest stretch that fails at once.
	seed := int32(-1)
	for _, c := range margin {
		if f.Age[c] >= sinkAge && (seed < 0 || f.Age[c] > f.Age[seed]) {
			seed = c
		}
	}
	if seed < 0 {
		return
	}
	const (
		isMargin  = 1
		inStretch = 2
	)
	state := make([]uint8, g.N)
	for _, c := range margin {
		state[c] = isMargin
	}
	limit := int(maxMarginKm / s.spacingKm)
	stretch := []int32{seed}
	state[seed] = inStretch
	for h := 0; h < len(stretch) && len(stretch) < limit; h++ {
		for _, j := range g.Neighbors(int(stretch[h])) {
			if state[j] == isMargin && f.Age[j] >= sinkAge && len(stretch) < limit {
				state[j] = inStretch
				stretch = append(stretch, j)
			}
		}
	}
	if float64(len(stretch))*s.spacingKm < minMarginKm {
		return
	}
	// The floor that goes with it: every ocean cell of the plate nearer to
	// the stretch than to the rest of the margin.
	mark := make([]bool, g.N)
	dist := make([]float32, g.N)
	done := make([]bool, g.N)
	for i := range dist {
		dist[i] = float32(1e30)
	}
	h := pq.New(1024)
	for _, c := range margin {
		tag := int32(0)
		if state[c] == inStretch {
			tag = 1
		}
		dist[c] = 0
		h.Push(pq.Item{Key: 0, Idx: c, Tag: tag})
	}
	for h.Len() > 0 {
		it := h.Pop()
		c := it.Idx
		if done[c] {
			continue
		}
		done[c] = true
		mark[c] = it.Tag == 1
		o := int(g.NbrOff[c])
		for n, j := range g.Neighbors(int(c)) {
			if done[j] || f.Plate[j] != pl || f.Crust[j] != world.Oceanic {
				continue
			}
			if d := float32(it.Key) + g.Dist[o+n]; d < dist[j] {
				dist[j] = d
				h.Push(pq.Item{Key: float64(d), Idx: j, Tag: it.Tag})
			}
		}
	}
	id, ok := s.carve(pl, mark)
	if !ok {
		return
	}
	for _, c := range stretch {
		s.seedFront(c, id, pl)
	}
	s.lastMargin[pl] = myr
	s.stats.Trenches++
	s.stats.MarginsFailed++
}
