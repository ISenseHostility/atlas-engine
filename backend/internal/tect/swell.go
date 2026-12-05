package tect

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

// A wide continent is a blanket: the mantle under it cannot shed its heat
// through thick, still crust the way it does through sea floor that is
// forever made and sunk again. Over a hundred Myr the mantle under a
// supercontinent warms and swells, the continent rides up on the swell, and
// its outer parts slide off it, outward. That is what tears a supercontinent
// open even where no trench pulls on it, and why its pieces then scatter.
// The heat belongs to the mantle, not the plate: it stays where the
// continent was, fading slowly, long after the pieces have gone.
const (
	swellLevel = 3      // the swell is kept on a coarse grid: it is a broad thing
	swellKm    = 2000.0 // the breadth of mantle one stretch of continent blankets
	swellLow   = 0.5    // the share of continent over a spot at which its mantle starts to warm…
	swellHigh  = 0.9    // …and at which it is as warm as it gets
	swellMyr   = 100.0  // the mantle takes this long to warm under a continent, or cool once it has gone
	swellShare = 0.35   // how fast crust slides off the steepest swell, as a share of the fastest slab's speed
)

type swellWeight struct {
	j int32
	w float64
}

// Swell is the heat of the mantle under the continents.
type Swell struct {
	coarse *grid.Grid
	of     []int32 // the coarse cell every grid cell lies in
	kern   [][]swellWeight
	sigma  float64    // swellKm as an angle
	Heat   []float64  // 0..1, per coarse cell
	slope  []geo.Vec3 // of Heat, per radian
	set    bool
}

// NewSwell makes a cold mantle under grid g.
func NewSwell(g *grid.Grid, radiusKm float64) *Swell {
	level := swellLevel
	if g.Level < level {
		level = g.Level
	}
	cg := grid.Get(level)
	s := &Swell{coarse: cg, of: make([]int32, g.N), sigma: swellKm / radiusKm,
		Heat: make([]float64, cg.N), slope: make([]geo.Vec3, cg.N), kern: make([][]swellWeight, cg.N)}
	for c := 0; c < g.N; c++ {
		s.of[c] = cg.Nearest(g.Pos[c])
	}
	reach := math.Cos(math.Min(math.Pi, 2.5*s.sigma))
	for i := 0; i < cg.N; i++ {
		for j := 0; j < cg.N; j++ {
			d := cg.Pos[i].Dot(cg.Pos[j])
			if d < reach {
				continue
			}
			a := math.Acos(math.Min(1, d)) / s.sigma
			s.kern[i] = append(s.kern[i], swellWeight{int32(j), math.Exp(-0.5 * a * a)})
		}
	}
	return s
}

// Update warms the mantle under the continents and cools it elsewhere over
// dt Myr; the first call sets it to what a continent that has long stood
// where it stands would have under it. crust and area are per grid cell.
func (s *Swell) Update(crust []uint8, area []float32, dt float64) {
	cg := s.coarse
	land := make([]float64, cg.N)
	all := make([]float64, cg.N)
	for c, i := range s.of {
		a := float64(area[c])
		all[i] += a
		if crust[c] == world.Continental {
			land[i] += a
		}
	}
	f := 1.0
	if s.set {
		f = 1 - math.Exp(-dt/swellMyr)
	}
	s.set = true
	for i := range s.Heat {
		var l, a float64
		for _, k := range s.kern[i] {
			l += k.w * land[k.j]
			a += k.w * all[k.j]
		}
		t := 0.0
		if a > 0 {
			t = (l/a - swellLow) / (swellHigh - swellLow)
		}
		t = math.Max(0, math.Min(1, t))
		t = t * t * (3 - 2*t)
		s.Heat[i] += (t - s.Heat[i]) * f
	}
	for i := range s.slope {
		p := cg.Pos[i]
		var gr geo.Vec3
		nb := cg.Neighbors(i)
		for _, j := range nb {
			t := geo.Tangent(p, cg.Pos[j])
			d := geo.Dist(p, cg.Pos[j])
			if l := t.Len(); l > 0 && d > 0 {
				gr = gr.Add(t.Scale((s.Heat[j] - s.Heat[i]) / (d * l)))
			}
		}
		s.slope[i] = gr.Scale(2 / float64(len(nb)))
	}
}

// slide is the velocity, rad/Myr, at which continental crust at grid cell c
// would slide off the swell were nothing else acting on it; vMax is the
// fastest slab's speed.
func (s *Swell) slide(c int, vMax float64) geo.Vec3 {
	return s.slope[s.of[c]].Scale(-s.sigma * swellShare * vMax)
}
