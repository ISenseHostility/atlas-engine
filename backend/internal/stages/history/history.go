// Package history is stage 14: how the present countries came to be. It
// works backwards from the finished map, so that whatever happens on the way
// the story ends exactly on it. Going back one era at a time it undoes what
// happened in that era: land settled last falls back to no one, a state that
// broke away rejoins the one it left, a conquered state rises again out of its
// conqueror, and a group of neighbours turns back into the empire that once
// held them all. Read forwards, that is a history of states rising in the
// cradles of the cultures, spreading over the land, conquering, splitting and
// gathering into empires that fall apart again.
//
// The unit of land is the province: a town and the land of its country
// nearest to it. Provinces never split, so every border of the past runs
// along a border of today or between two towns of one country.
package history

import (
	"context"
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

func (Stage) Name() string { return "history" }

// Version also seeds the stage's random stream: bumping it rewrites every
// history.
func (Stage) Version() int        { return 2 }
func (Stage) Deps() []string      { return []string{"countries", "resources", "nature", "trade"} }
func (Stage) ParamKeys() []string { return []string{"historyCenturies", "historyTurmoil", "disasters"} }

// StepYears is the time between two eras.
const StepYears = 50

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	in4 := World{Countries: in.Get("countries").(*world.Countries)}
	in4.Resources, _ = in.Get("resources").(*world.Resources)
	in4.Nature, _ = in.Get("nature").(*world.Nature)
	in4.Trade, _ = in.Get("trade").(*world.Trade)
	h := WriteWorld(in4, Options{Eras: 100 / StepYears * p.HistoryCenturies, Turmoil: p.HistoryTurmoil, Disasters: p.Disasters}, r)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(1, "done")
	return h, nil
}

// How often, per era and at full turmoil, each kind of change is undone.
const (
	// Chance that one empire is rebuilt out of neighbours that are its pieces today.
	empireChance = 0.4
	// Per state: chance that a state it conquered rises out of it again,
	// reached in full by a state of conquestFull provinces.
	conquestChance = 0.24
	conquestFull   = 6.0
	// Per state: chance that it rejoins a neighbour it broke away from.
	splitChance = 0.13
	// Share of the history over which the land fills up; the rest has no
	// unclaimed land left that will ever be claimed.
	settleShare = 0.6
	// The most states one era holds: their ids fit a byte with water and
	// unclaimed land.
	maxStates = 250
	// Shares of all the land: a state past bigShare is broken up the more
	// often the larger it is; no empire is rebuilt larger than empireShare,
	// and no state that broke away rejoins one if together they hold more than
	// maxShare.
	bigShare    = 0.06
	empireShare = 0.22
	maxShare    = 0.25
)

// writer holds the history while it is written.
type writer struct {
	co    *world.Countries
	g     *grid.Grid
	r     *rand.Rand
	names *countries.StateNamer
	h     *world.History

	adj [][]int32 // provinces next to each province, over land or along a sea lane
	// The seat of each polity (by id), a province: capital as of the era
	// being worked out, lastSeat as of its last era. -1 for id 0.
	capital, lastSeat []int
	owner             []int // polity id per province in the era being worked out
	// Once the eras are written: the seat of each polity in each era, and
	// per province the size of the state seated there (0 for none, negative
	// for an empire).
	seatOf  []map[int]int
	court   [][]int
	turmoil float64
	// What the history reads beside the map: the dangers of the land, who
	// is rich, and what lies in the ground. Any may be nil.
	na  *world.Nature
	tr  *world.Trade
	res *world.Resources
	// How often calamity strikes, 0…1, and the stream it is drawn from.
	disasterRate float64
	dr           *rand.Rand
	// The stream the wars over deposits and the colonies are drawn from.
	tradeR *rand.Rand
	// site is the route finder's site of each province's town, wealth the
	// wealth index of the country each province lies in today (100 where
	// it is not known), deposit the richest named deposit in each province
	// (an index into the countries' deposits, -1 for none) and port
	// whether its town has a harbour.
	site    []int
	wealth  []float64
	deposit []int
	port    []bool
	risk    map[string][]float64
	land              float64 // kmÂ² of all provinces
}

// share is the part of all the land that provinces cover.
func (w *writer) share(provs []int) float64 {
	a := 0.0
	for _, k := range provs {
		a += w.h.Provinces[k].AreaKm2
	}
	return a / math.Max(w.land, 1)
}

// ref is how a sentence names a polity: "Velmora", or "the Empire of Senar".
func (w *writer) ref(id int) string {
	if w.h.Polities[id-1].Empire {
		return "the " + w.name(id)
	}
	return w.name(id)
}

// Ref is ref at the start of a sentence.
func (w *writer) Ref(id int) string {
	s := w.ref(id)
	return strings.ToUpper(s[:1]) + s[1:]
}

// World is what the history is written from: the map of today, and what
// the land holds, threatens and earns. All but the countries may be nil; the
// history then has no wars over deposits, no colonies of merchants, no old
// mines and no disasters.
type World struct {
	Countries *world.Countries
	Resources *world.Resources
	Nature    *world.Nature
	Trade     *world.Trade
}

// Options are the settings of a history: how many eras, how restless, 0…1,
// and how often calamity strikes, 0…1.
type Options struct {
	Eras      int
	Turmoil   float64
	Disasters float64
}

// Write writes a history of eras on the finished map co, from the map
// alone. eras 0 writes the provinces and no history.
func Write(co *world.Countries, eras int, turmoil float64, r *rand.Rand) *world.History {
	return WriteWorld(World{Countries: co}, Options{Eras: eras, Turmoil: turmoil}, r)
}

// WriteWorld writes a history on a finished world.
func WriteWorld(in World, opt Options, r *rand.Rand) *world.History {
	co, eras, turmoil := in.Countries, opt.Eras, opt.Turmoil
	w := &writer{co: co, g: grid.Get(co.Level), r: r, turmoil: turmoil, na: in.Nature, tr: in.Trade, res: in.Resources,
		h: &world.History{Level: co.Level, StepYears: StepYears, Disasters: []world.Disaster{}}}
	base := r.Uint64()
	w.names = countries.NewStateNamer(co, base)
	// What is added to the political history draws from streams of its own,
	// so it leaves the states and their wars as they were.
	stream := func(n uint64) *rand.Rand { return rand.New(rand.NewPCG(base, n)) }
	w.dr, w.tradeR = stream(12), stream(13)
	if in.Nature != nil && in.Trade != nil {
		w.disasterRate = opt.Disasters
	}
	w.provinces()
	w.settle(eras)
	w.present()
	w.h.Eras = make([]world.Era, eras+1)
	w.h.Eras[eras] = world.Era{Owner: append([]int(nil), w.owner...)}
	for _, p := range w.h.Provinces {
		w.land += p.AreaKm2
	}
	w.ground()
	for t := eras; t >= 1; t-- {
		var events []world.Event
		before := w.components()
		events = append(events, w.retreat(t)...)
		touched := map[int]bool{}
		events = append(events, w.disunite(t, before, touched)...)
		struck := len(w.h.Disasters)
		events = append(events, w.calamities(t, touched)...)
		events = append(events, w.undo(t, touched)...)
		events = append(events, w.commerce(t, touched)...)
		// Whom a disaster struck is who held the town before the era's changes.
		for i := struck; i < len(w.h.Disasters); i++ {
			w.h.Disasters[i].Polity = w.owner[w.h.Disasters[i].Province]
		}
		w.h.Eras[t].Events = order(events)
		w.h.Eras[t-1] = world.Era{Owner: append([]int(nil), w.owner...)}
	}
	// Drawn from the present back: told from the oldest on.
	sort.SliceStable(w.h.Disasters, func(a, b int) bool { return w.h.Disasters[a].YearsAgo > w.h.Disasters[b].YearsAgo })
	for e := range w.h.Eras {
		w.h.Eras[e].YearsAgo = (eras - e) * StepYears
	}
	if eras > 0 {
		w.h.Eras[0].Events = w.dawn()
	}
	w.lifetimes()
	w.colour()
	w.seats()
	w.towns(stream(11))
	w.mines(stream(14))
	w.reigns(base)
	w.describe()
	w.count()
	return w.h
}

func (w *writer) km(a, b int32) float64 { return geo.Dist(w.g.Pos[a], w.g.Pos[b]) * w.co.RadiusKm }

// provinces splits the land of every country among its towns: each cell goes
// to the nearest town of its own country.
func (w *writer) provinces() {
	co, g, h := w.co, w.g, w.h
	type town struct {
		cell    int32
		country int
		name    string
	}
	var towns []town
	for _, c := range co.Table {
		towns = append(towns, town{c.Capital, c.ID, c.CapitalName})
	}
	for _, c := range co.Cities {
		if c.Country > 0 && c.Country <= len(co.Table) {
			towns = append(towns, town{c.Cell, c.Country, c.Name})
		}
	}
	byCountry := make([][]int, len(co.Table)+1)
	deg := 180 / math.Pi
	for k, t := range towns {
		byCountry[t.country] = append(byCountry[t.country], k)
		lon, lat := geo.LonLat(g.Pos[t.cell])
		p := world.Province{Town: t.cell, Name: t.name, Lon: lon * deg, Lat: lat * deg, Country: t.country}
		if co.Culture != nil {
			if c := int(co.Culture[t.cell]); c >= 1 && c <= len(co.Cultures) {
				p.Culture = c
			}
		}
		h.Provinces = append(h.Provinces, p)
	}
	h.Province = make([]int32, g.N)
	for i := 0; i < g.N; i++ {
		id := co.Country[i]
		switch {
		case id == world.CountryWater:
			h.Province[i] = world.ProvinceWater
		case id == world.CountryUnclaimed || int(id) > len(co.Table) || len(byCountry[id]) == 0:
			h.Province[i] = world.ProvinceNone
		default:
			best, near := -1, -2.0
			for _, k := range byCountry[id] {
				if d := g.Pos[i].Dot(g.Pos[towns[k].cell]); d > near {
					best, near = k, d
				}
			}
			h.Province[i] = int32(best)
			a := float64(g.Area[i]) * co.RadiusKm * co.RadiusKm
			h.Provinces[best].AreaKm2 += a
			if len(co.Density) == g.N {
				h.Provinces[best].People += float64(co.Density[i]) * a
			}
		}
	}
	for k := range h.Provinces {
		h.Provinces[k].AreaKm2 = math.Round(h.Provinces[k].AreaKm2)
		h.Provinces[k].People = math.Round(h.Provinces[k].People)
	}

	n := len(h.Provinces)
	seen := make([]map[int32]bool, n)
	for k := range seen {
		seen[k] = map[int32]bool{}
	}
	link := func(a, b int32) {
		if a != b && a >= 0 && b >= 0 && !seen[a][b] {
			seen[a][b], seen[b][a] = true, true
		}
	}
	for i := 0; i < g.N; i++ {
		if a := h.Province[i]; a >= 0 {
			for _, j := range g.Neighbors(i) {
				link(a, h.Province[j])
			}
		}
	}
	for _, lane := range co.LanePaths {
		if len(lane) >= 2 {
			link(h.Province[lane[0]], h.Province[lane[len(lane)-1]])
		}
	}
	w.adj = make([][]int32, n)
	for k := range seen {
		for b := range seen[k] {
			w.adj[k] = append(w.adj[k], b)
		}
		sort.Slice(w.adj[k], func(i, j int) bool { return w.adj[k][i] < w.adj[k][j] })
	}
}

// settle works out when each province was first held by a state. Settlement
// spreads from the cradles, the provinces the cultures spread from, along the
// links between provinces; it goes faster into crowded land than into empty,
// and slower over the sea. The land is full after settleShare of the eras.
func (w *writer) settle(eras int) {
	h := w.h
	n := len(h.Provinces)
	if n == 0 {
		return
	}
	var cradles []int
	taken := map[int]bool{}
	add := func(p int) {
		if p >= 0 && !taken[p] {
			taken[p] = true
			cradles = append(cradles, p)
		}
	}
	for _, c := range w.co.Cultures {
		if p := h.Province[c.Hearth]; p >= 0 {
			add(int(p))
			continue
		}
		// The hearth lies in land no country holds today: the nearest province of its culture.
		best, near := -1, math.Inf(1)
		for k, p := range h.Provinces {
			if d := w.km(p.Town, c.Hearth); p.Culture == c.ID && d < near {
				best, near = k, d
			}
		}
		add(best)
	}
	if len(cradles) == 0 {
		// No cultures: the seats of the most crowded countries.
		rows := append([]world.CountryInfo(nil), w.co.Table...)
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Population > rows[j].Population })
		for _, c := range rows[:max(1, (len(rows)+5)/6)] {
			add(int(h.Province[c.Capital]))
		}
	}

	// Crowded land fills first: the quantile of a province's density, 0â€¦1.
	density := make([]float64, n)
	rank := make([]int, n)
	for k, p := range h.Provinces {
		density[k] = p.People / math.Max(p.AreaKm2, 1)
		rank[k] = k
	}
	sort.SliceStable(rank, func(i, j int) bool { return density[rank[i]] < density[rank[j]] })
	crowd := make([]float64, n)
	for q, k := range rank {
		crowd[k] = float64(q) / math.Max(1, float64(n-1))
	}

	dist := make([]float64, n)
	done := make([]bool, n)
	for k := range dist {
		dist[k] = math.Inf(1)
	}
	for _, c := range cradles {
		dist[c] = 0
	}
	// n is a few hundred at most: a plain scan finds the next province.
	for {
		cur := -1
		for k := range dist {
			if !done[k] && !math.IsInf(dist[k], 1) && (cur < 0 || dist[k] < dist[cur]) {
				cur = k
			}
		}
		if cur < 0 {
			break
		}
		done[cur] = true
		for _, b := range w.adj[cur] {
			if done[b] {
				continue
			}
			step := w.km(h.Provinces[cur].Town, h.Provinces[b].Town) / (0.35 + 0.65*crowd[b])
			if !w.landLinked(cur, int(b)) {
				step *= 1.5
			}
			if d := dist[cur] + step; d < dist[b] {
				dist[b] = d
			}
		}
	}
	far := 0.0
	for _, d := range dist {
		if !math.IsInf(d, 1) {
			far = math.Max(far, d)
		}
	}
	span := float64(eras) * settleShare
	for k := range h.Provinces {
		f := 1.0 // out of reach of every cradle: settled by the last wave
		if !math.IsInf(dist[k], 1) && far > 0 {
			f = dist[k] / far
		}
		h.Provinces[k].Settled = int(math.Round(math.Pow(f, 0.85) * span))
		if taken[k] {
			h.Provinces[k].Settled = 0
		}
	}
}

// landLinked reports whether two provinces share a border on land.
func (w *writer) landLinked(a, b int) bool {
	ta, tb := w.h.Provinces[a].Town, w.h.Provinces[b].Town
	// Two provinces linked only by a sea lane lie far apart compared with
	// their size; this test only shapes the pace of settlement.
	reach := 3 * math.Sqrt(w.h.Provinces[a].AreaKm2+w.h.Provinces[b].AreaKm2)
	return w.km(ta, tb) <= reach
}

// present makes every country of today a polity, holding its provinces.
func (w *writer) present() {
	co, h := w.co, w.h
	w.capital, w.lastSeat = []int{-1}, []int{-1} // polity ids start at 1
	for _, c := range co.Table {
		h.Polities = append(h.Polities, world.Polity{ID: c.ID, Name: c.Name, Culture: c.Culture, Color: c.Color, Country: c.ID})
		w.capital = append(w.capital, int(h.Province[c.Capital]))
		w.lastSeat = append(w.lastSeat, int(h.Province[c.Capital]))
	}
	w.owner = make([]int, len(h.Provinces))
	for k, p := range h.Provinces {
		w.owner[k] = p.Country
	}
}

// newPolity adds a state of the past with its seat in a province.
func (w *writer) newPolity(seat, moment int, empire bool) int {
	p := w.h.Provinces[seat]
	name := w.names.Name(p.Culture, p.Town, moment)
	if empire {
		name = "Empire of " + name
	}
	id := len(w.h.Polities) + 1
	w.h.Polities = append(w.h.Polities, world.Polity{ID: id, Name: name, Culture: p.Culture, Empire: empire})
	w.capital = append(w.capital, seat)
	w.lastSeat = append(w.lastSeat, seat)
	return id
}

func (w *writer) name(id int) string { return w.h.Polities[id-1].Name }

// holdings lists each polity's provinces in the era being worked out, by id.
func (w *writer) holdings() map[int][]int {
	held := map[int][]int{}
	for k, o := range w.owner {
		if o > 0 {
			held[o] = append(held[o], k)
		}
	}
	return held
}

// alive lists the polities holding land, in id order.
func alive(held map[int][]int) []int {
	ids := make([]int, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func (w *writer) people(provs []int) float64 {
	sum := 0.0
	for _, k := range provs {
		sum += w.h.Provinces[k].People
	}
	return sum
}

// neighbours lists the polities next to one, in id order.
func (w *writer) neighbours(provs []int, self int) []int {
	set := map[int]bool{}
	for _, k := range provs {
		for _, b := range w.adj[k] {
			if o := w.owner[b]; o > 0 && o != self {
				set[o] = true
			}
		}
	}
	ids := make([]int, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func (w *writer) at(province int) (float64, float64) {
	p := w.h.Provinces[province]
	return p.Lon, p.Lat
}

func (w *writer) event(kind, text string, province int, polities ...int) world.Event {
	lon, lat := w.at(province)
	return world.Event{Kind: kind, Text: text, Lon: lon, Lat: lat, Polities: polities}
}

// retreat undoes the settling of era t: land first held in it goes back to
// no one. Read forwards, a state spreads into new land, or rises on it.
func (w *writer) retreat(t int) []world.Event {
	lost := map[int][]int{}
	for k, o := range w.owner {
		if o > 0 && w.h.Provinces[k].Settled >= t {
			lost[o] = append(lost[o], k)
			w.owner[k] = 0
		}
	}
	held := w.holdings()
	var events []world.Event
	for _, id := range alive(lost) {
		provs := lost[id]
		names := make([]string, len(provs))
		for i, k := range provs {
			names[i] = w.h.Provinces[k].Name
		}
		if len(held[id]) == 0 {
			seat := w.capital[id]
			if seat < 0 || w.owner[seat] != 0 || !contains(provs, seat) {
				seat = provs[0]
			}
			text := w.Ref(id) + " rose at " + w.h.Provinces[seat].Name + "."
			if len(provs) > 1 {
				text = w.Ref(id) + " rose at " + w.h.Provinces[seat].Name + " and took " + listNames(without(names, w.h.Provinces[seat].Name), "other lands") + "."
			}
			events = append(events, w.event(world.EventRise, text, seat, id))
			continue
		}
		if w.colony(id, provs, held[id]) {
			// Land over the sea, reached from a harbour: a colony of the traders.
			events = append(events, w.event(world.EventColony, w.Ref(id)+" sent ships from "+w.h.Provinces[w.capital[id]].Name+
				" and founded "+listNames(names, "other colonies")+" over the sea.", provs[0], id))
		} else {
			events = append(events, w.event(world.EventSettle, w.Ref(id)+" spread to "+listNames(names, "other lands")+".", provs[0], id))
		}
		// A state whose seat lay in the new land sat elsewhere before.
		if w.owner[w.capital[id]] != id {
			w.capital[id] = w.oldest(held[id])
		}
	}
	return events
}

// disunite splits every state whose land, after the retreat of era t, lies in
// pieces with no link between them: the piece with its seat stays it, each
// other becomes a state of its own. Read forwards, the settling of era t
// joins them, and the states unite.
//
// Pieces that lay apart already before the retreat, such as an island no
// sea lane reaches, stay with the state: before is the piece each province
// lay in then, from components.
func (w *writer) disunite(t int, before []int, touched map[int]bool) []world.Event {
	held := w.holdings()
	var events []world.Event
	for _, id := range alive(held) {
		parts := w.pieces(held[id])
		if len(parts) < 2 {
			continue
		}
		// The pieces of one former piece part ways; the first of them (the
		// seat's, or the largest) stays with the state, and so does every
		// piece that is the first of its former piece.
		stays := map[int]bool{}
		var joined []int
		for _, part := range parts {
			if was := before[part[0]]; !stays[was] {
				stays[was] = true
				continue
			}
			b := w.newPolity(w.oldest(part), t, false)
			for _, k := range part {
				w.owner[k] = b
			}
			joined = append(joined, b)
			touched[b] = true
		}
		if len(joined) == 0 {
			continue
		}
		touched[id] = true
		if w.owner[w.capital[id]] != id {
			w.capital[id] = w.oldest(w.holdings()[id])
		}
		names := make([]string, len(joined))
		for i, b := range joined {
			names[i] = w.ref(b)
		}
		events = append(events, w.event(world.EventUnite, listNames(names, "other states")+" joined "+w.ref(id)+".", w.capital[joined[0]], append([]int{id}, joined...)...))
	}
	return events
}

// components labels each held province with the first province of the piece
// of its state's land it lies in; -1 for a province no state holds.
func (w *writer) components() []int {
	label := make([]int, len(w.owner))
	for k := range label {
		label[k] = -1
	}
	for _, provs := range w.holdings() {
		for _, part := range w.pieces(provs) {
			for _, k := range part {
				label[k] = part[0]
			}
		}
	}
	return label
}

// pieces splits provinces into the groups linked among themselves, the one
// holding the polity's seat (or else the largest) first.
func (w *writer) pieces(provs []int) [][]int {
	in := map[int]bool{}
	for _, k := range provs {
		in[k] = true
	}
	seen := map[int]bool{}
	var parts [][]int
	for _, start := range provs {
		if seen[start] {
			continue
		}
		part := []int{start}
		seen[start] = true
		for i := 0; i < len(part); i++ {
			for _, b := range w.adj[part[i]] {
				if k := int(b); in[k] && !seen[k] {
					seen[k] = true
					part = append(part, k)
				}
			}
		}
		parts = append(parts, part)
	}
	if len(parts) > 1 {
		id := w.owner[provs[0]]
		first := 0
		for i, part := range parts {
			if contains(part, w.capital[id]) {
				first = i
				break
			}
			if len(part) > len(parts[first]) {
				first = i
			}
		}
		parts[0], parts[first] = parts[first], parts[0]
	}
	return parts
}

// oldest is the province settled first, the most crowded on a tie.
func (w *writer) oldest(provs []int) int {
	best := provs[0]
	for _, k := range provs[1:] {
		a, b := w.h.Provinces[k], w.h.Provinces[best]
		if a.Settled < b.Settled || (a.Settled == b.Settled && a.People > b.People) {
			best = k
		}
	}
	return best
}

// undo undoes the wars and the breaks of era t, on the land already held
// before it. Each state takes part in one change at most: touched lists those
// that already did.
func (w *writer) undo(t int, touched map[int]bool) []world.Event {
	var events []world.Event
	held := w.holdings()

	// An empire that fell apart in this era: rebuilt from a few neighbours.
	if w.r.Float64() < empireChance*w.turmoil {
		if ev, ok := w.rebuildEmpire(t, held, touched, 0); ok {
			events = append(events, ev)
			held = w.holdings()
		}
	}

	// A state conquered in this era rises again out of its conqueror.
	ids := alive(held)
	w.r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	for _, a := range ids {
		if touched[a] || len(held[a]) < 2 || len(alive(held)) >= maxStates {
			continue
		}
		// A state holding much of the world was built by much conquest, and
		// a rich one by more than a poor one.
		chance := conquestChance * w.turmoil * math.Min(1, float64(len(held[a]))/conquestFull) * (1 + w.share(held[a])/bigShare) * w.purse(a)
		if w.r.Float64() >= math.Min(0.9, chance) {
			continue
		}
		if ev, ok := w.unconquer(t, a, held[a], touched, -1); ok {
			events = append(events, ev)
			held = w.holdings()
		}
	}

	// A state that broke away in this era rejoins the one it left.
	ids = alive(held)
	w.r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	for _, b := range ids {
		if touched[b] || w.r.Float64() >= splitChance*w.turmoil {
			continue
		}
		var cand []int
		var weight []float64
		total := 0.0
		for _, a := range w.neighbours(held[b], b) {
			if touched[a] || w.share(held[a])+w.share(held[b]) > maxShare {
				continue
			}
			wt := math.Sqrt(w.people(held[a]) + 1)
			if w.h.Polities[a-1].Culture == w.h.Polities[b-1].Culture {
				wt *= 3
			}
			// The one left behind is the larger.
			if len(held[a]) < len(held[b]) {
				wt *= 0.2
			}
			cand, weight = append(cand, a), append(weight, wt)
			total += wt
		}
		if len(cand) == 0 {
			continue
		}
		a := cand[pickWeighted(w.r, weight, total)]
		events = append(events, w.unsplit(b, a, held[b], touched))
		held = w.holdings()
	}
	return events
}

// unsplit puts state b back into a, the state it broke away from in this
// era. Read forwards, b breaks away from a.
func (w *writer) unsplit(b, a int, provs []int, touched map[int]bool) world.Event {
	for _, k := range provs {
		w.owner[k] = a
	}
	touched[a], touched[b] = true, true
	text := w.Ref(b) + " broke away from " + w.ref(a) + "."
	if w.h.Polities[a-1].Culture != w.h.Polities[b-1].Culture {
		text = w.Ref(b) + " threw off the rule of " + w.ref(a) + "."
	}
	return w.event(world.EventSplit, text, w.capital[b], b, a)
}

func pickWeighted(r *rand.Rand, weight []float64, total float64) int {
	x := r.Float64() * total
	for i, wt := range weight {
		if x < wt {
			return i
		}
		x -= wt
	}
	return len(weight) - 1
}

// rebuildEmpire joins a large state and a few of its neighbours into the
// empire they were once part of. Read forwards, the empire falls apart into them.
//
// heart is the state the empire is rebuilt around, 0 to pick one.
func (w *writer) rebuildEmpire(t int, held map[int][]int, touched map[int]bool, heart int) (world.Event, bool) {
	ids := alive(held)
	if len(ids) < 3 {
		return world.Event{}, false
	}
	if heart == 0 {
		// The heart of the empire: a state picked by its weight, not one that
		// already holds much of the world.
		weight := make([]float64, len(ids))
		total := 0.0
		for i, id := range ids {
			if !touched[id] && w.share(held[id]) < bigShare*2 {
				weight[i] = w.people(held[id]) + 1
			}
			total += weight[i]
		}
		if total == 0 {
			return world.Event{}, false
		}
		heart = ids[pickWeighted(w.r, weight, total)]
	}
	members := []int{heart}
	in := map[int]bool{heart: true}
	want := 3 + w.r.IntN(4)
	culture := w.h.Polities[heart-1].Culture
	size := w.share(held[heart])
	for len(members) < want {
		// The next member: a neighbour of the empire so far, of its culture
		// if there is one, that leaves it no larger than an empire gets.
		var cand []int
		for _, m := range members {
			for _, nb := range w.neighbours(held[m], m) {
				if !in[nb] && !touched[nb] && size+w.share(held[nb]) <= empireShare {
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
	seat := w.capital[heart]
	empire := w.newPolity(seat, 2*t, true)
	for _, m := range members {
		for _, k := range held[m] {
			w.owner[k] = empire
		}
		touched[m] = true
	}
	touched[empire] = true
	names := make([]string, len(members))
	for i, m := range members {
		names[i] = w.ref(m)
	}
	ev := w.event(world.EventCollapse, w.Ref(empire)+" fell apart into "+listNames(names, "other states")+".", seat, append([]int{empire}, members...)...)
	return ev, true
}

// unconquer raises, out of state a, a state it conquered in this era: a few
// provinces away from its seat. Read forwards, a conquers it.
//
// from is a province the risen state must hold, -1 for any far from the seat.
func (w *writer) unconquer(t, a int, provs []int, touched map[int]bool, from int) (world.Event, bool) {
	seat := w.capital[a]
	// Steps from the seat over a's own provinces: the conquered land lies far from it.
	steps := map[int]int{seat: 0}
	queue := []int{seat}
	mine := map[int]bool{}
	for _, k := range provs {
		mine[k] = true
	}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		for _, b := range w.adj[k] {
			if _, ok := steps[int(b)]; !ok && mine[int(b)] {
				steps[int(b)] = steps[k] + 1
				queue = append(queue, int(b))
			}
		}
	}
	var cand []int
	far := 0
	for _, k := range provs {
		if k == seat {
			continue
		}
		s, ok := steps[k]
		if !ok {
			s = 1 << 20 // over the sea from the seat
		}
		if s > far {
			far, cand = s, cand[:0]
		}
		if s >= far-1 {
			cand = append(cand, k)
		}
	}
	if len(cand) == 0 || from == seat {
		return world.Event{}, false
	}
	start := from
	if start < 0 {
		start = cand[w.r.IntN(len(cand))]
	}
	size := 1 + w.r.IntN(max(1, (len(provs)-1)/3))
	chunk := []int{start}
	in := map[int]bool{start: true}
	for i := 0; i < len(chunk) && len(chunk) < size; i++ {
		for _, b := range w.adj[chunk[i]] {
			if k := int(b); mine[k] && !in[k] && k != seat && len(chunk) < size {
				in[k] = true
				chunk = append(chunk, k)
			}
		}
	}
	// Its seat: a capital of today if one lies in it, else its most crowded town.
	bseat := chunk[0]
	for _, k := range chunk {
		isCap := w.co.Table[w.h.Provinces[k].Country-1].Capital == w.h.Provinces[k].Town
		bestCap := w.co.Table[w.h.Provinces[bseat].Country-1].Capital == w.h.Provinces[bseat].Town
		if (isCap && !bestCap) || (isCap == bestCap && w.h.Provinces[k].People > w.h.Provinces[bseat].People) {
			bseat = k
		}
	}
	b := w.newPolity(bseat, 2*t+1, false)
	for _, k := range chunk {
		w.owner[k] = b
	}
	touched[a], touched[b] = true, true
	text := w.Ref(a) + " conquered " + w.ref(b) + "."
	if w.h.Polities[a-1].Culture == w.h.Polities[b-1].Culture && w.r.Float64() < 0.5 {
		text = w.Ref(a) + " took in " + w.ref(b) + "."
	}
	return w.event(world.EventConquest, text, bseat, a, b), true
}

// dawn is the first era's one event: the first states.
func (w *writer) dawn() []world.Event {
	held := w.holdingsOf(w.h.Eras[0].Owner)
	ids := alive(held)
	if len(ids) == 0 {
		return nil
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = w.ref(id)
	}
	text := "The first states rose: " + listNames(names, "others") + "."
	if len(ids) == 1 {
		text = "The first state rose: " + names[0] + "."
	}
	return []world.Event{w.event(world.EventRise, text, held[ids[0]][0], ids...)}
}

func (w *writer) holdingsOf(owner []int) map[int][]int {
	held := map[int][]int{}
	for k, o := range owner {
		if o > 0 {
			held[o] = append(held[o], k)
		}
	}
	return held
}

// lifetimes notes the first and the last era each polity held land.
func (w *writer) lifetimes() {
	for k := range w.h.Polities {
		w.h.Polities[k].From, w.h.Polities[k].To = -1, -1
	}
	for e, era := range w.h.Eras {
		for _, o := range era.Owner {
			if o > 0 {
				p := &w.h.Polities[o-1]
				if p.From < 0 {
					p.From = e
				}
				p.To = e
			}
		}
	}
}

// colour gives every polity a colour index no polity it ever bordered has.
// The countries of today keep theirs where they can, so the map does not
// change colour when the history reaches the present.
func (w *writer) colour() {
	n := len(w.h.Polities)
	clash := make([]map[int]bool, n+1)
	for k := range clash {
		clash[k] = map[int]bool{}
	}
	for _, era := range w.h.Eras {
		for a, nbs := range w.adj {
			oa := era.Owner[a]
			if oa == 0 {
				continue
			}
			for _, b := range nbs {
				if ob := era.Owner[b]; ob > 0 && ob != oa {
					clash[oa][ob], clash[ob][oa] = true, true
				}
			}
		}
	}
	done := make([]bool, n+1)
	free := func(id, want int) int {
		taken := map[int]bool{}
		for other := range clash[id] {
			if done[other] {
				taken[w.h.Polities[other-1].Color] = true
			}
		}
		if !taken[want] {
			return want
		}
		c := 0
		for taken[c] {
			c++
		}
		return c
	}
	order := make([]int, n)
	for k := range order {
		order[k] = k + 1
	}
	// Today's countries first, then the others from the oldest.
	sort.SliceStable(order, func(i, j int) bool {
		a, b := w.h.Polities[order[i]-1], w.h.Polities[order[j]-1]
		if (a.Country > 0) != (b.Country > 0) {
			return a.Country > 0
		}
		return a.From < b.From
	})
	for _, id := range order {
		p := &w.h.Polities[id-1]
		want := 0
		if p.Country > 0 {
			want = p.Color
		}
		p.Color = free(id, want)
		done[id] = true
	}
}

// describe lists each era's states with where their names stand, and fills
// in the stats.
func (w *writer) describe() {
	h, g := w.h, w.g
	n := len(h.Provinces)
	// Each province's deepest cell, counted from its edge, and its centre.
	depth := make([]int32, g.N)
	var ring, next []int32
	for i := 0; i < g.N; i++ {
		depth[i] = -1
		if h.Province[i] < 0 {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if h.Province[j] != h.Province[i] {
				depth[i] = 0
				ring = append(ring, int32(i))
				break
			}
		}
	}
	for d := int32(1); len(ring) > 0; d++ {
		next = next[:0]
		for _, i := range ring {
			for _, j := range g.Neighbors(int(i)) {
				if depth[j] < 0 && h.Province[j] == h.Province[i] {
					depth[j] = d
					next = append(next, j)
				}
			}
		}
		ring, next = next, ring
	}
	deep := make([]int32, n)
	centre := make([]geo.Vec3, n)
	for k := range deep {
		deep[k] = h.Provinces[k].Town
	}
	for i := 0; i < g.N; i++ {
		k := h.Province[i]
		if k < 0 {
			continue
		}
		if depth[i] > depth[deep[k]] {
			deep[k] = int32(i)
		}
		centre[k] = centre[k].Add(g.Pos[i].Scale(float64(g.Area[i])))
	}

	deg := 180 / math.Pi
	land := 0.0
	for _, p := range h.Provinces {
		land += p.AreaKm2
	}
	for e := range h.Eras {
		era := &h.Eras[e]
		held := w.holdingsOf(era.Owner)
		ids := alive(held)
		era.States = make([]world.EraState, 0, len(ids))
		for i, id := range ids {
			provs := held[id]
			st := world.EraState{ID: i + 1, Polity: id, Provinces: len(provs)}
			var c geo.Vec3
			for _, k := range provs {
				st.AreaKm2 += h.Provinces[k].AreaKm2
				st.People += era.People[k]
				c = c.Add(centre[k])
			}
			// Its seat: the polity's own where it holds it, else its oldest province.
			st.Capital = w.seatOf[e][id]
			st.Ruler = RulerAt(h, id, era.YearsAgo)
			// The name stands at the middle of the land where that lies in it,
			// else deep in the province nearest the middle.
			cell := deep[provs[0]]
			if c.Len() > 0 {
				mid := c.Norm()
				if at := g.Nearest(mid); h.Province[at] >= 0 && era.Owner[h.Province[at]] == id && len(provs) > 2 {
					cell = at
				} else {
					best := -2.0
					for _, k := range provs {
						if d := mid.Dot(g.Pos[deep[k]]); d > best {
							best, cell = d, deep[k]
						}
					}
				}
			}
			lon, lat := geo.LonLat(g.Pos[cell])
			st.LabelLon, st.LabelLat = lon*deg, lat*deg
			era.States = append(era.States, st)
			if land > 0 && e < len(h.Eras)-1 && 100*st.AreaKm2/land > h.Stats.LargestPct {
				h.Stats.LargestPct = math.Round(1000*st.AreaKm2/land) / 10
				h.Stats.LargestName = w.name(id)
			}
		}
		h.Stats.MostStates = max(h.Stats.MostStates, len(ids))
		h.Stats.Events += len(era.Events)
	}
	h.Stats.Eras = len(h.Eras) - 1
	h.Stats.Years = h.Stats.Eras * StepYears
	h.Stats.Polities = len(h.Polities)
	h.Stats.Provinces = n
	for _, p := range h.Polities {
		if p.Empire {
			h.Stats.Empires++
		}
	}
}

// seatIn is where a polity sat in an era: its last seat (today's capital for
// a country of today) when it holds that, else its first, else its province
// settled first.
func (w *writer) seatIn(e, id int, provs []int) int {
	owner := w.h.Eras[e].Owner
	for _, s := range []int{w.lastSeat[id], w.capital[id]} {
		if s >= 0 && owner[s] == id {
			return s
		}
	}
	return w.oldest(provs)
}

// order puts an era's events in a fixed order: the great changes first.
func order(events []world.Event) []world.Event {
	rank := map[string]int{world.EventCollapse: 0, world.EventUnite: 1, world.EventConquest: 2, world.EventWar: 3, world.EventSplit: 4,
		world.EventRise: 5, world.EventColony: 6, world.EventSettle: 7, world.EventMine: 8}
	sort.SliceStable(events, func(i, j int) bool { return rank[events[i].Kind] < rank[events[j].Kind] })
	return events
}

func contains(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func without(names []string, drop string) []string {
	var out []string
	for _, n := range names {
		if n != drop {
			out = append(out, n)
		}
	}
	return out
}

// listNames is "A", "A and B", "A, B and C", or past three "A, B and 4 others".
func listNames(names []string, others string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2, 3:
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	return names[0] + ", " + names[1] + " and " + itoa(len(names)-2) + " " + others
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
