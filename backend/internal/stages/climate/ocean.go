package climate

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
)

// How the sea surface departs from the temperature the energy balance gives
// it. Two things move it: currents carry warm water poleward and cold water
// equatorward, and wind that pushes surface water away from a coast or from
// the equator draws cold water up from below.
const (
	dragCoeff    = 1.3e-3
	waterDensity = 1025.0
	ekmanEquator = 2.0e-5 // 1/s: the Coriolis parameter is not allowed to act below this (about 8° latitude)

	// One iteration of the sea-surface model is the time a full-strength
	// current (about 0.4 m/s) takes to cross a cell of the reference grid.
	sstRelax     = 0.022  // share of an anomaly the air takes back per iteration
	sstMix       = 0.10   // share mixed with neighbouring water per iteration
	sstUpwelling = 2600.0 // share of the surface layer renewed per iteration, per m/s of upwelling
	upwellCool   = 0.55   // upwelled water is colder by this share of what the surface has above upwellFloor
	upwellFloor  = 8.0    // °C
	sstLimit     = 10.0   // °C
)

// windStress is the bulk drag of a wind on the sea, N/m².
func windStress(w geo.Vec3) geo.Vec3 { return w.Scale(airDensity * dragCoeff * w.Len()) }

// upwelling returns how fast water rises into the surface layer of each ocean
// cell, m/s (0 where it sinks). The surface layer moves at right angles to
// the wind (Ekman transport); where that carries water apart, or away from a
// coast, deeper water replaces it.
func upwelling(g *grid.Grid, ocean []bool, stress []geo.Vec3) []float32 {
	const metres = geo.EarthRadiusKm * 1000
	transport := make([]geo.Vec3, g.N) // m²/s
	for i, p := range g.Pos {
		if ocean[i] {
			f := coriolis2 * p.Z
			transport[i] = stress[i].Cross(p).Scale(f / (waterDensity * (f*f + ekmanEquator*ekmanEquator)))
		}
	}
	up := make([]float32, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if !ocean[i] {
				continue
			}
			p := g.Pos[i]
			out := 0.0
			for k := g.NbrOff[i]; k < g.NbrOff[i+1]; k++ {
				j := g.Nbr[k]
				if !ocean[j] {
					continue // nothing crosses a coast
				}
				n := geo.Tangent(p, g.Pos[j]).Norm()
				out += float64(g.EdgeLen[k]) * transport[i].Add(transport[j]).Scale(0.5).Dot(n)
			}
			up[i] = float32(math.Max(0, out/(float64(g.Area[i])*metres)))
		}
	})
	return up
}

// sstAnomaly advects the sea surface along the currents, cools it where
// water wells up and lets the air pull it back toward base, until steady.
// The result is the difference from base, in °C; 0 on land.
func (m *model) sstAnomaly(current []geo.Vec3, up, base []float32) []float32 {
	g := m.g
	land := make([]bool, g.N)
	deep := make([]float32, g.N)
	well := make([]float32, g.N)
	for i, o := range m.ocean {
		land[i] = !o
		deep[i] = base[i] - upwellCool*max(0, base[i]-upwellFloor)
		well[i] = m.rate(sstUpwelling * float64(up[i]))
	}
	adv := newAdvector(g, current, g.Spacing) // a full-strength current crosses one cell per iteration
	t := append([]float32(nil), base...)
	next := make([]float32, g.N)
	relax := m.rate(sstRelax)
	mix := m.rate(sstMix)
	for it := m.steady(260); it > 0; it-- {
		adv.apply(next, t, land)
		par.For(g.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if land[i] {
					continue
				}
				sum, n := float32(0), float32(0)
				for _, j := range g.Neighbors(i) {
					if !land[j] {
						sum += t[j]
						n++
					}
				}
				v := next[i]
				if n > 0 {
					v += mix * (sum/n - t[i])
				}
				v += well[i] * (deep[i] - v)
				v += relax * (base[i] - v)
				next[i] = v
			}
		})
		t, next = next, t
	}
	for i := range t {
		if land[i] {
			t[i] = 0
		} else {
			t[i] = max(-sstLimit, min(sstLimit, t[i]-base[i]))
		}
	}
	return t
}

// carryInland spreads the coastal SST anomaly over land along the wind, with
// a falloff over a few hundred km.
func (m *model) carryInland(adv *advector, anom []float32) []float32 {
	g := m.g
	a := append([]float32(nil), anom...)
	next := make([]float32, g.N)
	perRad := geo.EarthRadiusKm / sstFalloffKm
	for it := m.steady(60); it > 0; it-- {
		adv.apply(next, a, nil)
		par.For(g.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if m.ocean[i] {
					next[i] = anom[i]
				} else {
					next[i] *= float32(math.Exp(-float64(adv.disp[i]) * perRad))
				}
			}
		})
		a, next = next, a
	}
	return a
}
