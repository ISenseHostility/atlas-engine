package climate

import (
	"math"
	"testing"

	"planet/internal/world"
)

func TestMonthWavesFitTheHalfYears(t *testing.T) {
	var yearA, yearB, halfA, halfB float64
	for m := 0; m < months; m++ {
		if inA[m] != (m >= 1 && m <= 6) {
			t.Fatalf("month %d: in half-year A %v", m, inA[m])
		}
		if inA[m] {
			yearA, halfA = yearA+yearWave[m], halfA+halfWave[m]
		} else {
			yearB, halfB = yearB+yearWave[m], halfB+halfWave[m]
		}
	}
	if math.Abs(yearA-6) > 1e-12 || math.Abs(yearB+6) > 1e-12 || math.Abs(halfA) > 1e-12 || math.Abs(halfB) > 1e-12 {
		t.Fatalf("waves add up to %v and %v, %v and %v over the half-years; want 6, -6, 0, 0", yearA, yearB, halfA, halfB)
	}
	// The yearly wave peaks in the two months around the middle of A.
	if math.Abs(yearWave[3]-yearWave[4]) > 1e-12 || yearWave[3] < yearWave[2] || yearWave[9] > yearWave[8] {
		t.Fatalf("yearly wave %v", yearWave)
	}
}

func TestMonthlyRainKeepsTheHalfYears(t *testing.T) {
	// Even, a wet A, an equinox far wetter than either half-year, a dry A, no rain at all.
	a := []float32{600, 1200, 300, 0, 0}
	b := []float32{600, 60, 300, 500, 0}
	e := []float32{600, 400, 1800, 100, 50}
	r := monthlyRain(a, b, e)
	for i := range a {
		sumA, sumB := 0.0, 0.0
		for m := 0; m < months; m++ {
			v := float64(r[m][i])
			if v < 0 || math.IsNaN(v) {
				t.Fatalf("cell %d, month %d: %v mm", i, m, v)
			}
			if inA[m] {
				sumA += v
			} else {
				sumB += v
			}
		}
		if math.Abs(sumA-float64(a[i])) > 1e-3 || math.Abs(sumB-float64(b[i])) > 1e-3 {
			t.Fatalf("cell %d: months add up to %v and %v mm, want %v and %v", i, sumA, sumB, a[i], b[i])
		}
	}
	for m := 0; m < months; m++ {
		if math.Abs(float64(r[m][0])-100) > 1e-3 {
			t.Fatalf("an even year has %v mm in month %d, want 100", r[m][0], m)
		}
	}
	// A wet half-year peaks in its middle; a wet equinox makes two rainy
	// seasons, where the half-years meet.
	if r[3][1] <= r[1][1] || r[1][1] <= r[0][1] || r[0][1] <= r[9][1] {
		t.Fatalf("one rainy season expected: %v", column(r, 1))
	}
	if r[1][2] <= r[3][2] || r[6][2] <= r[4][2] || r[0][2] <= r[9][2] || r[7][2] <= r[10][2] {
		t.Fatalf("two rainy seasons expected: %v", column(r, 2))
	}
}

func column(r [][]float32, i int) []float32 {
	out := make([]float32, len(r))
	for m := range r {
		out[m] = r[m][i]
	}
	return out
}

func TestIceMonthsStayFrozenAndKeepTheMean(t *testing.T) {
	// Three cells under ice and one without. Before the ice the months of A
	// average 2 °C and those of B −10 °C.
	bare := func(m int) float32 {
		if inA[m] {
			return 2 + 4*float32(yearWave[m]-1)
		}
		return -10 + 4*float32(yearWave[m]+1)
	}
	c := &world.Climate{
		Ice: []float32{1000, 1000, 1000, 0},
		// The ice surface: far below melting, just below it, at it.
		TempA: []float32{-8, -0.5, 0, 2},
		TempB: []float32{-20, -10.5, -10, -10},
	}
	for m := 0; m < months; m++ {
		c.TempMonth = append(c.TempMonth, []float32{bare(m), bare(m), bare(m), bare(m)})
	}
	iceMonths(c)
	for i := range c.Ice {
		sumA, sumB, top := 0.0, 0.0, math.Inf(-1)
		for m := 0; m < months; m++ {
			v := float64(c.TempMonth[m][i])
			top = math.Max(top, v)
			if inA[m] {
				sumA += v / 6
			} else {
				sumB += v / 6
			}
		}
		if math.Abs(sumA-float64(c.TempA[i])) > 1e-4 || math.Abs(sumB-float64(c.TempB[i])) > 1e-4 {
			t.Fatalf("cell %d: months average %v and %v °C, want %v and %v", i, sumA, sumB, c.TempA[i], c.TempB[i])
		}
		if c.Ice[i] > 0 && top > 0 {
			t.Fatalf("cell %d: %v °C on the ice", i, top)
		}
	}
	// Well below melting the months are only lowered, all by the same 10 °C.
	for m := 0; m < months; m++ {
		if d := float64(bare(m) - c.TempMonth[m][0]); math.Abs(d-10) > 1e-4 {
			t.Fatalf("month %d dropped by %v °C, want 10", m, d)
		}
		if c.TempMonth[m][3] != bare(m) {
			t.Fatalf("month %d changed without ice", m)
		}
	}
	// A half-year at melting point is there in every month.
	for m := 0; m < months; m++ {
		if inA[m] && c.TempMonth[m][2] != 0 {
			t.Fatalf("month %d is %v °C on ice that stands at 0 °C", m, c.TempMonth[m][2])
		}
	}
}
