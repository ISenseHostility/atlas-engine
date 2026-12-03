package climate

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
)

func TestWindCellsFollowDayAndSize(t *testing.T) {
	cases := []struct {
		day, radius float64
		want        int
	}{
		{24, geo.EarthRadiusKm, 3},
		{12, geo.EarthRadiusKm, 7}, // v = 6, halfway between 5 and 7: rounds up
		{16, geo.EarthRadiusKm, 5},
		{72, geo.EarthRadiusKm, 1},
		{240, geo.EarthRadiusKm, 1},
		{6, geo.EarthRadiusKm, 9}, // v = 12 gives 13, kept at 9
		{24, 2000, 1},
		{24, 15000, 7},
		{6, 15000, 9},
		{240, 2000, 1},
	}
	for _, c := range cases {
		if got := windCells(c.day, c.radius); got != c.want {
			t.Errorf("day %v h, radius %v km: %d cells, want %d", c.day, c.radius, got, c.want)
		}
	}
	for day := 6.0; day <= 240; day += 3 {
		for radius := 2000.0; radius <= 15000; radius += 650 {
			if n := windCells(day, radius); n < 1 || n > 9 || n%2 == 0 {
				t.Fatalf("day %v h, radius %v km: %d cells", day, radius, n)
			}
		}
	}
}

func TestBeltFoldLeavesEarthAlone(t *testing.T) {
	for x := 0.0; x <= 90; x += 0.37 {
		if got := foldBelt(x, 3); got != x {
			t.Fatalf("three cells must not move %v, got %v", x, got)
		}
		// The rule itself agrees: three cells of 30° map onto themselves.
		if got := foldCells(x, 3); math.Abs(got-x) > 1e-9 {
			t.Fatalf("the fold at three cells moves %v to %v", x, got)
		}
	}
}

func TestBeltFoldIsContinuous(t *testing.T) {
	for _, n := range []int{1, 5, 7, 9} {
		if got := foldBelt(0, n); got != 0 {
			t.Fatalf("%d cells: the thermal equator maps to %v", n, got)
		}
		pole := 90.0
		if n == 1 {
			pole = 30 // one cell: sinking air at the pole, as in Earth's subtropics
		}
		if got := foldBelt(90, n); math.Abs(got-pole) > 1e-9 {
			t.Fatalf("%d cells: the pole maps to %v, want %v", n, got, pole)
		}
		prev := 0.0
		for x := 0.0; x <= 90; x += 0.01 {
			got := foldBelt(x, n)
			if got < 0 || got > 90 || math.IsNaN(got) {
				t.Fatalf("%d cells: %v maps to %v", n, x, got)
			}
			// 30° of belt in 90/n degrees: at most n/3 per degree.
			if math.Abs(got-prev) > 0.01*float64(n)/3+1e-9 {
				t.Fatalf("%d cells: the fold jumps from %v to %v at %v", n, prev, got, x)
			}
			prev = got
		}
	}
}

// turns counts how often f changes between rising and falling.
func turns(f []float64) int {
	n, last := 0, 0.0
	for i := 1; i < len(f); i++ {
		d := f[i] - f[i-1]
		if d == 0 {
			continue
		}
		if last != 0 && (d > 0) != (last > 0) {
			n++
		}
		last = d
	}
	return n
}

func TestAShortDayHasMorePressureBelts(t *testing.T) {
	belts := func(day float64) int {
		n := windCells(day, geo.EarthRadiusKm)
		var p []float64
		for x := 0.0; x <= 90; x += 0.25 {
			p = append(p, beltPressure(foldBelt(x, n)))
		}
		return turns(p)
	}
	earth, fast, slow := belts(24), belts(12), belts(72)
	if earth != 2 {
		t.Fatalf("a 24 h day has the subtropical high and the subpolar low: 2 turns, got %d", earth)
	}
	if fast <= earth {
		t.Fatalf("a 12 h day has %d turns of pressure, a 24 h day %d", fast, earth)
	}
	if slow >= earth {
		t.Fatalf("a 72 h day has %d turns of pressure, a 24 h day %d", slow, earth)
	}
}

// The wind itself shows the belts: on a planet without land the mean east
// wind changes sign between every two of them.
func TestAShortDayHasMoreWindBelts(t *testing.T) {
	g := grid.Get(5)
	height, land, temp := make([]float32, g.N), make([]bool, g.N), make([]float32, g.N)
	changes := func(day float64) int {
		p := pipeline.Defaults()
		p.DayLength = day
		c := windField(g, newPlanet(p), height, land, temp, 0, 0)
		east := make([]float32, g.N)
		for i, w := range c.wind {
			if v := w.Len(); math.IsNaN(v) || v > maxWind+1e-9 {
				t.Fatalf("day %v h: wind %v at cell %d", day, w, i)
			}
			east[i] = float32(w.Dot(geo.East(g.Pos[i])))
		}
		zon := zonalMean(g, east)
		n := 0
		for b := 1; b < zonalBins; b++ {
			if (zon[b] > 0) != (zon[b-1] > 0) {
				n++
			}
		}
		return n
	}
	earth, fast := changes(24), changes(12)
	if earth != 4 {
		t.Fatalf("a 24 h day: trades, westerlies and polar easterlies in each half, 4 changes; got %d", earth)
	}
	if fast <= earth {
		t.Fatalf("a 12 h day has %d changes of the mean wind, a 24 h day %d", fast, earth)
	}
}

func TestHeatSpread(t *testing.T) {
	if got := heatSpread(24, geo.EarthRadiusKm); got != 1 {
		t.Fatalf("Earth's heat spread must be exactly 1, got %v", got)
	}
	if slow, fast := heatSpread(96, geo.EarthRadiusKm), heatSpread(12, geo.EarthRadiusKm); !(slow > 1 && fast < 1) {
		t.Fatalf("a slow planet spreads heat more (%v), a fast one less (%v)", slow, fast)
	}
	if small, big := heatSpread(24, 4000), heatSpread(24, 9000); !(small > 1 && big < 1) {
		t.Fatalf("a small planet spreads heat more (%v), a large one less (%v)", small, big)
	}
	for _, c := range [][2]float64{{6, 15000}, {240, 2000}} {
		if got := heatSpread(c[0], c[1]); got < 0.4 || got > 2.5 {
			t.Fatalf("day %v h, radius %v km: heat spread %v is outside 0.4…2.5", c[0], c[1], got)
		}
	}
}

func TestEarthIsThePlanetOfTheDefaults(t *testing.T) {
	pl := newPlanet(pipeline.Defaults())
	if pl.cells != 3 || pl.spread != 1 || pl.size != 1 || pl.coriolis2 != coriolis2 || pl.metres != geo.EarthRadiusKm*1000 {
		t.Fatalf("the default planet is not Earth: %+v", pl)
	}
}
