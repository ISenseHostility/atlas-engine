package chronicle

import (
	"fmt"
	"math"
	"sort"

	"planet/internal/world"
)

// Diplomacy today: how the countries stand to each other, worked out from
// what the other stages already say. A shared language, a shared faith and
// trade pull two countries together; land taken, a claim on a province, a
// contested deposit and rival faiths push them apart. Nothing is drawn at
// random: the same world always has the same friends and foes.

const (
	// What each tie is worth, on a scale where 100 is the closest of allies.
	sameTongue, kinTongue      = 18.0, 8.0
	sameFaith, schism, unfaith = 18.0, -12.0, -18.0
	tradeBoth, tradeOne        = 16.0, 8.0
	sharedPast, commonFoe      = 8.0, 12.0
	// Only a country's first few partners in trade count as a tie.
	tradeTies = 3
	// What sets neighbours against each other: nothing in common in their
	// speech, two of the great powers side by side, one far richer than
	// the other (by richGap or more).
	strangers, greatPowers, envy, richGap = -10.0, -14.0, -8.0, 1.6
	// A country that broke away is not forgiven for this much, fading.
	brokeAway = -25.0
	// Land taken costs this much per province, less the longer ago, and
	// never more than takenMost; a claim costs claimBase and claimEach for
	// every province past the first, a contested deposit depositCost more.
	takenEach, takenMost            = 14.0, 40.0
	claimBase, claimEach, claimMost = 24.0, 5.0, 40.0
	depositCost                     = 8.0
	// A grievance fades to a third in this many eras.
	fadeEras = 8.0
	// From these scores on two countries are allies, friends, tense, rivals.
	allyFrom, friendFrom, tenseFrom, rivalFrom = 45, 20, -20, -45
	// A country claims a province it held for claimEras eras or more and
	// lost no more than claimWithin eras ago, if its land still touches it.
	claimEras, claimWithin = 3, 10
	// The most reasons told for one pair.
	mostWhy = 4
)

type reason struct {
	points float64
	text   string
}

// tie is one pair of countries while its score is added up.
type tie struct {
	a, b    int
	score   float64
	why     []reason
	borders bool
}

func (t *tie) add(points float64, text string) {
	t.score += points
	t.why = append(t.why, reason{points, text})
}

func relationKind(score int) string {
	switch {
	case score >= allyFrom:
		return world.RelationAlly
	case score >= friendFrom:
		return world.RelationFriend
	case score <= rivalFrom:
		return world.RelationRival
	case score <= tenseFrom:
		return world.RelationTense
	}
	return world.RelationNeutral
}

// diplomacy works out the relations, the disputes and the blocs.
func (w *writer) diplomacy() {
	co, h := w.co, w.h
	n := len(co.Table)
	d := &w.out.Diplomacy
	d.Relations, d.Disputes, d.Blocs = []world.Relation{}, []world.Dispute{}, []world.Bloc{}
	d.Countries = make([]world.CountryDiplomacy, n)
	for i := range d.Countries {
		d.Countries[i] = world.CountryDiplomacy{ID: i + 1, Allies: []int{}, Rivals: []int{}}
	}
	w.out.Country, w.out.Province = co.Country, h.Province
	w.out.Disputed = make([]uint8, len(h.Provinces))
	if n == 0 {
		return
	}
	name := func(id int) string { return co.Table[id-1].Name }
	present := func(id int) bool { return id >= 1 && id <= n }
	fade := func(e int) float64 { return math.Pow(1.0/3, float64(w.last-e)/fadeEras) }

	ties := map[[2]int]*tie{}
	get := func(a, b int) *tie {
		if a > b {
			a, b = b, a
		}
		k := [2]int{a, b}
		if ties[k] == nil {
			ties[k] = &tie{a: a, b: b}
		}
		return ties[k]
	}

	// Who borders whom, and who trades with whom.
	for _, c := range co.Table {
		for _, o := range c.Neighbours {
			if present(o) && o != c.ID {
				get(c.ID, o).borders = true
			}
		}
	}
	if w.tr != nil {
		first := func(a int) []int {
			p := w.tr.Countries[a-1].Partners
			return p[:min(tradeTies, len(p))]
		}
		lists := func(a, b int) bool { return a <= len(w.tr.Countries) && contains(first(a), b) }
		for _, c := range w.tr.Countries {
			for _, o := range first(c.ID) {
				if !present(c.ID) || !present(o) || o == c.ID || (lists(o, c.ID) && o < c.ID) {
					continue
				}
				if lists(o, c.ID) {
					get(c.ID, o).add(tradeBoth, "they trade much with each other")
				} else {
					get(c.ID, o).add(tradeOne, "they trade with each other")
				}
			}
		}
	}

	// Land that went from one of today's countries to another.
	type taking struct {
		weight    float64
		era, town int
		people    float64
	}
	taken := map[[2]int]*taking{} // loser, winner
	for e := 1; e <= w.last; e++ {
		for k, now := range h.Eras[e].Owner {
			before := h.Eras[e-1].Owner[k]
			if now == before || !present(now) || !present(before) {
				continue
			}
			key := [2]int{before, now}
			t := taken[key]
			if t == nil {
				t = &taking{era: -1}
				taken[key] = t
			}
			t.weight += fade(e)
			if p := h.Provinces[k].People; e > t.era || e == t.era && p > t.people {
				t.era, t.town, t.people = e, k, p
			}
		}
	}
	keys := make([][2]int, 0, len(taken))
	for k := range taken {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i][0] < keys[j][0] || keys[i][0] == keys[j][0] && keys[i][1] < keys[j][1]
	})
	for _, k := range keys {
		t := taken[k]
		loser, winner := k[0], k[1]
		cost := -math.Min(takenMost, takenEach*t.weight)
		when := about(w.yearsAgo(t.era))
		if h.Polities[winner-1].From == t.era {
			get(loser, winner).add(cost+brokeAway*fade(t.era), fmt.Sprintf("%s broke away from %s %s", name(winner), name(loser), when))
		} else {
			get(loser, winner).add(cost, fmt.Sprintf("%s took %s from %s %s", name(winner), h.Provinces[t.town].Name, name(loser), when))
		}
	}

	w.disputes(present)
	for _, q := range d.Disputes {
		cost := -math.Min(claimMost, claimBase+claimEach*float64(len(q.Provinces)-1))
		text := fmt.Sprintf("%s claims %s", name(q.Claimant), q.Name)
		if q.Deposit != "" {
			cost -= depositCost
			text = fmt.Sprintf("both want %s", q.Deposit)
		}
		get(q.Holder, q.Claimant).add(cost, text)
	}

	// The seat of each country, to tell who once had the same master.
	seat := make([]int, n+1)
	byTown := map[int32]int{}
	for k, p := range h.Provinces {
		byTown[p.Town] = k
	}
	for _, c := range co.Table {
		seat[c.ID] = -1
		if k, ok := byTown[c.Capital]; ok {
			seat[c.ID] = k
		}
	}
	faithOf := func(id int) int {
		if w.fa == nil || id > len(w.fa.Countries) {
			return 0
		}
		return w.fa.Countries[id-1].Faith
	}
	cultureOf := func(id int) *world.CultureInfo {
		c := co.Table[id-1].Culture
		if c < 1 || c > len(co.Cultures) {
			return nil
		}
		return &co.Cultures[c-1]
	}

	// The great powers: the most populous third of the countries, if there
	// are enough of them to have any.
	great := make([]bool, n+1)
	if n >= 6 {
		byPeople := make([]int, n)
		for i := range byPeople {
			byPeople[i] = i + 1
		}
		sort.SliceStable(byPeople, func(i, j int) bool { return co.Table[byPeople[i]-1].Population > co.Table[byPeople[j]-1].Population })
		for _, id := range byPeople[:n/3] {
			great[id] = true
		}
	}
	wealthOf := func(id int) float64 {
		if w.tr == nil || id > len(w.tr.Countries) {
			return 0
		}
		return w.tr.Countries[id-1].Wealth
	}

	order := make([]*tie, 0, len(ties))
	for _, t := range ties {
		order = append(order, t)
	}
	sort.Slice(order, func(i, j int) bool {
		return order[i].a < order[j].a || order[i].a == order[j].a && order[i].b < order[j].b
	})
	for _, t := range order {
		if ca, cb := cultureOf(t.a), cultureOf(t.b); ca != nil && cb != nil {
			switch {
			case ca.ID == cb.ID:
				t.add(sameTongue, fmt.Sprintf("both speak %s", ca.Name))
			case ca.Family != 0 && ca.Family == cb.Family:
				t.add(kinTongue, "their languages are kin")
			case t.borders:
				t.add(strangers, "they are strangers across a border")
			}
		}
		if t.borders {
			if great[t.a] && great[t.b] {
				t.add(greatPowers, "two great powers side by side")
			}
			rich, poor := t.a, t.b
			if wealthOf(poor) > wealthOf(rich) {
				rich, poor = poor, rich
			}
			if wealthOf(poor) > 0 && wealthOf(rich) >= richGap*wealthOf(poor) {
				t.add(envy, fmt.Sprintf("%s is far richer than %s", name(rich), name(poor)))
			}
		}
		if fa, fb := faithOf(t.a), faithOf(t.b); fa > 0 && fb > 0 {
			A, B := w.fa.Faiths[fa-1], w.fa.Faiths[fb-1]
			switch {
			case fa == fb:
				t.add(sameFaith, fmt.Sprintf("they share a faith, %s", A.Name))
			case A.Root == B.Root:
				t.add(schism, fmt.Sprintf("a schism divides them: %s and %s", A.Name, B.Name))
			default:
				t.add(unfaith, fmt.Sprintf("their faiths are rivals: %s and %s", A.Name, B.Name))
			}
		}
		// Both under a state that is gone, the last time not long ago.
		if sa, sb := seat[t.a], seat[t.b]; sa >= 0 && sb >= 0 {
			for e := w.last - 1; e >= 0; e-- {
				if o := h.Eras[e].Owner[sa]; o > n && o == h.Eras[e].Owner[sb] {
					t.add(sharedPast*math.Max(0.4, fade(e)), fmt.Sprintf("both were under %s until %s", w.ref(o), about(w.yearsAgo(e+1))))
					break
				}
			}
		}
	}

	// The enemy of an enemy is a friend.
	foes := make([][]int, n+1)
	for _, t := range order {
		if int(math.Round(t.score)) <= rivalFrom {
			foes[t.a], foes[t.b] = append(foes[t.a], t.b), append(foes[t.b], t.a)
		}
	}
	for _, t := range order {
		if int(math.Round(t.score)) <= tenseFrom {
			continue
		}
		for _, f := range foes[t.a] {
			if contains(foes[t.b], f) {
				t.add(commonFoe, fmt.Sprintf("%s is a foe of both", name(f)))
				break
			}
		}
	}

	for _, t := range order {
		score := int(math.Round(math.Max(-100, math.Min(100, t.score))))
		sort.SliceStable(t.why, func(i, j int) bool { return math.Abs(t.why[i].points) > math.Abs(t.why[j].points) })
		why := []string{}
		for _, r := range t.why[:min(mostWhy, len(t.why))] {
			why = append(why, r.text)
		}
		if len(why) == 0 {
			why = append(why, "they share a border and little else")
		}
		d.Relations = append(d.Relations, world.Relation{A: t.a, B: t.b, Score: score, Kind: relationKind(score), Why: why})
	}

	w.blocs()
	w.stances()
	for _, r := range d.Relations {
		switch r.Kind {
		case world.RelationAlly:
			w.out.Stats.Allies++
		case world.RelationRival:
			w.out.Stats.Rivals++
		}
	}
	w.out.Stats.Blocs, w.out.Stats.Disputes = len(d.Blocs), len(d.Disputes)
}

// disputes finds the land two countries quarrel over: provinces a
// neighbour held for a long time and lost not long ago, and provinces with
// a deposit that the countries stage already calls contested.
func (w *writer) disputes(present func(int) bool) {
	co, h := w.co, w.h
	n := len(co.Table)
	d := &w.out.Diplomacy
	// The countries whose land touches each province.
	touch := make([]map[int]bool, len(h.Provinces))
	for i, p := range h.Province {
		if p < 0 {
			continue
		}
		for _, j := range w.g.Neighbors(i) {
			q := h.Province[j]
			if q < 0 || q == p {
				continue
			}
			if c := h.Provinces[q].Country; c != h.Provinces[p].Country {
				if touch[p] == nil {
					touch[p] = map[int]bool{}
				}
				touch[p][c] = true
			}
		}
	}
	capital := map[int32]bool{}
	for _, c := range co.Table {
		capital[c.Capital] = true
	}
	found := map[[2]int]*world.Dispute{} // holder, claimant
	var order [][2]int
	claim := func(holder, claimant, k int) *world.Dispute {
		key := [2]int{holder, claimant}
		q := found[key]
		if q == nil {
			q = &world.Dispute{Holder: holder, Claimant: claimant}
			found[key] = q
			order = append(order, key)
		}
		if !contains(q.Provinces, k) {
			q.Provinces = append(q.Provinces, k)
		}
		return q
	}
	claimed := make([]bool, len(h.Provinces))
	held := make([]int, n+1)
	lastHeld := make([]int, n+1)
	for k, p := range h.Provinces {
		if !present(p.Country) || capital[p.Town] || len(touch[k]) == 0 {
			continue
		}
		for c := range held {
			held[c], lastHeld[c] = 0, -1
		}
		for e := 0; e < w.last; e++ {
			if o := h.Eras[e].Owner[k]; present(o) && o != p.Country {
				held[o]++
				lastHeld[o] = e
			}
		}
		best := 0
		for c := 1; c <= n; c++ {
			if held[c] >= claimEras && w.last-lastHeld[c] <= claimWithin && touch[k][c] && (best == 0 || lastHeld[c] > lastHeld[best]) {
				best = c
			}
		}
		if best != 0 {
			q := claim(p.Country, best, k)
			claimed[k] = true
			if q.Reason == "" {
				q.Reason = fmt.Sprintf("%s held it for %s years, until %s.", co.Table[best-1].Name, whole(held[best]*h.StepYears), about(w.yearsAgo(lastHeld[best]+1)))
			}
		}
	}
	for _, dep := range co.Deposits {
		if len(dep.Contested) != 2 || !present(dep.Country) {
			continue
		}
		other := dep.Contested[0]
		if other == dep.Country {
			other = dep.Contested[1]
		}
		k := int(h.Province[dep.Cell])
		if !present(other) || other == dep.Country || k < 0 || h.Provinces[k].Country != dep.Country {
			continue
		}
		if claimed[k] && found[[2]int{dep.Country, other}] == nil {
			continue // already another's claim
		}
		q := claim(dep.Country, other, k)
		claimed[k] = true
		if q.Deposit == "" {
			q.Deposit = dep.Name
			q.Reason = fmt.Sprintf("%s lies close to the border, and %s wants its %s.", dep.Name, co.Table[other-1].Name, dep.What)
		}
	}
	for _, key := range order {
		q := found[key]
		sort.Ints(q.Provinces)
		big := q.Provinces[0]
		for _, k := range q.Provinces {
			p := h.Provinces[k]
			q.AreaKm2 += p.AreaKm2
			q.People += p.People
			if p.People > h.Provinces[big].People {
				big = k
			}
		}
		p := h.Provinces[big]
		q.Name, q.Lon, q.Lat = p.Name, p.Lon, p.Lat
		d.Disputes = append(d.Disputes, *q)
	}
	// The most peopled first; the layer has room for those up to id 254.
	sort.SliceStable(d.Disputes, func(i, j int) bool { return d.Disputes[i].People > d.Disputes[j].People })
	for i := range d.Disputes {
		id := n + 1 + i
		if id > 254 {
			break
		}
		d.Disputes[i].ID = id
		for _, k := range d.Disputes[i].Provinces {
			if w.out.Disputed[k] == 0 {
				w.out.Disputed[k] = uint8(id)
			}
		}
	}
}

// The words a bloc is called by.
var blocWords = []string{"League", "Pact", "Concord", "Compact", "Alliance", "Accord"}

// blocs groups the allies. The closest allies join first, and two groups
// only merge when no member of one is at odds with a member of the other,
// so a bloc never holds two rivals.
func (w *writer) blocs() {
	co := w.co
	n := len(co.Table)
	d := &w.out.Diplomacy
	root := make([]int, n+1)
	for i := range root {
		root[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if root[i] != i {
			root[i] = find(root[i])
		}
		return root[i]
	}
	var allies []world.Relation
	odds := map[[2]int]bool{}
	for _, r := range d.Relations {
		switch r.Kind {
		case world.RelationAlly:
			allies = append(allies, r)
		case world.RelationTense, world.RelationRival:
			odds[[2]int{r.A, r.B}], odds[[2]int{r.B, r.A}] = true, true
		}
	}
	sort.SliceStable(allies, func(i, j int) bool { return allies[i].Score > allies[j].Score })
	for _, r := range allies {
		ra, rb := find(r.A), find(r.B)
		if ra == rb {
			continue
		}
		clash := false
		for x := 1; x <= n && !clash; x++ {
			if find(x) != ra {
				continue
			}
			for y := 1; y <= n; y++ {
				if find(y) == rb && odds[[2]int{x, y}] {
					clash = true
					break
				}
			}
		}
		if !clash {
			root[ra] = rb
		}
	}
	members := map[int][]int{}
	for id := 1; id <= n; id++ {
		members[find(id)] = append(members[find(id)], id)
	}
	var groups [][]int
	for _, m := range members {
		if len(m) >= 2 {
			sort.SliceStable(m, func(i, j int) bool {
				a, b := co.Table[m[i]-1], co.Table[m[j]-1]
				return a.Population > b.Population || a.Population == b.Population && a.ID < b.ID
			})
			groups = append(groups, m)
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i][0] < groups[j][0] })
	for i, m := range groups {
		lead := co.Table[m[0]-1]
		b := world.Bloc{ID: i + 1, Name: blocWords[lead.ID%len(blocWords)] + " of " + lead.CapitalName, Members: m}
		d.Blocs = append(d.Blocs, b)
		for _, id := range m {
			d.Countries[id-1].Bloc = b.ID
		}
	}
}

// stances lists each country's allies and rivals and says in a few
// sentences where it stands.
func (w *writer) stances() {
	co := w.co
	d := &w.out.Diplomacy
	name := func(id int) string { return co.Table[id-1].Name }
	names := func(ids []int) []string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = name(id)
		}
		return out
	}
	type other struct{ id, score int }
	n := len(co.Table)
	all := make([][]other, n+1)
	for _, r := range d.Relations {
		all[r.A] = append(all[r.A], other{r.B, r.Score})
		all[r.B] = append(all[r.B], other{r.A, r.Score})
	}
	for id := 1; id <= n; id++ {
		c := &d.Countries[id-1]
		list0 := all[id]
		sort.SliceStable(list0, func(i, j int) bool { return list0[i].score > list0[j].score })
		var friends, tense []int
		for _, o := range list0 {
			switch relationKind(o.score) {
			case world.RelationAlly:
				c.Allies = append(c.Allies, o.id)
			case world.RelationFriend:
				friends = append(friends, o.id)
			case world.RelationTense:
				tense = append([]int{o.id}, tense...)
			case world.RelationRival:
				c.Rivals = append([]int{o.id}, c.Rivals...)
			}
		}
		var s []string
		if c.Bloc > 0 {
			b := d.Blocs[c.Bloc-1]
			var rest []int
			for _, m := range b.Members {
				if m != id {
					rest = append(rest, m)
				}
			}
			s = append(s, fmt.Sprintf("%s stands in the %s with %s.", name(id), b.Name, list(names(rest), 5)))
		}
		// Allies it has outside its bloc, or without one.
		var apart []int
		for _, a := range c.Allies {
			if c.Bloc == 0 || d.Countries[a-1].Bloc != c.Bloc {
				apart = append(apart, a)
			}
		}
		if len(apart) > 0 {
			also := ""
			if c.Bloc > 0 {
				also = "also "
			}
			s = append(s, fmt.Sprintf("It is %sallied with %s.", also, list(names(apart), 4)))
		}
		if len(friends) > 0 {
			s = append(s, fmt.Sprintf("It is on good terms with %s.", list(names(friends), 4)))
		}
		switch len(c.Rivals) {
		case 0:
		case 1:
			s = append(s, fmt.Sprintf("Its rival is %s.", name(c.Rivals[0])))
		default:
			s = append(s, fmt.Sprintf("Its rivals are %s.", list(names(c.Rivals), 4)))
		}
		if len(tense) > 0 {
			s = append(s, fmt.Sprintf("Relations with %s are tense.", list(names(tense), 4)))
		}
		for _, q := range d.Disputes {
			what := q.Name
			if q.Deposit != "" {
				what = q.Deposit
			}
			if q.Holder == id {
				s = append(s, fmt.Sprintf("%s claims %s from it.", name(q.Claimant), what))
			} else if q.Claimant == id {
				s = append(s, fmt.Sprintf("It claims %s, which %s holds.", what, name(q.Holder)))
			}
		}
		if len(s) == 0 {
			s = append(s, fmt.Sprintf("%s keeps to itself: it has neither allies nor rivals.", name(id)))
		} else if c.Bloc == 0 {
			s[0] = name(id) + " stands in no bloc. " + s[0]
		}
		c.Text = ""
		for i, line := range s {
			if i > 0 {
				c.Text += " "
			}
			c.Text += line
		}
	}
}
