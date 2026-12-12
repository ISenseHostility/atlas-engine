package lore

import (
	"fmt"
	"sort"
	"strings"

	"planet/internal/folk"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// How each people lives. A culture is a language and the land it is
// spoken on; here it is given a way of life read off that land and what
// the world already knows of the people: they dress in what their herds
// and fields give and their weather asks, build of what is to hand, eat
// what they grow, keep feasts in the months of their own calendar and in
// memory of what happened to them, rank themselves as their states are
// ruled, and bury their dead as the ground allows.

// Festival is a feast a people keeps.
type Festival struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
	// When is the month it falls in, "" for one kept by no calendar.
	When string `json:"when,omitempty"`
	Text string `json:"text"`
}

// Customs is the way of life of one culture.
type Customs struct {
	Culture int    `json:"culture"`
	Name    string `json:"name"`
	// Race is the key of what manner of people they are.
	Race string `json:"race"`
	// Land says what country they live in, in a few words.
	Land      string     `json:"land"`
	Dress     string     `json:"dress"`
	Building  string     `json:"building"`
	Food      string     `json:"food"`
	Drink     string     `json:"drink"`
	Festivals []Festival `json:"festivals"`
	Customs   []string   `json:"customs"`
	Hierarchy string     `json:"hierarchy"`
	Burial    string     `json:"burial"`
	Arts      []string   `json:"arts"`
	// Borrowed says what they took from those who ruled them, "" for nothing.
	Borrowed string `json:"borrowed,omitempty"`
	// Countries are the countries they are the people of, the largest first.
	Countries []int `json:"countries"`
}

// kept is what a people keeps, by what each kind is in plain words.
type kept struct {
	herds, crops []*wildlife.Species
}

// has finds the first of some kinds among what is kept; nil for none.
func (k kept) has(kinds ...string) *wildlife.Species {
	for _, kind := range kinds {
		for _, list := range [][]*wildlife.Species{k.herds, k.crops} {
			for _, sp := range list {
				if strings.HasSuffix(sp.Common, kind) {
					return sp
				}
			}
		}
	}
	return nil
}

// called is a kind by the name its people give it, with what it is.
func called(sp *wildlife.Species) string {
	if sp.Name == "" || strings.EqualFold(sp.Name, sp.Common) {
		return sp.Common
	}
	return sp.Name + " (" + sp.Common + ")"
}

// tellCustoms gives every culture its way of life.
func (l *Lore) tellCustoms() {
	co := l.in.Countries
	l.Cultures = make([]Customs, len(co.Cultures))
	// The countries each culture is the people of.
	of := map[int][]int{}
	for _, c := range co.Table {
		of[c.Culture] = append(of[c.Culture], c.ID)
	}
	for cu := range of {
		ids := of[cu]
		sort.SliceStable(ids, func(a, b int) bool { return l.country(ids[a]).Population > l.country(ids[b]).Population })
	}
	// How often the states of each culture went to war.
	wars := map[int]int{}
	for i := range l.Moments {
		m := &l.Moments[i]
		if (m.Kind == world.EventWar || m.Kind == world.EventConquest) && len(m.Polities) > 0 {
			if p := l.polity(m.Polities[0]); p != nil {
				wars[p.Culture]++
			}
		}
	}
	mostWars := 1
	for _, n := range wars {
		mostWars = max(mostWars, n)
	}
	foreign := l.foreignRule()
	race := map[int]folk.Race{}
	for _, f := range l.in.Peoples {
		if rc, ok := folk.RaceOf(f.Race); ok {
			race[f.Culture] = rc
		}
	}

	for i, cu := range co.Cultures {
		c := &l.Cultures[i]
		c.Culture, c.Name, c.Countries = cu.ID, cu.Name, of[cu.ID]
		c.Race = folk.Human
		if rc, ok := race[cu.ID]; ok {
			c.Race = rc.Key
		}
		r := l.rand("customs", cu.ID)
		land := l.cultureLand(cu.ID)
		kind := land.kind()
		sea := land.coastal() > 0.2
		var k kept
		if b := l.in.Bestiary; b != nil {
			for _, sp := range b.Keeps(cu.ID) {
				if sp.Plant {
					k.crops = append(k.crops, sp)
				} else {
					k.herds = append(k.herds, sp)
				}
			}
		}
		main := 0
		if len(c.Countries) > 0 {
			main = c.Countries[0]
		}
		build, metal := 0, 0
		if l.Tech != nil && main >= 1 && main <= len(l.Tech.Countries) && l.Tech.Countries[main-1].Levels != nil {
			build, metal = l.Tech.Countries[main-1].Levels[artBuild], l.Tech.Countries[main-1].Levels[artMetal]
		}
		c.Land = wildlife.Habitats[land.main()].Name
		if c.Land == "" {
			c.Land = "open country"
		}
		if sea {
			c.Land += ", on the sea"
		}

		// Dress: what their herds and fields give, cut as the weather asks.
		cloth := "hides and furs"
		switch {
		case k.has("sheep", "llamas", "hill oxen", "pack camels", "goats") != nil && land.temp < 18:
			cloth = "wool from their " + k.has("sheep", "llamas", "hill oxen", "pack camels", "goats").Common
		case k.has("cotton") != nil:
			cloth = "cotton"
		case k.has("flax") != nil:
			cloth = "linen"
		case k.has("sheep", "goats", "pack camels") != nil:
			cloth = "light wool and goat hair"
		case kind == landWet || land.temp > 22:
			cloth = "bark cloth and plaited grass"
		case kind == landWood || (kind == landField && land.main() != wildlife.HabSteppe && len(k.crops) > 0):
			cloth = "hemp and nettle cloth"
		case k.has("herd deer", "cattle", "horses") != nil:
			cloth = "leather and felt"
		}
		cut := "belted tunics under long cloaks"
		switch {
		case land.cold < -8 || kind == landCold:
			cut = "hooded coats over two layers, fur inside, and boots stuffed with dry grass"
		case kind == landSand && land.temp > 18:
			cut = "loose robes to the ankle and a cloth wound over head and mouth against the sun and the dust"
		case land.temp > 23:
			cut = "a single wrapped cloth, and little above the waist in the heat"
		case kind == landHigh:
			cut = "quilted coats with sleeves long enough to cover the hands"
		}
		dye := []string{"madder red", "indigo", "weld yellow", "walnut brown", "lichen purple", "undyed white"}[(cu.ID+int(l.in.Seed%7))%6]
		if sea && r.Float64() < 0.4 {
			dye = "shell purple"
		}
		mark := []string{
			"the border of a coat is embroidered with the signs of the wearer's house",
			"a married woman binds her hair under a cap, and its shape says which valley she is from",
			"a sash of it is the mark of a freeholder, which no one else may wear",
			"men count their years in the knots of a cord at the belt",
		}[r.IntN(4)]
		c.Dress = fmt.Sprintf("They dress in %s: %s. Their colour is %s, and %s.", cloth, cut, dye, mark)

		// Building: of what is to hand.
		switch kind {
		case landWood:
			c.Building = "They build in timber: long halls with steep shingled roofs, the gable ends carved, the hearth in the middle of the floor."
		case landSand:
			c.Building = "They build in mud brick, thick-walled and flat-roofed: blank walls to the street, a courtyard with the well inside, and the roof to sleep on in summer."
		case landCold:
			c.Building = "They build low, of turf and unhewn stone, half sunk in the ground, with the byre under the same roof for the warmth of the beasts."
		case landHigh:
			c.Building = "They build in dry stone on terraces, under slate weighted with rocks against the wind, with a tower to each kindred."
		case landWet:
			c.Building = "They build on stilts above the flood, of cane and deep thatch, with the boats tied under the floor."
		default:
			c.Building = "They build in timber frames filled with clay, under thatch, each farm round its own yard and the villages round a green."
		}
		switch {
		case build >= 4:
			c.Building += " Their towns have mills on every stream and water brought in on arches."
		case build >= 2:
			c.Building += " Their great buildings are vaulted in stone."
		case build >= 1:
			c.Building += " Their great buildings are of dressed stone, roofed in timber."
		}
		if rc, ok := race[cu.ID]; ok && rc.Key != folk.Human {
			c.Building += fmt.Sprintf(" Being %s, they keep to %s.", rc.Plural, rc.Homes)
		}

		// Food and drink: what they grow, herd, catch and hunt.
		var parts []string
		staple := k.has("wheat", "rice", "maize", "rye", "barley", "millet", "sorghum", "oats", "tubers", "yams")
		if staple != nil {
			form := map[string]string{"wheat": "baked as bread", "rye": "baked as black bread", "barley": "boiled as porridge", "oats": "boiled as porridge", "rice": "steamed", "millet": "boiled thick and eaten with the fingers",
				"sorghum": "ground and baked flat", "maize": "ground and baked flat", "tubers": "roasted in the ashes", "yams": "pounded to a paste"}
			how := "eaten at every meal"
			for suffix, says := range form {
				if strings.HasSuffix(staple.Common, suffix) {
					how = says
				}
			}
			parts = append(parts, fmt.Sprintf("their staple is %s, %s", called(staple), how))
		} else {
			parts = append(parts, "they sow little, and live by their herds and what the land gives")
		}
		if milk := k.has("cattle", "sheep", "goats", "hill oxen", "pack camels", "herd deer", "water oxen", "llamas"); milk != nil {
			parts = append(parts, fmt.Sprintf("the %s give milk, cheese and meat for feast days", called(milk)))
		}
		if sea {
			parts = append(parts, "the sea gives fish, eaten fresh on the coast and salted inland")
		}
		if b := l.in.Bestiary; b != nil && main != 0 {
			for _, sp := range b.Of(main) {
				if sp.Hunted && !sp.Plant && !sp.Monster && strings.Contains(sp.Use, "meat") {
					parts = append(parts, fmt.Sprintf("%s is on the table when the hunt allows", called(sp)))
					break
				}
			}
		}
		c.Food = upper(strings.Join(parts, "; ")) + "."
		// Every drink they have the makings of; which one is theirs is
		// the people's own choice.
		var drinks []string
		if k.has("vines") != nil {
			drinks = append(drinks, "They drink wine, watered at noon and neat at night.")
		}
		if milk := k.has("horses", "pack camels", "herd deer", "hill oxen"); milk != nil {
			drinks = append(drinks, fmt.Sprintf("They drink the fermented milk of their %s, sour and faintly sparkling.", milk.Common))
		}
		if k.has("rice") != nil {
			drinks = append(drinks, "They drink rice wine, warmed.")
		}
		if k.has("barley", "sorghum", "millet", "wheat") != nil {
			drinks = append(drinks, "They drink beer, thick enough to count as food.")
		}
		if k.has("hive bees") != nil {
			drinks = append(drinks, "They drink mead, and at feasts too much of it.")
		}
		if k.has("rye", "oats", "tubers") != nil {
			drinks = append(drinks, "They drink a clear spirit, cold, in one swallow.")
		}
		if kind == landWet || land.temp > 23 {
			drinks = append(drinks, "They drink palm sap, sweet in the morning and strong by night.")
		}
		if kind == landWood || kind == landField {
			drinks = append(drinks, "They drink cider, and perry where the pears do better.")
		}
		if len(drinks) == 0 {
			drinks = append(drinks, "They drink an infusion of bitter leaves, and birch sap in spring.")
		}
		c.Drink = drinks[r.IntN(len(drinks))]

		// The feasts: of the turning year, of what happened to them, of
		// what they live by.
		months := l.monthsOf(cu.ID)
		in := func(part float64) string {
			if len(months) == 0 {
				return ""
			}
			return months[min(len(months)-1, int(part*float64(len(months))))].Name
		}
		name, says := l.word(cu.ID, "new", "sun")
		c.Festivals = append(c.Festivals, Festival{Name: name, Meaning: says, When: in(0),
			Text: "the turn of the year: debts are settled, the house is swept from the back to the door, and no fire is lit until the new sun is up"})
		if ch := l.in.Chronicle; ch != nil && main >= 1 && main <= len(ch.Lineage) {
			ln := ch.Lineage[main-1]
			var worst *world.Disaster
			for d := range ch.Disasters {
				dis := &ch.Disasters[d]
				if dis.Province >= 0 && dis.Province < len(l.in.History.Provinces) && l.in.History.Provinces[dis.Province].Culture == cu.ID && (worst == nil || dis.Severity > worst.Severity) {
					worst = dis
				}
			}
			switch {
			case ln.Origin == world.OriginSplit && ln.ParentName != "":
				name, says := l.word(cu.ID, "free", "day")
				c.Festivals = append(c.Festivals, Festival{Name: name, Meaning: says, When: in(0.45),
					Text: fmt.Sprintf("the day %s threw off the rule of %s, %s: the old banners are carried round the walls, and a straw governor is thrown in the river", l.countryName(main), ln.ParentName, ago(ln.FoundedYearsAgo))})
			case worst != nil:
				name, says := l.word(cu.ID, "dark", "night")
				c.Festivals = append(c.Festivals, Festival{Name: name, Meaning: says, When: in(0.7),
					Text: fmt.Sprintf("a night of lamps for those who died in the %s at %s, %s: no one eats until the last lamp has burned out", worst.Kind, worst.Town, ago(worst.YearsAgo))})
			case ln.Origin == world.OriginCollapse && ln.ParentName != "":
				name, says := l.word(cu.ID, "broken", "crown")
				c.Festivals = append(c.Festivals, Festival{Name: name, Meaning: says, When: in(0.45),
					Text: fmt.Sprintf("the day %s fell apart, %s: kept half as a mourning and half as a holiday, according to the house", ln.ParentName, ago(ln.FoundedYearsAgo))})
			}
		}
		switch {
		case k.has("sheep", "goats", "cattle", "hill oxen", "llamas", "herd deer", "horses") != nil && (kind == landHigh || kind == landCold || kind == landSand || land.main() == wildlife.HabSteppe):
			herd := k.has("sheep", "goats", "cattle", "hill oxen", "llamas", "herd deer", "horses")
			name, says := l.word(cu.ID, "green", "road")
			c.Festivals = append(c.Festivals, Festival{Name: name, Meaning: says, When: in(0.3),
				Text: fmt.Sprintf("the driving of the %s to the summer grass: the herds go through the village with bells on, and the young go with them", herd.Common)})
		case staple != nil:
			name, says := l.word(cu.ID, "full", "barn")
			c.Festivals = append(c.Festivals, Festival{Name: name, Meaning: says, When: in(0.6),
				Text: fmt.Sprintf("harvest home: the last of the %s is cut by the oldest hand in the village, and the masters serve the reapers at table", staple.Common)})
		case sea:
			name, says := l.word(cu.ID, "first", "net")
			c.Festivals = append(c.Festivals, Festival{Name: name, Meaning: says, When: in(0.2),
				Text: "the first catch of the season is given away whole, to whoever in the village has least"})
		}

		// Customs: what their life has taught them.
		warlike := float64(wars[cu.ID]) / float64(mostWars)
		var cs []string
		if kind == landSand || kind == landCold || land.main() == wildlife.HabSteppe {
			cs = append(cs, "A stranger is fed for three days before anyone may ask his business; to turn one away is a thing a family does not live down.")
		}
		if warlike > 0.5 {
			pay := "silver"
			if herd := k.has("cattle", "horses", "sheep", "pack camels", "herd deer"); herd != nil {
				pay = herd.Common
			}
			cs = append(cs, fmt.Sprintf("A quarrel between houses is settled by champions, and a death is paid for in %s: the price of every rank is known by heart.", pay))
		}
		if sea {
			cs = append(cs, "A boat is named by a child and never renamed, and no one whistles aboard.")
		}
		if tr := l.in.Trade; tr != nil && main >= 1 && main <= len(tr.Countries) && tr.Countries[main-1].Wealth > 0.55*world.WealthMax {
			cs = append(cs, "No bargain binds until both have drunk on it, and none made after dark binds at all.")
		}
		if len(months) > 0 {
			cs = append(cs, "A child bears the name of the month of its birth as a second name, and is thought to take after it.")
		}
		cs = append(cs, []string{
			"A husband goes to live in his wife's mother's house, and what he builds there is hers.",
			"A wife comes to her husband's house with her own herd mark, and what bears it stays hers.",
			"The youngest child inherits the house and the care of the old; the elder ones are given their share and sent out.",
			"Land is not sold: it is lent for a life, and goes back to the kindred.",
		}[r.IntN(4)])
		if rc, ok := race[cu.ID]; ok && rc.Key != folk.Human {
			cs = append(cs, upper(rc.Plural)+" are known as "+rc.Known+".")
		}
		if len(cs) > 4 {
			cs = cs[:4]
		}
		c.Customs = cs

		// Rank: as their states are ruled.
		g := l.government(main)
		switch {
		case main == 0:
			c.Hierarchy = "They live under rulers of another speech. Their own headmen settle what the law of the country leaves alone, and a family's standing is what its neighbours say it is."
		case g == nil:
			c.Hierarchy = "Standing goes by land held and by the age of a family in its place."
		case g.Kind == GovTribal:
			by := "the size of its herds"
			if len(k.herds) == 0 {
				by = "the number of its fighting men"
			}
			c.Hierarchy = "They are a people of kindreds: a kindred's standing is " + by + ", and within it the old are heard before the young."
		case g.Kind == GovMerchant:
			c.Hierarchy = "Rank is by guild, and within a guild by years as a master; a seat among the masters can be bought, and is not thought the worse of."
		case g.Kind == GovTheocracy:
			c.Hierarchy = "The keepers of the faith stand first, then those who have made the pilgrimage, then the rest; birth counts for less than either."
		case g.Kind == GovRepublic:
			c.Hierarchy = "The citizens of the towns vote and hold office; the country people do neither, and say they are the better for it."
		case g.Kind == GovEmpire:
			c.Hierarchy = "The old families of the conquering people stand above everyone; under them a subject may rise by service, and many have."
		default:
			c.Hierarchy = "There are nobles by birth, freeholders who owe a spear, and tenants who owe a share of the crop; a freeholder may be raised, a tenant seldom."
		}
		if g != nil && strings.HasPrefix(g.Succession, "The eldest child") {
			c.Hierarchy += " A daughter inherits as a son does."
		}

		// The dead: as the ground allows.
		switch {
		case sea && r.Float64() < 0.5:
			c.Burial = "The dead are given to the sea in a weighted shroud, and a stone is set on the shore with the others of the house."
		case kind == landHigh:
			c.Burial = "The dead are laid out on a high rock for the birds; the bones are gathered after a year and walled into the house terrace."
		case kind == landWood:
			c.Burial = "The dead are burned on a pyre of nine woods, and a tree is planted over the ashes; a family's grove is its record."
		case kind == landSand:
			c.Burial = "The dead are laid in tombs cut in the rock, facing the sunrise, with a jar of water for the road."
		case kind == landCold:
			c.Burial = "The dead lie under cairns, since the ground cannot be dug; one who dies in winter waits in the snow for the thaw."
		case kind == landWet:
			c.Burial = "The dead are set on platforms above the flood line, and the bones are later sunk in the river in a clay pot."
		default:
			c.Burial = "The dead are buried in the earth of their own fields; the great lie under barrows that can be seen from the road."
		}
		c.Burial += []string{" Mourners wear undyed cloth for a year.", " The name of the dead is not spoken until a child is born to take it.", " On the day of the dead a place is laid for them at table.", " The mourning ends with a feast, at which only good is said."}[r.IntN(4)]

		// Arts: what they have to make them of.
		var arts []string
		switch {
		case kind == landWood:
			arts = append(arts, "woodcarving: door posts, ship prows and the knotwork that covers both")
		case cloth != "hides and furs" && cloth != "bark cloth and plaited grass":
			arts = append(arts, "weaving: every district has its own pattern, and a rug is a dowry")
		case kind == landCold:
			arts = append(arts, "carving in bone and horn, done through the dark months")
		default:
			arts = append(arts, "basketry and beadwork, the patterns handed from mother to daughter")
		}
		switch {
		case metal >= 3:
			arts = append(arts, "metalwork: inlaid blades and cast bronze doors")
		case kind == landSand || kind == landField:
			arts = append(arts, "pottery, painted with the beasts of the country")
		}
		horn := "the frame drum"
		switch {
		case k.has("cattle", "goats") != nil:
			horn = "the horn and the skin drum"
		case k.has("sheep") != nil:
			horn = "the gut-strung harp"
		case kind == landWet:
			horn = "reed pipes"
		case kind == landCold:
			horn = "the bone flute"
		}
		song := "long songs of the seasons"
		for s := range l.Sagas {
			if main != 0 && contains(l.Sagas[s].Countries, main) {
				song = fmt.Sprintf("the long song of %s, sung over several nights", lowerStart(l.Sagas[s].Title))
				break
			}
		}
		arts = append(arts, fmt.Sprintf("music on %s, and %s", horn, song))
		c.Arts = arts

		if f, ok := foreign[cu.ID]; ok && l.cultureName(f.by) != "" {
			took := []string{"the titles of their nobles", "the dress of their courts", "the words for every office of state", "their way of laying out a town"}[(cu.ID+f.by)%4]
			c.Borrowed = fmt.Sprintf("For much of their past (%d years in a hundred) they were ruled by states of the %s, and from them they have %s.", f.pct, l.cultureName(f.by), took)
		}
	}
}

// ruled is who ruled a culture that was not of it, and for how much of its past.
type ruled struct{ by, pct int }

// foreignRule finds, for every culture, the other culture whose states held
// most of its towns for longest, where that was a fifth of its past or more.
func (l *Lore) foreignRule() map[int]ruled {
	h := l.in.History
	total := map[int]int{}
	under := map[int]map[int]int{}
	for e := range h.Eras {
		for k, o := range h.Eras[e].Owner {
			if o == 0 || k >= len(h.Provinces) {
				continue
			}
			cu := h.Provinces[k].Culture
			p := l.polity(o)
			if cu == 0 || p == nil {
				continue
			}
			total[cu]++
			if p.Culture != 0 && p.Culture != cu {
				if under[cu] == nil {
					under[cu] = map[int]int{}
				}
				under[cu][p.Culture]++
			}
		}
	}
	out := map[int]ruled{}
	for cu, by := range under {
		best := 0
		for other, n := range by {
			if n > by[best] || (n == by[best] && other < best) || best == 0 {
				best = other
			}
		}
		if pct := 100 * by[best] / max(total[cu], 1); pct >= 20 {
			out[cu] = ruled{best, pct}
		}
	}
	return out
}

// customsOf is a culture's way of life; nil for none.
func (l *Lore) customsOf(culture int) *Customs {
	if culture < 1 || culture > len(l.Cultures) {
		return nil
	}
	return &l.Cultures[culture-1]
}

// feast words a festival: "Velmar ("new sun"), in Bimagle: the turn of…".
func feast(f Festival) string {
	when := ""
	if f.When != "" {
		when = ", in " + f.When
	}
	return fmt.Sprintf("%s (\"%s\")%s: %s.", f.Name, f.Meaning, when, f.Text)
}

// customsChapter is the cultures as a chapter, the most spoken first.
func (l *Lore) customsChapter() Chapter {
	c := Chapter{Key: "cultures", Title: "Cultures",
		Intro: "How each people lives: what they wear, build and eat, the feasts they keep, how they rank themselves and how they bury their dead, read off their land, their herds and fields, their rulers and what happened to them."}
	co := l.in.Countries
	order := make([]int, len(l.Cultures))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return co.Cultures[order[a]].Speakers > co.Cultures[order[b]].Speakers })
	for _, i := range order {
		cu, info := &l.Cultures[i], co.Cultures[i]
		e := Entry{Title: "The " + cu.Name, Sub: fmt.Sprintf("%s speakers · %s", people(info.Speakers), cu.Land)}
		if rc, ok := folk.RaceOf(cu.Race); ok && cu.Race != folk.Human {
			e.Sub = rc.Plural + " · " + e.Sub
		}
		e.Facts = [][2]string{{"Dress", cu.Dress}, {"Houses", cu.Building}, {"Table", cu.Food + " " + cu.Drink}, {"Rank", cu.Hierarchy}, {"The dead", cu.Burial}, {"Arts", upper(strings.Join(cu.Arts, "; ")) + "."}}
		var feasts []string
		for _, f := range cu.Festivals {
			feasts = append(feasts, feast(f))
		}
		if len(feasts) > 0 {
			e.Lines = append(e.Lines, "Their feasts. "+strings.Join(feasts, " "))
		}
		e.Lines = append(e.Lines, "Their customs. "+strings.Join(cu.Customs, " "))
		if cu.Borrowed != "" {
			e.Lines = append(e.Lines, cu.Borrowed)
		}
		if len(cu.Countries) > 0 {
			e.Country = cu.Countries[0]
		}
		e.Lon, e.Lat = at(info.Lon, info.Lat)
		c.Entries = append(c.Entries, e)
	}
	return c
}

// customsSection is the way of life of a country's people.
func (l *Lore) customsSection(country int) Section {
	s := Section{Key: "cultures", Title: "How its people live"}
	info := l.country(country)
	if info == nil {
		return s
	}
	cu := l.customsOf(info.Culture)
	if cu == nil {
		return s
	}
	s.Facts = [][2]string{{"Dress", cu.Dress}, {"Houses", cu.Building}, {"Table", cu.Food + " " + cu.Drink}, {"The dead", cu.Burial}}
	if len(cu.Festivals) > 0 {
		s.Lines = append(s.Lines, "The feast of "+feast(cu.Festivals[len(cu.Festivals)-1]))
	}
	if len(cu.Customs) > 0 {
		s.Lines = append(s.Lines, cu.Customs[0])
	}
	if cu.Borrowed != "" {
		s.Lines = append(s.Lines, cu.Borrowed)
	}
	return s
}
