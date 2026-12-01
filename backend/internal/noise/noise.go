// Package noise implements 3D OpenSimplex2 noise (the "fast" BCC-lattice
// variant by K.jpg, public domain) plus fBm and domain warping. Sampling at
// unit-sphere positions gives seamless fields on the globe.
package noise

import (
	"math"

	"planet/internal/geo"
)

const (
	primeX   int64 = 0x5205402B9270C86F
	primeY   int64 = 0x598CD327003817B5
	primeZ   int64 = 0x5BCC226E9FA0BACB
	hashMul  int64 = 0x53A3F72DEEC546F5
	seedFlip int64 = -0x52D547B2E96ED629

	rSquared   = 0.6
	rotate3    = 2.0 / 3.0
	normalizer = 0.07969837668935331
	nGrads     = 256
)

var grads [nGrads][3]float64

func init() {
	const a, b = 2.22474487139, 1.0
	const c, d = 3.0862664687972017, 1.1721513422464978
	var base [][3]float64
	signs := []float64{-1, 1}
	// (±a, ±a, ±b) with b in each of the three slots.
	for slot := 0; slot < 3; slot++ {
		for _, s0 := range signs {
			for _, s1 := range signs {
				for _, s2 := range signs {
					v := [3]float64{s0 * a, s1 * a, s2 * a}
					v[slot] = v[slot] / a * b
					base = append(base, v)
				}
			}
		}
	}
	// (±c, ±d, 0) in all six axis arrangements.
	perms := [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, p := range perms {
		for _, s0 := range signs {
			for _, s1 := range signs {
				var v [3]float64
				v[p[0]], v[p[1]], v[p[2]] = s0*c, s1*d, 0
				base = append(base, v)
			}
		}
	}
	for i := range grads {
		g := base[i%len(base)]
		grads[i] = [3]float64{g[0] / normalizer, g[1] / normalizer, g[2] / normalizer}
	}
}

// Noise is a seeded noise source. The zero value is usable (seed 0).
type Noise struct{ seed int64 }

func New(seed int64) Noise { return Noise{seed} }

func grad(seed, xp, yp, zp int64, dx, dy, dz float64) float64 {
	h := uint64((seed ^ xp ^ yp ^ zp) * hashMul)
	h ^= h >> 58
	g := &grads[h&(nGrads-1)]
	return g[0]*dx + g[1]*dy + g[2]*dz
}

// Eval returns noise in roughly [-1, 1].
func (n Noise) Eval(x, y, z float64) float64 {
	// Rotate so the BCC lattice's main diagonal is not axis-aligned.
	r := rotate3 * (x + y + z)
	xr, yr, zr := r-x, r-y, r-z

	xb, yb, zb := math.Round(xr), math.Round(yr), math.Round(zr)
	xi, yi, zi := xr-xb, yr-yb, zr-zb

	var xs, ys, zs int64 = 1, 1, 1 // -1 where the offset is positive
	if xi >= 0 {
		xs = -1
	}
	if yi >= 0 {
		ys = -1
	}
	if zi >= 0 {
		zs = -1
	}
	ax, ay, az := math.Abs(xi), math.Abs(yi), math.Abs(zi)
	xp, yp, zp := int64(xb)*primeX, int64(yb)*primeY, int64(zb)*primeZ

	seed := n.seed
	value := 0.0
	a := (rSquared - xi*xi) - (yi*yi + zi*zi)
	for l := 0; ; l++ {
		// Closest lattice point on this cubic lattice.
		if a > 0 {
			value += (a * a) * (a * a) * grad(seed, xp, yp, zp, xi, yi, zi)
		}
		// Second closest: step along the axis with the largest offset.
		switch {
		case ax >= ay && ax >= az:
			if b := a + ax + ax; b > 1 {
				b--
				value += (b * b) * (b * b) * grad(seed, xp-xs*primeX, yp, zp, xi+float64(xs), yi, zi)
			}
		case ay > ax && ay >= az:
			if b := a + ay + ay; b > 1 {
				b--
				value += (b * b) * (b * b) * grad(seed, xp, yp-ys*primeY, zp, xi, yi+float64(ys), zi)
			}
		default:
			if b := a + az + az; b > 1 {
				b--
				value += (b * b) * (b * b) * grad(seed, xp, yp, zp-zs*primeZ, xi, yi, zi+float64(zs))
			}
		}
		if l == 1 {
			break
		}
		// Move to the second cubic lattice, offset by half a cell.
		ax, ay, az = 0.5-ax, 0.5-ay, 0.5-az
		xi, yi, zi = float64(xs)*ax, float64(ys)*ay, float64(zs)*az
		a += (0.75 - ax) - (ay + az)
		xp += (xs >> 1) & primeX
		yp += (ys >> 1) & primeY
		zp += (zs >> 1) & primeZ
		xs, ys, zs = -xs, -ys, -zs
		seed ^= seedFlip
	}
	if value > 1 {
		return 1
	}
	if value < -1 {
		return -1
	}
	return value
}

// At samples the noise at a point scaled by freq.
func (n Noise) At(p geo.Vec3, freq float64) float64 {
	return n.Eval(p.X*freq, p.Y*freq, p.Z*freq)
}

// FBM sums octaves of noise and normalises the result to [-1, 1].
func (n Noise) FBM(p geo.Vec3, freq float64, octaves int, lacunarity, gain float64) float64 {
	sum, amp, norm := 0.0, 1.0, 0.0
	for o := 0; o < octaves; o++ {
		oct := Noise{n.seed + int64(o)*0x9E3779B97F4A7C1}
		sum += amp * oct.Eval(p.X*freq, p.Y*freq, p.Z*freq)
		norm += amp
		amp *= gain
		freq *= lacunarity
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// Ridged is fBm built from 1-|noise| octaves, in [0, 1]; it makes sharp crests.
func (n Noise) Ridged(p geo.Vec3, freq float64, octaves int, lacunarity, gain float64) float64 {
	sum, amp, norm := 0.0, 1.0, 0.0
	for o := 0; o < octaves; o++ {
		oct := Noise{n.seed + int64(o)*0x9E3779B97F4A7C1 + 0x51ED}
		r := 1 - math.Abs(oct.Eval(p.X*freq, p.Y*freq, p.Z*freq))
		sum += amp * r * r
		norm += amp
		amp *= gain
		freq *= lacunarity
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// Warp displaces a unit vector by a noise vector of the given amplitude
// (radians, roughly) and puts it back on the sphere.
func (n Noise) Warp(p geo.Vec3, freq, amp float64) geo.Vec3 {
	a := Noise{n.seed + 0x1234567}
	b := Noise{n.seed + 0x2345678}
	c := Noise{n.seed + 0x3456789}
	d := geo.Vec3{
		X: a.Eval(p.X*freq, p.Y*freq, p.Z*freq),
		Y: b.Eval(p.X*freq, p.Y*freq, p.Z*freq),
		Z: c.Eval(p.X*freq, p.Y*freq, p.Z*freq),
	}
	return p.Add(d.Scale(amp)).Norm()
}
