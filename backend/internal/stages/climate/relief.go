package climate

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
)

// The moisture model runs on a coarser grid than the surface, so it only sees
// relief wider than its own cells. Within one of those cells the rain is not
// spread evenly: the slopes that face the wind take more of it and the slopes
// behind them less.
const (
	reliefLift  = 0.05 // m/s of extra lift that multiplies a slope's rain by e
	reliefLimit = 0.7  // a slope gets at most e^limit (twice) its share, at least e^-limit (half)
)

// sharpenRain moves rain around inside the cells of the coarse grid to follow
// the fine relief. rain has already been interpolated to the fine grid; wind
// is the season's wind there (3 components) and height the ground in metres
// above sea level, 0 over water; radiusKm is the planet's radius. What a
// coarse cell receives in total stays the same.
func sharpenRain(coarse, fine *grid.Grid, radiusKm float64, rain []float32, wind comps, height []float32) {
	if fine.Level <= coarse.Level {
		return
	}
	metresPerRadian := radiusKm * 1000
	lift := make([]float32, fine.N) // m/s the wind climbs (or drops, when negative)
	par.For(fine.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if height[i] > 0 {
				w := geo.Vec3{X: float64(wind[0][i]), Y: float64(wind[1][i]), Z: float64(wind[2][i])}
				lift[i] = float32(w.Dot(fine.Gradient(height, i)) / metresPerRadian)
			}
		}
	})
	// The lift the coarse grid already rained on is taken out, leaving what
	// only the fine grid can see.
	blur := func(f []float32) []float32 { return grid.Prolong(coarse, fine, grid.Restrict(fine, coarse, f)) }
	seen := blur(lift)
	sharp := make([]float32, fine.N)
	par.For(fine.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			sharp[i] = rain[i]
			if height[i] > 0 {
				x := float64(lift[i]-seen[i]) / reliefLift
				sharp[i] *= float32(math.Exp(math.Max(-reliefLimit, math.Min(reliefLimit, x))))
			}
		}
	})
	before, after := blur(rain), blur(sharp)
	par.For(fine.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if after[i] > 0 {
				rain[i] = sharp[i] * before[i] / after[i]
			}
		}
	})
}
