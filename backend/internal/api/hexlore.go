package api

import (
	"math"
	"strings"

	"planet/internal/export"
	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/weather"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// What a hex key knows of a hex beyond its ground, for the tables of
// encounters and rumours: the hazards that threaten it, the quarrel over
// it, and the trade that runs through it. It is read from the stages a
// world has in the cache; a key is not worth working a history out for, so
// a world generated short of them gets tables made from its ground alone.

// loreRoute is a line of the world with what is to be said of it.
type loreRoute struct {
	points []geo.Vec3
	sea    bool
	good   string
	volume float64
	closed *export.HexClosed
}

type hexLore struct {
	seed   uint64
	radius float64 // km
	co     *world.Countries
	na     *world.Nature
	ch     *world.Chronicle
	routes []loreRoute
	market map[string]string
	rivals map[string][]string
	// sky is the world's weather, nil for a world without months.
	sky *weather.Source
	// beasts is the world's beasts and plants, nil where they are not known.
	beasts *wildlife.Bestiary
}

func vecs(points [][2]float32) []geo.Vec3 {
	out := make([]geo.Vec3, len(points))
	for i, p := range points {
		out[i] = geo.FromLonLat(float64(p[0])*math.Pi/180, float64(p[1])*math.Pi/180)
	}
	return out
}

// loreOf gathers the lore of a world from what the cache holds of it.
func (s *Server) loreOf(p pipeline.Params, co *world.Countries) *hexLore {
	l := &hexLore{seed: p.MasterSeed(), radius: p.RadiusKm(), co: co, market: map[string]string{}, rivals: map[string][]string{}}
	keys := s.runner.Pipeline().Keys(p)
	cached := func(stage string) pipeline.Output {
		if e, found := s.runner.Cache().Get(keys[stage]); found {
			return e.Out
		}
		return nil
	}
	if na, _ := cached("nature").(*world.Nature); na != nil && na.Level == co.Level {
		l.na = na
	}
	if ch, _ := cached("chronicle").(*world.Chronicle); ch != nil && len(ch.Province) == len(co.Country) {
		l.ch = ch
	}
	if src, _, ok := s.weatherOf(p); ok && src.Climate.Level == co.Level {
		l.sky = &src
	}
	if b, _, ok := s.wildlifeOf(p); ok && b.Level == co.Level {
		l.beasts = b
	}
	name := func(id int) string {
		if id < 1 || id > len(co.Table) {
			return ""
		}
		return co.Table[id-1].Name
	}
	if tr, _ := cached("trade").(*world.Trade); tr != nil {
		goodName := map[string]string{}
		for _, gd := range world.TradeGoods {
			goodName[gd.Key] = strings.ToLower(gd.Name)
		}
		for _, k := range tr.Links {
			if g := goodName[k.Good]; g != "" && len(k.Points) > 1 {
				l.routes = append(l.routes, loreRoute{points: vecs(k.Points), sea: k.Sea, good: g, volume: k.Volume})
			}
		}
		for _, c := range tr.Closed {
			if len(c.Points) > 1 {
				l.routes = append(l.routes, loreRoute{points: vecs(c.Points), closed: &export.HexClosed{Between: [2]string{name(c.Ends[0]), name(c.Ends[1])}, Over: c.Over}})
			}
		}
		for _, t := range tr.Towns {
			if g := goodName[t.Good]; t.Hub && g != "" {
				l.market[t.Name] = g
			}
		}
		if tr.Diplomatic {
			for _, c := range tr.Countries {
				for _, id := range c.Shunned {
					if n := name(id); n != "" && name(c.ID) != "" {
						l.rivals[name(c.ID)] = append(l.rivals[name(c.ID)], n)
					}
				}
			}
		}
	}
	return l
}

// chord is the straight distance between two points of the unit sphere that
// lie km apart along the ground.
func (l *hexLore) chord(km float64) float64 { return 2 * math.Sin(km/l.radius/2) }

// near says a line passes within reach of a point, all on the unit sphere.
func near(points []geo.Vec3, c geo.Vec3, reach float64) bool {
	for k := 1; k < len(points); k++ {
		a, b := points[k-1], points[k]
		ab := b.Sub(a)
		t := 0.0
		if d := ab.Dot(ab); d > 0 {
			t = math.Max(0, math.Min(1, c.Sub(a).Dot(ab)/d))
		}
		if a.Add(ab.Scale(t)).Sub(c).Len() <= reach {
			return true
		}
	}
	return false
}

// fill adds to the facts of a hex what the world knows of the place: the
// hex has its middle at lon, lat and is hexKm across.
func (l *hexLore) fill(f *export.HexFacts, lon, lat, hexKm float64) {
	c := geo.FromLonLat(lon*math.Pi/180, lat*math.Pi/180)
	cell := grid.Get(l.co.Level).Nearest(c)
	if l.na != nil {
		for _, h := range world.HazardTable {
			if field := l.na.Field(uint8(h.ID)); field != nil && field[cell] >= world.HazardFrom {
				f.Hazards = append(f.Hazards, h.Key)
			}
		}
	}
	if l.ch != nil && !f.Water {
		if p := l.ch.Province[cell]; p >= 0 && int(p) < len(l.ch.Disputed) && l.ch.Disputed[p] != 0 {
			for _, q := range l.ch.Diplomacy.Disputes {
				if q.ID == int(l.ch.Disputed[p]) && q.Holder >= 1 && q.Holder <= len(l.co.Table) && q.Claimant >= 1 && q.Claimant <= len(l.co.Table) {
					f.Dispute = &export.HexDispute{Name: q.Name, Holder: l.co.Table[q.Holder-1].Name, Claimant: l.co.Table[q.Claimant-1].Name, Deposit: q.Deposit, Reason: q.Reason}
					break
				}
			}
		}
	}
	if l.beasts != nil {
		// The hex's own ground, which may be finer than the world's: a
		// mountain in a plain has the mountain's beasts.
		hab := l.beasts.Ground(cell, f.Terrain, f.Water)
		for _, sp := range l.beasts.In(cell, hab) {
			f.Wildlife = append(f.Wildlife, export.HexSpecies{Name: sp.Name, Common: sp.Common, Plant: sp.Plant, Monster: sp.Monster, Danger: sp.Danger, Meet: sp.Meet(), Told: sp.Told()})
		}
		if !f.Water {
			for _, sp := range l.beasts.StockAt(cell, hab) {
				kept := export.HexSpecies{Name: sp.Name, Common: sp.Common, Plant: sp.Plant, Domestic: true}
				if !sp.Plant {
					kept.Meet = sp.Meet()
				}
				f.Wildlife = append(f.Wildlife, kept)
			}
		}
		// A lair in the hex, or near enough to be talked of.
		if near := l.beasts.LairsNear(c, math.Max(lairTalkKm, 0.55*hexKm)/l.radius); len(near) > 0 {
			lair := near[0]
			here := geo.Dist(c, grid.Get(l.co.Level).Pos[lair.Cell])*l.radius <= 0.55*hexKm
			f.Lair = &export.HexLair{Name: lair.Name, Title: lair.Title, Tale: lair.Tale, Here: here}
			if here {
				f.Sights = append(f.Sights, "the lair of "+lair.Title)
			}
		}
	}
	reach := l.chord(0.55 * hexKm)
	most := -1.0
	for _, r := range l.routes {
		if r.closed != nil {
			if !f.Water && f.Closed == nil && near(r.points, c, reach) {
				f.Closed = r.closed
			}
			continue
		}
		if r.sea == f.Water && r.volume > most && near(r.points, c, reach) {
			f.Trade, most = r.good, r.volume
		}
	}
	f.Market = l.market[f.Settlement]
	if f.Country != "" {
		f.Rivals = l.rivals[f.Country]
	}
}

// lairTalkKm is how far from a lair it is talked of.
const lairTalkKm = 120.0

// weatherFaces is the die a hex's weather is rolled on.
const weatherFaces = 6

// skies works out the weather table of every hex of a key, given where each
// has its middle in degrees; nil for a world without weather. A table is a
// year of days at the place, so the hexes are done side by side.
func (l *hexLore) skies(n int, at func(i int) (lon, lat float64)) [][]string {
	if l == nil || l.sky == nil {
		return nil
	}
	g := grid.Get(l.co.Level)
	out := make([][]string, n)
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			lon, lat := at(i)
			out[i] = l.sky.Table(g.Nearest(geo.FromLonLat(lon*math.Pi/180, lat*math.Pi/180)), weatherFaces)
		}
	})
	return out
}

// hexTables is what the tables add to a row of a hex key.
type hexTables struct {
	Hazards    []string `json:"hazards"`
	Dispute    string   `json:"dispute"`
	Trade      string   `json:"trade"`
	Encounters []string `json:"encounters"`
	Rumours    []string `json:"rumours"`
	Weather    []string `json:"weather"`
	Wildlife   []string `json:"wildlife"`
}

// tablesOf makes the tables of a hex whose facts are gathered.
func (l *hexLore) tablesOf(f export.HexFacts) (hexTables, export.HexEntry) {
	enc, rum := export.HexTables(l.seed, f)
	t := hexTables{Hazards: f.Hazards, Trade: f.Trade, Encounters: enc, Rumours: rum, Weather: f.Weather}
	if t.Hazards == nil {
		t.Hazards = []string{}
	}
	if t.Weather == nil {
		t.Weather = []string{}
	}
	t.Wildlife = make([]string, len(f.Wildlife))
	for i, sp := range f.Wildlife {
		t.Wildlife[i] = sp.Called()
	}
	if q := f.Dispute; q != nil {
		t.Dispute = q.Holder + " and " + q.Claimant
	}
	return t, export.HexEntry{HexFacts: f, Encounters: enc, Rumours: rum}
}

// cells are the columns the tables add to a key as text.
func (t hexTables) cells() []string {
	return []string{strings.Join(t.Hazards, "; "), t.Dispute, t.Trade, strings.Join(t.Encounters, " | "), strings.Join(t.Rumours, " | "), strings.Join(t.Weather, " | "), strings.Join(t.Wildlife, "; ")}
}

var tableColumns = []string{"hazards", "dispute", "trade", "encounters", "rumours", "weather", "wildlife"}

var tableAbout = map[string]string{
	"hazards":    "the hazards that threaten the hex: volcano, earthquake, cyclone, flood; empty for a world generated short of its nature",
	"dispute":    "the two countries that quarrel over the land of the hex, the one that holds it first",
	"trade":      "the good most carried along the trade route through the hex: a road on land, a sea lane on water",
	"encounters": "a d6 of encounters, the commonplace first and the hex's own last; in the CSV they are parted by |",
	"rumours":    "what is told of the hex",
	"wildlife":   "the beasts and plants that live in the hex, then the herds and crops its people keep there, each by the name its people give it and, in brackets, what it is; what people have hunted out of the place is left out; empty where the world's climate is not at hand",
	"weather":    "the day's weather as a d6 for each season, its faces shared out by how often each kind of day comes; empty for a world without a climate month by month",
}
