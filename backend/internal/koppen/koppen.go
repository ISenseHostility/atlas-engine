// Package koppen sorts every place into a Köppen–Geiger climate class.
//
// Köppen's rules read monthly normals. The final climate has them, and
// ClassifyMonths applies the rules as written (Peel et al., 2007). The climate
// before erosion stores less: the mean temperature and the rain of each
// half-year, and the warmest and the coldest month. Classify fills in the
// missing months with a sine through what is known, which is how a seasonal
// cycle mostly runs. That puts a place in the right class except close to a
// boundary that turns on one dry month.
package koppen

import (
	"math"

	"planet/internal/par"
	"planet/internal/world"
)

// Class is one row of the table, as the UI needs it.
type Class struct {
	ID    int    `json:"id"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Ids, in the table's order. 0 is no class.
const (
	Af uint8 = iota + 1
	Am
	Aw
	BWh
	BWk
	BSh
	BSk
	Csa
	Csb
	Csc
	Cwa
	Cwb
	Cwc
	Cfa
	Cfb
	Cfc
	Dsa
	Dsb
	Dsc
	Dsd
	Dwa
	Dwb
	Dwc
	Dwd
	Dfa
	Dfb
	Dfc
	Dfd
	ET
	EF
)

// Classes lists every class with the colours of the usual Köppen–Geiger maps.
var Classes = []Class{
	{int(Af), "Af", "Tropical rainforest", "#0000ff"},
	{int(Am), "Am", "Tropical monsoon", "#0078ff"},
	{int(Aw), "Aw", "Tropical savanna", "#46aafa"},
	{int(BWh), "BWh", "Hot desert", "#ff0000"},
	{int(BWk), "BWk", "Cold desert", "#ff9696"},
	{int(BSh), "BSh", "Hot steppe", "#f5a500"},
	{int(BSk), "BSk", "Cold steppe", "#ffdc64"},
	{int(Csa), "Csa", "Mediterranean, hot summer", "#ffff00"},
	{int(Csb), "Csb", "Mediterranean, warm summer", "#c8c800"},
	{int(Csc), "Csc", "Mediterranean, cold summer", "#969600"},
	{int(Cwa), "Cwa", "Subtropical, dry winter", "#96ff96"},
	{int(Cwb), "Cwb", "Subtropical highland", "#64c864"},
	{int(Cwc), "Cwc", "Cold subtropical highland", "#329632"},
	{int(Cfa), "Cfa", "Humid subtropical", "#c8ff50"},
	{int(Cfb), "Cfb", "Oceanic", "#64ff50"},
	{int(Cfc), "Cfc", "Subpolar oceanic", "#32c800"},
	{int(Dsa), "Dsa", "Continental, dry hot summer", "#ff00ff"},
	{int(Dsb), "Dsb", "Continental, dry warm summer", "#c800c8"},
	{int(Dsc), "Dsc", "Subarctic, dry summer", "#963296"},
	{int(Dsd), "Dsd", "Severe subarctic, dry summer", "#966496"},
	{int(Dwa), "Dwa", "Continental, dry winter, hot summer", "#aaafff"},
	{int(Dwb), "Dwb", "Continental, dry winter, warm summer", "#5a78dc"},
	{int(Dwc), "Dwc", "Subarctic, dry winter", "#4b50b4"},
	{int(Dwd), "Dwd", "Severe subarctic, dry winter", "#320087"},
	{int(Dfa), "Dfa", "Humid continental, hot summer", "#00ffff"},
	{int(Dfb), "Dfb", "Humid continental, warm summer", "#37c8ff"},
	{int(Dfc), "Dfc", "Subarctic", "#007d7d"},
	{int(Dfd), "Dfd", "Severe subarctic", "#00465f"},
	{int(ET), "ET", "Tundra", "#b2b2b2"},
	{int(EF), "EF", "Ice cap", "#666666"},
}

// halfYearSwing is the sum of a unit sine's six monthly values around its
// peak: what a half-year total gains over the mean for each unit of swing.
const halfYearSwing = 3.864

// Classify returns the class of one place. tA and tB are the mean temperatures
// of the two half-years, tWarm and tCold those of the warmest and the coldest
// month, all in °C; pA and pB are the rain of the two half-years in mm.
func Classify(tA, tB, tWarm, tCold, pA, pB float64) uint8 {
	if tWarm < 10 {
		if tWarm > 0 {
			return ET
		}
		return EF
	}
	tMean := 0.5 * (tA + tB)
	pA, pB = math.Max(pA, 0), math.Max(pB, 0)
	pYear := pA + pB
	pSummer, pWinter := pA, pB
	if tB > tA {
		pSummer, pWinter = pB, pA
	}

	// Dry climates: less rain than the warmth can evaporate. Rain that falls
	// in the warm season counts for less.
	threshold := 20 * tMean
	switch share := pSummer / math.Max(pYear, 1e-9); {
	case share >= 0.7:
		threshold += 280
	case share >= 0.3:
		threshold += 140
	}
	if pYear < threshold {
		hot := tMean >= 18
		switch {
		case pYear < 0.5*threshold && hot:
			return BWh
		case pYear < 0.5*threshold:
			return BWk
		case hot:
			return BSh
		}
		return BSk
	}

	// The driest and the wettest month, from a sine through the half-years.
	mean := pYear / 12
	swing := math.Min(mean, math.Abs(pA-pB)/(2*halfYearSwing))
	driest, wettest := mean-swing, mean+swing

	if tCold >= 18 {
		switch {
		case driest >= 60:
			return Af
		case driest >= 100-pYear/25:
			return Am
		}
		return Aw
	}

	// Months above 10 °C, from a sine between the coldest and the warmest month.
	months := 12.0
	if half := 0.5 * (tWarm - tCold); half > 0 {
		x := (10 - 0.5*(tWarm+tCold)) / half
		months = 12 * math.Acos(math.Max(-1, math.Min(1, x))) / math.Pi
	}
	// 0: hot summer, 1: warm summer, 2: cold summer, 3: severe winter.
	heat := 2
	switch {
	case tWarm >= 22:
		heat = 0
	case months >= 4:
		heat = 1
	case tCold < -38:
		heat = 3
	}
	// 0: dry summer, 1: dry winter, 2: no dry season.
	season := 2
	switch {
	case pSummer < pWinter && driest < 40 && driest < wettest/3:
		season = 0
	case pWinter < pSummer && driest < wettest/10:
		season = 1
	}
	if tCold > 0 {
		// The temperate group has no severe-winter class.
		return [3][3]uint8{{Csa, Csb, Csc}, {Cwa, Cwb, Cwc}, {Cfa, Cfb, Cfc}}[season][min(heat, 2)]
	}
	return [3][4]uint8{{Dsa, Dsb, Dsc, Dsd}, {Dwa, Dwb, Dwc, Dwd}, {Dfa, Dfb, Dfc, Dfd}}[season][heat]
}

// ClassifyMonths returns the class of one place from its twelve months: mean
// temperatures in °C and rain in mm. Months 1…6 (counting from 0) are one
// half-year and the other six the other; summer is the warmer of the two.
func ClassifyMonths(t, p [12]float64) uint8 {
	inFirst := func(m int) bool { return m >= 1 && m <= 6 }
	tWarm, tCold := math.Inf(-1), math.Inf(1)
	tYear, tFirst, pYear := 0.0, 0.0, 0.0
	above10 := 0
	for m := range t {
		p[m] = math.Max(p[m], 0)
		tWarm, tCold = math.Max(tWarm, t[m]), math.Min(tCold, t[m])
		tYear += t[m]
		pYear += p[m]
		if inFirst(m) {
			tFirst += t[m]
		}
		if t[m] >= 10 {
			above10++
		}
	}
	if tWarm < 10 {
		if tWarm > 0 {
			return ET
		}
		return EF
	}
	tMean := tYear / 12
	summerFirst := tFirst >= tYear-tFirst

	// Rain of the summer and of the winter, and the driest and the wettest
	// month of each.
	pSummer, pWinter := 0.0, 0.0
	summerDry, winterDry := math.Inf(1), math.Inf(1)
	summerWet, winterWet := 0.0, 0.0
	for m := range p {
		if inFirst(m) == summerFirst {
			pSummer += p[m]
			summerDry, summerWet = math.Min(summerDry, p[m]), math.Max(summerWet, p[m])
		} else {
			pWinter += p[m]
			winterDry, winterWet = math.Min(winterDry, p[m]), math.Max(winterWet, p[m])
		}
	}
	driest := math.Min(summerDry, winterDry)

	// Dry climates: less rain than the warmth can evaporate. Rain that falls
	// in the warm season counts for less.
	threshold := 20 * tMean
	switch {
	case pWinter >= 0.7*pYear:
	case pSummer >= 0.7*pYear:
		threshold += 280
	default:
		threshold += 140
	}
	if pYear < threshold {
		hot := tMean >= 18
		switch {
		case pYear < 0.5*threshold && hot:
			return BWh
		case pYear < 0.5*threshold:
			return BWk
		case hot:
			return BSh
		}
		return BSk
	}

	if tCold >= 18 {
		switch {
		case driest >= 60:
			return Af
		case driest >= 100-pYear/25:
			return Am
		}
		return Aw
	}

	// 0: hot summer, 1: warm summer, 2: cold summer, 3: severe winter.
	heat := 2
	switch {
	case tWarm >= 22:
		heat = 0
	case above10 >= 4:
		heat = 1
	case tCold < -38:
		heat = 3
	}
	// 0: dry summer, 1: dry winter, 2: no dry season. A place that is both
	// goes by the season with less rain.
	drySummer := summerDry < 40 && summerDry < winterWet/3
	dryWinter := winterDry < summerWet/10
	if drySummer && dryWinter {
		drySummer = pSummer < pWinter
		dryWinter = !drySummer
	}
	season := 2
	switch {
	case drySummer:
		season = 0
	case dryWinter:
		season = 1
	}
	if tCold > 0 {
		// The temperate group has no severe-winter class.
		return [3][3]uint8{{Csa, Csb, Csc}, {Cwa, Cwb, Cwc}, {Cfa, Cfb, Cfc}}[season][min(heat, 2)]
	}
	return [3][4]uint8{{Dsa, Dsb, Dsc, Dsd}, {Dwa, Dwb, Dwc, Dwd}, {Dfa, Dfb, Dfc, Dfd}}[season][heat]
}

// Layer classifies every cell of a climate: from its months where it has
// them, else from its half-years.
func Layer(c *world.Climate) []uint8 {
	out := make([]uint8, len(c.TempA))
	if len(c.TempMonth) == 12 && len(c.PrecipMonth) == 12 {
		par.For(len(out), func(lo, hi int) {
			for i := lo; i < hi; i++ {
				var t, p [12]float64
				for m := range t {
					t[m], p[m] = float64(c.TempMonth[m][i]), float64(c.PrecipMonth[m][i])
				}
				out[i] = ClassifyMonths(t, p)
			}
		})
		return out
	}
	par.For(len(out), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			out[i] = Classify(float64(c.TempA[i]), float64(c.TempB[i]), float64(c.TempWarm[i]), float64(c.TempCold[i]),
				float64(c.PrecipA[i]), float64(c.PrecipB[i]))
		}
	})
	return out
}
