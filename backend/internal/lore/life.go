package lore

import (
	"fmt"
	"sort"
	"strings"

	"planet/internal/wildlife"
)

// The living world. The bestiary says which kinds live where and what
// people call them; its study says what each is as a living thing, which
// kinds came of one stock, which travel, what has died out and who eats
// whom. Here that is told as two chapters, the kinds one by one and the
// world they make together, and each country is told what lives in it.

// kindsTold is the most kinds the chapter tells of.
const kindsTold = 160

// kindName is a kind by the name its people give it, with what it is.
func kindName(sp *wildlife.Species) string {
	if sp.Name == "" || strings.EqualFold(sp.Name, sp.Common) {
		return "the " + sp.Common
	}
	return fmt.Sprintf("the %s (%s)", sp.Name, sp.Common)
}

// ties words what a kind eats, what eats it, what it contends with and
// what it lives with.
func (l *Lore) ties(sp *wildlife.Species) []string {
	n := l.Nature
	var eats, eaten, rivals, partners, follows []string
	for _, lk := range n.LinksOf(sp.ID) {
		other := lk.A
		if other == sp.ID {
			other = lk.B
		}
		o := n.Species(other)
		if o == nil {
			continue
		}
		switch {
		case (lk.Kind == wildlife.LinkPredation || lk.Kind == wildlife.LinkGrazing) && lk.A == sp.ID:
			eats = append(eats, "the "+o.Common)
		case lk.Kind == wildlife.LinkPredation || lk.Kind == wildlife.LinkGrazing:
			eaten = append(eaten, "the "+o.Common)
		case lk.Kind == wildlife.LinkCompetition:
			rivals = append(rivals, "the "+o.Common)
		case lk.Kind == wildlife.LinkSymbiosis && lk.A == sp.ID:
			partners = append(partners, fmt.Sprintf("With the %s: %s.", o.Common, lk.How))
		case lk.Kind == wildlife.LinkSymbiosis:
			partners = append(partners, fmt.Sprintf("With the %s, of which it can be said: %s.", o.Common, lk.How))
		case lk.Kind == wildlife.LinkScavenging && lk.A == sp.ID:
			follows = append(follows, fmt.Sprintf("It follows the %s and eats what it leaves.", o.Common))
		case lk.Kind == wildlife.LinkScavenging:
			follows = append(follows, fmt.Sprintf("The %s follows it and eats what it leaves.", o.Common))
		case lk.Kind == wildlife.LinkParasitism && lk.A == sp.ID:
			follows = append(follows, fmt.Sprintf("It lives on the blood of the %s.", o.Common))
		case lk.Kind == wildlife.LinkParasitism:
			follows = append(follows, fmt.Sprintf("The %s lives on its blood.", o.Common))
		}
	}
	few := func(of []string) string { return listOf(of[:min(4, len(of))]) }
	var out []string
	if len(eats) > 0 {
		out = append(out, "It eats "+few(eats)+".")
	}
	if len(eaten) > 0 {
		out = append(out, "It is eaten by "+few(eaten)+".")
	} else if contains(n.Apex, sp.ID) {
		out = append(out, "Nothing hunts it.")
	}
	if len(rivals) > 0 {
		out = append(out, "It contends for its food with "+few(rivals)+".")
	}
	out = append(out, partners...)
	out = append(out, follows...)
	return out
}

// kindEntry is a kind as an entry.
func (l *Lore) kindEntry(sp *wildlife.Species) Entry {
	n := l.Nature
	bio := n.BioOf(sp.ID)
	e := Entry{Title: upper(sp.Common)}
	if sp.Name != "" && !strings.EqualFold(sp.Name, sp.Common) {
		e.Title = fmt.Sprintf("%s (%s)", upper(sp.Name), sp.Common)
	}
	where := "the wild"
	if len(sp.Realms) > 0 {
		where = l.in.Bestiary.RealmName(sp.Realms[0])
		if len(sp.Realms) > 1 {
			where += fmt.Sprintf(" and %s", countOf(len(sp.Realms)-1, "other realm", "other realms"))
		}
	}
	what := bio.Guild
	if sp.Strange {
		what += " · found nowhere else"
	}
	e.Sub = fmt.Sprintf("%s · %s · %s", sp.Kind, what, where)
	e.Facts = append(e.Facts, [2]string{"Body", bio.Body + " " + bio.Colour}, [2]string{"Lives", bio.Diet + " " + bio.Behaviour},
		[2]string{"Breeds", fmt.Sprintf("%s It lives some %s.", bio.Breeding, lifeWords(bio.LifespanYears))}, [2]string{"Senses", bio.Senses})
	if len(bio.Adaptations) > 0 {
		e.Facts = append(e.Facts, [2]string{"Fitted to its country", strings.Join(bio.Adaptations, " ")})
	}
	if sp.Use != "" {
		e.Facts = append(e.Facts, [2]string{"To people", upper(sp.Use) + "."})
	}
	if t := l.ties(sp); len(t) > 0 {
		e.Lines = append(e.Lines, strings.Join(t, " "))
	}
	if c := n.CladeOf(sp.ID); c != nil {
		e.Lines = append(e.Lines, c.Text)
	}
	var races []string
	for _, s := range n.Subspecies {
		if s.Species == sp.ID {
			races = append(races, fmt.Sprintf("The %s: %s.", s.Name, s.Differs))
		}
	}
	if len(races) > 0 {
		e.Lines = append(e.Lines, "Its races. "+strings.Join(races[:min(4, len(races))], " "))
	}
	for _, m := range n.Migrations {
		if m.Species == sp.ID {
			e.Lines = append(e.Lines, m.Text)
		}
	}
	for _, x := range n.Extinctions {
		if x.Species == sp.ID {
			e.Lines = append(e.Lines, x.Text)
		}
	}
	if len(sp.Countries) > 0 {
		e.Country = sp.Countries[0]
	}
	return e
}

// lifeWords writes a lifespan: "twelve years", "a season".
func lifeWords(years float64) string {
	switch {
	case years < 0.6:
		return "a season"
	case years < 1.5:
		return "a year"
	case years < 12.5:
		return countWord(int(years+0.5)) + " years"
	}
	return fmt.Sprintf("%d years", int(years+0.5))
}

// kindsChapter is the kinds one by one: those found nowhere else first,
// then the rest by how much ground they hold.
func (l *Lore) kindsChapter() Chapter {
	c := Chapter{Key: "species", Title: "Living things",
		Intro: "The beasts and plants as living things: how each is built and coloured, what it eats and what eats it, how it lives and breeds, how long it lasts, what its country has made of it, the stock it came of, its regional races and its journeys."}
	b, n := l.in.Bestiary, l.Nature
	if b == nil || n == nil {
		return c
	}
	var order []int
	for i := range b.Species {
		if !b.Species[i].Monster {
			order = append(order, i)
		}
	}
	weight := func(sp *wildlife.Species) float64 {
		w := sp.AreaKm2 * (1 + float64(len(n.LinksOf(sp.ID))))
		if sp.Strange {
			w *= 1e6
		}
		if sp.Plant {
			w /= 4
		}
		return w
	}
	sort.SliceStable(order, func(x, y int) bool { return weight(&b.Species[order[x]]) > weight(&b.Species[order[y]]) })
	for k, i := range order {
		if k == kindsTold {
			break
		}
		c.Entries = append(c.Entries, l.kindEntry(&b.Species[i]))
	}
	return c
}

// ecologyChapter is the living world as a whole: what has died out, the
// lines of descent, the journeys, and the food web of every realm.
func (l *Lore) ecologyChapter() Chapter {
	c := Chapter{Key: "ecology", Title: "Descent and food webs",
		Intro: "How the living things hang together: the great dyings and the giants each land has lost, the lines of descent that join the kinds of one form across the realms, the journeys made with the seasons, and who eats whom in every realm."}
	b, n := l.in.Bestiary, l.Nature
	if b == nil || n == nil {
		return c
	}
	// What has died out.
	var deep, lost, hunted []string
	for _, x := range n.Extinctions {
		switch {
		case x.Species != 0:
			hunted = append(hunted, x.Text)
		case x.Realm == 0:
			deep = append(deep, x.Text)
		default:
			lost = append(lost, x.Text)
		}
	}
	if len(deep) > 0 {
		c.Entries = append(c.Entries, Entry{Title: "The great dyings", Sub: "what the rocks say", Lines: deep})
	}
	if len(lost) > 0 {
		c.Entries = append(c.Entries, Entry{Title: "The lost giants", Sub: fmt.Sprintf("%s that died out", countOf(len(lost), "great beast", "great beasts")), Lines: lost})
	}
	if len(hunted) > 0 {
		c.Entries = append(c.Entries, Entry{Title: "Hunted out", Sub: fmt.Sprintf("%s gone from countries they lived in", countOf(len(hunted), "kind", "kinds")), Lines: hunted[:min(30, len(hunted))]})
	}
	// The journeys.
	if len(n.Migrations) > 0 {
		e := Entry{Title: "The journeys", Sub: fmt.Sprintf("%s that travel with the seasons", countOf(len(n.Migrations), "kind", "kinds"))}
		for k, m := range n.Migrations {
			if k == 30 {
				break
			}
			e.Lines = append(e.Lines, m.Text)
		}
		c.Entries = append(c.Entries, e)
	}
	// The food web of each realm.
	for i := range b.Realms {
		rl := &b.Realms[i]
		in := map[int]bool{}
		var top []string
		for k := range b.Species {
			sp := &b.Species[k]
			for _, id := range sp.Realms {
				if id == rl.ID {
					in[sp.ID] = true
					if contains(n.Apex, sp.ID) && len(top) < 5 {
						top = append(top, "the "+sp.Common)
					}
				}
			}
		}
		// Chains: a plant, what grazes it, what hunts that.
		var chains []string
		seen := map[int]bool{}
		for _, lk := range n.Links {
			if lk.Kind != wildlife.LinkGrazing || !in[lk.A] || !in[lk.B] || seen[lk.A] || len(chains) >= 5 {
				continue
			}
			for _, up := range n.LinksOf(lk.A) {
				if up.Kind == wildlife.LinkPredation && up.B == lk.A && in[up.A] {
					seen[lk.A] = true
					chain := fmt.Sprintf("the %s feeds the %s, which feeds the %s", n.Species(lk.B).Common, n.Species(lk.A).Common, n.Species(up.A).Common)
					for _, over := range n.LinksOf(up.A) {
						if over.Kind == wildlife.LinkPredation && over.B == up.A && in[over.A] {
							chain += fmt.Sprintf(", which feeds the %s", n.Species(over.A).Common)
							break
						}
					}
					chains = append(chains, upper(chain)+".")
					break
				}
			}
		}
		if len(chains) == 0 && len(top) == 0 {
			continue
		}
		e := Entry{Title: "The web of " + rl.Name, Sub: fmt.Sprintf("%s · %s", map[bool]string{true: "a sea realm", false: "a land realm"}[rl.Sea], countOf(len(in), "kind", "kinds"))}
		if len(top) > 0 {
			e.Facts = append(e.Facts, [2]string{"At the top", upper(listOf(top)) + "."})
		}
		e.Lines = chains
		var contend []string
		for _, lk := range n.Links {
			if lk.Kind == wildlife.LinkCompetition && in[lk.A] && in[lk.B] && len(contend) < 3 {
				contend = append(contend, fmt.Sprintf("the %s and the %s", n.Species(lk.A).Common, n.Species(lk.B).Common))
			}
		}
		if len(contend) > 0 {
			e.Lines = append(e.Lines, "Contending for the same food: "+strings.Join(contend, "; ")+".")
		}
		if len(rl.Countries) > 0 {
			e.Country = rl.Countries[0]
		}
		e.Lon, e.Lat = at(rl.Lon, rl.Lat)
		c.Entries = append(c.Entries, e)
	}
	// The lines of descent, the widest spread first.
	clades := append([]wildlife.Clade(nil), n.Clades...)
	sort.SliceStable(clades, func(x, y int) bool {
		if len(clades[x].Realms) != len(clades[y].Realms) {
			return len(clades[x].Realms) > len(clades[y].Realms)
		}
		return len(clades[x].Members) > len(clades[y].Members)
	})
	for k, cl := range clades {
		if k == 40 || len(cl.Members) < 2 {
			break
		}
		var names []string
		for _, id := range cl.Members {
			if sp := n.Species(id); sp != nil {
				names = append(names, "the "+sp.Common)
			}
		}
		c.Entries = append(c.Entries, Entry{Title: "The line of the " + cl.Form, Sub: fmt.Sprintf("%s · one stock %s million years ago", countOf(len(cl.Members), "kind", "kinds"), trimFloat(cl.AgeMyr)),
			Facts: [][2]string{{"Its kinds", upper(listOf(names[:min(8, len(names))])) + "."}}, Lines: []string{cl.Text}})
	}
	return c
}

// trimFloat writes a number without a needless ".0".
func trimFloat(v float64) string {
	if v == float64(int(v)) {
		return fmt.Sprintf("%d", int(v))
	}
	return fmt.Sprintf("%.1f", v)
}

// lifeSection is what lives in a country.
func (l *Lore) lifeSection(country int) Section {
	s := Section{Key: "species", Title: "What lives there"}
	b, n := l.in.Bestiary, l.Nature
	if b == nil || n == nil {
		return s
	}
	var own []*wildlife.Species
	for _, sp := range b.Of(country) {
		if !sp.Monster && !sp.Plant {
			own = append(own, sp)
		}
	}
	sort.SliceStable(own, func(x, y int) bool {
		wx, wy := len(n.LinksOf(own[x].ID)), len(n.LinksOf(own[y].ID))
		if own[x].Strange != own[y].Strange {
			return own[x].Strange
		}
		return wx > wy
	})
	for k, sp := range own {
		if k == 3 {
			break
		}
		bio := n.BioOf(sp.ID)
		line := fmt.Sprintf("%s. %s %s", upper(kindName(sp)), bio.Body, bio.Diet)
		if t := l.ties(sp); len(t) > 0 {
			line += " " + t[0]
		}
		s.Lines = append(s.Lines, line)
	}
	for _, m := range n.Migrations {
		if sp := n.Species(m.Species); sp != nil && contains(sp.Countries, country) {
			s.Lines = append(s.Lines, m.Text)
			break
		}
	}
	for _, x := range n.Extinctions {
		if sp := n.Species(x.Species); x.Species != 0 && sp != nil && contains(sp.GoneFrom, country) {
			s.Lines = append(s.Lines, x.Text)
			break
		}
	}
	return s
}
