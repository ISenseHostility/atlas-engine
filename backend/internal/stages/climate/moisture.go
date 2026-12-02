package climate

import (
	"math"

	"planet/internal/geo"
	"planet/internal/par"
)

// Rain: humidity is carried along the wind, picked up over open water and
// rained out at a rate set by what the air is doing — rising at the thermal
// equator and in summer lows, stirred by storms in the mid-latitudes, forced
// up a mountainside, or sinking and dry under the subtropical highs.
//
// Rates are per iteration on the reference grid, where one iteration is the
// couple of hours the wind needs to cross a cell. Water stays in the air for
// days, as it does on Earth, so rain reaches deep into a continent.
const (
	kEvap     = 0.05  // relaxation toward saturation over open water
	kBase     = 0.010 // rain-out in undisturbed air
	kSink     = 0.80  // share of that lost under sinking air
	kRise     = 0.045 // extra under rising air
	kStorm    = 0.070 // extra along the storm track
	kOro      = 1.0   // extra per m/s of orographic lift
	kStable   = 0.12  // rain lost per °C the sea is colder than its latitude
	recycling = 0.6   // share of land rain returned to the air (on Earth roughly 60 %)
	eddyDrift = 4.5   // m/s: storms carry moist air poleward faster than the mean wind
	moistMix  = 0.15  // share mixed with the neighbours per iteration
	mmPerUnit = 2050.0
)

func qSat(t float32) float32 {
	return 4 * float32(math.Exp(0.07*float64(max(-60, min(45, t)))))
}

// moistWind is the wind the humidity rides: the surface wind plus the
// poleward drift the storm track adds.
func (m *model) moistWind(c circulation) []geo.Vec3 {
	g := m.g
	w := make([]geo.Vec3, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			drift := eddyDrift * float64(c.storm[i])
			if m.lat[i] < 0 {
				drift = -drift
			}
			w[i] = c.wind[i].Add(geo.North(g.Pos[i]).Scale(drift))
		}
	})
	return w
}

// precipitation advects humidity along the wind until it is steady. It
// returns mm per half-year.
func (m *model) precipitation(adv *advector, c circulation, anom, tSea, tAir []float32) []float32 {
	g := m.g
	const metresPerRadian = geo.EarthRadiusKm * 1000
	rain := make([]float32, g.N) // rain-out fraction per iteration
	satSea := make([]float32, g.N)
	satAir := make([]float32, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			lift := 0.0
			if m.height[i] > 0 {
				lift = math.Max(0, c.wind[i].Dot(g.Gradient(m.height, i))/metresPerRadian)
			}
			r := float64(c.rise[i])
			calm := kBase*(1-kSink*math.Max(0, -r)) + kRise*math.Max(0, r) + kStorm*float64(c.storm[i])
			// Cold water under warm air: a stable layer that seldom rains.
			calm *= 1 - math.Min(0.7, kStable*math.Max(0, -float64(anom[i])))
			rain[i] = m.rate(calm + kOro*lift)
			satSea[i], satAir[i] = qSat(tSea[i]), qSat(tAir[i])
		}
	})
	evap := m.rate(kEvap)
	mix := m.rate(moistMix)
	q := make([]float32, g.N)
	for i := range q {
		if m.ocean[i] {
			q[i] = 0.7 * satSea[i]
		} else {
			q[i] = 0.3 * satAir[i]
		}
	}
	next := make([]float32, g.N)
	acc := make([]float32, g.N)
	total := m.steady(420)
	tail := max(1, total/5)
	for it := 0; it < total; it++ {
		adv.apply(next, q, nil)
		keep := it >= total-tail
		par.For(g.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				v := next[i] + mix*(neighbourMean(g, q, i)-next[i])
				if m.ocean[i] {
					e := evap
					if tSea[i] < -1.8 {
						e *= 0.1 // sea ice seals the surface
					}
					v += e * max(0, satSea[i]-v)
				}
				p := v * rain[i]
				if v-p > satAir[i] {
					p = v - satAir[i]
				}
				v -= p
				if !m.ocean[i] {
					v += recycling * p
				}
				next[i] = v
				if keep {
					acc[i] += p
				}
			}
		})
		q, next = next, q
	}
	toMM := float32(mmPerUnit / m.scale / float64(tail))
	for i := range acc {
		acc[i] *= toMM
	}
	return acc
}
