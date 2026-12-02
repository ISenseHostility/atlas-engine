package erosion

import (
	"planet/internal/grid"
	"planet/internal/par"
)

// The crust floats on the mantle. Where erosion takes rock away the crust
// rises to make up most of the loss, and where sediment piles up it sinks.
// The stiff outer shell spreads that over a few hundred km, so a valley does
// not rise by what the river cut from it, but by what the whole region lost:
// valleys still deepen, and the summits between them even gain a little.
const (
	// Share of a lost load that floats back up: crust ÷ mantle density.
	isostasy = 2700.0 / 3300.0
	// The grid whose cells are about as wide as the shell bends (≈ 220 km).
	flexLevel = 5
)

// rebound returns how far each cell floats up (or sinks, when negative) after
// its surface went from before to after.
func rebound(g *grid.Grid, before, after []float64) []float32 {
	lost := make([]float32, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			lost[i] = float32(before[i] - after[i])
		}
	})
	if g.Level <= flexLevel {
		for i := range lost {
			lost[i] *= isostasy
		}
		return lost
	}
	flex := grid.Get(flexLevel)
	up := grid.Prolong(flex, g, grid.Restrict(g, flex, lost))
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			up[i] *= isostasy
		}
	})
	return up
}
