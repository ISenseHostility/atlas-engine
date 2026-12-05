// Package tect is the force model behind plate motion. A plate is a rigid
// cap turning about an Euler pole; its turning rate is the one at which the
// forces on its edges balance the drag of the mantle under it:
//
//   - slab pull: sea floor sinking at a trench drags its plate after it, the
//     harder the older (colder, heavier) the floor is;
//   - trench suction: the plate above a trench is drawn toward it, as the
//     slab under its edge rolls back;
//   - ridge push: young, high-standing floor at a spreading ridge slides
//     off it, pushing the plate away from the ridge;
//   - collision: two continents pressed together hold each other back;
//   - the swell: a wide continent warms the mantle under it, and slides off
//     the swell that makes (see swell.go);
//   - mantle drag: resists it all, in proportion to the plate's area and
//     several times more under continents, whose keels reach deep.
//
// Slab pull and trench suction are dashpots rather than fixed forces: a slab
// sinks through the mantle at a speed its weight sets, and pulls its plate
// toward that speed. A plate with a long trench therefore moves at about the
// slab's speed whatever its size, as Earth's do, and a plate without one
// creeps.
package tect

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

// Weights. Drag under one km² of ocean floor is the unit; a length weight in
// km says how many km² of that drag one km of plate edge is worth.
const (
	DragOcean = 1.0
	DragCont  = 2.0 // a continent's keel drags this much harder per km²

	slabKm    = 25000.0 // slab pull, per km of trench
	suckKm    = 25000.0 // trench suction on the overriding plate
	suckShare = 0.5     // the speed suction draws toward, as a share of the slab's
	ridgeKm   = 6000.0  // ridge push, per km of ridge, against the fastest slab's speed
	collideKm = 60000.0 // two continents in collision, per km of front

	slabFullAge = 100.0 // Myr: floor this old sinks at the full speed
	ridgeAge    = 80.0  // Myr: floor this old no longer stands above the plain

	frontLen = 0.7 // km of trench one front cell stands for, in grid spacings
)

const (
	SeedMyr     = 12.0  // a new trench pulls this long before floor has to be going down it
	MinTrenchKm = 600.0 // old floor along a plate boundary this long starts a trench
)

// Field is the state the forces are read from, one value per grid cell.
type Field struct {
	G        *grid.Grid
	RadiusKm float64
	// The speed a slab of new floor sinks at and that of old floor, rad/Myr.
	VMin, VMax float64

	Plate []uint16
	Crust []uint8
	Age   []float32 // Myr, ocean floor

	// Trenches: cells where FrontSub sinks under FrontOver while FrontTTL > 0.
	FrontTTL  []float32
	FrontAge  []float32 // age of the floor going down
	FrontSub  []uint16
	FrontOver []uint16

	// Collisions: cells where continents of CollA and CollB press together.
	CollTTL []float32
	CollA   []uint16
	CollB   []uint16

	// Swell is the heat of the mantle under the continents, or nil for none.
	Swell *Swell
}

// NewField allocates a field for grid g.
func NewField(g *grid.Grid, radiusKm, vMinCmYr, vMaxCmYr float64) *Field {
	n := g.N
	return &Field{G: g, RadiusKm: radiusKm,
		VMin: world.RadPerMyr(vMinCmYr, radiusKm), VMax: world.RadPerMyr(math.Max(vMinCmYr, vMaxCmYr), radiusKm),
		Plate: make([]uint16, n), Crust: make([]uint8, n), Age: make([]float32, n),
		FrontTTL: make([]float32, n), FrontAge: make([]float32, n), FrontSub: make([]uint16, n), FrontOver: make([]uint16, n),
		CollTTL: make([]float32, n), CollA: make([]uint16, n), CollB: make([]uint16, n)}
}

// SlabSpeed is the speed a slab of the given age sinks at, rad/Myr.
func (f *Field) SlabSpeed(ageMyr float64) float64 {
	t := math.Sqrt(math.Max(0, ageMyr) / slabFullAge)
	if t > 1 {
		t = 1
	}
	return f.VMin + (f.VMax-f.VMin)*t
}

// SuctionSpeed is the speed a trench with a slab of that age retreats at.
func (f *Field) SuctionSpeed(ageMyr float64) float64 { return suckShare * f.SlabSpeed(ageMyr) }

// Sum collects what acts on one rigid body: the drive as a torque T, and
// everything that grows with its turning rate as a symmetric tensor D, so
// that it settles at D⁻¹·T.
type Sum struct {
	xx, yy, zz, xy, xz, yz float64
	T                      geo.Vec3
}

// Add adds another body's sums, as when two bodies are joined.
func (s *Sum) Add(o Sum) {
	s.xx, s.yy, s.zz = s.xx+o.xx, s.yy+o.yy, s.zz+o.zz
	s.xy, s.xz, s.yz = s.xy+o.xy, s.xz+o.xz, s.yz+o.yz
	s.T = s.T.Add(o.T)
}

// drag adds k·(I − p·pᵀ): resistance to any motion of the point p.
func (s *Sum) drag(k float64, p geo.Vec3) {
	s.xx += k * (1 - p.X*p.X)
	s.yy += k * (1 - p.Y*p.Y)
	s.zz += k * (1 - p.Z*p.Z)
	s.xy -= k * p.X * p.Y
	s.xz -= k * p.X * p.Z
	s.yz -= k * p.Y * p.Z
}

// dash adds k·m·mᵀ: resistance to motion along one direction at one point,
// m being position × direction.
func (s *Sum) dash(k float64, m geo.Vec3) {
	s.xx += k * m.X * m.X
	s.yy += k * m.Y * m.Y
	s.zz += k * m.Z * m.Z
	s.xy += k * m.X * m.Y
	s.xz += k * m.X * m.Z
	s.yz += k * m.Y * m.Z
}

// Solve gives the turning rate the body settles at, rad/Myr. A body nothing
// acts on stands still.
func (s Sum) Solve() geo.Vec3 {
	tr := s.xx + s.yy + s.zz
	if !(tr > 0) {
		return geo.Vec3{}
	}
	// A sliver of extra drag keeps a body that is nearly a point solvable.
	e := 1e-6 * tr
	a, b, c := s.xx+e, s.yy+e, s.zz+e
	d, f, g := s.xy, s.xz, s.yz
	c00, c01, c02 := b*c-g*g, f*g-d*c, d*g-f*b
	det := a*c00 + d*c01 + f*c02
	if !(math.Abs(det) > 0) {
		return geo.Vec3{}
	}
	c11, c12, c22 := a*c-f*f, d*f-a*g, a*b-d*d
	t := s.T
	return geo.Vec3{
		X: (c00*t.X + c01*t.Y + c02*t.Z) / det,
		Y: (c01*t.X + c11*t.Y + c12*t.Z) / det,
		Z: (c02*t.X + c12*t.Y + c22*t.Z) / det,
	}
}

// Normal is the unit tangent at cell c pointing from the cells of plate
// `from` to those of plate `to`, read off the two rings around c; ok is
// false when c is not near their boundary.
func (f *Field) Normal(c int32, from, to uint16) (n geo.Vec3, ok bool) {
	g := f.G
	p := g.Pos[c]
	add := func(j int32, w float64) {
		switch f.Plate[j] {
		case to:
			n = n.Add(geo.Tangent(p, g.Pos[j]).Norm().Scale(w))
		case from:
			n = n.Sub(geo.Tangent(p, g.Pos[j]).Norm().Scale(w))
		}
	}
	for _, j := range g.Neighbors(int(c)) {
		add(j, 1)
		for _, k := range g.Neighbors(int(j)) {
			if k != c {
				add(k, 0.25)
			}
		}
	}
	if n.Len() < 0.5 {
		return geo.Vec3{}, false
	}
	return n.Norm(), true
}

// Sums adds up the forces on n bodies. group names the body a force on
// `plate` near `cell` acts on, or -1 for none: with the plates themselves as
// the bodies this gives every plate's balance, and with a plate cut into
// pieces it tells what each piece would do on its own. omega holds every
// plate's present turning rate, which a collision reads.
func (f *Field) Sums(n int, omega []geo.Vec3, group func(cell int32, plate uint16) int) []Sum {
	g := f.G
	out := make([]Sum, n)
	r2 := f.RadiusKm * f.RadiusKm
	spacingKm := g.Spacing * f.RadiusKm
	for c := 0; c < g.N; c++ {
		p := g.Pos[c]
		pl := f.Plate[c]
		c32 := int32(c)
		if b := group(c32, pl); b >= 0 {
			// Mantle drag under the cell.
			k := DragOcean
			if f.Crust[c] == world.Continental {
				k = DragCont
			}
			out[b].drag(k*float64(g.Area[c])*r2, p)
			if f.Swell != nil && f.Crust[c] == world.Continental {
				out[b].T = out[b].T.Add(p.Cross(f.Swell.slide(c, f.VMax)).Scale(k * float64(g.Area[c]) * r2))
			}

			// Ridge push: young floor on the plate's edge slides away from
			// the plate beyond it.
			if f.Crust[c] == world.Oceanic && float64(f.Age[c]) < ridgeAge {
				high := 1 - math.Sqrt(float64(f.Age[c])/ridgeAge)
				o := int(g.NbrOff[c])
				for k, j := range g.Neighbors(c) {
					if f.Plate[j] == pl {
						continue
					}
					away := geo.Tangent(p, g.Pos[j]).Norm().Scale(-1)
					w := ridgeKm * float64(g.EdgeLen[o+k]) * f.RadiusKm * high * f.VMax
					out[b].T = out[b].T.Add(p.Cross(away).Scale(w))
				}
			}
		}

		if f.FrontTTL[c] > 0 {
			sub, over := f.FrontSub[c], f.FrontOver[c]
			if nrm, ok := f.Normal(c32, sub, over); ok && sub != over {
				m := p.Cross(nrm)
				age := float64(f.FrontAge[c])
				l := frontLen * spacingKm
				if b := group(c32, sub); b >= 0 {
					out[b].dash(slabKm*l, m)
					out[b].T = out[b].T.Add(m.Scale(slabKm * l * f.SlabSpeed(age)))
				}
				if b := group(c32, over); b >= 0 {
					out[b].dash(suckKm*l, m)
					out[b].T = out[b].T.Sub(m.Scale(suckKm * l * f.SuctionSpeed(age)))
				}
			}
		}

		if f.CollTTL[c] > 0 {
			a, b := f.CollA[c], f.CollB[c]
			if a != b && int(a) < len(omega) && int(b) < len(omega) {
				k := collideKm * frontLen * spacingKm
				hold := func(self, other uint16) {
					i := group(c32, self)
					if i < 0 {
						return
					}
					out[i].drag(k, p)
					w := omega[other]
					out[i].T = out[i].T.Add(w.Sub(p.Scale(w.Dot(p))).Scale(k))
				}
				hold(a, b)
				hold(b, a)
			}
		}
	}
	return out
}

// Balance is the turning rate every plate settles at under the forces now
// acting, rad/Myr; plates beyond n or without cells stand still.
func (f *Field) Balance(n int, omega []geo.Vec3) []geo.Vec3 {
	sums := f.Sums(n, omega, func(_ int32, plate uint16) int {
		if int(plate) >= n {
			return -1
		}
		return int(plate)
	})
	out := make([]geo.Vec3, n)
	for i := range sums {
		out[i] = Cap(sums[i].Solve(), f.VMax)
	}
	return out
}

// Cap shortens a turning rate to at most max.
func Cap(w geo.Vec3, max float64) geo.Vec3 {
	if l := w.Len(); l > max && l > 0 {
		return w.Scale(max / l)
	}
	return w
}

// Trench is a stretch of plate boundary where old floor of plate Sub starts
// to sink under plate Over.
type Trench struct {
	Sub, Over uint16
	Cells     []int32 // cells of Sub along the boundary
	Ocean     bool    // Over has ocean floor along it too: the pair needs a polarity
}

// OldEdges finds the plate boundaries where sea floor older than sinkAge
// lies against another plate and no trench runs yet: there the floor starts
// down, wherever it does so along at least minKm of boundary. Between two
// ocean plates the older floor sinks; loser names the plate that already
// sinks at an existing trench between a pair, which keeps its polarity.
func (f *Field) OldEdges(sinkAge float32, minKm float64, alive func(uint16) bool,
	loser func(a, b uint16) (uint16, bool)) []Trench {
	g := f.G
	var out []Trench
	index := map[uint32]int{} // sub<<16 | over
	for c := 0; c < g.N; c++ {
		if f.Crust[c] != world.Oceanic || f.Age[c] < sinkAge || f.FrontTTL[c] > 0 {
			continue
		}
		sub := f.Plate[c]
		for _, j := range g.Neighbors(c) {
			over := f.Plate[j]
			if over == sub || !alive(over) || f.FrontTTL[j] > 0 {
				continue
			}
			ocean := f.Crust[j] == world.Oceanic
			if ocean {
				if l, ok := loser(sub, over); ok {
					if l != sub {
						continue
					}
				} else if f.Age[c] < f.Age[j] || (f.Age[c] == f.Age[j] && c > int(j)) {
					continue
				}
			}
			key := uint32(sub)<<16 | uint32(over)
			k, ok := index[key]
			if !ok {
				k = len(out)
				index[key] = k
				out = append(out, Trench{Sub: sub, Over: over})
			}
			out[k].Cells = append(out[k].Cells, int32(c))
			out[k].Ocean = out[k].Ocean || ocean
			break
		}
	}
	spacingKm := g.Spacing * f.RadiusKm
	kept := out[:0]
	taken := map[uint32]bool{} // ocean pairs given a polarity in this call
	for _, t := range out {
		if float64(len(t.Cells))*spacingKm < minKm {
			continue
		}
		if t.Ocean {
			a, b := t.Sub, t.Over
			if a > b {
				a, b = b, a
			}
			key := uint32(a)<<16 | uint32(b)
			if taken[key] {
				continue // the other plate of this pair started down first
			}
			taken[key] = true
		}
		kept = append(kept, t)
	}
	return kept
}

// Seed opens a trench at cell c that pulls for ttl Myr: sub sinks under over.
func (f *Field) Seed(c int32, sub, over uint16, ttl float32) {
	f.FrontTTL[c] = ttl
	f.FrontSub[c], f.FrontOver[c] = sub, over
	f.FrontAge[c] = f.Age[c]
}
