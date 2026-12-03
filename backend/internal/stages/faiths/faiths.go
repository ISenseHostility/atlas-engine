// Package faiths is the stage after history that tells how religions rose
// and spread. A few faiths are preached at the dawn of the history in the
// seats of the first great states; others begin later, when a ruler takes up
// a new teaching. A faith spreads to the provinces beside it, and a state
// draws the land it holds to its own faith. Now and then the followers in one
// state break away, more often in a time of turmoil. One step per era, the
// last the present, so the Religion layer follows the timeline.
package faiths

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

const (
	maxFaiths = 24
	// Rounds of spreading between two eras.
	rounds = 3
	// How strongly a province keeps its faith, and how strongly its state,
	// its neighbours and its people's kinship with a faith's hearth pull.
	inertia, statePull, neighbourPull, kinPull = 1.1, 1.4, 1.0, 0.35
	// A faith needs this many provinces to split.
	splitFrom = 6
)

type Stage struct{}

func (Stage) Name() string   { return "faiths" }
func (Stage) Version() int   { return 1 }
func (Stage) Deps() []string { return []string{"countries", "history"} }
func (Stage) ParamKeys() []string {
	return []string{"faithCount", "historyTurmoil"}
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	return Spread(in.Get("countries").(*world.Countries), in.Get("history").(*world.History), p.FaithCount, p.HistoryTurmoil, r), nil
}

type spreader struct {
	co    *world.Countries
	h     *world.History
	r     *rand.Rand
	adj   [][]int32
	names *countries.StateNamer
	out   *world.Faiths
	cur   []uint8 // the faith of each province now
	// The founded faiths' hearth cultures, by faith id - 1.
	culture []int
}

// Spread writes the faiths of a history.
func Spread(co *world.Countries, h *world.History, founders int, turmoil float64, r *rand.Rand) *world.Faiths {
	n := len(h.Provinces)
	s := &spreader{co: co, h: h, r: r, cur: make([]uint8, n),
		out:   &world.Faiths{Level: h.Level, Province: h.Province, Faiths: []world.Faith{}, Countries: make([]world.CountryFaith, len(co.Table))},
		names: countries.NewStateNamer(co, r.Uint64())}
	for _, p := range h.Polities {
		s.names.Taken(strings.Fields(p.Name)...)
	}
	s.links()
	if founders < 1 {
		founders = 1
	}

	// The eras, oldest first; a world without a history has only the present.
	type moment struct {
		yearsAgo int
		owner    []int
		seats    map[int]int // polity id → its seat's province
	}
	var moments []moment
	for _, e := range h.Eras {
		seats := map[int]int{}
		for _, st := range e.States {
			seats[st.Polity] = st.Capital
		}
		moments = append(moments, moment{e.YearsAgo, e.Owner, seats})
	}
	if len(moments) == 0 {
		owner := make([]int, n)
		seats := map[int]int{}
		for k, p := range h.Provinces {
			owner[k] = p.Country
		}
		for c, row := range co.Table {
			for k, p := range h.Provinces {
				if p.Town == row.Capital {
					seats[c+1] = k
				}
			}
		}
		moments = []moment{{0, owner, seats}}
	}

	for t, m := range moments {
		var events []world.Event
		if t == 0 {
			events = append(events, s.dawn(m.yearsAgo, m.owner, m.seats, founders)...)
		} else if len(s.out.Faiths) < maxFaiths && s.r.Float64() < 0.06+0.08*turmoil {
			if ev, ok := s.convert(t, m.yearsAgo, m.owner, m.seats); ok {
				events = append(events, ev)
			}
		}
		passes := rounds
		if len(moments) == 1 {
			passes = 12 // only the present: let the faiths reach their land
		}
		before := s.stateFaiths(m.owner, m.seats)
		for range passes {
			s.round(m.owner, m.seats)
		}
		if t > 0 && len(s.out.Faiths) < maxFaiths && s.r.Float64() < 0.2*turmoil {
			if ev, ok := s.schism(t, m.yearsAgo, m.owner, m.seats); ok {
				events = append(events, ev)
			}
		}
		events = append(events, s.turned(before, m.owner, m.seats)...)
		s.out.Steps = append(s.out.Steps, world.FaithStep{YearsAgo: m.yearsAgo, Faith: append([]uint8(nil), s.cur...), Events: events})
		for k := range events {
			events[k].Polities = append([]int{}, events[k].Polities...)
		}
	}
	s.today()
	return s.out
}

// links finds the provinces beside each other, by land and by sea lane.
func (s *spreader) links() {
	g := grid.Get(s.h.Level)
	n := len(s.h.Provinces)
	seen := make([]map[int32]bool, n)
	for k := range seen {
		seen[k] = map[int32]bool{}
	}
	link := func(a, b int32) {
		if a != b && a >= 0 && b >= 0 {
			seen[a][b], seen[b][a] = true, true
		}
	}
	for i := 0; i < g.N; i++ {
		if a := s.h.Province[i]; a >= 0 {
			for _, j := range g.Neighbors(i) {
				link(a, s.h.Province[j])
			}
		}
	}
	for _, lane := range s.co.LanePaths {
		if len(lane) >= 2 {
			link(s.h.Province[lane[0]], s.h.Province[lane[len(lane)-1]])
		}
	}
	s.adj = make([][]int32, n)
	for k := range seen {
		for b := range seen[k] {
			s.adj[k] = append(s.adj[k], b)
		}
		slices.Sort(s.adj[k])
	}
}

// found starts a faith in a province. parent is 0 for a new teaching.
func (s *spreader) found(prov, step, yearsAgo, parent int, name string) int {
	id := len(s.out.Faiths) + 1
	p := s.h.Provinces[prov]
	root := id
	if parent > 0 {
		root = s.out.Faiths[parent-1].Root
	}
	s.out.Faiths = append(s.out.Faiths, world.Faith{ID: id, Name: name, Parent: parent, Root: root, Step: step, YearsAgo: yearsAgo,
		Hearth: prov, Lon: p.Lon, Lat: p.Lat})
	s.culture = append(s.culture, p.Culture)
	s.cur[prov] = uint8(id)
	return id
}

var forms = []string{"The Way of %s", "Teachings of %s", "The %s Rite", "Church of %s", "The Light of %s", "Faith of %s"}

// newName draws the name of a new teaching after its prophet, in the
// language of the province it begins in.
func (s *spreader) newName(prov int) string {
	p := s.h.Provinces[prov]
	prophet := s.names.Place(p.Culture, 31, p.Town+int32(len(s.out.Faiths))*7919)
	return fmt.Sprintf(forms[(int(p.Town)+len(s.out.Faiths))%len(forms)], prophet)
}

// dawn preaches the first faiths in the seats of the most populous states,
// of different peoples where it can, and far apart.
func (s *spreader) dawn(yearsAgo int, owner []int, seats map[int]int, count int) []world.Event {
	type seat struct {
		prov   int
		people float64
	}
	var cands []seat
	for polity, prov := range seats {
		people := 0.0
		for k, o := range owner {
			if o == polity {
				people += s.h.Provinces[k].People
			}
		}
		cands = append(cands, seat{prov, people})
	}
	if len(cands) == 0 {
		// No states yet: the most crowded provinces.
		for k, p := range s.h.Provinces {
			cands = append(cands, seat{k, p.People})
		}
	}
	slices.SortFunc(cands, func(a, b seat) int {
		if d := cmp.Compare(b.people, a.people); d != 0 {
			return d
		}
		return cmp.Compare(a.prov, b.prov)
	})
	var events []world.Event
	cultures := map[int]bool{}
	for pass := 0; pass < 2 && len(s.out.Faiths) < count; pass++ {
		for _, c := range cands {
			if len(s.out.Faiths) >= count {
				break
			}
			p := s.h.Provinces[c.prov]
			if s.cur[c.prov] != 0 || (pass == 0 && cultures[p.Culture]) || s.tooNear(c.prov) {
				continue
			}
			cultures[p.Culture] = true
			name := s.newName(c.prov)
			id := s.found(c.prov, 0, yearsAgo, 0, name)
			events = append(events, world.Event{Kind: "faith", Text: fmt.Sprintf("%s is first preached in %s.", name, p.Name), Lon: p.Lon, Lat: p.Lat})
			_ = id
		}
	}
	return events
}

// tooNear says whether a province lies within a few links of a faith's hearth.
func (s *spreader) tooNear(prov int) bool {
	hearths := map[int]bool{}
	for _, f := range s.out.Faiths {
		hearths[f.Hearth] = true
	}
	frontier, seen := []int{prov}, map[int]bool{prov: true}
	for depth := 0; depth < 4; depth++ {
		var next []int
		for _, a := range frontier {
			if hearths[a] {
				return true
			}
			for _, b := range s.adj[a] {
				if !seen[int(b)] {
					seen[int(b)] = true
					next = append(next, int(b))
				}
			}
		}
		frontier = next
	}
	return false
}

// stateFaiths is the faith of each state's seat.
func (s *spreader) stateFaiths(owner []int, seats map[int]int) map[int]uint8 {
	out := map[int]uint8{}
	for polity, prov := range seats {
		out[polity] = s.cur[prov]
	}
	return out
}

// round lets every province weigh the faiths around it once.
func (s *spreader) round(owner []int, seats map[int]int) {
	state := s.stateFaiths(owner, seats)
	next := append([]uint8(nil), s.cur...)
	score := map[uint8]float64{}
	for k := range s.cur {
		clear(score)
		if f := s.cur[k]; f != 0 {
			score[f] += inertia
		}
		if len(s.adj[k]) > 0 {
			each := neighbourPull / float64(len(s.adj[k]))
			for _, b := range s.adj[k] {
				if f := s.cur[b]; f != 0 {
					score[f] += each
				}
			}
		}
		if f := state[owner[k]]; owner[k] > 0 && f != 0 {
			score[f] += statePull
		}
		best, bestScore := s.cur[k], -1.0
		// In id order, so the outcome does not hang on the map's order.
		ids := make([]int, 0, len(score))
		for f := range score {
			ids = append(ids, int(f))
		}
		sort.Ints(ids)
		for _, id := range ids {
			v := score[uint8(id)]
			if s.culture[s.out.Faiths[id-1].Root-1] == s.h.Provinces[k].Culture && s.h.Provinces[k].Culture != 0 {
				v += kinPull
			}
			v += 0.25 * s.r.Float64()
			if v > bestScore {
				best, bestScore = uint8(id), v
			}
		}
		// A province with a faith gives it up only to a clearly stronger one.
		if best != s.cur[k] && s.cur[k] != 0 && bestScore < score[s.cur[k]]+0.6 {
			best = s.cur[k]
		}
		next[k] = best
	}
	s.cur = next
}

// convert has the ruler of a populous state take up a new teaching.
func (s *spreader) convert(step, yearsAgo int, owner []int, seats map[int]int) (world.Event, bool) {
	var polities []int
	for polity := range seats {
		polities = append(polities, polity)
	}
	sort.Ints(polities)
	if len(polities) == 0 {
		return world.Event{}, false
	}
	weight := make([]float64, len(polities))
	total := 0.0
	for i, polity := range polities {
		for k, o := range owner {
			if o == polity {
				weight[i] += s.h.Provinces[k].People
			}
		}
		total += weight[i]
	}
	if total <= 0 {
		return world.Event{}, false
	}
	x := s.r.Float64() * total
	pick := 0
	for i, w := range weight {
		if x < w {
			pick = i
			break
		}
		x -= w
	}
	polity := polities[pick]
	prov := seats[polity]
	p := s.h.Provinces[prov]
	name := s.newName(prov)
	s.found(prov, step, yearsAgo, 0, name)
	return world.Event{Kind: "faith", Text: fmt.Sprintf("%s is preached in %s, and %s takes it up.", name, p.Name, s.h.Polities[polity-1].Name),
		Lon: p.Lon, Lat: p.Lat, Polities: []int{polity}}, true
}

// schism has the followers of a widespread faith in one state break away.
func (s *spreader) schism(step, yearsAgo int, owner []int, seats map[int]int) (world.Event, bool) {
	count := map[uint8]int{}
	for _, f := range s.cur {
		if f != 0 {
			count[f]++
		}
	}
	// The state that breaks away: one whose seat holds a widespread faith
	// whose hearth lies in another state; the most populous such.
	best, bestPeople := 0, 0.0
	for polity, seat := range seats {
		f := s.cur[seat]
		if f == 0 || count[f] < splitFrom {
			continue
		}
		hearth := s.out.Faiths[f-1].Hearth
		if owner[hearth] == polity {
			continue
		}
		people := 0.0
		for k, o := range owner {
			if o == polity && s.cur[k] == f {
				people += s.h.Provinces[k].People
			}
		}
		if people > bestPeople || (people == bestPeople && polity < best) {
			best, bestPeople = polity, people
		}
	}
	if best == 0 {
		return world.Event{}, false
	}
	seat := seats[best]
	parent := int(s.cur[seat])
	pf := s.out.Faiths[parent-1]
	p := s.h.Provinces[seat]
	// Named after the teaching its line goes back to.
	base := strings.TrimPrefix(s.out.Faiths[pf.Root-1].Name, "The ")
	name := ""
	for _, c := range []string{direction(pf.Lon, pf.Lat, p.Lon, p.Lat) + " " + base, "Reformed " + base, "Free " + base,
		base + " of " + s.h.Polities[best-1].Name} {
		if !s.named(c) {
			name = c
			break
		}
	}
	if name == "" {
		return world.Event{}, false
	}
	id := s.found(seat, step, yearsAgo, parent, name)
	for k, o := range owner {
		if o == best && int(s.cur[k]) == parent {
			s.cur[k] = uint8(id)
		}
	}
	return world.Event{Kind: "schism", Text: fmt.Sprintf("In %s the followers of %s break away as %s.", s.h.Polities[best-1].Name, pf.Name, name),
		Lon: p.Lon, Lat: p.Lat, Polities: []int{best}}, true
}

// named says whether a faith already has this name.
func (s *spreader) named(name string) bool {
	for _, f := range s.out.Faiths {
		if f.Name == name {
			return true
		}
	}
	return false
}

// direction is the word for where b lies from a.
func direction(lonA, latA, lonB, latB float64) string {
	dLon := math.Mod(lonB-lonA+540, 360) - 180
	dLat := latB - latA
	if math.Abs(dLat) >= math.Abs(dLon)*math.Cos(latA*math.Pi/180) {
		if dLat > 0 {
			return "Northern"
		}
		return "Southern"
	}
	if dLon > 0 {
		return "Eastern"
	}
	return "Western"
}

// turned tells of the states whose seat took up another faith.
func (s *spreader) turned(before map[int]uint8, owner []int, seats map[int]int) []world.Event {
	var polities []int
	for polity := range seats {
		polities = append(polities, polity)
	}
	sort.Ints(polities)
	var events []world.Event
	for _, polity := range polities {
		was, ok := before[polity]
		now := s.cur[seats[polity]]
		if !ok || was == now || now == 0 || was == 0 || len(events) >= 3 {
			continue
		}
		p := s.h.Provinces[seats[polity]]
		events = append(events, world.Event{Kind: "faith", Text: fmt.Sprintf("%s turns from %s to %s.", s.h.Polities[polity-1].Name,
			s.out.Faiths[was-1].Name, s.out.Faiths[now-1].Name), Lon: p.Lon, Lat: p.Lat, Polities: []int{polity}})
	}
	return events
}

// today counts the followers of each faith and the faith of each country.
func (s *spreader) today() {
	out := s.out
	people := make([]float64, len(out.Faiths)+1)
	byCountry := make([]map[int]float64, len(s.co.Table))
	for c := range byCountry {
		byCountry[c] = map[int]float64{}
	}
	all := 0.0
	for k, p := range s.h.Provinces {
		f := int(s.cur[k])
		people[f] += p.People
		all += p.People
		if f > 0 {
			out.Faiths[f-1].Provinces++
		}
		if p.Country >= 1 && p.Country <= len(byCountry) {
			byCountry[p.Country-1][f] += p.People
		}
	}
	for f := range out.Faiths {
		out.Faiths[f].People = math.Round(people[f+1])
	}
	for c := range out.Countries {
		cf := world.CountryFaith{ID: c + 1, Others: []int{}}
		total := 0.0
		for _, v := range byCountry[c] {
			total += v
		}
		ids := make([]int, 0, len(byCountry[c]))
		for f := range byCountry[c] {
			ids = append(ids, f)
		}
		sort.Ints(ids)
		for _, f := range ids {
			v := byCountry[c][f]
			if f > 0 && (cf.Faith == 0 || v > byCountry[c][cf.Faith]) {
				cf.Faith = f
			}
		}
		if total > 0 && cf.Faith > 0 {
			cf.Pct = math.Round(1000*byCountry[c][cf.Faith]/total) / 10
			for _, f := range ids {
				if f > 0 && f != cf.Faith && byCountry[c][f] >= 0.1*total {
					cf.Others = append(cf.Others, f)
				}
			}
		}
		out.Countries[c] = cf
	}
	st := &out.Stats
	st.Faiths = len(out.Faiths)
	for f, faith := range out.Faiths {
		if faith.Parent > 0 {
			st.Schisms++
		} else {
			st.Founded++
		}
		if all > 0 && people[f+1]/all*100 > st.LargestPct {
			st.LargestPct, st.LargestName = math.Round(1000*people[f+1]/all)/10, faith.Name
		}
	}
}
