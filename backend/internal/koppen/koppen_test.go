package koppen

import (
	"testing"

	"planet/internal/world"
)

// Real places, from their climate normals, must land in their Köppen class.
// tA and pA are April to September, tB and pB October to March.
func TestEarthPlacesGetTheirClass(t *testing.T) {
	code := map[uint8]string{}
	for _, c := range Classes {
		code[uint8(c.ID)] = c.Code
	}
	places := []struct {
		place                        string
		tA, tB, tWarm, tCold, pA, pB float64
		want                         string
	}{
		{"Singapore", 28, 27, 28.5, 26.5, 1000, 1400, "Af"},
		{"Jakarta", 28, 27.5, 28.5, 27, 480, 1340, "Am"},
		{"Mumbai", 28.5, 26, 30, 24, 2330, 70, "Aw"},
		{"Bamako", 29, 27, 32, 25, 940, 50, "Aw"},
		{"Cairo", 26.5, 17.5, 29, 14, 3, 22, "BWh"},
		{"Kyzylorda", 21, -0.5, 28, -8, 50, 100, "BWk"},
		{"Niamey", 31, 27.5, 34, 24.5, 530, 10, "BSh"},
		{"Astrakhan", 19.5, 1.5, 25.5, -4.5, 120, 110, "BSk"},
		{"Rome", 21.5, 10.5, 25, 7.5, 220, 520, "Csa"},
		// South of the equator the warm half-year is the second one.
		{"Perth", 15, 22, 25, 13, 620, 110, "Csa"},
		{"San Francisco", 15.5, 12, 17.5, 10.5, 60, 540, "Csb"},
		{"Hong Kong", 27.5, 19, 29, 16.5, 1950, 450, "Cwa"},
		{"Shanghai", 24, 9.5, 28.5, 4.5, 800, 380, "Cfa"},
		{"London", 15.5, 7.5, 19, 5.5, 300, 320, "Cfb"},
		{"Reykjavik", 9.2, 1.5, 11.6, 0.1, 350, 530, "Cfc"},
		{"Beijing", 21.5, 2, 26.5, -3.5, 520, 50, "Dwa"},
		{"Chicago", 18.9, 2, 24.3, -4, 560, 400, "Dfa"},
		{"Moscow", 14.4, -1.8, 19.7, -6.2, 420, 290, "Dfb"},
		{"Fairbanks", 10.5, -15.5, 17.2, -22, 190, 100, "Dfc"},
		{"Verkhoyansk", 7, -32, 16.5, -45, 120, 60, "Dfd"},
		{"Utqiagvik", -1, -21.5, 4.9, -26, 75, 40, "ET"},
		{"central Greenland", -18, -38, -12, -42, 60, 80, "EF"},
	}
	for _, p := range places {
		if got := code[Classify(p.tA, p.tB, p.tWarm, p.tCold, p.pA, p.pB)]; got != p.want {
			t.Errorf("%s: %s, want %s", p.place, got, p.want)
		}
	}
}

func TestTableMatchesTheIds(t *testing.T) {
	if len(Classes) != int(EF) {
		t.Fatalf("%d rows for %d ids", len(Classes), EF)
	}
	seen := map[string]bool{}
	for k, c := range Classes {
		if c.ID != k+1 || c.Code == "" || c.Name == "" || len(c.Color) != 7 || seen[c.Code] {
			t.Fatalf("row %d: %+v", k, c)
		}
		seen[c.Code] = true
	}
}

func TestEveryInputGetsAClass(t *testing.T) {
	// A sweep across odd inputs, with no rain and with a flat year among them.
	for _, tMean := range []float64{-60, -10, 0, 9.9, 10, 18, 35, 70} {
		for _, swing := range []float64{0, 5, 40} {
			for _, rain := range []float64{0, 100, 3000} {
				for _, split := range []float64{0, 0.5, 1} {
					id := Classify(tMean+swing/2, tMean-swing/2, tMean+swing, tMean-swing, rain*split, rain*(1-split))
					if id < Af || id > EF {
						t.Fatalf("t %v swing %v rain %v split %v: id %d", tMean, swing, rain, split, id)
					}
				}
			}
		}
	}
}

func TestLayerClassifiesEveryCell(t *testing.T) {
	c := &world.Climate{
		TempA: []float32{28, -18}, TempB: []float32{27, -38}, TempWarm: []float32{28.5, -12}, TempCold: []float32{26.5, -42},
		PrecipA: []float32{1000, 60}, PrecipB: []float32{1400, 80},
	}
	if got := Layer(c); len(got) != 2 || got[0] != Af || got[1] != EF {
		t.Fatalf("got %v, want [Af EF]", got)
	}
}

// Twelve months of a real place must land in its class too. Each place is
// tried with its year starting in March, which puts April to September in
// months 1…6, and starting in September, which puts them in the other
// half-year: summer is the warmer half, whichever it is.
func TestMonthsGetTheirClass(t *testing.T) {
	code := map[uint8]string{}
	for _, c := range Classes {
		code[uint8(c.ID)] = c.Code
	}
	places := []struct {
		place string
		t, p  [12]float64 // January … December
		want  string
	}{
		{"Singapore",
			[12]float64{26.5, 27.1, 27.5, 28.0, 28.3, 28.3, 27.9, 27.9, 27.6, 27.6, 27.0, 26.4},
			[12]float64{235, 113, 171, 154, 171, 132, 146, 149, 125, 168, 252, 332}, "Af"},
		{"Bamako",
			[12]float64{24.9, 27.9, 30.6, 32.0, 31.1, 28.6, 26.6, 26.0, 26.6, 28.0, 27.1, 24.9},
			[12]float64{1, 0, 2, 20, 55, 130, 230, 300, 200, 60, 3, 0}, "Aw"},
		{"Cairo",
			[12]float64{14.0, 15.1, 17.6, 21.5, 24.9, 27.0, 28.4, 28.2, 26.6, 23.3, 19.5, 15.4},
			[12]float64{5, 4, 4, 1, 1, 0, 0, 0, 0, 1, 4, 6}, "BWh"},
		{"Rome",
			[12]float64{7.5, 8.2, 10.2, 12.6, 17.2, 21.1, 24.1, 24.5, 20.8, 16.4, 11.4, 8.4},
			[12]float64{67, 73, 58, 81, 53, 34, 19, 37, 73, 113, 115, 81}, "Csa"},
		// South of the equator the warm half-year is the other one.
		{"Perth",
			[12]float64{24.5, 24.9, 23.1, 19.8, 16.5, 14.1, 13.1, 13.5, 14.8, 16.8, 19.9, 22.6},
			[12]float64{15, 9, 20, 36, 90, 128, 147, 123, 80, 39, 24, 10}, "Csa"},
		{"London",
			[12]float64{5.2, 5.3, 7.6, 9.9, 13.3, 16.5, 18.7, 18.5, 15.7, 12.0, 8.0, 5.5},
			[12]float64{55, 41, 42, 44, 49, 45, 45, 50, 49, 69, 59, 55}, "Cfb"},
		{"Fairbanks",
			[12]float64{-22.2, -18.9, -11.4, 0.5, 9.9, 15.9, 17.2, 13.7, 7.4, -3.9, -15.9, -20.4},
			[12]float64{15, 11, 7, 8, 15, 35, 55, 48, 28, 21, 17, 16}, "Dfc"},
		{"Utqiagvik",
			[12]float64{-25.2, -25.9, -24.8, -16.8, -6.0, 2.2, 5.3, 4.2, 0.3, -7.6, -16.3, -22.3},
			[12]float64{3, 4, 3, 4, 5, 9, 25, 27, 18, 11, 6, 4}, "ET"},
		{"central Greenland",
			[12]float64{-42, -42, -40, -32, -21, -14, -12, -15, -23, -32, -37, -41},
			[12]float64{10, 9, 9, 10, 9, 10, 14, 15, 13, 13, 12, 11}, "EF"},
		{"Beijing",
			[12]float64{-2.7, 0.6, 7.5, 15.1, 21.3, 25.3, 27.2, 26.1, 21.2, 13.8, 5.2, -0.9},
			[12]float64{3, 5, 9, 21, 36, 76, 170, 150, 60, 23, 10, 2}, "Dwa"},
	}
	for _, pl := range places {
		for _, start := range []int{2, 8} {
			var tm, pm [12]float64
			for m := range tm {
				tm[m], pm[m] = pl.t[(m+start)%12], pl.p[(m+start)%12]
			}
			if got := code[ClassifyMonths(tm, pm)]; got != pl.want {
				t.Errorf("%s, year from month %d: %s, want %s", pl.place, start, got, pl.want)
			}
		}
	}
}

func TestEveryYearOfMonthsGetsAClass(t *testing.T) {
	for _, tMean := range []float64{-60, -10, 0, 9.9, 10, 18, 35, 70} {
		for _, swing := range []float64{0, 5, 40} {
			for _, rain := range []float64{0, 8, 250} {
				for _, wetFrom := range []int{0, 3, 9} {
					var tm, pm [12]float64
					for m := range tm {
						tm[m] = tMean + swing*float64(m%7-3)/3
						if (m+12-wetFrom)%12 < 4 {
							pm[m] = rain
						}
					}
					if id := ClassifyMonths(tm, pm); id < Af || id > EF {
						t.Fatalf("t %v swing %v rain %v from month %d: id %d", tMean, swing, rain, wetFrom, id)
					}
				}
			}
		}
	}
}

func TestLayerReadsTheMonthsWhenItHasThem(t *testing.T) {
	// The half-years say rainforest and ice cap; the months say desert and tundra.
	c := &world.Climate{
		TempA: []float32{28, -18}, TempB: []float32{27, -38}, TempWarm: []float32{28.5, -12}, TempCold: []float32{26.5, -42},
		PrecipA: []float32{1000, 60}, PrecipB: []float32{1400, 80},
	}
	for m := 0; m < 12; m++ {
		c.TempMonth = append(c.TempMonth, []float32{30, float32(m) - 6})
		c.PrecipMonth = append(c.PrecipMonth, []float32{2, 10})
	}
	if got := Layer(c); len(got) != 2 || got[0] != BWh || got[1] != ET {
		t.Fatalf("got %v, want [BWh ET]", got)
	}
}
