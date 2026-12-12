package nature

import (
	"math"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// Moons, tides and the calendar. A moon's pull on the sea falls with the
// cube of its distance, and its distance follows from how long it takes to
// go round, so a moon with a short month raises high tides. The open sea
// rises and falls by well under a metre; a wide shallow shelf and a bay
// that narrows pile the water up to many times that.

const (
	// Earth, which the figures are scaled from: its month and year in hours,
	// and how strong the star's tide is beside the Moon's.
	earthMonthHours = 29.53 * 24
	yearHours       = 8766.0
	starTide        = 0.46
	// The tide of the open sea under a moon like Earth's alone, metres from
	// low water to high.
	openTide = 0.5
	// How much a shelf and a bay add, and where it stops.
	shelfGain, bayGain = 2.5, 5.0
	tideMax            = world.TideMax
	// A coast is read over this many rings of cells around it, and the tide is
	// drawn that far out to sea.
	tideRings = 3
	// Tidal flats: low ground and shallows on a coast with at least this
	// much tide, no further above or below the sea than the tide reaches.
	flatTide = 3.0
)

// The moons after the first: how long each takes to go round, in months of
// the first, and how heavy it is beside it.
var moonTable = [world.MaxMoons]struct{ period, mass float64 }{{1, 1}, {2.6, 0.3}, {0.4, 0.08}}

// Sky is what the settings say about the moons and the day.
type Sky struct {
	Moons     int
	MonthDays float64 // the first moon's month, in the planet's own days
	DayHours  float64
}

// SkyOf reads the sky from a recipe; one built by hand without a day gets
// Earth's, and a month of no length a month of Earth's.
func SkyOf(p pipeline.Params) Sky {
	s := Sky{Moons: max(0, min(world.MaxMoons, p.Moons)), MonthDays: p.MoonMonth, DayHours: p.DayLength}
	if s.DayHours <= 0 {
		s.DayHours = 24
	}
	if s.MonthDays <= 0 {
		s.MonthDays = 29.5
	}
	return s
}

// CalendarOf is the calendar a recipe's sky gives: the nature stage's, for
// whoever needs the day and the year before that stage has run.
func CalendarOf(p pipeline.Params) world.Calendar { return calendar(SkyOf(p)) }

// calendar works out the moons and the year from the sky.
func calendar(s Sky) world.Calendar {
	c := world.Calendar{DayHours: s.DayHours, YearHours: yearHours, Moons: []world.Moon{}}
	c.YearDays = math.Round(yearHours/s.DayHours*100) / 100
	c.Tide = starTide
	for k := 0; k < s.Moons; k++ {
		days := s.MonthDays * moonTable[k].period
		hours := days * s.DayHours
		pull := moonTable[k].mass * (earthMonthHours / hours) * (earthMonthHours / hours)
		c.Moons = append(c.Moons, world.Moon{Days: math.Round(days*100) / 100, Hours: math.Round(hours*10) / 10,
			Size: moonTable[k].mass, Tide: math.Round(pull*1000) / 1000})
		c.Tide += pull
	}
	c.Tide = math.Round(c.Tide*1000) / 1000
	// The year in months: by the first moon where there is one, and in
	// twelve parts where there is none to count by.
	c.MonthDays = c.YearDays / 12
	if s.Moons > 0 {
		c.MonthDays = s.MonthDays
	}
	c.Months = max(1, int(c.YearDays/c.MonthDays))
	c.MonthDays = math.Round(c.MonthDays*100) / 100
	c.OddDays = math.Round((c.YearDays-float64(c.Months)*c.MonthDays)*100) / 100
	if c.OddDays < 0 {
		c.OddDays = 0
	}
	return c
}

// tides fills in the tidal range along the coasts and marks the tidal flats
// where nothing else lives yet. It returns how many cells became flats.
func tides(g *grid.Grid, out *world.Nature, er *world.Erosion, land []bool, pull float64) int {
	n := g.N
	sea := float64(er.SeaLevel)
	out.Tide = make([]float32, n)
	open := openTide * pull
	if open <= 0 {
		return 0
	}
	// The shore: land beside the sea. Around each, how much of the sea is
	// shelf and how much of everything is land.
	shore := make([]int32, 0, n/32)
	for i := 0; i < n; i++ {
		if !land[i] {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if er.Ocean[j] != 0 {
				shore = append(shore, int32(i))
				break
			}
		}
	}
	rangeAt := make([]float64, len(shore))
	seen := make([]int32, n) // the shore cell + 1 whose sweep last saw the cell
	var ring, next []int32
	for k, s := range shore {
		mark := int32(k + 1)
		seen[s] = mark
		ring = append(ring[:0], s)
		cells, dry, wet, shallow := 0, 0, 0, 0
		for d := 0; d <= tideRings && len(ring) > 0; d++ {
			next = next[:0]
			for _, i := range ring {
				cells++
				switch {
				case er.Ocean[i] != 0:
					wet++
					if sea-float64(er.Elevation[i]) <= shelfM {
						shallow++
					}
				default:
					dry++
				}
				for _, j := range g.Neighbors(int(i)) {
					if seen[j] != mark {
						seen[j] = mark
						next = append(next, j)
					}
				}
			}
			ring, next = next, ring
		}
		shelf := 0.0
		if wet > 0 {
			shelf = float64(shallow) / float64(wet)
		}
		// On a straight coast half of what lies around is land; in a bay more.
		bay := math.Max(0, float64(dry)/float64(cells)-0.5) * 2
		rangeAt[k] = math.Min(tideMax, open*(1+shelfGain*shelf+bayGain*bay*shelf))
	}
	// The tide of one bay is one tide: even it out along the shore.
	index := make(map[int32]int, len(shore))
	for k, s := range shore {
		index[s] = k
	}
	even := make([]float64, len(shore))
	for k, s := range shore {
		sum, count := rangeAt[k], 1.0
		for _, j := range g.Neighbors(int(s)) {
			if m, ok := index[j]; ok {
				sum, count = sum+rangeAt[m], count+1
			}
		}
		even[k] = sum / count
	}
	// Onto the map: the shore itself, and the sea within reach of it takes
	// the highest tide of the shores around.
	for i := range seen {
		seen[i] = 0
	}
	for k, s := range shore {
		out.Tide[s] = float32(even[k])
	}
	ring = append(ring[:0], shore...)
	for d := 0; d < tideRings && len(ring) > 0; d++ {
		next = next[:0]
		for _, i := range ring {
			for _, j := range g.Neighbors(int(i)) {
				if er.Ocean[j] == 0 {
					continue
				}
				if out.Tide[i] > out.Tide[j] {
					if out.Tide[j] == 0 {
						next = append(next, j)
					}
					out.Tide[j] = out.Tide[i]
				}
			}
		}
		ring, next = next, ring
	}
	// Tidal flats, where the tide runs far over nearly level ground.
	flats := 0
	for i := 0; i < n; i++ {
		t := float64(out.Tide[i])
		if t < flatTide || out.Eco[i] != world.EcoNone {
			continue
		}
		h := float64(er.Elevation[i]) - sea
		if (land[i] && h <= t/2) || (er.Ocean[i] != 0 && -h <= t) {
			out.Eco[i] = world.EcoTidalFlat
			flats++
		}
	}
	return flats
}

// shelfM is how deep a sea still counts as shelf, metres.
const shelfM = 200.0
