// Package geo holds the small amount of sphere geometry the simulation needs:
// unit vectors, quaternions and geodesic distance.
//
// Axis convention: +Z is the north pole, lon = atan2(Y, X), lat = asin(Z).
package geo

import "math"

// EarthRadiusKm is the default planet radius. Only defaults and tests use it:
// everything else takes the radius of the planet at hand.
const EarthRadiusKm = 6371.0

type Vec3 struct{ X, Y, Z float64 }

func (a Vec3) Add(b Vec3) Vec3      { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3      { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Scale(s float64) Vec3 { return Vec3{a.X * s, a.Y * s, a.Z * s} }
func (a Vec3) Dot(b Vec3) float64   { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a Vec3) Len() float64         { return math.Sqrt(a.Dot(a)) }

func (a Vec3) Cross(b Vec3) Vec3 {
	return Vec3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X}
}

// Norm returns the unit vector; the zero vector is returned unchanged.
func (a Vec3) Norm() Vec3 {
	l := a.Len()
	if l == 0 {
		return a
	}
	return a.Scale(1 / l)
}

// Tangent removes the radial component of v at unit position p.
func Tangent(p, v Vec3) Vec3 { return v.Sub(p.Scale(p.Dot(v))) }

// FromLonLat converts radians to a unit vector.
func FromLonLat(lon, lat float64) Vec3 {
	c := math.Cos(lat)
	return Vec3{c * math.Cos(lon), c * math.Sin(lon), math.Sin(lat)}
}

// LonLat converts a unit vector to radians, lon in (-π, π].
func LonLat(v Vec3) (lon, lat float64) {
	z := v.Z
	if z > 1 {
		z = 1
	} else if z < -1 {
		z = -1
	}
	return math.Atan2(v.Y, v.X), math.Asin(z)
}

// Dist is the geodesic angle between two unit vectors, in radians.
func Dist(a, b Vec3) float64 {
	return math.Atan2(a.Cross(b).Len(), a.Dot(b))
}

// East is the unit tangent pointing along increasing longitude. Within a
// hair of a pole, where east is undefined, it falls back to a fixed tangent.
func East(p Vec3) Vec3 {
	e := Vec3{-p.Y, p.X, 0}
	l := e.Len()
	if l < 1e-9 {
		return Vec3{0, 1, 0}
	}
	return e.Scale(1 / l)
}

// North is the unit tangent pointing along increasing latitude.
func North(p Vec3) Vec3 { return p.Cross(East(p)).Norm() }

// Quat is a rotation quaternion.
type Quat struct{ W, X, Y, Z float64 }

var Identity = Quat{W: 1}

// AxisAngle builds the rotation of angle radians about a unit axis.
func AxisAngle(axis Vec3, angle float64) Quat {
	s, c := math.Sincos(angle / 2)
	return Quat{c, axis.X * s, axis.Y * s, axis.Z * s}
}

// Mul composes rotations: (q.Mul(r)).Rotate(v) == q.Rotate(r.Rotate(v)).
func (q Quat) Mul(r Quat) Quat {
	return Quat{
		q.W*r.W - q.X*r.X - q.Y*r.Y - q.Z*r.Z,
		q.W*r.X + q.X*r.W + q.Y*r.Z - q.Z*r.Y,
		q.W*r.Y - q.X*r.Z + q.Y*r.W + q.Z*r.X,
		q.W*r.Z + q.X*r.Y - q.Y*r.X + q.Z*r.W,
	}
}

func (q Quat) Conj() Quat { return Quat{q.W, -q.X, -q.Y, -q.Z} }

func (q Quat) Normalize() Quat {
	l := math.Sqrt(q.W*q.W + q.X*q.X + q.Y*q.Y + q.Z*q.Z)
	if l == 0 {
		return Identity
	}
	return Quat{q.W / l, q.X / l, q.Y / l, q.Z / l}
}

// Rotate applies the rotation to v.
func (q Quat) Rotate(v Vec3) Vec3 {
	u := Vec3{q.X, q.Y, q.Z}
	t := u.Cross(v).Scale(2)
	return v.Add(t.Scale(q.W)).Add(u.Cross(t))
}
