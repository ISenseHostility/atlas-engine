package history

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"planet/internal/geo"
	"planet/internal/world"
)

// What the land does to the history: the rich conquer more, states fight
// over the deposits in the ground, trading states found colonies over the
// sea that later go their own way, mining towns stand until the seams give
// out, and a calamity can weaken a state enough to bring it down.

const (
	// Per era and at full turmoil: the chance that a province with a rich
	// deposit was taken in that era from a neighbour.
	warChance = 0.09
	// Per era and at full turmoil: the chance that a small state by the sea
	// was until then the colony of a trading state across the water. A
	// colony has at most colonyMost provinces.
	colonyChance, colonyMost = 0.22, 3
	// A rich state conquers this many times as readily as the average at
	// most, a poor one at least this.
	purseLow, purseHigh = 0.7, 1.6

	// Mining towns of the past: this share of the provinces had one, at most
	// maxMines; none in a history shorter than mineEras. Ground at least
	// mineFloor rich was worth a mine.
	mineShare, maxMines, mineEras, mineFloor = 0.07, 20, 8, 0.3
	streamMine                               = 44

	// A hazard below this at a town never becomes a disaster there.
	hazardFloor = 0.25
	// A disaster at least this severe may bring a change on the state it
	// struck, this often at a turmoil of a half or more.
	fallSeverity, fallChance = 0.5, 0.6
	// A plague or a famine reaches towns within this far, km, at its worst.
	spreadKm = 2500.0
)

// How often each kind of disaster strikes somewhere in the world in one
// era, with the setting at 1.
var disasterChance = map[string]float64{
	world.DisasterEruption: 0.30, world.DisasterEarthquake: 0.45, world.DisasterFlood: 0.45,
	world.DisasterStorm: 0.40, world.DisasterPlague: 0.35, world.DisasterFamine: 0.35,
}

// ground reads what the history needs of the land: each town's site, the
// wealth of its country, its deposit, its harbour and its dangers.
func (w *writer) ground() {
	h, co := w.h, w.co
	n := len(h.Provinces)
	w.site, w.wealth, w.deposit, w.port = make([]int, n), make([]float64, n), make([]int, n), make([]bool, n)
	bySite := map[int32]int{}
	for k, c := range co.Table {
		bySite[c.Capital] = k
	}
	for k, c := range co.Cities {
		if _, ok := bySite[c.Cell]; !ok {
			bySite[c.Cell] = len(co.Table) + k
		}
	}
	harbour := map[int]bool{}
	for _, p := range co.Ports {
		harbour[p.Site] = true
	}
	for k, p := range h.Provinces {
		w.site[k], w.wealth[k], w.deposit[k] = -1, 100, -1
		if s, ok := bySite[p.Town]; ok {
			w.site[k] = s
			w.port[k] = harbour[s]
		}
		if w.tr != nil && p.Country >= 1 && p.Country <= len(w.tr.Countries) {
			w.wealth[k] = math.Max(w.tr.Countries[p.Country-1].Wealth, 10)
		}
	}
	for i, d := range co.Deposits {
		if d.Cell < 0 || int(d.Cell) >= len(h.Province) {
			continue
		}
		if k := h.Province[d.Cell]; k >= 0 && (w.deposit[k] < 0 || d.Richness > co.Deposits[w.deposit[k]].Richness) {
			w.deposit[k] = i
		}
	}
	if w.na == nil || w.tr == nil {
		return
	}
	// What makes each town open to each kind of disaster.
	w.risk = map[string][]float64{}
	for _, kind := range world.DisasterKinds {
		w.risk[kind] = make([]float64, n)
	}
	floor := func(v float64) float64 {
		if v < hazardFloor {
			return 0
		}
		return v
	}
	for k, p := range h.Provinces {
		w.risk[world.DisasterEruption][k] = floor(w.hazardAt(w.na.Volcano, p.Town))
		w.risk[world.DisasterEarthquake][k] = floor(w.hazardAt(w.na.Earthquake, p.Town))
		w.risk[world.DisasterFlood][k] = floor(w.hazardAt(w.na.Flood, p.Town))
		if w.port[k] {
			w.risk[world.DisasterStorm][k] = floor(w.hazardAt(w.na.Cyclone, p.Town))
		}
		// A plague comes with the traders, a famine to the poor.
		traffic, wealth := 0.0, 100.0
		if s := w.site[k]; s >= 0 && s < len(w.tr.Towns) {
			traffic, wealth = w.tr.Towns[s].Traffic, math.Max(w.tr.Towns[s].Wealth, 15)
		}
		crowd := math.Sqrt(p.People + 1)
		w.risk[world.DisasterPlague][k] = crowd * (1 + traffic)
		if w.port[k] {
			w.risk[world.DisasterPlague][k] *= 2
		}
		w.risk[world.DisasterFamine][k] = crowd * 100 / wealth
	}
}

// hazardAt is the greatest risk on a town's ground and around it.
func (w *writer) hazardAt(risk []float32, town int32) float64 {
	if int(town) >= len(risk) {
		return 0
	}
	v := float64(risk[town])
	for _, j := range w.g.Neighbors(int(town)) {
		v = math.Max(v, float64(risk[j]))
		for _, k := range w.g.Neighbors(int(j)) {
			v = math.Max(v, float64(risk[k]))
		}
	}
	return v
}

// purse is how much more readily a rich state conquers than a poor one:
// the wealth of the land its court sits in, against the world's mean.
func (w *writer) purse(id int) float64 {
	if w.tr == nil || id < 1 || id >= len(w.capital) || w.capital[id] < 0 {
		return 1
	}
	return math.Min(purseHigh, math.Max(purseLow, w.wealth[w.capital[id]]/100))
}

// overland reports whether province k borders, by land, a province of provs.
func (w *writer) overland(k int, provs map[int]bool) bool {
	for _, b := range w.adj[k] {
		if provs[int(b)] && w.landLinked(k, int(b)) {
			return true
		}
	}
	return false
}

// handBack gives province k of state a back to b, the neighbour it was
// taken from in this era, if a stays in one piece without it and b does not
// grow too large with it. Read forwards, a takes k from b and both live on.
func (w *writer) handBack(k, a, b int, held map[int][]int) bool {
	if k == w.capital[a] || len(held[a]) < 2 || w.share(held[b])+w.share([]int{k}) > maxShare {
		return false
	}
	rest := make([]int, 0, len(held[a])-1)
	for _, j := range held[a] {
		if j != k {
			rest = append(rest, j)
		}
	}
	if len(w.pieces(rest)) > len(w.pieces(held[a])) {
		return false
	}
	w.owner[k] = b
	return true
}

// rivals lists the states next to province k other than its own that took
// no part in a change of this era yet, in id order.
func (w *writer) rivals(k int, touched map[int]bool) []int {
	own := w.owner[k]
	set := map[int]bool{}
	for _, b := range w.adj[k] {
		if o := w.owner[b]; o > 0 && o != own && !touched[o] {
			set[o] = true
		}
	}
	ids := make([]int, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

// commerce undoes what trade brought about in era t: the wars over the
// deposits, and the colonies that went their own way.
func (w *writer) commerce(t int, touched map[int]bool) []world.Event {
	events := w.depositWars(touched)
	if w.tr != nil {
		events = append(events, w.freeColonies(touched)...)
	}
	return events
}

// depositWars gives provinces with a deposit back to the neighbour they
// were taken from. Read forwards, a state goes to war for the ore, the coal
// or the salt of the land next door, and takes it.
func (w *writer) depositWars(touched map[int]bool) []world.Event {
	var events []world.Event
	r := w.tradeR
	for k := range w.h.Provinces {
		// The same draws whatever comes of them.
		draw, pick := r.Float64(), r.Float64()
		d := w.deposit[k]
		a := w.owner[k]
		if d < 0 || a == 0 || touched[a] {
			continue
		}
		dep := w.co.Deposits[d]
		if draw >= warChance*w.turmoil*(0.4+0.6*dep.Richness) {
			continue
		}
		cand := w.rivals(k, touched)
		if len(cand) == 0 {
			continue
		}
		b := cand[min(len(cand)-1, int(pick*float64(len(cand))))]
		if !w.handBack(k, a, b, w.holdings()) {
			continue
		}
		touched[a], touched[b] = true, true
		text := fmt.Sprintf("%s went to war for the %s of %s, and took %s from %s.", w.Ref(a), dep.What, dep.Name, w.h.Provinces[k].Name, w.ref(b))
		events = append(events, w.event(world.EventWar, text, k, a, b))
	}
	return events
}

// freeColonies puts small states by the sea back under the trading state
// across the water that founded them. Read forwards, the colony declares
// itself free. Further back, the founding itself is told by retreat, when
// the land is first held.
func (w *writer) freeColonies(touched map[int]bool) []world.Event {
	var events []world.Event
	r := w.tradeR
	held := w.holdings()
	for _, b := range alive(held) {
		draw, pick := r.Float64(), r.Float64()
		provs := held[b]
		if touched[b] || len(provs) == 0 || len(provs) > colonyMost || draw >= colonyChance*w.turmoil || w.owner[provs[0]] != b {
			continue
		}
		harbour := false
		for _, k := range provs {
			harbour = harbour || w.port[k]
		}
		if !harbour {
			continue
		}
		first := w.h.Provinces[w.oldest(provs)].Settled
		var cand []int
		var weight []float64
		total := 0.0
		for _, a := range w.neighbours(provs, b) {
			seat := w.capital[a]
			if touched[a] || seat < 0 || !w.port[seat] || len(held[a]) <= len(provs) || w.share(held[a])+w.share(provs) > maxShare {
				continue
			}
			// The mother country is older than its colony, and lies over the sea.
			if w.h.Provinces[seat].Settled >= first {
				continue
			}
			mine := map[int]bool{}
			for _, k := range held[a] {
				mine[k] = true
			}
			byLand := false
			for _, k := range provs {
				byLand = byLand || w.overland(k, mine)
			}
			if byLand {
				continue
			}
			// Rich market towns send out the most ships.
			wt := w.wealth[seat]
			if s := w.site[seat]; s >= 0 && s < len(w.tr.Towns) {
				wt *= 1 + w.tr.Towns[s].Traffic
				if w.tr.Towns[s].Hub {
					wt *= 2
				}
			}
			cand = append(cand, a)
			weight = append(weight, wt)
			total += wt
		}
		if len(cand) == 0 || total <= 0 {
			continue
		}
		a, at := cand[len(cand)-1], pick*total
		for i, wt := range weight {
			if at -= wt; at < 0 {
				a = cand[i]
				break
			}
		}
		for _, k := range provs {
			w.owner[k] = a
		}
		touched[a], touched[b] = true, true
		text := fmt.Sprintf("%s, a colony of %s over the sea, declared itself free.", w.Ref(b), w.ref(a))
		events = append(events, w.event(world.EventSplit, text, w.capital[b], b, a))
		held = w.holdings()
	}
	return events
}

// colony reports whether the land provs, first held in this era by state
// id, is a colony: reached from a harbour, over the sea from all the state
// held before. held is what it held before.
func (w *writer) colony(id int, provs, held []int) bool {
	if w.tr == nil || len(held) == 0 || id >= len(w.capital) {
		return false
	}
	seat := w.capital[id]
	if seat < 0 || !w.port[seat] || w.owner[seat] != id {
		return false
	}
	mine := map[int]bool{}
	for _, k := range held {
		mine[k] = true
	}
	for _, k := range provs {
		if w.overland(k, mine) {
			return false
		}
	}
	return true
}

// calamities draws the disasters of era t. One grave enough may bring a
// change on the state it struck, which is undone here: the state falls to a
// neighbour, loses the stricken town, sees a part of it break away, or
// falls apart. Whom it struck is known once the era is undone.
func (w *writer) calamities(t int, touched map[int]bool) []world.Event {
	h := w.h
	n := len(h.Provinces)
	if w.risk == nil || n == 0 {
		return nil
	}
	top := map[string]float64{}
	for kind, list := range w.risk {
		for _, v := range list {
			top[kind] = math.Max(top[kind], v)
		}
	}
	eras := len(h.Eras) - 1
	var events []world.Event
	weight := make([]float64, n)
	for _, kind := range world.DisasterKinds {
		// The same draws whatever the setting.
		strike, where, how, when, fate, which := w.dr.Float64(), w.dr.Float64(), w.dr.Float64(), w.dr.Float64(), w.dr.Float64(), w.dr.Float64()
		if strike >= w.disasterRate*disasterChance[kind] || top[kind] <= 0 {
			continue
		}
		total := 0.0
		for k := range weight {
			weight[k] = 0
			if w.owner[k] == 0 || w.risk[kind][k] <= 0 {
				continue
			}
			v := w.risk[kind][k] / top[kind]
			weight[k] = v * v
			total += weight[k]
		}
		if total <= 0 {
			continue
		}
		k, at := 0, where*total
		for k = 0; k < n-1; k++ {
			if at -= weight[k]; at < 0 {
				break
			}
		}
		for k > 0 && weight[k] == 0 {
			k--
		}
		if weight[k] == 0 {
			continue
		}
		p := h.Provinces[k]
		d := world.Disaster{Kind: kind, Era: t, YearsAgo: (eras-t)*StepYears + 1 + int(when*float64(StepYears-1)), Province: k,
			Town: p.Name, Lon: p.Lon, Lat: p.Lat, Ruin: -1}
		switch kind {
		case world.DisasterPlague, world.DisasterFamine:
			d.Severity = 0.4 + 0.6*how
			d.Reached = w.reached(k, d.Severity)
		default:
			d.Severity = math.Min(1, w.risk[kind][k]*(0.6+0.5*how))
		}
		d.Severity = math.Round(d.Severity*100) / 100
		if d.Severity >= fallSeverity && fate < fallChance*math.Min(1, 2*w.turmoil) {
			if ev, ok := w.befall(t, k, &d, which, touched); ok {
				events = append(events, ev)
			}
		}
		h.Disasters = append(h.Disasters, d)
	}
	return events
}

// reached are the towns a plague or a famine spread to from province k: the
// nearest that some state held, the more and the farther the worse it was.
func (w *writer) reached(k int, severity float64) []int {
	h := w.h
	type near struct {
		k  int
		km float64
	}
	var all []near
	from := w.g.Pos[h.Provinces[k].Town]
	for j, p := range h.Provinces {
		if j == k || w.owner[j] == 0 {
			continue
		}
		if km := geo.Dist(from, w.g.Pos[p.Town]) * w.co.RadiusKm; km <= spreadKm*severity {
			all = append(all, near{j, km})
		}
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].km < all[b].km })
	out := []int{}
	for _, v := range all[:min(len(all), 1+int(severity*5))] {
		out = append(out, v.k)
	}
	return out
}

// befall undoes what disaster d brought on the state that held province k.
// which, 0…1, picks among the changes the map allows.
func (w *writer) befall(t, k int, d *world.Disaster, which float64, touched map[int]bool) (world.Event, bool) {
	a := w.owner[k]
	if a == 0 || touched[a] {
		return world.Event{}, false
	}
	held := w.holdings()
	rivals := w.rivals(k, touched)
	type option struct {
		kind   string
		weight float64
	}
	var options []option
	total := 0.0
	add := func(kind string, weight float64) {
		options = append(options, option{kind, weight})
		total += weight
	}
	away := k != w.capital[a] && len(held[a]) >= 2
	if away && len(held) < maxStates {
		add(world.EventConquest, 3)
	}
	if away && len(rivals) > 0 {
		add(world.EventWar, 3)
	}
	// The neighbour the state broke away from: the largest that stays small enough.
	parent := 0
	if len(held[a]) <= 4 {
		for _, b := range w.neighbours(held[a], a) {
			if touched[b] || len(held[b]) < len(held[a]) || w.share(held[b])+w.share(held[a]) > maxShare {
				continue
			}
			if parent == 0 || w.people(held[b]) > w.people(held[parent]) {
				parent = b
			}
		}
	}
	if parent != 0 {
		add(world.EventSplit, 2)
	}
	if len(held) >= 3 && w.share(held[a]) < bigShare*2 {
		add(world.EventCollapse, 1)
	}
	if len(options) == 0 {
		return world.Event{}, false
	}
	pick, at := options[len(options)-1].kind, which*total
	for _, o := range options {
		if at -= o.weight; at < 0 {
			pick = o.kind
			break
		}
	}
	town := w.h.Provinces[k].Name
	switch pick {
	case world.EventConquest:
		ev, ok := w.unconquer(t, a, held[a], touched, k)
		if ok {
			d.Outcome, d.Other = world.EventConquest, a
		}
		return ev, ok
	case world.EventWar:
		b := rivals[min(len(rivals)-1, int(which*7919)%len(rivals))]
		if !w.handBack(k, a, b, held) {
			return world.Event{}, false
		}
		touched[a], touched[b] = true, true
		d.Outcome, d.Other, d.Taken = world.EventWar, a, town
		return w.event(world.EventWar, fmt.Sprintf("%s took %s from %s, which the %s had left too weak to hold it.", w.Ref(a), town, w.ref(b), d.Kind), k, a, b), true
	case world.EventSplit:
		d.Outcome, d.Other = world.EventSplit, a
		return w.unsplit(a, parent, held[a], touched), true
	default:
		ev, ok := w.rebuildEmpire(t, held, touched, a)
		if ok {
			d.Outcome = world.EventCollapse
		}
		return ev, ok
	}
}

// metals are what an ore mine of the past may have dug.
var metals = []string{"iron", "copper", "silver", "tin", "gold", "lead"}

// mines lays the mining towns of the past: founded where the ground was
// rich, lived in while the seams lasted, and left when they gave out.
func (w *writer) mines(r *rand.Rand) {
	h, res := w.h, w.res
	last := len(h.Eras) - 1
	n := len(h.Provinces)
	if res == nil || last < mineEras || n == 0 || len(res.Kind) != len(h.Province) {
		return
	}
	used := map[int32]bool{}
	for _, p := range h.Provinces {
		used[p.Town] = true
	}
	for _, t := range h.Lost {
		used[t.Cell] = true
	}
	for _, d := range w.co.Deposits {
		used[d.Cell] = true
		for _, j := range w.g.Neighbors(int(d.Cell)) {
			used[j] = true // what is dug today has not given out
		}
	}
	// The ground worth a mine, by cell.
	var cells []int32
	var weight []float64
	total := 0.0
	rich := func(i int32) float64 {
		if f := res.Field(res.Kind[i]); f != nil && res.Kind[i] != world.ResourceSoil {
			return float64(f[i])
		}
		return 0
	}
	for i := range res.Kind {
		k := h.Province[i]
		if k < 0 || used[int32(i)] || h.Provinces[k].Settled > last-mineEras+2 {
			continue
		}
		if v := rich(int32(i)); v >= mineFloor {
			cells = append(cells, int32(i))
			weight = append(weight, v*v)
			total += v * v
		}
	}
	count := min(maxMines, max(1, int(math.Round(mineShare*float64(n)))))
	taken := map[int]bool{}
	deg := 180 / math.Pi
	for i := 0; i < count && total > 0; i++ {
		at, start, length, size := r.Float64()*total, r.Float64(), r.Float64(), r.Float64()
		c := len(cells) - 1
		for j, wt := range weight {
			if at -= wt; at < 0 {
				c = j
				break
			}
		}
		cell := cells[c]
		k := int(h.Province[cell])
		if taken[k] || used[cell] {
			continue
		}
		p := h.Provinces[k]
		settled := max(p.Settled, 0)
		room := last - lostGap - 2 - settled
		if room < 1 {
			continue
		}
		from := settled + 1 + int(start*float64(room-1))
		to := min(from+2+int(length*6), last-lostGap)
		if to <= from || h.Eras[from].Owner[k] == 0 {
			continue
		}
		what := "coal"
		switch res.Kind[cell] {
		case world.ResourceSalt:
			what = "salt"
		case world.ResourceOre:
			what = metals[int(cell)%len(metals)]
		}
		v := rich(cell)
		mid := (from + to) / 2
		town := world.LostTown{Cell: cell, Province: k, From: from, To: to, Cause: world.LostMine, What: what,
			Peak: math.Max(150, rounded((500+5000*v*size)*math.Pow(w.growth(mid), townGrowth))),
			Name: w.names.Place(p.Culture, streamMine, cell)}
		lon, lat := geo.LonLat(w.g.Pos[cell])
		town.Lon, town.Lat = lon*deg, lat*deg
		taken[k], used[cell] = true, true
		h.Lost = append(h.Lost, town)
		// Told with the eras: the mine opens, and it gives out.
		tell := func(e int, text string) {
			ev := world.Event{Kind: world.EventMine, Text: text, Lon: town.Lon, Lat: town.Lat}
			if o := h.Eras[e].Owner[k]; o > 0 {
				ev.Polities = []int{o}
			}
			h.Eras[e].Events = append(h.Eras[e].Events, ev)
		}
		tell(from, fmt.Sprintf("%s was found near %s, and the mining town of %s grew at the pits.", strings.ToUpper(what[:1])+what[1:], p.Name, town.Name))
		tell(to+1, fmt.Sprintf("The %s of %s gave out, and the town at the mine was left.", what, town.Name))
	}
}

// count fills the statistics of the wars, colonies, mines and disasters.
func (w *writer) count() {
	st := &w.h.Stats
	for _, era := range w.h.Eras {
		for _, ev := range era.Events {
			switch ev.Kind {
			case world.EventWar:
				st.Wars++
			case world.EventColony:
				st.Colonies++
			}
		}
	}
	for _, t := range w.h.Lost {
		if t.Cause == world.LostMine {
			st.Mines++
		}
	}
	for _, d := range w.h.Disasters {
		if d.Outcome != "" {
			st.Felled++
		}
	}
}
