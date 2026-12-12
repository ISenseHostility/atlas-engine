package lore

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"planet/internal/world"
)

// The people the past is remembered by. The history names every ruler
// and what happened in each reign; the lore has already credited every
// art to someone, given every faith a founder and found the cause of
// every war. Here those become people: rulers with their kin, the
// commanders who fought their wars, the explorers who planted their
// colonies, the makers of the arts and the founders of the faiths, each
// with a nature, something they wanted, what they did, and what is left
// of it.

// The kinds of figure.
const (
	FigureRuler     = "ruler"
	FigureCommander = "commander"
	FigureExplorer  = "explorer"
	FigureInventor  = "inventor"
	FigureProphet   = "religious leader"
)

// Kin is someone a figure is tied to by blood, marriage or service.
type Kin struct {
	// Relation is what the figure is to them: "son of", "married to".
	Relation string `json:"relation"`
	Name     string `json:"name"`
	// Figure is their id where they are a figure too, else 0.
	Figure int `json:"figure,omitempty"`
}

// Figure is someone the past remembers.
type Figure struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Epithet string `json:"epithet,omitempty"`
	Kind    string `json:"kind"`
	// Polity is the state they served or ruled, Country the present
	// country that state is (0 for one that is gone).
	Polity  int    `json:"polity"`
	Country int    `json:"country"`
	Culture int    `json:"culture"`
	House   string `json:"house,omitempty"`
	// BornYearsAgo and DiedYearsAgo bound the life; DiedYearsAgo is 0
	// for one who lives.
	BornYearsAgo int `json:"bornYearsAgo"`
	DiedYearsAgo int `json:"diedYearsAgo"`
	// Nature is what they were like, Motive what they wanted.
	Nature []string `json:"nature"`
	Motive string   `json:"motive"`
	Family []Kin    `json:"family,omitempty"`
	Deeds  []string `json:"deeds"`
	// Legacy is what is left of what they did.
	Legacy string  `json:"legacy"`
	Lon    float64 `json:"lon"`
	Lat    float64 `json:"lat"`

	weight float64
}

// The most figures of each kind that are told of.
const (
	rulersTold     = 140
	commandersTold = 50
	explorersTold  = 40
	inventorsTold  = 40
)

var femaleTitles = map[string]bool{"Queen": true, "Princess": true, "Duchess": true, "High Queen": true, "Grand Duchess": true, "Lady": true, "Empress": true}

// natures are what an epithet says of a ruler.
var natures = map[string][]string{
	"the Great":     {"far-sighted", "open-handed"},
	"the Conqueror": {"ambitious", "ruthless"},
	"the Founder":   {"patient", "stubborn"},
	"the Last":      {"proud", "ill-served"},
	"the Builder":   {"methodical", "vain"},
	"the Old":       {"cautious", "shrewd"},
	"the Brief":     {"rash", "sickly"},
}

var (
	courtNatures   = []string{"pious", "suspicious", "generous", "cold", "learned", "quick-tempered", "witty", "dutiful", "melancholy", "grasping", "easy-going", "just"}
	soldierNatures = []string{"bold", "patient", "cruel", "loved by the ranks", "careful of lives", "vain", "silent", "tireless", "cunning"}
	seaNatures     = []string{"restless", "curious", "hard on a crew", "lucky", "godless", "obstinate", "a born liar", "fearless"}
	makerNatures   = []string{"obsessive", "secretive", "free with what they knew", "quarrelsome", "self-taught", "absent-minded", "exacting", "poor all their life"}
	holyNatures    = []string{"austere", "gentle", "unbending", "a great speaker", "silent for years at a time", "fierce", "humble", "visionary"}
)

// two picks two different natures from a pool.
func two(r *rand.Rand, pool []string) []string {
	a := r.IntN(len(pool))
	b := (a + 1 + r.IntN(len(pool)-1)) % len(pool)
	return []string{pool[a], pool[b]}
}

// tellFigures finds the people the past is remembered by.
func (l *Lore) tellFigures() {
	h := l.in.History
	if len(h.Eras) == 0 {
		return
	}
	var all []Figure
	place := func(f *Figure, era int) {
		if p, ok := l.seatOf(min(max(era, 0), len(h.Eras)-1), f.Polity); ok {
			f.Lon, f.Lat = p.Lon, p.Lat
		} else if c := l.country(f.Country); c != nil {
			f.Lon, f.Lat = c.CapitalLon, c.CapitalLat
		}
	}
	of := func(polity int) (country, culture int) {
		if p := l.polity(polity); p != nil {
			return p.Country, p.Culture
		}
		return 0, 0
	}
	lives := func(polity int) bool { p := l.polity(polity); return p != nil && p.Country != 0 }

	// The rulers: those with a name to them, and those who rule today.
	type at struct{ polity, reign int }
	var notable []at
	weight := map[at]float64{}
	for p := range h.Reigns {
		for i, rg := range h.Reigns[p] {
			w := float64(len(rg.Deeds)) + float64(rg.FromYearsAgo-rg.ToYearsAgo)/40
			if rg.Epithet != "" {
				w += 2
			}
			if rg.ToYearsAgo == 0 && lives(p+1) {
				w += 3
			}
			if rg.Epithet == "" && len(rg.Deeds) < 2 && !(rg.ToYearsAgo == 0 && lives(p+1)) {
				continue
			}
			notable = append(notable, at{p + 1, i})
			weight[at{p + 1, i}] = w
		}
	}
	// Those who rule today are told of whatever else there is room for.
	sort.SliceStable(notable, func(a, b int) bool { return weight[notable[a]] > weight[notable[b]] })
	if len(notable) > rulersTold {
		kept := notable[:rulersTold]
		for _, n := range notable[rulersTold:] {
			if h.Reigns[n.polity-1][n.reign].ToYearsAgo == 0 && lives(n.polity) {
				kept = append(kept, n)
			}
		}
		notable = kept
	}
	sort.SliceStable(notable, func(a, b int) bool {
		if notable[a].polity != notable[b].polity {
			return notable[a].polity < notable[b].polity
		}
		return notable[a].reign < notable[b].reign
	})
	rulerID := map[at]int{}
	for k, n := range notable {
		rulerID[n] = k + 1
	}
	// The houses that ruled somewhere in each era, to marry into.
	houses := func(era, not int) []string {
		var out []string
		for _, id := range l.alive(era) {
			if rg := l.an.reignAt(id, era); rg != nil && rg.House != "" && id != not && !contains(out, rg.House) {
				out = append(out, rg.House)
			}
		}
		return out
	}
	born := map[at]int{}
	for _, n := range notable {
		rg := h.Reigns[n.polity-1][n.reign]
		list := h.Reigns[n.polity-1]
		r := l.rand("ruler", n.polity*1000+n.reign)
		f := Figure{ID: rulerID[n], Name: rg.Name, Title: rg.Title, Epithet: rg.Epithet, Kind: FigureRuler, Polity: n.polity, House: rg.House, weight: weight[n]}
		f.Country, f.Culture = of(n.polity)
		female := femaleTitles[rg.Title]
		f.BornYearsAgo = rg.FromYearsAgo + 18 + r.IntN(20)
		f.DiedYearsAgo = rg.ToYearsAgo
		era := l.an.era(rg.FromYearsAgo)
		place(&f, era)

		// Kin: those of the same house who ruled before and after.
		child, sibling, parent := "son of", "brother of", "father of"
		if female {
			child, sibling, parent = "daughter of", "sister of", "mother of"
		}
		if rg.House != "" {
			if n.reign > 0 && list[n.reign-1].House == rg.House {
				prev := list[n.reign-1]
				rel := child
				if prev.FromYearsAgo-prev.ToYearsAgo < 15 {
					rel = sibling
				} else if b, ok := born[at{n.polity, n.reign - 1}]; ok {
					f.BornYearsAgo = min(f.BornYearsAgo, b-17)
				}
				f.BornYearsAgo = max(f.BornYearsAgo, rg.FromYearsAgo+1)
				f.Family = append(f.Family, Kin{Relation: rel, Name: prev.Title + " " + prev.Name, Figure: rulerID[at{n.polity, n.reign - 1}]})
			} else if n.reign > 0 {
				f.Family = append(f.Family, Kin{Relation: "first of the house to rule, after", Name: list[n.reign-1].Title + " " + list[n.reign-1].Name, Figure: rulerID[at{n.polity, n.reign - 1}]})
			}
			if hs := houses(era, n.polity); len(hs) > 0 {
				f.Family = append(f.Family, Kin{Relation: "married to", Name: fmt.Sprintf("%s of the %s", l.namer.Person(f.Culture, r, !female), hs[r.IntN(len(hs))])})
			} else {
				f.Family = append(f.Family, Kin{Relation: "married to", Name: l.namer.Person(f.Culture, r, !female)})
			}
			if n.reign+1 < len(list) && list[n.reign+1].House == rg.House {
				next := list[n.reign+1]
				rel := parent
				if rg.FromYearsAgo-rg.ToYearsAgo < 15 {
					rel = sibling
				}
				f.Family = append(f.Family, Kin{Relation: rel, Name: next.Title + " " + next.Name, Figure: rulerID[at{n.polity, n.reign + 1}]})
			}
		}
		born[n] = f.BornYearsAgo

		// What they were like, and what they wanted.
		if nat, ok := natures[rg.Epithet]; ok {
			f.Nature = []string{nat[0], courtNatures[r.IntN(len(courtNatures))]}
			if r.Float64() < 0.4 {
				f.Nature[0] = nat[1]
			}
		} else {
			f.Nature = two(r, courtNatures)
		}
		deeds := strings.Join(rg.Deeds, "; ")
		switch {
		case strings.Contains(deeds, "founded"):
			f.Motive = "to answer to no one"
		case strings.Contains(deeds, "conquered") || rg.Epithet == "the Conqueror":
			f.Motive = pick(r, []string{"to hold more than was inherited", "to be feared before being loved", "to leave no rival within a month's march"})
		case strings.Contains(deeds, "lost the realm"):
			f.Motive = "to keep what could not be kept"
		case strings.Contains(deeds, "lost"):
			f.Motive = pick(r, []string{"to win back what was lost", "to hold what was left"})
		case rg.House == "":
			f.Motive = pick(r, []string{"to be chosen again", "to leave the laws better than they were found", "to keep the great families from each other's throats"})
		default:
			f.Motive = pick(r, []string{"to die in bed with the treasury full", "to see the children well married", "to be remembered kindly", "to see the faith honoured", "to hand on the house's lands undivided"})
		}
		for _, d := range rg.Deeds {
			f.Deeds = append(f.Deeds, upper(d)+".")
		}
		reigned := rg.FromYearsAgo - rg.ToYearsAgo
		if len(f.Deeds) == 0 {
			f.Deeds = append(f.Deeds, fmt.Sprintf("Ruled %s for %s.", l.name(n.polity), span(max(reigned, 1))))
		}

		// What is left of it.
		var dyn *Dynasty
		if g := l.government(f.Country); g != nil {
			for k := range g.Dynasties {
				if d := &g.Dynasties[k]; d.House == rg.House && strings.Contains(d.Founder, rg.Name) && d.Rulers > 1 {
					dyn = d
				}
			}
		}
		switch {
		case rg.ToYearsAgo == 0 && lives(n.polity):
			f.Legacy = fmt.Sprintf("Rules %s today.", l.countryName(f.Country))
		case strings.Contains(deeds, "founded") && lives(n.polity):
			f.Legacy = fmt.Sprintf("The state founded then stands today as %s.", l.countryName(f.Country))
		case strings.Contains(deeds, "founded"):
			f.Legacy = fmt.Sprintf("%s outlived its founder, and is gone now.", l.name(n.polity))
		case strings.Contains(deeds, "lost the realm"):
			f.Legacy = fmt.Sprintf("With this reign %s ended.", l.name(n.polity))
		case strings.Contains(deeds, "conquered") && lives(n.polity):
			f.Legacy = fmt.Sprintf("What was taken then is part of %s still.", l.countryName(f.Country))
		case strings.Contains(deeds, "conquered"):
			f.Legacy = "The conquests did not outlast the state that made them."
		case dyn != nil:
			f.Legacy = fmt.Sprintf("The %s, which began with this reign, gave %d rulers.", rg.House, dyn.Rulers)
		case reigned >= 40:
			f.Legacy = fmt.Sprintf("A reign of %s: most who were alive at its end had known no other ruler.", span(reigned))
		default:
			f.Legacy = "Remembered in the lists of rulers, and in the byname."
		}
		if dyn != nil && !strings.Contains(f.Legacy, "began with this reign") {
			f.Legacy += fmt.Sprintf(" The %s, which began with this reign, gave %d rulers.", rg.House, dyn.Rulers)
		}
		all = append(all, f)
	}
	// rulerAt is who ruled a state in an era: where one reign ended and
	// another began in it, the one that began.
	rulerAt := func(polity, era int) (Kin, *world.Reign) {
		if polity < 1 || polity > len(h.Reigns) {
			return Kin{}, nil
		}
		y := l.an.years(era)
		found := -1
		for i, rg := range h.Reigns[polity-1] {
			if rg.FromYearsAgo >= y && rg.ToYearsAgo <= y {
				found = i
			}
		}
		if found < 0 {
			return Kin{}, nil
		}
		rg := &h.Reigns[polity-1][found]
		return Kin{Name: rg.Title + " " + rg.Name, Figure: rulerID[at{polity, found}]}, rg
	}

	// named is the ruler of a state a moment's own words name, where they
	// name one: the moment knows better than the calendar who gave the order.
	named := func(polity int, m *Moment) (Kin, *world.Reign) {
		if polity >= 1 && polity <= len(h.Reigns) {
			for i := range h.Reigns[polity-1] {
				rg := &h.Reigns[polity-1][i]
				full := rg.Title + " " + rg.Name
				if k := strings.Index(m.Text, full); k >= 0 && rg.FromYearsAgo >= m.YearsAgo && rg.ToYearsAgo <= m.YearsAgo+2*max(h.StepYears, 1) {
					if end := k + len(full); end >= len(m.Text) || !strings.ContainsRune("IVXLC", rune(m.Text[end])) {
						return Kin{Name: full, Figure: rulerID[at{polity, i}]}, rg
					}
				}
			}
		}
		return rulerAt(polity, m.Era)
	}

	// The commanders: one to a state and a generation of its wars.
	type campaign struct {
		polity, from, era int
		moments           []*Moment
	}
	var campaigns []*campaign
	open := map[int]*campaign{}
	for i := range l.Moments {
		m := &l.Moments[i]
		if (m.Kind != world.EventWar && m.Kind != world.EventConquest) || len(m.Polities) < 2 {
			continue
		}
		p := m.Polities[0]
		c := open[p]
		if c == nil || c.from-m.YearsAgo > 30 {
			c = &campaign{polity: p, from: m.YearsAgo, era: m.Era}
			open[p] = c
			campaigns = append(campaigns, c)
		}
		c.moments = append(c.moments, m)
	}
	sort.SliceStable(campaigns, func(a, b int) bool { return len(campaigns[a].moments) > len(campaigns[b].moments) })
	if len(campaigns) > commandersTold {
		campaigns = campaigns[:commandersTold]
	}
	sort.SliceStable(campaigns, func(a, b int) bool { return campaigns[a].from > campaigns[b].from })
	for _, c := range campaigns {
		r := l.rand("commander", c.polity*10000+c.from)
		f := Figure{Kind: FigureCommander, Polity: c.polity, weight: 0.8 * float64(len(c.moments))}
		f.Country, f.Culture = of(c.polity)
		female := r.Float64() < 0.12
		f.Name = l.namer.Person(f.Culture, r, female)
		f.BornYearsAgo = c.from + 25 + r.IntN(20)
		f.DiedYearsAgo = max(1, c.moments[len(c.moments)-1].YearsAgo-r.IntN(25))
		f.Nature = two(r, soldierNatures)
		place(&f, c.era)
		lord, rg := named(c.polity, c.moments[0])
		foe := l.name(c.moments[0].Polities[1])
		if rg != nil {
			rel := "served"
			if rg.House != "" && r.Float64() < 0.3 {
				rel = map[bool]string{true: "sister of", false: "brother of"}[female]
				f.House = rg.House
			}
			lord.Relation = rel
			f.Family = append(f.Family, lord)
		}
		// Whether the foe had beaten the state before.
		avenge := false
		for _, mi := range l.by[c.polity] {
			m := &l.Moments[mi]
			if m.YearsAgo > c.from && m.YearsAgo-c.from < 120 && len(m.Polities) >= 2 && m.Polities[1] == c.polity && m.Polities[0] == c.moments[0].Polities[1] {
				avenge = true
			}
		}
		switch {
		case avenge:
			f.Motive = fmt.Sprintf("to pay %s back for what it had taken", foe)
		case f.House != "":
			f.Motive = "a crown of their own, some said; they never reached for it"
		default:
			f.Motive = pick(r, []string{"land for the veterans", "a name that would outlast the war", "the favour of the court", "an end to the raids on the border"})
		}
		for _, m := range c.moments {
			f.Deeds = append(f.Deeds, upper(ago(m.YearsAgo))+": "+lowerStart(m.Text))
		}
		if lives(c.polity) {
			f.Legacy = fmt.Sprintf("The border %s has today was drawn in these campaigns.", l.countryName(f.Country))
		} else {
			f.Legacy = fmt.Sprintf("%s is gone, and the victories with it; the drill book written then is still copied.", l.name(c.polity))
		}
		all = append(all, f)
	}

	// The explorers: one to each colony planted over the sea.
	var planted []*Moment
	for i := range l.Moments {
		if m := &l.Moments[i]; m.Kind == world.EventColony && len(m.Polities) > 0 {
			planted = append(planted, m)
		}
	}
	if len(planted) > explorersTold {
		sort.SliceStable(planted, func(a, b int) bool { return planted[a].weight > planted[b].weight })
		planted = planted[:explorersTold]
		sort.SliceStable(planted, func(a, b int) bool { return planted[a].YearsAgo > planted[b].YearsAgo })
	}
	for _, m := range planted {
		p := m.Polities[0]
		r := l.rand("explorer", m.ID)
		f := Figure{Kind: FigureExplorer, Polity: p, weight: 1.5, Lon: m.Lon, Lat: m.Lat}
		f.Country, f.Culture = of(p)
		female := r.Float64() < 0.15
		f.Name = l.namer.Person(f.Culture, r, female)
		f.BornYearsAgo = m.YearsAgo + 22 + r.IntN(20)
		f.DiedYearsAgo = max(1, m.YearsAgo-r.IntN(30))
		f.Nature = two(r, seaNatures)
		lord, rg := named(p, m)
		if rg != nil {
			lord.Relation = "sailed for"
			if rg.House != "" && r.Float64() < 0.25 {
				lord.Relation = map[bool]string{true: "younger daughter of the house of", false: "younger son of the house of"}[female]
				f.House = rg.House
			}
			f.Family = append(f.Family, lord)
		}
		f.Motive = pick(r, []string{"a younger child's portion: nothing at home and everything abroad", "to find where the driftwood came from", "to be out of reach of creditors", "to see the edge of the map and draw the next sheet", "land enough that no one need be a tenant"})
		f.Deeds = append(f.Deeds, upper(ago(m.YearsAgo))+": "+lowerStart(m.Text))
		// The town nearest the landing is what came of it.
		best, near := -1, 600.0
		for k, pv := range h.Provinces {
			if d := kmBetween(pv.Lon, pv.Lat, m.Lon, m.Lat); d < near && pv.Name != "" {
				best, near = k, d
			}
		}
		switch {
		case best >= 0 && best < len(l.Settlements) && l.Settlements[best].People > 0:
			s := l.Settlements[best]
			f.Legacy = fmt.Sprintf("The landing became %s, today a %s of %s people.", s.Name, s.Size, people(s.People))
			if s.Country != 0 && s.Country != f.Country {
				f.Legacy += fmt.Sprintf(" It belongs to %s now.", l.countryName(s.Country))
			}
		default:
			f.Legacy = "The colony did not last; the charts did."
		}
		all = append(all, f)
	}

	// The makers of the arts.
	if l.Tech != nil {
		advances := append([]Advance(nil), l.Tech.Advances...)
		sort.SliceStable(advances, func(a, b int) bool { return advances[a].Holders > advances[b].Holders })
		if len(advances) > inventorsTold {
			advances = advances[:inventorsTold]
		}
		sort.SliceStable(advances, func(a, b int) bool { return advances[a].YearsAgo > advances[b].YearsAgo })
		for _, a := range advances {
			if a.By == "" {
				continue
			}
			r := l.rand("inventor", a.Polity*100000+a.YearsAgo+fieldIndex(a.Field))
			f := Figure{Kind: FigureInventor, Name: a.By, Polity: a.Polity, weight: 1 + float64(a.Holders)/8, Lon: a.Lon, Lat: a.Lat}
			f.Country, f.Culture = of(a.Polity)
			f.BornYearsAgo = a.YearsAgo + 25 + r.IntN(25)
			f.DiedYearsAgo = max(1, a.YearsAgo-r.IntN(30))
			f.Nature = two(r, makerNatures)
			if lord, rg := rulerAt(a.Polity, l.an.era(a.YearsAgo)); rg != nil {
				lord.Relation = pick(r, []string{"worked under the protection of", "was pensioned by", "was ignored by", "dedicated the work to"})
				f.Family = append(f.Family, lord)
			}
			f.Motive = pick(r, []string{"to see it done", "to do in a day what had taken a week", "to be paid for it, and seldom was", "to prove the masters of the craft wrong", "to understand why it worked"})
			deed := fmt.Sprintf("%s: %s was first done at %s, in %s.", upper(ago(a.YearsAgo)), a.Name, a.Town, a.State)
			if a.Why != "" {
				deed += " What brought it on: " + lowerStart(strings.TrimSuffix(a.Why, ".")) + "."
			}
			f.Deeds = append(f.Deeds, deed)
			switch {
			case a.Holders >= 2:
				f.Legacy = fmt.Sprintf("%s of today's countries have the art.", upper(countWord(a.Holders)))
			case a.Holders == 1:
				f.Legacy = "One country has the art today, and guards it."
			default:
				f.Legacy = "The art was lost with the state that had it."
			}
			all = append(all, f)
		}
	}

	// The founders and reformers of the faiths.
	for i := range l.Religions {
		rel := &l.Religions[i]
		var faith world.Faith
		if fa := l.in.Faiths; fa != nil && i < len(fa.Faiths) {
			faith = fa.Faiths[i]
		}
		for k, hf := range rel.Figures {
			r := l.rand("prophet", rel.Faith*10+k)
			f := Figure{Kind: FigureProphet, Name: hf.Name, Culture: rel.Culture, weight: 2 + math.Log10(faith.People+10)/3, Lon: faith.Lon, Lat: faith.Lat}
			f.BornYearsAgo = hf.YearsAgo + 25 + r.IntN(25)
			f.DiedYearsAgo = max(1, hf.YearsAgo-r.IntN(35))
			f.Nature = two(r, holyNatures)
			if faith.Hearth >= 0 && faith.Hearth < len(h.Provinces) {
				era := l.an.era(hf.YearsAgo)
				f.Country = h.Provinces[faith.Hearth].Country
				if o := l.an.owner(era, faith.Hearth); o != 0 {
					f.Polity = o
					if lord, rg := rulerAt(o, era); rg != nil {
						lord.Relation = pick(r, []string{"preached in the reign of", "was banished by", "was heard by", "was protected by"})
						f.Family = append(f.Family, lord)
					}
				}
			}
			switch hf.Role {
			case "founder":
				f.Motive = pick(r, []string{"to say what had been seen, whatever it cost", "to give the poor a god that was theirs", "to end the selling of blessings"})
			default:
				f.Motive = pick(r, []string{"to bring the faith back to what its founder taught", "to free the faith from the keepers who lived off it", "to make the rites plain enough for anyone"})
			}
			f.Deeds = append(f.Deeds, upper(hf.Role)+" of "+rel.Name+".", strings.Replace(hf.Text, "preached it at", "preached at", 1))
			switch {
			case faith.People > 0 && hf.Role == "founder":
				f.Legacy = fmt.Sprintf("%s followers of %s today.", upper(people(faith.People)), rel.Name)
			case faith.People > 0:
				f.Legacy = fmt.Sprintf("%s is kept today as it was left then, by %s.", rel.Name, people(faith.People))
			default:
				f.Legacy = fmt.Sprintf("No one follows %s today; its books are read by those who came after.", rel.Name)
			}
			all = append(all, f)
		}
	}

	for i := range all {
		all[i].ID = i + 1
		if all[i].Family == nil {
			all[i].Family = []Kin{}
		}
	}
	l.Figures = all
}

// lifespan words a life: "lived some 1,200 to 1,150 years ago".
func lifespan(f *Figure) string {
	if f.DiedYearsAgo == 0 {
		return fmt.Sprintf("born %d years ago, and living", f.BornYearsAgo)
	}
	return fmt.Sprintf("lived %s to %s years ago", commas(f.BornYearsAgo), commas(f.DiedYearsAgo))
}

// figureName is a figure with title and byname: "Queen Ysa III the Great".
func figureName(f *Figure) string {
	name := f.Name
	if f.Title != "" {
		name = f.Title + " " + name
	}
	if f.Epithet != "" {
		name += " " + f.Epithet
	}
	return name
}

// kinLine words a figure's ties: "son of King X; married to Y".
func kinLine(f *Figure) string {
	var parts []string
	for _, k := range f.Family {
		parts = append(parts, k.Relation+" "+k.Name)
	}
	return upper(strings.Join(parts, "; ")) + "."
}

// figureEntry is a figure as an entry of the chapter.
func (l *Lore) figureEntry(f *Figure) Entry {
	e := Entry{Title: figureName(f), Country: f.Country}
	where := l.name(f.Polity)
	if f.Polity == 0 {
		where = l.countryName(f.Country)
	}
	e.Sub = f.Kind
	if where != "" {
		e.Sub += " · " + where
	}
	e.Sub += " · " + lifespan(f)
	e.Facts = append(e.Facts, [2]string{"Nature", upper(strings.Join(f.Nature, " and ")) + "."}, [2]string{"Wanted", upper(f.Motive) + "."})
	if len(f.Family) > 0 {
		e.Facts = append(e.Facts, [2]string{"Ties", kinLine(f)})
	}
	e.Facts = append(e.Facts, [2]string{"What is left", f.Legacy})
	e.Lines = append(e.Lines, strings.Join(f.Deeds, " "))
	if f.Lon != 0 || f.Lat != 0 {
		e.Lon, e.Lat = at(f.Lon, f.Lat)
	}
	return e
}

// figuresChapter is the figures as a chapter, the weightiest first.
func (l *Lore) figuresChapter() Chapter {
	c := Chapter{Key: "figures", Title: "Figures",
		Intro: "The people the past is remembered by: rulers with their kin, the commanders who fought their wars, the explorers who planted their colonies, the makers of the arts and the founders of the faiths. Each has a nature, something they wanted, what they did and what is left of it."}
	order := make([]int, len(l.Figures))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return l.Figures[order[a]].weight > l.Figures[order[b]].weight })
	for _, i := range order {
		c.Entries = append(c.Entries, l.figureEntry(&l.Figures[i]))
	}
	return c
}

// figuresSection is the people a country remembers.
func (l *Lore) figuresSection(country int) Section {
	s := Section{Key: "figures", Title: "Whom it remembers"}
	var own []*Figure
	for i := range l.Figures {
		if f := &l.Figures[i]; f.Country == country {
			own = append(own, f)
		}
	}
	sort.SliceStable(own, func(a, b int) bool { return own[a].weight > own[b].weight })
	seen := map[string]int{}
	for _, f := range own {
		if len(s.Lines) == 4 {
			break
		}
		if seen[f.Kind] >= 2 {
			continue
		}
		seen[f.Kind]++
		line := fmt.Sprintf("%s, %s (%s): %s, who wanted %s. %s", figureName(f), f.Kind, lifespan(f), strings.Join(f.Nature, " and "), f.Motive, f.Legacy)
		s.Lines = append(s.Lines, line)
	}
	return s
}
