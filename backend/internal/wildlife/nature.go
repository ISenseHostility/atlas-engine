package wildlife

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/world"
)

// How the kinds hang together. A bestiary says which kinds live where.
// Here they are read as living things among each other: every kind's
// biology, the lines of descent that join the kinds of one form across the
// realms, the regional races of the kinds that range widely, the journeys
// some make with the seasons, what has died out and of what, and who eats
// whom in every sort of country.

// Clade is the kinds of one form: they came of one ancestor.
type Clade struct {
	ID      int    `json:"id"`
	Form    string `json:"form"`
	Kind    string `json:"kind"`
	Members []int  `json:"members"` // species ids
	Realms  []int  `json:"realms"`
	// AgeMyr is how long ago its members last shared an ancestor, in
	// millions of years, and Text how they came to be where they are.
	AgeMyr float64 `json:"ageMyr"`
	Text   string  `json:"text"`
}

// Subspecies is a regional race of a kind.
type Subspecies struct {
	Species int    `json:"species"`
	Name    string `json:"name"`
	Where   string `json:"where"`
	Differs string `json:"differs"`
}

// Migration is a journey a kind makes with the seasons.
type Migration struct {
	Species int     `json:"species"`
	From    string  `json:"from"`
	To      string  `json:"to"`
	Km      float64 `json:"km"`
	Text    string  `json:"text"`
}

// Extinction is something that has died out, everywhere or in a country.
type Extinction struct {
	Name string `json:"name"`
	// Species is the living kind it is of where it is gone only from part
	// of its range, else 0. Realm is where it lived, 0 for the whole world.
	Species int `json:"species,omitempty"`
	Realm   int `json:"realm,omitempty"`
	// YearsAgo is when the last died; for the great dyings of deep time it
	// is in years all the same.
	YearsAgo float64 `json:"yearsAgo"`
	Cause    string  `json:"cause"`
	Text     string  `json:"text"`
}

// The kinds of tie in a food web.
const (
	LinkPredation   = "predation"   // A kills and eats B
	LinkGrazing     = "grazing"     // A eats the plant B
	LinkScavenging  = "scavenging"  // A eats what B kills
	LinkParasitism  = "parasitism"  // A lives on B
	LinkCompetition = "competition" // A and B want the same food
	LinkSymbiosis   = "symbiosis"   // A and B do each other good
)

// Link is a tie between two kinds that live in the same country.
type Link struct {
	A    int    `json:"a"` // species ids
	B    int    `json:"b"`
	Kind string `json:"kind"`
	// How says what passes between them, for a symbiosis.
	How string `json:"how,omitempty"`
}

// Nature is the kinds of a world as living things among each other.
type Nature struct {
	// Bio is each kind's biology, by species id - 1, the stock after the
	// wild kinds.
	Bio         []Biology    `json:"bio"`
	Clades      []Clade      `json:"clades"`
	Subspecies  []Subspecies `json:"subspecies"`
	Migrations  []Migration  `json:"migrations"`
	Extinctions []Extinction `json:"extinctions"`
	Links       []Link       `json:"links"`
	// Apex are the kinds nothing hunts, by species id.
	Apex []int `json:"apex"`

	of map[int][]int // species id → its links
	b  *Bestiary
}

// Study reads a bestiary as living things among each other. history may be
// nil: what people did to the great beasts is then left out.
func Study(b *Bestiary, seed uint64, history *world.History) *Nature {
	if b == nil {
		return nil
	}
	n := &Nature{b: b, of: map[int][]int{}}
	for i := range b.Species {
		n.Bio = append(n.Bio, b.Biology(&b.Species[i]))
	}
	for i := range b.Stock {
		n.Bio = append(n.Bio, b.Biology(&b.Stock[i]))
	}
	n.descent(seed)
	n.races()
	n.journeys()
	n.dyings(seed, history)
	n.web()
	return n
}

// BioOf is a kind's biology.
func (n *Nature) BioOf(id int) *Biology {
	if id < 1 || id > len(n.Bio) {
		return &Biology{}
	}
	return &n.Bio[id-1]
}

// Species is a wild kind by its id; nil for none.
func (n *Nature) Species(id int) *Species {
	if id < 1 || id > len(n.b.Species) {
		return nil
	}
	return &n.b.Species[id-1]
}

// LinksOf is the ties a kind is part of.
func (n *Nature) LinksOf(id int) []Link {
	var out []Link
	for _, k := range n.of[id] {
		out = append(out, n.Links[k])
	}
	return out
}

// CladeOf is the clade a kind belongs to; nil for none.
func (n *Nature) CladeOf(id int) *Clade {
	sp := n.Species(id)
	if sp == nil {
		return nil
	}
	for i := range n.Clades {
		if n.Clades[i].Form == sp.FormOf() {
			return &n.Clades[i]
		}
	}
	return nil
}

// descent joins the kinds of each form into a clade, and says how old it
// is and how its members came to be where they are.
func (n *Nature) descent(seed uint64) {
	b := n.b
	by := map[string]*Clade{}
	var order []string
	for i := range b.Species {
		sp := &b.Species[i]
		if sp.Monster {
			continue
		}
		form := sp.FormOf()
		c := by[form]
		if c == nil {
			c = &Clade{Form: form, Kind: sp.Kind}
			by[form] = c
			order = append(order, form)
		}
		c.Members = append(c.Members, sp.ID)
		for _, rl := range sp.Realms {
			found := false
			for _, have := range c.Realms {
				found = found || have == rl
			}
			if !found {
				c.Realms = append(c.Realms, rl)
			}
		}
	}
	for k, form := range order {
		c := by[form]
		c.ID = k + 1
		r := rand.New(rand.NewPCG(seed, 0x636c6164^uint64(k+1)*0x9e3779b97f4a7c15))
		first := &b.Species[c.Members[0]-1]
		sea := Habitats[first.hab].Sea
		var names []string
		for _, rl := range c.Realms {
			names = append(names, b.RealmName(rl))
			for k := range b.Realms {
				sea = sea || (b.Realms[k].ID == rl && b.Realms[k].Sea)
			}
		}
		switch {
		case len(c.Members) == 1 && len(c.Realms) <= 1:
			c.AgeMyr = roundTo(2 + 28*r.Float64())
			c.Text = fmt.Sprintf("The %s stands alone: its nearest kin died out some %s million years ago, and nothing like it lives anywhere else.", first.Common, trim(c.AgeMyr))
		case len(c.Realms) <= 1:
			c.AgeMyr = roundTo(0.5 + 5.5*r.Float64())
			c.Text = fmt.Sprintf("The %d kinds of %s in %s came of one stock some %s million years ago, and parted as each took to its own ground.", len(c.Members), form, listOf(names), trim(c.AgeMyr))
		default:
			c.AgeMyr = roundTo(4 + float64(len(c.Realms))*(3+9*r.Float64()))
			how := "walked there when the sea stood lower and the lands were joined"
			switch {
			case sea:
				how = "swam there, and were parted when the seas between cooled or closed"
			case c.Kind == KindBird || form == "bat" || form == "fruit bat":
				how = "flew there, a few blown off course, and never went back"
			case c.Kind == KindInsect || c.Kind == KindReptile || n.BioOf(first.ID).MassKg < 5:
				how = "came on rafts of drift, a pair at a time"
			case c.Kind == KindTree || c.Kind == KindPlant:
				how = "came as seed, on the wind, in birds and on the sea"
			}
			c.Text = fmt.Sprintf("The %s of %s share an ancestor some %s million years back. Its descendants %s; each country has since made its own kind of them.", plural(form), listOf(names), trim(c.AgeMyr), how)
		}
		n.Clades = append(n.Clades, *c)
	}
}

// plural is a form in the plural, near enough.
func plural(form string) string {
	switch {
	case len(form) > 1 && (form[len(form)-1] == 's' || form[len(form)-1] == 'x') || len(form) > 2 && (form[len(form)-2:] == "sh" || form[len(form)-2:] == "ch"):
		return form + "es"
	case len(form) > 1 && form[len(form)-1] == 'y' && !isVowel(form[len(form)-2]):
		return form[:len(form)-1] + "ies"
	case form == "deer" || form == "elk" || form == "sheep" || form == "fish" || len(form) > 5 && form[len(form)-4:] == "fish":
		return form
	case len(form) > 3 && form[len(form)-3:] == "olf":
		return form[:len(form)-1] + "ves"
	}
	return form + "s"
}

func isVowel(c byte) bool { return c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u' }

// trim writes a number without a needless ".0".
func trim(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

// races finds the regional races of the kinds that range over more than
// one realm, or over many countries of one.
func (n *Nature) races() {
	b := n.b
	realm := func(id int) *Realm {
		for i := range b.Realms {
			if b.Realms[i].ID == id {
				return &b.Realms[i]
			}
		}
		return nil
	}
	for i := range b.Species {
		sp := &b.Species[i]
		if sp.Monster || len(n.Subspecies) >= 400 {
			continue
		}
		bio := n.BioOf(sp.ID)
		switch {
		case len(sp.Realms) >= 2:
			// One to a realm: by how far each lies from the heat.
			mean := 0.0
			for _, id := range sp.Realms {
				if rl := realm(id); rl != nil {
					mean += math.Abs(rl.Lat) / float64(len(sp.Realms))
				}
			}
			for _, id := range sp.Realms {
				rl := realm(id)
				if rl == nil {
					continue
				}
				differs := "much like the rest, but keeps to itself and no longer breeds with them"
				switch d := math.Abs(rl.Lat) - mean; {
				case sp.Plant && d > 6:
					differs = "lower-growing, and flowers a month later"
				case sp.Plant && d < -6:
					differs = "taller, and in leaf the year round"
				case d > 6:
					differs = "larger and paler, with a thicker coat and shorter ears"
				case d < -6:
					differs = "smaller and darker, longer in the leg and the ear"
				case rl.AreaKm2 < 4e5 && !rl.Sea && !sp.Plant && bio.MassKg > 20:
					differs = "a dwarf race, a third smaller: there is not the food on an island for the full-sized beast"
				case rl.AreaKm2 < 4e5 && !rl.Sea && !sp.Plant:
					differs = "a giant race, half as large again: there is nothing on the island to hide from"
				}
				n.Subspecies = append(n.Subspecies, Subspecies{Species: sp.ID, Name: fmt.Sprintf("%s %s", rl.Name, sp.Common), Where: rl.Name, Differs: differs})
			}
		case len(sp.Countries) >= 4 && !sp.Plant && b.co != nil:
			// A kind spread over many countries has a race at each end.
			ends := []int{sp.Countries[0], sp.Countries[len(sp.Countries)-1]}
			for k, id := range ends {
				if id < 1 || id > len(b.co.Table) {
					continue
				}
				name := b.co.Table[id-1].Name
				differs := "the common race, from which the others are told apart"
				if k == 1 {
					differs = "a marginal race at the edge of the range: fewer, shyer and marked differently about the face"
				}
				n.Subspecies = append(n.Subspecies, Subspecies{Species: sp.ID, Name: fmt.Sprintf("%s %s", name, sp.Common), Where: name, Differs: differs})
			}
		}
	}
}

var (
	riverRunners = set("salmon,eel,sturgeon,lamprey,trout")
	seaRovers    = set("whale,orca,sea turtle,tunny,herring,swordfish,narwhal,albatross,petrel,seal,sardine,cod")
	flyers       = set("goose,crane,swan,swallow,stork,duck,cuckoo,songbird,falcon,heron,lark,finch,kite,dove")
)

// journeys finds the kinds that move with the seasons.
func (n *Nature) journeys() {
	b := n.b
	realm := func(id int) *Realm {
		for i := range b.Realms {
			if b.Realms[i].ID == id {
				return &b.Realms[i]
			}
		}
		return nil
	}
	km := func(a, c *Realm) float64 {
		const rad = math.Pi / 180
		la1, la2 := a.Lat*rad, c.Lat*rad
		d := math.Acos(math.Max(-1, math.Min(1, math.Sin(la1)*math.Sin(la2)+math.Cos(la1)*math.Cos(la2)*math.Cos((a.Lon-c.Lon)*rad))))
		radius := 6371.0
		if b.co != nil && b.co.RadiusKm > 0 {
			radius = b.co.RadiusKm
		}
		return roundTo(d * radius)
	}
	for i := range b.Species {
		sp := &b.Species[i]
		if sp.Monster || sp.Plant || len(sp.Realms) == 0 || len(n.Migrations) >= 120 {
			continue
		}
		home := realm(sp.Realms[0])
		if home == nil {
			continue
		}
		form, bio := sp.FormOf(), n.BioOf(sp.ID)
		// The warmest other realm of its own element, to winter in.
		var south *Realm
		for k := range b.Realms {
			rl := &b.Realms[k]
			if rl.ID != home.ID && rl.Sea == home.Sea && math.Abs(rl.Lat) < math.Abs(home.Lat)-12 && (south == nil || math.Abs(rl.Lat) < math.Abs(south.Lat)) {
				south = rl
			}
		}
		switch {
		case riverRunners[form]:
			n.Migrations = append(n.Migrations, Migration{Species: sp.ID, From: "the rivers of " + home.Name, To: "the sea",
				Text: fmt.Sprintf("The %s is hatched in the headwaters of %s, goes down to the sea to grow, and comes back up the same river to spawn and die; the run is a fixed week in the year, and whole villages live by it.", sp.Common, home.Name)})
		case (seaRovers[form] || (sp.Strange && Habitats[sp.hab].Sea && bio.MassKg > 200)) && south != nil:
			d := km(home, south)
			n.Migrations = append(n.Migrations, Migration{Species: sp.ID, From: home.Name, To: south.Name, Km: d,
				Text: fmt.Sprintf("The %s feeds in %s through the summer and goes some %s km to %s to breed, fasting on the way.", sp.Common, home.Name, roundWords(d), south.Name)})
		case (flyers[form] || sp.Kind == KindBird && (sp.hab == HabTundra || sp.hab == HabBoreal || sp.hab == HabWetland)) && math.Abs(home.Lat) > 30 && south != nil:
			d := km(home, south)
			n.Migrations = append(n.Migrations, Migration{Species: sp.ID, From: home.Name, To: south.Name, Km: d,
				Text: fmt.Sprintf("The %s nests in %s and winters in %s, some %s km off; its coming is the sign to sow, and its going the sign of frost.", sp.Common, home.Name, south.Name, roundWords(d))})
		case bio.Social && (bio.Guild == GuildGrazer || bio.Guild == GuildBrowser) && bio.MassKg >= 40:
			switch sp.hab {
			case HabTundra:
				n.Migrations = append(n.Migrations, Migration{Species: sp.ID, From: "the tundra of " + home.Name, To: "the forest edge", Km: 600,
					Text: fmt.Sprintf("The %s calves on the open tundra of %s and goes south to the shelter of the forest edge before the snow, by the same fords every year; the hunters wait at them.", sp.Common, home.Name)})
			case HabSavanna:
				n.Migrations = append(n.Migrations, Migration{Species: sp.ID, From: "the dry-season waters of " + home.Name, To: "the new grass", Km: 800,
					Text: fmt.Sprintf("The %s follows the rains round the savanna of %s in a circuit of some 800 km, and the hunting beasts follow it.", sp.Common, home.Name)})
			case HabAlpine:
				n.Migrations = append(n.Migrations, Migration{Species: sp.ID, From: "the valleys of " + home.Name, To: "the high pastures", Km: 40,
					Text: fmt.Sprintf("The %s goes up to the high pastures of %s as the snow line climbs and comes down before it, a journey more of height than of distance.", sp.Common, home.Name)})
			case HabSteppe, HabColdDesert:
				n.Migrations = append(n.Migrations, Migration{Species: sp.ID, From: "the summer steppe of " + home.Name, To: "the sheltered valleys", Km: 400,
					Text: fmt.Sprintf("The %s leaves the open steppe of %s before the winter winds for valleys where the snow lies thin, in columns that take a day to pass.", sp.Common, home.Name)})
			}
		}
	}
}

// lostGiants are great beasts that may have died out of a realm.
var lostGiants = []string{"club-tailed armadillo", "woolly rhinoceros", "cave bear", "giant elk", "dwarf elephant", "giant running bird", "sabre cat", "giant tortoise",
	"flightless diving bird", "giant beaver", "short-faced bear", "pouched lion", "horned turtle", "giant lemur", "hornless rhinoceros", "terror crocodile"}

// dyings tells what has died out: the great dyings of deep time, the giant
// beasts each land lost, and the kinds hunted out of countries they lived in.
func (n *Nature) dyings(seed uint64, history *world.History) {
	b := n.b
	r := rand.New(rand.NewPCG(seed, 0x6479696e))
	// Deep time: one or two great dyings, which the oldest clades came through.
	causes := []string{"a rock from the sky, whose ring of broken stone can still be traced", "a hundred thousand years of eruptions, which lie as black rock a mile thick",
		"an age of ice that reached the tropics", "a sea that turned sour and lost its air"}
	when := 40 + 60*r.Float64()
	for k := 0; k < 1+r.IntN(2); k++ {
		cause := causes[r.IntN(len(causes))]
		old := 0
		for _, c := range n.Clades {
			if c.AgeMyr > when {
				old++
			}
		}
		n.Extinctions = append(n.Extinctions, Extinction{Name: []string{"The Great Dying", "The Older Dying"}[k], YearsAgo: roundTo(when * 1e6), Cause: cause,
			Text: fmt.Sprintf("Some %s million years ago most of what then lived died out: %s. %s of today's lines are older than that and came through it; all the rest have arisen since, into a world it emptied.", trim(roundTo(when)), cause, upper(countWord(old)))})
		when += 90 + 120*r.Float64()
	}
	// The giants each land lost.
	turn := r.Perm(len(lostGiants))
	next := 0
	first := map[int]int{} // realm → years since the first town in it
	if history != nil && len(history.Eras) > 0 && len(history.Province) == len(b.Realm) {
		for k, p := range history.Provinces {
			if p.Town < 0 || int(p.Town) >= len(b.Realm) || p.Settled < 0 || p.Settled >= len(history.Eras) {
				continue
			}
			rl := int(b.Realm[p.Town])
			if y := history.Eras[p.Settled].YearsAgo; y > first[rl] {
				first[rl] = y
			}
			_ = k
		}
	}
	for i := range b.Realms {
		rl := &b.Realms[i]
		if rl.Sea || next >= len(turn) {
			continue
		}
		name := lostGiants[turn[next]]
		next++
		ex := Extinction{Name: name, Realm: rl.ID}
		switch {
		case rl.AreaKm2 < 4e5:
			ex.YearsAgo = roundTo(300 + 1500*r.Float64())
			ex.Cause = "the rats, dogs and pigs that came ashore with the first ships"
			ex.Text = fmt.Sprintf("The %s of %s had never seen a hunting beast and nested on the ground. It was gone within a lifetime of the first landing, some %s years ago; its bones are in every midden.", name, rl.Name, roundWords(ex.YearsAgo))
		case first[rl.ID] > 0:
			ex.YearsAgo = roundTo(float64(first[rl.ID]) + 400 + 4000*r.Float64())
			ex.Cause = "hunting, and the burning of its range for pasture"
			ex.Text = fmt.Sprintf("The %s of %s was still hunted when the first fields were cleared, and did not outlast them: the last was killed some %s years ago. It is drawn on cave walls there, and its name is still used to frighten children.", name, rl.Name, roundWords(ex.YearsAgo))
		case math.Abs(rl.Lat) > 45:
			ex.YearsAgo = roundTo(8000 + 6000*r.Float64())
			ex.Cause = "the end of the ice, when the open cold steppe it grazed grew over with forest and bog"
			ex.Text = fmt.Sprintf("The %s of %s died out some %s years ago with the country it was made for: %s. Whole carcasses still thaw out of the river banks.", name, rl.Name, roundWords(ex.YearsAgo), ex.Cause)
		default:
			ex.YearsAgo = roundTo(5000 + 30000*r.Float64())
			ex.Cause = "a drying of the climate that broke its forest into islands too small to hold it"
			ex.Text = fmt.Sprintf("The %s of %s is known from bones in caves, some %s years old. What killed it was %s.", name, rl.Name, roundWords(ex.YearsAgo), ex.Cause)
		}
		n.Extinctions = append(n.Extinctions, ex)
	}
	// The kinds hunted out of countries they lived in.
	for i := range b.Species {
		sp := &b.Species[i]
		if len(sp.GoneFrom) == 0 || b.co == nil {
			continue
		}
		var names []string
		for _, id := range sp.GoneFrom {
			if id >= 1 && id <= len(b.co.Table) {
				names = append(names, b.co.Table[id-1].Name)
			}
		}
		if len(names) == 0 {
			continue
		}
		ex := Extinction{Name: sp.Common, Species: sp.ID, Cause: "hunting, and the spread of towns and fields"}
		if len(sp.Realms) > 0 {
			ex.Realm = sp.Realms[0]
		}
		ex.Text = fmt.Sprintf("The %s is gone from %s, hunted out as the towns grew; it holds on in %d parts in a hundred of the ground it once had.", sp.Common, listOf(names), 100-sp.HuntedPct)
		n.Extinctions = append(n.Extinctions, ex)
	}
}

func countWord(n int) string {
	if n >= 0 && n <= 12 {
		return []string{"none", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}[n]
	}
	return fmt.Sprint(n)
}

// web finds who eats whom, who wants the same food and who does whom good,
// in every sort of country of every realm.
func (n *Nature) web() {
	b := n.b
	seen := map[[3]int]bool{}
	kinds := map[string]int{LinkPredation: 1, LinkGrazing: 2, LinkScavenging: 3, LinkParasitism: 4, LinkCompetition: 5, LinkSymbiosis: 6}
	add := func(a, c int, kind, how string) {
		if a == c {
			return
		}
		key := [3]int{a, c, kinds[kind]}
		if kind == LinkCompetition || kind == LinkSymbiosis {
			key = [3]int{min(a, c), max(a, c), kinds[kind]}
		}
		if seen[key] {
			return
		}
		seen[key] = true
		n.of[a] = append(n.of[a], len(n.Links))
		n.of[c] = append(n.of[c], len(n.Links))
		n.Links = append(n.Links, Link{A: a, B: c, Kind: kind, How: how})
	}
	hunted := map[int]bool{}
	for rl := range b.place {
		for h := range b.place[rl] {
			here := b.place[rl][h]
			if len(here) < 2 {
				continue
			}
			var animals, plants []*Species
			for _, k := range here {
				sp := &b.Species[k]
				if sp.Plant {
					plants = append(plants, sp)
				} else {
					animals = append(animals, sp)
				}
			}
			mass := func(sp *Species) float64 { return n.BioOf(sp.ID).MassKg }
			sort.SliceStable(animals, func(x, y int) bool { return mass(animals[x]) > mass(animals[y]) })
			var top *Species // the heaviest killer here
			for _, a := range animals {
				if g := n.BioOf(a.ID).Guild; g == GuildPredator && (top == nil || mass(a) > mass(top)) {
					top = a
				}
			}
			for _, a := range animals {
				bio := n.BioOf(a.ID)
				switch bio.Guild {
				case GuildPredator:
					reach := 1.2
					if bio.Social {
						reach = 9
					}
					if a.Monster {
						reach = 50
					}
					took := 0
					for _, prey := range animals {
						if prey == a || took >= 3 || (prey.Monster && !a.Monster) || seen[[3]int{prey.ID, a.ID, kinds[LinkPredation]}] {
							continue
						}
						// What swims does not catch what flies.
						if a.Kind == KindFish && prey.Kind == KindBird {
							continue
						}
						if m := mass(prey); m <= reach*bio.MassKg && m >= 0.01*bio.MassKg && !(n.BioOf(prey.ID).Guild == GuildPredator && m > 0.6*bio.MassKg) {
							add(a.ID, prey.ID, LinkPredation, "")
							hunted[prey.ID] = true
							took++
						}
					}
				case GuildInsect, GuildFisher:
					want := KindInsect
					if bio.Guild == GuildFisher {
						want = KindFish
					}
					took := 0
					for _, prey := range animals {
						if prey != a && prey.Kind == want && took < 2 && !prey.Monster && !seen[[3]int{prey.ID, a.ID, kinds[LinkPredation]}] && n.BioOf(prey.ID).MassKg <= 2*bio.MassKg {
							add(a.ID, prey.ID, LinkPredation, "")
							hunted[prey.ID] = true
							took++
						}
					}
				case GuildScavenger:
					if top != nil {
						add(a.ID, top.ID, LinkScavenging, "")
					}
				case GuildParasite:
					if len(animals) > 0 && animals[0] != a {
						add(a.ID, animals[0].ID, LinkParasitism, "")
					}
				case GuildGrazer, GuildBrowser, GuildSeed, GuildOmnivore:
					took := 0
					for _, p := range plants {
						tree := p.Kind == KindTree
						if took < 2 && (tree == (bio.Guild == GuildBrowser) || len(plants) <= 2) {
							add(a.ID, p.ID, LinkGrazing, "")
							took++
						}
					}
				case GuildFruit, GuildNectar:
					for _, p := range plants {
						if (p.Kind == KindTree) == (bio.Guild == GuildFruit) || len(plants) == 1 {
							how := "it feeds at the flowers and carries their dust from one to the next"
							if bio.Guild == GuildFruit {
								how = "it eats the fruit and plants the seed in its droppings, far from the parent tree"
							}
							add(a.ID, p.ID, LinkSymbiosis, how)
							break
						}
					}
				}
			}
			// Those that want the same food, and are near enough in size to fight for it.
			for x, a := range animals {
				for _, c := range animals[x+1:] {
					ga, gc := n.BioOf(a.ID).Guild, n.BioOf(c.ID).Guild
					if ga == gc && ga != GuildPlant && mass(a) <= 3*mass(c) && !a.Monster && !c.Monster {
						add(a.ID, c.ID, LinkCompetition, "")
						break
					}
				}
			}
			// A small bird and a great grazer: the one rides the other.
			if len(animals) >= 2 {
				big := animals[0]
				for _, a := range animals {
					if a.Kind == KindBird && mass(a) < 1 && mass(big) > 200 && n.BioOf(big.ID).Guild != GuildPredator && !big.Monster {
						add(a.ID, big.ID, LinkSymbiosis, "it rides the great beast's back and picks it clean of ticks, and its alarm call is the beast's warning")
						break
					}
				}
			}
		}
	}
	for i := range b.Species {
		sp := &b.Species[i]
		if g := n.BioOf(sp.ID).Guild; g == GuildPredator && !hunted[sp.ID] && len(n.of[sp.ID]) > 0 {
			n.Apex = append(n.Apex, sp.ID)
		}
	}
}
