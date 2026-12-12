// Package weather makes the weather of a day from the climate. The climate
// says what a month is like at a place; the weather says what one day of it
// is like: whether it rains, how warm the afternoon gets, where the wind
// comes from. It is read from a few patterns that drift over the planet
// with its winds, so rain comes in spells and passes from one place to the
// next, and it is fitted to the climate, so a year of days adds up to the
// year the climate tells of. The same world has the same weather on the
// same day, every time it is asked.
package weather

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/noise"
	"planet/internal/par"
	"planet/internal/rng"
	"planet/internal/stages/climate"
	"planet/internal/world"
)

// The sky of a day, the values of the weather layer.
const (
	SkyNone uint8 = iota
	SkyClear
	SkyFair
	SkyCloudy
	SkyFog
	SkyShowers
	SkyRain
	SkyDownpour
	SkyThunder
	SkySleet
	SkySnow
	SkyBlizzard
	SkyGale
	SkyStorm
	SkyGreatStorm
)

// SkyDef is one row of the sky table as the UI needs it.
type SkyDef struct {
	ID    int    `json:"id"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// SkyTable lists the skies by id.
var SkyTable = []SkyDef{
	{int(SkyClear), "clear", "Clear", "#f4d35e"},
	{int(SkyFair), "fair", "Fair, some cloud", "#d9d7a8"},
	{int(SkyCloudy), "cloudy", "Overcast", "#a9b1ba"},
	{int(SkyFog), "fog", "Fog", "#c9c2d6"},
	{int(SkyShowers), "showers", "Showers", "#8fc1e3"},
	{int(SkyRain), "rain", "Rain", "#4f9fdc"},
	{int(SkyDownpour), "downpour", "Heavy rain", "#2a5fb0"},
	{int(SkyThunder), "thunder", "Thunderstorm", "#7a4fc2"},
	{int(SkySleet), "sleet", "Sleet", "#9fd3d0"},
	{int(SkySnow), "snow", "Snow", "#f2f6fa"},
	{int(SkyBlizzard), "blizzard", "Blizzard", "#b6c9e6"},
	{int(SkyGale), "gale", "Gale", "#e0a35a"},
	{int(SkyStorm), "storm", "Storm", "#c2553f"},
	{int(SkyGreatStorm), "greatstorm", "Great storm", "#8c1d40"},
}

// SkyKey and SkyName give a sky's key and its name; "" for none.
func SkyKey(id uint8) string {
	if id >= 1 && int(id) <= len(SkyTable) {
		return SkyTable[id-1].Key
	}
	return ""
}

func SkyName(id uint8) string {
	if id >= 1 && int(id) <= len(SkyTable) {
		return SkyTable[id-1].Name
	}
	return ""
}

// What the figures are fitted with.
const (
	months = 12
	// How many of a month's days are wet: none of them in a month without
	// rain, and never more than wetMost of them.
	wetBase, wetGain, wetHalfMM, wetMost = 0.02, 0.8, 90.0, 0.9
	// Cloud reaches further than rain: this many cloudy days to a wet one.
	cloudReach, cloudBase = 2.2, 0.08
	// The most a wet day brings, beside the mean of the month's wet days.
	wetTop = 0.995
	// A day's rain from which it is rain, and from which heavy rain, mm.
	rainMM, downpourMM = 2.5, 12.0
	// Thunder comes with a warm afternoon and plenty of rain.
	thunderC, thunderMM = 24.0, 8.0
	// Below sleetC the rain falls as sleet, below snowC as snow.
	snowC, sleetC = 0.5, 2.0
	blizzardMS    = 11.0
	// The wind from which a day is a gale, m/s, and the calm under which a
	// sail hangs slack.
	GaleMS, CalmMS = 17.0, 1.5
	// A great storm: where the hazards say cyclones pass, over warm water,
	// on the wettest of the wet days.
	cycloneRisk, cycloneC, cycloneFrom = 0.4, 22.0, 0.965
	cycloneMS, cycloneMoreMS           = 33.0, 16.0
	// How far a day's mean strays from the month's, °C: little on a coast
	// with an even year, much far inland where summer and winter lie apart.
	strayBase, strayPerC, strayMost, straySea = 1.2, 0.09, 6.0, 0.4
	// A clear day swings more than the month's mean, a wet one less.
	swingClear, swingCloud = 1.3, 0.75
	// Sea water freezes below this.
	SeaIceC = -2.0
	// The patterns drift with this share of the wind at the ground, and
	// never further than driftMost (radians) while they last.
	steer, driftMost = 0.6, 0.35
	// The storm adds wind: this much at the heart of the worst, m/s.
	stormWindMS = 15.0
	landWind    = 0.7
)

// Source is what the weather is read from. Ocean and Cyclone may be nil:
// then no sea freezes over and no great storm blows.
type Source struct {
	Seed    uint64
	Climate *world.Climate
	// Ocean is 1 on the sea, per cell; Cyclone the hazards' risk of cyclones.
	Ocean   []uint8
	Cyclone []float32
	// YearDays is the planet's own days in a year, DayHours the hours of one.
	YearDays float64
	DayHours float64
	RadiusKm float64

	// The patterns' own seeds, worked out once from Seed.
	seeds *[5]int64
}

// ready gives the source with its patterns' seeds worked out.
func (s Source) ready() Source {
	if s.seeds == nil {
		var seeds [5]int64
		for k, f := range patterns {
			seeds[k] = rng.Derive(s.Seed, f.label)
		}
		s.seeds = &seeds
	}
	return s
}

// OK says the climate has what the weather is made from: the twelve months.
func (s Source) OK() bool {
	c := s.Climate
	return c != nil && len(c.TempMonth) == months && len(c.PrecipMonth) == months && len(c.TempA) > 0 &&
		len(c.WindA[0]) == len(c.TempA) && len(c.WindB[0]) == len(c.TempA) && s.yearDays() >= 1
}

func (s Source) yearDays() float64 {
	if s.YearDays > 0 {
		return s.YearDays
	}
	return 365.25
}

func (s Source) dayHours() float64 {
	if s.DayHours > 0 {
		return s.DayHours
	}
	return 24
}

func (s Source) radiusKm() float64 {
	if s.RadiusKm > 0 {
		return s.RadiusKm
	}
	return geo.EarthRadiusKm
}

// Day is the weather of one day at one place.
type Day struct {
	// Day is the day of the clock, from 0: day 0 is the northern spring
	// equinox. Month is the month of the climate it falls in, 0 to 11.
	Day   int `json:"day"`
	Month int `json:"month"`
	// Sky is the day in a word, by its key, and SkyID the same as the
	// weather layer has it.
	Sky   string `json:"sky"`
	SkyID uint8  `json:"skyId"`
	// Cloud is how much of the sky is covered, 0 to 1.
	Cloud float64 `json:"cloud"`
	// HighC is the afternoon and LowC the cold before dawn, °C.
	HighC float64 `json:"highC"`
	LowC  float64 `json:"lowC"`
	// RainMM is what falls, as water, mm; Snow says it falls as snow.
	RainMM float64 `json:"rainMm"`
	Snow   bool    `json:"snow,omitempty"`
	// WindMS is the wind, m/s, and WindFrom where it blows from, in
	// degrees clockwise from north.
	WindMS   float64 `json:"windMs"`
	WindFrom float64 `json:"windFrom"`
	// Sea says the place is at sea, and Ice that the sea is frozen over.
	Sea bool `json:"sea,omitempty"`
	Ice bool `json:"ice,omitempty"`
}

// MeanC is the mean of the day, °C.
func (d Day) MeanC() float64 { return (d.HighC + d.LowC) / 2 }

// Foul says the day keeps a ship in harbour: a gale, a storm, or ice.
func (d Day) Foul() bool {
	return d.SkyID == SkyGale || d.SkyID == SkyStorm || d.SkyID == SkyGreatStorm || d.SkyID == SkyBlizzard || d.WindMS >= GaleMS || d.Ice
}

// ---- the drifting patterns ----------------------------------------------------

// pattern is one field of noise that drifts with the wind and is made anew
// every few days. Two layers of it are laid over each other, the one at its
// strongest while the other is replaced, so nothing ever jumps.
type pattern struct {
	label string
	freq  float64
	life  float64 // days a layer lasts
}

var (
	stormPattern = pattern{"weather/storm", 4.5, 5}
	tempPattern  = pattern{"weather/temp", 2.5, 9}
	windPattern  = pattern{"weather/wind", 6, 3}
	veerPattern  = pattern{"weather/veer", 3.5, 4}
	fogPattern   = pattern{"weather/fog", 9, 2}
	// In the order of their seeds in a source.
	patterns = [5]pattern{stormPattern, tempPattern, windPattern, veerPattern, fogPattern}
)

const (
	iStorm = iota
	iTemp
	iWind
	iVeer
	iFog
)

func (f pattern) layer(seed int64, index float64, p geo.Vec3) float64 {
	n := noise.New(seed + int64(index)*0x2545F4914F6CDD1D)
	return n.FBM(p, f.freq, 2, 2.1, 0.5)
}

// at is the pattern's value at a place and a time, in days; drift is how
// far the pattern moves in a day, as a vector along the ground in radians.
func (f pattern) at(seed int64, p, drift geo.Vec3, t float64) float64 {
	a := t / f.life
	k1 := math.Floor(a)
	ph1 := a - k1
	k2 := math.Floor(a + 0.5)
	ph2 := a + 0.5 - k2
	w1 := 1 - math.Abs(2*ph1-1)
	w2 := 1 - w1
	// A layer stands where it belongs when it is strongest, and has come
	// from upwind and goes on downwind either side of that.
	at := func(ph float64) geo.Vec3 { return p.Sub(drift.Scale((ph - 0.5) * f.life)).Norm() }
	v := 0.0
	if w1 > 0 {
		v += w1 * f.layer(seed, 2*k1, at(ph1))
	}
	if w2 > 0 {
		v += w2 * f.layer(seed, 2*k2+1, at(ph2))
	}
	return v / math.Sqrt(w1*w1+w2*w2)
}

// The spread of a pattern's values, measured once: its quantiles, to turn a
// value into its rank among all values (0 to 1), and its deviation.
var spread struct {
	once      sync.Once
	quantiles []float64
	sigma     float64
}

func measure() {
	const samples = 24000
	vals := make([]float64, samples)
	golden := math.Pi * (3 - math.Sqrt(5))
	sum := 0.0
	for i := range vals {
		z := 1 - 2*(float64(i)+0.5)/samples
		r := math.Sqrt(1 - z*z)
		p := geo.Vec3{X: r * math.Cos(golden*float64(i)), Y: r * math.Sin(golden*float64(i)), Z: z}
		// Every stage of a layer's life, in turn.
		t := float64(i%97) / 97 * stormPattern.life * 4
		vals[i] = stormPattern.at(0x5eed, p, geo.Vec3{}, t+float64(i/97))
		sum += vals[i] * vals[i]
	}
	spread.sigma = math.Sqrt(sum / samples)
	sort.Float64s(vals)
	const steps = 512
	spread.quantiles = make([]float64, steps+1)
	for k := range spread.quantiles {
		spread.quantiles[k] = vals[min(samples-1, k*(samples-1)/steps)]
	}
}

// rank turns a pattern's value into its place among all values: 0 for the
// lowest there is, 1 for the highest, and evenly spread between.
func rank(v float64) float64 {
	spread.once.Do(measure)
	q := spread.quantiles
	n := len(q) - 1
	i := sort.SearchFloat64s(q, v)
	switch {
	case i <= 0:
		return 0
	case i > n:
		return 1
	}
	lo, hi := q[i-1], q[i]
	t := 0.5
	if hi > lo {
		t = (v - lo) / (hi - lo)
	}
	return (float64(i-1) + t) / float64(n)
}

// bell turns a pattern's value into a figure with mean 0 and deviation 1,
// never further out than 2.5.
func bell(v float64) float64 {
	spread.once.Do(measure)
	return math.Max(-2.5, math.Min(2.5, v/spread.sigma))
}

// ---- a day -------------------------------------------------------------------

// between is where a moment of the year lies among the months: the two
// months whose middles it falls between, and how far it is from the first
// to the second. yearShare is the share of the year gone by, 0 to 1.
func between(yearShare float64) (m0, m1 int, t float64) {
	x := yearShare*months - 0.5
	f := math.Floor(x)
	m0 = ((int(f) % months) + months) % months
	return m0, (m0 + 1) % months, x - f
}

// MonthOf is the month of the climate a day of the clock falls in, 0 to 11.
func (s Source) MonthOf(day int) int {
	year := s.yearDays()
	share := math.Mod((float64(day)+0.5)/year, 1)
	if share < 0 {
		share++
	}
	return min(months-1, int(share*months))
}

// wetShare is the share of a month's days on which it rains, given the
// month's rain in mm.
func wetShare(monthMM float64) float64 {
	if monthMM <= 0 {
		return 0
	}
	return math.Min(wetMost, wetBase+wetGain*monthMM/(monthMM+wetHalfMM))
}

// At is the weather at a cell on a day of the clock.
func (s Source) At(cell int32, day int) Day {
	s = s.ready()
	c := s.Climate
	g := grid.Get(c.Level)
	p := g.Pos[cell]
	year := s.yearDays()
	t := float64(day) + 0.5
	share := math.Mod(t/year, 1)
	if share < 0 {
		share++
	}
	m0, m1, mt := between(share)
	lerp := func(a, b float32) float64 { return float64(a) + (float64(b)-float64(a))*mt }
	out := Day{Day: day, Month: min(months-1, int(share*months))}
	out.Sea = s.Ocean != nil && int(cell) < len(s.Ocean) && s.Ocean[cell] != 0

	mean := lerp(c.TempMonth[m0][cell], c.TempMonth[m1][cell])
	monthMM := math.Max(0, lerp(c.PrecipMonth[m0][cell], c.PrecipMonth[m1][cell]))
	swing := 0.0
	if int(cell) < len(c.Swing) {
		sw := climate.MonthSwing(c, cell)
		swing = sw[m0] + (sw[m1]-sw[m0])*mt
	}

	// The wind of the season: A blows through months 1 to 6.
	wa := 0.5 + 0.5*math.Cos(2*math.Pi*(share-1.0/3))
	east := float64(c.WindB[0][cell]) + (float64(c.WindA[0][cell])-float64(c.WindB[0][cell]))*wa
	north := float64(c.WindB[1][cell]) + (float64(c.WindA[1][cell])-float64(c.WindB[1][cell]))*wa
	ev, nv := geo.East(p), geo.North(p)
	// How far the patterns drift in a day, along the ground, in radians.
	perDay := 3.6 * s.dayHours() / s.radiusKm() * steer
	drift := ev.Scale(east * perDay).Add(nv.Scale(north * perDay))
	if far := drift.Len() * stormPattern.life / 2; far > driftMost {
		drift = drift.Scale(driftMost / far)
	}

	// Rain: the wettest days of the storm pattern are the wet days, as many
	// as the month has, and the deeper in, the more falls.
	u := rank(stormPattern.at(s.seeds[iStorm], p, drift, t))
	wet := wetShare(monthMM)
	depth := 0.0 // how far into the wet days this one lies, 0 to 1
	if wet > 0 && u > 1-wet {
		depth = math.Min(wetTop, (u-(1-wet))/wet)
		perWetDay := monthMM / (year / months * wet)
		out.RainMM = -perWetDay * math.Log(1-depth)
	}
	cloudy := math.Min(0.98, cloudReach*wet+cloudBase)
	switch {
	case out.RainMM > 0:
		out.Cloud = 1
	case u > 1-cloudy && cloudy > wet:
		out.Cloud = math.Min(1, (u-(1-cloudy))/(cloudy-wet))
	}

	// Warmth: the month's, and how far today strays from it.
	stray := math.Min(strayMost, strayBase+strayPerC*math.Max(0, float64(c.TempWarm[cell]-c.TempCold[cell])))
	if out.Sea {
		stray *= straySea
	}
	mean += stray * bell(tempPattern.at(s.seeds[iTemp], p, drift, t))
	swing *= swingClear - swingCloud*out.Cloud
	out.HighC, out.LowC = mean+swing/2, mean-swing/2
	out.Ice = out.Sea && mean < SeaIceC

	// Wind: the season's, stronger or slacker by the day, veering either
	// way, and whipped up where the storm is deep.
	base := math.Hypot(east, north)
	speed := base * (0.45 + 1.1*rank(windPattern.at(s.seeds[iWind], p, drift, t)))
	if storm := (u - 0.8) / 0.2; storm > 0 {
		blow := stormWindMS * storm * storm
		if !out.Sea {
			blow *= landWind
		}
		speed += blow
	}
	veer := 0.9 * bell(veerPattern.at(s.seeds[iVeer], p, drift, t)) / 2.5 * math.Pi / 2
	cos, sin := math.Cos(veer), math.Sin(veer)
	east, north = east*cos-north*sin, east*sin+north*cos
	great := s.Cyclone != nil && int(cell) < len(s.Cyclone) && float64(s.Cyclone[cell]) >= cycloneRisk &&
		mean >= cycloneC && depth >= cycloneFrom
	if great {
		speed = math.Max(speed, cycloneMS+cycloneMoreMS*(depth-cycloneFrom)/(1-cycloneFrom))
	}
	out.WindMS = speed
	if base > 1e-6 {
		from := math.Atan2(-east, -north) * 180 / math.Pi
		out.WindFrom = math.Mod(from+360, 360)
	}

	// The day in a word.
	out.Snow = out.RainMM > 0 && mean < snowC
	switch {
	case great:
		out.SkyID = SkyGreatStorm
	case out.Snow && (speed >= blizzardMS || out.RainMM >= downpourMM):
		out.SkyID = SkyBlizzard
	case out.Snow:
		out.SkyID = SkySnow
	case out.RainMM > 0 && speed >= GaleMS:
		out.SkyID = SkyStorm
	case speed >= GaleMS:
		out.SkyID = SkyGale
	case out.RainMM > 0 && mean < sleetC:
		out.SkyID = SkySleet
	case out.RainMM >= thunderMM && out.HighC >= thunderC:
		out.SkyID = SkyThunder
	case out.RainMM >= downpourMM:
		out.SkyID = SkyDownpour
	case out.RainMM >= rainMM:
		out.SkyID = SkyRain
	case out.RainMM > 0:
		out.SkyID = SkyShowers
	case out.Cloud >= 0.3 && speed < 3 && wet >= 0.25 && swing < 9 &&
		rank(fogPattern.at(s.seeds[iFog], p, geo.Vec3{}, t)) > 0.72:
		out.SkyID = SkyFog
	case out.Cloud >= 0.75:
		out.SkyID = SkyCloudy
	case out.Cloud >= 0.25:
		out.SkyID = SkyFair
	default:
		out.SkyID = SkyClear
	}
	out.Sky = SkyKey(out.SkyID)

	r1 := func(v float64) float64 { return math.Round(v*10) / 10 }
	out.Cloud = math.Round(out.Cloud*100) / 100
	rained := out.RainMM > 0
	out.HighC, out.LowC, out.RainMM, out.WindMS = r1(out.HighC), r1(out.LowC), r1(out.RainMM), r1(out.WindMS)
	if rained {
		out.RainMM = math.Max(0.1, out.RainMM)
	}
	out.WindFrom = math.Round(out.WindFrom)
	if out.WindFrom >= 360 {
		out.WindFrom = 0
	}
	return out
}

// Spell is the weather of a run of days at a cell, the first day first.
func (s Source) Spell(cell int32, from, days int) []Day {
	s = s.ready()
	out := make([]Day, days)
	for k := range out {
		out[k] = s.At(cell, from+k)
	}
	return out
}

// Layer is the sky of one day at every cell, as the weather layer draws it.
func (s Source) Layer(day int) []uint8 {
	s = s.ready()
	n := len(s.Climate.TempA)
	ids := make([]uint8, n)
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			ids[i] = s.At(int32(i), day).SkyID
		}
	})
	return ids
}

// ---- a year in a table ---------------------------------------------------------

// Seasons are the four quarters of the year, the first beginning at the
// northern spring equinox. They are named for the north; south of the
// equator the names are half a year out.
var Seasons = [4]string{"spring", "summer", "autumn", "winter"}

// SeasonName names a quarter of the year at a latitude, in degrees.
func SeasonName(quarter int, latDeg float64) string {
	if latDeg < 0 {
		quarter += 2
	}
	return Seasons[((quarter%4)+4)%4]
}

// Odds is how often each sky comes in one quarter of the year at a place:
// Share by sky id, adding up to 1, with the quarter's mean afternoon and
// night and the rain of its wettest day.
type Odds struct {
	Share   [SkyGreatStorm + 1]float64
	HighC   float64
	LowC    float64
	WorstMM float64
}

// Year counts the skies of one year at a cell, quarter by quarter, from
// every third day of it. The year is the clock's first; another year
// differs day by day and little in sum.
func (s Source) Year(cell int32) [4]Odds {
	s = s.ready()
	var out [4]Odds
	days := int(math.Round(s.yearDays()))
	var count [4]int
	for d := 0; d < days; d += 3 {
		w := s.At(cell, d)
		q := min(3, w.Month/3)
		out[q].Share[w.SkyID]++
		out[q].HighC += w.HighC
		out[q].LowC += w.LowC
		out[q].WorstMM = math.Max(out[q].WorstMM, w.RainMM)
		count[q]++
	}
	for q := range out {
		if count[q] == 0 {
			continue
		}
		n := float64(count[q])
		for id := range out[q].Share {
			out[q].Share[id] /= n
		}
		out[q].HighC, out[q].LowC = math.Round(out[q].HighC/n), math.Round(out[q].LowC/n)
	}
	return out
}

// Dice shares the faces of a die out among the skies of a quarter by how
// often each comes: a sky that comes on a third of the days gets a third of
// the faces. Every face has a sky, and a sky too rare for a face of its own
// is left to the one nearest it in kind. The faces are in the order of the
// sky table, the fairest first.
func (o Odds) Dice(faces int) []uint8 {
	type slot struct {
		id    uint8
		share float64
		n     int
	}
	var slots []slot
	for id := 1; id < len(o.Share); id++ {
		if o.Share[id] > 0 {
			slots = append(slots, slot{id: uint8(id), share: o.Share[id]})
		}
	}
	if len(slots) == 0 || faces < 1 {
		return nil
	}
	// The largest remainders get the faces left over.
	given := 0
	for i := range slots {
		slots[i].n = int(slots[i].share * float64(faces))
		given += slots[i].n
	}
	for given < faces {
		best, most := 0, -1.0
		for i, sl := range slots {
			if rest := sl.share*float64(faces) - float64(sl.n); rest > most {
				best, most = i, rest
			}
		}
		slots[best].n++
		slots[best].share = -1 // one more face at most
		given++
	}
	out := make([]uint8, 0, faces)
	for _, sl := range slots {
		for k := 0; k < sl.n; k++ {
			out = append(out, sl.id)
		}
	}
	return out
}

// skyWords are the skies as a table of weather words them.
var skyWords = [SkyGreatStorm + 1]string{"", "clear", "fair", "overcast", "fog", "showers", "rain", "heavy rain", "a thunderstorm",
	"sleet", "snow", "a blizzard", "a gale", "a storm", "a great storm"}

// SkyWord is a sky as a table of weather words it: "heavy rain", "a gale".
func SkyWord(id uint8) string {
	if int(id) < len(skyWords) {
		return skyWords[id]
	}
	return ""
}

// Line is a quarter's weather as a die to roll: "Spring (d6): 1–3 clear ·
// 4 fair · 5–6 rain; about 14 °C by day, 6 °C at night".
func (o Odds) Line(season string, faces int) string {
	dice := o.Dice(faces)
	if len(dice) == 0 {
		return ""
	}
	name := season
	if name != "" {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	var parts []string
	for from := 0; from < len(dice); {
		to := from
		for to+1 < len(dice) && dice[to+1] == dice[from] {
			to++
		}
		roll := strconv.Itoa(from + 1)
		if to > from {
			roll += "–" + strconv.Itoa(to+1)
		}
		parts = append(parts, roll+" "+SkyWord(dice[from]))
		from = to + 1
	}
	return fmt.Sprintf("%s (d%d): %s; about %.0f °C by day, %.0f °C at night", name, faces, strings.Join(parts, " · "), o.HighC, o.LowC)
}

// Table is the year's weather at a cell as four dice to roll, a quarter
// each, named for the seasons at the cell's latitude.
func (s Source) Table(cell int32, faces int) []string {
	_, lat := geo.LonLat(grid.Get(s.Climate.Level).Pos[cell])
	year := s.Year(cell)
	out := make([]string, 0, len(year))
	for q, o := range year {
		if line := o.Line(SeasonName(q, lat*180/math.Pi), faces); line != "" {
			out = append(out, line)
		}
	}
	return out
}
