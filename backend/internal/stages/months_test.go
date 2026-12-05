package stages_test

import (
	"math"
	"sort"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/koppen"
	"planet/internal/stages/climate"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// Half-year A is months 1…6, counting from 0 at the northern spring equinox.
func inHalfA(m int) bool { return m >= 1 && m <= 6 }

func TestMonthsAddUpToTheHalfYears(t *testing.T) {
	out := stagetest.Run(t, stagetest.Small(), "climate")
	c := out["climate"].(*world.Climate)
	er := out["erosion"].(*world.Erosion)
	if d := out["climate1"].(*world.Climate); d.TempMonth != nil || d.PrecipMonth != nil {
		t.Fatalf("the pass before erosion stores %d and %d months, want none", len(d.TempMonth), len(d.PrecipMonth))
	}
	if len(c.TempMonth) != 12 || len(c.PrecipMonth) != 12 {
		t.Fatalf("the final pass stores %d and %d months, want 12 and 12", len(c.TempMonth), len(c.PrecipMonth))
	}
	n := len(c.TempA)
	for m := 0; m < 12; m++ {
		if len(c.TempMonth[m]) != n || len(c.PrecipMonth[m]) != n {
			t.Fatalf("month %d has %d and %d cells, want %d", m, len(c.TempMonth[m]), len(c.PrecipMonth[m]), n)
		}
	}
	// The stored warmest month is not the warmest of the twelve by construction.
	// It moves with its half-year: what the seasonal passes add (dry ground's
	// heat, the anomaly the wind carries inland) lifts every month of that
	// half-year alike. The months spread the same heat as a wave over the year,
	// which gives the middle of a half-year more of it and its ends less.
	// Where both half-years got the same, the two agree to 0.3 °C; elsewhere
	// they differ by up to a quarter or so of the difference.
	land, near := 0, 0
	var off []float64
	for i := 0; i < n; i++ {
		var tA, tB, pA, pB float64
		warm := math.Inf(-1)
		for m := 0; m < 12; m++ {
			tm, pm := float64(c.TempMonth[m][i]), float64(c.PrecipMonth[m][i])
			if math.IsNaN(tm) || math.IsNaN(pm) || pm < 0 {
				t.Fatalf("cell %d, month %d: %v °C, %v mm", i, m, tm, pm)
			}
			warm = math.Max(warm, tm)
			if inHalfA(m) {
				tA, pA = tA+tm/6, pA+pm
			} else {
				tB, pB = tB+tm/6, pB+pm
			}
		}
		if math.Abs(tA-float64(c.TempA[i])) > 0.01 || math.Abs(tB-float64(c.TempB[i])) > 0.01 {
			t.Fatalf("cell %d (ice %v m): months average to %v and %v °C, the half-years are %v and %v",
				i, c.Ice[i], tA, tB, c.TempA[i], c.TempB[i])
		}
		for _, h := range [][2]float64{{pA, float64(c.PrecipA[i])}, {pB, float64(c.PrecipB[i])}} {
			if d := math.Abs(h[0] - h[1]); d > 0.5 && d > 0.001*h[1] {
				t.Fatalf("cell %d: months add up to %v mm, the half-year has %v", i, h[0], h[1])
			}
		}
		if c.Ice[i] > 0 {
			if warm > 0 {
				t.Fatalf("cell %d: a month of %v °C on an ice sheet", i, warm)
			}
			continue
		}
		if er.Ocean[i] == 0 {
			land++
			d := warm - float64(c.TempWarm[i])
			off = append(off, d)
			if math.Abs(d) <= 1.25 {
				near++
			}
		}
	}
	sort.Float64s(off)
	q := func(p float64) float64 { return off[int(p*float64(len(off)-1))] }
	t.Logf("warmest month − stored warmest month on ice-free land, °C: min %.2f, 5%% %.2f, median %.2f, 95%% %.2f, max %.2f",
		off[0], q(0.05), q(0.5), q(0.95), off[len(off)-1])
	if float64(near) < 0.95*float64(land) || math.Abs(q(0.5)) > 0.25 || off[0] < -2.5 || off[len(off)-1] > 2.5 {
		t.Fatalf("the warmest month is within 1.25 °C of the stored one on %d of %d ice-free land cells (median %v, range %v…%v)",
			near, land, q(0.5), off[0], off[len(off)-1])
	}

	// The Köppen layer reads the months.
	zones := koppen.Layer(c)
	for i := 0; i < n; i++ {
		var tm, pm [12]float64
		for m := range tm {
			tm[m], pm[m] = float64(c.TempMonth[m][i]), float64(c.PrecipMonth[m][i])
		}
		if want := koppen.ClassifyMonths(tm, pm); zones[i] != want {
			t.Fatalf("cell %d: layer says class %d, its months %d", i, zones[i], want)
		}
	}
}

// A day swings widely in dry air far from the sea and little in wet air, on
// the coast and at sea.
func TestDailySwingFollowsTheClimate(t *testing.T) {
	out := stagetest.Run(t, stagetest.Small(), "climate")
	c := out["climate"].(*world.Climate)
	er := out["erosion"].(*world.Erosion)
	if d := out["climate1"].(*world.Climate); len(d.Swing) != len(d.TempA) {
		t.Fatalf("the pass before erosion knows the swing of %d cells of %d", len(d.Swing), len(d.TempA))
	}
	n := len(c.TempA)
	if len(c.Swing) != n {
		t.Fatalf("%d cells have a swing, of %d", len(c.Swing), n)
	}
	g := grid.Get(c.Level)
	var dry, wet, coast, inland []float64
	seaMax, landMin, landMax := 0.0, math.Inf(1), 0.0
	for i := 0; i < n; i++ {
		s := float64(c.Swing[i])
		if math.IsNaN(s) || s < 0.5 || s > world.SwingMax {
			t.Fatalf("cell %d swings %v °C", i, s)
		}
		if er.Ocean[i] != 0 {
			seaMax = math.Max(seaMax, s)
			continue
		}
		landMin, landMax = math.Min(landMin, s), math.Max(landMax, s)
		_, lat := geo.LonLat(g.Pos[i])
		if math.Abs(lat) > 50*math.Pi/180 || c.Ice[i] > 0 || er.Elevation[i]-er.SeaLevel > 1500 {
			continue
		}
		shore := false
		for _, j := range g.Neighbors(i) {
			shore = shore || er.Ocean[j] != 0
		}
		rain := float64(c.PrecipA[i] + c.PrecipB[i])
		switch {
		case shore:
			coast = append(coast, s)
		case rain < 300:
			dry = append(dry, s)
		case rain > 1500:
			wet = append(wet, s)
		}
		if !shore {
			inland = append(inland, s)
		}
	}
	mean := func(v []float64) float64 {
		sum := 0.0
		for _, x := range v {
			sum += x
		}
		return sum / float64(max(1, len(v)))
	}
	if seaMax > 1.5 {
		t.Errorf("the sea swings up to %v °C", seaMax)
	}
	if landMax < 12 || landMin < 1 {
		t.Errorf("the land swings %v…%v °C", landMin, landMax)
	}
	if len(dry) < 20 || len(wet) < 20 || len(coast) < 20 {
		t.Fatalf("%d dry, %d wet and %d coast cells to compare", len(dry), len(wet), len(coast))
	}
	if mean(dry) < mean(wet)+3 {
		t.Errorf("dry land swings %v °C, wet land %v", mean(dry), mean(wet))
	}
	if mean(inland) < mean(coast)+2 {
		t.Errorf("inland swings %v °C, the coast %v", mean(inland), mean(coast))
	}
	t.Logf("swing: dry %.1f, wet %.1f, coast %.1f, inland %.1f, land %.1f…%.1f °C", mean(dry), mean(wet), mean(coast), mean(inland), landMin, landMax)
	if climate.SwingMoisture(0) != 1 || climate.SwingMoisture(400) > 0.5 || climate.SwingMoisture(-5) != 1 {
		t.Errorf("moisture damps %v, %v and %v", climate.SwingMoisture(0), climate.SwingMoisture(400), climate.SwingMoisture(-5))
	}
}
