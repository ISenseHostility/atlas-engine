package countries

import (
	"math"

	"planet/internal/geo"
	"planet/internal/pq"
	"planet/internal/world"
)

// What makes a cell a place for a border to run, in the units of a step's
// cost per km. The lump sums of stepCost are spread over barrierSpreadKm.
const (
	barrierSpreadKm = 100.0
	// Between cells of equal barrier the strip is shared out by distance: this
	// many km count as one unit of barrier, so on open ground the border runs
	// midway and only a real barrier pulls it aside.
	barrierKm = 300.0
)

func isCountry(id uint8) bool { return id != world.CountryWater && id != world.CountryUnclaimed }

// barrier is how strongly a land cell resists a border being moved past it:
// high on a crest, in a big river, on the divide between two large basins, on
// poor land and at the edge of a culture. The weights are the stage's barrier
// settings, the terms those of stepCost.
func barrier(l *land, s settings, i int32) float64 {
	g := l.g
	h := float64(l.height[i])
	alt := clamp01(h / altitudeRef)
	climb, divide, edge := 0.0, 0.0, 0.0
	o := int(g.NbrOff[i])
	for k, j := range g.Neighbors(int(i)) {
		if l.water[j] {
			continue
		}
		d := float64(g.Dist[o+k]) * geo.EarthRadiusKm
		climb = math.Max(climb, clamp01(math.Abs(float64(l.height[j])-h)/d/climbRef))
		if l.basin != nil && l.basin[i] != l.basin[j] {
			divide = math.Max(divide, float64(min(l.basinBig[i], l.basinBig[j])))
		}
		if l.culture != nil && l.foreign(l.culture[i], j) {
			edge = 1
		}
	}
	b := s.mountain * (altitudeWeight*alt*alt + climbWeight*climb + divide*divideKm/barrierSpreadKm)
	b += s.river * big(l.discharge[i]) * riverCrossKm / barrierSpreadKm
	b += s.wasteland * wasteWeight * (1 - clamp01(float64(l.score[i])))
	b += s.culture * cultureWeight * edge
	return b
}

// settle moves the borders between countries onto natural lines. The land
// within s.settleKm of such a border is taken back and handed out again by a
// watershed: the strip is flooded from the countries on either side, cells of
// the lowest barrier first, so the two meet on the highest line between
// them, be it a crest, a river or the edge of a desert. Where the ground
// offers no such line the strip is shared by distance, which irons the small
// kinks out of the border and leaves its larger bends. Capitals keep their cell; coasts and the edge of the wilderness do
// not move.
func settle(l *land, s settings, caps []capital, ids []uint8) {
	g := l.g
	rings := int(s.settleKm/g.SpacingKm() + 0.5)
	if !(s.settleKm > 0) || rings < 1 || len(caps) < 2 {
		return
	}
	isCapital := make([]bool, g.N)
	for _, c := range caps {
		isCapital[c.cell] = true
	}
	// The strip: country land within `rings` cells of a border with another country.
	inStrip := make([]bool, g.N)
	var ring, next, strip []int32
	for i := int32(0); i < int32(g.N); i++ {
		if !isCountry(ids[i]) || isCapital[i] {
			continue
		}
		for _, j := range g.Neighbors(int(i)) {
			if isCountry(ids[j]) && ids[j] != ids[i] {
				inStrip[i] = true
				ring = append(ring, i)
				break
			}
		}
	}
	for d := 1; len(ring) > 0; d++ {
		strip = append(strip, ring...)
		next = next[:0]
		if d < rings {
			for _, i := range ring {
				for _, j := range g.Neighbors(int(i)) {
					if !inStrip[j] && isCountry(ids[j]) && !isCapital[j] {
						inStrip[j] = true
						next = append(next, j)
					}
				}
			}
		}
		ring, next = next, ring
	}
	if len(strip) == 0 {
		return
	}

	// Flood the strip from the land around it. A cell's level is the highest
	// barrier on the way to it, plus a little for the distance.
	level := make([]float64, g.N)
	bar := make([]float64, g.N)
	for _, i := range strip {
		level[i] = math.Inf(1)
		bar[i] = barrier(l, s, i)
	}
	heap := pq.New(len(strip))
	reach := func(from, to int32, at float64, id uint8, d float64) {
		if lv := math.Max(at, bar[to]) + d/barrierKm; lv < level[to] || (lv == level[to] && id < ids[to]) {
			level[to], ids[to] = lv, id
			heap.Push(pq.Item{Key: lv, Idx: to, Tag: int32(id)})
		}
	}
	for _, i := range strip {
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if !inStrip[j] && isCountry(ids[j]) {
				reach(j, i, 0, ids[j], float64(g.Dist[o+k])*geo.EarthRadiusKm)
			}
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := it.Idx
		if it.Key != level[i] || uint8(it.Tag) != ids[i] {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if inStrip[j] {
				reach(i, j, it.Key, ids[i], float64(g.Dist[o+k])*geo.EarthRadiusKm)
			}
		}
	}
}
