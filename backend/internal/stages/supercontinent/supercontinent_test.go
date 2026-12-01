package supercontinent

import (
	"context"
	"crypto/sha256"
	"math"
	"testing"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/rng"
	"planet/internal/world"
)

func run(t *testing.T, p pipeline.Params) *world.Supercontinent {
	t.Helper()
	st := Stage{}
	out, err := st.Run(context.Background(), pipeline.NewInputs(nil), p,
		rng.ForStage(p.MasterSeed(), st.Name(), st.Version()), func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	return out.(*world.Supercontinent)
}

func params() pipeline.Params {
	p := pipeline.Defaults()
	p.TectonicLevel = 5
	return p
}

func TestContinentalFractionIsExact(t *testing.T) {
	for _, land := range []float64{15, 29, 50} {
		p := params()
		p.LandPct = land
		sc := run(t, p)
		g := grid.Get(p.TectonicLevel)
		area, maxCell := 0.0, 0.0
		for i, c := range sc.Crust {
			if c == world.Continental {
				area += float64(g.Area[i])
			}
			maxCell = math.Max(maxCell, float64(g.Area[i]))
		}
		got := area / (4 * math.Pi)
		want := p.ContinentalPct() / 100
		if math.Abs(got-want) > maxCell/(4*math.Pi) {
			t.Fatalf("land %v: continental fraction %v, want %v (one cell = %v)", land, got, want, maxCell/(4*math.Pi))
		}
		if math.Abs(sc.Fraction-got) > 1e-9 {
			t.Fatalf("reported fraction %v != measured %v", sc.Fraction, got)
		}
	}
}

func TestSupercontinentIsOneConnectedLandmass(t *testing.T) {
	p := params()
	sc := run(t, p)
	g := grid.Get(p.TectonicLevel)
	seen := make([]bool, g.N)
	comps := 0
	for s := 0; s < g.N; s++ {
		if seen[s] || sc.Crust[s] != world.Continental {
			continue
		}
		comps++
		stack := []int32{int32(s)}
		seen[s] = true
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, j := range g.Neighbors(int(i)) {
				if !seen[j] && sc.Crust[j] == world.Continental {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
	}
	if comps != 1 {
		t.Fatalf("want one landmass, got %d", comps)
	}
}

func TestInitialCrustValues(t *testing.T) {
	sc := run(t, params())
	maxCraton := float32(0)
	for i := range sc.Crust {
		if sc.Crust[i] == world.Oceanic {
			if sc.Thickness[i] != 7 || sc.Elevation[i] > -2000 || sc.Craton[i] != 0 {
				t.Fatalf("ocean cell %d: thick %v elev %v craton %v", i, sc.Thickness[i], sc.Elevation[i], sc.Craton[i])
			}
			continue
		}
		if sc.Thickness[i] < 33 || sc.Elevation[i] < 100 || sc.Elevation[i] > 1100 {
			t.Fatalf("continental cell %d: thick %v elev %v", i, sc.Thickness[i], sc.Elevation[i])
		}
		if sc.Craton[i] > 0.9 && sc.Thickness[i] < 40 {
			t.Fatalf("craton core must be 40+ km thick, got %v", sc.Thickness[i])
		}
		if sc.Craton[i] > maxCraton {
			maxCraton = sc.Craton[i]
		}
	}
	if maxCraton < 0.9 {
		t.Fatalf("no craton cores found (max mask %v)", maxCraton)
	}
}

func TestSameSeedSameHash(t *testing.T) {
	sum := func(seed string) [32]byte {
		p := params()
		p.Seed = seed
		h := sha256.New()
		run(t, p).HashTo(h)
		var out [32]byte
		copy(out[:], h.Sum(nil))
		return out
	}
	if sum("a") != sum("a") {
		t.Fatal("same seed gave different output")
	}
	if sum("a") == sum("b") {
		t.Fatal("different seeds gave the same output")
	}
}
