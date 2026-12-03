package climate

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
)

// Winds come from a sea-level pressure field: pressure belts that follow the
// thermal equator (low there and near 60°, high near 30° and at the poles),
// plus the pressure that land–sea temperature contrast adds. Warm land in
// summer draws a low, cold land in winter builds a high, and the cooler
// ocean between them holds the subtropical highs. The wind is then the
// balance of pressure gradient, Coriolis force and surface friction, which
// turns it across the isobars toward low pressure: trades, westerlies,
// monsoons and the flow around the ocean highs all fall out of that.
const (
	airDensity   = 1.2
	coriolis2    = 1.4584e-4 // 2Ω of a 24-hour day, 1/s
	windFriction = 2.5e-5    // 1/s over water
	landDrag     = 1.5       // friction over land ÷ over water
	maxWind      = 14.0      // m/s

	// Belt pressures relative to the thermal equator, Pa.
	pSubtropic = 900.0
	pSubpolar  = -1200.0
	pPole      = 100.0

	// Air drawn toward the thermal equator keeps the slower spin of the
	// latitude it came from, which shows as a steady easterly over the
	// equatorial ocean. The pressure balance alone leaves the equator calm.
	equatorEasterly = 4.5 // m/s
	equatorWidth    = 7.0 // degrees

	stormLat    = 52.0 // degrees from the thermal equator where the storm track peaks
	polarEddies = 0.7  // share of the track's poleward drift that carries on toward the pole

	thermalPa    = 80.0   // Pa per °C a place is warmer than its latitude, at monsoon 1
	thermalMaxPa = 1200.0 // the contrast saturates here
)

// circulation is one season's surface wind (m/s, tangent vectors) with two
// things the rain needs: rise is +1 under rising air (the thermal equator, a
// summer low) and −1 under sinking air (the subtropical highs); storm is 0…1
// along the mid-latitude storm track.
type circulation struct {
	wind  []geo.Vec3
	rise  []float32
	storm []float32
	eddy  []float32 // 0…1: how strongly storms carry air poleward
}

// windCells is the number of wind cells per hemisphere: three on Earth
// (Hadley, Ferrel, polar), more on a planet that spins faster or is larger,
// fewer on a slow or small one. Always odd, 1…9.
func windCells(dayHours, radiusKm float64) int {
	v := 3 * (earthDay / dayHours) * (radiusKm / earthRadiusKm)
	return max(1, min(9, 2*int(math.Round((v-1)/2))+1))
}

// foldBelt maps the distance from the thermal equator (0…90°) on a planet
// with n wind cells per hemisphere to the place on Earth with the same
// weather: 0…30 in the first cell, 60…90 in the last, and back and forth
// between 30 and 60 in the cells between. Everything that reads the belts
// (pressure, rising air, storms) reads this. Earth's three cells are left
// exactly as they are.
func foldBelt(x float64, n int) float64 {
	if n == 3 {
		return x
	}
	return foldCells(x, n)
}

func foldCells(x float64, n int) float64 {
	w := 90 / float64(n)
	c := int(math.Floor(x / w))
	f := x/w - float64(c)
	if c < 0 {
		c, f = 0, 0
	}
	if c >= n {
		c, f = n-1, 1
	}
	switch {
	case c == 0: // also the only cell when n is 1
		return 30 * f
	case c == n-1:
		return 60 + 30*f
	case c%2 == 1:
		return 30 + 30*f
	default:
		return 60 - 30*f
	}
}

func beltPressure(x float64) float64 {
	blend := func(a, b, t float64) float64 { return a + (b-a)*(1-math.Cos(math.Pi*t))/2 }
	switch {
	case x < 30:
		return blend(0, pSubtropic, x/30)
	case x < 60:
		return blend(pSubtropic, pSubpolar, (x-30)/30)
	default:
		return blend(pSubpolar, pPole, (math.Min(x, 90)-60)/30)
	}
}

func gauss(x, centre, width float64) float64 {
	d := (x - centre) / width
	return math.Exp(-d * d)
}

// eddyReach is how strongly storms carry air poleward, 0…1, by the distance
// from the thermal equator in degrees. It peaks with the storm track.
// Poleward of it the lows rain less, but a share of them keeps bringing air
// in all the way to the pole, which is where polar snow comes from. That
// share fades as tan(½ · distance to the pole), the shape that gathers the
// same fraction of the air's water at every latitude on the way.
func eddyReach(x float64) float64 {
	track := gauss(x, stormLat, 16)
	if x <= stormLat {
		return track
	}
	half := func(deg float64) float64 { return math.Tan((90 - math.Min(deg, 90)) * math.Pi / 360) }
	return math.Max(track, polarEddies*half(x)/half(stormLat))
}

const lonBins = 24

// itczTable gives the thermal equator's latitude (degrees) per longitude bin:
// 0° shifted toward the summer hemisphere by k·δ, with a larger k over land.
func itczTable(g *grid.Grid, land []bool, declDeg float64) [lonBins]float64 {
	var landA, totA [lonBins]float64
	for i, p := range g.Pos {
		lon, lat := geo.LonLat(p)
		if math.Abs(lat) > math.Pi/6 {
			continue
		}
		b := int((lon/(2*math.Pi)+0.5)*lonBins) % lonBins
		totA[b] += float64(g.Area[i])
		if land[i] {
			landA[b] += float64(g.Area[i])
		}
	}
	var frac, tab [lonBins]float64
	for b := range frac {
		if totA[b] > 0 {
			frac[b] = landA[b] / totA[b]
		}
	}
	for pass := 0; pass < 2; pass++ {
		prev := frac
		for b := range frac {
			frac[b] = 0.25*prev[(b+lonBins-1)%lonBins] + 0.5*prev[b] + 0.25*prev[(b+1)%lonBins]
		}
	}
	for b := range tab {
		tab[b] = declDeg * (0.35 + 0.4*frac[b])
	}
	return tab
}

func itczAt(tab *[lonBins]float64, lon float64) float64 {
	x := (lon/(2*math.Pi)+0.5)*lonBins - 0.5
	k := int(math.Floor(x))
	f := x - float64(k)
	a := tab[((k%lonBins)+lonBins)%lonBins]
	b := tab[(((k+1)%lonBins)+lonBins)%lonBins]
	return a*(1-f) + b*f
}

const zonalBins = 60

// zonalMean is the area-weighted mean of f per latitude band, lightly smoothed.
func zonalMean(g *grid.Grid, f []float32) [zonalBins]float64 {
	var sum, wt, mean [zonalBins]float64
	for i, p := range g.Pos {
		b := max(0, min(zonalBins-1, int((math.Asin(math.Max(-1, math.Min(1, p.Z)))/math.Pi+0.5)*zonalBins)))
		sum[b] += float64(f[i]) * float64(g.Area[i])
		wt[b] += float64(g.Area[i])
	}
	for b := range mean {
		if wt[b] > 0 {
			mean[b] = sum[b] / wt[b]
		}
	}
	for pass := 0; pass < 2; pass++ {
		prev := mean
		for b := range mean {
			mean[b] = 0.25*prev[max(0, b-1)] + 0.5*prev[b] + 0.25*prev[min(zonalBins-1, b+1)]
		}
	}
	return mean
}

func zonalAt(tab *[zonalBins]float64, lat float64) float64 {
	x := (lat/math.Pi+0.5)*zonalBins - 0.5
	k := max(0, min(zonalBins-2, int(math.Floor(x))))
	f := math.Max(0, math.Min(1, x-float64(k)))
	return tab[k]*(1-f) + tab[k+1]*f
}

// windField builds one season's circulation from its sea-level temperature.
func windField(g *grid.Grid, pl planet, height []float32, land []bool, temp []float32, declDeg, monsoon float64) circulation {
	tab := itczTable(g, land, declDeg)
	c := circulation{wind: make([]geo.Vec3, g.N), rise: make([]float32, g.N), storm: make([]float32, g.N), eddy: make([]float32, g.N)}
	metresPerRadian := pl.metres

	// How much warmer each place is than its latitude, smoothed over roughly
	// 600 km: the scale of a heat low, not of a single bay.
	thermal := make([]float32, g.N)
	if monsoon > 0 {
		zon := zonalMean(g, temp)
		for i, p := range g.Pos {
			_, lat := geo.LonLat(p)
			thermal[i] = temp[i] - float32(zonalAt(&zon, lat))
		}
		coarse := grid.Get(min(5, g.Level))
		ts := grid.Restrict(g, coarse, thermal)
		tmp := make([]float32, coarse.N)
		for pass := 0; pass < 4; pass++ {
			for i := range tmp {
				tmp[i] = 0.5*ts[i] + 0.5*neighbourMean(coarse, ts, i)
			}
			ts, tmp = tmp, ts
		}
		thermal = grid.Prolong(coarse, g, ts)
		for i, d := range thermal {
			thermal[i] = float32(-thermalMaxPa * math.Tanh(thermalPa*monsoon*float64(d)/thermalMaxPa))
		}
	}

	// x is the distance from the thermal equator in degrees, stretched so the
	// pole stays at 90, then folded onto Earth's three cells.
	belt := make([]float32, g.N)
	pressure := make([]float32, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			lon, lat := geo.LonLat(g.Pos[i])
			phi := lat * 180 / math.Pi
			ic := itczAt(&tab, lon)
			x := 90 * (ic - phi) / (90 + ic)
			if phi >= ic {
				x = 90 * (phi - ic) / (90 - ic)
			}
			x = foldBelt(x, pl.cells)
			belt[i] = float32(x)
			pressure[i] = float32(beltPressure(x)) + thermal[i]
		}
	})

	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			p := g.Pos[i]
			grad := g.Gradient(pressure, i).Scale(1 / metresPerRadian) // Pa/m
			f := pl.coriolis2 * p.Z
			r := windFriction
			if land[i] {
				r *= landDrag
			}
			w := p.Cross(grad).Scale(f).Sub(grad.Scale(r)).Scale(1 / (airDensity * (f*f + r*r)))
			easterly := equatorEasterly * gauss(math.Asin(math.Max(-1, math.Min(1, p.Z)))*180/math.Pi, 0, equatorWidth)
			if land[i] {
				easterly /= 2 * landDrag
			}
			w = w.Sub(geo.East(p).Scale(easterly))

			// Terrain: wind running into a steep slope above ~2 km is
			// partly turned along the contour.
			if height[i] > 0 {
				gh := g.Gradient(height, i)
				if slope := gh.Len() / metresPerRadian; slope > 0 {
					up := gh.Scale(1 / gh.Len())
					if into := w.Dot(up); into > 0 {
						a := 0.7 * smoothstep(1500, 3000, float64(height[i])) * smoothstep(0.002, 0.01, slope)
						w = w.Sub(up.Scale(a * into))
					}
				}
			}
			if s := w.Len(); s > maxWind {
				w = w.Scale(maxWind / s)
			}
			c.wind[i] = w

			x := float64(belt[i])
			rise := gauss(x, 0, 11) - gauss(x, 27, 10) - 0.45*float64(thermal[i])/thermalMaxPa
			c.rise[i] = float32(math.Max(-1, math.Min(1.5, rise)))
			c.storm[i] = float32(gauss(x, stormLat, 16))
			c.eddy[i] = float32(eddyReach(x))
		}
	})
	return c
}
