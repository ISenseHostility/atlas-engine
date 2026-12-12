package lore

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/world"
)

// The past as cause and effect. The history says what happened in each
// era; here every event is asked what it came of: a war for land lost a
// century before, a province that broke away once the plague had emptied
// its ruler's treasury, a faith preached among the defeated. The answers
// link the events into a web, and the longest lines through it are told
// as sagas.

// Moment is one event of the past with its causes and what it led to.
type Moment struct {
	ID       int    `json:"id"` // its index in Lore.Moments
	Era      int    `json:"era"`
	YearsAgo int    `json:"yearsAgo"`
	Kind     string `json:"kind"` // an event's kind, a disaster's, "faith" or "schism"
	Text     string `json:"text"`
	// Lon and Lat are where it happened, degrees.
	Lon float64 `json:"lon"`
	Lat float64 `json:"lat"`
	// Polities are the states it concerned, the one that acted first.
	Polities []int `json:"polities"`
	// Causes are what it came of, the weightiest first, and Effects the ids
	// of the moments that came of it.
	Causes  []Cause `json:"causes,omitempty"`
	Effects []int   `json:"effects,omitempty"`

	weight float64
}

// Cause is one reason for a moment: an earlier moment, or how things stood.
type Cause struct {
	// Moment is the id of the earlier moment, -1 for a reason that is no
	// event: a ruler's death, a people who spoke another language.
	Moment int `json:"moment"`
	// Why says it, as a sentence.
	Why string `json:"why"`

	weight float64
}

// Saga is a line of moments, each come of the one before, told as a story.
type Saga struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	// Moments are the ids of its moments, the oldest first.
	Moments      []int `json:"moments"`
	FromYearsAgo int   `json:"fromYearsAgo"`
	ToYearsAgo   int   `json:"toYearsAgo"`
	// Text tells it, and Legacy what is left of it today, "" for nothing.
	Text   string `json:"text"`
	Legacy string `json:"legacy,omitempty"`
	// Countries are the countries of today it is part of the past of.
	Countries []int `json:"countries"`

	weight float64
}

const (
	// A cause is looked for this many eras back, and a moment keeps this
	// many causes.
	causeReach = 8
	causesKept = 2
	// A saga is at least this many moments long, and so many are told.
	sagaMin  = 3
	sagasMax = 40
)

// kindWeight is how much a moment of each kind counts in a saga.
var kindWeight = map[string]float64{
	world.EventCollapse: 5, world.EventUnite: 4, world.EventConquest: 4, world.EventSplit: 3, world.EventWar: 2,
	world.EventColony: 2, world.EventRise: 2, world.EventSettle: 1, world.EventLeave: 1, world.EventMine: 1.5,
	"faith": 3, "schism": 3,
}

// isDisaster reports whether a moment is a calamity.
func (m *Moment) isDisaster() bool {
	for _, k := range world.DisasterKinds {
		if m.Kind == k {
			return true
		}
	}
	return false
}

// tellSagas lists the moments, finds their causes and tells the sagas.
func (l *Lore) tellSagas() {
	h := l.in.History
	perEra := make([][]Moment, len(h.Eras))
	add := func(era int, m Moment) {
		if era < 0 || era >= len(perEra) {
			return
		}
		m.Era, m.YearsAgo = era, h.Eras[era].YearsAgo
		perEra[era] = append(perEra[era], m)
	}
	// A calamity comes before what the states made of it, and a faith after.
	for _, d := range h.Disasters {
		m := Moment{Kind: d.Kind, Text: d.Text, Lon: d.Lon, Lat: d.Lat, weight: 2 + 2*d.Severity}
		if d.Polity > 0 {
			m.Polities = []int{d.Polity}
		}
		if m.Text == "" {
			m.Text = fmt.Sprintf("%s was struck by %s.", d.Town, d.Kind)
		}
		add(d.Era, m)
	}
	for e := range h.Eras {
		for _, ev := range h.Eras[e].Events {
			add(e, Moment{Kind: ev.Kind, Text: ev.Text, Lon: ev.Lon, Lat: ev.Lat, Polities: ev.Polities, weight: kindWeight[ev.Kind]})
		}
	}
	if f := l.in.Faiths; f != nil {
		for _, st := range f.Steps {
			for _, ev := range st.Events {
				add(l.an.era(st.YearsAgo), Moment{Kind: ev.Kind, Text: ev.Text, Lon: ev.Lon, Lat: ev.Lat, Polities: ev.Polities, weight: kindWeight[ev.Kind]})
			}
		}
	}
	for _, ms := range perEra {
		for _, m := range ms {
			m.ID = len(l.Moments)
			l.Moments = append(l.Moments, m)
		}
	}

	// What each state was part of, in order.
	by := map[int][]int{}
	for i := range l.Moments {
		for _, p := range l.Moments[i].Polities {
			by[p] = append(by[p], i)
		}
	}
	l.by = by
	for i := range l.Moments {
		m := &l.Moments[i]
		cs := l.causesOf(m, by)
		sort.SliceStable(cs, func(a, b int) bool { return cs[a].weight > cs[b].weight })
		seen := map[int]bool{}
		for _, c := range cs {
			// One reason that is no event is enough, and no event twice.
			if len(m.Causes) == causesKept || seen[c.Moment] {
				continue
			}
			seen[c.Moment] = true
			m.Causes = append(m.Causes, c)
		}
		for _, c := range m.Causes {
			if c.Moment >= 0 {
				l.Moments[c.Moment].Effects = append(l.Moments[c.Moment].Effects, m.ID)
			}
		}
		if len(m.Causes) > 0 {
			l.Stats.Linked++
		}
	}
	l.pickSagas()
}

// causesOf asks what a moment came of.
func (l *Lore) causesOf(m *Moment, by map[int][]int) []Cause {
	var out []Cause
	because := func(of *Moment, weight float64, format string, args ...any) {
		id := -1
		if of != nil {
			id = of.ID
			// What is nearer in time weighs more.
			weight *= 1 - 0.06*float64(m.Era-of.Era)
		}
		out = append(out, Cause{Moment: id, Why: fmt.Sprintf(format, args...), weight: weight})
	}
	// back finds the last moment before this one a state was part of that
	// fits, no more than so many eras back.
	back := func(polity, reach int, fits func(o *Moment) bool) *Moment {
		ids := by[polity]
		for k := sort.SearchInts(ids, m.ID) - 1; k >= 0; k-- {
			o := &l.Moments[ids[k]]
			if m.Era-o.Era > reach {
				break
			}
			if fits(o) {
				return o
			}
		}
		return nil
	}
	is := func(kinds ...string) func(o *Moment) bool {
		return func(o *Moment) bool { return contains(kinds, o.Kind) }
	}
	// took says whether in a moment one state took land from another.
	took := func(o *Moment, taker, from int) bool {
		return (o.Kind == world.EventWar || o.Kind == world.EventConquest) && len(o.Polities) >= 2 && o.Polities[0] == taker && o.Polities[1] == from
	}
	since := func(o *Moment) string { return span(o.YearsAgo - m.YearsAgo) }
	struck := func(polity, reach int) *Moment {
		return back(polity, reach, func(o *Moment) bool { return o.isDisaster() && len(o.Polities) > 0 && o.Polities[0] == polity })
	}
	lostWar := func(polity, reach int) *Moment {
		return back(polity, reach, func(o *Moment) bool {
			return o.Kind == world.EventWar && len(o.Polities) >= 2 && o.Polities[1] == polity
		})
	}
	first := func(i int) int {
		if i < len(m.Polities) {
			return m.Polities[i]
		}
		return 0
	}
	a, b := first(0), first(1)
	an := l.an

	switch m.Kind {
	case world.EventWar, world.EventConquest:
		if a == 0 || b == 0 {
			break
		}
		if o := back(a, causeReach, func(o *Moment) bool { return took(o, b, a) }); o != nil {
			because(o, 3, "%s had taken land from %s %s before, and it was not forgotten.", l.name(b), l.name(a), since(o))
		}
		if o := back(a, causeReach, func(o *Moment) bool {
			return o.Kind == world.EventSplit && len(o.Polities) >= 2 && o.Polities[0] == b && o.Polities[1] == a
		}); o != nil {
			because(o, 3.2, "%s had broken away from %s %s before, and %s had never accepted it.", l.name(b), l.name(a), since(o), l.name(a))
		}
		if o := struck(b, 2); o != nil {
			because(o, 3.5, "The %s had left %s too weak to hold what it had.", o.Kind, l.name(b))
		}
		if o := back(a, 3, func(o *Moment) bool { return took(o, a, b) }); o != nil && o.Era < m.Era {
			because(o, 1.6, "It was the next campaign of a war begun %s before.", since(o))
		}
		if o := back(b, 3, is(world.EventMine)); o != nil && strings.Contains(o.Text, "open") {
			because(o, 1.8, "The mine opened in the land of %s was worth a war.", l.name(b))
		}
		if o := back(a, 2, func(o *Moment) bool {
			return o.Kind == world.DisasterFamine && len(o.Polities) > 0 && o.Polities[0] == a
		}); o != nil {
			because(o, 1.7, "Famine at home drove %s to look for land.", l.name(a))
		}
		if l.faithOf(a, m.Era) != l.faithOf(b, m.Era) {
			if o := back(a, 3, is("schism", "faith")); o != nil {
				because(o, 2, "Since %s had taken up a faith of its own, the two no longer prayed as one.", l.name(a))
			} else if o := back(b, 3, is("schism", "faith")); o != nil {
				because(o, 2, "Since %s had taken up a faith of its own, the two no longer prayed as one.", l.name(b))
			}
		}
		if o := back(b, 2, is(world.EventCollapse, world.EventSplit)); o != nil && len(o.Polities) >= 2 && o.Polities[0] != b && m.Kind == world.EventConquest {
			from := o.Polities[0]
			if o.Kind == world.EventSplit {
				from = o.Polities[1]
			}
			because(o, 1.5, "%s had only just come out of the breaking of %s, and stood alone.", l.name(b), l.name(from))
		}

	case world.EventSplit:
		if a == 0 || b == 0 {
			break
		}
		// The land that broke away: who held it before its ruler did.
		if st := an.of(m.Era, a); st != nil && st.seat >= 0 {
			for e := m.Era - 1; e >= 0 && e >= m.Era-causeReach; e-- {
				was := an.owner(e, st.seat)
				if was == 0 || was == b || was == a {
					continue
				}
				if o := back(b, causeReach, func(o *Moment) bool { return took(o, b, was) }); o != nil {
					because(o, 3.2, "The land had been held by %s until %s took it, and it never settled under the new rule.", l.name(was), l.name(b))
				}
				break
			}
			if pr := l.in.History.Provinces[st.seat]; pr.Culture != 0 && l.polity(b) != nil && pr.Culture != l.polity(b).Culture && l.cultureName(pr.Culture) != "" {
				because(nil, 1.2, "Its people spoke %s, another language than their rulers.", l.cultureName(pr.Culture))
			}
			if fa, fb := l.faithAt(st.seat, m.Era), l.faithOf(b, m.Era); fa != 0 && fb != 0 && fa != fb {
				because(back(b, causeReach, is("schism", "faith")), 2.4, "Its people held to %s, which was not the faith of the court.", l.theFaith(fa))
			}
		}
		if o := struck(b, 2); o != nil {
			because(o, 3.4, "The %s had emptied the treasury of %s, and its far provinces saw their chance.", o.Kind, l.name(b))
		}
		if o := lostWar(b, 2); o != nil {
			because(o, 2.6, "Defeat by %s had cost %s its hold on its provinces.", l.name(o.Polities[0]), l.name(b))
		}
		if o := back(b, 3, is(world.EventConquest, world.EventUnite)); o != nil && o.Polities[0] == b {
			because(o, 2, "%s had grown faster than it could be held together.", l.name(b))
		}
		if r := an.reignEnded(b, m.Era); r != nil {
			because(nil, 2.2, "It came at the death of %s %s, when the succession was in doubt.", r.Title, r.Name)
		}

	case world.EventCollapse:
		if a == 0 {
			break
		}
		if o := struck(a, 2); o != nil {
			because(o, 3.5, "The %s had broken what held %s together.", o.Kind, l.name(a))
		}
		if o := lostWar(a, 3); o != nil {
			because(o, 2.8, "Defeat by %s had shown that %s could be beaten.", l.name(o.Polities[0]), l.name(a))
		}
		if o := back(a, causeReach, func(o *Moment) bool { return o.Kind == world.EventUnite && o.Polities[0] == a }); o != nil {
			because(o, 2, "The empire had been put together only %s before, and its parts remembered being states.", since(o))
		}
		if o := back(a, 3, func(o *Moment) bool { return o.Kind == world.EventConquest && o.Polities[0] == a }); o != nil {
			because(o, 1.8, "%s had taken more than it could rule.", l.name(a))
		}
		if o := back(a, 3, is("schism")); o != nil {
			because(o, 2.2, "Its people no longer held one faith.")
		}
		if r := an.reignEnded(a, m.Era); r != nil {
			because(nil, 2.3, "It came at the death of %s %s, with no heir all would follow.", r.Title, r.Name)
		}

	case world.EventUnite:
		// A common enemy: whoever took land from a member of late.
		for _, member := range m.Polities {
			if o := back(member, 3, func(o *Moment) bool {
				return (o.Kind == world.EventWar || o.Kind == world.EventConquest) && len(o.Polities) >= 2 && o.Polities[1] == member && !contains(m.Polities, o.Polities[0])
			}); o != nil {
				because(o, 3, "%s had been taking land all round, and its neighbours stood together against it.", l.name(o.Polities[0]))
				break
			}
		}
		for _, member := range m.Polities {
			if o := struck(member, 2); o != nil {
				because(o, 2.2, "The %s had left %s in no state to stand alone.", o.Kind, l.name(member))
				break
			}
		}
		if p := l.polity(a); p != nil && p.Culture != 0 && len(m.Polities) > 1 {
			same := true
			for _, member := range m.Polities[1:] {
				if q := l.polity(member); q == nil || q.Culture != p.Culture {
					same = false
				}
			}
			if same && l.cultureName(p.Culture) != "" {
				because(nil, 1.4, "They were one people, and spoke %s.", l.cultureName(p.Culture))
			}
		}

	case world.EventRise:
		if o := l.nearBefore(m, 3, 1500, world.EventLeave, world.EventCollapse); o != nil && len(o.Polities) > 0 {
			if o.Kind == world.EventLeave {
				because(o, 2, "It rose on land %s had given up.", l.name(o.Polities[0]))
			} else {
				because(o, 2, "It rose in the wreck of %s.", l.name(o.Polities[0]))
			}
		}
		if o := l.nearBefore(m, 2, 600, world.EventMine); o != nil && strings.Contains(o.Text, "open") {
			because(o, 1.6, "A new mine had drawn people there.")
		}

	case world.EventSettle, world.EventColony:
		if a == 0 {
			break
		}
		if o := lostWar(a, 2); o != nil {
			because(o, 2, "Beaten by %s at home, %s turned to empty land.", l.name(o.Polities[0]), l.name(a))
		}
		if o := back(a, 3, is(world.EventColony)); o != nil && m.Kind == world.EventColony {
			because(o, 1.5, "Its first colonies had paid, and more ships followed.")
		}
		if now, was := an.of(m.Era-1, a), an.of(m.Era-2, a); now != nil && was != nil && was.people > 0 && now.people > 1.15*was.people {
			because(nil, 1.2, "Its people had outgrown its land.")
		}

	case world.EventLeave:
		if a == 0 {
			break
		}
		if o := struck(a, 2); o != nil {
			because(o, 3, "After the %s too few were left to hold it.", o.Kind)
		}
		if o := lostWar(a, 2); o != nil {
			because(o, 2.2, "After its defeat by %s it could spare no one for the marches.", l.name(o.Polities[0]))
		}

	case "faith":
		if a == 0 {
			break
		}
		if o := struck(a, 3); o != nil {
			because(o, 3, "It was preached to people the %s had left with nothing.", o.Kind)
		}
		if o := lostWar(a, 3); o != nil {
			because(o, 2.4, "It was preached among the defeated, after %s took their land.", l.name(o.Polities[0]))
		}
		if o := back(a, 3, is(world.EventSplit, world.EventCollapse, world.EventRise)); o != nil && o.Polities[0] == a {
			because(o, 1.8, "%s was a young state, and wanted a teaching of its own.", l.name(a))
		}

	case "schism":
		if a == 0 {
			break
		}
		if o := back(a, 4, func(o *Moment) bool { return o.Kind == world.EventSplit && o.Polities[0] == a }); o != nil && len(o.Polities) >= 2 {
			because(o, 3.2, "%s had won its freedom from %s, and wanted a faith of its own as well.", l.name(a), l.name(o.Polities[1]))
		}
		if o := back(a, 3, is(world.EventWar, world.EventConquest)); o != nil && len(o.Polities) >= 2 {
			other := o.Polities[0]
			if other == a {
				other = o.Polities[1]
			}
			because(o, 2.4, "War with %s had set its faithful against their brothers over the border.", l.name(other))
		}
		if o := struck(a, 3); o != nil {
			because(o, 2, "The %s was read as a judgment on the old teaching.", o.Kind)
		}

	case world.DisasterFamine, world.DisasterPlague:
		if a == 0 {
			break
		}
		if o := back(a, 1, is(world.EventWar, world.EventConquest)); o != nil && len(o.Polities) >= 2 {
			other := o.Polities[0]
			if other == a {
				other = o.Polities[1]
			}
			if m.Kind == world.DisasterFamine {
				because(o, 1.6, "The war with %s had emptied the granaries.", l.name(other))
			} else {
				because(o, 1.4, "The armies of the war with %s had carried it from town to town.", l.name(other))
			}
		}
	}
	return out
}

// nearBefore is the last moment of some kinds within so many eras before a
// moment and so many km of it; nil for none.
func (l *Lore) nearBefore(m *Moment, reach int, km float64, kinds ...string) *Moment {
	for i := m.ID - 1; i >= 0; i-- {
		o := &l.Moments[i]
		if m.Era-o.Era > reach {
			break
		}
		if o.Era == m.Era || !contains(kinds, o.Kind) {
			continue
		}
		if kmBetween(m.Lon, m.Lat, o.Lon, o.Lat) <= km {
			return o
		}
	}
	return nil
}

// faithAt is the faith a province held in an era, 0 for none known.
func (l *Lore) faithAt(province, era int) int {
	f := l.in.Faiths
	if f == nil || len(f.Steps) == 0 || province < 0 {
		return 0
	}
	y := l.an.years(era)
	best := -1
	for s := range f.Steps {
		if f.Steps[s].YearsAgo >= y {
			best = s
		}
	}
	if best < 0 || province >= len(f.Steps[best].Faith) {
		return 0
	}
	return int(f.Steps[best].Faith[province])
}

// faithOf is the faith of a state's seat in an era, 0 for none known.
func (l *Lore) faithOf(polity, era int) int {
	for e := era; e >= 0 && e >= era-1; e-- {
		if st := l.an.of(e, polity); st != nil && st.seat >= 0 {
			return l.faithAt(st.seat, era)
		}
	}
	return 0
}

// faithName is a faith's name, "" for none.
func (l *Lore) faithName(id int) string {
	if f := l.in.Faiths; f != nil && id >= 1 && id <= len(f.Faiths) {
		return f.Faiths[id-1].Name
	}
	return ""
}

// theFaith is a faith's name as it stands in a sentence: "the Light of
// Vienel", "the Faith of Binur".
func (l *Lore) theFaith(id int) string {
	name := l.faithName(id)
	switch {
	case strings.HasPrefix(name, "The "):
		return "the " + name[4:]
	case name == "" || strings.HasPrefix(name, "the "):
		return name
	}
	return "the " + name
}

// pickSagas finds the weightiest lines through the web of causes and tells
// each as a story.
func (l *Lore) pickSagas() {
	n := len(l.Moments)
	best := make([]float64, n)
	prev := make([]int, n)
	for i := range l.Moments {
		m := &l.Moments[i]
		best[i], prev[i] = m.weight, -1
		for _, c := range m.Causes {
			if c.Moment >= 0 && best[c.Moment]+m.weight > best[i] {
				best[i], prev[i] = best[c.Moment]+m.weight, c.Moment
			}
		}
	}
	ends := make([]int, n)
	for i := range ends {
		ends[i] = i
	}
	sort.SliceStable(ends, func(a, b int) bool { return best[ends[a]] > best[ends[b]] })
	used := make([]bool, n)
	for _, end := range ends {
		if len(l.Sagas) == sagasMax {
			break
		}
		var line []int
		shared := 0
		for i := end; i >= 0; i = prev[i] {
			line = append(line, i)
			if used[i] {
				shared++
			}
		}
		if len(line) < sagaMin || shared*3 > len(line) {
			continue
		}
		for a, b := 0, len(line)-1; a < b; a, b = a+1, b-1 {
			line[a], line[b] = line[b], line[a]
		}
		for _, i := range line {
			used[i] = true
		}
		l.Sagas = append(l.Sagas, l.tell(line, best[end]))
	}
	sort.SliceStable(l.Sagas, func(a, b int) bool { return l.Sagas[a].FromYearsAgo > l.Sagas[b].FromYearsAgo })
	for i := range l.Sagas {
		l.Sagas[i].ID = i + 1
	}
}

// tell words a line of moments as a saga.
func (l *Lore) tell(line []int, weight float64) Saga {
	first, last := &l.Moments[line[0]], &l.Moments[line[len(line)-1]]
	s := Saga{Moments: line, FromYearsAgo: first.YearsAgo, ToYearsAgo: last.YearsAgo, weight: weight}
	var text []string
	count := map[int]int{}
	kinds := map[string]int{}
	for k, id := range line {
		m := &l.Moments[id]
		kinds[m.Kind]++
		for _, p := range m.Polities {
			count[p]++
		}
		when := upper(ago(m.YearsAgo)) + " "
		if k > 0 {
			before := &l.Moments[line[k-1]]
			if gap := before.YearsAgo - m.YearsAgo; gap > 0 {
				when = upper(span(gap)) + " later "
			} else {
				when = "In the same years "
			}
		}
		sentence := when + lowerStart(m.Text)
		if k > 0 {
			for _, c := range m.Causes {
				if c.Moment == line[k-1] {
					sentence += " " + c.Why
				}
			}
		} else if len(m.Causes) > 0 && m.Causes[0].Moment < 0 {
			sentence += " " + m.Causes[0].Why
		}
		text = append(text, sentence)
	}
	s.Text = strings.Join(text, " ")

	// Who it is about: the states it names most often.
	var who []int
	for p := range count {
		who = append(who, p)
	}
	sort.Slice(who, func(a, b int) bool {
		if count[who[a]] != count[who[b]] {
			return count[who[a]] > count[who[b]]
		}
		return who[a] < who[b]
	})
	lead, second := 0, 0
	if len(who) > 0 {
		lead = who[0]
	}
	if len(who) > 1 {
		second = who[1]
	}
	of := func(kind string) int {
		for _, id := range line {
			if m := &l.Moments[id]; m.Kind == kind && len(m.Polities) > 0 {
				return m.Polities[0]
			}
		}
		return lead
	}
	switch {
	case kinds[world.EventCollapse] > 0:
		lead = of(world.EventCollapse)
		s.Title = "The breaking of " + l.name(lead)
	case kinds[world.EventUnite] > 0:
		lead = of(world.EventUnite)
		s.Title = "The making of " + l.name(lead)
	case kinds["schism"]+kinds["faith"] > 0 && (kinds["schism"]+kinds["faith"])*3 >= len(line):
		s.Title = "The faith and the sword in " + l.name(lead)
	case second != 0 && count[second] >= 2 && kinds[world.EventWar]+kinds[world.EventConquest] >= 2:
		s.Title = fmt.Sprintf("The wars of %s and %s", l.name(lead), l.name(second))
	case last.Kind == world.EventSplit && len(last.Polities) > 0:
		s.Title = "How " + l.name(last.Polities[0]) + " won free"
	case last.Kind == world.EventConquest && len(last.Polities) >= 2:
		s.Title = "The fall of " + l.name(last.Polities[1])
	case kinds[world.EventColony]+kinds[world.EventSettle] >= 2:
		s.Title = "The wide lands of " + l.name(lead)
	case first.isDisaster():
		s.Title = fmt.Sprintf("What the %s began", first.Kind)
	default:
		s.Title = "The years of " + l.name(lead)
	}

	// What is left of it: the countries its states are today.
	seen := map[int]bool{}
	for _, p := range who {
		if q := l.polity(p); q != nil && q.Country != 0 && !seen[q.Country] {
			seen[q.Country] = true
			s.Countries = append(s.Countries, q.Country)
		}
	}
	sort.Ints(s.Countries)
	s.Legacy = l.legacy(lead, second, last)
	return s
}

// legacy says what a saga left to the present.
func (l *Lore) legacy(lead, second int, last *Moment) string {
	a, b := l.polity(lead), l.polity(second)
	if a != nil && b != nil && a.Country != 0 && b.Country != 0 && l.in.Chronicle != nil {
		for _, r := range l.in.Chronicle.Diplomacy.Relations {
			if (r.A == a.Country && r.B == b.Country) || (r.A == b.Country && r.B == a.Country) {
				switch r.Kind {
				case world.RelationRival:
					return fmt.Sprintf("%s and %s have not made their peace: they are rivals to this day.", a.Name, b.Name)
				case world.RelationTense:
					return fmt.Sprintf("%s and %s have not made their peace, and watch each other still.", a.Name, b.Name)
				case world.RelationAlly:
					return fmt.Sprintf("%s and %s have long since made it up, and stand as allies today.", a.Name, b.Name)
				case world.RelationFriend:
					return fmt.Sprintf("%s and %s have long since made it up, and are friends today.", a.Name, b.Name)
				}
			}
		}
	}
	if a != nil && a.Country == 0 {
		// A state that is gone: who holds its seat now.
		for e := len(l.in.History.Eras) - 1; e >= 0; e-- {
			if st := l.an.of(e, lead); st != nil && st.seat >= 0 {
				pr := l.in.History.Provinces[st.seat]
				if c := l.countryName(pr.Country); c != "" {
					return fmt.Sprintf("%s is gone; %s, where its court sat, lies in %s today.", a.Name, pr.Name, c)
				}
				break
			}
		}
		return a.Name + " is gone from the map."
	}
	if a != nil && a.Country != 0 {
		if last.YearsAgo == 0 {
			return fmt.Sprintf("It is not over: %s is living through it.", a.Name)
		}
		return fmt.Sprintf("%s is a country of today, and counts these years as its own.", a.Name)
	}
	return ""
}

// sagaChapter is the sagas as a chapter.
func (l *Lore) sagaChapter() Chapter {
	c := Chapter{Key: "sagas", Title: "Sagas",
		Intro: fmt.Sprintf("The past as cause and effect: of the %s events the history tells, %s came of an earlier one. These are the longest lines through them, each event come of the one before.",
			commas(len(l.Moments)), commas(l.Stats.Linked))}
	for _, s := range l.Sagas {
		first := &l.Moments[s.Moments[0]]
		e := Entry{Title: s.Title, Sub: fmt.Sprintf("%s to %s · %d events", ago(s.FromYearsAgo), ago(s.ToYearsAgo), len(s.Moments)), Lines: []string{s.Text}}
		if s.ToYearsAgo == s.FromYearsAgo {
			e.Sub = fmt.Sprintf("%s · %d events", ago(s.FromYearsAgo), len(s.Moments))
		}
		if s.Legacy != "" {
			e.Lines = append(e.Lines, s.Legacy)
		}
		if len(s.Countries) > 0 {
			e.Country = s.Countries[0]
		}
		e.Lon, e.Lat = at(first.Lon, first.Lat)
		c.Entries = append(c.Entries, e)
	}
	return c
}

// sagaSection is the sagas a country is part of, the weightiest first.
func (l *Lore) sagaSection(country int) Section {
	s := Section{Key: "sagas", Title: "What made it"}
	var mine []*Saga
	for i := range l.Sagas {
		if contains(l.Sagas[i].Countries, country) {
			mine = append(mine, &l.Sagas[i])
		}
	}
	sort.SliceStable(mine, func(a, b int) bool { return mine[a].weight > mine[b].weight })
	for k, sg := range mine {
		if k == 2 {
			break
		}
		s.Lines = append(s.Lines, sg.Title+". "+sg.Text)
	}
	// What its own past came of, where no saga tells it.
	if p := l.polityOf(country); p != 0 && len(mine) == 0 {
		for i := range l.Moments {
			m := &l.Moments[i]
			if len(m.Polities) > 0 && m.Polities[0] == p && len(m.Causes) > 0 && len(s.Lines) < 3 {
				s.Lines = append(s.Lines, upper(ago(m.YearsAgo))+" "+lowerStart(m.Text)+" "+m.Causes[0].Why)
			}
		}
	}
	return s
}

func contains[T comparable](of []T, v T) bool {
	for _, o := range of {
		if o == v {
			return true
		}
	}
	return false
}

// kmBetween is the distance between two places on a world of Earth's size,
// which is near enough to say whether two events were neighbours.
func kmBetween(lon1, lat1, lon2, lat2 float64) float64 {
	const rad = math.Pi / 180
	a := math.Sin(lat1*rad)*math.Sin(lat2*rad) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Cos((lon1-lon2)*rad)
	return 6371 * math.Acos(math.Max(-1, math.Min(1, a)))
}
