package lore

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/wildlife"
	"planet/internal/world"
)

// What each town is. The history says when every town was founded and how
// many lived in it in every era, the chronicle who held it and what befell
// it, and trade what passes through. Here a town becomes a place: what it
// is for, how it is built, the quarters it is made of, what a visitor is
// shown, how it is defended, how it began and how it grew.

// District is a quarter of a town.
type District struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning,omitempty"`
	Text    string `json:"text"`
}

// Settlement is one town.
type Settlement struct {
	Province int     `json:"province"`
	Name     string  `json:"name"`
	Lon      float64 `json:"lon"`
	Lat      float64 `json:"lat"`
	Country  int     `json:"country"`
	People   float64 `json:"people"`
	// Size is "small town", "town", "city" or "great city".
	Size string `json:"size"`
	// Role is what it is for: "capital", "holy city", "trading port",
	// "market town", "mining town", "fortress town", "fishing port",
	// "crossroads" or "farming town".
	Role      string     `json:"role"`
	Style     string     `json:"style"`
	Districts []District `json:"districts"`
	Landmarks []string   `json:"landmarks"`
	Defences  string     `json:"defences"`
	Founding  string     `json:"founding"`
	Growth    string     `json:"growth"`
	// Weight orders the towns by how much there is to say of them.
	Weight float64 `json:"-"`
}

// tellSettlements makes a place of every town.
func (l *Lore) tellSettlements() {
	h, co, ch, tr := l.in.History, l.in.Countries, l.in.Chronicle, l.in.Trade
	l.Settlements = make([]Settlement, len(h.Provinces))
	if len(h.Eras) == 0 {
		return
	}
	last := len(h.Eras) - 1
	traded := map[string]*world.TownTrade{}
	maxTraffic := 1e-9
	if tr != nil {
		for i := range tr.Towns {
			t := &tr.Towns[i]
			traded[t.Name] = t
			maxTraffic = math.Max(maxTraffic, t.Traffic)
		}
	}
	city := map[string]*world.City{}
	for i := range co.Cities {
		city[co.Cities[i].Name] = &co.Cities[i]
	}
	// The deposit under each province, the richest.
	deposit := map[int]*world.Deposit{}
	for i := range co.Deposits {
		d := &co.Deposits[i]
		if d.Cell < 0 || int(d.Cell) >= len(h.Province) {
			continue
		}
		if p := int(h.Province[d.Cell]); p >= 0 && (deposit[p] == nil || d.Richness > deposit[p].Richness) {
			deposit[p] = d
		}
	}
	var habitat []uint8
	if b := l.in.Bestiary; b != nil && b.Level == h.Level {
		habitat = b.Habitat
	}
	minority := map[int]*world.Minority{} // country → its largest
	if ch != nil {
		for i := range ch.Tongues.Minorities {
			m := &ch.Tongues.Minorities[i]
			if minority[m.Country] == nil || m.People > minority[m.Country].People {
				minority[m.Country] = m
			}
		}
	}

	// A town's size is its place among the towns of its world.
	var sizes []float64
	for k := range h.Provinces {
		if k < len(h.Eras[last].Towns) && h.Eras[last].Towns[k] > 0 {
			sizes = append(sizes, h.Eras[last].Towns[k])
		}
	}
	sort.Float64s(sizes)
	cut := func(part float64) float64 {
		if len(sizes) == 0 {
			return 0
		}
		return sizes[min(len(sizes)-1, int(part*float64(len(sizes))))]
	}
	greatFrom, cityFrom, townFrom := cut(0.9), cut(0.6), cut(0.2)

	for k, prov := range h.Provinces {
		s := &l.Settlements[k]
		s.Province, s.Name, s.Lon, s.Lat, s.Country = k, prov.Name, prov.Lon, prov.Lat, prov.Country
		if k < len(h.Eras[last].Towns) {
			s.People = h.Eras[last].Towns[k]
		}
		if s.People <= 0 || prov.Name == "" {
			continue
		}
		r := l.rand("town", k)
		info := l.country(prov.Country)
		culture := prov.Culture
		if culture == 0 && info != nil {
			culture = info.Culture
		}
		var past *world.TownPast
		if ch != nil && k < len(ch.Towns) {
			past = &ch.Towns[k]
		}
		tt := traded[prov.Name]
		capital := info != nil && info.CapitalName == prov.Name
		port := (tt != nil && tt.Port) || (city[prov.Name] != nil && city[prov.Name].Port)
		coastal := k < len(l.gr.coastal) && l.gr.coastal[k]
		hub := tt != nil && (tt.Hub || tt.Traffic > 0.35*maxTraffic)
		dep := deposit[k]
		// A town on a border its country watches.
		watch := 0
		for _, nb := range l.gr.next[k] {
			other := h.Provinces[nb].Country
			if other == 0 || other == prov.Country || prov.Country == 0 {
				continue
			}
			if rel := l.relation(prov.Country, other); rel != nil && (rel.Kind == world.RelationRival || rel.Kind == world.RelationTense) {
				watch = other
			}
		}
		hab := wildlife.HabGrassland
		if habitat != nil && int(prov.Town) < len(habitat) && prov.Town >= 0 && habitat[prov.Town] != 0 {
			hab = habitat[prov.Town]
		} else if culture != 0 {
			hab = l.cultureLand(culture).main()
		}

		switch {
		case s.People >= greatFrom:
			s.Size = "great city"
		case s.People >= cityFrom:
			s.Size = "city"
		case s.People >= townFrom:
			s.Size = "town"
		default:
			s.Size = "small town"
		}
		great := s.Size == "great city"
		cityish := great || s.Size == "city"
		holy := past != nil && past.Holy != 0
		switch {
		case capital:
			s.Role = "capital"
		case holy:
			s.Role = "holy city"
		case port && hub:
			s.Role = "trading port"
		case dep != nil && dep.Richness >= 0.4:
			s.Role = "mining town"
		case watch != 0:
			s.Role = "fortress town"
		case hub:
			s.Role = "crossroads"
		case port || (coastal && !cityish):
			s.Role = "fishing port"
		case s.Size != "small town":
			s.Role = "market town"
		default:
			s.Role = "farming town"
		}

		// How it is built: of what is to hand, as its people build.
		stuff, form := "timber and clay", "gabled houses round a market"
		switch hab {
		case wildlife.HabForest, wildlife.HabBoreal, wildlife.HabDryForest:
			stuff, form = "timber", "steep-roofed houses with carved gables, close along plank-paved streets"
		case wildlife.HabHotDesert, wildlife.HabColdDesert, wildlife.HabScrub:
			stuff, form = "mud brick", "flat-roofed houses with blank walls to the street, the lanes roofed with matting against the sun"
		case wildlife.HabTundra, wildlife.HabIce:
			stuff, form = "turf and stone", "low houses dug half into the ground, joined by covered ways for the winter"
		case wildlife.HabAlpine:
			stuff, form = "grey stone", "tall narrow houses stepped up the slope, each roof the next one's terrace"
		case wildlife.HabRainforest, wildlife.HabWetland:
			stuff, form = "cane and hardwood", "houses on piles, with boardwalks for streets and a canoe under every floor"
		case wildlife.HabSteppe, wildlife.HabSavanna:
			stuff, form = "sun-dried brick", "walled compounds round a wide beast market"
		}
		s.Style = fmt.Sprintf("It is built of %s: %s.", stuff, form)
		build := 0
		if l.Tech != nil && prov.Country >= 1 && prov.Country <= len(l.Tech.Countries) && len(l.Tech.Countries[prov.Country-1].Levels) > artBuild {
			build = l.Tech.Countries[prov.Country-1].Levels[artBuild]
		}
		if cityish && build >= 2 {
			s.Style += " Its public buildings are of dressed stone under vaults, and the main streets are paved and drained."
		}
		// Those who held it longest and were not its own people left a mark.
		if past != nil {
			foreign, years := 0, 0
			for _, hd := range past.Holders {
				p := l.polity(hd.Polity)
				if p == nil || p.Culture == 0 || p.Culture == culture {
					continue
				}
				if span := hd.FromYearsAgo - hd.ToYearsAgo; span > years {
					foreign, years = p.Culture, span
				}
			}
			if years >= 200 && l.cultureName(foreign) != "" {
				s.Style += fmt.Sprintf(" The old quarter is in the manner of the %s, who held it for %s.", l.cultureName(foreign), span(years))
			}
		}

		// Its quarters.
		quarter := func(desc, noun, text string) {
			name, says := l.word(culture, desc, noun)
			s.Districts = append(s.Districts, District{Name: name, Meaning: says, Text: text})
		}
		quarter("old", "market", "the first square of the town, where the weights are kept and the law is read out")
		if capital {
			seat := "the ruler"
			if g := l.government(prov.Country); g != nil && g.Ruler != "" {
				seat = g.Ruler
			}
			quarter("high", "house", fmt.Sprintf("the court quarter, where %s sits and the great houses keep their town halls", seat))
		}
		if holy {
			quarter("holy", "ground", fmt.Sprintf("the precinct of %s, with its hostels for pilgrims and its sellers of tokens", l.faithName(past.Holy)))
		}
		if port {
			quarter("ship", "gate", "the harbour quarter: quays, rope walks, chandlers and the customs house")
		}
		if dep != nil && dep.Richness >= 0.4 {
			quarter("black", "hand", fmt.Sprintf("the smelters' quarter, downwind, where the %s from %s is worked", dep.What, dep.Name))
		}
		if hub && tr != nil && prov.Country >= 1 && prov.Country <= len(tr.Countries) && len(tr.Countries[prov.Country-1].Partners) > 0 {
			quarter("far", "guest", fmt.Sprintf("the strangers' quarter, where the merchants of %s have their own warehouses, judges and shrine", l.countryName(tr.Countries[prov.Country-1].Partners[0])))
		}
		if m := minority[prov.Country]; m != nil && cityish && l.cultureName(m.Culture) != "" && m.Culture != culture && (capital || kmBetween(m.Lon, m.Lat, s.Lon, s.Lat) < 400) {
			s.Districts = append(s.Districts, District{Name: "the " + l.cultureName(m.Culture) + " quarter", Text: "where that people live by their own customs, and are counted separately for tax"})
		}
		if past != nil && past.PeakPeople > 1.5*s.People && past.PeakYearsAgo > 0 {
			quarter("empty", "field", "a quarter inside the old walls that is orchards and ruins now: the town was once half as large again")
		} else if great {
			quarter("new", "town", "the sprawl outside the walls: tanners, dyers, carters and everyone the guilds will not have inside")
		}

		// What a visitor is shown.
		if past != nil {
			for _, name := range past.SeatOf {
				s.Landmarks = append(s.Landmarks, fmt.Sprintf("the empty hall of %s, which had its seat here", name))
				break
			}
		}
		if rel := l.religionOf(l.faithHere(k)); rel != nil && len(rel.Pantheon) > 0 {
			god := rel.Pantheon[r.IntN(len(rel.Pantheon))]
			switch {
			case holy:
				s.Landmarks = append(s.Landmarks, fmt.Sprintf("the mother temple of %s, where its founder taught", rel.Name))
			case cityish:
				s.Landmarks = append(s.Landmarks, fmt.Sprintf("the great temple of %s, of %s", god.Name, god.Domain))
			default:
				s.Landmarks = append(s.Landmarks, fmt.Sprintf("a shrine of %s, of %s", god.Name, god.Domain))
			}
		}
		if past != nil && ch != nil {
			for _, di := range past.Disasters {
				if di >= 0 && di < len(ch.Disasters) {
					d := ch.Disasters[di]
					mark := map[string]string{
						world.DisasterFlood: "the flood stone, cut at the height the water reached", world.DisasterPlague: "the plague pits outside the walls, now a garden no one builds on",
						world.DisasterEarthquake: "the leaning tower, left as the earthquake left it", world.DisasterEruption: "the ash line, a grey band a hand deep in every cellar wall",
						world.DisasterStorm: "the wreck stone, with the names of the ships lost in the great storm", world.DisasterFamine: "the bread stone, where the dole was given out in the famine",
					}[d.Kind]
					if mark != "" {
						s.Landmarks = append(s.Landmarks, fmt.Sprintf("%s, %s", mark, ago(d.YearsAgo)))
						break
					}
				}
			}
		}
		switch {
		case port && cityish:
			s.Landmarks = append(s.Landmarks, "the harbour light, kept burning by a tax on every keel")
		case build >= 4 && great:
			s.Landmarks = append(s.Landmarks, "the aqueduct, which brings water from the hills on arches")
		case tt != nil && tt.Good != "" && hub:
			s.Landmarks = append(s.Landmarks, fmt.Sprintf("the %s hall, where the price is set for the country round", goodName(tt.Good)))
		}
		if len(s.Landmarks) > 3 {
			s.Landmarks = s.Landmarks[:3]
		}

		// How it is defended.
		hands := 0
		if past != nil {
			hands = len(past.Holders)
		}
		switch {
		case s.Size == "small town" && watch == 0:
			s.Defences = "It has a bank, a ditch and a gate that is shut at night against wolves and thieves."
		case hab == wildlife.HabAlpine:
			s.Defences = "It needs little wall: the citadel sits on the rock above, and the one road up can be held by twenty."
		case build >= 3:
			s.Defences = "It has a stone curtain wall with round towers, a dry moat and a gatehouse at each road."
		case build >= 1:
			s.Defences = "It has a stone wall with square towers and a wooden wall walk."
		default:
			s.Defences = "It has an earth rampart with a palisade on it and a timber gate tower."
		}
		if port && s.Size != "small town" {
			s.Defences += " A chain can be drawn across the harbour mouth."
		}
		if watch != 0 {
			s.Defences += fmt.Sprintf(" It is garrisoned against %s, and the walls are kept in repair at the crown's cost.", l.countryName(watch))
		}
		switch {
		case hands >= 5:
			s.Defences += fmt.Sprintf(" It has changed hands %s, and the walls show the work of all of them.", times(hands-1))
		case hands == 1 && s.Size != "small town":
			s.Defences += " It has never been taken."
		}

		// How it began.
		foundedAgo := l.an.years(prov.Founded)
		if past != nil && past.FoundedYearsAgo > 0 {
			foundedAgo = max(foundedAgo, past.FoundedYearsAgo)
		}
		first := ""
		if past != nil && len(past.Holders) > 0 {
			first = past.Holders[0].Name
		}
		reason := "as a market for the farms round it"
		switch {
		case dep != nil:
			reason = fmt.Sprintf("as a camp at the diggings of %s", dep.Name)
		case port || coastal:
			reason = "at a landing place where boats could be drawn up out of the weather"
		case hab == wildlife.HabAlpine:
			reason = "to hold the road over the mountains"
		case hab == wildlife.HabHotDesert || hab == wildlife.HabColdDesert:
			reason = "at the one sure well for days around"
		case hub:
			reason = "where two roads cross"
		}
		switch {
		case past != nil && past.Ancient:
			s.Founding = fmt.Sprintf("It is older than any record: people were living here, %s, before there was a state to tax them.", reason[strings.Index(reason, " ")+1:])
		case first != "":
			s.Founding = fmt.Sprintf("It was founded %s under %s, %s.", ago(foundedAgo), first, reason)
		default:
			s.Founding = fmt.Sprintf("It was founded %s, %s.", ago(foundedAgo), reason)
		}
		if c := city[prov.Name]; c != nil && c.Meaning != "" {
			s.Founding += fmt.Sprintf(" Its name means \"%s\".", c.Meaning)
		}

		// How it grew.
		var growth []string
		peak, peakEra := 0.0, last
		for e := range h.Eras {
			if k < len(h.Eras[e].Towns) && h.Eras[e].Towns[k] > peak {
				peak, peakEra = h.Eras[e].Towns[k], e
			}
		}
		mid := (prov.Founded + last) / 2
		if mid > prov.Founded && mid < last && k < len(h.Eras[mid].Towns) && h.Eras[mid].Towns[k] > 0 {
			growth = append(growth, fmt.Sprintf("%s it had %s people", upper(ago(h.Eras[mid].YearsAgo)), people(h.Eras[mid].Towns[k])))
		}
		switch {
		case peakEra < last && peak > 1.25*s.People:
			growth = append(growth, fmt.Sprintf("it was at its largest %s, with %s", ago(h.Eras[peakEra].YearsAgo), people(peak)))
			growth = append(growth, fmt.Sprintf("today it has %s, and is smaller than it was", people(s.People)))
		default:
			growth = append(growth, fmt.Sprintf("today it has %s, more than it ever had", people(s.People)))
		}
		s.Growth = strings.Join(growth, "; ") + "."
		switch {
		case capital:
			s.Growth += " It grew with the state: the court, the courts of law and everyone who lives off them are here."
		case hub && tt != nil && tt.Good != "":
			s.Growth += fmt.Sprintf(" It grew on the %s trade, which passes through it.", goodName(tt.Good))
		case holy:
			s.Growth += " It lives by its pilgrims, and is full or empty by the calendar."
		case dep != nil:
			s.Growth += fmt.Sprintf(" It rises and falls with the price of %s.", dep.What)
		case watch != 0:
			s.Growth += " The garrison is half its custom."
		}

		s.Weight = math.Log10(s.People + 10)
		if past != nil {
			s.Weight += past.Storied
		}
		if capital {
			s.Weight += 2
		}
	}
}

// faithHere is the faith a province follows today, 0 for none known.
func (l *Lore) faithHere(province int) int {
	fa := l.in.Faiths
	if fa == nil || len(fa.Steps) == 0 {
		return 0
	}
	now := fa.Steps[len(fa.Steps)-1].Faith
	if province < 0 || province >= len(now) {
		return 0
	}
	return int(now[province])
}

// burgEntry is a town as an entry of the chapter.
func (l *Lore) burgEntry(s *Settlement) Entry {
	e := Entry{Title: s.Name, Country: s.Country}
	e.Sub = fmt.Sprintf("%s · %s · %s people", s.Role, s.Size, people(s.People))
	if s.Country != 0 {
		e.Sub += " · " + l.countryName(s.Country)
	}
	var quarters []string
	for _, d := range s.Districts {
		name := d.Name
		if d.Meaning != "" {
			name = fmt.Sprintf("%s (\"%s\")", d.Name, d.Meaning)
		}
		quarters = append(quarters, upper(name)+", "+d.Text+".")
	}
	e.Facts = append(e.Facts, [2]string{"Built", s.Style}, [2]string{"Defences", s.Defences})
	if len(s.Landmarks) > 0 {
		e.Facts = append(e.Facts, [2]string{"Shown to visitors", upper(strings.Join(s.Landmarks, "; ")) + "."})
	}
	e.Lines = append(e.Lines, s.Founding+" "+s.Growth)
	if len(quarters) > 0 {
		e.Lines = append(e.Lines, "Its quarters. "+strings.Join(quarters, " "))
	}
	e.Lon, e.Lat = at(s.Lon, s.Lat)
	return e
}

// burgsShown is the most towns the chapter tells of.
const burgsShown = 120

// burgsChapter is the towns as a chapter, those with most to tell first.
func (l *Lore) burgsChapter() Chapter {
	c := Chapter{Key: "towns", Title: "Towns",
		Intro: "What each town is: what it is for, how it is built, the quarters it is made of, what a visitor is shown, how it is defended, how it began and how it grew. The towns with most to tell come first."}
	var order []int
	for i := range l.Settlements {
		if l.Settlements[i].Role != "" {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return l.Settlements[order[a]].Weight > l.Settlements[order[b]].Weight })
	for k, i := range order {
		if k == burgsShown {
			break
		}
		c.Entries = append(c.Entries, l.burgEntry(&l.Settlements[i]))
	}
	return c
}

// burgsSection is a country's chief towns.
func (l *Lore) burgsSection(country int) Section {
	s := Section{Key: "towns", Title: "Its towns"}
	var own []*Settlement
	for i := range l.Settlements {
		if t := &l.Settlements[i]; t.Country == country && t.Role != "" {
			own = append(own, t)
		}
	}
	sort.SliceStable(own, func(a, b int) bool { return own[a].Weight > own[b].Weight })
	for k, t := range own {
		if k == 3 {
			break
		}
		line := fmt.Sprintf("%s, a %s of %s. %s %s", t.Name, t.Role, people(t.People), t.Style, t.Defences)
		if len(t.Landmarks) > 0 {
			line += " A visitor is shown " + t.Landmarks[0] + "."
		}
		s.Lines = append(s.Lines, line)
	}
	if len(own) > 0 {
		roles := map[string]int{}
		for _, t := range own {
			roles[t.Role]++
		}
		var parts []string
		for _, role := range []string{"trading port", "fishing port", "mining town", "fortress town", "holy city", "crossroads", "market town", "farming town"} {
			if n := roles[role]; n > 0 {
				parts = append(parts, countOf(n, role, role+"s"))
			}
		}
		if len(parts) > 0 {
			s.Facts = append(s.Facts, [2]string{"Towns", fmt.Sprintf("%d: %s", len(own), strings.Join(parts, ", "))})
		}
	}
	return s
}
