// Package travel reads a journey off a finished world: the heights along the
// way from one town to another, what the way crosses, and how long the
// journey takes in each month of the year.
package travel

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/stages/climate"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

// How fast a traveller goes, and what holds one up.
const (
	// A day on a level road in fair weather, and a day at sea, km.
	RoadKmPerDay = 30.0
	SeaKmPerDay  = 150.0
	// A climb of this many metres per km halves the pace, and a descent of
	// dropHalves does.
	climbHalves, dropHalves = 40.0, 120.0
	// Frost slows a road, hard frost more, and a high road in the cold is
	// all but shut by snow.
	frostC, hardFrostC   = 0.0, -10.0
	frostPace, hardPace  = 0.6, 0.35
	passM, passC         = 1500.0, -5.0
	snowedPace           = 0.15
	wetMM, soakedMM      = 120.0, 250.0 // rain in the month
	wetPace, soakedPace  = 0.8, 0.6
	hotC, hotPace        = 32.0, 0.8
	iceC, icePace        = -2.0, 0.25 // sea ice
	stormRisk, stormC    = 0.4, 26.0  // the cyclone season
	stormPace            = 0.6
	galeC, galePace      = 5.0, 0.8 // the cold sea in its stormy months
	maxSamples           = 360
	maxCrossings         = 10
	topFromM             = 400.0 // the highest point is marked from here up
	nameWithinKm         = 80.0
	months               = 12
	closedShare          = 0.05 // of the way all but shut makes the journey "closed"
	noteShare            = 0.08 // of the days lost to one cause to be worth a note
	crossingGapKm        = 25.0
	defaultRiverM3s      = 300.0
	causeSnow, causeMud  = "snow", "mud"
	causeHeat, causeIce  = "heat", "sea ice"
	causeStorm, causeNil = "storms", ""
)

// Sample is one point along the way.
type Sample struct {
	Km      float64 `json:"km"`
	HeightM float64 `json:"h"` // above the sea; 0 at sea
	Biome   int     `json:"biome"`
	Sea     bool    `json:"sea,omitempty"`
	Lon     float64 `json:"lon"` // degrees
	Lat     float64 `json:"lat"`
}

// Kinds of mark along the way.
const (
	MarkTown  = "town"
	MarkTop   = "top"
	MarkRiver = "river"
)

// MarkBorder is the mark of a border crossed: its name is the country entered.
const MarkBorder = "border"

// Mark is something the way passes: a town, its highest point, a river.
type Mark struct {
	Km      float64 `json:"km"`
	Kind    string  `json:"kind"`
	Name    string  `json:"name"`
	HeightM float64 `json:"h"`
}

// Month is the journey in one month of the year.
type Month struct {
	Days float64 `json:"days"`
	// Note is what costs the most time in this month, "" for nothing much;
	// Closed says part of the way is all but shut.
	Note   string `json:"note,omitempty"`
	Closed bool   `json:"closed,omitempty"`
	// The afternoons and the nights along the way in this month, °C: DayC
	// and NightC are the means over the whole way, HotC the warmest afternoon
	// and ColdC the coldest night met anywhere on it. Only where the profile
	// says Nights.
	DayC   float64 `json:"dayC"`
	NightC float64 `json:"nightC"`
	HotC   float64 `json:"hotC"`
	ColdC  float64 `json:"coldC"`
}

// Crossing is a border the way crosses: out of one country and into another,
// on the road or by landing from a ship.
type Crossing struct {
	Km float64 `json:"km"`
	// From and To are country ids; From is 0 for a traveller who came out of
	// land no country holds.
	From     int     `json:"from"`
	To       int     `json:"to"`
	FromName string  `json:"fromName,omitempty"`
	ToName   string  `json:"toName"`
	Lon      float64 `json:"lon"` // degrees
	Lat      float64 `json:"lat"`
	// Sea says the traveller lands there from a ship.
	Sea bool `json:"sea,omitempty"`
	// Relation is how the country the journey began in stands to the one
	// entered: ally, friend, neutral, tense or rival; "" for home itself and
	// where the chronicle knows of no dealings.
	Relation string `json:"relation,omitempty"`
	// Disputed says the two countries quarrel over land along this border.
	Disputed bool `json:"disputed,omitempty"`
}

// Sailing is one sea leg of the way: where the ship is boarded and how long
// the traveller has been on the way by then, so the hour of the sailing can
// be set by the tide at the quay.
type Sailing struct {
	Km float64 `json:"km"`
	// Site is the port town's number, -1 for a harbour of no listed port.
	Site int     `json:"site"`
	Port string  `json:"port"`
	Lon  float64 `json:"lon"` // the harbour, degrees
	Lat  float64 `json:"lat"`
	// RangeM is the tide at the harbour at springs, from low water to high;
	// 0 where the tides are not worked out.
	RangeM float64 `json:"rangeM"`
	SeaKm  float64 `json:"seaKm"`
	// FairDays is the journey as far as the quay in fair weather, and Days
	// the same in each month; nil where the climate has no months.
	FairDays float64   `json:"fairDays"`
	Days     []float64 `json:"days,omitempty"`
}

// Profile is a journey between two towns.
type Profile struct {
	Found    bool     `json:"found"`
	Km       float64  `json:"km"`
	RoadKm   float64  `json:"roadKm"`
	SeaKm    float64  `json:"seaKm"`
	Samples  []Sample `json:"samples"`
	Marks    []Mark   `json:"marks"`
	ClimbM   float64  `json:"climbM"`
	DropM    float64  `json:"dropM"`
	HighestM float64  `json:"highestM"`
	// FairDays is the journey with nothing in the way but the hills.
	FairDays float64 `json:"fairDays"`
	// Months has twelve entries, the first the month after the northern
	// spring equinox; nil when the climate has no months. Best and Worst are
	// the quickest and the slowest of them.
	Months []Month `json:"months"`
	Best   int     `json:"best"`
	Worst  int     `json:"worst"`
	// Nights says the months carry the afternoons and nights along the way.
	Nights bool `json:"nights"`
	// Home is the country the journey begins in, 0 for none. Borders are
	// the borders crossed, in order, and Sailings the sea legs.
	Home     int        `json:"home"`
	Borders  []Crossing `json:"borders"`
	Sailings []Sailing  `json:"sailings"`
	// Avoided are the countries the way was told to keep out of.
	Avoided []int `json:"avoided,omitempty"`
}

// World is what a journey is read from. Nature may be nil.
type World struct {
	Countries *world.Countries
	Erosion   *world.Erosion
	Climate   *world.Climate
	Biomes    *world.Biomes
	Hydrology *world.Hydrology
	Nature    *world.Nature
	// Chronicle tells how the countries stand to each other; nil when it is
	// not written.
	Chronicle *world.Chronicle
	// RiverM3s is the flow from which a river is one worth marking.
	RiverM3s float64
	// Avoid are the ids of countries the way keeps out of, as far as it can.
	Avoid []int
}

// Between reads the journey from one town to another, given as sites.
func Between(w World, from, to int) (Profile, error) {
	co := w.Countries
	p := Profile{Samples: []Sample{}, Marks: []Mark{}, Borders: []Crossing{}, Sailings: []Sailing{}}
	route, err := countries.FindRouteAvoiding(co, from, to, w.Avoid)
	if err != nil {
		return p, err
	}
	p.Home = countries.SiteCountry(co, from)
	for _, id := range w.Avoid {
		if id >= 1 && id <= len(co.Table) && id != p.Home && id != countries.SiteCountry(co, to) {
			p.Avoided = append(p.Avoided, id)
		}
	}
	if !route.Found || route.Km <= 0 {
		return p, nil
	}
	p.Found, p.Km, p.RoadKm, p.SeaKm = true, route.Km, route.RoadKm, route.SeaKm
	g := grid.Get(co.Level)
	deg := math.Pi / 180
	sea := float64(w.Erosion.SeaLevel)
	step := math.Max(route.Km/maxSamples, 0.5*g.SpacingKm(co.RadiusKm))
	river := w.RiverM3s
	if river <= 0 {
		river = defaultRiverM3s
	}

	// Walk the legs, a sample every step.
	cells := []int32{}
	at := 0.0
	add := func(v geo.Vec3, km float64, onSea bool) {
		cell := g.Nearest(v)
		lon, lat := geo.LonLat(v)
		s := Sample{Km: math.Round(km*10) / 10, Sea: onSea, Lon: math.Round(lon/deg*1000) / 1000, Lat: math.Round(lat/deg*1000) / 1000}
		if !onSea {
			s.HeightM = math.Round(math.Max(0, float64(w.Erosion.Elevation[cell])-sea))
		}
		if w.Biomes != nil && int(cell) < len(w.Biomes.Biome) {
			s.Biome = int(w.Biomes.Biome[cell])
		}
		p.Samples = append(p.Samples, s)
		cells = append(cells, cell)
	}
	// The sample each sea leg starts at, by its place among the sailings.
	boards := map[int]int{}
	for _, leg := range route.Legs {
		onSea := leg.Mode == countries.ModeSea
		if onSea && len(leg.Points) >= 2 {
			boards[max(0, len(p.Samples)-1)] = len(p.Sailings)
			p.Sailings = append(p.Sailings, w.sailing(g, leg))
		}
		for k := 1; k < len(leg.Points); k++ {
			a := geo.FromLonLat(leg.Points[k-1][0]*deg, leg.Points[k-1][1]*deg)
			b := geo.FromLonLat(leg.Points[k][0]*deg, leg.Points[k][1]*deg)
			km := geo.Dist(a, b) * co.RadiusKm
			if len(p.Samples) == 0 {
				add(a, 0, onSea)
			}
			n := max(1, int(math.Ceil(km/step)))
			for j := 1; j <= n; j++ {
				t := float64(j) / float64(n)
				add(a.Scale(1-t).Add(b.Scale(t)).Norm(), at+km*t, onSea)
			}
			at += km
		}
	}
	if len(p.Samples) < 2 {
		p.Found = false
		return p, nil
	}
	// The legs' own lengths are the route's; the samples are stretched to them.
	if last := p.Samples[len(p.Samples)-1].Km; last > 0 {
		for i := range p.Samples {
			p.Samples[i].Km = math.Round(p.Samples[i].Km*route.Km/last*10) / 10
		}
	}
	for at, k := range boards {
		p.Sailings[k].Km = p.Samples[at].Km
	}
	p.Borders = w.crossings(p, cells)

	// Heights: the climbs and the top.
	top := 0
	for i := 1; i < len(p.Samples); i++ {
		d := p.Samples[i].HeightM - p.Samples[i-1].HeightM
		if d > 0 {
			p.ClimbM += d
		} else {
			p.DropM -= d
		}
		if p.Samples[i].HeightM > p.Samples[top].HeightM {
			top = i
		}
	}
	p.HighestM = p.Samples[top].HeightM

	// What the way passes.
	sites := countries.Sites(co)
	townName := func(site int) (string, int32) {
		switch {
		case site < 0 || site >= sites:
			return "", -1
		case site < len(co.Table):
			return co.Table[site].CapitalName, co.Table[site].Capital
		}
		c := co.Cities[site-len(co.Table)]
		return c.Name, c.Cell
	}
	nearestSample := func(v geo.Vec3) int {
		best, near := 0, -2.0
		for i, c := range cells {
			if d := g.Pos[c].Dot(v); d > near {
				best, near = i, d
			}
		}
		return best
	}
	for _, site := range append(append([]int{from}, route.Via...), to) {
		name, cell := townName(site)
		if name == "" {
			continue
		}
		i := 0
		switch site {
		case from:
		case to:
			i = len(p.Samples) - 1
		default:
			i = nearestSample(g.Pos[cell])
		}
		p.Marks = append(p.Marks, Mark{Km: p.Samples[i].Km, Kind: MarkTown, Name: name, HeightM: p.Samples[i].HeightM})
	}
	// The borders after the towns, so a town on a border is marked first.
	for _, b := range p.Borders {
		p.Marks = append(p.Marks, Mark{Km: b.Km, Kind: MarkBorder, Name: b.ToName, HeightM: p.Samples[nearestKm(p.Samples, b.Km)].HeightM})
	}
	if p.HighestM >= topFromM && top > 0 && top < len(p.Samples)-1 {
		name, near := "", nameWithinKm
		for _, s := range co.Sights {
			if s.Kind != world.SightPass && s.Kind != world.SightPeak && s.Kind != world.SightVolcano {
				continue
			}
			if km := geo.Dist(g.Pos[s.Cell], g.Pos[cells[top]]) * co.RadiusKm; km < near {
				name, near = s.Name, km
			}
		}
		p.Marks = append(p.Marks, Mark{Km: p.Samples[top].Km, Kind: MarkTop, Name: name, HeightM: p.HighestM})
	}
	if hy := w.Hydrology; hy != nil {
		type crossing struct {
			i    int
			flow float64
		}
		var found []crossing
		wet := -9 // the last sample that stood in a river
		for i, c := range cells {
			if i == 0 || i == len(cells)-1 || p.Samples[i].Sea || int(c) >= len(hy.Discharge) || float64(hy.Discharge[c]) < river {
				continue
			}
			flow := float64(hy.Discharge[c])
			// A road that follows a river crosses it once: a run of wet
			// samples, or wet samples close together, count once, at the fullest.
			if n := len(found); n > 0 && (i-wet <= 2 || p.Samples[i].Km-p.Samples[wet].Km < crossingGapKm) {
				if flow > found[n-1].flow {
					found[n-1] = crossing{i, flow}
				}
				wet = i
				continue
			}
			wet = i
			found = append(found, crossing{i, flow})
		}
		sort.SliceStable(found, func(a, b int) bool { return found[a].flow > found[b].flow })
		found = found[:min(len(found), maxCrossings)]
		sort.Slice(found, func(a, b int) bool { return found[a].i < found[b].i })
		for _, f := range found {
			name, near := "", nameWithinKm
			for _, ft := range co.Features {
				if ft.Kind != world.PlaceRiver {
					continue
				}
				for _, pt := range ft.Path {
					v := geo.FromLonLat(pt[0]*deg, pt[1]*deg)
					if km := geo.Dist(v, g.Pos[cells[f.i]]) * co.RadiusKm; km < near {
						name, near = ft.Name, km
					}
				}
			}
			// The same river met again further on is not marked twice in a row.
			if n := len(p.Marks); name != "" && n > 0 && p.Marks[n-1].Kind == MarkRiver && p.Marks[n-1].Name == name {
				continue
			}
			p.Marks = append(p.Marks, Mark{Km: p.Samples[f.i].Km, Kind: MarkRiver, Name: name, HeightM: p.Samples[f.i].HeightM})
		}
	}
	// In order along the way. A border reached at the very end comes before
	// the town the journey ends in, so the first and the last mark are towns.
	sort.SliceStable(p.Marks, func(a, b int) bool {
		ma, mb := p.Marks[a], p.Marks[b]
		if ma.Km != mb.Km {
			return ma.Km < mb.Km
		}
		return ma.Km > 0 && ma.Kind == MarkBorder && mb.Kind != MarkBorder
	})

	// The days: in fair weather, and month by month.
	cl := w.Climate
	seasons := cl != nil && len(cl.TempMonth) == months && len(cl.PrecipMonth) == months && cl.Level == co.Level
	if seasons {
		p.Months = make([]Month, months)
	}
	lost := make([]map[string]float64, months)
	shut := make([]float64, months)
	for m := range lost {
		lost[m] = map[string]float64{}
	}
	// The afternoons and the nights: the month's mean and half its daily
	// swing either side of it, weighed by the km.
	p.Nights = seasons && len(cl.Swing) == len(cl.TempMonth[0])
	var daySum, nightSum [months]float64
	nightKm := 0.0
	for m := 0; m < months && p.Nights; m++ {
		p.Months[m].HotC, p.Months[m].ColdC = math.Inf(-1), math.Inf(1)
	}
	for i := 1; i < len(p.Samples); i++ {
		// A ship is boarded here: how long the way to the quay has been.
		if k, ok := boards[i-1]; ok {
			s := &p.Sailings[k]
			s.FairDays = math.Round(p.FairDays*100) / 100
			if seasons {
				s.Days = make([]float64, months)
				for m := range s.Days {
					s.Days[m] = math.Round(p.Months[m].Days*100) / 100
				}
			}
		}
		a, b := p.Samples[i-1], p.Samples[i]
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
		fair := km / pace
		p.FairDays += fair
		if !seasons {
			continue
		}
		cell := cells[i]
		var swing [months]float64
		if p.Nights {
			swing = climate.MonthSwing(cl, cell)
			nightKm += km
		}
		for m := 0; m < months; m++ {
			temp, rain := float64(cl.TempMonth[m][cell]), math.Max(0, float64(cl.PrecipMonth[m][cell]))
			if p.Nights {
				day, night := temp+swing[m]/2, temp-swing[m]/2
				daySum[m] += km * day
				nightSum[m] += km * night
				p.Months[m].HotC, p.Months[m].ColdC = math.Max(p.Months[m].HotC, day), math.Min(p.Months[m].ColdC, night)
			}
			slow, cause, closed := 1.0, causeNil, false
			if onSea {
				switch {
				case temp < iceC:
					slow, cause, closed = icePace, causeIce, true
				case w.Nature != nil && int(cell) < len(w.Nature.Cyclone) && float64(w.Nature.Cyclone[cell]) >= stormRisk && temp >= stormC:
					slow, cause = stormPace, causeStorm
				case temp < galeC:
					slow, cause = galePace, causeStorm
				}
			} else {
				switch {
				case temp < passC && b.HeightM >= passM:
					slow, cause, closed = snowedPace, causeSnow, true
				case temp < hardFrostC:
					slow, cause = hardPace, causeSnow
				case temp < frostC:
					slow, cause = frostPace, causeSnow
				case rain >= soakedMM:
					slow, cause = soakedPace, causeMud
				case rain >= wetMM:
					slow, cause = wetPace, causeMud
				case temp >= hotC:
					slow, cause = hotPace, causeHeat
				}
			}
			days := fair / slow
			p.Months[m].Days += days
			if cause != causeNil {
				lost[m][cause] += days - fair
			}
			if closed {
				shut[m] += km
			}
		}
	}
	p.FairDays = math.Round(p.FairDays*10) / 10
	for m := range p.Months {
		mo := &p.Months[m]
		worst := 0.0
		for _, cause := range []string{causeSnow, causeIce, causeStorm, causeMud, causeHeat} {
			if v := lost[m][cause]; v > worst && v >= noteShare*mo.Days {
				mo.Note, worst = cause, v
			}
		}
		mo.Closed = shut[m] >= closedShare*p.Km
		if mo.Closed && mo.Note == "" {
			// A pass shut by snow is the month's trouble even on a way so
			// long that the days lost there are a small share of it.
			mo.Note = causeSnow
		}
		mo.Days = math.Round(mo.Days*10) / 10
		if p.Nights && nightKm > 0 {
			mo.DayC, mo.NightC = math.Round(daySum[m]/nightKm*10)/10, math.Round(nightSum[m]/nightKm*10)/10
			mo.HotC, mo.ColdC = math.Round(mo.HotC*10)/10, math.Round(mo.ColdC*10)/10
		} else {
			mo.HotC, mo.ColdC = 0, 0
		}
		if mo.Days < p.Months[p.Best].Days {
			p.Best = m
		}
		if mo.Days > p.Months[p.Worst].Days {
			p.Worst = m
		}
	}
	p.ClimbM, p.DropM = math.Round(p.ClimbM), math.Round(p.DropM)
	return p, nil
}

// nearestKm is the sample nearest a distance along the way.
func nearestKm(samples []Sample, km float64) int {
	i := sort.Search(len(samples), func(k int) bool { return samples[k].Km >= km })
	if i >= len(samples) {
		return len(samples) - 1
	}
	if i > 0 && km-samples[i-1].Km < samples[i].Km-km {
		return i - 1
	}
	return i
}

// sailing reads where a sea leg begins: the port whose harbour it leaves
// from, and how far the tide moves there.
func (w World) sailing(g *grid.Grid, leg countries.Leg) Sailing {
	co := w.Countries
	deg := math.Pi / 180
	start := geo.FromLonLat(leg.Points[0][0]*deg, leg.Points[0][1]*deg)
	s := Sailing{Site: -1, SeaKm: leg.Km, Lon: math.Round(leg.Points[0][0]*1000) / 1000, Lat: math.Round(leg.Points[0][1]*1000) / 1000}
	// The harbour the lane starts at: the nearest one, within a few cells.
	near := 3 * g.Spacing
	cell := int32(-1)
	for _, port := range co.Ports {
		if d := geo.Dist(g.Pos[port.Cell], start); d < near {
			near, cell = d, port.Cell
			s.Site, s.Lon, s.Lat = port.Site, math.Round(port.Lon*1000)/1000, math.Round(port.Lat*1000)/1000
		}
	}
	switch n := len(co.Table); {
	case s.Site >= 0 && s.Site < n:
		s.Port = co.Table[s.Site].CapitalName
	case s.Site >= n && s.Site < n+len(co.Cities):
		s.Port = co.Cities[s.Site-n].Name
	}
	if w.Nature != nil && cell >= 0 && int(cell) < len(w.Nature.Tide) {
		s.RangeM = math.Round(float64(w.Nature.Tide[cell])*10) / 10
	}
	return s
}

// crossings finds the borders along the way: wherever the traveller stands
// in another country than the last one stood in. A border the road runs
// along is crossed once, not at every cell that falls on its far side, so a
// country counts from two samples in a row, and land no country holds is no
// border.
func (w World) crossings(p Profile, cells []int32) []Crossing {
	co := w.Countries
	out := []Crossing{}
	if len(co.Country) == 0 {
		return out
	}
	// Where the sample stands: a country id, or 0 at sea and on land no country holds.
	at := func(i int) int {
		if p.Samples[i].Sea || int(cells[i]) >= len(co.Country) {
			return 0
		}
		if id := int(co.Country[cells[i]]); id >= 1 && id <= len(co.Table) {
			return id
		}
		return 0
	}
	name := func(id int) string {
		if id >= 1 && id <= len(co.Table) {
			return co.Table[id-1].Name
		}
		return ""
	}
	relation := map[[2]int]string{}
	disputed := map[[2]int]bool{}
	if ch := w.Chronicle; ch != nil {
		for _, r := range ch.Diplomacy.Relations {
			relation[[2]int{r.A, r.B}] = r.Kind
		}
		for _, d := range ch.Diplomacy.Disputes {
			disputed[[2]int{min(d.Holder, d.Claimant), max(d.Holder, d.Claimant)}] = true
		}
	}
	last, sailed := p.Home, false
	n := len(p.Samples)
	for i := 0; i < n; i++ {
		if p.Samples[i].Sea {
			sailed = true
			continue
		}
		id := at(i)
		if id == 0 || id == last {
			if id == last {
				sailed = false
			}
			continue
		}
		// It holds: the next sample on land is in it too, or the way ends here.
		next := i + 1
		for next < n && !p.Samples[next].Sea && at(next) == 0 {
			next++
		}
		if next < n && !p.Samples[next].Sea && at(next) != id {
			continue
		}
		c := Crossing{Km: p.Samples[i].Km, From: last, To: id, FromName: name(last), ToName: name(id), Lon: p.Samples[i].Lon, Lat: p.Samples[i].Lat, Sea: sailed}
		if id != p.Home && p.Home > 0 {
			c.Relation = relation[[2]int{min(p.Home, id), max(p.Home, id)}]
		}
		if last > 0 {
			c.Disputed = disputed[[2]int{min(last, id), max(last, id)}]
		}
		out = append(out, c)
		last, sailed = id, false
	}
	return out
}
