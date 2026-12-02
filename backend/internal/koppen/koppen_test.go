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
