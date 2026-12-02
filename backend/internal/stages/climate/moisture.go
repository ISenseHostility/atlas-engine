package climate

import (
	"math"

	"planet/internal/geo"
	"planet/internal/hydro"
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
	kSpill    = 0.20  // share of any excess over saturation that falls
	kStable   = 0.12  // rain lost per °C the sea is colder than its latitude
	recycling = 0.6   // largest share of land rain returned to the air (on Earth roughly 60 % overall)
	eddyDrift = 4.5   // m/s: storms carry moist air poleward faster than the mean wind
	maxGather = 0.05  // most the drift may add to a cell's humidity per iteration
	moistMix  = 0.15  // share mixed with the neighbours per iteration
	mmPerUnit = 2100.0
)

func qSat(t float32) float32 {
	return 4 * float32(math.Exp(0.07*float64(max(-60, min(45, t)))))
}

// moistWind is the wind the humidity rides: the surface wind plus the
// poleward drift the storm track adds. gather is the share of its humidity a
// cell gains per iteration because that drift piles air up there: poleward
// of the storm track it slows down and the circles of latitude shrink, so
// the water it carries is crowded together and falls. Following the air
// upstream, as the advection does, moves humidity but cannot concentrate it,
// so this is added on top. Where the drift thins the air out instead, nothing
// is taken away: evaporation and the rain rates above are fitted to that.
func (m *model) moistWind(c circulation, step float64) (w []geo.Vec3, gather []float32) {
	g := m.g
	w = make([]geo.Vec3, g.N)
	drift := make([]geo.Vec3, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			d := eddyDrift * float64(c.eddy[i])
			if m.lat[i] < 0 {
				d = -d
			}
			drift[i] = geo.North(g.Pos[i]).Scale(d)
			w[i] = c.wind[i].Add(drift[i])
		}
	})
	gather = make([]float32, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			p := g.Pos[i]
			out := 0.0
			for k := g.NbrOff[i]; k < g.NbrOff[i+1]; k++ {
				j := g.Nbr[k]
				n := geo.Tangent(p, g.Pos[j]).Norm()
				out += float64(g.EdgeLen[k]) * drift[i].Add(drift[j]).Scale(0.5).Dot(n)
			}
			gather[i] = float32(math.Max(0, math.Min(maxGather, -out/float64(g.Area[i])*step)))
		}
	})
	return w, gather
}

// precipitation advects humidity along the wind until it is steady. It
// returns mm per half-year.
func (m *model) precipitation(adv *advector, gather []float32, c circulation, anom, tSea, tAir []float32) []float32 {
	g := m.g
	const metresPerRadian = geo.EarthRadiusKm * 1000
	rain := make([]float32, g.N) // rain-out fraction per iteration
	// Land gives part of its rain back to the air, but no more than the
	// season's warmth can evaporate (Turc): little of a downpour and little of
	// what falls on cold ground. thirst is rain per iteration, as a yearly
	// rate, over that evaporative demand.
	thirst := make([]float32, g.N)
	perYear := 2 * mmPerUnit / m.scale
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
			thirst[i] = float32(perYear / hydro.PET(float64(tAir[i])))
		}
	})
	evap := m.rate(kEvap)
	spill := m.rate(kSpill)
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
				v := next[i]*(1+gather[i]) + mix*(neighbourMean(g, q, i)-next[i])
				if m.ocean[i] {
					e := evap
					if tSea[i] < -1.8 {
						e *= 0.1 // sea ice seals the surface
					}
					v += e * max(0, satSea[i]-v)
				}
				p := v * rain[i]
				// Air holding more than it can at this temperature drops
				// the excess, but over a few cells and not all in the first.
				if over := v - p - satAir[i]; over > 0 {
					p += spill * over
				}
				v -= p
				if !m.ocean[i] {
					x := float64(p * thirst[i])
					v += p * float32(min(recycling, 1/math.Sqrt(0.9+x*x)))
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
