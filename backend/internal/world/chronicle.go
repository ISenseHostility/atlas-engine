package world

import (
	"encoding/binary"
	"io"
	"strings"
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
	// People live in it today; PeakPeople is the most it ever held and
	// PeakYearsAgo when, 0 for a town that is at its largest now.
	People       float64 `json:"people"`
	PeakPeople   float64 `json:"peakPeople"`
	PeakYearsAgo int     `json:"peakYearsAgo"`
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
	Reached []int `json:"reached,omitempty"`
	// Outcome is what the disaster brought on the state it struck, "" for
	// nothing: "conquest" (it fell to Other), "split" (Other broke away
	// from it), "war" (it lost the town Taken to Other) or "collapse" (the
	// empire fell apart).
	Outcome string `json:"outcome,omitempty"`
	Other   int    `json:"other,omitempty"`
	Taken   string `json:"taken,omitempty"`
	Text    string `json:"text"`
	// Ruin is the index of the ruin it left, -1 for none.
	Ruin int `json:"ruin"`
}

// Kinds of ruin.
const (
	RuinSeat     = "seat"     // the court of a state that is gone
	RuinDisaster = "disaster" // a town left after a calamity
	RuinTown     = "town"     // a town of the past that did not last
	RuinMine     = "mine"     // a mining town whose mine gave out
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
	// People is the most a lost town held, 0 for a ruin that was no town.
	People float64 `json:"people,omitempty"`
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

// How two countries stand to each other.
const (
	RelationAlly    = "ally"
	RelationFriend  = "friend"
	RelationNeutral = "neutral"
	RelationTense   = "tense"
	RelationRival   = "rival"
)

// Relation is how two countries of today stand to each other. Only pairs
// that have dealings are listed: neighbours, trading partners, and those
// with a shared past or a quarrel.
type Relation struct {
	A int `json:"a"` // country ids, A below B
	B int `json:"b"`
	// Score runs from -100, sworn enemies, to 100, the closest of allies.
	Score int    `json:"score"`
	Kind  string `json:"kind"`
	// Why gives the reasons that weigh most, the weightiest first.
	Why []string `json:"why"`
}

// Dispute is land one country holds and another claims.
type Dispute struct {
	// ID is its value in the diplomacy layer, 0 for one the layer has no room for.
	ID        int   `json:"id"`
	Holder    int   `json:"holder"`
	Claimant  int   `json:"claimant"`
	Provinces []int `json:"provinces"`
	// Name is the largest town on the disputed land, and Lon, Lat where it lies.
	Name    string  `json:"name"`
	Lon     float64 `json:"lon"`
	Lat     float64 `json:"lat"`
	AreaKm2 float64 `json:"areaKm2"`
	People  float64 `json:"people"`
	// Deposit names the mine, coalfield or saltworks it is about, "" for none.
	Deposit string `json:"deposit,omitempty"`
	Reason  string `json:"reason"`
}

// Bloc is a group of allies.
type Bloc struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Members []int  `json:"members"` // country ids, the most populous first
}

// CountryDiplomacy is where one country stands: its bloc (0 for none), its
// allies and its rivals, the closest and the bitterest first.
type CountryDiplomacy struct {
	ID     int    `json:"id"`
	Bloc   int    `json:"bloc"`
	Allies []int  `json:"allies"`
	Rivals []int  `json:"rivals"`
	Text   string `json:"text"`
}

// Diplomacy is how the countries of today stand to each other.
type Diplomacy struct {
	Relations []Relation         `json:"relations"`
	Disputes  []Dispute          `json:"disputes"`
	Blocs     []Bloc             `json:"blocs"`
	Countries []CountryDiplomacy `json:"countries"` // by country id - 1
}

// TongueShare is one language's share of a country's people.
type TongueShare struct {
	Culture int     `json:"culture"`
	People  float64 `json:"people"`
	Pct     float64 `json:"pct"`
	// Dialect is the id of the dialect of it spoken there, 0 for none.
	Dialect int `json:"dialect"`
}

// CountryTongues is what is spoken in one country: the languages with their
// share of its people, the most spoken first.
type CountryTongues struct {
	ID        int           `json:"id"`
	Languages []TongueShare `json:"languages"`
	Text      string        `json:"text"`
}

// Minority is a piece of a country where another language than the
// country's own is spoken.
type Minority struct {
	Name    string  `json:"name"`
	Cell    int32   `json:"-"`
	Lon     float64 `json:"lon"`
	Lat     float64 `json:"lat"`
	Country int     `json:"country"`
	Culture int     `json:"culture"`
	AreaKm2 float64 `json:"areaKm2"`
	People  float64 `json:"people"`
	// Pct is its share of the country's people.
	Pct float64 `json:"pct"`
	// Kin is the largest country where the language is the country's own, 0 for none.
	Kin  int    `json:"kin,omitempty"`
	Note string `json:"note"`
}

// DialectWord is a word a dialect says differently.
type DialectWord struct {
	Means    string `json:"means"`
	Standard string `json:"standard"`
	Local    string `json:"local"`
}

// Dialect is a language as it is spoken in one country.
type Dialect struct {
	ID       int     `json:"id"` // its value in the dialect layer, 1…254
	Culture  int     `json:"culture"`
	Country  int     `json:"country"`
	Name     string  `json:"name"`
	Speakers float64 `json:"speakers"`
	// Standard marks the speech the others are measured by: that of the
	// land the language comes from.
	Standard bool          `json:"standard,omitempty"`
	Words    []DialectWord `json:"words"`
	Note     string        `json:"note"`
}

// Tongues is who speaks what, country by country.
type Tongues struct {
	Countries  []CountryTongues `json:"countries"` // by country id - 1
	Minorities []Minority       `json:"minorities"`
	Dialects   []Dialect        `json:"dialects"`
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
	// Pairs of allies and of rivals, the blocs and the disputed lands.
	Allies   int `json:"allies"`
	Rivals   int `json:"rivals"`
	Blocs    int `json:"blocs"`
	Disputes int `json:"disputes"`
	// The minority regions and the dialects, and the share of the people
	// who do not speak their country's language.
	Minorities  int     `json:"minorities"`
	Dialects    int     `json:"dialects"`
	MinorityPct float64 `json:"minorityPct"`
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
	Diplomacy Diplomacy
	// For the diplomacy layer: the country of each cell and its province, as
	// the countries and the history have them, and per province the id of
	// the dispute over it, 0 for none.
	Country  []uint8
	Province []int32
	Disputed []uint8
	Tongues  Tongues
	// Dialect is the dialect layer: 0 on water, 255 on land where no
	// language is spoken, else the id of the dialect.
	Dialect []uint8
	Stats   ChronicleStats
}

// DiplomacyIDs is the diplomacy layer: per cell the country, as in the
// country layer, but the id of its dispute on land two countries quarrel
// over. Dispute ids follow the country ids.
func (o *Chronicle) DiplomacyIDs() []uint8 {
	ids := append([]uint8(nil), o.Country...)
	for i, p := range o.Province {
		if i < len(ids) && p >= 0 && int(p) < len(o.Disputed) && o.Disputed[p] != 0 {
			ids[i] = o.Disputed[p]
		}
	}
	return ids
}

func (o *Chronicle) SizeBytes() int64 {
	n := int64(len(o.Lineage))*512 + int64(len(o.Towns))*384 + int64(len(o.Disasters))*256 +
		int64(len(o.Ruins)+len(o.Holy))*160 + int64(len(o.Months))*1024 + int64(len(o.Tides))*64 +
		int64(len(o.Diplomacy.Relations))*192 + int64(len(o.Diplomacy.Disputes)+len(o.Diplomacy.Countries))*256 + int64(len(o.Disputed)) +
		int64(len(o.Tongues.Minorities)+len(o.Tongues.Countries))*256 + int64(len(o.Tongues.Dialects))*512 + int64(len(o.Dialect))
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
		binary.Write(w, binary.LittleEndian, []int32{int32(t.FoundedYearsAgo), int32(len(t.Holders)), int32(t.Holy), int32(t.PeakYearsAgo)})
		binary.Write(w, binary.LittleEndian, []float64{t.People, t.PeakPeople})
		io.WriteString(w, t.Text+"\n")
	}
	for _, d := range o.Disasters {
		binary.Write(w, binary.LittleEndian, []int32{int32(d.Era), int32(d.YearsAgo), int32(d.Province), int32(d.Polity), int32(d.Ruin)})
		binary.Write(w, binary.LittleEndian, d.Severity)
		io.WriteString(w, d.Kind+"\n"+d.Text+"\n")
	}
	for _, r := range o.Ruins {
		binary.Write(w, binary.LittleEndian, []int32{r.Cell, int32(r.Province), int32(r.YearsAgo)})
		binary.Write(w, binary.LittleEndian, r.People)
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
	for _, r := range o.Diplomacy.Relations {
		binary.Write(w, binary.LittleEndian, []int32{int32(r.A), int32(r.B), int32(r.Score)})
		io.WriteString(w, r.Kind+"\n"+strings.Join(r.Why, "\n")+"\n")
	}
	for _, d := range o.Diplomacy.Disputes {
		binary.Write(w, binary.LittleEndian, []int32{int32(d.ID), int32(d.Holder), int32(d.Claimant), int32(len(d.Provinces))})
		io.WriteString(w, d.Name+"\n"+d.Reason+"\n")
	}
	for _, b := range o.Diplomacy.Blocs {
		io.WriteString(w, b.Name+"\n")
		for _, m := range b.Members {
			binary.Write(w, binary.LittleEndian, int32(m))
		}
	}
	for _, c := range o.Diplomacy.Countries {
		io.WriteString(w, c.Text+"\n")
	}
	w.Write(o.Disputed)
	for _, m := range o.Tongues.Minorities {
		binary.Write(w, binary.LittleEndian, []int32{m.Cell, int32(m.Country), int32(m.Culture), int32(m.Kin)})
		binary.Write(w, binary.LittleEndian, m.People)
		io.WriteString(w, m.Name+"\n")
	}
	for _, d := range o.Tongues.Dialects {
		binary.Write(w, binary.LittleEndian, []int32{int32(d.ID), int32(d.Culture), int32(d.Country)})
		io.WriteString(w, d.Name+"\n"+d.Note+"\n")
	}
	for _, c := range o.Tongues.Countries {
		io.WriteString(w, c.Text+"\n")
	}
	w.Write(o.Dialect)
}
