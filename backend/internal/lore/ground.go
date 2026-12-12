package lore

import (
	"sort"

	"planet/internal/grid"
	"planet/internal/world"
)

// ground is the lie of the provinces: which border which, which touch the
// sea, and what lies under them.
type ground struct {
	next    [][]int // the provinces each province borders
	coastal []bool
	// ore, coal and salt say whether a province has a deposit of each.
	ore, coal, salt []bool
}

func newGround(h *world.History, co *world.Countries) *ground {
	n := len(h.Provinces)
	gr := &ground{next: make([][]int, n), coastal: make([]bool, n), ore: make([]bool, n), coal: make([]bool, n), salt: make([]bool, n)}
	g := grid.Get(h.Level)
	if len(h.Province) != g.N {
		return gr
	}
	seen := make([]map[int]bool, n)
	for c, p := range h.Province {
		if p < 0 || int(p) >= n {
			continue
		}
		for _, nb := range g.Neighbors(c) {
			q := h.Province[nb]
			switch {
			case q == world.ProvinceWater:
				gr.coastal[p] = true
			case q >= 0 && q != p && int(q) < n:
				if seen[p] == nil {
					seen[p] = map[int]bool{}
				}
				seen[p][int(q)] = true
			}
		}
	}
	for p, set := range seen {
		for q := range set {
			gr.next[p] = append(gr.next[p], q)
		}
		sort.Ints(gr.next[p])
	}
	for _, d := range co.Deposits {
		if d.Cell < 0 || int(d.Cell) >= len(h.Province) {
			continue
		}
		p := h.Province[d.Cell]
		if p < 0 || int(p) >= n {
			continue
		}
		switch d.Kind {
		case "ore":
			gr.ore[p] = true
		case "coal":
			gr.coal[p] = true
		case "salt":
			gr.salt[p] = true
		}
	}
	return gr
}

// lands is what a state held in an era, read off the provinces.
type lands struct {
	provinces []int
	coast     int // how many of them touch the sea
	ore       bool
	coal      bool
	// next are the states it bordered, in the order of their ids.
	next []int
}

// landsOf is what every state held in an era, by polity id.
func (l *Lore) landsOf(era int) map[int]*lands {
	out := map[int]*lands{}
	owner := l.in.History.Eras[era].Owner
	for k, o := range owner {
		if o == 0 || k >= len(l.gr.coastal) {
			continue
		}
		ld := out[o]
		if ld == nil {
			ld = &lands{}
			out[o] = ld
		}
		ld.provinces = append(ld.provinces, k)
		if l.gr.coastal[k] {
			ld.coast++
		}
		ld.ore = ld.ore || l.gr.ore[k]
		ld.coal = ld.coal || l.gr.coal[k]
	}
	for o, ld := range out {
		set := map[int]bool{}
		for _, k := range ld.provinces {
			for _, q := range l.gr.next[k] {
				if other := owner[q]; other != 0 && other != o {
					set[other] = true
				}
			}
		}
		for other := range set {
			ld.next = append(ld.next, other)
		}
		sort.Ints(ld.next)
	}
	return out
}

// seatOf is where a state's court sat in an era: its province, and where
// that lies; false for a state without one.
func (l *Lore) seatOf(era, polity int) (world.Province, bool) {
	st := l.an.of(era, polity)
	if st == nil || st.seat < 0 || st.seat >= len(l.in.History.Provinces) {
		return world.Province{}, false
	}
	return l.in.History.Provinces[st.seat], true
}

// alive is the states that held land in an era, in the order of their ids.
func (l *Lore) alive(era int) []int {
	var out []int
	for p := range l.an.at[era] {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}
