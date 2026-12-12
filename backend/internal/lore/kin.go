package lore

import (
	"fmt"
	"sort"
	"strings"

	"planet/internal/folk"
)

// The races of the world's peoples. What a race is, the folk package says:
// its body, its span of life and, for a race made for this world, the
// country it arose in and what that asked of it. Here each is put where it
// lives and given its past: which peoples are of it and on what ground, how
// much of that ground is of the kind that made it, who carried the blood
// where when the peoples branched, which countries it is the greater part
// of and where it lives under others, who ruled it, and the greatest state
// of its making.

// Kindred is one race as the world has it.
type Kindred struct {
	Race folk.Race `json:"race"`
	// Cultures are the peoples of the race, the most numerous first, and
	// People how many live on their land.
	Cultures []int   `json:"cultures"`
	People   float64 `json:"people"`
	// AtHome is how much of their land is country of the kind the race is
	// at home in, 0 to 100.
	AtHome int `json:"atHome"`
	// Rules are the countries most of whose people are of the race, and
	// Under those where it is a tenth or more under another.
	Rules []int `json:"rules"`
	Under []int `json:"under"`
	// Past is where it lives and how it came to.
	Past []string `json:"past"`
}

// tellKindreds puts every race of the world's peoples in its place. A
// world of humans alone has none to tell of.
func (l *Lore) tellKindreds() {
	co := l.in.Countries
	among := folk.Among(l.in.Peoples)
	if len(among) < 2 {
		return
	}
	raceOf := map[int]string{}
	for _, f := range l.in.Peoples {
		raceOf[f.Culture] = f.Race
	}
	plural := func(key string) string {
		if rc, ok := folk.RaceOf(key); ok {
			return rc.Plural
		}
		return key
	}
	mix := folk.Mix(co, l.in.Peoples)
	foreign := l.foreignRule()
	h := l.in.History

	for _, rc := range among {
		k := Kindred{Race: rc}
		for _, cu := range co.Cultures {
			if raceOf[cu.ID] == rc.Key {
				k.Cultures = append(k.Cultures, cu.ID)
				k.People += cu.Speakers
			}
		}
		sort.SliceStable(k.Cultures, func(a, b int) bool {
			return co.Cultures[k.Cultures[a]-1].Speakers > co.Cultures[k.Cultures[b]-1].Speakers
		})

		// Where they live, and how well it suits them.
		var where []string
		home, land := 0.0, 0.0
		for _, id := range k.Cultures {
			cu := co.Cultures[id-1]
			ground := "open country"
			if c := l.customsOf(id); c != nil && c.Land != "" {
				ground = c.Land
			}
			where = append(where, fmt.Sprintf("the %s (%s) in %s", cu.Name, people(cu.Speakers), ground))
			if likes := rc.Country(); len(likes) > 0 {
				home += l.cultureLand(id).share(likes...) * cu.AreaKm2
				land += cu.AreaKm2
			}
		}
		if len(where) > 0 {
			count := "One people is"
			if len(where) > 1 {
				count = upper(countWord(len(where))) + " peoples are"
			}
			k.Past = append(k.Past, fmt.Sprintf("%s of the %s: %s.", count, rc.Plural, listOf(where)))
		}
		if land > 0 && rc.Key != folk.Human {
			k.AtHome = int(100*home/land + 0.5)
			kind := "the kind they are at home in"
			if rc.Made {
				kind = "the kind that made them"
			}
			switch {
			case k.AtHome >= 60:
				k.Past = append(k.Past, fmt.Sprintf("They have kept to their own ground: %s of their land is country of %s.", tenthOf(k.AtHome), kind))
			case k.AtHome >= 25:
				k.Past = append(k.Past, fmt.Sprintf("They have spread beyond their own ground: %s of their land is country of %s, and the rest they have learned to live in.", tenthOf(k.AtHome), kind))
			default:
				k.Past = append(k.Past, fmt.Sprintf("They live far from where their kind belongs: no more than %s of their land is country of %s, and the body remembers what the people have forgotten.", tenthOf(max(k.AtHome, 10)), kind))
			}
		}

		// Who carried the blood where.
		for _, id := range k.Cultures {
			cu := co.Cultures[id-1]
			if cu.Parent < 1 || cu.Parent > len(co.Cultures) || rc.Key == folk.Human {
				continue
			}
			parent := co.Cultures[cu.Parent-1]
			when := "long ago"
			if cu.SplitYearsAgo > 0 {
				when = "some " + commas(cu.SplitYearsAgo) + " years ago"
			}
			if raceOf[parent.ID] == rc.Key {
				k.Past = append(k.Past, fmt.Sprintf("The %s are a branch of the %s, who parted from them %s and went %s, some %s km.", cu.Name, parent.Name, when,
					wayFrom(parent.Lon, parent.Lat, cu.Lon, cu.Lat), commas(int(kmBetween(parent.Lon, parent.Lat, cu.Lon, cu.Lat)/100+0.5)*100)))
			} else {
				k.Past = append(k.Past, fmt.Sprintf("The %s speak a tongue that came of that of the %s, who are %s: they took their speech from their neighbours %s, and kept their own kind.", cu.Name, parent.Name, plural(raceOf[parent.ID]), when))
			}
		}

		// The countries they are the greater part of, and those they live
		// in under others.
		var rules, under []string
		for _, m := range mix {
			for i, s := range m.Races {
				if s.Race != rc.Key || m.Country < 1 || m.Country > len(co.Table) {
					continue
				}
				switch {
				case i == 0:
					k.Rules = append(k.Rules, m.Country)
					rules = append(rules, l.countryName(m.Country))
				case s.Pct >= 10:
					k.Under = append(k.Under, m.Country)
					under = append(under, fmt.Sprintf("%s (%s of its people, among %s)", l.countryName(m.Country), tenthOf(int(s.Pct+0.5)), plural(m.Races[0].Race)))
				}
			}
		}
		switch {
		case len(rules) > 0 && len(under) > 0:
			k.Past = append(k.Past, fmt.Sprintf("They are the greater part of %s, and live under others in %s.", listOf(rules[:min(6, len(rules))]), listOf(under[:min(4, len(under))])))
		case len(rules) > 0:
			k.Past = append(k.Past, fmt.Sprintf("They are the greater part of %s, and nowhere a people under others.", listOf(rules[:min(6, len(rules))])))
		case len(under) > 0:
			k.Past = append(k.Past, fmt.Sprintf("No country is theirs: they live under others in %s.", listOf(under[:min(4, len(under))])))
		}

		// Who ruled them, and the greatest state of their making.
		if rc.Key != folk.Human {
			for _, id := range k.Cultures {
				if r, ok := foreign[id]; ok && raceOf[r.by] != rc.Key {
					k.Past = append(k.Past, fmt.Sprintf("For %s of their past the %s were ruled by states of the %s, who are %s.", tenthOf(r.pct), co.Cultures[id-1].Name, l.cultureName(r.by), plural(raceOf[r.by])))
				}
			}
			best, bestEra, most, states := 0, 0, 0, 0
			for i := range h.Polities {
				p := &h.Polities[i]
				if raceOf[p.Culture] != rc.Key {
					continue
				}
				states++
				for e := p.From; e <= p.To && e < len(h.Eras); e++ {
					if s := l.an.of(e, p.ID); s != nil && s.provinces > most {
						best, bestEra, most = p.ID, e, s.provinces
					}
				}
			}
			if best != 0 {
				p := l.polity(best)
				line := fmt.Sprintf("Of the %s their peoples have raised, the greatest was %s, which held %s %s", countOf(states, "state", "states"), p.Name, countOf(most, "province", "provinces"), ago(l.an.years(bestEra)))
				if p.Country != 0 {
					line += " and stands today"
				} else {
					line += " and is gone"
				}
				k.Past = append(k.Past, line+".")
			} else if len(k.Cultures) > 0 {
				k.Past = append(k.Past, "No state of their own making is remembered.")
			}
		}
		l.Kindreds = append(l.Kindreds, k)
	}
}

// tenthOf writes a share as people say it: "a third", "three parts in four".
func tenthOf(pct int) string {
	switch {
	case pct >= 95:
		return "all"
	case pct >= 85:
		return "nine parts in ten"
	case pct >= 70:
		return "three parts in four"
	case pct >= 58:
		return "two parts in three"
	case pct >= 42:
		return "half"
	case pct >= 29:
		return "a third"
	case pct >= 22:
		return "a quarter"
	case pct >= 15:
		return "a fifth"
	}
	return "a tenth"
}

// wayFrom is the way from one place to another: "north", "south-east".
func wayFrom(lon0, lat0, lon1, lat1 float64) string {
	dlon := lon1 - lon0
	for dlon > 180 {
		dlon -= 360
	}
	for dlon < -180 {
		dlon += 360
	}
	dlat := lat1 - lat0
	ns, ew := "", ""
	if dlat > 0 {
		ns = "north"
	} else {
		ns = "south"
	}
	if dlon > 0 {
		ew = "east"
	} else {
		ew = "west"
	}
	al, ad := dlat, dlon
	if al < 0 {
		al = -al
	}
	if ad < 0 {
		ad = -ad
	}
	switch {
	case al > 2.4*ad:
		return ns
	case ad > 2.4*al:
		return ew
	}
	return ns + "-" + ew
}

// kinChapter is the races of the world's peoples, the humans first.
func (l *Lore) kinChapter() Chapter {
	c := Chapter{Key: "peoples", Title: "Races of the peoples",
		Intro: "What manner of people each race is and where the world has put it: the body and what its country made of it, how it breeds and how long it lives, the peoples that are of it and the ground they hold, who carried the blood where, the countries that are theirs and those they live in under others, and the greatest state of their making."}
	for i := range l.Kindreds {
		k := &l.Kindreds[i]
		rc := k.Race
		e := Entry{Title: rc.Title()}
		origin := "a people of the tales"
		switch {
		case rc.Key == folk.Human:
			origin = "found in every kind of country"
		case rc.Made:
			origin = "arose in " + rc.Cradle
		}
		e.Sub = fmt.Sprintf("%s · %s · %s", countOf(len(k.Cultures), "people", "peoples"), people(k.People), origin)
		e.Facts = append(e.Facts, [2]string{"Body", upper(rc.Stature) + "."})
		life := fmt.Sprintf("A long life among them is %d years.", rc.Years)
		if rc.Breeding != "" {
			life += " " + rc.Breeding
		}
		e.Facts = append(e.Facts, [2]string{"Life", life})
		if rc.Made {
			e.Facts = append(e.Facts, [2]string{"Senses and food", rc.Senses + " " + rc.Diet}, [2]string{"What their country made of them", strings.Join(rc.Adaptations, " ")})
		}
		e.Facts = append(e.Facts, [2]string{"Homes", upper(rc.Homes) + "."}, [2]string{"Known as", upper(rc.Known) + "."})
		e.Lines = k.Past
		if len(k.Rules) > 0 {
			e.Country = k.Rules[0]
		}
		if len(k.Cultures) > 0 {
			cu := l.in.Countries.Cultures[k.Cultures[0]-1]
			e.Lon, e.Lat = at(cu.Lon, cu.Lat)
		}
		c.Entries = append(c.Entries, e)
	}
	return c
}

// kinSection is the races of a country's people, where they are not all
// human.
func (l *Lore) kinSection(country int) Section {
	s := Section{Key: "peoples", Title: "Who its people are"}
	for i := range l.Kindreds {
		k := &l.Kindreds[i]
		rc := k.Race
		if rc.Key == folk.Human {
			continue
		}
		switch {
		case contains(k.Rules, country):
			line := fmt.Sprintf("Most of its people are %s: %s.", rc.Plural, rc.Stature)
			if rc.Made {
				line += fmt.Sprintf(" They arose in %s. %s %s", rc.Cradle, strings.Join(rc.Adaptations, " "), rc.Breeding)
			}
			s.Lines = append(s.Lines, line)
		case contains(k.Under, country):
			s.Lines = append(s.Lines, fmt.Sprintf("A tenth or more of its people are %s, who live in %s.", rc.Plural, rc.Homes))
		}
	}
	return s
}
