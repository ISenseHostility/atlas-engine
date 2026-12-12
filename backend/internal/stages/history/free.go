package history

import (
	"math"
	"sort"

	"planet/internal/stages/countries"
	"planet/internal/world"
)

// A history with an open ending. Nothing is laid down before the first
// state rises: the states settle, conquer, break apart and gather as they
// will, to the last era, and those that hold land then are the countries of
// today. The map of today is drawn again from them (see Today), so the
// history is not fitted to the map but the map to the history.

// temper is how the people of a polity bears itself: evenly, where nothing
// is told of it.
func (w *writer) temper(polity int) Temper {
	even := Temper{War: 1, Hold: 1}
	if w.tempers == nil || polity < 1 || polity > len(w.h.Polities) {
		return even
	}
	c := w.h.Polities[polity-1].Culture
	if c < 0 || c >= len(w.tempers) {
		return even
	}
	t := w.tempers[c]
	if t.War <= 0 {
		t.War = 1
	}
	if t.Hold <= 0 {
		t.Hold = 1
	}
	return t
}

// kin reports whether the people of a province is of the race of a polity.
func (w *writer) kin(polity, province int) bool {
	a, b := w.h.Polities[polity-1].Culture, w.culture[province]
	if a == b {
		return true
	}
	if a < 0 || b < 0 || a >= len(w.tempers) || b >= len(w.tempers) {
		return false
	}
	return w.tempers[a].Race != "" && w.tempers[a].Race == w.tempers[b].Race
}

// fill gives the land no state holds at the end to the state with the most
// land beside it, so that the map of today has no hole the history left.
func (w *writer) fill() {
	for pass := 0; pass < 4; pass++ {
		left := false
		for k := 0; k < w.n; k++ {
			if w.owner[k] != 0 {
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
			switch {
			case best != 0:
				w.owner[k] = best
			case pass == 3 && w.room():
				w.owner[k] = w.newPolity(k, 2*w.now+1, false)
			default:
				left = true
			}
		}
		if !left {
			break
		}
	}
}

// conclude ends an open history: every state that holds land in the last
// era is a country of today. They are numbered by where they sit, in the
// order of the towns, so the same history always gives the same countries.
func (w *writer) conclude() {
	if !w.free || len(w.h.Eras) == 0 {
		return
	}
	last := len(w.h.Eras) - 1
	owner := w.h.Eras[last].Owner
	ids := alive(w.holdingsOf(owner))
	seat := func(id int) int {
		if s, ok := w.seatOf[last][id]; ok {
			return s
		}
		return w.n
	}
	sort.SliceStable(ids, func(i, j int) bool { return seat(ids[i]) < seat(ids[j]) })
	if len(ids) > world.MaxCountries {
		ids = ids[:world.MaxCountries]
	}
	// A country of today bears the number of its polity, as it does when
	// the map is drawn first: the states that last are numbered first, and
	// everything that names a polity follows.
	n := len(w.h.Polities)
	to := make([]int, n+1) // old id to new
	for i, id := range ids {
		to[id] = i + 1
	}
	next := len(ids)
	for id := 1; id <= n; id++ {
		if to[id] == 0 {
			next++
			to[id] = next
		}
	}
	polities := make([]world.Polity, n)
	home, capital, born := make([]int, n+1), make([]int, n+1), make([]int, n+1)
	home[0], capital[0] = -1, -1
	for id := 1; id <= n; id++ {
		p := w.h.Polities[id-1]
		p.ID = to[id]
		if to[id] <= len(ids) {
			p.Country = to[id]
		}
		polities[to[id]-1] = p
		home[to[id]], capital[to[id]], born[to[id]] = w.home[id], w.capital[id], w.born[id]
	}
	w.h.Polities, w.home, w.capital, w.born = polities, home, capital, born
	swap := func(list []int) {
		for i, o := range list {
			if o > 0 && o <= n {
				list[i] = to[o]
			}
		}
	}
	swap(w.owner)
	swap(w.start)
	for e := range w.h.Eras {
		swap(w.hist[e])
		swap(w.h.Eras[e].Owner)
		seats := make(map[int]int, len(w.seatOf[e]))
		for id, s := range w.seatOf[e] {
			seats[to[id]] = s
		}
		w.seatOf[e] = seats
		for i := range w.h.Eras[e].Events {
			// A copy: two events may have been handed one list.
			named := append([]int(nil), w.h.Eras[e].Events[i].Polities...)
			swap(named)
			w.h.Eras[e].Events[i].Polities = named
		}
	}
	for i := range w.h.Disasters {
		d := &w.h.Disasters[i]
		if d.Polity > 0 && d.Polity <= n {
			d.Polity = to[d.Polity]
		}
		if d.Other > 0 && d.Other <= n {
			d.Other = to[d.Other]
		}
	}
	for k := range w.h.Provinces {
		w.h.Provinces[k].Country = 0
		if o := w.h.Eras[last].Owner[k]; o > 0 {
			w.h.Provinces[k].Country = w.h.Polities[o-1].Country
		}
	}
}

// Today is the map an open history ended on, for the countries stage to
// draw again: who holds each cell, and where each country sits and what it
// is called. ok is false for a history whose ending was laid down, or one
// that left no state standing.
func (p *Played) Today() (f countries.Final, ok bool) {
	h := p.w.h
	if !h.Free || len(h.Eras) == 0 {
		return f, false
	}
	last := h.Eras[len(h.Eras)-1]
	n := 0
	for _, p := range h.Polities {
		n = max(n, p.Country)
	}
	if n == 0 {
		return f, false
	}
	f.Seats, f.Names = make([]int32, n), make([]string, n)
	for i := range f.Seats {
		f.Seats[i] = -1
	}
	for id, seat := range p.w.seatOf[len(h.Eras)-1] {
		st := h.Polities[id-1]
		if st.Country < 1 || seat < 0 || seat >= len(h.Provinces) {
			continue
		}
		f.Seats[st.Country-1], f.Names[st.Country-1] = h.Provinces[seat].Town, st.Name
	}
	for _, s := range f.Seats {
		if s < 0 {
			return f, false
		}
	}
	f.Country = make([]uint8, len(h.Province))
	for i, k := range h.Province {
		switch {
		case k == world.ProvinceWater:
			f.Country[i] = world.CountryWater
		case k < 0 || last.Owner[k] == 0:
			f.Country[i] = world.CountryUnclaimed
		default:
			f.Country[i] = uint8(h.Polities[last.Owner[k]-1].Country)
			if f.Country[i] == 0 {
				f.Country[i] = world.CountryUnclaimed
			}
		}
	}
	return f, true
}

// press is how crowded the map is against the number of states an open
// history aims to end with: over 1 with more states than that, under 1 with
// fewer, and 1 when nothing is aimed for. Conquest goes with it and breaking
// away against it, so the map neither gathers into a few great states nor
// crumbles into towns.
func (w *writer) press() float64 {
	if !w.free || w.target <= 0 {
		return 1
	}
	seen := map[int]bool{}
	for _, o := range w.owner[:w.n] {
		if o > 0 {
			seen[o] = true
		}
	}
	f := float64(len(seen)) / float64(w.target)
	return min(3, max(1.0/3, f*f))
}

// recount counts the people of every province again on the map of today,
// and gives the states still standing the colours of their countries.
func (w *writer) recount() {
	co, g, h := w.co, w.g, w.h
	if len(co.Density) == g.N {
		people := make([]float64, len(h.Provinces))
		for i := 0; i < g.N; i++ {
			if k := h.Province[i]; k >= 0 {
				people[k] += float64(co.Density[i]) * float64(g.Area[i]) * co.RadiusKm * co.RadiusKm
			}
		}
		for k := range h.Provinces {
			h.Provinces[k].People = math.Round(people[k])
		}
	}
	for k := range h.Polities {
		if c := h.Polities[k].Country; c >= 1 && c <= len(co.Table) {
			h.Polities[k].Color = co.Table[c-1].Color
		}
	}
}
