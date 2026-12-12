package travel

import (
	"math"

	"planet/internal/world"
)

// The tide at a harbour by the hour, as the page's clock has it (moons.ts
// in the web app is the same reckoning, and the two must agree): each moon
// and the star raise two tides a day under and opposite themselves, and a
// harbour's high water lags behind by an angle of its own.

const (
	// The star's tide beside that of Earth's Moon.
	starTide = 0.46
	// The least tide a ship waits for, metres at springs.
	TideWorthWaiting = 0.15
	tideSteps        = 288
)

// Where each moon is in its round on day 0, as a share of the round.
var moonStart = [world.MaxMoons]float64{0.12, 0.47, 0.81}

func frac(v float64) float64 {
	v = math.Mod(v, 1)
	if v < 0 {
		v++
	}
	return v
}

// sunLongitude is the longitude the star stands over, in radians, at a time
// in days at longitude 0.
func sunLongitude(time float64) float64 {
	lon := (0.5 - frac(time)) * 2 * math.Pi
	return math.Mod(math.Mod(lon+math.Pi, 2*math.Pi)+2*math.Pi, 2*math.Pi) - math.Pi
}

// moonPhase is a moon's phase at a time: 0 new, 0.5 full.
func moonPhase(roundDays float64, k int, time float64) float64 {
	if !(roundDays > 0) {
		return 0
	}
	return frac(time/roundDays + moonStart[k%len(moonStart)])
}

// portLag is how long high water lags behind the moon at a harbour, as an
// angle of the tide's round.
func portLag(site int) float64 { return frac(float64(site+1)*0.6180339887) * 2 * math.Pi }

// TideHeight is how high the water stands at a harbour at a time, in metres
// above the lowest low water of the springs. site is the port's number,
// lonDeg its longitude, rangeM its range at springs.
func TideHeight(cal world.Calendar, site int, lonDeg, rangeM, time float64) float64 {
	half := rangeM / 2
	sun := sunLongitude(time)
	lon := lonDeg * math.Pi / 180
	lag := portLag(site)
	moons := cal.Moons
	if len(moons) > world.MaxMoons {
		moons = moons[:world.MaxMoons]
	}
	total := starTide
	for _, m := range moons {
		total += math.Max(0, m.Tide)
	}
	h := half + half*starTide/total*math.Cos(2*(lon-sun)-lag)
	for k, m := range moons {
		body := sun + moonPhase(m.Days, k, time)*2*math.Pi
		h += half * math.Max(0, m.Tide) / total * math.Cos(2*(lon-body)-lag)
	}
	return h
}

// NextHighWater is the next high water at a harbour after a time, in days at
// longitude 0, with the water's height; ok is false where the water never
// turns within three days. A tide already falling is missed: the ship waits
// for the next one.
func NextHighWater(cal world.Calendar, site int, lonDeg, rangeM, from float64) (time, m float64, ok bool) {
	at := func(i int) float64 { return TideHeight(cal, site, lonDeg, rangeM, from+float64(i)/tideSteps) }
	before, here := at(0), at(1)
	for i := 1; i <= 3*tideSteps; i++ {
		after := at(i + 1)
		if here > before && here >= after {
			bend := before - 2*here + after
			shift := 0.0
			if bend != 0 {
				shift = 0.5 * (before - after) / bend
			}
			return from + (float64(i)+shift)/tideSteps, math.Max(0, here-0.25*(before-after)*shift), true
		}
		before, here = here, after
	}
	return 0, 0, false
}
