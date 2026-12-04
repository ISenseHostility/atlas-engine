package climate

import (
	"math"
	"math/cmplx"

	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/world"
)

// The twelve months. The model's year starts at the northern spring equinox:
// month 0 is the first after it, months 1…6 are half-year A and the other six
// (7…11 and 0) are half-year B. The two half-years are what the rest of the
// model computes; a month is read off a wave laid through them.
var (
	inA [months]bool
	// yearWave is a wave of one cycle a year that peaks in the middle of
	// half-year A, scaled so that the six months of A average to 1 and the six
	// of B to −1. halfWave has two cycles a year; it averages to 0 over either
	// half-year, is 1 in the middle of each and −1 where they meet.
	yearWave, halfWave [months]float64
)

func init() {
	mid := cmplx.Phase(seasonWeight) // the middle of half-year A
	sum := 0.0
	for m := 0; m < months; m++ {
		d := 2*math.Pi*(float64(m)+0.5)/months - mid
		yearWave[m], halfWave[m] = math.Cos(d), math.Cos(2*d)
		if inA[m] = yearWave[m] > 0; inA[m] {
			sum += yearWave[m]
		}
	}
	for m := range yearWave {
		yearWave[m] *= months / 2 / sum
	}
}

// monthlySea returns the sea-level temperature of every month on the energy
// balance's grid. A month starts from the energy balance's own value. What the
// seasonal passes added to a half-year (the anomaly the wind carries inland
// and the heat of dry ground) is spread over the year as a mean and a yearly
// wave, such that the six months of each half-year average to that half-year
// (tSeaA, tSeaB).
func monthlySea(bal *ebm, tSeaA, tSeaB []float32) [][]float32 {
	n := len(tSeaA)
	out := make([][]float32, months)
	for m := range out {
		out[m] = make([]float32, n)
	}
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			var own [months]float64
			sumA, sumB := 0.0, 0.0
			for m := range own {
				own[m] = bal.month(i, m)
				if inA[m] {
					sumA += own[m]
				} else {
					sumB += own[m]
				}
			}
			addA, addB := float64(tSeaA[i])-sumA*2/months, float64(tSeaB[i])-sumB*2/months
			mean, swing := 0.5*(addA+addB), 0.5*(addA-addB)
			for m := range own {
				out[m][i] = float32(own[m] + mean + swing*yearWave[m])
			}
		}
	})
	return out
}

// monthlyRain splits the rain of the two half-years (a, b; mm per half-year)
// over their months. equinox is the rain a half-year would bring if all of it
// were like the equinox. Through the three goes a mean, a yearly wave and a
// half-yearly one: the mean and the yearly wave give each half-year its total,
// and the half-yearly wave makes the months where the half-years meet as wet
// as the equinox. Months the waves push below zero are dry, and the others
// are scaled so that each half-year keeps its total.
func monthlyRain(a, b, equinox []float32) [][]float32 {
	n := len(a)
	out := make([][]float32, months)
	for m := range out {
		out[m] = make([]float32, n)
	}
	const half = months / 2
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			pA, pB, pE := float64(a[i])/half, float64(b[i])/half, float64(equinox[i])/half
			mean, year := 0.5*(pA+pB), 0.5*(pA-pB)
			twice := mean - pE
			var r [months]float64
			sumA, sumB := 0.0, 0.0
			for m := range r {
				r[m] = math.Max(0, mean+year*yearWave[m]+twice*halfWave[m])
				if inA[m] {
					sumA += r[m]
				} else {
					sumB += r[m]
				}
			}
			// A half-year without rain has no rainy month.
			scaleA, scaleB := 0.0, 0.0
			if a[i] > 0 && sumA > 0 {
				scaleA = float64(a[i]) / sumA
			}
			if b[i] > 0 && sumB > 0 {
				scaleB = float64(b[i]) / sumB
			}
			for m := range r {
				if inA[m] {
					out[m][i] = float32(r[m] * scaleA)
				} else {
					out[m][i] = float32(r[m] * scaleB)
				}
			}
		}
	})
	return out
}

// modelledRain shares the rain of each half-year (a, b; mm per half-year)
// over its months as the month-by-month runs have it: month is the smooth
// split from monthlyRain and is overwritten in place, run the rain each
// month's own winds brought, in any one unit. A half-year keeps its total. A
// place where the runs of a half-year brought nothing keeps the smooth split
// for it.
func modelledRain(month, run [][]float32, a, b []float32) {
	par.For(len(a), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			sumA, sumB := 0.0, 0.0
			for m := range run {
				v := math.Max(0, float64(run[m][i]))
				if inA[m] {
					sumA += v
				} else {
					sumB += v
				}
			}
			for m := range run {
				total, sum := float64(b[i]), sumB
				if inA[m] {
					total, sum = float64(a[i]), sumA
				}
				if sum > 0 {
					month[m][i] = float32(math.Max(0, float64(run[m][i])) * total / sum)
				}
			}
		}
	})
}

// monthlyTemp takes the monthly sea-level temperatures to the surface grid
// and down the lapse rate to the ground (metres above sea level).
func monthlyTemp(coarse, fine *grid.Grid, sea [][]float32, ground []float32) [][]float32 {
	out := make([][]float32, len(sea))
	par.Do(len(sea), func(m int) {
		temp := grid.Prolong(coarse, fine, sea[m])
		for i := range temp {
			temp[i] -= lapseRate * ground[i] / 1000
		}
		out[m] = temp
	})
	return out
}

// iceMonths lowers the monthly temperatures to the surface of the ice sheets,
// as iceSheets has done for the half-years. Under ice the six months of a
// half-year keep their order and average to the half-year's temperature, but
// their swing is damped as far as it takes to keep the warmest of them at or
// below melting: a half-year that stands at 0 °C does so in every month.
func iceMonths(c *world.Climate) {
	par.For(len(c.Ice), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if c.Ice[i] <= 0 {
				continue
			}
			for _, a := range []bool{true, false} {
				surface := float64(c.TempB[i])
				if a {
					surface = float64(c.TempA[i])
				}
				sum, top := 0.0, math.Inf(-1)
				for m := range c.TempMonth {
					if inA[m] == a {
						t := float64(c.TempMonth[m][i])
						sum, top = sum+t, math.Max(top, t)
					}
				}
				bare := sum * 2 / months
				keep := 1.0
				if over := top - bare; over > -surface {
					keep = math.Max(0, -surface/over)
				}
				for m := range c.TempMonth {
					if inA[m] == a {
						c.TempMonth[m][i] = float32(math.Min(0, surface+keep*(float64(c.TempMonth[m][i])-bare)))
					}
				}
			}
		}
	})
}
