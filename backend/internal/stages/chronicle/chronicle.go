// Package chronicle is the last stage: it ties the history to the map of the
// present. Where each of today's countries comes from, what every town has
// been through, the disasters that struck and the ruins they and the fallen
// states left, the faiths' holy places and the ways the pilgrims take to
// them, and the names each people gives the months.
//
// It adds to the history and changes none of it: the eras, their states and
// their events stay as the history stage wrote them. A disaster is laid
// where the land is dangerous (the nature stage's hazards) and, where it
// can be, in the years before a state the history already brings down, so
// the two read as one story.
package chronicle

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string { return "chronicle" }

// Version also seeds the stage's random stream: bumping it rewrites every
// chronicle.
func (Stage) Version() int        { return 1 }
func (Stage) Deps() []string      { return []string{"countries", "nature", "trade", "history", "faiths"} }
func (Stage) ParamKeys() []string { return []string{"disasters"} }

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	out := Write(in.Get("countries").(*world.Countries), in.Get("nature").(*world.Nature), in.Get("trade").(*world.Trade),
		in.Get("history").(*world.History), in.Get("faiths").(*world.Faiths), p.Disasters, r)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(1, "done")
	return out, nil
}

// writer holds the chronicle while it is written.
type writer struct {
	co  *world.Countries
	na  *world.Nature
	tr  *world.Trade
	h   *world.History
	fa  *world.Faiths
	g   *grid.Grid
	r   *rand.Rand
	out *world.Chronicle

	names *countries.StateNamer
	last  int   // the present era
	site  []int // the route finder's site of each province's town, -1 for none
	land  float64
	// towns are the cells a town stands on, so no ruin is put on one.
	towns map[int32]bool
}

// Write writes the chronicle of a finished world. disasters, 0…1, is how
// often calamity strikes.
func Write(co *world.Countries, na *world.Nature, tr *world.Trade, h *world.History, fa *world.Faiths,
	disasters float64, r *rand.Rand) *world.Chronicle {
	w := &writer{co: co, na: na, tr: tr, h: h, fa: fa, g: grid.Get(co.Level), r: r, last: len(h.Eras) - 1,
		out: &world.Chronicle{Level: co.Level, Lineage: []world.Lineage{}, Towns: []world.TownPast{}, Disasters: []world.Disaster{},
			Ruins: []world.Ruin{}, Holy: []world.HolyPlace{}, Routes: []world.PilgrimRoute{}, Months: []world.CultureMonths{}, Tides: []world.PortTide{}}}
	w.names = countries.NewStateNamer(co, r.Uint64())
	w.towns = map[int32]bool{}
	bySite := map[int32]int{}
	for k, c := range co.Table {
		bySite[c.Capital] = k
	}
	for k, c := range co.Cities {
		if _, ok := bySite[c.Cell]; !ok {
			bySite[c.Cell] = len(co.Table) + k
		}
	}
	w.site = make([]int, len(h.Provinces))
	for k, p := range h.Provinces {
		w.land += p.AreaKm2
		w.towns[p.Town] = true
		w.site[k] = -1
		if s, ok := bySite[p.Town]; ok {
			w.site[k] = s
		}
	}
	w.townPasts()
	w.lineages()
	w.seatRuins()
	w.disasters(disasters)
	w.holyPlaces()
	w.finishTowns()
	w.months()
	w.tides()
	w.stats()
	return w.out
}

// ---- words ------------------------------------------------------------------------

// ref is how a sentence names a polity: "Velmora", or "the Empire of Senar".
func (w *writer) ref(id int) string {
	if id < 1 || id > len(w.h.Polities) {
		return "no state"
	}
	p := w.h.Polities[id-1]
	if p.Empire {
		return "the " + p.Name
	}
	return p.Name
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// whole writes a count with commas: 1,250.
func whole(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func ago(years int) string {
	switch {
	case years <= 0:
		return "within living memory"
	case years == 1:
		return "a year ago"
	}
	return whole(years) + " years ago"
}

// list is "A", "A and B", "A, B and C", and past most names "A, B and 3 others".
func list(names []string, most int) string {
	if len(names) > most {
		names = append(append([]string(nil), names[:most-1]...), fmt.Sprintf("%d others", len(names)-most+1))
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func contains(ids []int, id int) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

func (w *writer) yearsAgo(era int) int {
	if era < 0 {
		era = 0
	}
	if era > w.last {
		return 0
	}
	return w.h.Eras[era].YearsAgo
}

// ---- towns ------------------------------------------------------------------------

// holders are the states that held a province, the oldest first.
func (w *writer) holders(k int) []world.Holder {
	out := []world.Holder{}
	prev := -2 // the last era the last of them held it
	for e := 0; e <= w.last; e++ {
		id := w.h.Eras[e].Owner[k]
		if id < 1 || id > len(w.h.Polities) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Polity == id && prev == e-1 {
			out[n-1].ToYearsAgo = w.yearsAgo(e)
		} else {
			out = append(out, world.Holder{Polity: id, Name: w.h.Polities[id-1].Name, FromYearsAgo: w.yearsAgo(e), ToYearsAgo: w.yearsAgo(e)})
		}
		prev = e
	}
	return out
}

// townPasts starts the past of every town: when it was founded, who held
// it, and which fallen states sat there.
func (w *writer) townPasts() {
	h := w.h
	seats := make([][]string, len(h.Provinces))
	seen := map[[2]int]bool{}
	for _, era := range h.Eras {
		for _, s := range era.States {
			if s.Polity < 1 || s.Polity > len(h.Polities) || s.Capital < 0 || s.Capital >= len(seats) {
				continue
			}
			if p := h.Polities[s.Polity-1]; p.Country == 0 && !seen[[2]int{s.Polity, s.Capital}] {
				seen[[2]int{s.Polity, s.Capital}] = true
				seats[s.Capital] = append(seats[s.Capital], w.ref(s.Polity))
			}
		}
	}
	w.out.Towns = make([]world.TownPast, len(h.Provinces))
	for k, p := range h.Provinces {
		settled := min(max(p.Settled, 0), w.last)
		w.out.Towns[k] = world.TownPast{Name: p.Name, Lon: p.Lon, Lat: p.Lat, Country: p.Country,
			FoundedYearsAgo: w.yearsAgo(settled), Ancient: settled == 0 && w.last > 0,
			Holders: w.holders(k), SeatOf: seats[k]}
	}
}

// finishTowns words every town's past, once the disasters and the holy
// places are known.
func (w *writer) finishTowns() {
	for k := range w.out.Towns {
		t := &w.out.Towns[k]
		if w.last == 0 {
			continue
		}
		var s []string
		first := "no state"
		if len(t.Holders) > 0 {
			first = w.ref(t.Holders[0].Polity)
		}
		switch {
		case t.Ancient:
			s = append(s, fmt.Sprintf("%s stood when the chronicle begins, %s, under %s.", t.Name, ago(t.FoundedYearsAgo), first))
		case t.FoundedYearsAgo > 0:
			s = append(s, fmt.Sprintf("%s was founded about %s under %s.", t.Name, ago(t.FoundedYearsAgo), first))
		default:
			s = append(s, fmt.Sprintf("%s is a new town of %s.", t.Name, first))
		}
		if n := len(t.Holders) - 1; n > 0 {
			names := make([]string, 0, n)
			for _, hd := range t.Holders[1:] {
				names = append(names, w.ref(hd.Polity))
			}
			times := fmt.Sprintf("%d times", n)
			switch n {
			case 1:
				times = "once"
			case 2:
				times = "twice"
			}
			s = append(s, fmt.Sprintf("It has changed hands %s: to %s.", times, list(names, 5)))
		} else if !t.Ancient || len(t.Holders) == 1 {
			s = append(s, "It has never changed hands.")
		}
		if len(t.SeatOf) > 0 {
			s = append(s, fmt.Sprintf("It was the seat of %s.", list(t.SeatOf, 4)))
		}
		for _, d := range t.Disasters {
			s = append(s, w.out.Disasters[d].Text)
		}
		if t.Holy > 0 && t.Holy <= len(w.fa.Faiths) {
			s = append(s, fmt.Sprintf("It is the holy city of %s.", w.fa.Faiths[t.Holy-1].Name))
		}
		t.Text = strings.Join(s, " ")
		t.Storied = float64(len(t.Holders)-1) + 2*float64(len(t.SeatOf)) + 1.5*float64(len(t.Disasters))
		if t.Holy > 0 {
			t.Storied += 3
		}
	}
}

// ---- countries --------------------------------------------------------------------

// lineages tells where each of today's countries comes from. Polity k of
// the history is country k + 1.
func (w *writer) lineages() {
	h := w.h
	capital := map[int32]int{}
	for k, p := range h.Provinces {
		capital[p.Town] = k
	}
	w.out.Lineage = make([]world.Lineage, len(w.co.Table))
	for i, c := range w.co.Table {
		l := world.Lineage{Country: c.ID, Origin: world.OriginDawn, Seat: []world.Holder{}, Rulers: []string{}, Events: []world.LineageEvent{}}
		id := c.ID
		if id < 1 || id > len(h.Polities) || w.last == 0 {
			w.out.Lineage[i] = l
			continue
		}
		p := h.Polities[id-1]
		from := min(max(p.From, 0), w.last)
		l.FoundedYearsAgo = w.yearsAgo(from)
		if from > 0 {
			l.Origin = world.OriginRise
		}
		for _, ev := range h.Eras[from].Events {
			switch {
			case ev.Kind == world.EventSplit && len(ev.Polities) >= 2 && ev.Polities[0] == id:
				l.Origin, l.Parent = world.OriginSplit, ev.Polities[1]
			case ev.Kind == world.EventCollapse && len(ev.Polities) >= 2 && contains(ev.Polities[1:], id):
				l.Origin, l.Parent = world.OriginCollapse, ev.Polities[0]
			}
		}
		if l.Parent > 0 {
			l.ParentName = h.Polities[l.Parent-1].Name
		}
		seat, hasSeat := capital[c.Capital]
		if hasSeat {
			l.Seat = w.holders(seat)
		}
		// How much of the land it held, era by era, and who else held what
		// is its land today.
		others := map[int]float64{}
		for e := 0; e <= w.last; e++ {
			area := 0.0
			for k, o := range h.Eras[e].Owner {
				if o == id {
					area += h.Provinces[k].AreaKm2
				} else if o != 0 && h.Provinces[k].Country == id {
					others[o] += h.Provinces[k].AreaKm2
				}
			}
			pct := 100 * area / math.Max(w.land, 1)
			if pct > l.PeakPct {
				l.PeakPct, l.PeakYearsAgo = pct, w.yearsAgo(e)
			}
			if e == w.last {
				l.NowPct = pct
			}
		}
		ids := make([]int, 0, len(others))
		for o := range others {
			ids = append(ids, o)
		}
		sort.Slice(ids, func(a, b int) bool {
			if others[ids[a]] != others[ids[b]] {
				return others[ids[a]] > others[ids[b]]
			}
			return ids[a] < ids[b]
		})
		for _, o := range ids[:min(len(ids), 5)] {
			l.Rulers = append(l.Rulers, w.ref(o))
		}
		for e := 1; e <= w.last; e++ {
			for _, ev := range h.Eras[e].Events {
				if contains(ev.Polities, id) {
					l.Events = append(l.Events, world.LineageEvent{Era: e, YearsAgo: w.yearsAgo(e), Kind: ev.Kind, Text: ev.Text, Lon: ev.Lon, Lat: ev.Lat})
				}
			}
		}
		l.PeakPct, l.NowPct = math.Round(l.PeakPct*100)/100, math.Round(l.NowPct*100)/100

		// In words.
		var s []string
		switch l.Origin {
		case world.OriginDawn:
			s = append(s, fmt.Sprintf("%s is one of the first states: it has stood for all %s years of the chronicle.", c.Name, whole(w.yearsAgo(0))))
		case world.OriginSplit:
			s = append(s, fmt.Sprintf("%s broke away from %s %s.", c.Name, w.ref(l.Parent), ago(l.FoundedYearsAgo)))
		case world.OriginCollapse:
			s = append(s, fmt.Sprintf("%s came out of the fall of %s %s.", c.Name, w.ref(l.Parent), ago(l.FoundedYearsAgo)))
		default:
			s = append(s, fmt.Sprintf("%s rose %s on land no state held.", c.Name, ago(l.FoundedYearsAgo)))
		}
		var before []string
		for _, hd := range l.Seat {
			switch {
			case hd.Polity == id:
			case hd.FromYearsAgo == hd.ToYearsAgo:
				before = append(before, fmt.Sprintf("%s (about %s)", w.ref(hd.Polity), ago(hd.FromYearsAgo)))
			default:
				before = append(before, fmt.Sprintf("%s (%s to %s years ago)", w.ref(hd.Polity), whole(hd.FromYearsAgo), whole(hd.ToYearsAgo)))
			}
		}
		if len(before) > 0 {
			s = append(s, fmt.Sprintf("Its capital %s was held before by %s.", c.CapitalName, list(before, 4)))
		} else if hasSeat && len(l.Seat) > 0 && l.Origin != world.OriginDawn {
			s = append(s, fmt.Sprintf("No other state has ever held its capital %s.", c.CapitalName))
		}
		switch {
		case l.PeakYearsAgo > 0 && l.PeakPct > 1.25*l.NowPct && l.NowPct > 0:
			s = append(s, fmt.Sprintf("At its height, %s, it held %.1f times the land it holds today.", ago(l.PeakYearsAgo), l.PeakPct/l.NowPct))
		case l.FoundedYearsAgo > 0:
			s = append(s, "It has never held more land than it does today.")
		}
		l.Text = strings.Join(s, " ")
		w.out.Lineage[i] = l
	}
}

// ---- ruins ------------------------------------------------------------------------

// The most courts of fallen states that are remembered as ruins, and how
// many eras a state that was no empire must have lasted for one.
const (
	maxSeatRuins = 14
	ruinEras     = 3
)

// beside is a land cell a little way from a town that no town stands on, or
// -1: where the old walls are.
func (w *writer) beside(town int32) int32 {
	seen := map[int32]bool{town: true}
	ring := []int32{town}
	best, far := int32(-1), -1.0
	for d := 0; d < 3 && len(ring) > 0; d++ {
		var next []int32
		for _, i := range ring {
			for _, j := range w.g.Neighbors(int(i)) {
				if seen[j] || w.co.Country[j] == world.CountryWater {
					continue
				}
				seen[j] = true
				next = append(next, j)
				if w.towns[j] {
					continue
				}
				if dist := geo.Dist(w.g.Pos[town], w.g.Pos[j]); dist > far || (dist == far && j < best) {
					best, far = j, dist
				}
			}
		}
		ring = next
	}
	return best
}

func (w *writer) ruin(kind, name string, cell int32, province, yearsAgo int, note string) int {
	lon, lat := geo.LonLat(w.g.Pos[cell])
	deg := 180 / math.Pi
	w.towns[cell] = true
	w.out.Ruins = append(w.out.Ruins, world.Ruin{Kind: kind, Name: name, Cell: cell, Lon: lon * deg, Lat: lat * deg,
		Province: province, YearsAgo: yearsAgo, Note: note})
	return len(w.out.Ruins) - 1
}

// seatRuins leaves a ruin where the greatest of the fallen states held court.
func (w *writer) seatRuins() {
	h := w.h
	type fallen struct {
		id, seat int
		weight   float64
	}
	var cand []fallen
	for _, p := range h.Polities {
		if p.Country != 0 || p.To >= w.last || p.To < 0 {
			continue
		}
		lasted := p.To - p.From + 1
		if !p.Empire && lasted < ruinEras {
			continue
		}
		seat := -1
		for _, s := range h.Eras[min(p.To, w.last)].States {
			if s.Polity == p.ID {
				seat = s.Capital
			}
		}
		if seat < 0 || seat >= len(h.Provinces) {
			continue
		}
		weight := float64(lasted)
		if p.Empire {
			weight += 6
		}
		cand = append(cand, fallen{p.ID, seat, weight})
	}
	sort.SliceStable(cand, func(a, b int) bool { return cand[a].weight > cand[b].weight })
	for _, f := range cand[:min(len(cand), maxSeatRuins)] {
		p := h.Polities[f.id-1]
		town := h.Provinces[f.seat]
		cell := w.beside(town.Town)
		if cell < 0 {
			continue
		}
		name := w.names.Place(p.Culture, 31, cell)
		left := w.yearsAgo(p.To + 1)
		what := "court"
		if p.Empire {
			what = "palace"
		}
		w.ruin(world.RuinSeat, name, cell, f.seat, left, fmt.Sprintf("The %s of %s near %s, empty since the state fell about %s.", what, w.ref(f.id), town.Name, ago(left)))
	}
}

// ---- the months and the tides -----------------------------------------------------

// months names the months in every people's language.
func (w *writer) months() {
	c := w.na.Calendar
	n := max(1, c.Months)
	if len(w.co.Languages) == 0 {
		return
	}
	if len(w.co.Cultures) == 0 {
		w.out.Months = append(w.out.Months, world.CultureMonths{Culture: 0, Names: countries.MonthNames(w.co.Languages[0], n, false, len(c.Moons) > 0, 1)})
		return
	}
	for _, cu := range w.co.Cultures {
		if cu.ID < 1 || cu.ID > len(w.co.Languages) {
			continue
		}
		w.out.Months = append(w.out.Months, world.CultureMonths{Culture: cu.ID,
			Names: countries.MonthNames(w.co.Languages[cu.ID-1], n, cu.Lat < 0, len(c.Moons) > 0, uint64(cu.Hearth)+1)})
	}
}

// maxPortTides is how many harbours the chronicle lists the tide of.
const maxPortTides = 12

// tides lists the harbours with the highest tides.
func (w *writer) tides() {
	if len(w.na.Tide) == 0 {
		return
	}
	var all []world.PortTide
	for _, p := range w.co.Ports {
		if int(p.Cell) >= len(w.na.Tide) {
			continue
		}
		name := ""
		if p.Site < len(w.co.Table) {
			name = w.co.Table[p.Site].CapitalName
		} else if k := p.Site - len(w.co.Table); k < len(w.co.Cities) {
			name = w.co.Cities[k].Name
		}
		if m := float64(w.na.Tide[p.Cell]); m > 0 && name != "" {
			all = append(all, world.PortTide{Site: p.Site, Name: name, Lon: p.Lon, Lat: p.Lat, RangeM: math.Round(m*10) / 10})
		}
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].RangeM > all[b].RangeM })
	w.out.Tides = append(w.out.Tides, all[:min(len(all), maxPortTides)]...)
}

// ---- stats ------------------------------------------------------------------------

func (w *writer) stats() {
	st := &w.out.Stats
	st.Disasters = map[string]int{}
	for _, kind := range world.DisasterKinds {
		st.Disasters[kind] = 0
	}
	for _, d := range w.out.Disasters {
		st.Disasters[d.Kind]++
	}
	st.Ruins, st.Holy, st.Routes = len(w.out.Ruins), len(w.out.Holy), len(w.out.Routes)
	for _, t := range w.out.Towns {
		if n := len(t.Holders) - 1; n > st.MostTakenTimes {
			st.MostTaken, st.MostTakenTimes = t.Name, n
		}
	}
	for i, l := range w.out.Lineage {
		if l.FoundedYearsAgo > st.OldestYears {
			st.Oldest, st.OldestYears = w.co.Table[i].Name, l.FoundedYearsAgo
		}
	}
}
