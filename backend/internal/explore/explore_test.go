package explore

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
)

func TestSummarize(t *testing.T) {
	const level = 6
	g := grid.Get(level)
	elev := make([]float32, g.N)
	ocean := make([]uint8, g.N)
	big := geo.FromLonLat(0, 0)
	small := geo.FromLonLat(math.Pi, 0.3)
	lake := geo.FromLonLat(0, 0)
	for i := range elev {
		p := g.Pos[i]
		switch {
		case geo.Dist(p, lake) < 0.08:
			elev[i], ocean[i] = -50, 1 // a sea in the middle of the continent
		case geo.Dist(p, big) < 0.6:
			elev[i] = 300
			if geo.Dist(p, big) < 0.2 {
				elev[i] = 2000
			}
		case geo.Dist(p, small) < 0.04:
			elev[i] = 100
		default:
			elev[i], ocean[i] = -3000, 1
		}
	}
	st := Summarize(level, elev, 0, ocean)
	if st.Continents != 1 || st.Islands != 1 || st.InlandSeas != 1 {
		t.Fatalf("%+v", st)
	}
	// A cap of 0.6 rad holds (1 - cos 0.6)/2 ≈ 8.7 % of the globe.
	if st.LandPct < 7.5 || st.LandPct > 9.5 || st.MountainPct < 5 || st.MountainPct > 20 || st.LargestPct < 95 {
		t.Fatalf("%+v", st)
	}
}
