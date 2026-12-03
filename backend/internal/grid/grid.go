// Package grid builds the icosphere (geodesic) grids every stage runs on.
//
// Levels nest: the cells of level L are the first CellCount(L) cells of level
// L+1, and triangle t of level L splits into triangles 4t … 4t+3 of level
// L+1. That makes point location a 20-way test plus a 4-way descent per
// level, and makes up/down-sampling between levels a two-parent average.
package grid

import (
	"math"
	"sync"

	"planet/internal/geo"
	"planet/internal/par"
)

// MaxLevel is the finest level the server will build.
const MaxLevel = 9

type Grid struct {
	Level int
	N     int
	Pos   []geo.Vec3 // unit vector per cell

	// CSR neighbour rings, counter-clockwise seen from outside.
	NbrOff  []int32
	Nbr     []int32   // 5 or 6 per cell
	EdgeLen []float32 // per ring entry: length of the shared Voronoi edge, radians
	Dist    []float32 // per ring entry: distance between the two cell centres, radians

	Area    []float32    // Voronoi cell area, steradians
	Tris    [][3]int32   // this level's triangles, CCW
	Parents [][2]int32   // for cell CellCount(Level-1)+k: the two coarser cells it bisects
	Spacing float64      // mean centre distance, radians
	hier    [][][3]int32 // triangles of levels 0 … Level
}

// CellCount is 10·4^L + 2.
func CellCount(level int) int { return 10*(1<<(2*level)) + 2 }

var (
	mu    sync.Mutex
	cache [MaxLevel + 1]*Grid
)

// Get returns the shared, immutable grid of a level, building it on first use.
func Get(level int) *Grid {
	if level < 0 || level > MaxLevel {
		panic("grid: level out of range")
	}
	mu.Lock()
	defer mu.Unlock()
	for l := 0; l <= level; l++ {
		if cache[l] == nil {
			if l == 0 {
				cache[l] = base()
			} else {
				cache[l] = subdivide(cache[l-1])
			}
		}
	}
	return cache[level]
}

func base() *Grid {
	t := (1 + math.Sqrt(5)) / 2
	raw := []geo.Vec3{
		{X: -1, Y: t}, {X: 1, Y: t}, {X: -1, Y: -t}, {X: 1, Y: -t},
		{Y: -1, Z: t}, {Y: 1, Z: t}, {Y: -1, Z: -t}, {Y: 1, Z: -t},
		{X: t, Z: -1}, {X: t, Z: 1}, {X: -t, Z: -1}, {X: -t, Z: 1},
	}
	g := &Grid{Level: 0, N: 12}
	for _, v := range raw {
		g.Pos = append(g.Pos, v.Norm())
	}
	g.Tris = [][3]int32{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	for i, tr := range g.Tris {
		a, b, c := g.Pos[tr[0]], g.Pos[tr[1]], g.Pos[tr[2]]
		if b.Sub(a).Cross(c.Sub(a)).Dot(a) < 0 {
			g.Tris[i] = [3]int32{tr[0], tr[2], tr[1]}
		}
	}
	g.hier = [][][3]int32{g.Tris}
	g.finish()
	return g
}

func subdivide(c *Grid) *Grid {
	g := &Grid{Level: c.Level + 1, N: CellCount(c.Level + 1)}
	g.Pos = make([]geo.Vec3, c.N, g.N)
	copy(g.Pos, c.Pos)
	g.Parents = make([][2]int32, 0, g.N-c.N)
	g.Tris = make([][3]int32, 0, 4*len(c.Tris))
	mids := make(map[uint64]int32, g.N-c.N)
	mid := func(a, b int32) int32 {
		lo, hi := a, b
		if lo > hi {
			lo, hi = hi, lo
		}
		key := uint64(lo)<<32 | uint64(hi)
		if m, ok := mids[key]; ok {
			return m
		}
		m := int32(len(g.Pos))
		g.Pos = append(g.Pos, g.Pos[lo].Add(g.Pos[hi]).Norm())
		g.Parents = append(g.Parents, [2]int32{lo, hi})
		mids[key] = m
		return m
	}
	for _, t := range c.Tris {
		a, b, cc := t[0], t[1], t[2]
		ab, bc, ca := mid(a, b), mid(b, cc), mid(cc, a)
		g.Tris = append(g.Tris,
			[3]int32{a, ab, ca}, [3]int32{ab, b, bc}, [3]int32{ca, bc, cc}, [3]int32{ab, bc, ca})
	}
	g.hier = append(append([][][3]int32{}, c.hier...), g.Tris)
	g.finish()
	return g
}

// finish derives neighbour rings and Voronoi geometry from Pos and Tris.
func (g *Grid) finish() {
	n := g.N
	deg := make([]int32, n)
	for _, t := range g.Tris {
		deg[t[0]]++
		deg[t[1]]++
		deg[t[2]]++
	}
	g.NbrOff = make([]int32, n+1)
	for i := 0; i < n; i++ {
		g.NbrOff[i+1] = g.NbrOff[i] + deg[i]
	}
	total := int(g.NbrOff[n])
	from := make([]int32, total)
	to := make([]int32, total)
	fill := make([]int32, n)
	add := func(v, a, b int32) {
		k := g.NbrOff[v] + fill[v]
		from[k], to[k] = a, b
		fill[v]++
	}
	for _, t := range g.Tris {
		add(t[0], t[1], t[2])
		add(t[1], t[2], t[0])
		add(t[2], t[0], t[1])
	}
	g.Nbr = make([]int32, total)
	g.EdgeLen = make([]float32, total)
	g.Dist = make([]float32, total)
	g.Area = make([]float32, n)
	par.For(n, func(lo, hi int) {
		var cc [6]geo.Vec3
		for i := lo; i < hi; i++ {
			o, d := int(g.NbrOff[i]), int(g.NbrOff[i+1]-g.NbrOff[i])
			// Start the ring at the smallest neighbour, then follow the
			// triangle fan counter-clockwise.
			cur := from[o]
			for k := 1; k < d; k++ {
				if from[o+k] < cur {
					cur = from[o+k]
				}
			}
			for k := 0; k < d; k++ {
				g.Nbr[o+k] = cur
				for m := 0; m < d; m++ {
					if from[o+m] == cur {
						cur = to[o+m]
						break
					}
				}
			}
			p := g.Pos[i]
			// cc[k] = circumcentre of triangle (i, nbr[k], nbr[k+1]).
			for k := 0; k < d; k++ {
				a := g.Pos[g.Nbr[o+k]]
				b := g.Pos[g.Nbr[o+(k+1)%d]]
				cc[k] = a.Sub(p).Cross(b.Sub(p)).Norm()
			}
			area := 0.0
			for k := 0; k < d; k++ {
				prev := cc[(k+d-1)%d]
				g.EdgeLen[o+k] = float32(geo.Dist(prev, cc[k]))
				g.Dist[o+k] = float32(geo.Dist(p, g.Pos[g.Nbr[o+k]]))
				area += triArea(p, prev, cc[k])
			}
			g.Area[i] = float32(area)
		}
	})
	sum := 0.0
	for _, d := range g.Dist {
		sum += float64(d)
	}
	g.Spacing = sum / float64(total)
}

// triArea is the area of a spherical triangle (its spherical excess).
func triArea(a, b, c geo.Vec3) float64 {
	num := math.Abs(a.Dot(b.Cross(c)))
	den := 1 + a.Dot(b) + b.Dot(c) + c.Dot(a)
	return 2 * math.Atan2(num, den)
}

// Neighbors returns the ring of cell i.
func (g *Grid) Neighbors(i int) []int32 { return g.Nbr[g.NbrOff[i]:g.NbrOff[i+1]] }

// SpacingKm is the mean cell spacing on a planet of the given radius.
func (g *Grid) SpacingKm(radiusKm float64) float64 { return g.Spacing * radiusKm }

// Locate returns the index of the triangle containing p and its barycentric
// weights (non-negative, summing to 1), ordered like Tris[tri].
func (g *Grid) Locate(p geo.Vec3) (int32, [3]float64) {
	pos := g.Pos
	// Base face: the one p is most inside of.
	best, bestMin := 0, math.Inf(-1)
	for f, t := range g.hier[0] {
		a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
		m := min(p.Dot(a.Cross(b)), min(p.Dot(b.Cross(c)), p.Dot(c.Cross(a))))
		if m > bestMin {
			best, bestMin = f, m
		}
	}
	t := best
	for l := 1; l <= g.Level; l++ {
		// Children of t: 0 corner a, 1 corner b, 2 corner c, 3 centre.
		ctr := g.hier[l][4*t+3]
		ab, bc, ca := pos[ctr[0]], pos[ctr[1]], pos[ctr[2]]
		sb := p.Dot(ab.Cross(bc)) // negative: beyond the centre's edge facing b
		sc := p.Dot(bc.Cross(ca))
		sa := p.Dot(ca.Cross(ab))
		child := 3
		m := 0.0
		if sa < m {
			child, m = 0, sa
		}
		if sb < m {
			child, m = 1, sb
		}
		if sc < m {
			child = 2
		}
		t = 4*t + child
	}
	v := g.Tris[t]
	a, b, c := pos[v[0]], pos[v[1]], pos[v[2]]
	w := [3]float64{p.Dot(b.Cross(c)), p.Dot(c.Cross(a)), p.Dot(a.Cross(b))}
	s := 0.0
	for k := range w {
		if w[k] < 0 {
			w[k] = 0
		}
		s += w[k]
	}
	if s <= 0 {
		return int32(t), [3]float64{1, 0, 0}
	}
	w[0], w[1], w[2] = w[0]/s, w[1]/s, w[2]/s
	return int32(t), w
}

// Nearest returns the cell whose centre is closest to p.
func (g *Grid) Nearest(p geo.Vec3) int32 {
	t, _ := g.Locate(p)
	v := g.Tris[t]
	best, bd := v[0], -2.0
	for _, i := range v {
		if d := p.Dot(g.Pos[i]); d > bd {
			best, bd = i, d
		}
	}
	return best
}

// Sample interpolates a field at p.
func (g *Grid) Sample(f []float32, p geo.Vec3) float64 {
	t, w := g.Locate(p)
	v := g.Tris[t]
	return float64(f[v[0]])*w[0] + float64(f[v[1]])*w[1] + float64(f[v[2]])*w[2]
}

// TangentTo is the unit tangent at cell i pointing at ring entry k.
func (g *Grid) TangentTo(i int, k int) geo.Vec3 {
	p := g.Pos[i]
	return geo.Tangent(p, g.Pos[g.Nbr[int(g.NbrOff[i])+k]]).Norm()
}

// Gradient estimates the surface gradient of f at cell i, per radian of arc,
// as a 3D tangent vector.
func (g *Grid) Gradient(f []float32, i int) geo.Vec3 {
	// Least-squares fit of a plane through the ring, in the local east/north
	// frame: exact for linear fields even on the irregular cells.
	o, e := int(g.NbrOff[i]), int(g.NbrOff[i+1])
	p := g.Pos[i]
	ex := geo.East(p)
	ey := p.Cross(ex)
	fi := float64(f[i])
	var sxx, sxy, syy, bx, by float64
	for k := o; k < e; k++ {
		j := g.Nbr[k]
		t := geo.Tangent(p, g.Pos[j]).Norm().Scale(float64(g.Dist[k]))
		x, y := t.Dot(ex), t.Dot(ey)
		df := float64(f[j]) - fi
		sxx += x * x
		sxy += x * y
		syy += y * y
		bx += x * df
		by += y * df
	}
	det := sxx*syy - sxy*sxy
	if det == 0 {
		return geo.Vec3{}
	}
	gx := (bx*syy - by*sxy) / det
	gy := (by*sxx - bx*sxy) / det
	return ex.Scale(gx).Add(ey.Scale(gy))
}

// Prolong interpolates a field from a coarser grid up to a finer one.
func Prolong(from, to *Grid, f []float32) []float32 {
	cur := f
	for l := from.Level + 1; l <= to.Level; l++ {
		g := Get(l)
		nc := CellCount(l - 1)
		next := make([]float32, g.N)
		copy(next, cur[:nc])
		prev := cur
		par.For(g.N-nc, func(lo, hi int) {
			for k := lo; k < hi; k++ {
				pr := g.Parents[k]
				next[nc+k] = 0.5 * (prev[pr[0]] + prev[pr[1]])
			}
		})
		cur = next
	}
	if to.Level <= from.Level {
		return append([]float32(nil), f[:to.N]...)
	}
	return cur
}

// Restrict averages a field from a finer grid down to a coarser one. Each
// step weights a cell ½ and the mean of its fine neighbours ½.
func Restrict(from, to *Grid, f []float32) []float32 {
	cur := f
	for l := from.Level; l > to.Level; l-- {
		g := Get(l)
		nc := CellCount(l - 1)
		next := make([]float32, nc)
		prev := cur
		par.For(nc, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				nb := g.Neighbors(i)
				s := float32(0)
				for _, j := range nb {
					s += prev[j]
				}
				next[i] = 0.5*prev[i] + 0.5*s/float32(len(nb))
			}
		})
		cur = next
	}
	if to.Level >= from.Level {
		return append([]float32(nil), f...)
	}
	return cur
}

// ---- equirectangular pixel lookup -----------------------------------------

// PixelLookup maps every equirectangular pixel to three cells and weights, so
// rendering a layer costs one weighted sum per pixel.
type PixelLookup struct {
	W, H int
	Vert [][3]int32
	Wt   [][3]float32
}

// PixelDir is the unit vector at the centre of pixel (x, y): x runs east from
// lon -π, y runs south from lat +π/2.
func PixelDir(x, y, w, h int) geo.Vec3 {
	lon := -math.Pi + (float64(x)+0.5)/float64(w)*2*math.Pi
	lat := math.Pi/2 - (float64(y)+0.5)/float64(h)*math.Pi
	return geo.FromLonLat(lon, lat)
}

type lookupKey struct{ level, w, h int }

type lookupEntry struct {
	once sync.Once
	lk   *PixelLookup
}

var (
	lookupMu    sync.Mutex
	lookups     = map[lookupKey]*lookupEntry{}
	lookupOrder []lookupKey // least recently used first
)

// maxLookupPixels bounds the cached tables (24 bytes per pixel): room for
// the tectonic and surface lookups of one 4096-wide view, about 430 MB.
const maxLookupPixels = 18 << 20

// PixelLookup returns the (cached) lookup for a texture size. Tables are
// built outside the cache lock, so one slow build never stalls other sizes.
func (g *Grid) PixelLookup(w, h int) *PixelLookup {
	key := lookupKey{g.Level, w, h}
	lookupMu.Lock()
	e, ok := lookups[key]
	if ok {
		for i, k := range lookupOrder {
			if k == key {
				lookupOrder = append(append(lookupOrder[:i:i], lookupOrder[i+1:]...), key)
				break
			}
		}
	} else {
		e = &lookupEntry{}
		lookups[key] = e
		lookupOrder = append(lookupOrder, key)
		total := 0
		for _, k := range lookupOrder {
			total += k.w * k.h
		}
		for total > maxLookupPixels && len(lookupOrder) > 1 {
			old := lookupOrder[0]
			total -= old.w * old.h
			delete(lookups, old)
			lookupOrder = lookupOrder[1:]
		}
	}
	lookupMu.Unlock()
	e.once.Do(func() {
		lk := &PixelLookup{W: w, H: h, Vert: make([][3]int32, w*h), Wt: make([][3]float32, w*h)}
		par.Do(h, func(y int) {
			for x := 0; x < w; x++ {
				t, wt := g.Locate(PixelDir(x, y, w, h))
				lk.Vert[y*w+x] = g.Tris[t]
				lk.Wt[y*w+x] = [3]float32{float32(wt[0]), float32(wt[1]), float32(wt[2])}
			}
		})
		e.lk = lk
	})
	return e.lk
}

// MaxTablePixels is the largest texture that gets a stored lookup table.
// Above it (8192 × 4096 would need 800 MB) rows are located on demand.
const MaxTablePixels = 4096 * 2048

// RowLookup hands out the pixel lookup one row at a time, from a stored
// table when the texture is small enough and computed on the fly otherwise.
type RowLookup struct {
	g     *Grid
	w, h  int
	table *PixelLookup
	pool  sync.Pool
}

type rowBuf struct {
	vert [][3]int32
	wt   [][3]float32
}

// PixelRows returns the row-wise lookup for a texture size.
func (g *Grid) PixelRows(w, h int) *RowLookup {
	r := &RowLookup{g: g, w: w, h: h}
	if w*h <= MaxTablePixels {
		r.table = g.PixelLookup(w, h)
	}
	return r
}

// Row returns the cells and weights for every pixel of row y. Call done when
// finished with the slices; they are reused for other rows.
func (r *RowLookup) Row(y int) (vert [][3]int32, wt [][3]float32, done func()) {
	if r.table != nil {
		return r.table.Vert[y*r.w : (y+1)*r.w], r.table.Wt[y*r.w : (y+1)*r.w], func() {}
	}
	buf, _ := r.pool.Get().(*rowBuf)
	if buf == nil {
		buf = &rowBuf{vert: make([][3]int32, r.w), wt: make([][3]float32, r.w)}
	}
	for x := 0; x < r.w; x++ {
		t, w := r.g.Locate(PixelDir(x, y, r.w, r.h))
		buf.vert[x] = r.g.Tris[t]
		buf.wt[x] = [3]float32{float32(w[0]), float32(w[1]), float32(w[2])}
	}
	return buf.vert, buf.wt, func() { r.pool.Put(buf) }
}

// ---- spatial hash ----------------------------------------------------------

// SpatialHash buckets points of the unit sphere into a uniform 3D grid over
// [-1,1]^3 for radius queries. Items inside a bucket keep index order, so
// queries are deterministic.
type SpatialHash struct {
	n     int
	scale float64
	start []int32
	items []int32
	cells []int32
}

// NewSpatialHash sizes buckets so a query of the given radius (a chord
// length) only needs the 27 buckets around the query point.
func NewSpatialHash(radius float64) *SpatialHash {
	n := int(2 / radius)
	if n < 1 {
		n = 1
	}
	if n > 400 {
		n = 400
	}
	return &SpatialHash{n: n, scale: float64(n) / 2, start: make([]int32, n*n*n+1)}
}

func (h *SpatialHash) coord(v float64) int {
	c := int((v + 1) * h.scale)
	if c < 0 {
		return 0
	}
	if c >= h.n {
		return h.n - 1
	}
	return c
}

func (h *SpatialHash) bucket(p geo.Vec3) int32 {
	return int32((h.coord(p.X)*h.n+h.coord(p.Y))*h.n + h.coord(p.Z))
}

// Build indexes the points (a counting sort; O(points + buckets)).
func (h *SpatialHash) Build(pos []geo.Vec3) {
	clear(h.start)
	if cap(h.cells) < len(pos) {
		h.cells = make([]int32, len(pos))
		h.items = make([]int32, len(pos))
	}
	h.cells = h.cells[:len(pos)]
	h.items = h.items[:len(pos)]
	par.For(len(pos), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			h.cells[i] = h.bucket(pos[i])
		}
	})
	for _, c := range h.cells {
		h.start[c+1]++
	}
	for i := 1; i < len(h.start); i++ {
		h.start[i] += h.start[i-1]
	}
	// Fill back to front so each bucket ends up in ascending index order.
	for i := len(pos) - 1; i >= 0; i-- {
		c := h.cells[i]
		h.start[c+1]--
		h.items[h.start[c+1]] = int32(i)
	}
	// start[c+1] now holds the start of bucket c; shift back into place.
	copy(h.start, h.start[1:])
	h.start[len(h.start)-1] = int32(len(pos))
	// After the shift start[c] is the start of bucket c and start[c+1] its end.
}

// Items is the bucket-sorted index list that Ranges points into.
func (h *SpatialHash) Items() []int32 { return h.items }

// Ranges fills buf with the [start, end) ranges of Items for the buckets
// around p and returns how many there are. It is the allocation-free form of
// Query for hot loops.
func (h *SpatialHash) Ranges(p geo.Vec3, buf *[27][2]int32) int {
	cx, cy, cz := h.coord(p.X), h.coord(p.Y), h.coord(p.Z)
	n := 0
	for x := cx - 1; x <= cx+1; x++ {
		if x < 0 || x >= h.n {
			continue
		}
		for y := cy - 1; y <= cy+1; y++ {
			if y < 0 || y >= h.n {
				continue
			}
			for z := cz - 1; z <= cz+1; z++ {
				if z < 0 || z >= h.n {
					continue
				}
				b := (x*h.n+y)*h.n + z
				if s, e := h.start[b], h.start[b+1]; e > s {
					buf[n] = [2]int32{s, e}
					n++
				}
			}
		}
	}
	return n
}

// Query calls fn for every indexed point in the 27 buckets around p. The
// caller filters by exact distance.
func (h *SpatialHash) Query(p geo.Vec3, fn func(i int32)) {
	cx, cy, cz := h.coord(p.X), h.coord(p.Y), h.coord(p.Z)
	for x := cx - 1; x <= cx+1; x++ {
		if x < 0 || x >= h.n {
			continue
		}
		for y := cy - 1; y <= cy+1; y++ {
			if y < 0 || y >= h.n {
				continue
			}
			for z := cz - 1; z <= cz+1; z++ {
				if z < 0 || z >= h.n {
					continue
				}
				b := (x*h.n+y)*h.n + z
				for _, i := range h.items[h.start[b]:h.start[b+1]] {
					fn(i)
				}
			}
		}
	}
}
