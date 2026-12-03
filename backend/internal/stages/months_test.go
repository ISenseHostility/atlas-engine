package stages_test

import (
	"math"
	"sort"
	"testing"

	"planet/internal/koppen"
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
