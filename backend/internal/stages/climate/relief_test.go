package climate

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
)

// A ridge too narrow for the coarse grid, in a steady west wind: its windward
// flank must end up wetter than its lee flank, with the same rain in total.
func TestSharpenRainFollowsFineRelief(t *testing.T) {
	coarse, fine := grid.Get(5), grid.Get(7)
	const deg = math.Pi / 180
	height := make([]float32, fine.N)
	rain := make([]float32, fine.N)
	var wind comps
	for k := range wind {
		wind[k] = make([]float32, fine.N)
	}
	for i, p := range fine.Pos {
		lon, lat := geo.LonLat(p)
		rain[i] = 500
		if math.Abs(lat) > 40*deg || math.Abs(lon) > 60*deg {
			continue // sea
		}
		// 2 km high, about 1.5° to either side of the crest: one coarse cell.
		height[i] = 200 + float32(2000*math.Exp(-math.Pow(lon/(1.5*deg), 2)))
		e := geo.East(p).Scale(6)
		wind[0][i], wind[1][i], wind[2][i] = float32(e.X), float32(e.Y), float32(e.Z)
	}
	total := func() float64 {
		s := 0.0
		for i, r := range rain {
			s += float64(r) * float64(fine.Area[i])
		}
		return s
	}
	was := total()
	sharpenRain(coarse, fine, geo.EarthRadiusKm, rain, wind, height)

	flank := func(lo, hi float64) float64 {
		s, w := 0.0, 0.0
		for i, p := range fine.Pos {
			lon, lat := geo.LonLat(p)
			if lon > lo*deg && lon < hi*deg && math.Abs(lat) < 30*deg {
				s += float64(rain[i]) * float64(fine.Area[i])
				w += float64(fine.Area[i])
			}
		}
		return s / w
	}
	windward, lee := flank(-2, -0.5), flank(0.5, 2)
	if windward < 1.5*lee {
		t.Fatalf("windward flank %v mm, lee flank %v mm: the rain ignores the ridge", windward, lee)
	}
	if now := total(); math.Abs(now-was) > 0.01*was {
		t.Fatalf("rain in total changed from %v to %v", was, now)
	}
	for i, r := range rain {
		if r < 0 || math.IsNaN(float64(r)) {
			t.Fatalf("rain %v at cell %d", r, i)
		}
		if height[i] == 0 && math.Abs(float64(r)-500) > 150 {
			t.Fatalf("rain over open water moved from 500 to %v at cell %d", r, i)
		}
	}
	// On one grid there is nothing finer to follow.
	same := append([]float32(nil), rain...)
	sharpenRain(fine, fine, geo.EarthRadiusKm, same, wind, height)
	for i := range same {
		if same[i] != rain[i] {
			t.Fatal("rain changed with no finer grid to follow")
		}
	}
}
