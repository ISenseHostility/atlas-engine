package countries

import (
	"math"

	"planet/internal/geo"
	"planet/internal/par"
)

const (
	// Two capitals are never closer than this many cells, nor closer than
	// this share of the even spacing.
	minCapitalCells = 3.0
	minCapitalShare = 0.2
	// The same for cities, among themselves and from capitals.
	minCityCells = 2.0
	minCityShare = 0.2
	// A capital's strength is the habitable land within this share of the
	// even spacing around it.
	heartlandShare = 0.5
)

type capital struct {
	cell     int32
	strength float64 // 0…1, relative to the strongest
}

// crowd is how free a place d km from the nearest settlement still is: 0
// inside the floor, then rising towards 1 over the reach. With no reach only
// the floor counts.
func crowd(d, floor, reach float64) float64 {
	switch {
	case d < floor:
		return 0
	case reach <= 0 || math.IsInf(d, 1):
		return 1
	}
	return 1 - math.Exp(-(d/reach)*(d/reach))
}

// claimable lists the cells a settlement can stand on, in cell order, and
// their total area in km²: scored land at or above the wilderness threshold.
func claimable(l *land, s settings) (cand []int32, areaKm2 float64) {
	g := l.g
	for i := 0; i < g.N; i++ {
		if l.water[i] || !l.scored[i] || !(l.score[i] > 0) || float64(l.score[i]) < s.wilderness {
			continue
		}
		cand = append(cand, int32(i))
		areaKm2 += float64(g.Area[i])
	}
	return cand, areaKm2 * geo.EarthRadiusKm * geo.EarthRadiusKm
}

// pickSites picks up to n cells from cand, one at a time. Each pick is the
// cell with the best score × crowd: the best land that is not yet next to a
// settlement. taken holds the settlements already standing. Ties go to the
// lower cell index.
func pickSites(l *land, cand []int32, n int, floor, reach float64, taken []int32) []int32 {
	g := l.g
	want := make([]float64, len(cand)) // score × crowd, kept up to date
	near := make([]float64, len(cand)) // km to the nearest settlement so far
	for k, c := range cand {
		want[k], near[k] = float64(l.score[c]), math.Inf(1)
	}
	settle := func(c int32) {
		p := g.Pos[c]
		par.For(len(cand), func(lo, hi int) {
			for k := lo; k < hi; k++ {
				if d := geo.Dist(p, g.Pos[cand[k]]) * geo.EarthRadiusKm; d < near[k] {
					near[k] = d
					want[k] = float64(l.score[cand[k]]) * crowd(d, floor, reach)
				}
			}
		})
	}
	for _, c := range taken {
		settle(c)
	}
	var picked []int32
	for len(picked) < n {
		best, most := -1, 0.0
		for k, v := range want {
			if v > most {
				best, most = k, v
			}
		}
		if best < 0 {
			break
		}
		picked = append(picked, cand[best])
		settle(cand[best])
	}
	return picked
}

// pickCapitals returns up to s.count capitals in pick order, and the spacing
// in km the claimable land would give if they were laid out evenly.
func pickCapitals(l *land, s settings) (caps []capital, spacingKm float64) {
	g := l.g
	cand, area := claimable(l, s)
	if len(cand) == 0 || s.count <= 0 {
		return nil, 0
	}
	spacingKm = math.Sqrt(area / float64(s.count))
	floor := math.Max(minCapitalCells*g.SpacingKm(), minCapitalShare*spacingKm)
	for _, c := range pickSites(l, cand, s.count, floor, s.spread*spacingKm, nil) {
		caps = append(caps, capital{cell: c})
	}

	// Strength: the habitable land around each capital. Each sum runs in cell
	// order, so it comes out the same on every run.
	sums := make([]float64, len(caps))
	within := math.Cos(math.Min(math.Pi, heartlandShare*spacingKm/geo.EarthRadiusKm))
	par.Do(len(caps), func(k int) {
		p := g.Pos[caps[k].cell]
		sum := 0.0
		for i := 0; i < g.N; i++ {
			if l.scored[i] && !l.water[i] && p.Dot(g.Pos[i]) >= within {
				sum += float64(g.Area[i]) * float64(l.score[i])
			}
		}
		sums[k] = sum
	})
	most := 0.0
	for _, v := range sums {
		most = math.Max(most, v)
	}
	for k := range caps {
		caps[k].strength = 1
		if most > 0 {
			caps[k].strength = sums[k] / most
		}
	}
	return caps, spacingKm
}

// pickCities returns up to s.cities more settlements, picked after the
// capitals and the same way: the best habitable land not yet crowded by a
// capital or an earlier city. Their spacing follows from capitals and cities
// sharing the land together.
func pickCities(l *land, s settings, caps []capital) []int32 {
	cand, area := claimable(l, s)
	if len(cand) == 0 || s.cities <= 0 {
		return nil
	}
	even := math.Sqrt(area / float64(len(caps)+s.cities))
	floor := math.Max(minCityCells*l.g.SpacingKm(), minCityShare*even)
	taken := make([]int32, len(caps))
	for k, c := range caps {
		taken[k] = c.cell
	}
	return pickSites(l, cand, s.cities, floor, s.spread*even, taken)
}
