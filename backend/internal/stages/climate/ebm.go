package climate

import (
	"math"
	"math/cmplx"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
)

// The temperature model is a seasonal energy-balance model (after North &
// Coakley, 1979). For every cell and all year round
//
//	C ∂T/∂t = S(lat, t)·a(T) − (A + B·T) + ∇·(D ∇T) − Cw u·∇T
//
// sunlight absorbed, heat radiated to space, heat spread by the atmosphere,
// and heat carried east or west by the wind. T is the temperature at sea
// level. The heat capacity C is small over land and large over open water,
// which is what makes continents swing and oceans lag. The share of sunlight
// absorbed, a, drops where a month is cold enough for snow or sea ice.
//
// The year is periodic, so T is written as a mean plus an annual and a
// half-yearly wave. Each of the three is one linear system, solved by damped
// Jacobi sweeps from a coarse grid up to the moisture grid. Snow and ice make
// the problem non-linear: they are re-read from the monthly temperatures
// every few sweeps.
const (
	months = 12

	olrA = 201.5 // W/m² radiated to space at 0 °C
	olrB = 2.09  // …and per °C above it

	// Heat spread by the atmosphere, W/m²/K on the unit sphere. It is
	// strongest in the tropics, which keeps them flat and warm, and weaker
	// toward the poles (North, Mengel & Short, 1983).
	heatDiffusion = 1.0
	diffusion2    = -0.9 // × sin² latitude
	diffusion4    = 0.30 // × sin⁴ latitude
	// The annual mean spreads freely. A season's swing spreads a third as
	// easily: within a season it is the wind term that carries sea air inland.
	seasonDiffusion = 0.35

	// Heat capacities in W·yr/m²/K: the air column over land, some 30 m of
	// mixed ocean, and ice-covered sea.
	capLand   = 0.15
	capOcean  = 4.0
	capSeaIce = 0.9
	capWind   = 0.03 // the part of the air column the surface wind carries along
	ebmWind   = 6.0  // m/s that moves heat ebmCFL cells
	ebmCFL    = 1.2

	// Share of sunlight absorbed (1 − planetary albedo). Clouds and the low
	// sun make high latitudes brighter even without snow.
	coalbedoEquator        = 0.78
	coalbedoPoleCut        = 0.30
	coalbedoLandCut        = 0.035
	coalbedoSnow           = 0.45
	coalbedoSeaIce         = 0.43
	snowFrom, snowFull     = 0.0, -8.0   // °C: monthly mean where snow starts to lie, and lies everywhere
	seaIceFrom, seaIceFull = -3.0, -11.0 // same for sea ice

	ebmCoarsest    = 3
	ebmAlbedoEvery = 12
	ebmBare        = 360 // sweeps of the coarsest grid before anything may freeze
	ebmDamping     = 0.9
	ebmBlend       = 0.5 // how far each re-read of snow and ice moves the forcing

	secondsPerYear = 3.156e7
)

// Sweeps per level, coarsest first. The coarse grid settles the planet-wide
// balance; finer grids only have to sharpen coasts.
var ebmSweeps = [...]int{720, 240, 120, 60, 36}

// rot[k][m] is e^{ikθ} at the middle of month m.
var rot [3][months]complex128

// seasonWeight turns the annual wave into its mean over the half-year that
// starts one month after the northern spring equinox: the six months that are
// warmest in the north.
var seasonWeight = cmplx.Rect(2/math.Pi, math.Pi/2+math.Pi/6)

func init() {
	for k := range rot {
		for m := 0; m < months; m++ {
			rot[k][m] = cmplx.Rect(1, float64(k)*2*math.Pi*(float64(m)+0.5)/months)
		}
	}
}

// sunTable is monthly-mean insolation by latitude, W/m².
type sunTable struct{ q [latSteps + 1][months]float64 }

func newSunTable(tiltDeg, star float64, orbit Orbit) *sunTable {
	t := &sunTable{}
	sinTilt, s0 := math.Sin(tiltDeg*math.Pi/180), solarConstant*star
	const sub = 4
	for k := 0; k <= latSteps; k++ {
		lat := -math.Pi/2 + math.Pi*float64(k)/latSteps
		for m := 0; m < months; m++ {
			sum := 0.0
			for j := 0; j < sub; j++ {
				year := (float64(m) + (float64(j)+0.5)/sub) / months
				lon, light := orbit.At(year)
				sum += Insolation(lat, math.Asin(sinTilt*math.Sin(lon)), s0*light)
			}
			t.q[k][m] = sum / sub
		}
	}
	return t
}

func (s *sunTable) at(lat float64, out *[months]float32) {
	x := (lat/math.Pi + 0.5) * latSteps
	k := max(0, min(latSteps-1, int(x)))
	f := max(0, min(1, x-float64(k)))
	for m := range out {
		out[m] = float32(s.q[k][m]*(1-f) + s.q[k+1][m]*f)
	}
}

// ebmInput is what the energy balance needs, on its finest grid.
type ebmInput struct {
	level  int
	land   []float32 // land share per cell, 0…1
	height []float32 // m above sea level; 0 over water
	sun    *sunTable
	wind   []float32 // annual-mean eastward wind, m/s; nil leaves the wind out
	anom   []float32 // °C the currents add to the sea surface; nil for none
	// The planet: its radius, and how freely its atmosphere spreads heat
	// relative to Earth's (1 on Earth).
	radiusKm float64
	spread   float64
}

// ebm is the solved temperature at sea level: mean, annual and half-yearly wave.
type ebm struct{ t [3][]complex128 }

func (e *ebm) annual(i int) float64 { return real(e.t[0][i]) }

// seasons returns the means of the northern warm and cold half-years.
func (e *ebm) seasons(i int) (a, b float64) {
	d := 2 * real(e.t[1][i]*seasonWeight)
	return real(e.t[0][i]) + d, real(e.t[0][i]) - d
}

// month returns the mean of month m; month 0 starts at the northern spring equinox.
func (e *ebm) month(i, m int) float64 {
	return real(e.t[0][i]) + 2*real(e.t[1][i]*rot[1][m]+e.t[2][i]*rot[2][m])
}

// extremes returns the means of the warmest and of the coldest month.
func (e *ebm) extremes(i int) (warm, cold float64) {
	warm, cold = math.Inf(-1), math.Inf(1)
	for m := 0; m < months; m++ {
		t := real(e.t[0][i]) + 2*real(e.t[1][i]*rot[1][m]+e.t[2][i]*rot[2][m])
		warm, cold = max(warm, t), min(cold, t)
	}
	return warm, cold
}

type ebmLevel struct {
	g      *grid.Grid
	land   []float32
	height []float32 // of the land part
	anom   []float32
	sun    [][months]float32
	base   []float32 // snow-free share of sunlight absorbed over open water
	dco    []float64 // per ring entry: diffusion coupling, W/m²/K
	dsum   []float64
	adv    *advector
	advK   float64
	cap    []float64
	rhs    [3][]complex128
	inv    [3][]complex128 // 1 ÷ the diagonal of each system, for the current cap
	fresh  bool
}

func newEBMLevel(g, fine *grid.Grid, in ebmInput) *ebmLevel {
	lv := &ebmLevel{g: g, fresh: true,
		land:   grid.Restrict(fine, g, in.land),
		height: grid.Restrict(fine, g, in.height),
		sun:    make([][months]float32, g.N),
		base:   make([]float32, g.N),
		dco:    make([]float64, len(g.Nbr)),
		dsum:   make([]float64, g.N),
		cap:    make([]float64, g.N),
	}
	if in.anom != nil {
		lv.anom = grid.Restrict(fine, g, in.anom)
	}
	for k := range lv.rhs {
		lv.rhs[k] = make([]complex128, g.N)
		lv.inv[k] = make([]complex128, g.N)
	}
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			// Restricting averaged the height over water too.
			if l := lv.land[i]; l > 0.05 {
				lv.height[i] /= l
			}
			_, lat := geo.LonLat(g.Pos[i])
			in.sun.at(lat, &lv.sun[i])
			z := g.Pos[i].Z
			lv.base[i] = float32(coalbedoEquator - coalbedoPoleCut*z*z)
			s := 0.0
			for k := g.NbrOff[i]; k < g.NbrOff[i+1]; k++ {
				zj := g.Pos[g.Nbr[k]].Z
				c := 0.5 * (diffusionAt(z) + diffusionAt(zj)) * float64(g.EdgeLen[k]) / float64(g.Dist[k]) / float64(g.Area[i])
				if in.spread != 1 {
					c *= in.spread
				}
				lv.dco[k] = c
				s += c
			}
			lv.dsum[i] = s
		}
	})
	if in.wind != nil {
		east := grid.Restrict(fine, g, in.wind)
		vel := make([]geo.Vec3, g.N)
		for i := range vel {
			vel[i] = geo.East(g.Pos[i]).Scale(float64(east[i]))
		}
		step := ebmCFL * g.Spacing / ebmWind
		lv.adv = newAdvector(g, vel, step)
		// A wind of 1 m/s covers a year's seconds ÷ the radius in metres, in
		// radians per year.
		lv.advK = capWind * secondsPerYear / (in.radiusKm * 1000) / step
	}
	return lv
}

func diffusionAt(z float64) float64 {
	z2 := z * z
	return heatDiffusion * (1 + diffusion2*z2 + diffusion4*z2*z2)
}

func ramp(from, full, x float64) float64 {
	return max(0, min(1, (from-x)/(from-full)))
}

// forcing re-reads snow and sea ice from the monthly temperatures and turns
// the sunlight each cell absorbs into its mean and two waves. With frozen
// false nothing counts as snow or ice yet.
func (lv *ebmLevel) forcing(t *[3][]complex128, frozen bool) {
	par.For(lv.g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			t0, t1, t2 := real(t[0][i]), t[1][i], t[2][i]
			land := float64(lv.land[i])
			drop := lapseRate * float64(lv.height[i]) / 1000
			warm := 0.0
			if lv.anom != nil {
				warm = float64(lv.anom[i])
			}
			open := float64(lv.base[i])
			bare := open - coalbedoLandCut
			var f [3]complex128
			iceYear := 0.0
			for m := 0; m < months; m++ {
				tm := t0 + 2*real(t1*rot[1][m]+t2*rot[2][m])
				snow, ice := 0.0, 0.0
				if frozen {
					snow = ramp(snowFrom, snowFull, tm-drop)
					ice = ramp(seaIceFrom, seaIceFull, tm+warm)
				}
				aLand := bare + snow*(min(bare, coalbedoSnow)-bare)
				aSea := open + ice*(min(open, coalbedoSeaIce)-open)
				q := complex(float64(lv.sun[i][m])*(land*aLand+(1-land)*aSea), 0)
				f[0] += q
				f[1] += q * cmplx.Conj(rot[1][m])
				f[2] += q * cmplx.Conj(rot[2][m])
				iceYear += ice
			}
			iceYear /= months
			c := land*capLand + (1-land)*(capOcean+iceYear*(capSeaIce-capOcean))
			f[0] = f[0]/months - olrA
			f[1] /= months
			f[2] /= months
			if lv.fresh {
				lv.cap[i] = c
				for k := range f {
					lv.rhs[k][i] = f[k]
				}
			} else {
				lv.cap[i] += ebmBlend * (c - lv.cap[i])
				for k := range f {
					lv.rhs[k][i] += complex(ebmBlend, 0) * (f[k] - lv.rhs[k][i])
				}
			}
			for k := range lv.inv {
				lv.inv[k][i] = 1 / complex(lv.diag(k, i), 2*math.Pi*float64(k)*lv.cap[i])
			}
		}
	})
	lv.fresh = false
}

// spread is how freely heat diffuses in system k: the mean, then the waves.
func spread(k int) float64 {
	if k > 0 {
		return seasonDiffusion
	}
	return 1
}

// diag is the real part of the diagonal of system k at cell i.
func (lv *ebmLevel) diag(k, i int) float64 {
	d := olrB + spread(k)*lv.dsum[i]
	if lv.adv != nil {
		d += lv.advK
	}
	return d
}

// sweep is one damped Jacobi pass over the mean and both waves.
func (lv *ebmLevel) sweep(cur, next *[3][]complex128) {
	g := lv.g
	par.For(g.N, func(lo, hi int) {
		for k := range cur {
			c, rhs, inv, out := cur[k], lv.rhs[k], lv.inv[k], next[k]
			sp := spread(k)
			for i := lo; i < hi; i++ {
				// The couplings are real, so the sums are kept as two reals.
				re, im := real(rhs[i]), imag(rhs[i])
				for e := g.NbrOff[i]; e < g.NbrOff[i+1]; e++ {
					w, t := sp*lv.dco[e], c[g.Nbr[e]]
					re += w * real(t)
					im += w * imag(t)
				}
				if lv.adv != nil {
					v, w := lv.adv.v[i], lv.adv.w[i]
					for q := 0; q < 3; q++ {
						a, t := lv.advK*float64(w[q]), c[v[q]]
						re += a * real(t)
						im += a * imag(t)
					}
				}
				out[i] = c[i] + complex(ebmDamping, 0)*(complex(re, im)*inv[i]-c[i])
			}
		}
	})
}

func prolongC(g *grid.Grid, f []complex128) []complex128 {
	nc := grid.CellCount(g.Level - 1)
	out := make([]complex128, g.N)
	copy(out, f[:nc])
	for k, pr := range g.Parents {
		out[nc+k] = 0.5 * (f[pr[0]] + f[pr[1]])
	}
	return out
}

// solveEBM solves the energy balance on the input's grid.
func solveEBM(in ebmInput) *ebm {
	fine := grid.Get(in.level)
	first := min(ebmCoarsest, in.level)
	var t, buf [3][]complex128
	for l := first; l <= in.level; l++ {
		g := grid.Get(l)
		lv := newEBMLevel(g, fine, in)
		for k := range t {
			if l == first {
				t[k] = make([]complex128, g.N)
			} else {
				t[k] = prolongC(g, t[k])
			}
			buf[k] = make([]complex128, g.N)
		}
		if l == first {
			for i := range t[0] {
				z := g.Pos[i].Z
				t[0][i] = complex(25-45*z*z, 0)
			}
		}
		// The coarsest grid is first solved bare and only then allowed to
		// freeze, so that sea ice and seasonal snow settle from the warm side.
		sweeps, bare := ebmSweeps[min(l-first, len(ebmSweeps)-1)], 0
		if l == first {
			bare = ebmBare
			sweeps += bare
		}
		for s := 0; s < sweeps; s++ {
			if s%ebmAlbedoEvery == 0 {
				lv.forcing(&t, s >= bare)
			}
			lv.sweep(&t, &buf)
			t, buf = buf, t
		}
	}
	return &ebm{t: t}
}
