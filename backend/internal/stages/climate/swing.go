package climate

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/world"
)

// The daily swing: how far a day's temperature runs from the cold before
// dawn to the warm of the afternoon. Dry air under a clear sky lets the
// ground heat by day and cool by night, so a desert swings widely and a
// rainforest little; the sea hardly changes at all and holds its coasts
// steady; thin mountain air swings more; and near the poles, where the star
// circles low or not at all, there is little day and night to swing between.

const (
	// The swing of the driest and of the wettest ground far from any sea, °C,
	// and the monthly rain that takes it halfway from the one to the other.
	swingDry, swingWet = 17.0, 7.0
	swingHalfRainMm    = 55.0
	// The sea's own swing, and how far its steadying reaches inland.
	swingSea        = 1.0
	swingCoastShare = 0.45
	swingReachKm    = 220.0
	// Thin air: this much more for every km of height, up to swingHeightKm.
	swingPerKm    = 0.11
	swingHeightKm = 4.5
	// Poleward of swingPolarFrom the swing falls to swingPolarShare by the pole.
	swingPolarFrom, swingPolarShare = 55.0, 0.45
	swingMax                        = world.SwingMax
)

// SwingMoisture is how much a month's rain damps the daily swing: 1 for a
// month without rain, falling to swingWet/swingDry for a drenched one.
func SwingMoisture(rainMm float64) float64 {
	wet := max(0, rainMm) / (max(0, rainMm) + swingHalfRainMm)
	return 1 - (1-swingWet/swingDry)*wet
}

// dailySwing works out the year's mean daily swing of every cell, °C. rain
// is the year's rain by month where there are months, else nil and the two
// half-years are read.
func dailySwing(g *grid.Grid, radiusKm float64, t Terrain, out *world.Climate) []float32 {
	n := g.N
	// How far each land cell lies from the sea, by rings of neighbours.
	const far = int32(1 << 30)
	rings := make([]int32, n)
	queue := make([]int32, 0, n)
	for i := 0; i < n; i++ {
		rings[i] = far
		if t.Ocean[i] != 0 {
			rings[i] = 0
			queue = append(queue, int32(i))
		}
	}
	for head := 0; head < len(queue); head++ {
		i := queue[head]
		for _, j := range g.Neighbors(int(i)) {
			if rings[j] == far {
				rings[j] = rings[i] + 1
				queue = append(queue, j)
			}
		}
	}
	stepKm := g.SpacingKm(radiusKm)
	swing := make([]float32, n)
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if t.Ocean[i] != 0 {
				swing[i] = swingSea
				continue
			}
			// The year's mean damping by rain, month by month where the months are known.
			moist := 0.0
			if len(out.PrecipMonth) > 0 {
				for _, month := range out.PrecipMonth {
					moist += SwingMoisture(float64(month[i]))
				}
				moist /= float64(len(out.PrecipMonth))
			} else {
				moist = 0.5 * (SwingMoisture(float64(out.PrecipA[i])/6) + SwingMoisture(float64(out.PrecipB[i])/6))
			}
			v := swingDry * moist
			// A world without a sea has nothing to hold its coasts steady.
			if rings[i] != far {
				inland := 1 - math.Exp(-float64(rings[i])*stepKm/swingReachKm)
				v *= swingCoastShare + (1-swingCoastShare)*inland
			}
			h := math.Max(0, float64(t.Elevation[i]-t.SeaLevel)) / 1000
			v *= 1 + swingPerKm*math.Min(h, swingHeightKm)
			_, lat := geo.LonLat(g.Pos[i])
			if a := math.Abs(lat) * 180 / math.Pi; a > swingPolarFrom {
				u := math.Min(1, (a-swingPolarFrom)/(90-swingPolarFrom))
				v *= 1 - (1-swingPolarShare)*u*u*(3-2*u)
			}
			// Under an ice sheet the air stays near freezing by day and by night.
			if out.Ice != nil && out.Ice[i] > 0 {
				v *= 0.7
			}
			swing[i] = float32(math.Max(swingSea, math.Min(swingMax, v)))
		}
	})
	return swing
}

// MonthSwing shares a cell's daily swing out among the twelve months by how
// dry each is: a dry month swings more than a wet one, and the twelve average
// to the year's. All zero for a climate without months or without a swing.
func MonthSwing(c *world.Climate, cell int32) [12]float64 {
	var swing [12]float64
	if len(c.PrecipMonth) != 12 || int(cell) >= len(c.Swing) || cell < 0 {
		return swing
	}
	year := float64(c.Swing[cell])
	var damp [12]float64
	mean := 0.0
	for m := range damp {
		damp[m] = SwingMoisture(float64(c.PrecipMonth[m][cell]))
		mean += damp[m] / 12
	}
	for m := range swing {
		swing[m] = year * damp[m] / mean
	}
	return swing
}
