package travel

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/weather"
	"planet/internal/world"
)

// A journey day by day: begun at a day and an hour of the clock, and gone
// through the weather each day brings where the traveller is. Rain turns
// the road to mud, snow shuts a pass, a ship lies in harbour while a gale
// blows itself out and then waits for the next high water, beats against a
// head wind and lies becalmed.

// What costs a traveller time, beyond the causes the months know.
const (
	causeCalm, causeHead = "calm", "headwind"
	causeFog             = "fog"
	causeTide, causePort = "tide", "harbour"

	// The road in the day's weather.
	blizzardPace, shelterPace = 0.2, 0.1
	galeRoadPace, fogPace     = 0.5, 0.9
	hotDayC                   = 35.0
	// At sea: hove to in a gale, drifting in a calm, tacking into the wind,
	// and running before a fair one.
	hoveToPace, greatStormPace = 0.4, 0.15
	becalmedPace, beatingPace  = 0.35, 0.6
	fairWindPace               = 1.15
	headWithinDeg, fairFromDeg = 50.0, 100.0
	beatFromMS, fairFromMS     = 4.0, 5.0
	// No journey is followed for longer than this, in days (a way round half the planet on foot takes that), and no ship
	// waits in harbour for longer than a month of days.
	logMostDays, portMostDays = 1000, 30
)

// LogDay is one day of a journey.
type LogDay struct {
	// Day is the day of the clock, from 0.
	Day int `json:"day"`
	// FromKm and ToKm are how far along the way the day begins and ends.
	FromKm float64 `json:"fromKm"`
	ToKm   float64 `json:"toKm"`
	// Where the day ends, degrees, and whether that is at sea.
	Lon float64 `json:"lon"`
	Lat float64 `json:"lat"`
	Sea bool    `json:"sea,omitempty"`
	// Weather is the day's where the traveller began it.
	Weather weather.Day `json:"weather"`
	// Note is what cost the most time that day, "" for nothing much: snow,
	// mud, heat, sea ice, storms, calm, headwind, fog, tide (waiting for
	// the water) or harbour (held in port by the weather). Port is the
	// harbour waited in.
	Note string `json:"note,omitempty"`
	Port string `json:"port,omitempty"`
}

// LogSailing is one sea leg as it was sailed. Times are days at longitude 0.
type LogSailing struct {
	Port string  `json:"port"`
	Lon  float64 `json:"lon"`
	// Reach is when the traveller came to the quay and Sail when the ship left.
	Reach float64 `json:"reach"`
	Sail  float64 `json:"sail"`
	// HighM is the water the ship sailed on, metres above the lowest low
	// water; nil where the tide is not waited for.
	HighM *float64 `json:"highM"`
	// HeldDays is how long the weather kept the ship in harbour, and Held
	// what it was: "storms", "sea ice" or "calm".
	HeldDays float64 `json:"heldDays"`
	Held     string  `json:"held,omitempty"`
}

// Log is a journey begun at a moment of the clock.
type Log struct {
	// Start and Arrive are days at longitude 0; Days is the time between.
	Start  float64 `json:"start"`
	Arrive float64 `json:"arrive"`
	Days   float64 `json:"days"`
	// Done is false for a journey not ended within the days followed.
	Done bool `json:"done"`
	// TideDays is the time spent waiting for high water and HeldDays the
	// time held in harbour by the weather, both part of Days.
	TideDays float64      `json:"tideDays"`
	HeldDays float64      `json:"heldDays"`
	Entries  []LogDay     `json:"entries"`
	Sailings []LogSailing `json:"sailings"`
}

// bearing is the course from one point to another, degrees clockwise from north.
func bearing(lon1, lat1, lon2, lat2 float64) float64 {
	deg := math.Pi / 180
	p1, p2, dl := lat1*deg, lat2*deg, (lon2-lon1)*deg
	y := math.Sin(dl) * math.Cos(p2)
	x := math.Cos(p1)*math.Sin(p2) - math.Sin(p1)*math.Cos(p2)*math.Cos(dl)
	return math.Mod(math.Atan2(y, x)/deg+360, 360)
}

// offBow is how far off the bow the wind comes from, 0 to 180 degrees: 0 is
// dead ahead and 180 dead astern.
func offBow(course, windFrom float64) float64 {
	return math.Abs(math.Mod(windFrom-course+540, 360) - 180)
}

// roadPace is how much of a fair day's road is made in a day's weather, and
// what holds the traveller up. heightM is the road's, monthMM the rain of
// the month.
func roadPace(d weather.Day, heightM, monthMM float64) (float64, string) {
	mean := d.MeanC()
	switch {
	case mean < passC && heightM >= passM:
		return snowedPace, causeSnow
	case d.SkyID == weather.SkyGreatStorm:
		return shelterPace, causeStorm
	case d.SkyID == weather.SkyBlizzard:
		return blizzardPace, causeSnow
	case mean < hardFrostC:
		return hardPace, causeSnow
	case d.SkyID == weather.SkyStorm || d.SkyID == weather.SkyGale:
		return galeRoadPace, causeStorm
	case mean < frostC:
		return frostPace, causeSnow
	case d.RainMM >= 12:
		return soakedPace, causeMud
	case d.RainMM >= 2.5 || monthMM >= soakedMM:
		return wetPace, causeMud
	case d.HighC >= hotDayC:
		return hotPace, causeHeat
	case d.SkyID == weather.SkyFog:
		return fogPace, causeFog
	}
	return 1, causeNil
}

// seaPace is the same for a ship on a course, degrees clockwise from north.
func seaPace(d weather.Day, course float64) (float64, string) {
	switch {
	case d.Ice:
		return icePace, causeIce
	case d.SkyID == weather.SkyGreatStorm:
		return greatStormPace, causeStorm
	case d.WindMS >= weather.GaleMS:
		return hoveToPace, causeStorm
	case d.WindMS < weather.CalmMS:
		return becalmedPace, causeCalm
	case d.WindMS >= beatFromMS && offBow(course, d.WindFrom) < headWithinDeg:
		return beatingPace, causeHead
	case d.WindMS >= fairFromMS && offBow(course, d.WindFrom) > fairFromDeg:
		return fairWindPace, causeNil
	}
	return 1, causeNil
}

// heldBy is why a ship does not leave harbour on a day, "" when it may.
func heldBy(d weather.Day) string {
	switch {
	case d.Ice:
		return causeIce
	case d.Foul():
		return causeStorm
	case d.WindMS < weather.CalmMS:
		return causeCalm
	}
	return ""
}

// SetOut follows a journey found by Between day by day from a moment of
// the clock, start, in days at longitude 0. The weather is src's; the tides
// are those of the world's moons, and without them no ship waits for the
// water.
func (w World) SetOut(p Profile, src weather.Source, start float64) Log {
	out := Log{Start: start, Arrive: start, Entries: []LogDay{}, Sailings: []LogSailing{}}
	if !p.Found || len(p.Samples) < 2 || !src.OK() || math.IsNaN(start) || math.IsInf(start, 0) {
		return out
	}
	g := grid.Get(src.Climate.Level)
	deg := math.Pi / 180
	cells := make([]int32, len(p.Samples))
	for i, s := range p.Samples {
		cells[i] = g.Nearest(geo.FromLonLat(s.Lon*deg, s.Lat*deg))
	}
	type key struct {
		cell int32
		day  int
	}
	known := map[key]weather.Day{}
	at := func(cell int32, day int) weather.Day {
		k := key{cell, day}
		d, ok := known[k]
		if !ok {
			d = src.At(cell, day)
			known[k] = d
		}
		return d
	}
	var cal *world.Calendar
	if w.Nature != nil {
		cal = &w.Nature.Calendar
	}

	// The day's page of the log, opened when the day is first touched.
	t := start
	last := math.Floor(start) + logMostDays
	lost := map[string]float64{}
	open := func(km float64, i int) {
		day := int(math.Floor(t))
		if n := len(out.Entries); n > 0 && out.Entries[n-1].Day == day {
			return
		}
		lost = map[string]float64{}
		out.Entries = append(out.Entries, LogDay{Day: day, FromKm: km, ToKm: km, Weather: at(cells[i], day),
			Lon: p.Samples[i].Lon, Lat: p.Samples[i].Lat, Sea: p.Samples[i].Sea})
	}
	note := func(cause string, days float64, port string) {
		if cause == causeNil || days <= 0 {
			return
		}
		e := &out.Entries[len(out.Entries)-1]
		lost[cause] += days
		if e.Note == "" || lost[cause] >= lost[e.Note] {
			// Less than an hour and a half lost is nothing to write down.
			if lost[cause] >= 0.06 {
				e.Note = cause
				if port != "" {
					e.Port = port
				}
			}
		}
	}
	// wait lets time pass in one place until a moment, a day's page at a time.
	wait := func(until float64, i int, cause, port string) {
		for t < until && t < last {
			open(p.Samples[i].Km, i)
			next := math.Min(until, math.Floor(t)+1)
			note(cause, next-t, port)
			t = next
		}
	}

	board := 0 // the next sea leg to be boarded
	for i := 1; i < len(p.Samples) && t < last; i++ {
		a, b := p.Samples[i-1], p.Samples[i]
		// A ship is boarded here: it waits for weather it can sail in, and
		// then for the next high water.
		if board < len(p.Sailings) && a.Km >= p.Sailings[board].Km-1e-6 {
			sl := p.Sailings[board]
			board++
			ls := LogSailing{Port: sl.Port, Lon: sl.Lon, Reach: t}
			tidal := cal != nil && sl.RangeM >= TideWorthWaiting
			harbour := cells[i-1]
			for tries := 0; ; tries++ {
				sail, high := t, 0.0
				if tidal {
					if hw, m, ok := NextHighWater(*cal, sl.Site, sl.Lon, sl.RangeM, t); ok {
						sail, high = hw, m
					}
				}
				why := heldBy(at(harbour, int(math.Floor(sail))))
				if why == "" || tries >= portMostDays || sail >= last {
					out.TideDays += sail - t
					wait(sail, i-1, causeTide, sl.Port)
					if tidal {
						ls.HighM = &high
					}
					break
				}
				// Held in harbour until the day is out, then looked at again.
				until := math.Floor(sail) + 1
				ls.Held = why
				ls.HeldDays += until - t
				out.HeldDays += until - t
				wait(until, i-1, causePort, sl.Port)
			}
			ls.Sail = t
			out.Sailings = append(out.Sailings, ls)
		}
		km := b.Km - a.Km
		if km <= 0 {
			continue
		}
		onSea := a.Sea && b.Sea
		pace := RoadKmPerDay
		if onSea {
			pace = SeaKmPerDay
		} else if d := (b.HeightM - a.HeightM) / km; d > 0 {
			pace /= 1 + d/climbHalves
		} else {
			pace /= 1 - d/dropHalves
		}
		course := 0.0
		if onSea {
			course = bearing(a.Lon, a.Lat, b.Lon, b.Lat)
		}
		// The stretch, a day's weather at a time.
		rest := km / pace // fair days still to go
		for rest > 1e-12 && t < last {
			open(a.Km+km*(1-rest*pace/km), i-1)
			day := int(math.Floor(t))
			today := at(cells[i], day)
			slow, cause := 1.0, causeNil
			if onSea {
				slow, cause = seaPace(today, course)
			} else {
				month := math.Max(0, float64(src.Climate.PrecipMonth[today.Month][cells[i]]))
				slow, cause = roadPace(today, b.HeightM, month)
			}
			left := float64(day) + 1 - t
			took := rest / slow
			made := rest
			if took > left {
				took, made = left, left*slow
			}
			if slow < 1 {
				note(cause, took-made, "")
			}
			rest -= made
			t += took
			e := &out.Entries[len(out.Entries)-1]
			e.ToKm = a.Km + km*(1-rest*pace/km)
			e.Lon, e.Lat, e.Sea = b.Lon, b.Lat, b.Sea
		}
	}
	out.Done = t < last
	out.Arrive = t
	r2 := func(v float64) float64 { return math.Round(v*100) / 100 }
	out.Days, out.TideDays, out.HeldDays = r2(t-start), r2(out.TideDays), r2(out.HeldDays)
	for i := range out.Entries {
		e := &out.Entries[i]
		e.FromKm, e.ToKm = math.Round(e.FromKm*10)/10, math.Round(e.ToKm*10)/10
	}
	for i := range out.Sailings {
		s := &out.Sailings[i]
		s.HeldDays = r2(s.HeldDays)
		if s.HighM != nil {
			m := r2(*s.HighM)
			s.HighM = &m
		}
	}
	return out
}
