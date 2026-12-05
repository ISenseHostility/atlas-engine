package drift

import (
	"math"
	"sort"

	"planet/internal/geo"
)

// Back-arc basins. An old slab does not only slide down its trench: it
// sinks, and its hinge rolls back toward the ocean, taking the trench with
// it. A plate above the trench that follows as fast stays whole, as South
// America does. One that cannot keep up is torn: the strip along the trench,
// with its volcanic arc, goes with the trench, and new sea floor opens
// behind it. That is how the Sea of Japan opened behind Japan and the
// Mariana Trough behind the Marianas. A basin opens for a few tens of Myr;
// then the arc is part of the plate behind it again, with the basin between
// them.

const (
	backArcAge     = 120.0  // only a slab this old, Myr, rolls back
	backArcGapKm   = 25.0   // the trench must outrun the plate above it by this much, km/Myr…
	backArcMinKm   = 1200.0 // …along at least this much trench
	backArcMaxKm   = 2500.0 // the longest arc that tears off at once
	arcWidthKm     = 350.0  // how wide a strip goes with the trench
	backArcMyr     = 25.0   // a basin opens for this long
	backArcRestMyr = 60.0   // a plate that has opened one basin opens no other for this long
	backArcShare   = 0.4    // an arc is never more than this share of its plate
	backArcTopKm   = 25.0   // a basin opens no faster than this, km/Myr
	maxBackArcs    = 3      // no more basins than this open at once
)

// arcState is an arc that has left its plate to follow a trench. An arc is
// a strip too thin to have a balance of its own: it moves as its plate does,
// and toward the trench on top of that.
type arcState struct {
	parent  uint16   // the plate it was torn off
	born    float64  // Myr
	retreat geo.Vec3 // its turning rate relative to that plate, rad/Myr
}

// backArcs ends the basins that have opened long enough and looks for
// trenches that outrun the plate above them.
func (s *sim) backArcs(myr float64) {
	ids := make([]int, 0, len(s.arcs))
	for id := range s.arcs {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	busy := map[uint16]bool{} // plates with a basin still opening
	for _, i := range ids {
		id := uint16(i)
		a := s.arcs[id]
		switch {
		case !s.alive[id] || s.cells[id] == 0 || !s.alive[a.parent] || s.cells[a.parent] == 0:
			delete(s.arcs, id)
		case myr-a.born >= backArcMyr:
			delete(s.arcs, id)
			s.merge(a.parent, id, s.omega[a.parent])
			s.stats.PlateMerges-- // an arc coming home is no suture
		default:
			busy[a.parent] = true
			s.omega[id] = s.omega[a.parent].Add(a.retreat)
		}
	}

	g := s.g
	f := s.tf
	s.cellFields()
	// Where a trench outruns the plate above it, and by how much.
	gap := make([]float32, g.N)
	byPlate := map[uint16][]int32{}
	for c := 0; c < g.N; c++ {
		if f.FrontTTL[c] <= 0 || f.FrontAge[c] < backArcAge {
			continue
		}
		sub, over := f.FrontSub[c], f.FrontOver[c]
		if sub == over || !s.alive[over] || busy[over] {
			continue
		}
		if _, arc := s.arcs[over]; arc {
			continue
		}
		if last, ok := s.lastArc[over]; ok && myr-last < backArcRestMyr {
			continue
		}
		n, ok := f.Normal(int32(c), sub, over)
		if !ok {
			continue
		}
		follows := -s.omega[over].Cross(g.Pos[c]).Dot(n)
		if d := (f.SuctionSpeed(float64(f.FrontAge[c])) - follows) * s.radiusKm; d >= backArcGapKm {
			gap[c] = float32(d)
			byPlate[over] = append(byPlate[over], int32(c))
		}
	}
	plates := make([]int, 0, len(byPlate))
	for pl := range byPlate {
		plates = append(plates, int(pl))
	}
	sort.Ints(plates)
	for _, p := range plates {
		if len(busy) >= maxBackArcs {
			break
		}
		if s.tearArc(uint16(p), byPlate[uint16(p)], gap, myr) {
			busy[uint16(p)] = true
		}
	}
}

// tearArc tears the strip of plate over that lies along the stretch of
// trench outrunning it fastest off as a plate of its own, if there is such
// a stretch.
func (s *sim) tearArc(over uint16, cells []int32, gap []float32, myr float64) bool {
	g := s.g
	f := s.tf
	seed := cells[0]
	for _, c := range cells {
		if gap[c] > gap[seed] {
			seed = c
		}
	}
	// The stretch: along the trench from there, as far as it outruns the
	// plate. Trench cells need not touch, so the walk looks two cells out.
	sub := f.FrontSub[seed]
	limit := int(backArcMaxKm / s.spacingKm)
	in := map[int32]bool{seed: true}
	stretch := []int32{seed}
	for h := 0; h < len(stretch) && len(stretch) < limit; h++ {
		try := func(j int32) {
			if len(stretch) < limit && !in[j] && gap[j] > 0 && f.FrontOver[j] == over && f.FrontSub[j] == sub {
				in[j] = true
				stretch = append(stretch, j)
			}
		}
		for _, j := range g.Neighbors(int(stretch[h])) {
			try(j)
			for _, k := range g.Neighbors(int(j)) {
				try(k)
			}
		}
	}
	if float64(len(stretch))*s.spacingKm < backArcMinKm {
		return false
	}
	mark := make([]bool, g.N)
	n := 0
	onPlate := func(cell, _ int32) bool { return f.Plate[cell] == over }
	s.flood(stretch, arcWidthKm/s.radiusKm, onPlate, func(cell, _ int32, _ float64) {
		if f.Plate[cell] == over {
			mark[cell] = true
			n++
		}
	})
	if n < len(stretch) || float64(n) > backArcShare*float64(s.cells[over]) {
		return false
	}
	// The way the trench retreats, and how fast it outruns the plate.
	var mid, out geo.Vec3
	speed := 0.0
	for _, c := range stretch {
		mid = mid.Add(g.Pos[c])
		if nrm, ok := f.Normal(c, sub, over); ok {
			out = out.Sub(nrm)
		}
		speed += float64(gap[c])
	}
	mid = mid.Norm()
	out = geo.Tangent(mid, out)
	if out.Len() < 1e-9 {
		return false
	}
	speed = math.Min(speed/float64(len(stretch)), backArcTopKm) / s.radiusKm
	id, ok := s.carve(over, mark)
	if !ok {
		return false
	}
	retreat := mid.Cross(out.Norm()).Scale(speed)
	s.arcs[id] = arcState{parent: over, born: myr, retreat: retreat}
	s.omega[id] = s.omega[over].Add(retreat)
	s.lastArc[over] = myr
	s.stats.BackArcs++
	return true
}
