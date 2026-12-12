package lore

import (
	"planet/internal/world"
)

// standing is how one state stood in one era.
type standing struct {
	provinces int
	people    float64
	seat      int // the province of its capital, -1 for none
	// gained and lost count the provinces it took and gave up since the
	// era before.
	gained, lost int
}

// annals is the history read era by era: how every state stood in each.
type annals struct {
	h  *world.History
	at []map[int]*standing // by era, by polity id
	// eraOf finds the era of a count of years ago.
	eraOf map[int]int
}

func newAnnals(h *world.History) *annals {
	a := &annals{h: h, at: make([]map[int]*standing, len(h.Eras)), eraOf: map[int]int{}}
	for e := range h.Eras {
		era := &h.Eras[e]
		a.eraOf[era.YearsAgo] = e
		a.at[e] = map[int]*standing{}
		for _, st := range era.States {
			a.at[e][st.Polity] = &standing{provinces: st.Provinces, people: st.People, seat: st.Capital}
		}
		if e == 0 {
			continue
		}
		before := h.Eras[e-1].Owner
		for k, o := range era.Owner {
			if k >= len(before) || before[k] == o {
				continue
			}
			if s := a.at[e][o]; s != nil {
				s.gained++
			}
			if s := a.at[e][before[k]]; s != nil {
				s.lost++
			}
		}
	}
	return a
}

// of is how a state stood in an era; nil when it held nothing then.
func (a *annals) of(era, polity int) *standing {
	if era < 0 || era >= len(a.at) {
		return nil
	}
	return a.at[era][polity]
}

// era is the era nearest a count of years ago.
func (a *annals) era(yearsAgo int) int {
	if e, ok := a.eraOf[yearsAgo]; ok {
		return e
	}
	best, gap := 0, -1
	for e := range a.h.Eras {
		d := a.h.Eras[e].YearsAgo - yearsAgo
		if d < 0 {
			d = -d
		}
		if gap < 0 || d < gap {
			best, gap = e, d
		}
	}
	return best
}

// years is how long ago an era was.
func (a *annals) years(era int) int {
	if era < 0 {
		era = 0
	}
	if era >= len(a.h.Eras) {
		return 0
	}
	return a.h.Eras[era].YearsAgo
}

// owner is who held a province in an era, 0 for no one.
func (a *annals) owner(era, province int) int {
	if era < 0 || era >= len(a.h.Eras) || province < 0 || province >= len(a.h.Eras[era].Owner) {
		return 0
	}
	return a.h.Eras[era].Owner[province]
}

// reignAt is who ruled a state in an era; nil for no one known.
func (a *annals) reignAt(polity, era int) *world.Reign {
	if polity < 1 || polity > len(a.h.Reigns) {
		return nil
	}
	y := a.years(era)
	rs := a.h.Reigns[polity-1]
	for i := range rs {
		if rs[i].FromYearsAgo >= y && rs[i].ToYearsAgo <= y {
			return &rs[i]
		}
	}
	return nil
}

// reignEnded is the ruler of a state whose reign ended in the step before
// an era; nil when none did.
func (a *annals) reignEnded(polity, era int) *world.Reign {
	if polity < 1 || polity > len(a.h.Reigns) || era < 1 {
		return nil
	}
	lo, hi := a.years(era), a.years(era-1)
	rs := a.h.Reigns[polity-1]
	for i := range rs {
		if i+1 < len(rs) && rs[i].ToYearsAgo >= lo && rs[i].ToYearsAgo < hi {
			return &rs[i]
		}
	}
	return nil
}
