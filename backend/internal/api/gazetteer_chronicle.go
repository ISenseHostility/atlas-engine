package api

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/export"
	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// trimNum writes a number without a trailing ".0".
func trimNum(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", v), "0"), ".")
}

// calendarSection is the chapter on the moons, the tides and the months.
func calendarSection(co *world.Countries, na *world.Nature, ch *world.Chronicle) export.GazSection {
	c := na.Calendar
	s := export.GazSection{Title: "Calendar"}
	if c.DayHours <= 0 {
		return s
	}
	intro := fmt.Sprintf("A day lasts %s hours and a year %s days.", trimNum(c.DayHours), trimNum(c.YearDays))
	switch len(c.Moons) {
	case 0:
		intro += " There is no moon, and the year is counted in twelve parts."
	case 1:
		intro += fmt.Sprintf(" One moon goes round in %s days.", trimNum(c.Moons[0].Days))
	default:
		var rounds []string
		for _, m := range c.Moons {
			rounds = append(rounds, trimNum(m.Days))
		}
		intro += fmt.Sprintf(" %d moons go round, in %s days; the months are counted by the first.", len(c.Moons), list(rounds))
	}
	intro += fmt.Sprintf(" A year has %d months of %s days", c.Months, trimNum(c.MonthDays))
	if c.OddDays >= 0.5 {
		intro += fmt.Sprintf(" and %.0f days over", c.OddDays)
	}
	intro += fmt.Sprintf(". The tides run %s times as high as Earth's: %s m on an average shore, %s m at most.",
		trimNum(c.Tide/1.46), trimNum(na.Stats.TideMeanM), trimNum(na.Stats.TideMaxM))
	s.Intro = intro
	if ch == nil {
		s.Lines = append(s.Lines, "The year: "+intro)
		return s
	}
	// The months as the largest peoples name them.
	months := append([]world.CultureMonths(nil), ch.Months...)
	speakers := func(m world.CultureMonths) float64 {
		if m.Culture >= 1 && m.Culture <= len(co.Cultures) {
			return co.Cultures[m.Culture-1].Speakers
		}
		return 0
	}
	sort.SliceStable(months, func(a, b int) bool { return speakers(months[a]) > speakers(months[b]) })
	for _, m := range months[:min(len(months), 6)] {
		if len(m.Names) == 0 {
			continue
		}
		who := "The months"
		if m.Culture >= 1 && m.Culture <= len(co.Cultures) {
			who = "In " + co.Cultures[m.Culture-1].Name
		}
		var names []string
		for _, n := range m.Names {
			names = append(names, fmt.Sprintf("%s (%s)", n.Name, n.Meaning))
		}
		line := who + ": " + strings.Join(names, ", ")
		if c.Months > len(m.Names) {
			line += fmt.Sprintf(", and %d more that are only numbered", c.Months-len(m.Names))
		}
		s.Lines = append(s.Lines, line)
	}
	if len(ch.Tides) > 0 {
		var ports []string
		for _, t := range ch.Tides[:min(len(ch.Tides), 6)] {
			ports = append(ports, fmt.Sprintf("%s (%s m)", t.Name, trimNum(t.RangeM)))
		}
		s.Lines = append(s.Lines, "Highest tides in harbour: "+strings.Join(ports, ", "))
	}
	return s
}

// list is "A", "A and B" or "A, B and C".
func list(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// chronicleSections are the chapters the chronicle adds: the disasters, the
// holy places, the ruins and the towns with the most behind them.
func chronicleSections(ch *world.Chronicle, fa *world.Faiths, names []string) []export.GazSection {
	var out []export.GazSection
	if len(ch.Disasters) > 0 {
		s := export.GazSection{Title: "Disasters", Intro: "The calamities the chronicle remembers, the oldest first."}
		for _, d := range ch.Disasters {
			s.Lines = append(s.Lines, fmt.Sprintf("%s years ago: %s", export.Whole(float64(d.YearsAgo)), d.Text))
		}
		out = append(out, s)
	}
	if len(ch.Holy) > 0 {
		s := export.GazSection{Title: "Holy places", Intro: "The towns the faiths began in, the sights they hold sacred, and the ways their pilgrims take."}
		for _, p := range ch.Holy {
			s.Lines = append(s.Lines, p.Name+": "+p.Note)
		}
		for _, r := range ch.Routes {
			name := ""
			if fa != nil && r.Faith >= 1 && r.Faith <= len(fa.Faiths) {
				name = " of " + fa.Faiths[r.Faith-1].Name
			}
			line := fmt.Sprintf("Pilgrims%s: from %s to %s, %s km", name, r.From, r.To, export.Whole(r.Km))
			if r.SeaKm >= 1 {
				line += fmt.Sprintf(", %s of them by sea", export.Whole(r.SeaKm))
			}
			s.Lines = append(s.Lines, line)
		}
		out = append(out, s)
	}
	if len(ch.Ruins) > 0 {
		s := export.GazSection{Title: "Ruins", Intro: "Places people once lived and left."}
		for _, r := range ch.Ruins {
			s.Lines = append(s.Lines, r.Name+": "+r.Note)
		}
		out = append(out, s)
	}
	if d := ch.Diplomacy; len(d.Blocs)+len(d.Disputes) > 0 {
		s := export.GazSection{Title: "Diplomacy", Intro: "The blocs of allies, and the land the countries quarrel over."}
		for _, b := range d.Blocs {
			members := make([]string, 0, len(b.Members))
			for _, m := range b.Members {
				if m >= 1 && m <= len(names) {
					members = append(members, names[m-1])
				}
			}
			s.Lines = append(s.Lines, fmt.Sprintf("The %s: %s", b.Name, list(members)))
		}
		for _, q := range d.Disputes {
			what := q.Name
			if q.Deposit != "" {
				what = q.Deposit
			}
			if q.Holder >= 1 && q.Holder <= len(names) && q.Claimant >= 1 && q.Claimant <= len(names) {
				s.Lines = append(s.Lines, fmt.Sprintf("%s: held by %s and claimed by %s. %s", what, names[q.Holder-1], names[q.Claimant-1], q.Reason))
			}
		}
		out = append(out, s)
	}
	if tg := ch.Tongues; len(tg.Dialects)+len(tg.Minorities) > 0 {
		s := export.GazSection{Title: "Dialects and minorities", Intro: "How each language is spoken from country to country, and where a people lives under another's rule."}
		for _, d := range tg.Dialects {
			if !d.Standard {
				s.Lines = append(s.Lines, d.Name+": "+d.Note)
			}
		}
		for _, m := range tg.Minorities {
			s.Lines = append(s.Lines, m.Name+": "+m.Note)
		}
		if len(s.Lines) > 0 {
			out = append(out, s)
		}
	}
	towns := make([]int, 0, len(ch.Towns))
	for k, t := range ch.Towns {
		if t.Storied >= 3 && t.Text != "" {
			towns = append(towns, k)
		}
	}
	sort.SliceStable(towns, func(a, b int) bool { return ch.Towns[towns[a]].Storied > ch.Towns[towns[b]].Storied })
	if len(towns) > 0 {
		s := export.GazSection{Title: "Towns with a past", Intro: "The towns the most has happened to."}
		for _, k := range towns[:min(len(towns), 12)] {
			t := ch.Towns[k]
			s.Lines = append(s.Lines, t.Name+": "+strings.TrimPrefix(t.Text, t.Name+" "))
		}
		out = append(out, s)
	}
	return out
}

// housesSection is the chapter of the ruling houses: for every country of
// today the houses that have ruled it, in order, with how many rulers each
// gave and when, and who rules now.
func housesSection(hi *world.History, co *world.Countries) export.GazSection {
	s := export.GazSection{Title: "Ruling houses", Intro: "Who has ruled each country, house by house, and who rules it today."}
	for i, c := range co.Table {
		if i >= len(hi.Reigns) || len(hi.Reigns[i]) == 0 {
			continue
		}
		list := hi.Reigns[i]
		var parts []string
		for a := 0; a < len(list); {
			b := a
			for b+1 < len(list) && list[b+1].House == list[a].House {
				b++
			}
			house := list[a].House
			if house == "" {
				house = "chosen rulers"
			}
			n := "1 ruler"
			if b > a {
				n = fmt.Sprintf("%d rulers", b-a+1)
			}
			when := fmt.Sprintf("%s to %s years ago", export.Whole(float64(list[a].FromYearsAgo)), export.Whole(float64(list[b].ToYearsAgo)))
			if list[b].ToYearsAgo == 0 {
				when = fmt.Sprintf("since %s years ago", export.Whole(float64(list[a].FromYearsAgo)))
			}
			parts = append(parts, fmt.Sprintf("%s (%s, %s)", house, n, when))
			a = b + 1
		}
		// A long line of houses is cut to its first and its last few.
		if len(parts) > 8 {
			parts = append(append(parts[:3:3], fmt.Sprintf("%d more", len(parts)-6)), parts[len(parts)-3:]...)
		}
		now := list[len(list)-1]
		line := fmt.Sprintf("%s: %s. %s rules today", c.Name, strings.Join(parts, "; "), now.Styled())
		if now.Epithet != "" {
			line += ", called " + now.Epithet
		}
		s.Lines = append(s.Lines, line+".")
	}
	return s
}

// notesSection is the chapter of the pins stuck on the planet by hand: each
// with where it is, and the country it lies in.
func notesSection(notes []pipeline.Note, co *world.Countries) export.GazSection {
	s := export.GazSection{Title: "Notes", Intro: "The pins put on this world by hand."}
	g := grid.Get(co.Level)
	for _, n := range notes {
		where := fmt.Sprintf("%.1f° %s, %.1f° %s", math.Abs(n.Lat), map[bool]string{true: "S", false: "N"}[n.Lat < 0], math.Abs(n.Lon), map[bool]string{true: "W", false: "E"}[n.Lon < 0])
		cell := g.Nearest(geo.FromLonLat(n.Lon*math.Pi/180, n.Lat*math.Pi/180))
		if id := int(co.Country[cell]); id >= 1 && id <= len(co.Table) {
			where += ", in " + co.Table[id-1].Name
		}
		line := n.Title + ": " + where
		if n.Text != "" {
			line += ". " + strings.ReplaceAll(n.Text, "\n", " ")
		}
		s.Lines = append(s.Lines, line)
	}
	return s
}
