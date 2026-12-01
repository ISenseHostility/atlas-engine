package noise

import (
	"math"
	"testing"

	"planet/internal/geo"
)

func TestEvalRangeAndSpread(t *testing.T) {
	n := New(12345)
	minV, maxV, sum := 1.0, -1.0, 0.0
	const N = 200000
	for i := 0; i < N; i++ {
		f := float64(i)
		v := n.Eval(f*0.137, f*0.0731+3, f*0.0419-7)
		if math.IsNaN(v) || v < -1.0001 || v > 1.0001 {
			t.Fatalf("out of range: %v", v)
		}
		minV, maxV = math.Min(minV, v), math.Max(maxV, v)
		sum += v
	}
	if maxV < 0.6 || minV > -0.6 {
		t.Fatalf("degenerate range [%v, %v]", minV, maxV)
	}
	if math.Abs(sum/N) > 0.05 {
		t.Fatalf("mean not near zero: %v", sum/N)
	}
}

func TestEvalIsContinuous(t *testing.T) {
	n := New(7)
	for i := 0; i < 20000; i++ {
		f := float64(i) * 0.0173
		a := n.Eval(f, f*1.7-2, 0.3*f+1)
		b := n.Eval(f+1e-5, f*1.7-2, 0.3*f+1)
		if math.Abs(a-b) > 1e-3 {
			t.Fatalf("jump of %v at %v", a-b, f)
		}
	}
}

func TestSeedsAreDeterministicAndDistinct(t *testing.T) {
	a, b, c := New(1), New(1), New(2)
	same, diff := true, false
	for i := 0; i < 100; i++ {
		f := float64(i) * 0.31
		if a.Eval(f, 1, 2) != b.Eval(f, 1, 2) {
			same = false
		}
		if a.Eval(f, 1, 2) != c.Eval(f, 1, 2) {
			diff = true
		}
	}
	if !same || !diff {
		t.Fatalf("same=%v diff=%v", same, diff)
	}
}

func TestFBMStaysNormalised(t *testing.T) {
	n := New(99)
	for i := 0; i < 5000; i++ {
		p := geo.FromLonLat(float64(i)*0.01, math.Sin(float64(i))*1.5)
		v := n.FBM(p, 2, 6, 2, 0.5)
		if v < -1 || v > 1 {
			t.Fatalf("fbm out of range: %v", v)
		}
		w := n.Warp(p, 2, 0.1)
		if math.Abs(w.Len()-1) > 1e-9 {
			t.Fatalf("warp must stay on the unit sphere: %v", w.Len())
		}
	}
}
