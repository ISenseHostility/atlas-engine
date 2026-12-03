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
	return cand, areaKm2 * l.km * l.km
}

// pickSites picks up to n cells from cand, one at a time. Each pick is the
// cell with the best value × crowd: the best land that is not yet next to a
// settlement. A cell's value is its score, or value[k] for cand[k] when value
// is given. taken holds the settlements already standing. Ties go to the
// lower cell index.
func pickSites(l *land, cand []int32, value []float64, n int, floor, reach float64, taken []int32) []int32 {
	g := l.g
	worth := func(k int) float64 {
		if value != nil {
			return value[k]
		}
		return float64(l.score[cand[k]])
	}
	want := make([]float64, len(cand)) // value × crowd, kept up to date
	near := make([]float64, len(cand)) // km to the nearest settlement so far
	for k := range cand {
		want[k], near[k] = worth(k), math.Inf(1)
	}
	settle := func(c int32) {
		p := g.Pos[c]
		par.For(len(cand), func(lo, hi int) {
			for k := lo; k < hi; k++ {
				if d := geo.Dist(p, g.Pos[cand[k]]) * l.km; d < near[k] {
					near[k] = d
					want[k] = worth(k) * crowd(d, floor, reach)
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

// pickCapitals returns up to s.count capitals in pick order, with their
// strengths, and the spacing in km the claimable land would give if they
// were laid out evenly.
func pickCapitals(l *land, s settings) (caps []capital, spacingKm float64) {
	caps, spacingKm = placeCapitals(l, s)
	weigh(l, s, caps, spacingKm)
	return caps, spacingKm
}

// placeCapitals is pickCapitals without the strengths.
func placeCapitals(l *land, s settings) (caps []capital, spacingKm float64) {
	g := l.g
	cand, area := claimable(l, s)
	if len(cand) == 0 || s.count <= 0 {
		return nil, 0
	}
	spacingKm = math.Sqrt(area / float64(s.count))
	floor := math.Max(minCapitalCells*g.SpacingKm(l.km), minCapitalShare*spacingKm)
	for _, c := range pickSites(l, cand, nil, s.count, floor, s.spread*spacingKm, nil) {
		caps = append(caps, capital{cell: c})
	}
	return caps, spacingKm
}

// weigh sets each capital's strength: the habitable land around it, against
// the strongest. Land rich in ore, coal, salt or soil counts for more, as far
// as the pull of resources says. Each sum runs in cell order, so it comes out
// the same on every run.
func weigh(l *land, s settings, caps []capital, spacingKm float64) {
	g := l.g
	// What a cell's score is worth; nil when resources do not count.
	var rich []float64
	if s.pull > 0 && l.ore != nil {
		rich = make([]float64, g.N)
		for i := range rich {
			rich[i] = 1 + s.pull*math.Max(l.wealth(int32(i)), float64(l.soil[i]))/2
		}
	}
	sums := make([]float64, len(caps))
	within := math.Cos(math.Min(math.Pi, heartlandShare*spacingKm/l.km))
	par.Do(len(caps), func(k int) {
		p := g.Pos[caps[k].cell]
		sum := 0.0
		for i := 0; i < g.N; i++ {
			if l.scored[i] && !l.water[i] && p.Dot(g.Pos[i]) >= within {
				if rich != nil {
					sum += float64(g.Area[i]) * float64(l.score[i]) * rich[i]
				} else {
					sum += float64(g.Area[i]) * float64(l.score[i])
				}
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
}

// pickCities returns up to s.cities more settlements, picked after the
// capitals and the same way: the best habitable land not yet crowded by a
// capital or an earlier city. Their spacing follows from capitals and cities
// sharing the land together. Ground rich in ore, coal or salt draws a city
// as far as the pull of resources says.
func pickCities(l *land, s settings, caps []capital) []int32 {
	cand, area := claimable(l, s)
	if len(cand) == 0 || s.cities <= 0 {
		return nil
	}
	even := math.Sqrt(area / float64(len(caps)+s.cities))
	floor := math.Max(minCityCells*l.g.SpacingKm(l.km), minCityShare*even)
	taken := make([]int32, len(caps))
	for k, c := range caps {
		taken[k] = c.cell
	}
	var value []float64
	if s.pull > 0 && l.ore != nil {
		value = make([]float64, len(cand))
		for k, c := range cand {
			value[k] = float64(l.score[c]) * (1 + s.pull*l.wealth(c))
		}
	}
	return pickSites(l, cand, value, s.cities, floor, s.spread*even, taken)
}
