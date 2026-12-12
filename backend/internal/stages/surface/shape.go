package surface

import (
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/noise"
	"planet/internal/pipeline"
	"planet/internal/pq"
	"planet/internal/rng"
	"planet/internal/world"
)

// The shaping of the continents. The drift decides where the land lies, and
// what it leaves is a matter of many settings and some luck. The settings
// here ask for the outcome instead: so many continents, their lowlands
// broken up so far, so many island chains and inland seas. They work on the
// terrain the drift leaves, on its own grid, before the surface is drawn
// from it, so the sea level, the climate and everything after follow.

const (
	// ContinentKm2 is the size from which a landmass is a continent, as the
	// names of the map have it.
	ContinentKm2 = 5e6
	// A seaway cut through a continent is this deep, an isthmus that joins
	// two this high, and an inland sea this deep at its middle: deeper than
	// the sea level stage asks of a sea of its own.
	seawayDepth  = 1800.0
	bridgeHeight = 350.0
	basinDepth   = 2700.0
	// Two continents are joined when no more than this much water parts
	// them; one farther out is drowned instead.
	bridgeMaxKm = 1800.0
	// The most turns the fitting of the count is given.
	shapeTurns = 40
	// The surface adds detail the shaping cannot see, and the sea is fitted
	// again on it: a strait or a neck of land within this many metres of the
	// sea may open or close. The count is therefore made to hold both with
	// the sea this much lower and this much higher. Where the finished
	// surface still holds another number, the shaping is done again, up to
	// shapeTries times, with a wider margin and one continent more or less.
	shapeMargin = 150.0
	shapeTries  = 4
)

// shaped is the drift's terrain as the settings shaped it.
type shaped struct {
	elev  []float32 // metres, per tectonic cell
	cone  []bool    // cells raised as islands: each keeps a body, like a volcano
	stats world.ShapeStats
}

type shaper struct {
	g        *grid.Grid
	elev     []float32
	cone     []bool
	cut      []bool // cells sunk into a seaway
	margin   float64
	sea      float64
	landFrac float64
	radiusKm float64
	seed     uint64
	stats    world.ShapeStats
}

// mass is one connected piece of land.
type mass struct {
	cells []int32
	km2   float64
}

// shapeContinents shapes the drift's terrain as the settings ask; nil when
// they ask for nothing. want is how many continents to make of it, 0 for
// as many as there are, and margin how far from the sea a strait or a neck
// of land has to stand to count as one.
func shapeContinents(dr *world.Drift, p pipeline.Params, want int, margin float64) *shaped {
	if want <= 0 && p.Fragmentation <= 0 && p.Archipelagos <= 0 && p.InlandSeas <= 0 {
		return nil
	}
	g := grid.Get(dr.Level)
	s := &shaper{g: g, elev: append([]float32(nil), dr.Elevation...), cone: make([]bool, g.N), cut: make([]bool, g.N),
		sea: float64(dr.SeaLevel), radiusKm: p.RadiusKm(), seed: p.MasterSeed(), margin: margin}
	land := 0.0
	for c, e := range s.elev {
		if float64(e) > s.sea {
			land += float64(g.Area[c])
		}
	}
	s.landFrac = land / (4 * math.Pi)
	if s.landFrac <= 0 || s.landFrac >= 1 {
		return nil
	}
	if p.Fragmentation > 0 {
		s.fragment(p.Fragmentation)
		s.sea = s.fitSea()
	}
	if p.InlandSeas > 0 {
		s.inlandSeas(p.InlandSeas)
		s.sea = s.fitSea()
	}
	if p.Archipelagos > 0 {
		s.archipelagos(p.Archipelagos)
		s.sea = s.fitSea()
	}
	if want > 0 {
		s.fitCount(want)
	}
	s.sea = s.fitSea()
	s.stats.Continents = len(s.continents(s.sea))
	return &shaped{elev: s.elev, cone: s.cone, stats: s.stats}
}

// fitSea is the sea level that leaves as much land as the drift did: the
// sea level stage fits it again on the finished surface, and the shaping
// has to hold at about that level, not at the drift's.
func (s *shaper) fitSea() float64 {
	idx := make([]int32, len(s.elev))
	for i := range idx {
		idx[i] = int32(i)
	}
	sort.Slice(idx, func(a, b int) bool {
		ea, eb := s.elev[idx[a]], s.elev[idx[b]]
		if ea != eb {
			return ea > eb
		}
		return idx[a] < idx[b]
	})
	want, got := s.landFrac*4*math.Pi, 0.0
	for k, c := range idx {
		got += float64(s.g.Area[c])
		if got >= want {
			if k+1 < len(idx) {
				return (float64(s.elev[c]) + float64(s.elev[idx[k+1]])) / 2
			}
			return float64(s.elev[c]) - 1
		}
	}
	return s.sea
}

func (s *shaper) isLand(c int32) bool { return float64(s.elev[c]) > s.sea }

// continents are the landmasses of a continent's size, the largest first,
// counting as land what stands above a level.
func (s *shaper) continents(level float64) []mass {
	var out []mass
	for _, m := range s.masses(level) {
		if m.km2 >= ContinentKm2 {
			out = append(out, m)
		}
	}
	return out
}

func (s *shaper) km2(c int32) float64 { return float64(s.g.Area[c]) * s.radiusKm * s.radiusKm }

// masses are the pieces of the ground above a level, the largest first.
func (s *shaper) masses(level float64) []mass {
	g := s.g
	seen := make([]bool, g.N)
	var out []mass
	above := func(c int32) bool { return float64(s.elev[c]) > level }
	for c := int32(0); c < int32(g.N); c++ {
		if seen[c] || !above(c) {
			continue
		}
		m := mass{cells: []int32{c}}
		seen[c] = true
		for k := 0; k < len(m.cells); k++ {
			at := m.cells[k]
			m.km2 += s.km2(at)
			for _, nb := range g.Neighbors(int(at)) {
				if !seen[nb] && above(nb) {
					seen[nb] = true
					m.cells = append(m.cells, nb)
				}
			}
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].km2 > out[b].km2 })
	return out
}

// fitCount parts and joins the continents until there are as many as asked
// for, or nothing more can be done. The count has to hold with the sea a
// little lower, when shallow straits fall dry, and a little higher, when
// low necks of land drown. So the continents are counted twice, on the
// ground that stands clear of the lower sea (wide) and of the higher
// (strict), and every step moves one of the two counts toward the one
// asked for without moving the other away from it:
//
//   - too few wide ones: a strait between two strict continents that share
//     a wide one is cut deep, or, where the strict ones are too few as
//     well, a continent is parted through its lowlands;
//   - too many wide ones: the two nearest are joined by an isthmus, or one
//     far out is drowned;
//   - the wide ones right and too many strict: a low neck between two
//     strict continents of one wide one is raised.
func (s *shaper) fitCount(want int) {
	g := s.g
	for turn := 0; turn < shapeTurns; turn++ {
		s.sea = s.fitSea()
		wide := s.continents(s.sea - s.margin)
		strict := s.continents(s.sea + s.margin)
		// Which wide continent each strict one is part of.
		within := make([]int32, g.N)
		for c := range within {
			within[c] = -1
		}
		for k, m := range wide {
			for _, c := range m.cells {
				within[c] = int32(k)
			}
		}
		parts := make([][]mass, len(wide))
		for _, m := range strict {
			if k := within[m.cells[0]]; k >= 0 {
				parts[k] = append(parts[k], m)
			}
		}
		inside := func(m mass) []bool {
			in := make([]bool, g.N)
			for _, c := range m.cells {
				in[c] = true
			}
			return in
		}
		done := false
		switch {
		case len(wide) < want && len(strict) >= want:
			// A strait that the lower sea would leave dry: cut it deep.
			for k, m := range wide {
				if len(parts[k]) >= 2 && s.cutBetween(inside(m), parts[k][0].cells, parts[k][1].cells, turn) {
					done = true
					break
				}
			}
			fallthrough
		case len(wide) < want:
			for k := 0; k < len(wide) && !done; k++ {
				m := wide[k]
				if m.km2 < 2.4*ContinentKm2 || len(parts[k]) == 0 {
					continue
				}
				// The two ends of its largest part, as far apart as its land lets them lie.
				core := inside(parts[k][0])
				a := s.farthest(core, parts[k][0].cells[0])
				b := s.farthest(core, a)
				done = a != b && s.cutBetween(inside(m), []int32{a}, []int32{b}, turn)
			}
			if done {
				s.stats.Parted++
			}
		case len(wide) > want:
			if done = s.join(strict, nil); done {
				s.stats.Joined++
			} else if len(strict) > 0 {
				s.drown(strict[len(strict)-1])
				s.stats.Drowned++
				done = true
			}
		case len(strict) > want:
			// A neck of land the higher sea would drown: raise it.
			for k, m := range wide {
				if len(parts[k]) >= 2 && s.join(parts[k], inside(m)) {
					s.stats.Joined++
					done = true
					break
				}
			}
		}
		if !done {
			return
		}
	}
}

// farthest is the cell of a landmass the most steps from a cell of it.
func (s *shaper) farthest(inside []bool, from int32) int32 {
	dist := map[int32]int32{from: 0}
	queue := []int32{from}
	far := from
	for k := 0; k < len(queue); k++ {
		at := queue[k]
		far = at
		for _, nb := range s.g.Neighbors(int(at)) {
			if _, ok := dist[nb]; !ok && inside[nb] {
				dist[nb] = dist[at] + 1
				queue = append(queue, nb)
			}
		}
	}
	return far
}

// cutBetween parts a landmass in two by a seaway: two parts of it grow
// toward each other, fast over high ground and slowly over the low, so
// they meet in the lowlands and the shallows, and where they meet the
// ground is sunk. False when one of the two sides would be no continent.
func (s *shaper) cutBetween(inside []bool, a, b []int32, turn int) bool {
	g := s.g
	nz := noise.New(rng.Derive(s.seed, "surface/seaway") + int64(turn)*7919)
	label := make([]int8, g.N)
	heap := pq.New(256)
	cost := func(c int32) float64 {
		return 1 + 4*(1-smoothstep(s.margin, 1800, float64(s.elev[c])-s.sea)) + 0.8*(0.5+0.5*nz.At(g.Pos[c], 9))
	}
	best := map[int32]float64{}
	owner := map[int32]int8{}
	for side, seeds := range [][]int32{a, b} {
		for _, c := range seeds {
			best[c], owner[c] = 0, int8(side+1)
			heap.Push(pq.Item{Key: 0, Idx: c})
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		if label[it.Idx] != 0 || it.Key > best[it.Idx] {
			continue
		}
		label[it.Idx] = owner[it.Idx]
		for _, nb := range g.Neighbors(int(it.Idx)) {
			if !inside[nb] || label[nb] != 0 {
				continue
			}
			d := it.Key + cost(nb)
			if old, ok := best[nb]; !ok || d < old {
				best[nb], owner[nb] = d, label[it.Idx]
				heap.Push(pq.Item{Key: d, Idx: nb})
			}
		}
	}
	var part [3]float64
	var cut []int32
	for c := int32(0); c < int32(g.N); c++ {
		if !inside[c] || label[c] == 0 {
			continue
		}
		edge := false
		for _, nb := range g.Neighbors(int(c)) {
			if inside[nb] && label[nb] != 0 && label[nb] != label[c] {
				edge = true
				break
			}
		}
		switch {
		case edge:
			cut = append(cut, c)
		case float64(s.elev[c]) > s.sea+s.margin:
			part[label[c]] += s.km2(c)
		}
	}
	if len(cut) == 0 || part[1] < 1.15*ContinentKm2 || part[2] < 1.15*ContinentKm2 {
		return false
	}
	for _, c := range cut {
		s.elev[c] = float32(s.sea - seawayDepth)
		s.cut[c] = true
	}
	// A seaway is no canal: here it widens into a gulf with a shelf under
	// it, there it stays a strait.
	for _, c := range cut {
		for _, nb := range g.Neighbors(int(c)) {
			if wide := nz.At(g.Pos[nb], 4); inside[nb] && !s.cut[nb] && wide > -0.15 {
				s.elev[nb] = float32(math.Min(float64(s.elev[nb]), s.sea-250-700*(wide+0.15)))
			}
		}
	}
	return true
}

// join raises an isthmus between the two of some continents that lie
// nearest each other, going only over the cells of inside when one is
// given and never over a seaway the shaping cut. False when even those two
// are too far apart.
func (s *shaper) join(conts []mass, inside []bool) bool {
	g := s.g
	owner := make([]int32, g.N)
	parent := make([]int32, g.N)
	dist := make([]int32, g.N)
	for c := range owner {
		owner[c], parent[c] = -1, -1
	}
	var queue []int32
	for k, m := range conts {
		for _, c := range m.cells {
			owner[c] = int32(k)
			queue = append(queue, c)
		}
	}
	bestGap, bestA, bestB := int32(math.MaxInt32), int32(-1), int32(-1)
	for k := 0; k < len(queue); k++ {
		at := queue[k]
		if dist[at]*2 > bestGap {
			break
		}
		for _, nb := range g.Neighbors(int(at)) {
			switch {
			case s.cut[nb] || (inside != nil && !inside[nb]):
			case owner[nb] < 0:
				owner[nb], parent[nb], dist[nb] = owner[at], at, dist[at]+1
				queue = append(queue, nb)
			case owner[nb] != owner[at]:
				if gap := dist[at] + dist[nb]; gap < bestGap {
					bestGap, bestA, bestB = gap, at, nb
				}
			}
		}
	}
	if bestA < 0 {
		return false
	}
	var path []int32
	for _, end := range []int32{bestA, bestB} {
		for c := end; c >= 0 && dist[c] > 0; c = parent[c] {
			path = append(path, c)
		}
	}
	if km := float64(len(path)) * g.SpacingKm(s.radiusKm); len(path) == 0 || km > bridgeMaxKm {
		return false
	}
	for _, c := range path {
		s.elev[c] = float32(math.Max(float64(s.elev[c]), s.sea+bridgeHeight))
		for _, nb := range g.Neighbors(int(c)) {
			if !s.cut[nb] {
				s.elev[nb] = float32(math.Max(float64(s.elev[nb]), s.sea+bridgeHeight/3))
			}
		}
	}
	return true
}

// drown sinks a continent to a bank under the sea, leaving its heights as
// islands.
func (s *shaper) drown(m mass) {
	heights := make([]float64, len(m.cells))
	for k, c := range m.cells {
		heights[k] = float64(s.elev[c]) - s.sea
	}
	sort.Float64s(heights)
	keep := heights[len(heights)*88/100]
	for _, c := range m.cells {
		if h := float64(s.elev[c]) - s.sea; h < keep {
			s.elev[c] = float32(s.sea - 1200 - 0.2*(keep-h))
		}
	}
}

// fragment breaks the lowlands of the continents up. A field of noise is
// positive here and negative there, and the lines along which it turns
// from one to the other run all through the land: along them low ground
// is sunk into sounds and straits, wider the more is asked for, and the
// high ground they cross is left standing as necks and peninsulas.
func (s *shaper) fragment(much float64) {
	nz := noise.New(rng.Derive(s.seed, "surface/fragment"))
	much = math.Min(1, much)
	for c := range s.elev {
		h := float64(s.elev[c]) - s.sea
		if h <= 0 {
			continue
		}
		line := 1 - smoothstep(0, 0.04+0.14*much, math.Abs(nz.FBM(s.g.Pos[c], 5, 3, 2, 0.5)))
		low := 1 - smoothstep(300+900*much, 1500+1500*much, h)
		if w := line * low; w > 0.25 {
			s.elev[c] -= float32(w * (h + 900))
			s.stats.Sunk++
		}
	}
}

// coastSteps is how many cells each land cell lies from the sea, 0 on the
// shore, and for sea cells how many from the land; -1 for neither.
func (s *shaper) coastSteps(land bool) []int32 {
	g := s.g
	dist := make([]int32, g.N)
	var queue []int32
	for c := int32(0); c < int32(g.N); c++ {
		dist[c] = -1
		if s.isLand(c) != land {
			continue
		}
		for _, nb := range g.Neighbors(int(c)) {
			if s.isLand(nb) != land {
				dist[c] = 0
				queue = append(queue, c)
				break
			}
		}
	}
	for k := 0; k < len(queue); k++ {
		at := queue[k]
		for _, nb := range g.Neighbors(int(at)) {
			if dist[nb] < 0 && s.isLand(nb) == land {
				dist[nb] = dist[at] + 1
				queue = append(queue, nb)
			}
		}
	}
	return dist
}

// inlandSeas sinks basins into the interiors of the continents: each where
// the land lies farthest from the sea and lowest, well apart from the
// others, and no wider than leaves a rim of land all round it.
func (s *shaper) inlandSeas(count int) {
	g := s.g
	spacing := g.SpacingKm(s.radiusKm)
	inland := s.coastSteps(true)
	nz := noise.New(rng.Derive(s.seed, "surface/basin"))
	var sunk []geo.Vec3
	var reach []float64
	for n := 0; n < count; n++ {
		best, at := 0.0, int32(-1)
		for c := int32(0); c < int32(g.N); c++ {
			if inland[c] < 3 {
				continue
			}
			near := false
			for k, p := range sunk {
				if geo.Dist(g.Pos[c], p)*s.radiusKm < 2*reach[k]+1500 {
					near = true
					break
				}
			}
			if near {
				continue
			}
			score := math.Min(1200, float64(inland[c])*spacing) - 0.25*(float64(s.elev[c])-s.sea)
			if at < 0 || score > best {
				best, at = score, c
			}
		}
		if at < 0 {
			return
		}
		r := math.Max(2*spacing, math.Min(1100, 0.6*float64(inland[at])*spacing))
		sunk, reach = append(sunk, g.Pos[at]), append(reach, r)
		floor := s.sea - basinDepth
		for c := int32(0); c < int32(g.N); c++ {
			if inland[c] < 1 {
				continue
			}
			d := geo.Dist(g.Pos[c], g.Pos[at]) * s.radiusKm
			rr := r * (1 + 0.3*nz.At(g.Pos[c], 8))
			fall := (1 - smoothstep(0.45, 1, d/rr)) * smoothstep(0, 2, float64(inland[c]))
			if fall > 0 {
				s.elev[c] += float32(fall * (floor - float64(s.elev[c])))
			}
		}
		s.elev[at] = float32(floor)
		s.stats.InlandSeas++
	}
}

// archipelagos raises chains of islands in the open sea, away from the
// continents and from each other.
func (s *shaper) archipelagos(count int) {
	g := s.g
	offshore := s.coastSteps(false)
	nz := noise.New(rng.Derive(s.seed, "surface/isles"))
	var centres []geo.Vec3
	for n := 0; n < count; n++ {
		best, at := 0.0, int32(-1)
		for c := int32(0); c < int32(g.N); c++ {
			if offshore[c] < 4 {
				continue
			}
			near := false
			for _, p := range centres {
				if geo.Dist(g.Pos[c], p)*s.radiusKm < 3500 {
					near = true
					break
				}
			}
			if near {
				continue
			}
			// Shallow water first: a rise or a ridge carries islands sooner than an abyss.
			score := nz.At(g.Pos[c], 3) + 0.5*smoothstep(-5000, -2500, float64(s.elev[c])-s.sea)
			if at < 0 || score > best {
				best, at = score, c
			}
		}
		if at < 0 {
			return
		}
		centre := g.Pos[at]
		centres = append(centres, centre)
		r := rand.New(rand.NewPCG(uint64(rng.Derive(s.seed, "surface/chain")), uint64(n)))
		turn := r.Float64() * 2 * math.Pi
		along := geo.East(centre).Scale(math.Cos(turn)).Add(geo.North(centre).Scale(math.Sin(turn)))
		across := geo.East(centre).Scale(-math.Sin(turn)).Add(geo.North(centre).Scale(math.Cos(turn)))
		length := (1400 + 1200*r.Float64()) / s.radiusKm
		bend := (r.Float64() - 0.5) * 0.6
		isles := 6 + r.IntN(6)
		raised := 0
		for k := 0; k < isles; k++ {
			t := (float64(k)+0.5)/float64(isles) - 0.5
			jitter := (r.Float64() - 0.5) * 0.6 * g.Spacing
			pos := centre.Add(along.Scale(t * length)).Add(across.Scale(bend*(t*t-0.08)*length + jitter)).Norm()
			height := 120 + 800*r.Float64()*r.Float64()
			c := int32(g.Nearest(pos))
			if offshore[c] < 2 || s.cone[c] {
				continue
			}
			s.elev[c] = float32(s.sea + height)
			s.cone[c] = true
			raised++
			// The bank the island stands on.
			for _, nb := range g.Neighbors(int(c)) {
				if !s.cone[nb] && offshore[nb] >= 1 {
					s.elev[nb] = float32(math.Max(float64(s.elev[nb]), s.sea-300))
				}
			}
		}
		if raised > 0 {
			s.stats.Archipelagos++
		}
	}
}

// Continents counts the landmasses of a continent's size on a grid, given
// which of its cells are sea.
func Continents(g *grid.Grid, ocean []uint8, radiusKm float64) int {
	seen := make([]bool, g.N)
	count := 0
	var cells []int32
	for c := 0; c < g.N; c++ {
		if seen[c] || ocean[c] != 0 {
			continue
		}
		cells = append(cells[:0], int32(c))
		seen[c] = true
		area := 0.0
		for k := 0; k < len(cells); k++ {
			area += float64(g.Area[cells[k]])
			for _, nb := range g.Neighbors(int(cells[k])) {
				if !seen[nb] && ocean[nb] == 0 {
					seen[nb] = true
					cells = append(cells, nb)
				}
			}
		}
		if area*radiusKm*radiusKm >= ContinentKm2 {
			count++
		}
	}
	return count
}
