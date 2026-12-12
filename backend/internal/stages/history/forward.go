package history

import (
	"math"
	"sort"

	"planet/internal/world"
)

// The history played forward, an era at a time. Three things move the map.
// Settlement opens new land, and whoever is beside it spreads into it or a
// state rises on it. Strife, the more of it the higher the turmoil, lets
// states conquer each other, break apart, gather into empires and fall.
// And destiny ends it on the map of today: each province has an era, laid
// down before the first state rises, in which it passes to the country
// that holds it now and stays there.

// run plays the eras.
func (w *writer) run(eras int) {
	h := w.h
	h.Eras = make([]world.Era, eras+1)
	w.hist = make([][]int, eras+1)
	w.seatOf = make([]map[int]int, eras+1)
	if eras == 0 {
		for k := 0; k < w.n; k++ {
			w.owner[k], w.locked[k] = w.dest[k], true
		}
		w.keep(0)
		return
	}
	w.plan(eras)
	w.spread(0, map[int]bool{})
	w.keep(0)
	for t := 1; t <= eras; t++ {
		w.now = t
		touched := map[int]bool{}
		w.start = append(w.start[:0], w.owner...)
		events := w.spread(t, touched)
		events = append(events, w.destiny(t, touched)...)
		// A disaster strikes a town that has kept its holder since the era
		// began; what it brings on that state comes after the land has
		// changed hands as it was bound to.
		struck := len(h.Disasters)
		events = append(events, w.calamities(t, touched)...)
		for i := struck; i < len(h.Disasters); i++ {
			h.Disasters[i].Polity = w.start[h.Disasters[i].Province]
		}
		if w.turmoil > 0 && t < eras {
			events = append(events, w.strife(t, eras, touched)...)
		}
		events = append(events, w.mend(t)...)
		if w.free && t == eras {
			w.fill()
		}
		h.Eras[t].Events = order(events)
		w.keep(t)
	}
}

// keep notes the map of an era and where every state sits in it.
func (w *writer) keep(t int) {
	full := append([]int(nil), w.owner...)
	w.hist[t] = full
	w.h.Eras[t].Owner = append([]int(nil), full[:w.n]...)
	held := w.holdings()
	w.seatOf[t] = map[int]int{}
	for _, id := range alive(held) {
		if s := w.seat(id, held[id]); s >= 0 {
			w.seatOf[t][id] = s
		}
	}
}

// plan lays down how the history ends: the era in which each province
// passes for good to the country that holds it today. Without turmoil that
// is the era it is settled in, and the countries only grow. With it, some
// countries are as old as their land and others rise late, and each takes
// its time to reach its borders of today, the land nearest its capital
// first.
func (w *writer) plan(eras int) {
	if w.free {
		return // nothing is laid down: the history ends where it ends
	}
	r := w.planR
	byCountry := make([][]int, len(w.co.Table)+1)
	for k := 0; k < w.n; k++ {
		byCountry[w.dest[k]] = append(byCountry[w.dest[k]], k)
	}
	w.due = make([]int, len(byCountry))
	w.early = max(2, eras/8)
	// The share of the countries that stand from the day their land is settled.
	ancient := 0.45 - 0.3*w.turmoil
	for id := 1; id < len(byCountry); id++ {
		provs := byCountry[id]
		young, slow := r.Float64(), r.Float64()
		if w.turmoil <= 0 || len(provs) == 0 {
			for _, k := range provs {
				w.lock[k] = w.open[k]
			}
			continue
		}
		home := w.home[id]
		first := eras
		if home >= 0 {
			first = w.open[home]
		}
		rise := first
		if young >= ancient {
			late := (young - ancient) / (1 - ancient) * math.Min(1, 0.5+w.turmoil)
			rise += int(math.Round(late * float64(max(0, eras-1-first))))
		}
		rise = min(rise, eras)
		w.due[id] = rise
		// Its borders of today are reached somewhere between a third of the
		// way from its rise to the present and the present itself.
		grow := (0.35 + 0.65*slow) * math.Min(1, 0.5+w.turmoil) * float64(eras-rise)
		// How many provinces of its own lie between each and the capital.
		hop := map[int]int{}
		far := 1
		if home >= 0 {
			hop[home] = 0
			queue := []int{home}
			for i := 0; i < len(queue); i++ {
				for _, b := range w.adj[queue[i]] {
					k := int(b)
					if _, ok := hop[k]; !ok && k < w.n && w.dest[k] == id {
						hop[k] = hop[queue[i]] + 1
						far = max(far, hop[k])
						queue = append(queue, k)
					}
				}
			}
		}
		for _, k := range provs {
			jitter := r.IntN(3) - 1
			at := rise
			if k != home {
				steps, ok := hop[k]
				if !ok {
					steps = far // over the sea from the capital
				}
				at = max(rise, rise+int(math.Round(math.Pow(float64(steps)/float64(far), 0.8)*grow))+jitter)
			}
			w.lock[k] = min(eras, max(w.open[k], at))
		}
	}
}

// spread settles the land that opens in era t. Land whose time has come
// goes to its country of today, which rises on it if it does not stand yet;
// other land goes to a state beside it, or a state of its own rises there.
//
// A state that rises is touched: nothing else befalls it in its first era.
func (w *writer) spread(t int, touched map[int]bool) []world.Event {
	var due []int
	for k := 0; k < w.n; k++ {
		if w.open[k] == t && w.owner[k] == 0 {
			due = append(due, k)
		}
	}
	if len(due) == 0 {
		return nil
	}
	sort.SliceStable(due, func(a, b int) bool { return w.reach[due[a]] < w.reach[due[b]] })
	before := w.holdings()
	rose := map[int]int{} // polity to the province it rose in
	gains := map[int][]int{}
	for _, k := range due {
		fresh := w.r.Float64()
		c := w.dest[k]
		if w.lock[k] <= t {
			w.locked[k] = true
			if w.holds(c) {
				gains[c] = append(gains[c], k)
			} else {
				rose[c] = k
				w.capital[c], w.born[c] = k, t
			}
			w.owner[k] = c
			continue
		}
		// The states beside it, each the likelier the more of its land lies
		// there; its own people before strangers, and the country whose land
		// it is today before anyone.
		var cand []int
		var weight []float64
		at := map[int]int{}
		for _, b := range w.adj[k] {
			o := w.owner[b]
			if o == 0 {
				continue
			}
			i, ok := at[o]
			if !ok {
				i = len(cand)
				at[o] = i
				cand, weight = append(cand, o), append(weight, 0)
			}
			weight[i]++
		}
		total := 0.0
		for i, o := range cand {
			if w.h.Polities[o-1].Culture == w.culture[k] {
				weight[i] *= 3
			}
			if o == c {
				weight[i] *= 6
			}
			total += weight[i]
		}
		if w.tempers != nil {
			// Peoples of one race stand together, though they speak apart.
			total = 0
			for i, o := range cand {
				if w.h.Polities[o-1].Culture != w.culture[k] && w.kin(o, k) {
					weight[i] *= 2
				}
				total += weight[i]
			}
		}
		if len(cand) == 0 || (fresh < w.rise/w.press() && w.room()) {
			id := w.newPolity(k, t, false)
			w.owner[k] = id
			rose[id] = k
			touched[id] = true
			continue
		}
		o := cand[pickWeighted(w.r, weight, total)]
		w.owner[k] = o
		gains[o] = append(gains[o], k)
	}
	if t == 0 {
		return nil // the first states are told together
	}
	var events []world.Event
	ids := make([]int, 0, len(rose))
	for id := range rose {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		seat := rose[id]
		text := w.Ref(id) + " rose at " + w.label[seat] + "."
		if more := gains[id]; len(more) > 0 {
			text = w.Ref(id) + " rose at " + w.label[seat] + " and took " + listNames(w.labels(more), "other lands") + "."
		}
		events = append(events, w.event(world.EventRise, text, seat, id))
	}
	for _, id := range alive(gains) {
		if _, ok := rose[id]; ok {
			continue
		}
		provs := gains[id]
		if w.colony(id, provs, before[id]) {
			// Land over the sea, reached from a harbour: a colony of the traders.
			events = append(events, w.event(world.EventColony, w.Ref(id)+" sent ships from "+w.label[w.capital[id]]+
				" and founded "+listNames(w.labels(provs), "other colonies")+" over the sea.", provs[0], id))
			continue
		}
		events = append(events, w.event(world.EventSettle, w.Ref(id)+" spread to "+listNames(w.labels(provs), "other lands")+".", provs[0], id))
	}
	return events
}

// destiny hands over the land whose era has come: every province due passes
// to the country that holds it today, and every march due goes back to the
// wild. What that is called depends on who held the land: a country that
// does not stand yet breaks away from its holder or rises from its fall,
// one that does takes the land in war, and a state left with nothing is
// conquered.
func (w *writer) destiny(t int, touched map[int]bool) []world.Event {
	var events []world.Event
	held := w.holdings()
	left := map[int][]int{}
	for k := w.n; k < len(w.owner); k++ {
		if o := w.owner[k]; o > 0 && w.lock[k] <= t {
			left[o] = append(left[o], k)
			w.owner[k] = 0
		}
	}
	for _, o := range alive(left) {
		events = append(events, w.event(world.EventLeave, w.Ref(o)+" gave up "+listNames(w.labels(left[o]), "other marches")+
			", and the land went back to the wild.", left[o][0], o))
	}

	was := map[int]int{}    // province to who held it
	gain := map[int][]int{} // country to what it takes from others
	for k := 0; k < w.n; k++ {
		if w.locked[k] || w.lock[k] > t {
			continue
		}
		w.locked[k] = true
		c, o := w.dest[k], w.owner[k]
		w.owner[k] = c
		if o != c && o != 0 {
			was[k] = o
			gain[c] = append(gain[c], k)
		}
	}
	if len(gain) == 0 {
		return events
	}
	after := w.holdings()
	// A country that held nothing rises now: at its capital where that is
	// among the land, else in the most crowded town. It rises out of the
	// state that held its seat.
	rises := map[int]int{}
	for _, c := range alive(gain) {
		if len(w.provsOf(held[c])) > 0 {
			continue
		}
		seat := gain[c][0]
		for _, k := range gain[c] {
			if k == w.home[c] || (seat != w.home[c] && w.folk[k] > w.folk[seat]) {
				seat = k
			}
		}
		w.capital[c], w.born[c] = seat, t
		rises[c] = was[seat]
	}
	lost := map[int]map[int][]int{} // loser to taker to provinces
	for _, c := range alive(gain) {
		for _, k := range gain[c] {
			b := was[k]
			if lost[b] == nil {
				lost[b] = map[int][]int{}
			}
			lost[b][c] = append(lost[b][c], k)
		}
	}
	losers := make([]int, 0, len(lost))
	for b := range lost {
		losers = append(losers, b)
	}
	sort.Ints(losers)
	for _, b := range losers {
		touched[b] = true
		var born, old []int
		for _, c := range alive(lost[b]) {
			touched[c] = true
			if from, ok := rises[c]; ok && from == b {
				born = append(born, c)
			} else {
				old = append(old, c)
			}
		}
		gone := len(w.provsOf(after[b])) == 0
		if gone {
			for _, k := range after[b] {
				w.owner[k] = 0 // its marches
			}
		}
		switch {
		case gone && len(born) > 0:
			// Its fall is one event: the countries that rise from it, and
			// what those already standing take.
			names := w.refs(born)
			text := w.Ref(b) + " fell apart into " + listNames(names, "other states")
			if len(born) == 1 {
				text = w.Ref(b) + " fell, " + names[0] + " rose in its place"
			}
			for _, c := range old {
				text += ", and " + w.ref(c) + " took " + listNames(w.labels(lost[b][c]), "other towns")
			}
			old = nil
			events = append(events, w.event(world.EventCollapse, text+".", w.capital[born[0]], append([]int{b}, born...)...))
		case gone:
			// Whoever took the most of it conquered it.
			main, rest := old[0], []int{}
			for _, c := range old[1:] {
				if w.share(lost[b][c]) > w.share(lost[b][main]) {
					main = c
				}
			}
			for _, c := range old {
				if c != main {
					rest = append(rest, c)
				}
			}
			old = rest
			events = append(events, w.event(world.EventConquest, w.Ref(main)+" conquered "+w.ref(b)+".", lost[b][main][0], main, b))
		default:
			for _, c := range born {
				events = append(events, w.event(world.EventSplit, w.parting(c, b, lost[b][c]), w.capital[c], c, b))
			}
		}
		for _, c := range old {
			provs := lost[b][c]
			events = append(events, w.event(world.EventWar, w.Ref(c)+" took "+listNames(w.labels(provs), "other towns")+" from "+w.ref(b)+".", provs[0], c, b))
		}
	}
	return events
}

// mayRise reports whether a country of today that does not stand yet may
// rise in era t, ahead of the era laid down for it: only when that era is
// near, so the young countries stay young.
func (w *writer) mayRise(c, t int) bool {
	return c >= 1 && c < len(w.due) && !w.holds(c) && t >= w.due[c]-w.early
}

// parting words how state b left state a with some land.
func (w *writer) parting(b, a int, land []int) string {
	if w.overseas(land, a) {
		return w.Ref(b) + ", a colony of " + w.ref(a) + " over the sea, declared itself free."
	}
	if w.h.Polities[a-1].Culture != w.h.Polities[b-1].Culture {
		return w.Ref(b) + " threw off the rule of " + w.ref(a) + "."
	}
	return w.Ref(b) + " broke away from " + w.ref(a) + "."
}

// overseas reports whether land lies over the sea from all that a trading
// state holds: none of it borders the state by land, and the state's seat
// has a harbour.
func (w *writer) overseas(land []int, a int) bool {
	seat := w.capital[a]
	if w.tr == nil || seat < 0 || seat >= w.n || !w.port[seat] || w.owner[seat] != a {
		return false
	}
	mine := map[int]bool{}
	for k, o := range w.owner {
		if o == a {
			mine[k] = true
		}
	}
	for _, k := range land {
		if w.overland(k, mine) {
			return false
		}
	}
	return true
}

// strife is what the states do to each other in era t. Each takes part in
// one change at most: touched lists those that already did.
func (w *writer) strife(t, eras int, touched map[int]bool) []world.Event {
	var events []world.Event
	// The great fall apart.
	held := w.holdings()
	for _, b := range alive(held) {
		draw := w.r.Float64()
		p := w.h.Polities[b-1]
		if touched[b] || p.Country > 0 || t-w.born[b] < 2 || len(w.provsOf(held[b])) < 3 {
			continue
		}
		size := w.share(held[b])
		chance := breakupChance * w.turmoil * 0.5 * size / bigShare
		if p.Empire {
			chance = breakupChance * w.turmoil * (1 + size/empireShare)
		} else if size < bigShare {
			chance = 0
		}
		chance /= w.press()
		if draw >= chance {
			continue
		}
		if ev, ok := w.fall(t, b, touched); ok {
			events = append(events, ev)
		}
	}
	// An empire is founded, while there is time left for it to stand.
	if draw := w.r.Float64(); t <= eras-4 && draw < empireChance*w.turmoil*w.press() {
		if ev, ok := w.gather(t, touched); ok {
			events = append(events, ev)
		}
	}
	events = append(events, w.conquests(touched)...)
	events = append(events, w.breakaways(t, touched)...)
	events = append(events, w.oreWars(touched)...)
	events = append(events, w.push(t, eras)...)
	return events
}

// fall breaks state b up. A country of today whose capital lies in it and
// which does not stand yet rises there; the rest gathers around its most
// crowded towns as new states.
func (w *writer) fall(t, b int, touched map[int]bool) (world.Event, bool) {
	nodes := w.holdings()[b]
	provs := w.provsOf(nodes)
	if len(provs) < 3 || w.h.Polities[b-1].Country > 0 {
		return world.Event{}, false
	}
	was := w.seat(b, nodes)
	mine := map[int]bool{}
	for _, k := range provs {
		mine[k] = true
	}
	type heir struct{ seat, country int }
	var heirs []heir
	of := map[int]int{} // province to the heir it goes to
	for _, k := range provs {
		if c := w.dest[k]; k == w.home[c] && !w.locked[k] && w.mayRise(c, t) {
			of[k] = len(heirs)
			heirs = append(heirs, heir{k, c})
		}
	}
	rank := append([]int(nil), provs...)
	sort.SliceStable(rank, func(i, j int) bool { return w.folk[rank[i]] > w.folk[rank[j]] })
	want := max(2, len(heirs)) + w.r.IntN(3)
	// No more states than the era has room for: one falls, the heirs come.
	room := maxStates - len(alive(w.holdings())) + 1
	for pass := 0; pass < 2 && len(heirs) < 2; pass++ {
		for _, k := range rank {
			if len(heirs) >= want || len(heirs) >= room {
				break
			}
			if _, ok := of[k]; ok {
				continue
			}
			beside := false
			for _, nb := range w.adj[k] {
				if i, ok := of[int(nb)]; ok && heirs[i].seat == int(nb) {
					beside = true
				}
			}
			if beside && pass == 0 {
				continue // two courts are not founded side by side while there is room
			}
			of[k] = len(heirs)
			heirs = append(heirs, heir{k, 0})
		}
	}
	if len(heirs) < 2 {
		return world.Event{}, false
	}
	// Each takes the land nearest its seat.
	queue := make([]int, len(heirs))
	for i, hr := range heirs {
		queue[i] = hr.seat
	}
	for i := 0; i < len(queue); i++ {
		for _, nb := range w.adj[queue[i]] {
			k := int(nb)
			if _, ok := of[k]; !ok && mine[k] {
				of[k] = of[queue[i]]
				queue = append(queue, k)
			}
		}
	}
	for _, k := range provs {
		if _, ok := of[k]; ok {
			continue
		}
		// Cut off from every seat: to the nearest as the crow flies.
		best, near := 0, math.Inf(1)
		for i, hr := range heirs {
			if d := w.km(w.cell[k], w.cell[hr.seat]); d < near {
				best, near = i, d
			}
		}
		of[k] = best
	}
	ids := make([]int, len(heirs))
	for i, hr := range heirs {
		if c := hr.country; c > 0 {
			ids[i] = c
			w.capital[c], w.born[c] = hr.seat, t
			w.lock[hr.seat], w.locked[hr.seat] = t, true
		} else {
			ids[i] = w.newPolity(hr.seat, 2*t, false)
		}
		touched[ids[i]] = true
	}
	for _, k := range provs {
		w.owner[k] = ids[of[k]]
	}
	// Its marches go with the land beside them.
	for _, k := range nodes {
		if k < w.n {
			continue
		}
		w.owner[k] = 0
		for _, nb := range w.adj[k] {
			if mine[int(nb)] {
				w.owner[k] = w.owner[nb]
				break
			}
		}
	}
	touched[b] = true
	text := w.Ref(b) + " fell apart into " + listNames(w.refs(ids), "other states") + "."
	return w.event(world.EventCollapse, text, was, append([]int{b}, ids...)...), true
}

// gather founds an empire: a state of the past brings two to four of its
// neighbours under it, those of its own culture first, and all of them end
// in the new realm.
func (w *writer) gather(t int, touched map[int]bool) (world.Event, bool) {
	held := w.holdings()
	ids := alive(held)
	free := func(id int) bool {
		p := w.h.Polities[id-1]
		return p.Country == 0 && !p.Empire && !touched[id] && len(w.provsOf(held[id])) > 0
	}
	weight := make([]float64, len(ids))
	total := 0.0
	for i, id := range ids {
		if free(id) && w.share(held[id]) < 2*bigShare {
			weight[i] = (w.people(held[id]) + 1) * w.purse(id)
		}
		total += weight[i]
	}
	if total == 0 {
		return world.Event{}, false
	}
	heart := ids[pickWeighted(w.r, weight, total)]
	members := []int{heart}
	in := map[int]bool{heart: true}
	want := 3 + w.r.IntN(3)
	culture := w.h.Polities[heart-1].Culture
	size := w.share(held[heart])
	for len(members) < want {
		var cand []int
		seen := map[int]bool{}
		for _, m := range members {
			for _, nb := range w.neighbours(held[m], m) {
				if !in[nb] && !seen[nb] && free(nb) && size+w.share(held[nb]) <= empireShare {
					seen[nb] = true
					cand = append(cand, nb)
				}
			}
		}
		if len(cand) == 0 {
			break
		}
		sort.Ints(cand)
		pick := cand[w.r.IntN(len(cand))]
		for _, c := range cand {
			if w.h.Polities[c-1].Culture == culture && w.r.Float64() < 0.6 {
				pick = c
				break
			}
		}
		in[pick] = true
		members = append(members, pick)
		size += w.share(held[pick])
	}
	if len(members) < 3 {
		return world.Event{}, false
	}
	seat := w.seat(heart, held[heart])
	empire := w.newPolity(seat, 2*t, true)
	for _, m := range members {
		for _, k := range held[m] {
			w.owner[k] = empire
		}
		touched[m] = true
	}
	touched[empire] = true
	text := w.Ref(heart) + " brought " + listNames(w.refs(members[1:]), "other states") + " under its rule and founded the " + w.name(empire) + "."
	return w.event(world.EventUnite, text, seat, append([]int{empire}, members...)...), true
}

// conquests lets states take a weaker neighbour whole: a state of the past,
// for a country of today never ends. The rich conquer more readily.
func (w *writer) conquests(touched map[int]bool) []world.Event {
	var events []world.Event
	held := w.holdings()
	ids := alive(held)
	w.r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	for _, a := range ids {
		draw, kin := w.r.Float64(), w.r.Float64()
		mine := w.provsOf(held[a])
		if touched[a] || len(mine) == 0 {
			continue
		}
		if draw >= conquestChance*w.turmoil*math.Min(1, float64(len(mine)+1)/conquestFull)*w.purse(a)*w.temper(a).War*w.press() {
			continue
		}
		var cand []int
		var weight []float64
		total := 0.0
		for _, b := range w.neighbours(held[a], a) {
			theirs := w.provsOf(held[b])
			if touched[b] || w.h.Polities[b-1].Country > 0 || len(theirs) == 0 || len(theirs) > len(mine) ||
				w.share(held[a])+w.share(held[b]) > maxShare {
				continue
			}
			// A people that is hard to shift is seldom the one that falls.
			yield := 1 / w.temper(b).Hold
			if w.tempers != nil && yield < 1 && w.r.Float64() > yield {
				continue
			}
			cand, weight = append(cand, b), append(weight, yield/float64(len(theirs)))
			total += yield / float64(len(theirs))
		}
		if len(cand) == 0 {
			continue
		}
		b := cand[pickWeighted(w.r, weight, total)]
		at := w.seat(b, held[b])
		for _, k := range held[b] {
			w.owner[k] = a
		}
		touched[a], touched[b] = true, true
		verb := "conquered"
		if raid := w.temper(a).Raid; raid != "" {
			verb = raid
		}
		text := w.Ref(a) + " " + verb + " " + w.ref(b) + "."
		if w.h.Polities[a-1].Culture == w.h.Polities[b-1].Culture && kin < 0.5 {
			text = w.Ref(a) + " took in " + w.ref(b) + "."
		}
		events = append(events, w.event(world.EventConquest, text, at, a, b))
		held = w.holdings()
	}
	return events
}

// breakaways lets a far part of a state go its own way.
func (w *writer) breakaways(t int, touched map[int]bool) []world.Event {
	var events []world.Event
	held := w.holdings()
	ids := alive(held)
	w.r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	for _, a := range ids {
		draw := w.r.Float64()
		provs := w.provsOf(held[a])
		if touched[a] || len(provs) < 3 || draw >= math.Min(0.9, splitChance*w.turmoil*(1+w.share(held[a])/bigShare)/w.press()) {
			continue
		}
		cand := w.outlying(a, held[a])
		if len(cand) == 0 {
			continue
		}
		start := cand[w.r.IntN(len(cand))]
		if w.tempers != nil {
			// The land of another kind of people than the state's is the
			// first to go its own way.
			weight := make([]float64, len(cand))
			total := 0.0
			for i, k := range cand {
				weight[i] = 1
				if !w.kin(a, k) {
					weight[i] = 3
				}
				total += weight[i]
			}
			start = cand[pickWeighted(w.r, weight, total)]
		}
		size := 1 + w.r.IntN(max(1, (len(provs)-1)/3))
		if ev, ok := w.breakAway(t, a, held[a], start, size, false, touched); ok {
			events = append(events, ev)
			held = w.holdings()
		}
	}
	return events
}

// outlying lists the provinces of state a that may leave it: those not yet
// its own for good, the farthest from its seat and the ones a step nearer.
func (w *writer) outlying(a int, nodes []int) []int {
	seat := w.seat(a, nodes)
	mine := map[int]bool{}
	for _, k := range nodes {
		mine[k] = true
	}
	steps := map[int]int{seat: 0}
	queue := []int{seat}
	for i := 0; i < len(queue); i++ {
		for _, b := range w.adj[queue[i]] {
			if _, ok := steps[int(b)]; !ok && mine[int(b)] {
				steps[int(b)] = steps[queue[i]] + 1
				queue = append(queue, int(b))
			}
		}
	}
	var cand []int
	far := 0
	for _, k := range nodes {
		if k >= w.n || k == seat || w.locked[k] {
			continue
		}
		s, ok := steps[k]
		if !ok {
			s = 1 << 20 // over the sea from the seat
		}
		if s > far {
			far = s
		}
		cand = append(cand, k)
	}
	out := cand[:0]
	for _, k := range cand {
		s, ok := steps[k]
		if !ok {
			s = 1 << 20
		}
		if s >= far-1 {
			out = append(out, k)
		}
	}
	return out
}

// breakAway parts up to size provinces around start from state a. Where
// that is the land of a country of today that does not stand yet, the
// country may be what breaks away: it rises early, in what will be its own,
// and at its capital if the state holds that, unless start is fixed.
func (w *writer) breakAway(t, a int, nodes []int, start, size int, fixed bool, touched map[int]bool) (world.Event, bool) {
	early := w.r.Float64() < 0.5
	seat := w.seat(a, nodes)
	if start >= w.n || start == seat || w.locked[start] {
		return world.Event{}, false
	}
	mine := map[int]bool{}
	for _, k := range nodes {
		mine[k] = true
	}
	c := w.dest[start]
	early = early && c != a && w.mayRise(c, t)
	if early && !fixed {
		if home := w.home[c]; mine[home] && !w.locked[home] && home != seat {
			start = home
		}
	}
	fits := func(k int) bool { return k < w.n && mine[k] && !w.locked[k] && k != seat && (!early || w.dest[k] == c) }
	chunk := []int{start}
	in := map[int]bool{start: true}
	for i := 0; i < len(chunk) && len(chunk) < size; i++ {
		for _, nb := range w.adj[chunk[i]] {
			if k := int(nb); fits(k) && !in[k] && len(chunk) < size {
				in[k] = true
				chunk = append(chunk, k)
			}
		}
	}
	b := c
	switch {
	case early:
		w.capital[c], w.born[c] = start, t
		w.lock[start], w.locked[start] = t, true
	case !w.room():
		return world.Event{}, false
	default:
		best := chunk[0]
		for _, k := range chunk {
			if w.folk[k] > w.folk[best] {
				best = k
			}
		}
		b = w.newPolity(best, 2*t+1, false)
	}
	for _, k := range chunk {
		w.owner[k] = b
	}
	touched[a], touched[b] = true, true
	return w.event(world.EventSplit, w.parting(b, a, chunk), w.capital[b], b, a), true
}

// push lets states reach into the wild: the state with the most land beside
// a march takes it, and holds it for a time that is fixed then and there.
func (w *writer) push(t, eras int) []world.Event {
	var events []world.Event
	for k := w.n; k < len(w.owner); k++ {
		draw, long := w.r.Float64(), w.r.Float64()
		if w.spent[k] || w.open[k] > t || t > eras-3 || draw >= marchChance*math.Min(1, 2*w.turmoil) {
			continue
		}
		count := map[int]int{}
		best := 0
		for _, nb := range w.adj[k] {
			o := w.owner[nb]
			if o == 0 || int(nb) >= w.n {
				continue
			}
			count[o]++
			if best == 0 || count[o] > count[best] || (count[o] == count[best] && o < best) {
				best = o
			}
		}
		if best == 0 {
			continue
		}
		w.owner[k], w.spent[k] = best, true
		w.lock[k] = min(eras, t+2+int(long*float64(max(1, eras/4))))
		events = append(events, w.event(world.EventSettle, w.Ref(best)+" pushed into the wild and held "+w.label[k]+" as a march.", k, best))
	}
	return events
}

// mend tidies the map after an era's changes. Land a state can no longer
// reach from its seat does not stay with it: it goes to the country it
// belongs to today if that borders it, a country that does not stand yet
// rises on it, or it becomes a state of its own. A march nobody borders any
// more is given up, and a country keeps what is its own for good wherever
// it lies.
func (w *writer) mend(t int) []world.Event {
	var events []world.Event
	held := w.holdings()
	for _, p := range alive(held) {
		nodes := held[p]
		if len(w.provsOf(nodes)) == 0 {
			for _, k := range nodes {
				w.owner[k] = 0
			}
			continue
		}
		seat := w.seat(p, nodes)
		for _, part := range w.pieces(nodes, seat)[1:] {
			provs := w.provsOf(part)
			if len(provs) == 0 {
				for _, k := range part {
					w.owner[k] = 0
				}
				continue
			}
			fixed, big := false, provs[0]
			for _, k := range provs {
				fixed = fixed || w.locked[k]
				if w.folk[k] > w.folk[big] {
					big = k
				}
			}
			if fixed {
				continue
			}
			c := w.dest[big]
			b := 0
			switch {
			case c != p && w.holds(c) && contains(w.neighbours(part, p), c):
				for _, k := range part {
					w.owner[k] = c
				}
				it := "it"
				if len(provs) > 1 {
					it = "them"
				}
				events = append(events, w.event(world.EventWar, w.Ref(c)+" took "+listNames(w.labels(provs), "other towns")+" from "+w.ref(p)+
					", which could no longer reach "+it+".", big, c, p))
				continue
			case c != p && w.mayRise(c, t):
				b = c
				at := big
				if contains(part, w.home[c]) {
					at = w.home[c]
				}
				w.capital[c], w.born[c] = at, t
				w.lock[at], w.locked[at] = t, true
			case w.room():
				b = w.newPolity(big, 2*t+1, false)
			default:
				continue
			}
			for _, k := range part {
				w.owner[k] = b
			}
			events = append(events, w.event(world.EventSplit, w.parting(b, p, provs), w.capital[b], b, p))
		}
	}
	return events
}
