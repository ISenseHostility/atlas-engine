package world

import (
	"encoding/binary"
	"io"
)

// Holder is one state's hold on a town: from when to when, in years ago.
// ToYearsAgo is 0 for a hold that lasts to the present.
type Holder struct {
	Polity       int    `json:"polity"`
	Name         string `json:"name"`
	FromYearsAgo int    `json:"fromYearsAgo"`
	ToYearsAgo   int    `json:"toYearsAgo"`
}

// Kinds of origin of a present country.
const (
	OriginDawn     = "dawn"     // one of the first states
	OriginRise     = "rise"     // rose on land no state held
	OriginSplit    = "split"    // broke away from another state
	OriginCollapse = "collapse" // came out of the fall of an empire
)

// LineageEvent is one event of the history that concerns a country.
type LineageEvent struct {
	Era      int     `json:"era"`
	YearsAgo int     `json:"yearsAgo"`
	Kind     string  `json:"kind"`
	Text     string  `json:"text"`
	Lon      float64 `json:"lon"`
	Lat      float64 `json:"lat"`
}

// Lineage is how one of today's countries came to be.
type Lineage struct {
	Country int `json:"country"`
	// FoundedYearsAgo is when it first held land; Origin how it began, and
	// Parent the polity it came out of (0 for none).
	FoundedYearsAgo int    `json:"foundedYearsAgo"`
	Origin          string `json:"origin"`
	Parent          int    `json:"parent"`
	ParentName      string `json:"parentName,omitempty"`
	// Seat is who has held its capital, the oldest first.
	Seat []Holder `json:"seat"`
	// Rulers are the other states that have held its land, most first.
	Rulers []string `json:"rulers"`
	// PeakPct is the largest share of all the land it ever held, PeakYearsAgo
	// when, and NowPct what it holds today.
	PeakPct      float64 `json:"peakPct"`
	PeakYearsAgo int     `json:"peakYearsAgo"`
	NowPct       float64 `json:"nowPct"`
	// Text tells it in a few sentences; Events are the history's events
	// that name it, the oldest first.
	Text   string         `json:"text"`
	Events []LineageEvent `json:"events"`
}

// TownPast is what a town has been through. Towns are the history's
// provinces, in the same order.
type TownPast struct {
	Name    string  `json:"name"`
	Lon     float64 `json:"lon"`
	Lat     float64 `json:"lat"`
	Country int     `json:"country"`
	// FoundedYearsAgo is when it first came under a state; Ancient says it
	// stood when the chronicle begins.
	FoundedYearsAgo int      `json:"foundedYearsAgo"`
	Ancient         bool     `json:"ancient,omitempty"`
	Holders         []Holder `json:"holders"`
	// SeatOf names the states now gone that had their seat here.
	SeatOf []string `json:"seatOf,omitempty"`
	// Disasters are indices into the chronicle's disasters, and Holy the
	// faith whose holy city it is (0 for none).
	Disasters []int  `json:"disasters,omitempty"`
	Holy      int    `json:"holy,omitempty"`
	Text      string `json:"text"`
	// Storied ranks the towns by how much has happened to them.
	Storied float64 `json:"storied"`
}

// Kinds of disaster.
const (
	DisasterEruption   = "eruption"
	DisasterEarthquake = "earthquake"
	DisasterFlood      = "flood"
	DisasterStorm      = "storm"
	DisasterPlague     = "plague"
	DisasterFamine     = "famine"
)

// DisasterKinds lists the kinds in a fixed order.
var DisasterKinds = []string{DisasterEruption, DisasterEarthquake, DisasterFlood, DisasterStorm, DisasterPlague, DisasterFamine}

// Disaster is one calamity of the past. It struck between the era before
// Era and Era itself, and is told with that era's events.
type Disaster struct {
	Kind     string  `json:"kind"`
	Era      int     `json:"era"`
	YearsAgo int     `json:"yearsAgo"`
	Province int     `json:"province"`
	Town     string  `json:"town"`
	Lon      float64 `json:"lon"`
	Lat      float64 `json:"lat"`
	Polity   int     `json:"polity"` // who held the town then, 0 for no state
	Severity float64 `json:"severity"`
	// Reached are the other provinces a plague or a famine spread to.
	Reached []int  `json:"reached,omitempty"`
	Text    string `json:"text"`
	// Ruin is the index of the ruin it left, -1 for none.
	Ruin int `json:"ruin"`
}

// Kinds of ruin.
const (
	RuinSeat     = "seat"     // the court of a state that is gone
	RuinDisaster = "disaster" // a town left after a calamity
)

// Ruin is a place people once lived and left.
type Ruin struct {
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	Cell     int32   `json:"-"`
	Lon      float64 `json:"lon"`
	Lat      float64 `json:"lat"`
	Province int     `json:"province"`
	YearsAgo int     `json:"yearsAgo"` // when it was left
	Note     string  `json:"note"`
}

// Kinds of holy place: a city, or a kind of sight.
const HolyCity = "city"

// HolyPlace is a place a faith holds sacred.
type HolyPlace struct {
	Faith int     `json:"faith"`
	Kind  string  `json:"kind"`
	Name  string  `json:"name"`
	Lon   float64 `json:"lon"`
	Lat   float64 `json:"lat"`
	// Province is the province it lies in, -1 for none; Site the town's
	// number for the route finder, -1 for a place that is no town.
	Province int    `json:"province"`
	Site     int    `json:"site"`
	Note     string `json:"note"`
	// Lost says the land around it now holds another faith.
	Lost bool `json:"lost,omitempty"`
}

// PilgrimRoute is the way the faithful of one town take to their holy city.
type PilgrimRoute struct {
	Faith  int          `json:"faith"`
	From   string       `json:"from"`
	To     string       `json:"to"`
	Km     float64      `json:"km"`
	SeaKm  float64      `json:"seaKm"`
	Points [][2]float32 `json:"points"` // lon°, lat°
}

// MonthName is one month of a people's calendar.
type MonthName struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
}

// CultureMonths are the months as one culture names them; Culture is 0 on a
// world without cultures. Months past the last name are only numbered.
type CultureMonths struct {
	Culture int         `json:"culture"`
	Names   []MonthName `json:"names"`
}

// PortTide is how far the sea rises and falls at a harbour.
type PortTide struct {
	Site   int     `json:"site"`
	Name   string  `json:"name"`
	Lon    float64 `json:"lon"`
	Lat    float64 `json:"lat"`
	RangeM float64 `json:"rangeM"`
}

type ChronicleStats struct {
	Disasters map[string]int `json:"disasters"`
	Ruins     int            `json:"ruins"`
	Holy      int            `json:"holy"`
	Routes    int            `json:"routes"`
	// The town that changed hands most often, and how often.
	MostTaken      string `json:"mostTaken"`
	MostTakenTimes int    `json:"mostTakenTimes"`
	// The oldest of today's countries, and its age in years.
	Oldest      string `json:"oldest"`
	OldestYears int    `json:"oldestYears"`
}

// Chronicle ties the history to the present map: where each country comes
// from, what each town has been through, the disasters and the ruins, the
// faiths' holy places and the ways to them, and how each people counts the
// months. It is the last stage and feeds no other.
type Chronicle struct {
	Level     int
	Lineage   []Lineage // by country id - 1
	Towns     []TownPast
	Disasters []Disaster
	Ruins     []Ruin
	Holy      []HolyPlace
	Routes    []PilgrimRoute
	Months    []CultureMonths
	Tides     []PortTide
	Stats     ChronicleStats
}

func (o *Chronicle) SizeBytes() int64 {
	n := int64(len(o.Lineage))*512 + int64(len(o.Towns))*384 + int64(len(o.Disasters))*256 +
		int64(len(o.Ruins)+len(o.Holy))*160 + int64(len(o.Months))*1024 + int64(len(o.Tides))*64
	for _, r := range o.Routes {
		n += int64(len(r.Points))*8 + 96
	}
	return n
}

func (o *Chronicle) HashTo(w io.Writer) {
	for _, l := range o.Lineage {
		binary.Write(w, binary.LittleEndian, []int32{int32(l.FoundedYearsAgo), int32(l.Parent), int32(l.PeakYearsAgo), int32(len(l.Events))})
		io.WriteString(w, l.Origin+"\n"+l.Text+"\n")
	}
	for _, t := range o.Towns {
		binary.Write(w, binary.LittleEndian, []int32{int32(t.FoundedYearsAgo), int32(len(t.Holders)), int32(t.Holy)})
		io.WriteString(w, t.Text+"\n")
	}
	for _, d := range o.Disasters {
		binary.Write(w, binary.LittleEndian, []int32{int32(d.Era), int32(d.YearsAgo), int32(d.Province), int32(d.Polity), int32(d.Ruin)})
		binary.Write(w, binary.LittleEndian, d.Severity)
		io.WriteString(w, d.Kind+"\n"+d.Text+"\n")
	}
	for _, r := range o.Ruins {
		binary.Write(w, binary.LittleEndian, []int32{r.Cell, int32(r.Province), int32(r.YearsAgo)})
		io.WriteString(w, r.Kind+"\n"+r.Name+"\n"+r.Note+"\n")
	}
	for _, p := range o.Holy {
		binary.Write(w, binary.LittleEndian, []int32{int32(p.Faith), int32(p.Province), int32(p.Site)})
		io.WriteString(w, p.Kind+"\n"+p.Name+"\n"+p.Note+"\n")
	}
	for _, r := range o.Routes {
		binary.Write(w, binary.LittleEndian, int32(r.Faith))
		binary.Write(w, binary.LittleEndian, r.Points)
		io.WriteString(w, r.From+"\n"+r.To+"\n")
	}
	for _, m := range o.Months {
		for _, name := range m.Names {
			io.WriteString(w, name.Name+"\n"+name.Meaning+"\n")
		}
	}
	for _, t := range o.Tides {
		binary.Write(w, binary.LittleEndian, int32(t.Site))
		binary.Write(w, binary.LittleEndian, t.RangeM)
	}
}
