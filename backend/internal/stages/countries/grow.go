package countries

import (
	"math"

	"planet/internal/geo"
	"planet/internal/pq"
	"planet/internal/world"
)

// What a step costs. Distances are km; a cost is the km of open, good, flat
// land that would take the same effort.
const (
	// Mountains: altitude counts in full from altitudeRef up, a climb from
	// climbRef (m per km) up.
	altitudeRef    = 2500.0
	climbRef       = 8.0
	altitudeWeight = 6.0
	climbWeight    = 2.0
	// Crossing the divide between two large river basins, per barrier unit.
	divideKm = 400.0
	// Poor land: land that scores 0 costs this much more per barrier unit.
	wasteWeight = 2.0
	// Rivers start to matter at riverSmall m³/s and count in full at
	// 10^riverDecades times that.
	riverSmall   = 300.0
	riverDecades = 1.0
	riverEase    = 0.8   // the largest share of a step's cost a river can take off
	riverCrossKm = 800.0 // crossing the largest river, per barrier unit
	// Water: dearer per km than land, plus a charge for putting to sea.
	waterFactor = 3.0
	embarkKm    = 100.0
	// Land of another culture than the country's own costs this much more
	// per barrier unit.
	cultureWeight = 0.75
	// How fast a capital spreads, against plain: the weakest at paceWeak, the
	// strongest at paceWeak + paceRange, when the heartland advantage is 1.
	paceWeak  = 0.5
	paceRange = 1.3
)

// pace is what a capital's steps cost against plain growth: under 1 for a
// strong capital, which so reaches further in the same effort, over 1 for a
// weak one. With no heartland advantage every capital spreads alike.
func pace(s settings, c capital) float64 {
	return 1 / (1 + s.heartland*(paceWeak+paceRange*c.strength*c.strength-1))
}

// foreign reports whether cell j is land of another culture than home.
func (l *land) foreign(home uint8, j int32) bool {
	if l.culture == nil || home == world.CultureWater || home == world.CultureNone {
		return false
	}
	c := l.culture[j]
	return c != home && c != world.CultureWater && c != world.CultureNone
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// big is how much a river of q m³/s counts: 0 for a stream, 1 for the largest.
func big(q float32) float64 {
	if !(q > riverSmall) {
		return 0
	}
	return math.Min(1, math.Log10(float64(q)/riverSmall)/riverDecades)
}

// stepCost is the effort, in km, of carrying a claim from cell i to its
// neighbour j, d km away. Always finite and above zero.
//
// A step along a river (between a cell and the cell it drains to) is cheaper
// than open ground. A step that enters a river's cell from the side pays for
// the crossing; leaving the river is free, so each crossing is paid once.
func stepCost(l *land, s settings, i, j int32, d float64) float64 {
	if l.water[j] {
		cost := waterFactor * d
		if !l.water[i] {
			cost += embarkKm
		}
		return cost
	}
	hi, hj := float64(l.height[i]), float64(l.height[j])
	alt := clamp01(math.Max(hi, hj) / altitudeRef)
	climb := clamp01(math.Abs(hj-hi) / d / climbRef)
	mountain := s.mountain * (altitudeWeight*alt*alt + climbWeight*climb)
	waste := s.wasteland * wasteWeight * (1 - clamp01(float64(l.score[j])))
	cost := d * (1 + mountain + waste)
	if l.receiver[i] == j || l.receiver[j] == i {
		cost *= 1 - riverEase*s.riverTravel*big(min(l.discharge[i], l.discharge[j]))
	} else {
		cost += s.river * riverCrossKm * big(l.discharge[j])
		// The divide between two river basins is a ridgeline, however low.
		if l.basin != nil && !l.water[i] && l.basin[i] != l.basin[j] {
			cost += s.mountain * divideKm * float64(min(l.basinBig[i], l.basinBig[j]))
		}
	}
	return cost
}

// grow gives each cell the index in caps of the capital that reaches it most
// cheaply, or -1 where none does. Water cells carry an owner too: claims pass
// through them.
//
// It is one shortest-path sweep from every capital at once. A stronger
// capital starts ahead (a negative cost) and spreads faster (see pace). Land
// of another culture than the capital's own costs more. A capital's own cell is never given
// away. A claim crosses at most seaReachKm of water in one stretch; that
// length is tracked along the path that won each cell, which is close enough.
func grow(l *land, s settings, caps []capital, spacingKm float64) []int16 {
	return growCities(l, s, caps, nil, spacingKm)
}

// cityPullEffort turns the city pull, km of ordinary land, into effort. A km
// of ordinary land costs about 2, and the pull is spent twice over on the way
// out (see growCities), so this makes the pull about the radius of the land a
// city secures.
const cityPullEffort = 4.0

// growCities is grow with cities on the map. The first country to reach a
// city gets a discount there, the city pull, which it then pays back step by
// step as it moves away: past the city's surroundings its cost is what it
// would have been anyway. So the land around a city goes to whoever took the
// city, even ground a neighbour had already reached, but taking one city
// brings the next one no closer. Each city gives its discount once.
func growCities(l *land, s settings, caps []capital, cities []int32, spacingKm float64) []int16 {
	g := l.g
	pull := cityPullEffort * s.cityPullKm
	isCity := make([]bool, g.N)
	if pull > 0 {
		for _, c := range cities {
			isCity[c] = true
		}
	}
	owner := make([]int16, g.N)
	cost := make([]float64, g.N) // what the sweep orders by: effort so far, less the discount still unspent
	for i := range owner {
		owner[i], cost[i] = -1, math.Inf(1)
	}
	left := make([]float64, g.N) // discount still unspent on the path that won the cell
	leg := make([]float32, g.N)  // km of water crossed since the last land
	isCapital := make([]bool, g.N)
	rate := make([]float64, len(caps))
	home := make([]uint8, len(caps))
	for k, c := range caps {
		rate[k] = pace(s, c)
		if l.culture != nil {
			home[k] = l.culture[c.cell]
		}
	}
	away := 1 + cultureWeight*s.culture
	heap := pq.New(4096)
	for k, c := range caps {
		start := -s.heartland * c.strength * heartlandShare * spacingKm
		cost[c.cell], owner[c.cell], isCapital[c.cell] = start, int16(k), true
		heap.Push(pq.Item{Key: start, Idx: c.cell, Tag: int32(k)})
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := it.Idx
		if it.Key != cost[i] || int16(it.Tag) != owner[i] {
			continue // the cell has since been reached more cheaply
		}
		if isCity[i] {
			// Taken: put the city back in the queue with a fresh discount.
			isCity[i] = false
			cost[i] += left[i] - pull
			left[i] = pull
			heap.Push(pq.Item{Key: cost[i], Idx: i, Tag: it.Tag})
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if isCapital[j] {
				continue
			}
			d := float64(g.Dist[o+k]) * geo.EarthRadiusKm
			var sea float32
			if l.water[j] {
				sea = leg[i] + float32(d)
				if float64(sea) > s.seaReachKm {
					continue
				}
			}
			// Each step costs its effort and gives back as much of the discount.
			step := stepCost(l, s, i, j, d) * rate[owner[i]]
			if l.foreign(home[owner[i]], j) {
				step *= away
			}
			rest := math.Max(0, left[i]-step)
			c := cost[i] + step + (left[i] - rest)
			// On a tie the capital picked earlier wins.
			if c < cost[j] || (c == cost[j] && owner[i] < owner[j]) {
				cost[j], owner[j], leg[j], left[j] = c, owner[i], sea, rest
				heap.Push(pq.Item{Key: c, Idx: j, Tag: int32(owner[i])})
			}
		}
	}
	return owner
}
