package export

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// Tables for the table: for every hex of a hex map a d6 of encounters and a
// few rumours, made from what the world knows of the hex. The hazards that
// threaten it, the ruin in it, the quarrel over it and the trade through it
// come first; what is left of the six is filled from its ground. The same
// hex of the same world always gets the same tables.

// HexFacts is what the tables of one hex are made from.
type HexFacts struct {
	Hex string
	// Terrain is the ground as the key names it, and Water says it is sea or lake.
	Terrain string
	Water   bool
	Country string
	River   bool
	Road    bool
	Bridge  bool
	// Settlement is the largest place in the hex and Kind what it is:
	// "capital", "city", "town" or "village".
	Settlement, Kind string
	Sights           []string
	Ruin             string
	Minority         string
	// Hazards are the keys of the hazards that threaten the hex: "volcano",
	// "earthquake", "cyclone", "flood".
	Hazards []string
	// Dispute is the quarrel over the land of the hex, nil for none.
	Dispute *HexDispute
	// Trade is the good most carried along the trade route through the hex,
	// "" for none; a sea lane on water, a road on land.
	Trade string
	// Closed is the road through the hex that a quarrel has closed, nil for none.
	Closed *HexClosed
	// Market is the good the hex's town deals most in, where the trade of
	// the world runs through it.
	Market string
	// Rivals are the countries its country trades little with.
	Rivals []string
	// Weather is the hex's weather as a die to roll for each season, a line
	// a season; nil for a world without months.
	Weather []string
	// Wildlife is the beasts and plants that live in the hex, and the herds
	// and crops kept there.
	Wildlife []HexSpecies
	// Lair is the lair of a monster in the hex or near it, nil for none.
	Lair *HexLair
}

// HexSpecies is one kind of beast or plant of a hex.
type HexSpecies struct {
	// Name is what the people of the land call it and Common what it is:
	// "veshkar", "grey antelope".
	Name, Common string
	Plant        bool
	// Monster marks a thing out of a tale.
	Monster bool
	// Domestic marks a herd the people of the hex keep or a crop they sow.
	Domestic bool
	// Danger runs from 0, harmless, to 3, deadly.
	Danger int
	// Meet is how travellers come on it and Told what is said of it, each a
	// whole line; Told may be "".
	Meet, Told string
}

// Called is a kind as a list names it: "veshkar (grey antelope)".
func (s HexSpecies) Called() string { return s.Name + " (" + s.Common + ")" }

// HexLair is the lair of a monster in a hex or near it.
type HexLair struct {
	// Name is the place and Title the monster with it: "the red dragon of
	// Kelmar Crag". Tale is what is told of it, and Here says the lair is
	// in the hex itself.
	Name, Title, Tale string
	Here              bool
}

// HexDispute is land two countries quarrel over.
type HexDispute struct {
	// Name is the largest town on the land, Deposit the mine or saltworks it
	// is about ("" for none), and Reason why the claimant wants it.
	Name, Holder, Claimant, Deposit, Reason string
}

// HexClosed is a road closed by a quarrel between two countries.
type HexClosed struct {
	Between [2]string
	Over    string
}

// dice is a small generator of its own, so the tables do not change when
// anything else that draws numbers does.
type dice uint64

func newDice(seed uint64, hex string) *dice {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d/%s", seed, hex)
	d := dice(h.Sum64() | 1)
	return &d
}

func (d *dice) next() uint64 {
	*d += 0x9e3779b97f4a7c15
	z := uint64(*d)
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (d *dice) n(n int) int { return int(d.next() % uint64(n)) }

func (d *dice) pick(lines ...string) string { return lines[d.n(len(lines))] }

// some takes n of the lines, no line twice, in an order of the dice's.
func (d *dice) some(lines []string, n int) []string {
	pool := append([]string(nil), lines...)
	for i := len(pool) - 1; i > 0; i-- {
		j := d.n(i + 1)
		pool[i], pool[j] = pool[j], pool[i]
	}
	return pool[:min(n, len(pool))]
}

// ground is the kind of country a terrain's name stands for.
func ground(terrain string, water bool) string {
	t := strings.ToLower(terrain)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(t, w) {
				return true
			}
		}
		return false
	}
	switch {
	case water && has("lake"):
		return "lake"
	case water || has("sea", "ocean"):
		return "sea"
	case has("ice", "tundra", "glacier", "polar"):
		return "cold"
	case has("mountain", "peak", "alpine"):
		return "mountain"
	case has("marsh", "swamp", "mangrove", "wetland", "bog"):
		return "marsh"
	case has("desert", "dune", "barren"):
		return "desert"
	case has("forest", "jungle", "taiga", "wood"):
		return "forest"
	case has("hill"):
		return "hills"
	}
	return "open"
}

// commonplace is what is met on each kind of ground when nothing else is known of a hex.
var commonplace = map[string][]string{
	"sea": {
		"A fishing boat, far from any harbour, low in the water with its catch",
		"A squall: an hour of hard wind and rain, then clear sky",
		"Wreckage adrift: spars, a cask, a length of painted rail",
		"A pod of whales, blowing; the sailors count it luck",
		"Dead calm. Nothing moves until the evening wind",
		"A sail on the horizon that keeps its distance all day",
		"Seabirds diving on a shoal: land or a reef is not far",
		"A heavy swell from a storm somewhere else",
	},
	"lake": {
		"A fisher's skiff working nets close to the reeds",
		"Mist on the water until the sun is high",
		"A ferry raft poled by a family who live aboard it",
		"Wildfowl by the thousand, rising all at once",
		"A sudden wind off the land that raises a short, steep chop",
		"An island with a single hut on it, and smoke",
	},
	"cold": {
		"A hunting party on the ice, wary and well armed",
		"A whiteout: the wind takes the track and every landmark",
		"A herd on the move, and wolves trailing it",
		"A cairn with a frozen offering, the mark of someone's route",
		"Meltwater has cut the way: a detour of half a day",
		"A trapper's line of snares, and the trapper watching from cover",
		"A lone traveller, frostbitten, who will trade news for a fire",
		"The remains of a camp, a season old, left in a hurry",
	},
	"mountain": {
		"A rockfall has closed the path; clearing it or going round costs half a day",
		"Herders moving their flock between the high pasture and the low",
		"A shrine at the pass, with a keeper who knows the weather",
		"Bandits hold the narrow place and ask a toll",
		"Cloud comes down: nothing can be seen past ten paces",
		"A prospector with a laden mule and a closed mouth",
		"A mountain cat, hungry, following at a distance",
		"A rope bridge, old; one in six of its planks is rotten",
	},
	"hills": {
		"Shepherds and their dogs, suspicious of strangers",
		"A hill fort, long empty, that would make a dry camp",
		"A pedlar with a pack of pins, salt and gossip",
		"Riders on the skyline who are gone when looked for again",
		"A standing stone with fresh flowers at its foot",
		"A deep lane between banks, good for an ambush",
		"A charcoal burner's camp, three smoking mounds and a hut",
		"A patrol on its round, bored and glad to talk",
	},
	"forest": {
		"Woodcutters with a wagon of timber and an eye on the light",
		"The path forks and neither way is marked",
		"A hunter who has lost a hound and will pay to have it found",
		"Outlaws living under the trees; they watch before they show themselves",
		"A boar with young, in a temper",
		"A clearing with a ring of old stumps and one new grave",
		"A hermit who keeps bees and knows every path",
		"Fallen trees across the way after a storm",
	},
	"marsh": {
		"A fowler in a flat boat who will guide for a price",
		"The causeway is under water for a stretch: wade or wait",
		"Biting flies in clouds; no one sleeps well tonight",
		"A fever village on stilts, wary of travellers",
		"Lights over the reeds at dusk, moving against the wind",
		"A reed cutter's raft, stacked high",
		"Sucking mud where the path looked firm",
		"An eel trapper who sells what he cannot eat",
	},
	"desert": {
		"A caravan resting through the heat of the day at a well",
		"A dust storm: shelter or lose the way",
		"The well is dry; the next is a day on",
		"Nomads with their herd, generous with water and curious",
		"Bones of a pack animal, picked clean, the harness still on them",
		"A salt gatherer's camp on the edge of a pan",
		"Raiders who shadow travellers until nightfall",
		"A ruin of mud brick, half under the sand, with shade",
	},
	"open": {
		"Farmers on the way to market with a cart",
		"A herd being driven to new grass, and its drovers",
		"A patrol on its round, asking where travellers are bound",
		"A wandering player with a fiddle and the news of three towns",
		"A grass fire in the distance, and the wind turning",
		"A roadside shrine where travellers leave a coin",
		"Horse traders with a string of animals, some of them good",
		"A beggar who was a soldier and remembers the country well",
	},
}

// HexTables makes the tables of one hex: six encounters, the commonplace
// first and what is the hex's own last, and what is told of it. seed is the
// world's.
func HexTables(seed uint64, f HexFacts) (encounters, rumours []string) {
	d := newDice(seed, f.Hex)
	kind := ground(f.Terrain, f.Water)
	here := f.Country
	if here == "" {
		here = "no one's land"
	}
	var own []string
	add := func(line string) { own = append(own, line) }
	tell := func(line string) { rumours = append(rumours, line) }

	// A hazard lies over many hexes at once: it shows in half of them, and is
	// talked of in a third, so that a whole range does not read alike.
	for _, h := range f.Hazards {
		meet, told := d.n(2) == 0, d.n(3) == 0
		var met, said string
		switch h {
		case "volcano":
			met = d.pick("The ground is warm and the air smells of sulphur: ash is falling from a vent upwind",
				"A new crack in the slope breathes steam; the animals will not pass it",
				"A field of black glass and cinders, sharp underfoot, where a village stood",
				"Hot springs, and bathers who swear the water cures; it has scalded one of them")
			said = d.pick("The mountain smoked when the old folk were young, and they say it is due again",
				"The springs have run hot this season, which they did before the last eruption",
				"Birds have left the high slopes, and the herders are bringing their flocks down early")
		case "earthquake":
			met = d.pick("A tremor: stones roll, a wall is down, and the well has gone muddy",
				"The ground has dropped a man's height across the way since the last shaking",
				"A village rebuilding after the shaking, short of hands and timber",
				"A landslip has dammed a stream; the pool behind it grows by the hour")
			said = d.pick("The earth shook here not long ago; no one builds in stone any more",
				"The dogs howled all night before the last shaking, and they howled again this week",
				"A crack opened in the hillside and something old was seen in it before it closed")
		case "cyclone":
			if f.Water {
				met = d.pick("A great storm off the warm sea: run for shelter or be driven before it for two days",
					"A long oily swell and a brassy sky: a great storm is a day off")
			} else {
				met = d.pick("A great storm off the sea: two days of wind and rain in which nothing travels",
					"Roofs gone and trees flat from the last great storm; people are rebuilding",
					"A ship thrown far up the shore by the last great storm, and people stripping it")
			}
			said = d.pick("The storm season is close, and the fishers have hauled their boats high",
				"The last great storm took the sea wall, and there is no money to raise it again")
		case "flood":
			met = d.pick("The river is over its banks: the ford is gone and the low road is under water",
				"Fields under water and families camped on the high ground with their animals",
				"A dyke gang at work, pressing every passer-by to carry earth for an hour")
			said = d.pick("When the snows melt upstream this whole plain goes under; the mark is on the walls",
				"The dyke upstream is rotten, everyone knows it, and no one will pay to mend it")
		}
		if meet && met != "" {
			add(met)
		}
		if told && said != "" {
			tell(said)
		}
	}
	if f.Ruin != "" {
		add(d.pick("Among the stones of "+f.Ruin+": people digging for what the last to live there left behind",
			"Smoke from the ruin of "+f.Ruin+": someone is living there again, and does not want company",
			"A keeper tends the one roof left standing at "+f.Ruin+" and tells its story for a coin"))
		tell(d.pick("They did not leave "+f.Ruin+" empty-handed, they say, and not everything was carried away",
			"No one from here sleeps at "+f.Ruin+"; ask why and they change the subject"))
	}
	if l := f.Lair; l != nil {
		if l.Here {
			add(d.pick("Scorched ground, old bones and no birdsong: this is the country of "+l.Title,
				"Bounty hunters camped short of "+l.Name+", arguing over who goes in first",
				"A cairn of offerings beside the track, left for "+l.Title+" by people who would rather not meet it"))
		}
		tell(l.Tale)
	}
	if q := f.Dispute; q != nil {
		what := q.Name
		if q.Deposit != "" {
			what = q.Deposit
		}
		add(d.pick("Soldiers of "+q.Holder+" stop travellers and ask whom they hold "+what+" to belong to",
			"Riders of "+q.Claimant+", scouting land they call their own, and not keen to be seen",
			"A village split over "+what+": half its people would rather answer to "+q.Claimant))
		line := q.Claimant + " claims " + what + ", which " + q.Holder + " holds"
		if q.Reason != "" {
			line += ". " + q.Reason
		}
		tell(line)
	}
	if c := f.Closed; c != nil {
		other := c.Between[0]
		if other == f.Country {
			other = c.Between[1]
		}
		over := ""
		if c.Over != "" {
			over = " over " + c.Over
		}
		add("A barrier across the road and a guard post: the way to " + other + " is closed" + over)
		tell("The road to " + other + " is shut" + over + ", but there is a guide who takes people across by night")
	}
	if f.Trade != "" {
		if f.Water {
			add(d.pick("A merchant ship deep-laden with "+f.Trade+", her master anxious about the weather",
				"Two traders in company, carrying "+f.Trade+", who signal for news of what lies ahead"))
			tell("The ships with " + f.Trade + " all pass this way, and someone has been counting them")
		} else {
			add(d.pick("A caravan carrying "+f.Trade+", with hired guards who look at everyone twice",
				"A wagon of "+f.Trade+" with a broken axle, and a carter who will pay for help"))
			tell(d.pick("The price of "+f.Trade+" has doubled since the spring: someone is buying all of it",
				"A load of "+f.Trade+" went missing on this road, guards and all"))
		}
	}
	if f.Settlement != "" {
		switch f.Kind {
		case "capital":
			add(d.pick("A procession from the court leaving "+f.Settlement+": outriders clear the road",
				"A crowd at the gate of "+f.Settlement+": a proclamation is being read"))
		case "village":
			add("The people of " + f.Settlement + " at work in their fields, who stop to stare")
		default:
			add(d.pick("Market day at "+f.Settlement+": the road is full of carts and the inns are full",
				"The watch of "+f.Settlement+" searching everyone who comes in, and not saying for what"))
		}
		if f.Market != "" {
			tell(f.Settlement + " deals most in " + f.Market + ": a buyer there pays well and asks little")
		}
	}
	for _, s := range f.Sights {
		add("Travellers who have come a long way to see " + s + ", and a guide who lives off them")
	}
	if f.Minority != "" {
		add("A " + f.Minority + " village that keeps its own tongue and customs, and its distance from the officers of " + here)
		tell("The " + f.Minority + " here have no love for " + here + ", and messengers come to them from over the border")
	}
	if len(f.Rivals) > 0 && !f.Water {
		tell(here + " and its rival " + d.pick(f.Rivals...) + " are a hair from blows; recruiters are on the roads")
	}
	if f.Bridge {
		add("A bridge with a toll keeper, and an argument going on about the toll")
	} else if f.River && !f.Water {
		add(d.pick("A ferry at the river, the ferryman on the far bank and in no hurry", "A barge aground in the river and its crew trying to float it off"))
	}
	if f.Road && f.Trade == "" && f.Closed == nil {
		add(d.pick("A courier riding hard, who does not stop", "Pilgrims on the road, singing, glad of company"))
	}
	if f.Country == "" && !f.Water {
		add("Outlaws who answer to no country: this land has no lord, and they know it")
	}

	// The beasts and plants of the place: a beast and a plant where both
	// live there, met one hex in two each so that a whole plain does not
	// read alike, and the dangerous ones talked of.
	var wild []string
	var beasts, plants, monsters, kept []HexSpecies
	for _, s := range f.Wildlife {
		switch {
		case s.Domestic:
			if s.Meet != "" {
				kept = append(kept, s)
			}
		case s.Monster:
			monsters = append(monsters, s)
		case s.Plant:
			plants = append(plants, s)
		default:
			beasts = append(beasts, s)
		}
	}
	if len(beasts) > 0 {
		s := beasts[d.n(len(beasts))]
		wild = append(wild, s.Meet)
		if s.Told != "" && d.n(3) == 0 {
			tell(s.Told)
		}
	}
	if len(plants) > 0 && d.n(2) == 0 {
		s := plants[d.n(len(plants))]
		wild = append(wild, s.Meet)
		if s.Told != "" && d.n(3) == 0 {
			tell(s.Told)
		}
	} else if len(kept) > 0 && len(f.Wildlife) > 0 && d.pick("herd", "none", "none") == "herd" {
		// Where no plant is met, a herd of the people's may be.
		wild = append(wild, kept[d.n(len(kept))].Meet)
	}

	// A monster of the place is met as well, and talked of more than not.
	met := 0
	if len(monsters) > 0 {
		s := monsters[d.n(len(monsters))]
		wild = append(wild, s.Meet)
		met = 1
		if s.Told != "" && d.n(2) == 0 {
			tell(s.Told)
		}
	}

	// Four of the hex's own at most, three where its beasts are known and
	// one fewer where a monster is met, and the rest of the six from its
	// ground.
	own = d.some(own, 4-min(1, len(wild))-met)
	common := d.some(commonplace[kind], 6-len(own)-len(wild))
	encounters = append(append(common, wild...), own...)
	if len(rumours) > 4 {
		rumours = d.some(rumours, 4)
	}
	if rumours == nil {
		rumours = []string{}
	}
	return encounters, rumours
}

// HexEntry is one hex of the booklet: what it holds and its tables.
type HexEntry struct {
	HexFacts
	Encounters, Rumours []string
}

// notable says a hex has a place in the booklet: land, or water with
// something of its own on it.
func (e HexEntry) notable() bool {
	return !e.Water || e.Trade != "" || len(e.Hazards) > 0 || len(e.Sights) > 0
}

// HexTablesMarkdown writes the tables of a hex map as a booklet: a hex a
// heading, by its number. Open water with nothing of its own is left out;
// about says so, and what map the numbers are of.
func HexTablesMarkdown(title, about string, entries []HexEntry) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\nRoll a d6 for an encounter when the travellers enter a hex or make camp in it. The first entries are what the ground brings anywhere like it, then come the beasts and plants of the place by the names its people give them, and the last are the hex's own. Rumours are what is told of the hex in the nearest inn: true as far as the world knows. Weather is a die to roll for the day's weather in each season, its faces shared out by how often each kind of day comes there.\n", title, about)
	left := 0
	for _, e := range entries {
		if !e.notable() {
			left++
			continue
		}
		fmt.Fprintf(&b, "\n## %s · %s", e.Hex, e.Terrain)
		if e.Country != "" {
			fmt.Fprintf(&b, " · %s", e.Country)
		}
		b.WriteString("\n\n")
		var has []string
		if e.Settlement != "" {
			has = append(has, fmt.Sprintf("%s (%s)", e.Settlement, e.Kind))
		}
		if e.Ruin != "" {
			has = append(has, "the ruin of "+e.Ruin)
		}
		has = append(has, e.Sights...)
		if e.Road {
			has = append(has, "a road")
		}
		if e.River {
			has = append(has, "a river")
		}
		if len(e.Hazards) > 0 {
			dangers := make([]string, len(e.Hazards))
			for i, h := range e.Hazards {
				dangers[i] = map[string]string{"volcano": "eruptions", "earthquake": "earthquakes", "cyclone": "great storms", "flood": "floods"}[h]
			}
			has = append(has, "danger of "+list(dangers))
		}
		if len(has) > 0 {
			fmt.Fprintf(&b, "Here: %s.\n\n", strings.Join(has, "; "))
		}
		for k, line := range e.Encounters {
			fmt.Fprintf(&b, "%d. %s\n", k+1, line)
		}
		if len(e.Rumours) > 0 {
			b.WriteString("\nRumours:\n\n")
			for _, line := range e.Rumours {
				fmt.Fprintf(&b, "- %s\n", line)
			}
		}
		var wild, kept []string
		for _, s := range e.Wildlife {
			if s.Domestic {
				kept = append(kept, s.Called())
			} else {
				wild = append(wild, s.Called())
			}
		}
		if len(wild) > 0 {
			fmt.Fprintf(&b, "\nBeasts and plants: %s.\n", strings.Join(wild, ", "))
		}
		if len(kept) > 0 {
			fmt.Fprintf(&b, "\nHerds and crops: %s.\n", strings.Join(kept, ", "))
		}
		if len(e.Weather) > 0 {
			b.WriteString("\nWeather:\n\n")
			for _, line := range e.Weather {
				fmt.Fprintf(&b, "- %s\n", line)
			}
		}
	}
	if left > 0 {
		fmt.Fprintf(&b, "\n## Open water\n\nOpen water with nothing of its own, %d of the hexes, shares one table.\n\n", left)
		for k, line := range commonplace["sea"][:6] {
			fmt.Fprintf(&b, "%d. %s\n", k+1, line)
		}
	}
	return []byte(b.String())
}
