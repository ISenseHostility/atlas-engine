package region

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"planet/internal/rng"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

// What is in a town: its inns, its shops, its temples and a few people
// worth knowing. They are drawn from the world's seed and what the world
// knows of the town, its size, its wealth, its harbour, its trade, its faith
// and its people, and not from the lie of its streets: so a book can tell
// of them without a plan, and a plan only says where each stands.

// Kinds of venue.
const (
	VenueInn    = "inn"
	VenueShop   = "shop"
	VenueTemple = "temple"
)

// PlanVenue is a house of a town with a name: an inn, a shop, a temple.
type PlanVenue struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	// What is what it is in a few words, "a sailors' tavern", and Note what
	// a visitor is told of it.
	What string `json:"what"`
	Note string `json:"note"`
	// Keeper is who keeps it, "" for none known.
	Keeper string `json:"keeper,omitempty"`
	// District is the part of town it stands in, and X, Y where on the
	// plan, m from its top left corner; 0, 0 without a plan.
	District string  `json:"district,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`

	// near is the spot it wants to stand by: "market", "gate", "harbour",
	// "keep", "temple" or "edge".
	near string
}

// PlanPerson is someone in a town worth knowing.
type PlanPerson struct {
	Name string `json:"name"`
	Role string `json:"role"`
	Note string `json:"note"`
	// At is the venue or the place they are found at, "" for none.
	At string `json:"at,omitempty"`
}

// TownContents is what is in a town.
type TownContents struct {
	Name     string       `json:"name"`
	Country  string       `json:"country,omitempty"`
	Venues   []PlanVenue  `json:"venues"`
	Notables []PlanPerson `json:"notables"`
	// Race is the race of its people as a sentence names them, "" for humans.
	Race string `json:"race,omitempty"`
}

var (
	innAdjectives = []string{"Golden", "Black", "White", "Red", "Green", "Blue", "Silver", "Old", "Merry", "Sleeping", "Laughing", "Lame", "Blind", "Drowned", "Wandering", "Honest", "Last", "Crooked"}
	innNouns      = []string{"Stag", "Boar", "Hound", "Goose", "Bell", "Lantern", "Barrel", "Kettle", "Plough", "Wheel", "Shield", "Pilgrim", "Fiddler", "Rooster", "Oak", "Hearth"}
	innPort       = []string{"Anchor", "Gull", "Oar", "Lobster", "Mermaid", "Compass", "Keel"}
	innRiver      = []string{"Heron", "Ferryman", "Eel", "Otter", "Millwheel"}
	innRoad       = []string{"Wagon", "Milestone", "Horseshoe", "Drover"}
	innCapital    = []string{"Crown", "Sceptre", "Herald", "Envoy"}
)

// A trade is a kind of shop: what it is called, when a town has one, and
// what is said of it.
type shopTrade struct {
	what  string
	sign  string // "%s's Smithy"
	near  string
	has   func(t Town, people, wealth float64) bool
	notes []string
}

var always = func(Town, float64, float64) bool { return true }

var shopTrades = []shopTrade{
	{"a smithy", "%s's Smithy", "gate", always, []string{
		"Shoes horses while the rider waits, and mends mail without asking where the holes came from",
		"The best edge in town, and a waiting list the smith shortens for silver"}},
	{"a bakery", "%s's Ovens", "market", always, []string{
		"Open before dawn: half the town's gossip passes over this counter with the bread",
		"The baker's weights were checked last month and found honest, to some surprise"}},
	{"a chandler", "%s's Chandlery", "harbour", func(t Town, _, _ float64) bool { return t.Port }, []string{
		"Rope, pitch, sailcloth and biscuit, and a wall of notices from ships wanting hands",
		"Outfits a voyage on credit, against a share of what it brings home"}},
	{"a fishmonger", "%s's Fish", "harbour", func(t Town, _, _ float64) bool { return t.ground.water != "" && !t.Port }, []string{
		"The morning's catch on wet stone, sold out by noon"}},
	{"an apothecary", "%s the Apothecary", "market", func(_ Town, people, _ float64) bool { return people >= 3000 }, []string{
		"Simples, salves and tooth-pulling; the back room sells things the front room denies",
		"Buys rare herbs and stranger things from anyone back from the wild, and pays fairly"}},
	{"a tailor", "%s's Needle", "market", func(_ Town, people, _ float64) bool { return people >= 2000 }, []string{
		"Can dress a stranger to pass for a local by morning"}},
	{"a brewer", "%s's Brewhouse", "edge", func(_ Town, people, _ float64) bool { return people >= 1500 }, []string{
		"Supplies every inn in town, and knows which of them water it"}},
	{"a moneychanger", "The House of %s", "market", func(_ Town, people, wealth float64) bool { return people >= 5000 && wealth >= 105 }, []string{
		"Changes any coin for a twentieth, lends at a tenth, and holds half the town's debts",
		"Letters of credit honoured here are good in every port its ships reach"}},
	{"a bookseller", "%s's Books", "keep", func(_ Town, people, wealth float64) bool { return people >= 8000 && wealth >= 110 }, []string{
		"Maps, almanacs and histories, some of them true; copies anything for a fee",
		"Keeps a locked case of books the temple would rather not see sold"}},
	{"a jeweller", "%s the Goldsmith", "keep", func(_ Town, people, wealth float64) bool { return people >= 6000 && wealth >= 125 }, []string{
		"Buys stones without asking and sells them reset, which amounts to the same discretion twice"}},
	{"a pawnbroker", "%s's Pledges", "edge", func(_ Town, people, wealth float64) bool { return people >= 2500 && wealth < 95 }, []string{
		"Half the neighbourhood's winter cloaks hang here every summer"}},
	{"a horse dealer", "%s's Yard", "gate", func(t Town, people, _ float64) bool { return t.ground.hasRoads && people >= 2500 }, []string{
		"Remounts, pack beasts and a guide for hire, none of them quite as described"}},
	{"a mapmaker", "%s's Charts", "market", func(t Town, people, _ float64) bool { return (t.Capital || t.Port) && people >= 10000 }, []string{
		"Pays for any traveller's account of country the charts leave blank"}},
}

// What a market trades in most, by the key of the good.
var goodDealers = map[string][2]string{
	"grain":  {"a corn factor", "The Corn Exchange"},
	"timber": {"a timber yard", "The Timber Wharf"},
	"ore":    {"an ore factor", "The Assay House"},
	"coal":   {"a coal factor", "The Coal Staithe"},
	"salt":   {"a salt merchant", "The Salt House"},
	"fish":   {"a fish market", "The Fish Hall"},
}

// contentsOf draws what is in a town from what the world knows of it.
func contentsOf(t Town, seed uint64, namer *countries.StateNamer) TownContents {
	rnd := rand.New(rand.NewPCG(uint64(rng.Derive(seed, "town-contents")), uint64(t.Site)+1))
	people := math.Max(t.Population, 300)
	wealth := t.Wealth
	if wealth <= 0 {
		wealth = 100
	}
	m := mannerOf(t)
	walls := wallsOf(people, wealth, t.Capital, m)
	c := TownContents{Name: t.Name, Country: t.Country, Venues: []PlanVenue{}, Notables: []PlanPerson{}, Race: raceName(t.race)}
	person := func() string {
		if namer == nil {
			return ""
		}
		return namer.Person(t.folk, rnd, rnd.IntN(2) == 0)
	}
	pick := func(lines ...string) string { return lines[rnd.IntN(len(lines))] }
	taken := map[string]bool{}

	// ---- inns ---------------------------------------------------------------
	nouns := append([]string(nil), innNouns...)
	if t.Port {
		nouns = append(nouns, innPort...)
		nouns = append(nouns, innPort...)
	}
	if t.ground.river {
		nouns = append(nouns, innRiver...)
	}
	if t.ground.hasRoads {
		nouns = append(nouns, innRoad...)
	}
	if t.Capital {
		nouns = append(nouns, innCapital...)
	}
	inn := func(near, what, note string) {
		name := ""
		for try := 0; try < 20; try++ {
			name = "The " + innAdjectives[rnd.IntN(len(innAdjectives))] + " " + nouns[rnd.IntN(len(nouns))]
			if !taken[name] {
				break
			}
		}
		taken[name] = true
		c.Venues = append(c.Venues, PlanVenue{Kind: VenueInn, Name: name, What: what, Note: note, Keeper: person(), near: near})
	}
	switch {
	case wealth >= 115:
		inn("market", "the best inn in town", pick("Clean sheets, a locked strongroom and prices to match; the merchants do their business in its parlour",
			"Its cook was hired away from a great house, and the great house has not forgiven it"))
	default:
		inn("market", "an inn on the market", pick("Where the carters eat: plain food, a full yard and every rumour of the road by nightfall",
			"The common room is the town's second council chamber, and the louder one"))
	}
	if t.Port {
		inn("harbour", "a sailors' tavern", pick("Nobody here gives a name or asks for one; crews are hired at the back tables",
			"The keeper holds sailors' pay against their return, and has never been known to cheat a live one"))
	}
	if walls != "" && people >= 2500 {
		inn("gate", "a travellers' inn by the gate", pick("First roof inside the gate: cheap, loud, and the stabling is honest",
			"Late arrivals shut out at dusk sleep in its barn outside the wall, for a price"))
	}
	if people >= 9000 {
		inn("edge", "an alehouse", pick("The watch looks in twice a night and is bought a drink each time",
			"Dice in the cellar, and a door to the next street that the regulars know"))
	}
	if people >= 30000 {
		inn("keep", "a house for people of quality", pick("Takes guests only on a letter of introduction, and reads the letter carefully",
			"Envoys lodge here, and so do those paid to listen to them"))
	}

	// ---- shops --------------------------------------------------------------
	if g, ok := goodDealers[t.good]; ok {
		note := "The trade this town lives by is weighed, graded and priced here, and the price is known in three countries within the month"
		c.Venues = append(c.Venues, PlanVenue{Kind: VenueShop, Name: g[1], What: g[0], Note: note, Keeper: person(), near: "market"})
	}
	var fit []shopTrade
	for _, s := range shopTrades {
		if s.has(t, people, wealth) {
			fit = append(fit, s)
		}
	}
	want := min(len(fit), max(2, min(6, 2+int(people/4000))))
	// The smithy and the bakery first, then the others as they are drawn.
	rest := fit[min(2, len(fit)):]
	rnd.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	for _, s := range fit[:want] {
		keeper := person()
		name := fmt.Sprintf(s.sign, keeper)
		if keeper == "" {
			name = strings.TrimPrefix(strings.TrimPrefix(s.what, "an "), "a ")
			name = "The " + strings.ToUpper(name[:1]) + name[1:]
		}
		c.Venues = append(c.Venues, PlanVenue{Kind: VenueShop, Name: name, What: s.what, Note: s.notes[rnd.IntN(len(s.notes))], Keeper: keeper, near: s.near})
	}

	// ---- temples ------------------------------------------------------------
	house := "Temple"
	if m.temple != "" {
		house = m.temple
	}
	temples := 1 + min(2, int(people/30000))
	faiths := append([]string{t.faith}, t.otherFaiths...)
	var priest string
	for k := 0; k < temples; k++ {
		faith := ""
		if k < len(faiths) {
			faith = faiths[k]
		}
		v := PlanVenue{Kind: VenueTemple, Keeper: person(), near: "temple"}
		switch {
		case k == 0 && faith != "" && people >= 15000:
			v.Name, v.What = "Great "+house+" of "+faith, "the chief house of "+faith+" in the town"
			v.Note = pick("Its doors have not been shut in living memory, and its treasury is the safest room in the country",
				"Pilgrims fill the steps on holy days, and pickpockets work the pilgrims")
		case k == 0 && faith != "":
			v.Name, v.What = house+" of "+faith, "the town's house of "+faith
			v.Note = pick("Keeps the town's records of births, debts and boundaries, and is asked to settle disputes over all three",
				"Feeds the poor on holy days and remembers who gave nothing toward it")
		case faith != "":
			v.Name, v.What = house+" of "+faith, "a house of "+faith+", which fewer here hold to"
			v.Note = pick("Tolerated, taxed, and watched: its people keep their heads down and their doors barred on the other faith's feast days",
				"Older than the temple that overshadows it, as its keepers will tell anyone who stands still")
		case k == 0:
			v.Name, v.What = "The "+house, "the town's temple"
			v.Note = "Keeps the town's records and its calendar, and rings the hours"
		default:
			v.Name, v.What = "The Old Shrine", "a shrine older than the town's temple"
			v.Note = "No one is sure any longer what it was raised to, and no one cares to pull it down"
			if taken[v.Name] {
				v.Name, v.What = "The Wayfarers' Shrine", "a shrine kept by those passing through"
				v.Note = "Travellers leave a coin on the way out of town and another if they come back"
			}
			taken[v.Name] = true
		}
		if k == 0 {
			priest = v.Keeper
		}
		c.Venues = append(c.Venues, v)
	}

	// ---- people worth knowing -----------------------------------------------
	note := func(p PlanPerson) { c.Notables = append(c.Notables, p) }
	keepName := "the castle"
	switch {
	case m.keep != "":
		keepName = m.keep
	case t.Capital && wealth < 90:
		keepName = "The Citadel"
	case t.Capital:
		keepName = "The Palace"
	}
	castle := t.Capital || people >= 8000
	switch {
	case t.ruler != "":
		note(PlanPerson{Name: t.ruler, Role: "ruler of " + t.Country, At: keepName,
			Note: pick("Holds court here, and is said to read every petition, which is why so few are answered",
				"Seldom seen in the streets; what the town knows of its ruler it knows from the heralds and the tax")})
	case t.Capital:
		note(PlanPerson{Name: person(), Role: "steward of " + t.Country, At: keepName,
			Note: "Runs the country's business from day to day, and is blamed for all of it"})
	case people >= 5000:
		at := ""
		if castle {
			at = keepName
		}
		note(PlanPerson{Name: person(), Role: "mayor", At: at,
			Note: pick("Elected by the guilds and owned by two of them; fair enough to strangers who pay their dues",
				"In the tenth year of an office meant to last three, and nobody has found the nerve to say so")})
	default:
		note(PlanPerson{Name: person(), Role: "reeve",
			Note: pick("Collects the lord's due, settles the fights over boundary stones, and would like someone else to do both",
				"Knows every family's business back four generations, and uses it")})
	}
	if walls != "" {
		note(PlanPerson{Name: person(), Role: "captain of the watch", At: "the gate",
			Note: pick("Short of men and long on suspicion: strangers are asked their business twice",
				"Can be persuaded to open the gate after dark, and remembers who asked")})
	}
	if t.Port {
		note(PlanPerson{Name: person(), Role: "harbour master", At: "the harbour",
			Note: pick("Knows every hull that has tied up here in twenty years, and what each was really carrying",
				"Assigns the berths, and the good ones go to captains who bring gifts")})
	}
	if priest != "" {
		role := "priest of the temple"
		if t.faith != "" {
			role = "high priest of " + t.faith
			if people < 15000 {
				role = "priest of " + t.faith
			}
		}
		note(PlanPerson{Name: priest, Role: role, At: c.Venues[len(c.Venues)-temples].Name,
			Note: pick("Learned, patient and in need of someone to carry a letter that cannot go by the usual roads",
				"Preaches against the moneychangers and banks with them")})
	}
	if people >= 3000 {
		what := "the richest merchant in town"
		if g, ok := goodDealers[t.good]; ok {
			what = "master of the guild, and " + g[0] + " by trade"
		}
		note(PlanPerson{Name: person(), Role: what, At: "the market",
			Note: pick("Is owed money by half the council and owes it to the other half",
				"Looking for guards for a caravan, and vague about what it carries")})
	}
	if people >= 6000 || t.Port {
		at := "the poor streets"
		if t.Port {
			at = "the harbour"
		}
		note(PlanPerson{Name: person(), Role: pick("a fence", "a smuggler", "the beggars' spokesman", "a broker of information"), At: at,
			Note: pick("Can find anything or anyone for a price, and the price is seldom money",
				"The watch knows the name and the trade and has never managed to hold both in one room")})
	}
	if people >= 8000 && wealth >= 110 {
		note(PlanPerson{Name: person(), Role: pick("a scholar", "an astrologer", "a physician"),
			Note: pick("Has spent thirty years on one question and will pay well for anything that bears on it",
				"Consulted by the great, quietly, and by everyone else when the great are not looking")})
	} else if people < 3000 {
		note(PlanPerson{Name: person(), Role: pick("the herb-wife", "the miller", "the ferryman", "the old soldier"),
			Note: pick("Has seen more of the country around than anyone, and will talk of it for company",
				"The one person in town who will tell a stranger the truth, mostly")})
	}
	return c
}

// place puts the venues of a town on its plan: each in a block of the part
// of town it belongs in, the temples on the plan's temples.
func (c *TownContents) place(pl *Plan) {
	type spot struct {
		at       vec
		district string
		used     bool
	}
	var spots []spot
	for _, b := range pl.Blocks {
		if b.District == DistrictSuburb || b.District == DistrictCastle || b.District == DistrictTemple || len(b.Points) == 0 {
			continue
		}
		var mid vec
		for _, p := range b.Points {
			mid = mid.add(vec{p[0], p[1]})
		}
		spots = append(spots, spot{at: mid.mul(1 / float64(len(b.Points))), district: b.District})
	}
	market := vec{pl.Market[0], pl.Market[1]}
	anchors := map[string][]vec{"market": {market}}
	var temples []PlanPlace
	for _, p := range pl.Places {
		at := vec{p.X, p.Y}
		switch p.Kind {
		case "gate":
			anchors["gate"] = append(anchors["gate"], at)
		case "harbour":
			anchors["harbour"] = append(anchors["harbour"], at)
		case "keep":
			anchors["keep"] = append(anchors["keep"], at)
		case "temple":
			temples = append(temples, p)
		}
	}
	// The edge of town: the block farthest from the market.
	sort.SliceStable(spots, func(i, j int) bool { return spots[i].at.sub(market).len() < spots[j].at.sub(market).len() })
	if len(spots) > 0 {
		anchors["edge"] = []vec{spots[len(spots)-1].at}
	}
	turn := map[string]int{}
	nextTemple := 0
	for i := range c.Venues {
		v := &c.Venues[i]
		if v.Kind == VenueTemple {
			if nextTemple < len(temples) {
				v.X, v.Y, v.District = temples[nextTemple].X, temples[nextTemple].Y, DistrictTemple
				nextTemple++
				continue
			}
			v.near = "market"
		}
		from := anchors[v.near]
		if len(from) == 0 {
			from = anchors["market"]
		}
		// The gates and harbours in turn, so two inns do not share one.
		a := from[turn[v.near]%len(from)]
		turn[v.near]++
		best, d0 := -1, math.Inf(1)
		for k, s := range spots {
			if d := s.at.sub(a).len(); !s.used && d < d0 {
				best, d0 = k, d
			}
		}
		if best < 0 {
			v.X, v.Y = math.Round(a.x*10)/10, math.Round(a.y*10)/10
			continue
		}
		spots[best].used = true
		v.X, v.Y, v.District = math.Round(spots[best].at.x*10)/10, math.Round(spots[best].at.y*10)/10, spots[best].district
	}
}

// TownBook tells what is in the town with a number, as the route finder
// counts the world's towns, without a region or a plan: for a book. false
// for a number the world has no town of.
func TownBook(w World, site int) (TownContents, bool) {
	if w.Countries == nil || site < 0 || site >= len(w.Countries.Table)+len(w.Countries.Cities) {
		return TownContents{}, false
	}
	return newTownBooks(w).of(site), true
}

// TownBooks tells what is in each of several towns of a world.
type TownBooks struct {
	towns *townReader
	namer *countries.StateNamer
}

func newTownBooks(w World) *TownBooks {
	return &TownBooks{towns: newTownReader(w), namer: peopleNamer(w.Countries, w.MasterSeed)}
}

// NewTownBooks reads the towns of a world for a book; nil for a world
// without countries.
func NewTownBooks(w World) *TownBooks {
	if w.Countries == nil {
		return nil
	}
	return newTownBooks(w)
}

// Of is what is in the town with a number; the number must be one of the
// world's towns.
func (b *TownBooks) Of(site int) TownContents { return b.of(site) }

func (b *TownBooks) of(site int) TownContents {
	t, _, _ := b.towns.town(site)
	return contentsOf(t, b.towns.w.MasterSeed, b.namer)
}

// peopleNamer names the people of towns in the languages of a world; nil
// for a world without any.
func peopleNamer(c *world.Countries, seed uint64) *countries.StateNamer {
	if c == nil || len(c.Languages) == 0 {
		return nil
	}
	return countries.NewStateNamer(c, uint64(rng.Derive(seed, "town-people")))
}
