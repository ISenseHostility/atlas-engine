package geo

import (
	"math"
	"testing"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestLonLatRoundTrip(t *testing.T) {
	for _, c := range [][2]float64{{0, 0}, {1.2, 0.7}, {-3.0, -1.1}, {2.5, 1.5}} {
		v := FromLonLat(c[0], c[1])
		lon, lat := LonLat(v)
		if !near(lon, c[0], 1e-12) || !near(lat, c[1], 1e-12) {
			t.Fatalf("round trip %v -> %v %v", c, lon, lat)
		}
		if !near(v.Len(), 1, 1e-12) {
			t.Fatalf("not unit: %v", v)
		}
	}
	if n := FromLonLat(0.3, math.Pi/2); !near(n.Z, 1, 1e-12) {
		t.Fatalf("north pole must be +Z, got %v", n)
	}
}

func TestDistIsGeodesicAngle(t *testing.T) {
	a := FromLonLat(0, 0)
	b := FromLonLat(math.Pi/2, 0)
	if d := Dist(a, b); !near(d, math.Pi/2, 1e-12) {
		t.Fatalf("quarter turn = %v", d)
	}
	if d := Dist(a, a.Scale(-1)); !near(d, math.Pi, 1e-12) {
		t.Fatalf("antipode = %v", d)
	}
}

func TestQuatRotatesAboutAxis(t *testing.T) {
	q := AxisAngle(Vec3{0, 0, 1}, math.Pi/2)
	v := q.Rotate(Vec3{1, 0, 0})
	if !near(v.X, 0, 1e-12) || !near(v.Y, 1, 1e-12) || !near(v.Z, 0, 1e-12) {
		t.Fatalf("rotate x by 90° about z = %v", v)
	}
	// Composition: q2·q1 applies q1 first.
	q2 := AxisAngle(Vec3{1, 0, 0}, math.Pi/2)
	w := q2.Mul(q).Rotate(Vec3{1, 0, 0})
	if !near(w.X, 0, 1e-12) || !near(w.Y, 0, 1e-12) || !near(w.Z, 1, 1e-12) {
		t.Fatalf("composition = %v", w)
	}
	// Inverse.
	back := q.Conj().Rotate(v)
	if !near(back.X, 1, 1e-12) || !near(back.Y, 0, 1e-12) {
		t.Fatalf("inverse = %v", back)
	}
}

func TestEastNorthFrame(t *testing.T) {
	p := FromLonLat(0.4, 0.3)
	e, n := East(p), North(p)
	step := FromLonLat(0.4+1e-6, 0.3).Sub(p).Norm()
	if step.Dot(e) < 0.999999 {
		t.Fatalf("east does not point along +lon: %v", e)
	}
	stepN := FromLonLat(0.4, 0.3+1e-6).Sub(p).Norm()
	if stepN.Dot(n) < 0.999999 {
		t.Fatalf("north does not point along +lat: %v", n)
	}
	// Pole fallback must still give a finite orthonormal tangent frame.
	pole := Vec3{0, 0, 1}
	e, n = East(pole), North(pole)
	if !near(e.Len(), 1, 1e-9) || !near(n.Len(), 1, 1e-9) || !near(e.Dot(pole), 0, 1e-9) || !near(e.Dot(n), 0, 1e-9) {
		t.Fatalf("bad pole frame e=%v n=%v", e, n)
	}
}
