package grid

import (
	"math"
	"math/rand/v2"
	"testing"

	"planet/internal/geo"
)

func TestCellCounts(t *testing.T) {
	for level, want := range map[int]int{0: 12, 1: 42, 4: 2562, 6: 40962} {
		if CellCount(level) != want {
			t.Fatalf("CellCount(%d) = %d", level, CellCount(level))
		}
		if g := Get(level); g.N != want || len(g.Pos) != want || len(g.Tris) != 20*pow4(level) {
			t.Fatalf("level %d: N=%d tris=%d", level, g.N, len(g.Tris))
		}
	}
}

func pow4(l int) int { return 1 << (2 * l) }

func TestNeighboursAreFiveOrSixAndSymmetric(t *testing.T) {
	g := Get(4)
	pent := 0
	for i := 0; i < g.N; i++ {
		nb := g.Neighbors(i)
		if len(nb) == 5 {
			pent++
		} else if len(nb) != 6 {
			t.Fatalf("cell %d has %d neighbours", i, len(nb))
		}
		for _, j := range nb {
			found := false
			for _, k := range g.Neighbors(int(j)) {
				if int(k) == i {
					found = true
				}
			}
			if !found {
				t.Fatalf("%d -> %d not symmetric", i, j)
			}
		}
		// Ring must be counter-clockwise seen from outside.
		for k := range nb {
			a, b := g.Pos[nb[k]], g.Pos[nb[(k+1)%len(nb)]]
			if a.Cross(b).Dot(g.Pos[i]) <= 0 {
				t.Fatalf("ring of %d not CCW at %d", i, k)
			}
		}
	}
	if pent != 12 {
		t.Fatalf("want 12 pentagons, got %d", pent)
	}
}

func TestAreasSumToSphere(t *testing.T) {
	g := Get(5)
	sum := 0.0
	for _, a := range g.Area {
		if a <= 0 {
			t.Fatal("non-positive area")
		}
		sum += float64(a)
	}
	if math.Abs(sum-4*math.Pi) > 1e-3 {
		t.Fatalf("area sum = %v, want 4π", sum)
	}
}

func TestLevelsNest(t *testing.T) {
	c, f := Get(3), Get(4)
	for i := 0; i < c.N; i++ {
		if c.Pos[i] != f.Pos[i] {
			t.Fatalf("cell %d moved between levels", i)
		}
	}
	for k, pr := range f.Parents {
		mid := c.Pos[pr[0]].Add(c.Pos[pr[1]]).Norm()
		if geo.Dist(mid, f.Pos[c.N+k]) > 1e-12 {
			t.Fatalf("vertex %d is not the midpoint of its parents", c.N+k)
		}
	}
}

func TestLocateFindsEnclosingTriangle(t *testing.T) {
	g := Get(5)
	r := rand.New(rand.NewPCG(1, 2))
	for n := 0; n < 20000; n++ {
		p := geo.Vec3{X: r.NormFloat64(), Y: r.NormFloat64(), Z: r.NormFloat64()}.Norm()
		tri, w := g.Locate(p)
		v := g.Tris[tri]
		sum := w[0] + w[1] + w[2]
		if math.Abs(sum-1) > 1e-9 || w[0] < 0 || w[1] < 0 || w[2] < 0 {
			t.Fatalf("bad weights %v", w)
		}
		q := g.Pos[v[0]].Scale(w[0]).Add(g.Pos[v[1]].Scale(w[1])).Add(g.Pos[v[2]].Scale(w[2])).Norm()
		if geo.Dist(p, q) > 1e-6 {
			t.Fatalf("point %v not reproduced by its triangle (off by %v)", p, geo.Dist(p, q))
		}
	}
	// A cell centre must be located at that cell.
	for i := 0; i < g.N; i += 97 {
		if got := g.Nearest(g.Pos[i]); int(got) != i {
			t.Fatalf("Nearest(pos[%d]) = %d", i, got)
		}
	}
}

func TestProlongAndRestrict(t *testing.T) {
	c, f := Get(4), Get(6)
	fc := make([]float32, c.N)
	for i := range fc {
		fc[i] = float32(c.Pos[i].Z)
	}
	ff := Prolong(c, f, fc)
	if len(ff) != f.N {
		t.Fatalf("len %d", len(ff))
	}
	for i := range ff {
		if math.Abs(float64(ff[i])-f.Pos[i].Z) > 3e-3 {
			t.Fatalf("prolong error at %d: %v vs %v", i, ff[i], f.Pos[i].Z)
		}
	}
	back := Restrict(f, c, ff)
	for i := range back {
		if math.Abs(float64(back[i]-fc[i])) > 3e-3 {
			t.Fatalf("restrict error at %d", i)
		}
	}
}

func TestGradientOfLinearField(t *testing.T) {
	g := Get(5)
	f := make([]float32, g.N)
	for i := range f {
		f[i] = float32(g.Pos[i].Z) // gradient is the tangent part of +Z
	}
	for i := 0; i < g.N; i += 53 {
		want := geo.Tangent(g.Pos[i], geo.Vec3{Z: 1})
		got := g.Gradient(f, i)
		if got.Sub(want).Len() > 0.03 {
			t.Fatalf("gradient at %d = %v, want %v", i, got, want)
		}
	}
}

func TestPixelLookupMatchesLocate(t *testing.T) {
	g := Get(4)
	lk := g.PixelLookup(64, 32)
	if len(lk.Vert) != 64*32 {
		t.Fatalf("len %d", len(lk.Vert))
	}
	// Pixel (0,0) is the north-west corner: lon ≈ -π, lat ≈ +π/2.
	p := PixelDir(0, 0, 64, 32)
	lon, lat := geo.LonLat(p)
	if lon > -3.0 || lat < 1.4 {
		t.Fatalf("pixel (0,0) at lon=%v lat=%v", lon, lat)
	}
	f := make([]float32, g.N)
	for i := range f {
		f[i] = float32(g.Pos[i].X)
	}
	for px := 0; px < 64*32; px += 7 {
		d := PixelDir(px%64, px/64, 64, 32)
		v, w := lk.Vert[px], lk.Wt[px]
		got := float64(f[v[0]]*w[0] + f[v[1]]*w[1] + f[v[2]]*w[2])
		if math.Abs(got-d.X) > 0.01 {
			t.Fatalf("pixel %d: %v vs %v", px, got, d.X)
		}
	}
}

func TestSpatialHashFindsAllPointsInRadius(t *testing.T) {
	g := Get(4)
	const r = 0.12
	h := NewSpatialHash(r)
	h.Build(g.Pos)
	rr := rand.New(rand.NewPCG(3, 4))
	for n := 0; n < 300; n++ {
		p := geo.Vec3{X: rr.NormFloat64(), Y: rr.NormFloat64(), Z: rr.NormFloat64()}.Norm()
		want := 0
		for _, q := range g.Pos {
			if q.Sub(p).Len() <= r {
				want++
			}
		}
		got := 0
		last := int32(-1)
		h.Query(p, func(i int32) {
			if g.Pos[i].Sub(p).Len() <= r {
				got++
			}
			_ = last
		})
		if got != want {
			t.Fatalf("query found %d of %d", got, want)
		}
	}
}

// Very large textures are located row by row instead of from a stored table
// (a table for 8192 × 4096 would be 800 MB). Both ways must agree exactly.
func TestPixelRowsMatchTheTable(t *testing.T) {
	g := Get(4)
	lk := g.PixelLookup(64, 32)
	small := g.PixelRows(64, 32)
	for y := 0; y < 32; y++ {
		vert, wt, done := small.Row(y)
		for x := 0; x < 64; x++ {
			if vert[x] != lk.Vert[y*64+x] || wt[x] != lk.Wt[y*64+x] {
				t.Fatalf("table-backed row %d differs at x=%d", y, x)
			}
		}
		done()
	}
	// Above the table limit rows are computed on demand.
	w, h := 8192, 4096
	if w*h <= MaxTablePixels {
		t.Fatal("8192 × 4096 should be over the table limit")
	}
	big := g.PixelRows(w, h)
	for _, y := range []int{0, 1234, 4095} {
		vert, wt, done := big.Row(y)
		if len(vert) != w || len(wt) != w {
			t.Fatalf("row has %d entries", len(vert))
		}
		for _, x := range []int{0, 17, 4096, 8191} {
			tri, want := g.Locate(PixelDir(x, y, w, h))
			if vert[x] != g.Tris[tri] {
				t.Fatalf("pixel (%d,%d) located in the wrong triangle", x, y)
			}
			for k := 0; k < 3; k++ {
				if wt[x][k] != float32(want[k]) {
					t.Fatalf("pixel (%d,%d) weight %d = %v, want %v", x, y, k, wt[x][k], want[k])
				}
			}
		}
		done()
	}
}
