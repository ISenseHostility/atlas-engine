package history

import (
	"math"
	"math/rand/v2"
	"strings"

	"planet/internal/world"
)

// Rulers and dynasties. Every state has a ruler for every year it stands:
// a name in its people's language, a number among those of the name, a
// title, a house, and for some an epithet from what happened in the reign.
// The reigns are laid out once the eras are written, and the events are
// then told again with the rulers in them.

// The titles a people gives its rulers, he and she; an empire's are always
// the last pair. A state that chooses its rulers has one of the others.
var (
	crowns  = [][2]string{{"King", "Queen"}, {"Prince", "Princess"}, {"Duke", "Duchess"}, {"High King", "High Queen"}, {"Grand Duke", "Grand Duchess"}, {"Lord", "Lady"}}
	emperor = [2]string{"Emperor", "Empress"}
	elected = []string{"Consul", "Archon", "Speaker", "Steward", "Elder"}
	// What a ruler nothing much happened to may still be remembered as.
	bynames = []string{"the Wise", "the Bold", "the Fair", "the Pious", "the Stern", "the Quiet", "the Just", "the Red", "the Tall", "the Young", "the Merry", "the Grim"}
	unlucky = []string{"the Unready", "the Luckless", "the Unlucky"}
)

const (
	// One state in so many chooses its rulers.
	electedShare = 0.15
	// A ruler in so many is a woman, and a succession in so many brings a
	// new house to the throne; more often after a reign cut short.
	womenShare, newHouse, usurped = 0.22, 0.1, 0.4
	// The names a people gives its rulers, and how many of them a state is fond of.
	maleNames, femaleNames, fondMale, fondFemale = 16, 9, 7, 3
	// A reign this long or this short is remembered for it.
	longReign, shortReign = 40, 1
	// The share of the rulers with nothing to their name who get a byname anyway.
	bynameShare = 0.12
	// The streams the rulers draw from: one per culture for its names, one
	// per polity for its reigns.
	streamNames, streamReigns = 7000, 9000
	streamHouse               = 41
)

// court is one polity's rulers while they are worked out.
type court struct {
	born, died int // years ago; died is 0 for a state of today
	titles     [2]string
	chosen     bool // its rulers are chosen: no house, no numbers
	// What each ruler did, to pick the epithets from.
	conquests, settled []int
	founder, great     []bool
	lost, last         []bool
}

// reigns gives every polity its rulers and tells the events with them.
func (w *writer) reigns(base uint64) {
	h := w.h
	last := len(h.Eras) - 1
	h.Reigns = make([][]world.Reign, len(h.Polities))
	if last < 1 {
		return
	}
	// The names of each culture's rulers.
	pools := map[int][2][]string{}
	pool := func(culture int) [2][]string {
		if p, ok := pools[culture]; ok {
			return p
		}
		r := rand.New(rand.NewPCG(base, streamNames+uint64(culture)))
		var p [2][]string
		seen := map[string]bool{}
		for sex, n := range []int{maleNames, femaleNames} {
			for try := 0; len(p[sex]) < n && try < 20*n; try++ {
				if name := w.names.Person(culture, r, sex == 1); !seen[name] {
					seen[name] = true
					p[sex] = append(p[sex], name)
				}
			}
		}
		pools[culture] = p
		return p
	}
	courts := make([]court, len(h.Polities))
	for k := range h.Polities {
		p := &h.Polities[k]
		if p.From < 0 {
			continue
		}
		r := rand.New(rand.NewPCG(base, streamReigns+uint64(p.ID)))
		c := &courts[k]
		step := h.StepYears
		within := func() int { return 5 + r.IntN(max(1, step-10)) }
		if p.From == 0 {
			c.born = h.Eras[0].YearsAgo + 20 + r.IntN(100)
		} else {
			c.born = h.Eras[p.From].YearsAgo + within()
		}
		if p.To < last {
			c.died = h.Eras[p.To+1].YearsAgo + within()
		}
		c.titles = crowns[(p.Culture+int(base%7))%len(crowns)]
		switch {
		case p.Empire:
			c.titles = emperor
		case r.Float64() < electedShare:
			c.chosen = true
			t := elected[(p.Culture+p.ID)%len(elected)]
			c.titles = [2]string{t, t}
		}
		names := pool(p.Culture)
		fond := [2][]string{}
		for sex, n := range []int{fondMale, fondFemale} {
			for _, i := range r.Perm(len(names[sex]))[:min(n, len(names[sex]))] {
				fond[sex] = append(fond[sex], names[sex][i])
			}
		}
		// The first house is named for the town the state rose in.
		house, houses := "", 0
		if !c.chosen {
			house = "House of " + h.Provinces[w.seatOf[p.From][p.ID]].Name
		}
		count := map[string]int{}
		for year := c.born; year > c.died; {
			length := 2 + int(-math.Log(1-r.Float64())*14)
			if c.chosen {
				length = 4 + r.IntN(9)
			}
			length = min(length, 48)
			end := max(year-length, c.died)
			if end-c.died <= 2 {
				end = c.died
			}
			sex := 0
			if r.Float64() < womenShare {
				sex = 1
			}
			from := fond[sex]
			if r.Float64() < 0.4 || len(from) == 0 {
				from = names[sex]
			}
			name := "Nameless"
			if len(from) > 0 {
				name = from[r.IntN(len(from))]
			}
			reign := world.Reign{Title: c.titles[sex], House: house, FromYearsAgo: year, ToYearsAgo: end}
			if c.chosen {
				// A chosen ruler goes by two names.
				other := names[0]
				full := name
				for try := 0; try < 8 && len(other) > 0; try++ {
					if full = name + " " + other[r.IntN(len(other))]; count[full] == 0 {
						break
					}
				}
				count[full]++
				reign.Name = full
				if count[full] > 1 {
					reign.Name += " " + roman(count[full])
				}
			} else {
				count[name]++
				reign.Name = name
				if count[name] > 1 {
					reign.Name += " " + roman(count[name])
				}
			}
			h.Reigns[k] = append(h.Reigns[k], reign)
			// Who comes next may be of another house.
			chance := newHouse
			if year-end <= 3 {
				chance = usurped
			}
			if !c.chosen && end > c.died && r.Float64() < chance {
				houses++
				house = "House of " + w.names.Place(p.Culture, streamHouse, int32(p.ID*64+houses))
			}
			year = end
		}
		// The first of a name is numbered once a second has come.
		if !c.chosen {
			for i := range h.Reigns[k] {
				if n := h.Reigns[k][i].Name; !strings.Contains(n, " ") && count[n] > 1 {
					h.Reigns[k][i].Name = n + " I"
				}
			}
		}
		n := len(h.Reigns[k])
		c.conquests, c.settled = make([]int, n), make([]int, n)
		c.founder, c.great, c.lost, c.last = make([]bool, n), make([]bool, n), make([]bool, n), make([]bool, n)
	}
	w.deeds(courts)
	for k := range h.Polities {
		list := h.Reigns[k]
		if len(list) == 0 {
			continue
		}
		c := &courts[k]
		r := rand.New(rand.NewPCG(base, streamReigns+uint64(k+1)+1<<40))
		for i := range list {
			years := list[i].FromYearsAgo - list[i].ToYearsAgo
			switch {
			case c.great[i] || c.conquests[i] >= 3:
				list[i].Epithet = "the Great"
			case c.conquests[i] > 0:
				list[i].Epithet = "the Conqueror"
			case c.founder[i]:
				list[i].Epithet = "the Founder"
			case c.last[i] && len(list) > 1:
				list[i].Epithet = "the Last"
			case c.lost[i]:
				list[i].Epithet = unlucky[r.IntN(len(unlucky))]
			case c.settled[i] >= 2:
				list[i].Epithet = "the Builder"
			case years >= longReign:
				list[i].Epithet = "the Old"
			case years <= shortReign && list[i].ToYearsAgo > 0:
				list[i].Epithet = "the Brief"
			case r.Float64() < bynameShare:
				list[i].Epithet = bynames[r.IntN(len(bynames))]
			}
		}
		now := list[len(list)-1]
		h.Polities[k].Ruler, h.Polities[k].House, h.Polities[k].Reigns = now.Styled(), now.House, len(list)
	}
}

// roman writes a ruler's number: 4 is IV.
func roman(n int) string {
	var b strings.Builder
	for _, s := range []struct {
		v int
		s string
	}{{100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
		for n >= s.v {
			b.WriteString(s.s)
			n -= s.v
		}
	}
	return b.String()
}

// rulerAt is the index of the ruler of a polity a number of years ago: the
// first for a time before the state, the last for one after it.
func (w *writer) rulerAt(id, yearsAgo int) int {
	list := w.h.Reigns[id-1]
	for i, r := range list {
		if yearsAgo > r.ToYearsAgo || i == len(list)-1 {
			return i
		}
	}
	return -1
}

// RulerAt is who ruled a polity a number of years ago, with the title; ""
// for a polity without rulers.
func RulerAt(h *world.History, id, yearsAgo int) string {
	if id < 1 || id > len(h.Reigns) {
		return ""
	}
	list := h.Reigns[id-1]
	for i, r := range list {
		if yearsAgo > r.ToYearsAgo || i == len(list)-1 {
			return r.Styled()
		}
	}
	return ""
}

// deeds reads the events: who did what goes on the reigns, and the events
// are told again with the rulers named.
func (w *writer) deeds(courts []court) {
	h := w.h
	has := func(id int) bool { return id >= 1 && id <= len(h.Reigns) && len(h.Reigns[id-1]) > 0 }
	first := func(id int) *world.Reign { return &h.Reigns[id-1][0] }
	final := func(id int) (*world.Reign, int) { n := len(h.Reigns[id-1]); return &h.Reigns[id-1][n-1], n - 1 }
	office := func(r *world.Reign) string { return strings.ToLower(r.Title) }
	// under puts the ruler before a sentence that starts with the state.
	under := func(text string, id int, r *world.Reign) string {
		if head := w.Ref(id); strings.HasPrefix(text, head+" ") {
			return "Under " + r.Styled() + ", " + w.ref(id) + text[len(head):]
		}
		return text
	}
	for e := 1; e < len(h.Eras); e++ {
		mid := h.Eras[e].YearsAgo + h.StepYears/2
		for i := range h.Eras[e].Events {
			ev := &h.Eras[e].Events[i]
			if len(ev.Polities) == 0 || !has(ev.Polities[0]) {
				continue
			}
			a := ev.Polities[0]
			body := strings.TrimSuffix(ev.Text, ".")
			switch ev.Kind {
			case world.EventConquest:
				if len(ev.Polities) < 2 || !has(ev.Polities[1]) {
					continue
				}
				b := ev.Polities[1]
				lastB, ib := final(b)
				ia := w.rulerAt(a, courts[b-1].died)
				ra := &h.Reigns[a-1][ia]
				courts[a-1].conquests[ia]++
				courts[b-1].last[ib] = true
				ra.Deeds = append(ra.Deeds, "conquered "+w.ref(b))
				lastB.Deeds = append(lastB.Deeds, "lost the realm to "+w.ref(a))
				if head := w.Ref(a); strings.HasPrefix(body, head+" ") {
					body = ra.Styled() + " of " + w.ref(a) + body[len(head):]
				}
				ev.Text = body + "; " + lastB.Styled() + " was its last " + office(lastB) + "."
			case world.EventSplit:
				f := first(a)
				courts[a-1].founder[0] = true
				f.Deeds = append(f.Deeds, "founded "+w.ref(a))
				if len(ev.Polities) >= 2 && has(ev.Polities[1]) {
					b := ev.Polities[1]
					ib := w.rulerAt(b, courts[a-1].born)
					courts[b-1].lost[ib] = true
					h.Reigns[b-1][ib].Deeds = append(h.Reigns[b-1][ib].Deeds, "lost "+w.ref(a))
				}
				ev.Text = body + " under " + f.Styled() + "."
			case world.EventRise:
				if len(ev.Polities) != 1 {
					continue
				}
				f := first(a)
				courts[a-1].founder[0] = true
				f.Deeds = append(f.Deeds, "founded "+w.ref(a))
				ev.Text = under(ev.Text, a, f)
			case world.EventWar:
				if len(ev.Polities) < 2 {
					continue
				}
				b := ev.Polities[1]
				ia := w.rulerAt(a, mid)
				ra := &h.Reigns[a-1][ia]
				ra.Deeds = append(ra.Deeds, "won land from "+w.ref(b))
				if has(b) {
					ib := w.rulerAt(b, mid)
					h.Reigns[b-1][ib].Deeds = append(h.Reigns[b-1][ib].Deeds, "lost land to "+w.ref(a))
				}
				if head := w.Ref(a); strings.HasPrefix(ev.Text, head+" ") {
					ev.Text = ra.Styled() + " of " + w.ref(a) + ev.Text[len(head):]
				}
			case world.EventColony:
				ia := w.rulerAt(a, mid)
				ra := &h.Reigns[a-1][ia]
				ra.Deeds = append(ra.Deeds, "founded a colony over the sea")
				ev.Text = under(ev.Text, a, ra)
			case world.EventSettle:
				ia := w.rulerAt(a, mid)
				ra := &h.Reigns[a-1][ia]
				courts[a-1].settled[ia]++
				ra.Deeds = append(ra.Deeds, "spread the realm to new land")
				ev.Text = under(ev.Text, a, ra)
			case world.EventUnite:
				f := first(a)
				courts[a-1].great[0] = true
				f.Deeds = append(f.Deeds, "united the realm")
				ev.Text = body + ", and " + f.Styled() + " was its first " + office(f) + "."
			case world.EventCollapse:
				l, il := final(a)
				courts[a-1].last[il] = true
				l.Deeds = append(l.Deeds, "saw the realm fall apart")
				ev.Text = body + " after the death of " + l.Styled() + "."
			}
		}
	}
}
