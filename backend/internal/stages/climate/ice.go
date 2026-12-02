package climate

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

// Ice sheets. Land keeps its snow through the summer where the warm half of
// the year is cold enough, and the wetter the place the warmer that may be.
// The test is on the half-year mean and not on the warmest month: what melts
// a sheet is the warmth of the whole melt season added up, and the half-year
// mean follows that sum closely. The peak month would mislead, because bare
// polar land under a midnight sun has a short hot summer (15 °C and more)
// that an ice sheet, once it stands there high and bright, never sees.
// Ice that has formed stands high and bright, which keeps it cold: a sheet
// that starts on a polar highland overruns the lowland around it, where bare
// ground would have thawed every summer, and its surface is colder than the
// bedrock under it would be.
const (
	iceLine    = -3.0   // °C: warm half-year mean below which dry land stays frozen
	iceRainMM  = 600.0  // mm/yr of snowfall that lifts that line by 1 °C
	iceLineMax = 3.0    // °C: no amount of snow carries ice into a warmer summer
	iceSpill   = 5.5    // °C a sheet can advance past the line once it exists
	iceProfile = 3.4    // m of ice per √m from the margin (a plastic ice sheet)
	iceMaxM    = 3600.0 // m
	iceFloat   = 0.7    // share of the ice that stands above the bedrock it presses down
)

// SnowLine is the warm half-year temperature (°C) below which land with this
// much precipitation (mm/yr) keeps its snow through the summer.
func SnowLine(precip float64) float64 {
	return math.Min(iceLineMax, iceLine+precip/iceRainMM)
}

// iceSheets returns ice thickness in metres per cell (0 where there is none)
// and lowers the climate's temperatures to the ice surface.
func iceSheets(g *grid.Grid, ocean []uint8, c *world.Climate) []float32 {
	ice := make([]float32, g.N)
	// 2 = cold enough to start, 1 = cold enough to be overrun.
	can := make([]uint8, g.N)
	var queue []int32
	for i := range can {
		if ocean[i] != 0 {
			continue
		}
		warm := float64(max(c.TempA[i], c.TempB[i]))
		line := SnowLine(float64(c.PrecipA[i] + c.PrecipB[i]))
		switch {
		case warm < line:
			can[i] = 2
			queue = append(queue, int32(i))
		case warm < line+iceSpill:
			can[i] = 1
		}
	}
	if len(queue) == 0 {
		return ice
	}
	for q := 0; q < len(queue); q++ {
		for _, j := range g.Neighbors(int(queue[q])) {
			if can[j] == 1 {
				can[j] = 2
				queue = append(queue, j)
			}
		}
	}
	// Thickness grows with the distance to the margin, counted in cells.
	hops := make([]int32, g.N)
	queue = queue[:0]
	for i := range can {
		if can[i] != 2 {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if can[j] != 2 {
				hops[i] = 1
				queue = append(queue, int32(i))
				break
			}
		}
	}
	for q := 0; q < len(queue); q++ {
		i := queue[q]
		for _, j := range g.Neighbors(int(i)) {
			if can[j] == 2 && hops[j] == 0 {
				hops[j] = hops[i] + 1
				queue = append(queue, j)
			}
		}
	}
	cell := g.Spacing * geo.EarthRadiusKm * 1000
	for i := range ice {
		if can[i] != 2 {
			continue
		}
		// A sheet with no margin at all (every cell of the planet) is as thick as ice gets.
		h := iceMaxM
		if hops[i] > 0 {
			h = math.Min(iceMaxM, iceProfile*math.Sqrt((float64(hops[i])-0.5)*cell))
		}
		ice[i] = float32(h)
		// The surface stands higher, and it cannot be warmer than melting ice.
		drop := float32(lapseRate * iceFloat * h / 1000)
		for _, t := range [][]float32{c.TempA, c.TempB, c.TempWarm, c.TempCold} {
			t[i] = min(0, t[i]-drop)
		}
	}
	return ice
}
