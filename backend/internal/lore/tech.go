package lore

import (
	"fmt"
	"math"
	"strings"

	"planet/internal/world"
)

// What each people knows how to do. Six arts are followed through the
// eras, state by state. An advance is made somewhere first, by a state
// that had reason to and the means: a plough where the fields had to feed
// more each year, steel where there was ore and a war to fight. From there
// it travels: over a border, by sea between harbours, among kin who speak
// one language, with a conquest, in defeat. No two states know the same.

// TechField is one art and the steps of it, the first what everyone has.
type TechField struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Steps []string `json:"steps"`

	who, trade string
}

var techFields = []TechField{
	{Key: "agriculture", Name: "Agriculture", who: "farmers", trade: "steward",
		Steps: []string{"the hoe and the seed plot", "the ox-drawn plough", "irrigation ditches", "crop rotation", "the heavy plough and the horse collar", "selective breeding", "the seed drill"}},
	{Key: "metallurgy", Name: "Metallurgy", who: "smiths", trade: "smith",
		Steps: []string{"worked stone and native copper", "smelted copper", "bronze", "wrought iron", "steel", "the blast furnace", "crucible steel"}},
	{Key: "navigation", Name: "Navigation", who: "sailors", trade: "shipwright",
		Steps: []string{"rafts and dugouts", "the plank-built boat and the sail", "the keel and the steering oar", "sailing by the stars", "the compass", "the ocean-going ship", "charts drawn to scale"}},
	{Key: "medicine", Name: "Medicine", who: "healers", trade: "physician",
		Steps: []string{"herb lore", "bone-setting and the cleaning of wounds", "the written herbal", "quarantine", "surgery taught from the body", "inoculation"}},
	{Key: "engineering", Name: "Engineering", who: "builders", trade: "mason",
		Steps: []string{"mud brick and timber", "dressed stone", "the arch and the vault", "aqueducts and paved roads", "the watermill", "the windmill and the crane", "the mechanical clock"}},
	{Key: "warfare", Name: "Warfare", who: "captains", trade: "captain",
		Steps: []string{"the war band", "the shield wall", "drilled foot and the war horse", "siege engines", "the crossbow and plate armour", "gunpowder"}},
}

// The arts by their place in techFields.
const (
	artFarm = iota
	artMetal
	artSail
	artHeal
	artBuild
	artWar
)

// Advance is an art's step made for the first time in the world.
type Advance struct {
	Field string `json:"field"`
	Level int    `json:"level"`
	Name  string `json:"name"`
	// Polity is the state it was made in, State its name, Town its seat.
	YearsAgo int     `json:"yearsAgo"`
	Polity   int     `json:"polity"`
	State    string  `json:"state"`
	Town     string  `json:"town"`
	Lon      float64 `json:"lon"`
	Lat      float64 `json:"lat"`
	// By is who is given the credit, and Why what brought it on.
	By  string `json:"by"`
	Why string `json:"why"`
	// Holders is how many countries of today have it.
	Holders int `json:"holders"`
}

// Spread is a step of an art passing from one state to another.
type Spread struct {
	Field    string `json:"field"`
	Level    int    `json:"level"`
	From     int    `json:"from"` // polity ids
	To       int    `json:"to"`
	YearsAgo int    `json:"yearsAgo"`
	// How is the way it went: "border", "sea", "kin", "conquest" or "defeat".
	How string `json:"how"`
}

// TechLoss is a step of an art a state lost.
type TechLoss struct {
	Field    string `json:"field"`
	Name     string `json:"name"`
	Polity   int    `json:"polity"`
	YearsAgo int    `json:"yearsAgo"`
	Why      string `json:"why"`
}

// CountryTech is what a country of today knows.
type CountryTech struct {
	Country int `json:"country"`
	// Levels is how far it has come in each art, in the order of the
	// fields, Names the steps it stands on and Via how it came by each.
	Levels []int    `json:"levels"`
	Names  []string `json:"names"`
	Via    []string `json:"via"`
	// Lead is the art it is furthest ahead of the others in and Lag the one
	// it is furthest behind in, by their keys; "" where it is neither.
	Lead string `json:"lead,omitempty"`
	Lag  string `json:"lag,omitempty"`
	Text string `json:"text"`
}

// Tech is the arts of a world: who made each step first, how the steps
// travelled and what each country knows today.
type Tech struct {
	Fields    []TechField   `json:"fields"`
	Advances  []Advance     `json:"advances"`
	Spreads   []Spread      `json:"spreads"`
	Lost      []TechLoss    `json:"lost"`
	Countries []CountryTech `json:"countries"` // by country id - 1

	// levels is how far each state came, by polity id.
	levels map[int][]int
}

const (
	// A step no one has made takes at least this many years to follow the
	// last.
	stepYearsMin = 300.0
	// Sea contact reaches this far between two courts, and kin this far.
	seaReachKm = 3500.0
	kinReachKm = 4000.0
)

// level is how far a state came in an art, 0 for one that never was.
func (t *Tech) level(polity, art int) int {
	if t == nil || t.levels[polity] == nil {
		return 0
	}
	return t.levels[polity][art]
}

// recent is the last moment of some kinds a state was part of, an era or
// so many before; nil for none.
func (l *Lore) recent(polity, era, reach int, fits func(m *Moment) bool) *Moment {
	ids := l.by[polity]
	for k := len(ids) - 1; k >= 0; k-- {
		m := &l.Moments[ids[k]]
		if m.Era > era {
			continue
		}
		if era-m.Era > reach {
			break
		}
		if fits(m) {
			return m
		}
	}
	return nil
}

// tellTech follows the arts through the eras.
func (l *Lore) tellTech() {
	h := l.in.History
	nf := len(techFields)
	t := &Tech{Fields: techFields, levels: map[int][]int{}}
	l.Tech = t
	lv := t.levels
	via := map[int][]string{}
	known := map[int][]int{} // the best any state of a culture came to
	top := make([]int, nf)
	// A well-placed state makes a step about this often, and a step no one
	// in the world has made waits for its time: the steps of an art are
	// spread over the whole of the history.
	pace := math.Min(0.45, 9/float64(max(len(h.Eras)-1, 1)))
	last := make([]int, nf) // the era each art's last new step was made in
	wait := make([]int, nf)
	// A short history does not begin with the hoe: what a step takes at the
	// least is three centuries, and the steps the history has no room for
	// were made before it begins.
	base := make([]int, nf)
	for f := range wait {
		steps := len(techFields[f].Steps)
		wait[f] = max(1, (len(h.Eras)-1)/steps, int(math.Ceil(stepYearsMin/float64(max(h.StepYears, 1)))))
		base[f] = max(0, steps-1-(len(h.Eras)-1)/wait[f])
		top[f] = base[f]
	}
	byEra := make([][]int, len(h.Eras))
	for i := range l.Moments {
		byEra[l.Moments[i].Era] = append(byEra[l.Moments[i].Era], i)
	}
	stepName := func(f, level int) string { return techFields[f].Steps[level] }

	for e := range h.Eras {
		lands := l.landsOf(e)
		ids := l.alive(e)
		years := h.Eras[e].YearsAgo
		most := 1.0
		for _, p := range ids {
			most = math.Max(most, l.an.of(e, p).people)
		}

		// A new state starts with what its parent knew, or its people.
		for _, p := range ids {
			if lv[p] != nil {
				continue
			}
			lv[p], via[p] = append([]int(nil), base...), make([]string, nf)
			parent, born := 0, ""
			for _, id := range byEra[e] {
				m := &l.Moments[id]
				switch {
				case m.Kind == world.EventSplit && len(m.Polities) >= 2 && m.Polities[0] == p:
					parent = m.Polities[1]
				case m.Kind == world.EventCollapse && len(m.Polities) >= 2 && contains(m.Polities[1:], p):
					parent, born = m.Polities[0], m.Kind
				case m.Kind == world.EventUnite && len(m.Polities) >= 2 && m.Polities[0] == p:
					for _, member := range m.Polities[1:] {
						for f := range lv[p] {
							if lv[member] != nil && lv[member][f] > lv[p][f] {
								lv[p][f], via[p][f] = lv[member][f], "brought to it by "+l.name(member)
							}
						}
					}
				}
			}
			q := l.polity(p)
			switch {
			case parent != 0 && lv[parent] != nil:
				r := l.rand("tech/lost", p)
				for f := range lv[p] {
					lv[p][f] = lv[parent][f]
					switch {
					case lv[p][f] == 0:
					case via[parent][f] == "first made here":
						via[p][f] = "first made under " + l.name(parent)
					case via[parent][f] == "worked out at home" || via[parent][f] == "":
						via[p][f] = "kept from its days under " + l.name(parent)
					default:
						via[p][f] = via[parent][f]
					}
					// What an empire kept up, its heirs may not.
					if born == world.EventCollapse && (f == artSail || f == artHeal || f == artBuild) && lv[p][f] >= 3 && r.Float64() < 0.25 {
						t.Lost = append(t.Lost, TechLoss{Field: techFields[f].Key, Name: stepName(f, lv[p][f]), Polity: p, YearsAgo: years,
							Why: "in the breaking of " + l.name(parent)})
						lv[p][f]--
						via[p][f] = "what was left after the breaking of " + l.name(parent)
					}
				}
			case q != nil && known[q.Culture] != nil:
				for f := range lv[p] {
					if had := known[q.Culture][f] - 1; had > lv[p][f] {
						lv[p][f], via[p][f] = had, "handed down among the "+l.cultureName(q.Culture)
					}
				}
			}
		}

		// What everyone knew when the era began: a step is learned from that.
		before := map[int][]int{}
		for _, p := range ids {
			before[p] = append([]int(nil), lv[p]...)
		}
		moved := map[int][]bool{}
		for _, p := range ids {
			moved[p] = make([]bool, nf)
		}
		learn := func(p, f, from int, how, says string) {
			if moved[p] == nil || moved[p][f] || lv[p][f] >= len(techFields[f].Steps)-1 {
				return
			}
			lv[p][f]++
			moved[p][f] = true
			via[p][f] = says
			t.Spreads = append(t.Spreads, Spread{Field: techFields[f].Key, Level: lv[p][f], From: from, To: p, YearsAgo: years, How: how})
		}

		// With a conquest goes what the conquered knew; a war teaches both.
		for _, id := range byEra[e] {
			m := &l.Moments[id]
			if (m.Kind != world.EventWar && m.Kind != world.EventConquest) || len(m.Polities) < 2 {
				continue
			}
			a, b := m.Polities[0], m.Polities[1]
			if lv[a] == nil || lv[b] == nil {
				continue
			}
			for f := 0; f < nf; f++ {
				switch {
				case m.Kind == world.EventConquest && lv[b][f] > lv[a][f]:
					learn(a, f, b, "conquest", "taken with the conquest of "+l.name(b))
				case f == artWar && lv[a][f] > lv[b][f]:
					learn(b, f, a, "defeat", "learned in defeat by "+l.name(a))
				case f == artMetal && lv[b][f] > lv[a][f]:
					learn(a, f, b, "conquest", "carried home from the war with "+l.name(b))
				}
			}
		}

		// Who can learn from whom: over a border, by sea, among kin.
		type court struct {
			polity   int
			lon, lat float64
			culture  int
			coastal  bool
		}
		var courts []court
		at := map[int]court{}
		for _, p := range ids {
			pr, ok := l.seatOf(e, p)
			if !ok {
				continue
			}
			c := court{polity: p, lon: pr.Lon, lat: pr.Lat, coastal: lands[p] != nil && lands[p].coast > 0}
			if q := l.polity(p); q != nil {
				c.culture = q.Culture
			}
			courts = append(courts, c)
			at[p] = c
		}
		for _, p := range ids {
			ld, me := lands[p], at[p]
			if ld == nil {
				continue
			}
			r := l.rand("tech/learn", e*100003+p)
			var bySea, kin []int
			for _, o := range courts {
				if o.polity == p {
					continue
				}
				d := kmBetween(me.lon, me.lat, o.lon, o.lat)
				if me.coastal && o.coastal && d <= seaReachKm && (before[p][artSail] >= 1 || before[o.polity][artSail] >= 2) && !contains(ld.next, o.polity) {
					bySea = append(bySea, o.polity)
				}
				if me.culture != 0 && o.culture == me.culture && d <= kinReachKm {
					kin = append(kin, o.polity)
				}
			}
			for f := 0; f < nf; f++ {
				ahead := func(of []int) int {
					best := 0
					for _, o := range of {
						if before[o] != nil && before[o][f] > before[p][f] && (best == 0 || before[o][f] > before[best][f]) {
							best = o
						}
					}
					return best
				}
				roll := r.Float64()
				if o := ahead(ld.next); o != 0 && roll < 0.9*pace {
					learn(p, f, o, "border", "learned from "+l.name(o)+" over the border")
				} else if o := ahead(bySea); o != 0 && roll < 0.6*pace {
					learn(p, f, o, "sea", "brought by sea from "+l.name(o))
				} else if o := ahead(kin); o != 0 && roll < 0.5*pace {
					learn(p, f, o, "kin", "brought by kin from "+l.name(o))
				}
			}
		}

		// And a step no one near has is made at home, by those with reason to.
		for _, p := range ids {
			ld, st := lands[p], l.an.of(e, p)
			if ld == nil || st == nil {
				continue
			}
			r := l.rand("tech/make", e*100003+p)
			size := 0.5 + 0.9*math.Sqrt(st.people/most)
			for f := 0; f < nf; f++ {
				roll := r.Float64()
				if moved[p][f] || lv[p][f] >= len(techFields[f].Steps)-1 {
					continue
				}
				suit, why := size, ""
				after := func(reach int, boost float64, says string, kinds ...string) {
					if m := l.recent(p, e, reach, func(m *Moment) bool { return contains(kinds, m.Kind) }); m != nil && why == "" {
						suit *= boost
						why = says
					}
				}
				switch f {
				case artFarm:
					after(2, 1.8, "after the famine, when the old ways had failed", world.DisasterFamine)
					if prev := l.an.of(e-1, p); prev != nil && st.people > 1.1*prev.people && why == "" {
						suit *= 1.3
						why = "its fields had more to feed every year"
					}
				case artMetal:
					if !ld.ore {
						suit *= 0.15
					} else {
						suit *= 1.5
					}
					after(2, 1.5, "at the new mines", world.EventMine)
					if lv[p][f] >= 4 && !ld.coal {
						suit *= 0.6
					}
				case artSail:
					if ld.coast == 0 {
						suit = 0
					} else {
						suit *= 0.6 + float64(ld.coast)/float64(len(ld.provinces))
					}
					after(2, 1.6, "for the ships that went out to its colonies", world.EventColony)
				case artHeal:
					after(2, 2.2, "after the plague, by those who had nursed the sick", world.DisasterPlague)
				case artBuild:
					after(2, 1.6, "in the rebuilding", world.DisasterEarthquake, world.DisasterFlood, world.DisasterStorm, world.DisasterEruption)
					if lv[p][f] > lv[p][artFarm]+1 {
						suit *= 0.3
					}
				case artWar:
					after(2, 1.7, "in the wars of those years", world.EventWar, world.EventConquest)
					if lv[p][f] > lv[p][artMetal]+1 {
						suit *= 0.25
					}
				}
				// What others have already is seldom made again, and what no
				// one has waits for its time.
				if lv[p][f] < top[f] {
					suit *= 0.2
				} else if e-last[f] < wait[f] {
					continue
				}
				if roll >= pace*suit {
					continue
				}
				lv[p][f]++
				moved[p][f] = true
				via[p][f] = "worked out at home"
				if lv[p][f] <= top[f] {
					continue
				}
				top[f], last[f] = lv[p][f], e
				via[p][f] = "first made here"
				adv := Advance{Field: techFields[f].Key, Level: lv[p][f], Name: stepName(f, lv[p][f]), YearsAgo: years, Polity: p, State: l.name(p), Why: why}
				if adv.Why == "" {
					adv.Why = []string{"in years of good harvests", "by smiths with ore to spare", "in its harbours", "in the houses of its healers", "for its growing towns", "by captains who had studied their defeats"}[f]
				}
				culture := 0
				if pr, ok := l.seatOf(e, p); ok {
					adv.Town, adv.Lon, adv.Lat, culture = pr.Name, pr.Lon, pr.Lat, pr.Culture
				}
				if q := l.polity(p); q != nil && culture == 0 {
					culture = q.Culture
				}
				nr := l.rand("tech/by", len(t.Advances))
				adv.By = l.namer.Person(culture, nr, nr.Float64() < 0.4) + " the " + techFields[f].trade
				t.Advances = append(t.Advances, adv)
			}
		}
		for _, p := range ids {
			q := l.polity(p)
			if q == nil {
				continue
			}
			if known[q.Culture] == nil {
				known[q.Culture] = make([]int, nf)
			}
			for f := range lv[p] {
				known[q.Culture][f] = max(known[q.Culture][f], lv[p][f])
			}
		}
	}

	// What each country knows today, and where it stands among the others.
	n := len(l.in.Countries.Table)
	t.Countries = make([]CountryTech, n)
	mean := make([]float64, nf)
	have := 0
	for id := 1; id <= n; id++ {
		ct := &t.Countries[id-1]
		ct.Country = id
		p := l.polityOf(id)
		if lv[p] == nil {
			continue
		}
		have++
		ct.Levels = append([]int(nil), lv[p]...)
		ct.Via = append([]string(nil), via[p]...)
		for f, level := range ct.Levels {
			ct.Names = append(ct.Names, stepName(f, level))
			mean[f] += float64(level)
			if ct.Via[f] == "" {
				ct.Via[f] = "known since before the histories begin"
			}
		}
	}
	for f := range mean {
		mean[f] /= float64(max(have, 1))
	}
	for i := range t.Advances {
		a := &t.Advances[i]
		f := fieldIndex(a.Field)
		for _, ct := range t.Countries {
			if ct.Levels != nil && ct.Levels[f] >= a.Level {
				a.Holders++
			}
		}
	}
	for i := range t.Countries {
		ct := &t.Countries[i]
		if ct.Levels == nil {
			continue
		}
		lead, lag := -1, -1
		for f, level := range ct.Levels {
			d := float64(level) - mean[f]
			if d >= 0.8 && (lead < 0 || d > float64(ct.Levels[lead])-mean[lead]) {
				lead = f
			}
			if d <= -0.8 && (lag < 0 || d < float64(ct.Levels[lag])-mean[lag]) {
				lag = f
			}
		}
		name := l.countryName(ct.Country)
		var parts []string
		if lead >= 0 {
			ct.Lead = techFields[lead].Key
			parts = append(parts, fmt.Sprintf("%s is ahead of most in %s: its %s have %s, %s.", name, strings.ToLower(techFields[lead].Name), techFields[lead].who, ct.Names[lead], ct.Via[lead]))
		}
		if lag >= 0 {
			ct.Lag = techFields[lag].Key
			who := ""
			if lead >= 0 {
				who = "But its " + techFields[lag].who
			} else {
				who = "The " + techFields[lag].who + " of " + name
			}
			parts = append(parts, fmt.Sprintf("%s are behind: they have no more than %s.", who, ct.Names[lag]))
		}
		if len(parts) == 0 {
			parts = append(parts, name+" knows what its neighbours know, no more and no less.")
		}
		ct.Text = strings.Join(parts, " ")
	}
}

// fieldIndex is an art's place among the fields by its key.
func fieldIndex(key string) int {
	for f := range techFields {
		if techFields[f].Key == key {
			return f
		}
	}
	return 0
}

// techChapter is the arts as a chapter: each art's steps, then each country.
func (l *Lore) techChapter() Chapter {
	t := l.Tech
	c := Chapter{Key: "technology", Title: "Technology",
		Intro: "Six arts followed through the eras. A step is made somewhere first, by a state with the reason and the means, and travels from there: over a border, by sea, among kin, with a conquest or in defeat."}
	if t == nil {
		return c
	}
	countries := 0
	for _, ct := range t.Countries {
		if ct.Levels != nil {
			countries++
		}
	}
	ways := map[string]map[string]int{}
	for _, s := range t.Spreads {
		if ways[s.Field] == nil {
			ways[s.Field] = map[string]int{}
		}
		ways[s.Field][s.How]++
	}
	for f, field := range techFields {
		e := Entry{Title: field.Name}
		var leaders []string
		best := 0
		for _, ct := range t.Countries {
			if ct.Levels != nil && ct.Levels[f] > best {
				best = ct.Levels[f]
			}
		}
		for _, ct := range t.Countries {
			if ct.Levels != nil && ct.Levels[f] == best && len(leaders) < 4 {
				leaders = append(leaders, l.countryName(ct.Country))
			}
		}
		e.Sub = fmt.Sprintf("the furthest today: %s, in %s", field.Steps[best], listOf(leaders))
		for _, a := range t.Advances {
			if a.Field != field.Key {
				continue
			}
			line := fmt.Sprintf("%s: first made %s in %s", upper(a.Name), ago(a.YearsAgo), a.State)
			if a.Town != "" {
				line += ", at " + a.Town
			}
			line += fmt.Sprintf(", %s; the credit goes to %s. %d of %d countries have it today.", a.Why, a.By, a.Holders, countries)
			e.Lines = append(e.Lines, line)
		}
		if w := ways[field.Key]; len(w) > 0 {
			var parts []string
			for _, how := range []string{"border", "sea", "kin", "conquest", "defeat"} {
				if w[how] > 0 {
					parts = append(parts, fmt.Sprintf("%d %s", w[how], map[string]string{"border": "over a border", "sea": "by sea", "kin": "among kin", "conquest": "with a conquest", "defeat": "in defeat"}[how]))
				}
			}
			e.Lines = append(e.Lines, "Its steps passed from state to state "+listOf(parts)+".")
		}
		for _, lost := range t.Lost {
			if lost.Field == field.Key && len(e.Lines) < 14 {
				e.Lines = append(e.Lines, fmt.Sprintf("%s lost %s %s, %s.", l.name(lost.Polity), lost.Name, ago(lost.YearsAgo), lost.Why))
			}
		}
		if len(e.Lines) > 0 {
			c.Entries = append(c.Entries, e)
		}
	}
	for _, ct := range t.Countries {
		if ct.Levels == nil {
			continue
		}
		info := l.country(ct.Country)
		e := Entry{Title: info.Name, Sub: "what it knows today", Country: ct.Country, Lines: []string{ct.Text}}
		for f, field := range techFields {
			e.Facts = append(e.Facts, [2]string{field.Name, fmt.Sprintf("%s, %s", ct.Names[f], ct.Via[f])})
		}
		e.Lon, e.Lat = at(info.CapitalLon, info.CapitalLat)
		c.Entries = append(c.Entries, e)
	}
	return c
}

// techSection is what a country knows.
func (l *Lore) techSection(country int) Section {
	s := Section{Key: "technology", Title: "What it knows"}
	if l.Tech == nil || country < 1 || country > len(l.Tech.Countries) {
		return s
	}
	ct := l.Tech.Countries[country-1]
	if ct.Levels == nil {
		return s
	}
	for f, field := range techFields {
		s.Facts = append(s.Facts, [2]string{field.Name, upper(ct.Names[f])})
	}
	s.Lines = []string{ct.Text}
	return s
}
