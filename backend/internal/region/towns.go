package region

import (
	"math"

	"planet/internal/folk"
	"planet/internal/world"
)

// townReader reads the towns of a world as a region lays them out and a
// book tells of them: what the world's map, its trade, its history and its
// faiths know of each, and the ground it stands on.
type townReader struct {
	w        World
	province map[int32]int
	gr       *grounds
	nameOf   map[int]string
}

func newTownReader(w World) *townReader {
	tr := &townReader{w: w, province: map[int32]int{}, nameOf: map[int]string{}}
	if w.History != nil {
		for k, p := range w.History.Provinces {
			tr.province[p.Town] = k
		}
	}
	// The ground under a town is the world's, so its plan is the same in every region.
	if w.Erosion != nil && w.Hydrology != nil {
		tr.gr = newGrounds(w)
	}
	for _, row := range w.Countries.Table {
		tr.nameOf[row.ID] = row.Name
	}
	return tr
}

// count is how many towns the world has: its capitals and its cities.
func (tr *townReader) count() int { return len(tr.w.Countries.Table) + len(tr.w.Countries.Cities) }

// town is the town with a number, as the route finder counts them: the
// capitals in table order, then the cities. It comes with where it lies in
// degrees, and without a place on any raster.
func (tr *townReader) town(site int) (t Town, lon, lat float64) {
	w, c := tr.w, tr.w.Countries
	var cell int32
	if site < len(c.Table) {
		row := c.Table[site]
		t = Town{Name: row.CapitalName, Country: row.Name, Capital: true, Port: row.CapitalPort,
			Population: row.CapitalPopulation, Site: site, country: row.ID}
		cell, lon, lat = row.Capital, row.CapitalLon, row.CapitalLat
	} else {
		city := c.Cities[site-len(c.Table)]
		t = Town{Name: city.Name, Country: tr.nameOf[city.Country], Port: city.Port,
			Population: city.Population, Site: site, country: city.Country}
		cell, lon, lat = city.Cell, city.Lon, city.Lat
	}
	if w.Trade != nil && site < len(w.Trade.Towns) {
		t.Wealth = math.Round(w.Trade.Towns[site].Wealth)
		t.good = w.Trade.Towns[site].Good
	}
	// What the chronicle tells of it, by the cell it stands on.
	t.province = -1
	if k, ok := tr.province[cell]; ok && w.Chronicle != nil && k < len(w.Chronicle.Towns) {
		tp := w.Chronicle.Towns[k]
		t.province = k
		t.culture = w.History.Provinces[k].Culture
		t.FoundedYearsAgo, t.Ancient, t.Past = tp.FoundedYearsAgo, tp.Ancient, tp.Text
		if tp.PeakYearsAgo > 0 && tp.PeakPeople > tp.People {
			t.PeakPeople, t.PeakYearsAgo = math.Round(tp.PeakPeople), tp.PeakYearsAgo
		}
		for _, era := range w.History.Eras {
			if k < len(era.Towns) && era.Towns[k] > 0 {
				t.firstPeople = era.Towns[k]
				break
			}
		}
	}
	if tr.gr != nil {
		t.ground = tr.gr.of(cell, t.Site, t.Port)
		t.strangers, t.strangerShare = tr.gr.strangers(cell, t.culture)
	}
	// Who lives there, what they are and what they hold to.
	t.folk = t.culture
	if t.folk == 0 && len(c.Culture) == len(c.Country) {
		if k := c.Culture[cell]; k != world.CultureWater && k != world.CultureNone {
			t.folk = int(k)
		}
	}
	if t.folk >= 1 && t.folk <= len(w.Races) {
		t.race = w.Races[t.folk-1]
	}
	if fa := w.Faiths; fa != nil && len(fa.Steps) > 0 {
		name := func(id int) string {
			if id >= 1 && id <= len(fa.Faiths) {
				return fa.Faiths[id-1].Name
			}
			return ""
		}
		held := 0
		if last := fa.Steps[len(fa.Steps)-1].Faith; t.province >= 0 && t.province < len(last) {
			held = int(last[t.province])
		}
		t.faith = name(held)
		if t.country >= 1 && t.country <= len(fa.Countries) {
			cf := fa.Countries[t.country-1]
			for _, id := range append([]int{cf.Faith}, cf.Others...) {
				if n := name(id); n != "" && id != held {
					t.otherFaiths = append(t.otherFaiths, n)
				}
			}
			if t.faith == "" && len(t.otherFaiths) > 0 {
				t.faith, t.otherFaiths = t.otherFaiths[0], t.otherFaiths[1:]
			}
		}
	}
	if t.Capital && w.History != nil {
		for _, p := range w.History.Polities {
			if p.Country == t.country && p.Ruler != "" {
				t.ruler = p.Ruler
			}
		}
	}
	return t, lon, lat
}

// A manner is how the towns of a race differ from a human town of the same
// size and wealth.
type manner struct {
	// walls is "open" for a people who build none, "stone" for one who
	// walls every town in stone, "palisade" for one who never builds in
	// stone, and "" for walls as the town's wealth has them.
	walls string
	// blocks is how many blocks the town has beside a human one.
	blocks float64
	// outer is the district of its outer blocks, "" for the usual ones.
	outer string
	// keep and temple are what its keep and its temples are called, "" for
	// the usual names.
	keep, temple string
	note         string
}

// Districts only the towns of some races have.
const (
	DistrictGrove   = "grove"   // houses among old trees that were never felled
	DistrictDelving = "delving" // halls cut into the higher ground
	DistrictCamp    = "camp"    // tents, stock pens and paddocks
	DistrictGarden  = "garden"  // low houses in gardens and orchards
	DistrictWarren  = "warren"  // a tangle no map gets right
)

var manners = map[string]manner{
	"elf": {walls: "open", blocks: 0.6, outer: DistrictGrove, keep: "The High Hall", temple: "Glade",
		note: "It is an elven town: there is no wall, the houses stand among old trees that were never felled, and its outer streets are more grove than street."},
	"dwarf": {walls: "stone", blocks: 1.1, outer: DistrictDelving, keep: "The Deep Hall", temple: "Hall of Ancestors",
		note: "It is a dwarven hold: walled in dressed stone whatever its size, with the forges near its heart and the oldest halls cut into the higher ground."},
	"orc": {walls: "palisade", blocks: 0.9, outer: DistrictCamp, keep: "The War Hall", temple: "Standing Stone",
		note: "It is an orcish town: a palisade of whole trunks, a war hall where another town has its castle, and a ring of camps and stock pens inside the wall."},
	"goblin": {walls: "palisade", blocks: 1.35, outer: DistrictWarren, keep: "The Boss's Hall", temple: "Luck House",
		note: "It is a goblin town: more and smaller blocks than its people need, piled against one another, and warrens at the edge that no plan gets right."},
	"halfling": {walls: "open", blocks: 0.8, outer: DistrictGarden, keep: "The Moot Hall", temple: "Harvest Hall",
		note: "It is a halfling town: unwalled and low, with gardens and orchards where another town has its poor streets."},
	"gnome": {blocks: 1.15, outer: DistrictGarden, keep: "The Guildhall", temple: "Clock House",
		note: "It is a gnomish town: small neat blocks, a guildhall where another town has its castle, and workshops behind every garden."},
	"giant": {walls: "stone", blocks: 0.45, keep: "The Great Steading", temple: "Sky Stone",
		note: "It is a town of giants: few blocks, each the size of a street elsewhere, behind a wall of unworked boulders."},
	"lizardfolk": {walls: "palisade", blocks: 0.85, outer: DistrictCamp, keep: "The Egg Hall", temple: "Sun Terrace",
		note: "It is a town of the lizardfolk: houses on piles and basking terraces, and hatching grounds and fish weirs at its edge."},
	"centaur": {walls: "open", blocks: 0.55, outer: DistrictCamp, keep: "The Herd Ring", temple: "Wind Cairn",
		note: "It is a centaur town: open on every side, with wide ways between few blocks and paddocks around them."},
	"catfolk": {blocks: 0.9, keep: "The Pride Hall", temple: "Moon Court",
		note: "It is a town of the catfolk: flat roofs joined by walks, and most of its life is lived on them after dark."},
	"birdfolk": {walls: "open", blocks: 0.7, keep: "The Eyrie", temple: "Sky Perch",
		note: "It is a town of the birdfolk: towers and ledges instead of walls, and the streets a plan shows are the least used part of it."},
	"minotaur": {walls: "stone", outer: DistrictWarren, keep: "The Horned Hall", temple: "Inner Court",
		note: "It is a minotaur town: thick walls, and outer streets laid out as a maze that strangers are led through."},
	"faun": {walls: "open", blocks: 0.7, outer: DistrictGrove, keep: "The Dancing Green", temple: "Pipe Glade",
		note: "It is a town of the fauns: unwalled, half of it under trees, with a green for dancing where another town has its castle."},
}

// mannerOf is the manner of a town's people: the usual one for humans, for
// a race without one of its own and for a world of humans.
func mannerOf(t Town) manner {
	if m, ok := manners[t.race]; ok || t.race == "" {
		return m
	}
	// A people made for its world builds after the manner of the people of
	// the tales whose country is most like its own, under its own names.
	rc, ok := folk.RaceOf(t.race)
	if !ok || !rc.Made {
		return manner{}
	}
	like, keep, temple := rc.Town()
	m := manners[like]
	m.keep, m.temple = keep, temple
	m.note = "It is a town of the " + rc.Plural + ", who live in " + rc.Homes + "."
	return m
}

// wallsOf is the wall a town of so many people and such wealth has: what
// its wealth affords, as its people build.
func wallsOf(people, wealth float64, capital bool, m manner) string {
	walls := ""
	switch {
	case (people >= 6000 || capital) && wealth >= 75, people >= 2500 && wealth >= 130:
		walls = WallStone
	case people >= 2000 || capital:
		walls = WallPalisade
	}
	switch m.walls {
	case "open":
		walls = ""
	case "stone":
		if people >= 800 || capital {
			walls = WallStone
		}
	case "palisade":
		if walls == WallStone || people >= 800 {
			walls = WallPalisade
		}
	}
	return walls
}

// raceName is a race as a sentence names its people, "" for humans and for
// a race that is not known.
func raceName(key string) string {
	if race, ok := folk.RaceOf(key); ok && key != "human" {
		return race.Plural
	}
	return ""
}
