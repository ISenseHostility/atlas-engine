// Package history is stage 14: how the present countries came to be. It is
// played forward. The first states rise in the cradles of the cultures and
// spread over the land as it is settled; they conquer each other, break
// apart, gather into empires that fall again, fight over what lies in the
// ground and push into the wild beyond today's borders. What happens is not
// decided by the map of today, but where it ends is: every piece of land has
// an era in which it passes for good to the country that holds it now, and
// until that era anyone may hold it. So a country of today may rise late out
// of an empire, hold land that is another's now, or lose its own for a
// while, and the last era is still exactly the map the countries stage drew.
//
// The unit of land is the province: a town and the land of its country
// nearest to it. Provinces never split, so every border of the past runs
// along a border of today or between two towns of one country. Beside them
// are the marches: stretches of land no country holds today, at the edge of
// the wild, which a state of the past may hold for a while and give up.
package history

import (
	"context"
	"math"
	"math/rand/v2"
	"sort"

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
func (Stage) Version() int        { return 3 }
func (Stage) Deps() []string      { return []string{"countries", "resources", "nature", "trade1"} }
func (Stage) ParamKeys() []string { return []string{"historyCenturies", "historyTurmoil", "disasters"} }

// StepYears is the time between two eras.
const StepYears = 50

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	in4 := World{Countries: in.Get("countries").(*world.Countries)}
	if told := in4.Countries.Told; told != nil {
		// The history that made the map: it was played when the map was drawn.
		progress(1, "done")
		return told, nil
	}
	in4.Resources, _ = in.Get("resources").(*world.Resources)
	in4.Nature, _ = in.Get("nature").(*world.Nature)
	in4.Trade, _ = in.Get("trade1").(*world.Trade)
	h := WriteWorld(in4, Options{Eras: 100 / StepYears * p.HistoryCenturies, Turmoil: p.HistoryTurmoil, Disasters: p.Disasters}, r)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(1, "done")
	return h, nil
}

// How often, per era and at full turmoil, each kind of change comes about.
const (
	// Chance that an empire is founded somewhere: a state brings two to
	// four of its neighbours under it.
	empireChance = 0.45
	// Per empire: chance that it falls apart, twice that for one holding
	// empireShare of the land. A state that is no empire falls apart only
	// when it has grown large, half as often at bigShare.
	breakupChance = 0.14
	// Per state: chance that it conquers a weaker neighbour, reached in
	// full by a state of conquestFull provinces.
	conquestChance = 0.2
	conquestFull   = 5.0
	// Per state of three provinces or more: chance that a far part of it
	// breaks away, more often the larger it is.
	splitChance = 0.09
	// Chance that newly settled land with a state beside it founds a state
	// of its own instead of joining that one.
	riseChance = 0.22
	// Per march: chance that the state beside it pushes into it.
	marchChance = 0.07
	// Share of the history over which the land fills up; the rest has no
	// unclaimed land left that will ever be claimed.
	settleShare = 0.6
	// The most states one era holds: their ids fit a byte with water and
	// unclaimed land.
	maxStates = 250
	// Shares of all the land: a state past bigShare breaks up the more
	// often the larger it is; no empire is founded larger than empireShare,
	// and no state grows past maxShare by conquest.
	bigShare    = 0.06
	empireShare = 0.22
	maxShare    = 0.25

	// The marches: how far into the wild beyond the countries of today a
	// state of the past may reach, km, the most marches a world has, and
	// the stream their names are drawn from.
	marchReachKm = 400.0
	maxMarches   = 60
	streamMarch  = 46
)

// writer holds the history while it is written.
type writer struct {
	co    *world.Countries
	g     *grid.Grid
	r     *rand.Rand
	names *countries.StateNamer
	h     *world.History

	// The land that passes from state to state: the provinces, then the
	// marches. n is the number of provinces, and every list below runs over
	// both.
	n        int
	cell     []int32 // the town, or where the outpost of a march stood
	label    []string
	area     []float64 // km²
	folk     []float64 // living there today
	culture  []int
	lon, lat []float64
	adj      [][]int32 // the land next to each, over land or along a sea lane
	// reach is how far each lies from the cradles as settlement travels, and
	// open the era from which a state may hold it.
	reach []float64
	open  []int
	// dest is the country a province ends in, 0 for a march. lock is the era
	// in which a province passes to that country for good, and for a march
	// the era it is given up; locked says that era has come, and spent that
	// a march has had its time.
	dest, lock    []int
	locked, spent []bool
	owner         []int   // who holds what in the era being worked out
	start         []int   // who held it when that era began
	hist          [][]int // and in every era before it
	// By polity id: home is the capital of today of a country, -1 for a
	// state of the past; capital the seat as of the era being worked out,
	// -1 for a country that has not risen; born the era it began in.
	home, capital, born []int
	now                 int // the era being worked out
	// due is the era laid down for each country of today to rise in, by
	// id, and early how many eras before it the country may rise.
	due   []int
	early int
	// The seat of each polity in each era, and per province the size of the
	// state seated there (0 for none, negative for an empire).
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
	// The streams the wars over deposits and the plan of the ending are
	// drawn from.
	tradeR, planR *rand.Rand
	// By province: site is the route finder's site of its town, wealth the
	// wealth index of the country it lies in today (100 where it is not
	// known), deposit the richest named deposit in it (an index into the
	// countries' deposits, -1 for none) and port whether its town has a
	// harbour.
	site    []int
	wealth  []float64
	deposit []int
	port    []bool
	risk    map[string][]float64
	land    float64 // km² of all provinces
	// By march: the people living on it today, and once the marches no
	// state ever held are dropped, the place of each that is kept.
	marchFolk []float64
	marchNode []int
	// free says the ending is open, and rise how often new land founds a
	// state of its own. lands is the land of each town, when the provinces
	// are not shared out by distance, and tempers how each people bears
	// itself, by culture id; both may be nil.
	free    bool
	rise    float64
	target  int
	lands   []int32
	tempers []Temper
}

// share is the part of all the provinces' land that some land covers.
func (w *writer) share(nodes []int) float64 {
	a := 0.0
	for _, k := range nodes {
		a += w.area[k]
	}
	return a / math.Max(w.land, 1)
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
	// Lands, when given, is the land of each town: per cell the cell of the
	// town it goes with, -1 for none (see countries.Stage.TownLands). The
	// provinces are then these, and not each country's land shared out
	// among its towns by distance.
	Lands []int32
	// Tempers, when given, is how each people bears itself, by culture id
	// (0 for no culture).
	Tempers []Temper
}

// Temper is how a people bears itself in the history.
type Temper struct {
	// Race is what manner of people they are, "" for none told: peoples of
	// one race stand together, and a state holds its own kind more easily
	// than strangers.
	Race string
	// War is how readily a state of theirs conquers, against 1, and Hold
	// how hard their land is to take, against 1.
	War, Hold float64
	// Raid is what they do to a state they conquer, "" for "conquered".
	Raid string
}

// Options are the settings of a history: how many eras, how restless, 0…1,
// and how often calamity strikes, 0…1.
type Options struct {
	Eras      int
	Turmoil   float64
	Disasters float64
	// Free leaves the ending open. No land is bound for the country that
	// holds it on the map the history is written on: the states that last
	// to the final era are the countries of today, and the map is drawn
	// again from them (see Today).
	Free bool
	// Rise is how often newly settled land with a state beside it founds a
	// state of its own; 0 for the usual.
	Rise float64
	// Target is about how many states an open history should end with; 0
	// leaves it to chance. The fewer states stand against it, the seldomer
	// one is conquered and the more often one breaks away or rises, and the
	// other way round.
	Target int
}

// Write writes a history of eras on the finished map co, from the map
// alone. eras 0 writes the provinces and no history.
func Write(co *world.Countries, eras int, turmoil float64, r *rand.Rand) *world.History {
	return WriteWorld(World{Countries: co}, Options{Eras: eras, Turmoil: turmoil}, r)
}

// WriteWorld writes a history on a finished world.
func WriteWorld(in World, opt Options, r *rand.Rand) *world.History {
	return Play(in, opt, r).Finish(nil)
}

// Played is a history whose states have risen and fallen, before its towns
// and its people are counted.
type Played struct {
	w    *writer
	base uint64
	eras int
}

// Play plays the states of a history through its eras. Finish counts the
// towns and the people and hands the history out.
func Play(in World, opt Options, r *rand.Rand) *Played {
	co, eras := in.Countries, opt.Eras
	w := &writer{co: co, g: grid.Get(co.Level), r: r, turmoil: opt.Turmoil, na: in.Nature, tr: in.Trade, res: in.Resources,
		free: opt.Free && eras > 0, rise: riseChance, target: opt.Target, lands: in.Lands, tempers: in.Tempers,
		h: &world.History{Level: co.Level, StepYears: StepYears, Disasters: []world.Disaster{}}}
	if opt.Rise > 0 {
		w.rise = opt.Rise
	}
	w.h.Free = w.free
	base := r.Uint64()
	w.names = countries.NewStateNamer(co, base)
	// What is added to the political history draws from streams of its own.
	stream := func(n uint64) *rand.Rand { return rand.New(rand.NewPCG(base, n)) }
	w.dr, w.tradeR, w.planR = stream(12), stream(13), stream(15)
	if in.Nature != nil && in.Trade != nil {
		w.disasterRate = opt.Disasters
	}
	w.provinces()
	if eras > 0 && opt.Turmoil > 0 {
		w.marchland()
	}
	w.links()
	w.settle(eras)
	w.present()
	w.ground()
	w.run(eras)
	w.conclude()
	sort.SliceStable(w.h.Disasters, func(a, b int) bool { return w.h.Disasters[a].YearsAgo > w.h.Disasters[b].YearsAgo })
	for e := range w.h.Eras {
		w.h.Eras[e].YearsAgo = (eras - e) * StepYears
	}
	if eras > 0 {
		w.h.Eras[0].Events = w.dawn()
	}
	return &Played{w: w, base: base, eras: eras}
}

// Finish counts the towns and the people of every era and hands the history
// out. today is the map of today where it was drawn after the history was
// played, from what Today gave: the towns then end as large as that map
// counts them, and the states still standing take its colours. nil is the
// map the history was played on.
func (p *Played) Finish(today *world.Countries) *world.History {
	w := p.w
	if today != nil && today.Level == w.co.Level {
		w.co = today
		w.recount()
	}
	stream := func(n uint64) *rand.Rand { return rand.New(rand.NewPCG(p.base, n)) }
	w.tenures()
	w.lifetimes()
	w.colour()
	w.seats()
	w.towns(stream(11))
	w.mines(stream(14))
	w.reigns(p.base)
	w.describe()
	w.count()
	return w.h
}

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
	var byCell map[int32]int
	if len(w.lands) == g.N {
		byCell = make(map[int32]int, len(towns))
		for k, t := range towns {
			byCell[t.cell] = k
		}
	}
	for i := 0; i < g.N; i++ {
		id := co.Country[i]
		switch {
		case id == world.CountryWater:
			h.Province[i] = world.ProvinceWater
		case id == world.CountryUnclaimed || int(id) > len(co.Table) || len(byCountry[id]) == 0:
			h.Province[i] = world.ProvinceNone
		default:
			best, near := -1, -2.0
			if byCell != nil {
				// Its town's land, as it was grown.
				if k, ok := byCell[w.lands[i]]; ok {
					best = k
				}
			}
			for _, k := range byCountry[id] {
				if byCell != nil && near == -2.0 && best >= 0 {
					break
				}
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
		w.land += h.Provinces[k].AreaKm2
	}
}

// marchland cuts the edge of the wild into marches: the land no country
// holds today that people can live on, within reach of the countries. Each
// is about as large as a province and has the spot the most can live on as
// its outpost.
func (w *writer) marchland() {
	co, g, h := w.co, w.g, w.h
	n := len(h.Provinces)
	if n == 0 || len(co.Density) != g.N {
		return
	}
	wild := func(i int32) bool { return co.Country[i] == world.CountryUnclaimed && co.Density[i] > 0 }
	cellKm := co.RadiusKm * math.Sqrt(4*math.Pi/float64(g.N))
	hops := min(12, max(2, int(math.Round(marchReachKm/cellKm))))
	in := make([]bool, g.N)
	var ring, next, cells []int32
	for i := 0; i < g.N; i++ {
		if h.Province[i] < 0 {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if !in[j] && wild(j) {
				in[j] = true
				ring = append(ring, j)
			}
		}
	}
	for d := 1; len(ring) > 0; d++ {
		cells = append(cells, ring...)
		next = next[:0]
		if d < hops {
			for _, i := range ring {
				for _, j := range g.Neighbors(int(i)) {
					if !in[j] && wild(j) {
						in[j] = true
						next = append(next, j)
					}
				}
			}
		}
		ring, next = next, ring
	}
	if len(cells) == 0 {
		return
	}
	sizes := make([]float64, n)
	for k, p := range h.Provinces {
		sizes[k] = p.AreaKm2
	}
	sort.Float64s(sizes)
	typical := sizes[n/2]
	// The outposts: the best ground first, none close to another.
	sort.Slice(cells, func(a, b int) bool {
		if da, db := co.Density[cells[a]], co.Density[cells[b]]; da != db {
			return da > db
		}
		return cells[a] < cells[b]
	})
	near := math.Cos(1.5 * math.Sqrt(typical/math.Pi) / co.RadiusKm)
	var seeds []int32
	for _, c := range cells {
		if len(seeds) >= maxMarches {
			break
		}
		free := true
		for _, s := range seeds {
			if g.Pos[c].Dot(g.Pos[s]) > near {
				free = false
				break
			}
		}
		if free {
			seeds = append(seeds, c)
		}
	}
	// Each takes the land nearest it over the wild.
	march := make([]int32, g.N)
	for i := range march {
		march[i] = -1
	}
	queue := append([]int32(nil), seeds...)
	for j, s := range seeds {
		march[s] = int32(j)
	}
	for i := 0; i < len(queue); i++ {
		c := queue[i]
		for _, j := range g.Neighbors(int(c)) {
			if in[j] && march[j] < 0 {
				march[j] = march[c]
				queue = append(queue, j)
			}
		}
	}
	size, folk := make([]float64, len(seeds)), make([]float64, len(seeds))
	for _, c := range queue {
		a := float64(g.Area[c]) * co.RadiusKm * co.RadiusKm
		size[march[c]] += a
		folk[march[c]] += float64(co.Density[c]) * a
	}
	// A sliver is no march.
	deg := 180 / math.Pi
	renum := make([]int32, len(seeds))
	for j, s := range seeds {
		if size[j] < 0.25*typical {
			renum[j] = -1
			continue
		}
		renum[j] = int32(len(h.Marches))
		culture := 0
		if co.Culture != nil {
			if c := int(co.Culture[s]); c >= 1 && c <= len(co.Cultures) {
				culture = c
			}
		}
		lon, lat := geo.LonLat(g.Pos[s])
		h.Marches = append(h.Marches, world.March{Name: w.names.Place(culture, streamMarch, s), Cell: s, Lon: lon * deg, Lat: lat * deg,
			Culture: culture, AreaKm2: math.Round(size[j]), From: -1, To: -1})
		w.marchFolk = append(w.marchFolk, math.Round(folk[j]))
	}
	if len(h.Marches) == 0 {
		return
	}
	for i, m := range march {
		if m >= 0 {
			march[i] = renum[m]
		}
	}
	h.March = march
}

// links lists the land the history moves, provinces and marches, and what
// lies next to what.
func (w *writer) links() {
	h, g := w.h, w.g
	w.n = len(h.Provinces)
	total := w.n + len(h.Marches)
	w.cell, w.label, w.culture = make([]int32, total), make([]string, total), make([]int, total)
	w.area, w.folk, w.lon, w.lat = make([]float64, total), make([]float64, total), make([]float64, total), make([]float64, total)
	for k, p := range h.Provinces {
		w.cell[k], w.label[k], w.culture[k] = p.Town, p.Name, p.Culture
		w.area[k], w.folk[k], w.lon[k], w.lat[k] = p.AreaKm2, p.People, p.Lon, p.Lat
	}
	for j, m := range h.Marches {
		k := w.n + j
		w.cell[k], w.label[k], w.culture[k] = m.Cell, m.Name, m.Culture
		w.area[k], w.folk[k], w.lon[k], w.lat[k] = m.AreaKm2, w.marchFolk[j], m.Lon, m.Lat
	}
	node := func(i int32) int32 {
		if p := h.Province[i]; p >= 0 {
			return p
		}
		if h.March != nil && h.March[i] >= 0 {
			return int32(w.n) + h.March[i]
		}
		return -1
	}
	seen := make([]map[int32]bool, total)
	for k := range seen {
		seen[k] = map[int32]bool{}
	}
	link := func(a, b int32) {
		if a != b && a >= 0 && b >= 0 && !seen[a][b] {
			seen[a][b], seen[b][a] = true, true
		}
	}
	for i := 0; i < g.N; i++ {
		if a := node(int32(i)); a >= 0 {
			for _, j := range g.Neighbors(i) {
				link(a, node(j))
			}
		}
	}
	for _, lane := range w.co.LanePaths {
		if len(lane) >= 2 {
			link(h.Province[lane[0]], h.Province[lane[len(lane)-1]])
		}
	}
	w.adj = make([][]int32, total)
	for k := range seen {
		for b := range seen[k] {
			w.adj[k] = append(w.adj[k], b)
		}
		sort.Slice(w.adj[k], func(i, j int) bool { return w.adj[k][i] < w.adj[k][j] })
	}
	w.owner, w.dest, w.lock, w.open = make([]int, total), make([]int, total), make([]int, total), make([]int, total)
	w.locked, w.spent, w.reach = make([]bool, total), make([]bool, total), make([]float64, total)
}

// settle works out when each province was first held by a state, and from
// when a march may be. Settlement spreads from the cradles, the provinces
// the cultures spread from, along the links between the land; it goes
// faster into crowded land than into empty, and slower over the sea. The
// land is full after settleShare of the eras.
func (w *writer) settle(eras int) {
	h := w.h
	n := w.n
	total := len(w.cell)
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

	// Crowded land fills first: the quantile of its density, 0…1.
	density := make([]float64, total)
	rank := make([]int, total)
	for k := range rank {
		density[k] = w.folk[k] / math.Max(w.area[k], 1)
		rank[k] = k
	}
	sort.SliceStable(rank, func(i, j int) bool { return density[rank[i]] < density[rank[j]] })
	crowd := make([]float64, total)
	for q, k := range rank {
		crowd[k] = float64(q) / math.Max(1, float64(total-1))
	}

	dist := w.reach
	done := make([]bool, total)
	for k := range dist {
		dist[k] = math.Inf(1)
	}
	for _, c := range cradles {
		dist[c] = 0
	}
	// A few hundred at most: a plain scan finds the next.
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
			step := w.km(w.cell[cur], w.cell[b]) / (0.35 + 0.65*crowd[b])
			if !w.landLinked(cur, int(b)) {
				step *= 1.5
			}
			if d := dist[cur] + step; d < dist[b] {
				dist[b] = d
			}
		}
	}
	far := 0.0
	for _, d := range dist[:n] {
		if !math.IsInf(d, 1) {
			far = math.Max(far, d)
		}
	}
	span := float64(eras) * settleShare
	for k := range dist {
		f := 1.0 // out of reach of every cradle: settled by the last wave
		if !math.IsInf(dist[k], 1) && far > 0 {
			f = math.Min(1, dist[k]/far)
		}
		w.open[k] = int(math.Round(math.Pow(f, 0.85) * span))
		switch {
		case taken[k]:
			w.open[k] = 0
		case k >= n:
			w.open[k]++ // the wild is entered after the land beside it
		}
		if k < n {
			h.Provinces[k].Settled = w.open[k]
		}
	}
}

// landLinked reports whether two pieces of land share a border on land.
func (w *writer) landLinked(a, b int) bool {
	// Two linked only by a sea lane lie far apart compared with their size.
	reach := 3 * math.Sqrt(w.area[a]+w.area[b])
	return w.km(w.cell[a], w.cell[b]) <= reach
}

// present makes every country of today a polity. It holds nothing yet: it
// rises when the first of its land passes to it.
func (w *writer) present() {
	co, h := w.co, w.h
	w.home, w.capital, w.born = []int{-1}, []int{-1}, []int{0} // polity ids start at 1
	if w.free {
		// No land is bound for anyone: the states are those that rise.
		for k := range w.lock {
			w.lock[k] = math.MaxInt32
		}
		return
	}
	for _, c := range co.Table {
		h.Polities = append(h.Polities, world.Polity{ID: c.ID, Name: c.Name, Culture: c.Culture, Color: c.Color, Country: c.ID})
		w.home = append(w.home, int(h.Province[c.Capital]))
		w.capital = append(w.capital, -1)
		w.born = append(w.born, 0)
	}
	for k, p := range h.Provinces {
		w.dest[k] = p.Country
	}
	for k := w.n; k < len(w.lock); k++ {
		w.lock[k] = math.MaxInt32 // a march is given up some time after it is taken
	}
}

// newPolity adds a state of the past with its seat in a province.
func (w *writer) newPolity(seat, moment int, empire bool) int {
	name := w.names.Name(w.culture[seat], w.cell[seat], moment)
	if empire {
		name = "Empire of " + name
	}
	id := len(w.h.Polities) + 1
	w.h.Polities = append(w.h.Polities, world.Polity{ID: id, Name: name, Culture: w.culture[seat], Empire: empire})
	w.home = append(w.home, -1)
	w.capital = append(w.capital, seat)
	w.born = append(w.born, w.now)
	return id
}

// holdings lists the land each polity holds in the era being worked out,
// marches and all, by id.
func (w *writer) holdings() map[int][]int {
	held := map[int][]int{}
	for k, o := range w.owner {
		if o > 0 {
			held[o] = append(held[o], k)
		}
	}
	return held
}

// provsOf picks the provinces out of some land.
func (w *writer) provsOf(nodes []int) []int {
	var out []int
	for _, k := range nodes {
		if k < w.n {
			out = append(out, k)
		}
	}
	return out
}

// holds reports whether a polity holds a province.
func (w *writer) holds(id int) bool {
	for _, o := range w.owner[:w.n] {
		if o == id {
			return true
		}
	}
	return false
}

// room reports whether the era has room for one more state.
func (w *writer) room() bool {
	seen := map[int]bool{}
	for _, o := range w.owner[:w.n] {
		if o > 0 {
			seen[o] = true
		}
	}
	return len(seen) < maxStates
}

func (w *writer) people(nodes []int) float64 {
	sum := 0.0
	for _, k := range nodes {
		sum += w.folk[k]
	}
	return sum
}

// labels names some land.
func (w *writer) labels(nodes []int) []string {
	names := make([]string, len(nodes))
	for i, k := range nodes {
		names[i] = w.label[k]
	}
	return names
}

// refs names some polities as a sentence does.
func (w *writer) refs(ids []int) []string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = w.ref(id)
	}
	return names
}

// neighbours lists the polities next to some land of one, in id order.
func (w *writer) neighbours(nodes []int, self int) []int {
	set := map[int]bool{}
	for _, k := range nodes {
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

func (w *writer) event(kind, text string, node int, polities ...int) world.Event {
	return world.Event{Kind: kind, Text: text, Lon: w.lon[node], Lat: w.lat[node], Polities: polities}
}

// seat is where a polity sits in the era being worked out: a country of
// today in its capital of today once it holds that, anyone in the seat it
// had while it still holds it, and else in its most crowded town. -1 for a
// polity without a province.
func (w *writer) seat(id int, nodes []int) int {
	if home := w.home[id]; home >= 0 && w.owner[home] == id {
		w.capital[id] = home
		return home
	}
	if s := w.capital[id]; s >= 0 && w.owner[s] == id {
		return s
	}
	best := -1
	for _, k := range nodes {
		if k < w.n && (best < 0 || w.folk[k] > w.folk[best]) {
			best = k
		}
	}
	if best >= 0 {
		w.capital[id] = best
	}
	return best
}

// pieces splits land into the groups linked among themselves, the one
// holding seat first (the largest for a seat of -1).
func (w *writer) pieces(nodes []int, seat int) [][]int {
	in := make(map[int]bool, len(nodes))
	for _, k := range nodes {
		in[k] = true
	}
	seen := map[int]bool{}
	var parts [][]int
	for _, start := range nodes {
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
	first := 0
	for i, part := range parts {
		if seat >= 0 && contains(part, seat) {
			first = i
			break
		}
		if seat < 0 && len(part) > len(parts[first]) {
			first = i
		}
	}
	if len(parts) > 1 {
		parts[0], parts[first] = parts[first], parts[0]
	}
	return parts
}

// tenures notes when each march was held, and drops the marches no state
// ever reached.
func (w *writer) tenures() {
	h := w.h
	place := make([]int32, len(h.Marches))
	var kept []world.March
	for j, m := range h.Marches {
		m.From, m.To = -1, -1
		for e, full := range w.hist {
			if full[w.n+j] > 0 {
				if m.From < 0 {
					m.From = e
				}
				m.To = e
			}
		}
		place[j] = -1
		if m.From >= 0 {
			place[j] = int32(len(kept))
			kept = append(kept, m)
			w.marchNode = append(w.marchNode, w.n+j)
		}
	}
	for i, m := range h.March {
		if m >= 0 {
			h.March[i] = place[m]
		}
	}
	for e := range h.Eras {
		row := make([]int, len(kept))
		for j, node := range w.marchNode {
			row[j] = w.hist[e][node]
		}
		h.Eras[e].Marches = row
	}
	h.Marches = kept
	if len(kept) == 0 {
		h.March = nil
	}
	h.Stats.Marches = len(kept)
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
	for _, full := range w.hist {
		for a, nbs := range w.adj {
			oa := full[a]
			if oa == 0 {
				continue
			}
			for _, b := range nbs {
				if ob := full[b]; ob > 0 && ob != oa {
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
	land := w.land
	for e := range h.Eras {
		era := &h.Eras[e]
		held := w.holdingsOf(era.Owner)
		ids := alive(held)
		// The marches a state holds count to its land.
		wild := map[int]float64{}
		for j, o := range era.Marches {
			if o > 0 {
				wild[o] += h.Marches[j].AreaKm2
			}
		}
		era.States = make([]world.EraState, 0, len(ids))
		for i, id := range ids {
			provs := held[id]
			st := world.EraState{ID: i + 1, Polity: id, Provinces: len(provs), AreaKm2: wild[id]}
			var c geo.Vec3
			for _, k := range provs {
				st.AreaKm2 += h.Provinces[k].AreaKm2
				st.People += era.People[k]
				c = c.Add(centre[k])
			}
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
		if p.Country > 0 && p.From > 0 {
			h.Stats.Risen++
		}
	}
}

// order puts an era's events in a fixed order: the great changes first.
func order(events []world.Event) []world.Event {
	rank := map[string]int{world.EventCollapse: 0, world.EventUnite: 1, world.EventConquest: 2, world.EventWar: 3, world.EventSplit: 4,
		world.EventRise: 5, world.EventColony: 6, world.EventSettle: 7, world.EventLeave: 8, world.EventMine: 9}
	sort.SliceStable(events, func(i, j int) bool { return rank[events[i].Kind] < rank[events[j].Kind] })
	return events
}
