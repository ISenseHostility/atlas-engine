package lore

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/world"
)

// How each country is ruled. The history names every ruler and house; here
// the list is read for what kind of state it makes: a kingdom, an empire, a
// republic, a merchant state, a theocracy or a confederation of clans. The
// houses that held it are its dynasties, every change of house a disputed
// succession, and the powers within it today (the court, the guilds, the
// temple, the lords of the marches, a people of another language) are its
// factions, each as strong as what stands behind it.

// The kinds of government.
const (
	GovMonarchy   = "monarchy"
	GovEmpire     = "empire"
	GovRepublic   = "republic"
	GovMerchant   = "merchant state"
	GovTheocracy  = "theocracy"
	GovTribal     = "tribal confederation"
	stableSettled = "settled"
	stableUneasy  = "uneasy"
	stableEdge    = "on the edge"
)

// Dynasty is one house's hold on a state.
type Dynasty struct {
	House        string `json:"house"`
	FromYearsAgo int    `json:"fromYearsAgo"`
	ToYearsAgo   int    `json:"toYearsAgo"`
	Rulers       int    `json:"rulers"`
	Founder      string `json:"founder"`
	Last         string `json:"last"`
	// End says how its hold ended, "" for the house that rules today.
	End string `json:"end,omitempty"`
}

// Succession is a time the rule of a state was in dispute.
type Succession struct {
	YearsAgo int `json:"yearsAgo"`
	// Kind is "usurpation", "extinction", "regency" or "election".
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Faction is one of the powers within a state.
type Faction struct {
	Name string `json:"name"`
	// Base is who they are, Wants what they press for, Leader who speaks
	// for them and Strength how much they count, 0 to 1.
	Base     string  `json:"base"`
	Wants    string  `json:"wants"`
	Leader   string  `json:"leader"`
	Strength float64 `json:"strength"`
	// Ruling marks the one that holds the state.
	Ruling bool `json:"ruling,omitempty"`
}

// Government is how one country is ruled.
type Government struct {
	Country int `json:"country"`
	// Kind is one of the kinds of government and Form the kind in full:
	// "a hereditary kingdom".
	Kind string `json:"kind"`
	Form string `json:"form"`
	// Ruler is who rules it, with the title, and Chosen whether rulers are
	// chosen and not born. Succession says how the rule passes.
	Ruler      string       `json:"ruler"`
	Chosen     bool         `json:"chosen,omitempty"`
	Succession string       `json:"succession"`
	Dynasties  []Dynasty    `json:"dynasties"`
	Disputes   []Succession `json:"disputes"`
	Factions   []Faction    `json:"factions"`
	// Struggle says who presses whom, Stability is "settled", "uneasy" or
	// "on the edge", and Score what it is read from, 0 to 1.
	Struggle  string  `json:"struggle"`
	Stability string  `json:"stability"`
	Score     float64 `json:"score"`
	Text      string  `json:"text"`
}

// women are the titles a woman bears.
var women = map[string]bool{"Queen": true, "Princess": true, "Duchess": true, "High Queen": true, "Grand Duchess": true, "Lady": true, "Empress": true}

// realm is what a crowned state is called after its ruler's title.
var realm = map[string]string{"King": "kingdom", "Queen": "kingdom", "Prince": "principality", "Princess": "principality", "Duke": "duchy", "Duchess": "duchy",
	"High King": "high kingdom", "High Queen": "high kingdom", "Grand Duke": "grand duchy", "Grand Duchess": "grand duchy", "Lord": "lordship", "Lady": "lordship",
	"Emperor": "empire", "Empress": "empire"}

// tellGovernments reads how every country is ruled.
func (l *Lore) tellGovernments() {
	co := l.in.Countries
	l.Governments = make([]Government, len(co.Table))
	// What counts as rich: the wealth of the middle country.
	var wealths []float64
	if tr := l.in.Trade; tr != nil {
		for _, c := range tr.Countries {
			wealths = append(wealths, c.Wealth)
		}
		sort.Float64s(wealths)
	}
	rich := func(id int) float64 {
		tr := l.in.Trade
		if tr == nil || id > len(tr.Countries) || len(wealths) == 0 {
			return 0.5
		}
		return float64(sort.SearchFloat64s(wealths, tr.Countries[id-1].Wealth)) / float64(len(wealths))
	}
	for i := range co.Table {
		c := &co.Table[i]
		g := &l.Governments[i]
		g.Country = c.ID
		p := l.polity(l.polityOf(c.ID))
		if p == nil || p.ID > len(l.in.History.Reigns) || len(l.in.History.Reigns[p.ID-1]) == 0 {
			continue
		}
		reigns := l.in.History.Reigns[p.ID-1]
		now := reigns[len(reigns)-1]
		g.Ruler = strings.TrimSpace(now.Title + " " + now.Name)
		g.Chosen = now.House == ""
		r := l.rand("govern", c.ID)

		// Its dynasties: a run of reigns of one house.
		for k := range reigns {
			rg := &reigns[k]
			if rg.House == "" {
				continue
			}
			if n := len(g.Dynasties); n == 0 || g.Dynasties[n-1].House != rg.House {
				g.Dynasties = append(g.Dynasties, Dynasty{House: rg.House, FromYearsAgo: rg.FromYearsAgo, Founder: rg.Title + " " + rg.Name})
			}
			d := &g.Dynasties[len(g.Dynasties)-1]
			d.Rulers++
			d.ToYearsAgo, d.Last = rg.ToYearsAgo, rg.Title+" "+rg.Name
		}

		// Every change of house was a succession in dispute; so was a reign
		// cut short.
		ladies := 0
		for k := range reigns {
			rg := &reigns[k]
			if women[rg.Title] {
				ladies++
			}
			if k == 0 {
				continue
			}
			before := &reigns[k-1]
			short := before.FromYearsAgo-before.ToYearsAgo <= 6
			era := l.an.era(rg.FromYearsAgo)
			parted := l.recent(p.ID, era, 1, func(m *Moment) bool {
				return (m.Kind == world.EventSplit && len(m.Polities) >= 2 && m.Polities[1] == p.ID) || (m.Kind == world.EventCollapse && m.Polities[0] == p.ID)
			})
			tail := ""
			if parted != nil && parted.Kind == world.EventSplit {
				tail = fmt.Sprintf(" %s took the chance to break away.", l.name(parted.Polities[0]))
			}
			who := func(x *world.Reign) string { return x.Title + " " + x.Name }
			switch {
			case g.Chosen || rg.House == "" || before.House == "":
				if short {
					g.Disputes = append(g.Disputes, Succession{YearsAgo: rg.FromYearsAgo, Kind: "election",
						Text: fmt.Sprintf("%s held the office only %s; the choosing of %s was fought over, vote by vote.%s", who(before), span(max(1, before.FromYearsAgo-before.ToYearsAgo)), who(rg), tail)})
				}
			case rg.House != before.House && short:
				g.Disputes = append(g.Disputes, Succession{YearsAgo: rg.FromYearsAgo, Kind: "usurpation",
					Text: fmt.Sprintf("%s was overthrown after %s by %s, who founded the %s.%s", who(before), span(max(1, before.FromYearsAgo-before.ToYearsAgo)), who(rg), rg.House, tail)})
				for d := range g.Dynasties {
					if g.Dynasties[d].House == before.House && g.Dynasties[d].ToYearsAgo == before.ToYearsAgo {
						g.Dynasties[d].End = "overthrown by " + who(rg)
					}
				}
			case rg.House != before.House:
				claimant := l.namer.Person(p.Culture, r, r.Float64() < 0.3)
				years := 2 + r.IntN(9)
				g.Disputes = append(g.Disputes, Succession{YearsAgo: rg.FromYearsAgo, Kind: "extinction",
					Text: fmt.Sprintf("%s died without an heir of the body, and the %s ended with the reign. %s of the %s took the crown; %s, a cousin of the old house, fought the claim for %s and lost.%s",
						who(before), before.House, who(rg), rg.House, claimant, span(years), tail)})
				for d := range g.Dynasties {
					if g.Dynasties[d].House == before.House && g.Dynasties[d].ToYearsAgo == before.ToYearsAgo {
						g.Dynasties[d].End = "died out with " + who(before)
					}
				}
			case before.FromYearsAgo-before.ToYearsAgo <= 3:
				// A reign of a year or three ends in a quarrel one time in three.
				other := l.namer.Person(p.Culture, r, r.Float64() < 0.5)
				length := span(max(1, before.FromYearsAgo-before.ToYearsAgo))
				switch r.IntN(9) {
				case 0:
					g.Disputes = append(g.Disputes, Succession{YearsAgo: rg.FromYearsAgo, Kind: "regency",
						Text: fmt.Sprintf("%s reigned only %s. %s came to the throne too young to rule, and %s governed as regent until the court would have it no longer.%s", who(before), length, who(rg), other, tail)})
				case 1:
					g.Disputes = append(g.Disputes, Succession{YearsAgo: rg.FromYearsAgo, Kind: "regency",
						Text: fmt.Sprintf("%s died after %s on the throne, some said by poison. %s was crowned in haste, and %s, who had hoped for the crown, was sent from court.%s", who(before), length, who(rg), other, tail)})
				case 2:
					g.Disputes = append(g.Disputes, Succession{YearsAgo: rg.FromYearsAgo, Kind: "regency",
						Text: fmt.Sprintf("%s was made to give up the throne after %s. %s took it with the army's leave; %s raised the old ruler's banner in the provinces and was put down.%s", who(before), length, who(rg), other, tail)})
				}
			}
		}

		// What kind of state it is.
		wealth := rich(c.ID)
		faith, faithPct, others := 0, 0.0, 0
		if f := l.in.Faiths; f != nil && c.ID <= len(f.Countries) {
			faith, faithPct, others = f.Countries[c.ID-1].Faith, f.Countries[c.ID-1].Pct, len(f.Countries[c.ID-1].Others)
		}
		holy := false
		if ch := l.in.Chronicle; ch != nil && faith != 0 {
			for _, hp := range ch.Holy {
				if hp.Faith == faith && !hp.Lost && hp.Province >= 0 && hp.Province < len(l.in.History.Provinces) && l.in.History.Provinces[hp.Province].Country == c.ID {
					holy = true
				}
			}
		}
		density := c.Population / math.Max(c.AreaKm2, 1)
		towns := 0
		for _, city := range co.Cities {
			if city.Country == c.ID {
				towns++
			}
		}
		crown := realm[now.Title]
		switch {
		case p.Empire:
			g.Kind, g.Form = GovEmpire, "an empire of many peoples under one throne"
		case g.Chosen && (now.Title == "Elder" || (density < 2 && towns <= 2)):
			g.Kind, g.Form = GovTribal, "a confederation of clans, which choose one of their elders to speak for all"
		case g.Chosen && wealth >= 0.6 && (c.CapitalPort || wealth >= 0.8):
			g.Kind, g.Form = GovMerchant, "a merchant state, ruled by those its trade has made rich"
		case g.Chosen && holy && faithPct >= 60:
			g.Kind, g.Form = GovTheocracy, "a theocracy, whose "+strings.ToLower(now.Title)+" is chosen by the keepers of "+l.theFaith(faith)
		case g.Chosen:
			g.Kind, g.Form = GovRepublic, "a republic, whose "+strings.ToLower(now.Title)+" is chosen and not born"
		case holy && faithPct >= 75:
			g.Kind, g.Form = GovTheocracy, "a sacred "+crown+", whose ruler is also the head of "+l.theFaith(faith)
		case density < 1.5 && towns <= 1:
			g.Kind, g.Form = GovTribal, "a "+crown+" of clans, which follow the ruler they have sworn to and no law beyond that"
		default:
			g.Kind, g.Form = GovMonarchy, "a hereditary "+crown
		}
		switch {
		case g.Kind == GovTribal && g.Chosen:
			g.Succession = "The elders of the clans choose the next speaker at the death of the last."
		case g.Kind == GovMerchant:
			g.Succession = fmt.Sprintf("The masters of the guilds choose the %s from among themselves, for life or until they tire of the choice.", strings.ToLower(now.Title))
		case g.Kind == GovTheocracy && g.Chosen:
			g.Succession = "The college of the faith chooses, and says it was shown whom to choose."
		case g.Chosen:
			g.Succession = fmt.Sprintf("The assembly of its towns chooses the %s.", strings.ToLower(now.Title))
		case ladies*3 >= len(reigns):
			g.Succession = "The eldest child inherits, son or daughter."
		case ladies > 0:
			g.Succession = "Sons inherit before daughters, and a daughter before a cousin."
		default:
			g.Succession = "Only sons inherit; where there is none the crown goes to the nearest man of the house."
		}

		// The powers within it.
		leader := func() string { return l.namer.Person(c.Culture, r, r.Float64() < 0.35) }
		var fs []Faction
		houseAge, changed := 0, 9999
		if n := len(g.Dynasties); n > 0 && !g.Chosen {
			houseAge = g.Dynasties[n-1].FromYearsAgo
			if n > 1 {
				changed = g.Dynasties[n-1].FromYearsAgo
			}
		}
		switch {
		case g.Kind == GovTribal:
			fs = append(fs, Faction{Name: "the elders of the clans", Base: "the heads of the great kindreds", Wants: "the old customs kept, and no ruler grown too great", Strength: 0.6})
		case g.Chosen:
			fs = append(fs, Faction{Name: "the old families", Base: "the houses that have always filled the offices", Wants: "the offices kept among those born to them", Strength: 0.5})
		default:
			fs = append(fs, Faction{Name: "the court", Base: "the " + now.House + " and those who live by its favour", Wants: "the realm kept whole, and an heir no one can question",
				Strength: math.Min(0.85, 0.45+0.1*math.Min(3, float64(houseAge)/100))})
			if changed <= 150 {
				fs[0].Strength -= 0.15
				old := g.Dynasties[len(g.Dynasties)-2].House
				fs = append(fs, Faction{Name: "the legitimists", Base: "families that rose under the " + old, Wants: "the " + old + " restored", Strength: 0.3 + 0.2*(1-float64(changed)/150)})
			}
		}
		if tr := l.in.Trade; tr != nil && c.ID <= len(tr.Countries) {
			f := Faction{Name: "the caravan masters", Base: "the merchants of its roads and markets", Wants: "open roads and low tolls", Strength: 0.15 + 0.6*wealth}
			if c.CapitalPort {
				f.Name, f.Base = "the harbour guilds", "the shipowners and merchants of "+c.CapitalName
			}
			if ps := tr.Countries[c.ID-1].Partners; len(ps) > 0 && l.countryName(ps[0]) != "" {
				f.Wants = "peace with " + l.countryName(ps[0]) + ", and the tolls kept low"
			}
			if g.Kind == GovMerchant {
				f.Strength = math.Max(f.Strength, 0.7)
			}
			fs = append(fs, f)
		}
		if faith != 0 {
			f := Faction{Name: "the temple", Base: "the keepers of " + l.theFaith(faith), Wants: "the law kept as the teaching has it", Strength: 0.1 + 0.6*faithPct/100}
			if others > 0 {
				f.Wants = "the other faiths of the country put down"
			}
			if holy {
				f.Strength += 0.15
			}
			if g.Kind == GovTheocracy {
				f.Strength = math.Max(f.Strength, 0.75)
			}
			fs = append(fs, f)
		}
		if ch := l.in.Chronicle; ch != nil {
			if c.ID <= len(ch.Diplomacy.Countries) {
				if rivals := ch.Diplomacy.Countries[c.ID-1].Rivals; len(rivals) > 0 {
					f := Faction{Name: "the lords of the marches", Base: "the captains who hold the borders", Wants: "the border with " + l.countryName(rivals[0]) + " held, by war if it comes to it",
						Strength: math.Min(0.75, 0.3+0.12*float64(len(rivals)))}
					for _, d := range ch.Diplomacy.Disputes {
						if d.Claimant == c.ID {
							f.Wants = "war with " + l.countryName(d.Holder) + " for " + d.Name
							f.Strength += 0.1
							break
						}
					}
					fs = append(fs, f)
				}
			}
			var folk *world.Minority
			for k := range ch.Tongues.Minorities {
				if m := &ch.Tongues.Minorities[k]; m.Country == c.ID && (folk == nil || m.People > folk.People) {
					folk = m
				}
			}
			if folk != nil && folk.Pct >= 3 {
				fs = append(fs, Faction{Name: "the " + l.cultureName(folk.Culture) + " of " + folk.Name, Base: "a people of another language than the court's", Wants: "their own law and their own tongue",
					Strength: math.Min(0.7, 0.2+folk.Pct/40)})
			}
		}
		if rs := c.Resources; rs != nil {
			switch {
			case rs.Soil >= rs.Ore && rs.Soil >= rs.Coal && rs.Soil > 0 && g.Kind != GovTribal:
				fs = append(fs, Faction{Name: "the grain lords", Base: "the holders of its best land", Wants: "cheap hands for the harvest, and no tax on the land", Strength: 0.35})
			case rs.Ore+rs.Coal > 0:
				fs = append(fs, Faction{Name: "the mine owners", Base: "those who hold the pits and the smelters", Wants: "the mines kept in their hands and out of the treasury's", Strength: 0.35})
			}
		}
		sort.SliceStable(fs, func(a, b int) bool { return fs[a].Strength > fs[b].Strength })
		if len(fs) > 4 {
			fs = fs[:4]
		}
		// Who holds the state: the court, the elders or the old families
		// where they are still the strongest or near it, and else whoever is.
		hold := 0
		for k := range fs {
			if (fs[k].Name == "the court" || fs[k].Name == "the elders of the clans" || fs[k].Name == "the old families") && fs[k].Strength >= fs[0].Strength-0.2 {
				hold = k
			}
		}
		if g.Kind == GovMerchant || g.Kind == GovTheocracy {
			hold = 0
		}
		for k := range fs {
			fs[k].Strength = math.Round(100*math.Max(0.05, math.Min(1, fs[k].Strength))) / 100
			fs[k].Leader = leader()
			if fs[k].Name == "the court" {
				fs[k].Leader = g.Ruler
			}
			fs[k].Ruling = k == hold
		}
		g.Factions = fs

		// How firmly it stands.
		score := 0.8
		if changed <= 60 {
			score -= 0.2
		}
		recent := 0.0
		for _, d := range g.Disputes {
			if d.YearsAgo <= 100 {
				recent += 0.08
			}
		}
		score -= math.Min(0.24, recent)
		if len(fs) > 1 {
			var rival *Faction
			for k := range fs {
				if k != hold && (rival == nil || fs[k].Strength > rival.Strength) {
					rival = &fs[k]
				}
			}
			gap := fs[hold].Strength - rival.Strength
			score -= math.Max(0, 0.2-gap)
			one := func(f *Faction) bool { return f.Name == "the court" || f.Name == "the temple" }
			verb, holds := "press for", "hold"
			switch {
			case gap < 0.05 && one(rival):
				verb = "is strong enough to demand"
			case gap < 0.05:
				verb = "are strong enough to demand"
			case one(rival):
				verb = "presses for"
			}
			if one(&fs[hold]) {
				holds = "holds"
			}
			g.Struggle = fmt.Sprintf("%s %s the state under %s; %s, led by %s, %s %s.", upper(fs[hold].Name), holds, fs[hold].Leader, rival.Name, rival.Leader, verb, rival.Wants)
			if fs[hold].Name == "the court" {
				g.Struggle = fmt.Sprintf("The court holds the state; %s, led by %s, %s %s.", rival.Name, rival.Leader, verb, rival.Wants)
			}
		}
		score += 0.15 * (wealth - 0.5)
		g.Score = math.Round(100*math.Max(0, math.Min(1, score))) / 100
		switch {
		case g.Score >= 0.6:
			g.Stability = stableSettled
		case g.Score >= 0.4:
			g.Stability = stableUneasy
		default:
			g.Stability = stableEdge
		}
		text := fmt.Sprintf("%s is %s. %s rules from %s", c.Name, g.Form, g.Ruler, c.CapitalName)
		if n := len(g.Dynasties); n > 0 && !g.Chosen {
			d := g.Dynasties[n-1]
			text += fmt.Sprintf(", %s of the %s, which has held it for %s", ordinalWord(d.Rulers), d.House, span(max(d.FromYearsAgo, 1)))
			if n > 1 {
				text += fmt.Sprintf(" and is %s house to do so", ordinalWord(n))
			}
		}
		text += ". " + g.Succession
		g.Text = text
	}
}

// ordinalWord is "the first", "the second" … for a place in a line.
func ordinalWord(n int) string {
	words := []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth", "eleventh", "twelfth"}
	if n >= 1 && n <= len(words) {
		return "the " + words[n-1]
	}
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return fmt.Sprintf("the %d%s", n, suffix)
}

// government is how a country is ruled; nil for one whose rulers are not told.
func (l *Lore) government(country int) *Government {
	if country < 1 || country > len(l.Governments) || l.Governments[country-1].Kind == "" {
		return nil
	}
	return &l.Governments[country-1]
}

// governEntry is a country's government as facts and lines.
func (l *Lore) governLines(g *Government) (facts [][2]string, lines []string) {
	facts = [][2]string{{"Government", upper(g.Kind)}, {"Stability", upper(g.Stability)}}
	lines = []string{g.Text}
	if g.Struggle != "" {
		lines = append(lines, g.Struggle)
	}
	return facts, lines
}

// governChapter is the governments as a chapter, a country an entry.
func (l *Lore) governChapter() Chapter {
	counts := map[string]int{}
	for i := range l.Governments {
		if k := l.Governments[i].Kind; k != "" {
			counts[k]++
		}
	}
	var kinds []string
	for _, k := range []string{GovMonarchy, GovEmpire, GovRepublic, GovMerchant, GovTheocracy, GovTribal} {
		if counts[k] > 0 {
			kinds = append(kinds, fmt.Sprintf("%d %s", counts[k], plural(k, counts[k])))
		}
	}
	c := Chapter{Key: "politics", Title: "Politics",
		Intro: "How each country is ruled: what kind of state it is, the houses that have held it, the successions that were fought over and the powers within it today. The world has " + listOf(kinds) + "."}
	for i := range l.Governments {
		g := &l.Governments[i]
		if g.Kind == "" {
			continue
		}
		info := l.country(g.Country)
		e := Entry{Title: info.Name, Sub: g.Form, Country: g.Country}
		e.Facts, e.Lines = l.governLines(g)
		for _, f := range g.Factions {
			held := ""
			if f.Ruling {
				held = ", who hold the state"
			}
			e.Facts = append(e.Facts, [2]string{upper(f.Name), fmt.Sprintf("%s%s; led by %s; they want %s (strength %.0f of 100)", f.Base, held, f.Leader, f.Wants, 100*f.Strength)})
		}
		if n := len(g.Dynasties); n > 1 {
			var parts []string
			from, lead := max(0, n-5), "Its houses, the first first: "
			if from > 0 {
				lead = fmt.Sprintf("The last five of its %d houses: ", n)
			}
			for _, d := range g.Dynasties[from:] {
				part := fmt.Sprintf("the %s (%s, %s)", d.House, span(max(d.FromYearsAgo-d.ToYearsAgo, 1)), countOf(d.Rulers, "ruler", "rulers"))
				if d.End != "" {
					part += ", " + d.End
				}
				parts = append(parts, part)
			}
			e.Lines = append(e.Lines, lead+strings.Join(parts, "; ")+".")
		}
		for k := len(g.Disputes) - 1; k >= 0 && k >= len(g.Disputes)-4; k-- {
			e.Lines = append(e.Lines, upper(ago(g.Disputes[k].YearsAgo))+": "+g.Disputes[k].Text)
		}
		e.Lon, e.Lat = at(info.CapitalLon, info.CapitalLat)
		c.Entries = append(c.Entries, e)
	}
	return c
}

// governSection is how one country is ruled.
func (l *Lore) governSection(country int) Section {
	s := Section{Key: "politics", Title: "How it is ruled"}
	g := l.government(country)
	if g == nil {
		return s
	}
	s.Facts, s.Lines = l.governLines(g)
	var names []string
	for _, f := range g.Factions {
		names = append(names, f.Name)
	}
	if len(names) > 0 {
		s.Facts = append(s.Facts, [2]string{"Factions", upper(listOf(names))})
	}
	if n := len(g.Disputes); n > 0 {
		s.Lines = append(s.Lines, "Its last disputed succession, "+ago(g.Disputes[n-1].YearsAgo)+": "+g.Disputes[n-1].Text)
	}
	return s
}

// plural is a kind of government in the plural, when there are several.
func plural(kind string, n int) string {
	if n == 1 {
		return kind
	}
	switch kind {
	case GovMonarchy:
		return "monarchies"
	case GovTheocracy:
		return "theocracies"
	}
	return kind + "s"
}

// countOf is "1 ruler", "3 rulers".
func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
