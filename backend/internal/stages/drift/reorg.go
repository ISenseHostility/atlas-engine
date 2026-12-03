package drift

import (
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/pq"
	"planet/internal/world"
)

// Plate reorganisation. Each plate turns about a fixed Euler pole, so on
// its own it travels a great circle. The plates stage aims every continent
// straight away from the supercontinent, and every such circle runs through
// the point opposite it: left alone, the continents spread for about 100 Myr
// and then gather again on the far side of the planet. Every so often the
// plates therefore reorganise, as Earth's do: an oversized plate rifts in
// two, and every plate takes a new heading away from its neighbours.

const (
	minSplitShare = 0.15 // a plate never rifts below this share of the cells
	reaimJitter   = 30.0 // degrees of random swing on a new heading
	reaimSpin     = 15.0 // degrees the new pole may tilt toward the plate
)

// reorganize rifts the oversized plates, then re-aims every plate.
func (s *sim) reorganize(r *rand.Rand) {
	// One particle per cell, so particle i sits in cell i from here on.
	s.resample()
	k := len(s.q)
	for pl := 0; pl < k; pl++ {
		if s.alive[pl] && s.cells[pl] > s.splitCells && len(s.q) < s.maxPlates {
			s.rift(uint16(pl), r)
		}
	}
	s.reaim(r)
	s.stats.Reorgs++
}

// rift splits plate pl in two along a rough line across its middle: two
// seeds at the plate's far ends, and every cell goes to the seed it is
// cheaper to reach. Thick continental cores are cheap to cross, so a rift
// goes round them, as it does in the plates stage; noise makes it wiggle.
func (s *sim) rift(pl uint16, r *rand.Rand) {
	g := s.g
	var cells []int32
	cen := geo.Vec3{}
	for c := 0; c < g.N; c++ {
		if s.plate[c] == pl {
			cells = append(cells, int32(c))
			cen = cen.Add(g.Pos[c])
		}
	}
	if len(cells) < 2 {
		return
	}
	farthest := func(from geo.Vec3) int32 {
		best, bd := cells[0], 2.0
		for _, c := range cells {
			if d := g.Pos[c].Dot(from); d < bd {
				best, bd = c, d
			}
		}
		return best
	}
	a := farthest(cen.Norm())
	b := farthest(g.Pos[a])

	// A fresh patch of the noise field for every rift.
	off := geo.Vec3{X: 10 * r.Float64(), Y: 10 * r.Float64(), Z: 10 * r.Float64()}
	cost := func(c int32) float64 {
		n01 := 0.5 + 0.5*s.riftNoise.FBM(g.Pos[c].Add(off), 6, 4, 2, 0.5)
		cr := 0.0
		if s.crust[c] == world.Continental {
			cr = math.Max(0, math.Min(1, (float64(s.thick[c])-38)/6))
		}
		return (1 + 4*s.p.RiftWiggle*n01) / (1 + 3*cr)
	}

	// side: 0 unreached, 1 seed a, 2 seed b.
	side := make([]uint8, g.N)
	best := make([]float64, g.N)
	for _, c := range cells {
		best[c] = math.Inf(1)
	}
	h := pq.New(1024)
	best[a], best[b] = 0, 0
	h.Push(pq.Item{Key: 0, Idx: a, Tag: 1})
	h.Push(pq.Item{Key: 0, Idx: b, Tag: 2})
	done := make([]bool, g.N)
	for h.Len() > 0 {
		it := h.Pop()
		i := it.Idx
		if done[i] {
			continue
		}
		done[i] = true
		side[i] = uint8(it.Tag)
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if done[j] || s.plate[j] != pl {
				continue
			}
			d := it.Key + float64(g.Dist[o+k])*0.5*(cost(i)+cost(j))
			if d < best[j] {
				best[j] = d
				h.Push(pq.Item{Key: d, Idx: j, Tag: it.Tag})
			}
		}
	}
	nb := 0
	for _, c := range cells {
		if side[c] == 0 { // a detached scrap of the plate: nearer seed
			side[c] = 1
			if g.Pos[c].Dot(g.Pos[b]) > g.Pos[c].Dot(g.Pos[a]) {
				side[c] = 2
			}
		}
		if side[c] == 2 {
			nb++
		}
	}
	if nb == 0 || nb == len(cells) {
		return
	}

	// The b side becomes a new plate in the same frame, so its particles'
	// local positions stay as they are.
	id := uint16(len(s.q))
	s.q = append(s.q, s.q[pl])
	s.omega = append(s.omega, s.omega[pl])
	s.alive = append(s.alive, true)
	s.cont = append(s.cont, false)
	s.cells = append(s.cells, nb)
	s.torque = append(s.torque, geo.Vec3{})
	s.pullN = append(s.pullN, 0)
	s.cells[pl] -= nb
	for _, c := range cells {
		if side[c] != 2 {
			continue
		}
		s.plate[c] = id
		if s.frontOver[c] == pl {
			s.frontOver[c] = id
		}
		if s.frontSub[c] == pl {
			s.frontSub[c] = id
		}
	}
	s.stats.PlateSplits++
}

// reaim gives every plate a new heading and speed. A plate carrying
// continental crust heads away from the other continents, an oceanic plate
// away from the other plates, nearer and larger ones pushing harder; a
// random swing keeps the pattern from settling into an even spacing, so
// continents still meet now and then.
func (s *sim) reaim(r *rand.Rand) {
	k := len(s.q)
	contSum := make([]geo.Vec3, k)
	allSum := make([]geo.Vec3, k)
	contN := make([]float64, k)
	allN := make([]float64, k)
	for i := range s.local { // just resampled: no dead particles
		pl := s.plate[i]
		allSum[pl] = allSum[pl].Add(s.wpos[i])
		allN[pl]++
		if s.crust[i] == world.Continental {
			contSum[pl] = contSum[pl].Add(s.wpos[i])
			contN[pl]++
		}
	}
	lo := world.RadPerMyr(s.p.SpeedMin, s.radiusKm)
	hi := world.RadPerMyr(math.Max(s.p.SpeedMin, s.p.SpeedMax), s.radiusKm)
	for i := 0; i < k; i++ {
		if !s.alive[i] || allN[i] == 0 {
			continue
		}
		cont := contN[i] > 0
		s.cont[i] = cont
		c := allSum[i].Norm()
		if cont {
			c = contSum[i].Norm()
		}
		push := geo.Vec3{}
		for j := 0; j < k; j++ {
			if j == i || !s.alive[j] {
				continue
			}
			w, cj := allN[j], allSum[j]
			if cont {
				w, cj = contN[j], contSum[j]
			}
			if w == 0 {
				continue
			}
			cj = cj.Norm()
			t := geo.Tangent(c, cj)
			if t.Len() < 1e-9 {
				continue
			}
			d := math.Max(geo.Dist(c, cj), 0.05)
			push = push.Sub(t.Norm().Scale(w / (d * d)))
		}
		var dir geo.Vec3
		if push.Len() < 1e-12 {
			a := r.Float64() * 2 * math.Pi
			dir = geo.East(c).Scale(math.Cos(a)).Add(geo.North(c).Scale(math.Sin(a)))
		} else {
			dir = push.Norm()
		}
		swing := (r.Float64()*2 - 1) * reaimJitter * math.Pi / 180
		dir = geo.AxisAngle(c, swing).Rotate(dir)
		tilt := (r.Float64()*2 - 1) * reaimSpin * math.Pi / 180
		axis := c.Cross(dir).Norm()
		axis = axis.Scale(math.Cos(tilt)).Add(c.Scale(math.Sin(tilt))).Norm()
		s.omega[i] = axis.Scale(lo + r.Float64()*(hi-lo))
	}
}
