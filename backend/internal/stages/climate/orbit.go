package climate

import (
	"math"

	"planet/internal/pipeline"
)

// Orbit is the planet's path around its star: how far from a circle it is,
// and where on it the planet is nearest the star.
//
// The year is measured in equal slices of time from the northern spring
// equinox, as the months are. On an eccentric orbit the planet moves fastest
// near perihelion (Kepler's second law), so the season that holds perihelion
// is shorter, and the star is brighter there by the inverse square of the
// distance.
type Orbit struct {
	// Eccentricity, 0 for a circle; Earth's is 0.017, Mars's 0.093.
	E float64
	// Perihelion is the planet's longitude at perihelion, in radians from the
	// northern spring equinox: π/2 puts it at the northern summer solstice,
	// 3π/2 (Earth's is about 283°) at the northern winter solstice.
	Perihelion float64
}

// At gives the planet's longitude from the northern spring equinox (radians)
// and the star's brightness relative to the orbit's mean distance at a time
// of year, 0 at the equinox and 1 a year on.
func (o Orbit) At(year float64) (lon, light float64) {
	if o.E == 0 {
		return 2 * math.Pi * year, 1
	}
	e := o.E
	// The mean anomaly at the equinox, where the true anomaly is -perihelion.
	nu0 := -o.Perihelion
	e0 := 2 * math.Atan(math.Sqrt((1-e)/(1+e))*math.Tan(nu0/2))
	m := e0 - e*math.Sin(e0) + 2*math.Pi*year
	// Kepler's equation, E - e sin E = M, by Newton's method.
	ea := m
	if e > 0.8 {
		ea = math.Pi
	}
	for range 30 {
		d := (ea - e*math.Sin(ea) - m) / (1 - e*math.Cos(ea))
		ea -= d
		if math.Abs(d) < 1e-12 {
			break
		}
	}
	nu := 2 * math.Atan2(math.Sqrt(1+e)*math.Sin(ea/2), math.Sqrt(1-e)*math.Cos(ea/2))
	r := 1 - e*math.Cos(ea)
	lon = math.Mod(nu+o.Perihelion, 2*math.Pi)
	if lon < 0 {
		lon += 2 * math.Pi
	}
	return lon, 1 / (r * r)
}

// OrbitOf reads the orbit from the recipe.
func OrbitOf(p pipeline.Params) Orbit {
	return Orbit{E: p.Eccentricity, Perihelion: p.Perihelion * math.Pi / 180}
}
