package countries

import (
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pq"
	"planet/internal/world"
)

// What counts as a place worth a name. Areas are km², heights m.
const (
	// Two sea basins stay apart when the water between them narrows to under
	// this share of the smaller basin's own reach from land.
	seaKeep     = 0.8
	minSeaKm2   = 100000.0
	minSeaCells = 6
	oceanKm2    = 8e6
	gulfKm2     = 400000.0 // a sea smaller than this is a gulf or a bay

	minLakeKm2 = 3000.0
	maxLakes   = 40

	continentKm2 = 5e6
	minIslandKm2 = 3000.0
	maxIslands   = 60

	// High ground is land above this share of all land, kept within sensible
	// heights so a flat world has no ranges and a rugged one not only ranges.
	rangeShare    = 0.85
	rangeLowest   = 800.0
	rangeHighest  = 2500.0
	minRangeKm2   = 40000.0
	minRangeCells = 6
	maxRanges     = 40

	minDesertKm2   = 80000.0
	minDesertCells = 6
	maxDeserts     = 30

	riverMouth    = 500.0 // m³/s where a river ends, to be named
	minRiverKm    = 300.0
	minRiverCells = 4
	maxRivers     = 60
)

func (l *land) isLake(i int32) bool   { return l.lake != nil && l.lake[i] }
func (l *land) isSea(i int32) bool    { return l.water[i] && !l.isLake(i) }
func (l *land) isDesert(i int32) bool { return l.desert != nil && l.desert[i] }

// patches splits the cells for which in holds into connected patches, in the
// order of their lowest cell. label holds each cell's patch, -1 outside.
func patches(g *grid.Grid, in func(i int32) bool) (label []int32, cells [][]int32) {
	label = make([]int32, g.N)
	for i := range label {
		label[i] = -1
	}
	var stack []int32
	for start := int32(0); start < int32(g.N); start++ {
		if label[start] >= 0 || !in(start) {
			continue
		}
		id := int32(len(cells))
		var patch []int32
		label[start] = id
		stack = append(stack[:0], start)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			patch = append(patch, i)
			for _, j := range g.Neighbors(int(i)) {
				if label[j] < 0 && in(j) {
					label[j] = id
					stack = append(stack, j)
				}
			}
		}
		cells = append(cells, patch)
	}
	return label, cells
}

// inland counts, for every labelled cell, the cells between it and the edge
// of its patch. A patch with no edge at all keeps -1 throughout.
func inland(g *grid.Grid, label []int32) []int32 {
	depth := make([]int32, g.N)
	var ring, next []int32
	for i := 0; i < g.N; i++ {
		depth[i] = -1
		if label[i] < 0 {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if label[j] != label[i] {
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
				if depth[j] < 0 && label[j] == label[i] {
					depth[j] = d
					next = append(next, j)
				}
			}
		}
		ring, next = next, ring
	}
	return depth
}

// heart is the cell of a patch deepest inside it, among those ok allows; on a
// tie the lower cell. It is where the patch's name stands.
func heart(patch []int32, depth []int32, ok func(i int32) bool) int32 {
	best := int32(-1)
	for _, i := range patch {
		if ok != nil && !ok(i) {
			continue
		}
		if best < 0 || depth[i] > depth[best] || (depth[i] == depth[best] && i < best) {
			best = i
		}
	}
	if best < 0 {
		best = patch[0]
		for _, i := range patch {
			best = min(best, i)
		}
	}
	return best
}

func feature(g *grid.Grid, kind string, cell int32, size float64) world.Feature {
	const deg = 180 / math.Pi
	lon, lat := geo.LonLat(g.Pos[cell])
	return world.Feature{Kind: kind, Key: placeKey(kind, cell), Cell: cell, Lon: lon * deg, Lat: lat * deg, Size: math.Round(size)}
}

// spot is a feature together with the cells it covers. For a river the cells
// run upstream from where it ends.
type spot struct {
	world.Feature
	cells []int32
}

// strait is the narrowest water between two named seas.
type strait struct {
	cell    int32   // in mid-channel
	a, b    int     // the two seas, as indices into geography.spots
	widthKm float64 // shore to shore
}

// geography is everything named on the map but countries and towns, with
// what each cell belongs to, for the sights that are found afterwards.
type geography struct {
	spots   []spot
	straits []strait
	// Per cell, the index into spots of the range, river, lake or sea it is
	// part of, or -1.
	rangeOf, riverOf, lakeOf, seaOf []int32
	rangeLine                       float64 // m: land above it is high ground
}

// features lists the plain features, in order.
func (gy *geography) features() []world.Feature {
	out := make([]world.Feature, len(gy.spots))
	for i, s := range gy.spots {
		out[i] = s.Feature
	}
	return out
}

// largest sorts spots by size, the larger first and the lower cell on a
// tie, and keeps at most n of them.
func largest(f []spot, n int) []spot {
	sort.Slice(f, func(a, b int) bool {
		if f[a].Size != f[b].Size {
			return f[a].Size > f[b].Size
		}
		return f[a].Cell < f[b].Cell
	})
	if len(f) > n {
		f = f[:n]
	}
	return f
}

// areaFeatures names the patches of cells for which in holds: one feature per
// patch of at least minCells cells and minKm2, the n largest. kind may depend
// on the patch; on restricts where the name may stand.
func areaFeatures(l *land, in func(i int32) bool, on func(i int32) bool, minKm2 float64, minCells, n int,
	kind func(km2 float64, patch []int32) string) []spot {
	g := l.g
	label, cells := patches(g, in)
	depth := inland(g, label)
	var out []spot
	for _, patch := range cells {
		km2 := 0.0
		for _, i := range patch {
			km2 += l.cellKm2(int(i))
		}
		if km2 < minKm2 || len(patch) < minCells {
			continue
		}
		out = append(out, spot{feature(g, kind(km2, patch), heart(patch, depth, on), km2), patch})
	}
	return largest(out, n)
}

// findFeatures lists the pieces of geography worth a name, not yet named:
// continents and islands, oceans and seas, ranges, deserts, lakes and rivers.
// Within a kind the largest comes first.
func findFeatures(l *land) *geography {
	g := l.g
	gy := &geography{}
	dry := func(i int32) bool { return !l.water[i] }
	fixed := func(kind string) func(float64, []int32) string {
		return func(float64, []int32) string { return kind }
	}

	// Land: everything the sea does not cover, lakes included. The few largest
	// islands are named; the rest would crowd the map.
	masses := areaFeatures(l, func(i int32) bool { return !l.isSea(i) }, dry, minIslandKm2, 1, g.N,
		func(km2 float64, _ []int32) string {
			if km2 >= continentKm2 {
				return world.PlaceContinent
			}
			return world.PlaceIsland
		})
	var out, islands []spot
	for _, f := range masses {
		if f.Kind == world.PlaceContinent {
			out = append(out, f)
		} else if len(islands) < maxIslands {
			islands = append(islands, f)
		}
	}
	seaFrom := len(out)
	seas, narrows := seaFeatures(l)
	out = append(out, seas...)
	for _, n := range narrows {
		n.a, n.b = n.a+seaFrom, n.b+seaFrom
		gy.straits = append(gy.straits, n)
	}

	// High ground.
	var heights []float32
	for i := int32(0); i < int32(g.N); i++ {
		if !l.water[i] {
			heights = append(heights, l.height[i])
		}
	}
	if len(heights) > 0 {
		sort.Slice(heights, func(a, b int) bool { return heights[a] < heights[b] })
		line := float64(heights[int(rangeShare*float64(len(heights)-1))])
		line = math.Max(rangeLowest, math.Min(rangeHighest, line))
		gy.rangeLine = line
		out = append(out, areaFeatures(l, func(i int32) bool { return !l.water[i] && float64(l.height[i]) >= line },
			nil, minRangeKm2, minRangeCells, maxRanges, fixed(world.PlaceRange))...)
	}
	out = append(out, areaFeatures(l, l.isDesert, nil, minDesertKm2, minDesertCells, maxDeserts, fixed(world.PlaceDesert))...)
	out = append(out, areaFeatures(l, l.isLake, nil, minLakeKm2, 1, maxLakes, fixed(world.PlaceLake))...)
	out = append(out, islands...)
	gy.spots = append(out, riverFeatures(l)...)

	none := func() []int32 {
		of := make([]int32, g.N)
		for i := range of {
			of[i] = -1
		}
		return of
	}
	gy.rangeOf, gy.riverOf, gy.lakeOf, gy.seaOf = none(), none(), none(), none()
	for k, s := range gy.spots {
		var of []int32
		switch s.Kind {
		case world.PlaceRange:
			of = gy.rangeOf
		case world.PlaceRiver:
			of = gy.riverOf
		case world.PlaceLake:
			of = gy.lakeOf
		case world.PlaceOcean, world.PlaceSea:
			of = gy.seaOf
		default:
			continue
		}
		for _, c := range s.cells {
			if of[c] < 0 {
				of[c] = int32(k)
			}
		}
	}
	return gy
}

// seaFeatures splits the sea into basins and returns the ones large enough to
// name. A basin is the water around a point far from land; the sea is cut
// where it narrows between two such points. The split is a watershed of the
// distance from land: cells are taken farthest first, each joins the basin
// next to it, and two basins that meet become one unless the strait where
// they meet is much narrower than the smaller basin itself. Where two named
// basins touch, the middle of the water between them is returned as a strait,
// its seas given as indices into the spots returned.
func seaFeatures(l *land) ([]spot, []strait) {
	g := l.g
	n := int32(g.N)
	far := make([]float64, g.N) // km from the nearest land
	var cells []int32
	heap := pq.New(4096)
	for i := int32(0); i < n; i++ {
		if !l.isSea(i) {
			continue
		}
		cells = append(cells, i)
		far[i] = math.Inf(1)
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if !l.isSea(j) {
				far[i] = math.Min(far[i], float64(g.Dist[o+k])*l.km)
			}
		}
		if !math.IsInf(far[i], 1) {
			heap.Push(pq.Item{Key: far[i], Idx: i})
		}
	}
	if len(cells) == 0 {
		return nil, nil
	}
	if heap.Len() == 0 {
		// No land anywhere: one sea, and every part of it as far from land as the next.
		for _, i := range cells {
			far[i] = 0
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := it.Idx
		if it.Key != far[i] {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if !l.isSea(j) {
				continue
			}
			if d := far[i] + float64(g.Dist[o+k])*l.km; d < far[j] {
				far[j] = d
				heap.Push(pq.Item{Key: d, Idx: j})
			}
		}
	}
	sort.Slice(cells, func(a, b int) bool {
		if far[cells[a]] != far[cells[b]] {
			return far[cells[a]] > far[cells[b]]
		}
		return cells[a] < cells[b]
	})

	// Basins, as a union-find over the cell that started each.
	basin := make([]int32, g.N)
	for i := range basin {
		basin[i] = -1
	}
	var parent, summit []int32 // per basin: what it merged into, and its farthest cell
	find := func(b int32) int32 {
		for parent[b] != b {
			parent[b] = parent[parent[b]]
			b = parent[b]
		}
		return b
	}
	for _, c := range cells {
		best := int32(-1)
		for _, j := range g.Neighbors(int(c)) {
			if basin[j] < 0 {
				continue
			}
			b := find(basin[j])
			if best < 0 || far[summit[b]] > far[summit[best]] || (far[summit[b]] == far[summit[best]] && b < best) {
				best = b
			}
		}
		if best < 0 {
			basin[c] = int32(len(parent))
			parent = append(parent, basin[c])
			summit = append(summit, c)
			continue
		}
		basin[c] = best
		for _, j := range g.Neighbors(int(c)) {
			if basin[j] < 0 {
				continue
			}
			if b := find(basin[j]); b != best && far[c] >= seaKeep*far[summit[b]] {
				parent[b] = best
			}
		}
	}

	// Size up what is left, and note how wide the water is where basins touch.
	count := make([]int, len(parent))
	km2 := make([]float64, len(parent))
	touch := make([]map[int32]float64, len(parent)) // neighbour basin → the widest meeting, km from land
	where := map[[2]int32]int32{}                   // basin, neighbour → the cell of that meeting
	for _, c := range cells {
		b := find(basin[c])
		count[b]++
		km2[b] += l.cellKm2(int(c))
		for _, j := range g.Neighbors(int(c)) {
			if basin[j] < 0 {
				continue
			}
			if o := find(basin[j]); o != b {
				if touch[b] == nil {
					touch[b] = map[int32]float64{}
				}
				if w := math.Min(far[c], far[j]); w > touch[b][o] || where[[2]int32{b, o}] == 0 && touch[b][o] == 0 {
					touch[b][o] = w
					where[[2]int32{b, o}] = c + 1 // one more than the cell: 0 means unset
				}
			}
		}
	}
	// A basin too small for a name joins the neighbour it opens widest onto.
	var small []int32
	for b := range parent {
		if find(int32(b)) == int32(b) && (km2[b] < minSeaKm2 || count[b] < minSeaCells) {
			small = append(small, int32(b))
		}
	}
	sort.Slice(small, func(x, y int) bool {
		if km2[small[x]] != km2[small[y]] {
			return km2[small[x]] < km2[small[y]]
		}
		return small[x] < small[y]
	})
	for _, b := range small {
		if find(b) != b || (km2[b] >= minSeaKm2 && count[b] >= minSeaCells) {
			continue // merged away, or grown large enough since
		}
		to, widest := int32(-1), -1.0
		for o, w := range touch[b] {
			if w > widest || (w == widest && o < to) {
				to, widest = o, w
			}
		}
		if to < 0 {
			continue // an inland sea too small to name
		}
		parent[b] = to
		count[to] += count[b]
		km2[to] += km2[b]
		if far[summit[b]] > far[summit[to]] {
			summit[to] = summit[b]
		}
		delete(touch[to], b)
		for o, w := range touch[b] {
			if o == to {
				continue
			}
			if w >= touch[to][o] {
				touch[to][o], touch[o][to] = w, w
				where[[2]int32{to, o}], where[[2]int32{o, to}] = where[[2]int32{b, o}], where[[2]int32{b, o}]
			}
			delete(touch[o], b)
		}
		touch[b] = nil
	}

	var out []spot
	index := map[int32]int{} // basin → its place in out
	for b := range parent {
		if find(int32(b)) != int32(b) || km2[b] < minSeaKm2 || count[b] < minSeaCells {
			continue
		}
		kind := world.PlaceSea
		if km2[b] >= oceanKm2 {
			kind = world.PlaceOcean
		}
		index[int32(b)] = len(out)
		out = append(out, spot{Feature: feature(g, kind, summit[b], km2[b])})
	}
	for _, c := range cells {
		if k, ok := index[find(basin[c])]; ok {
			out[k].cells = append(out[k].cells, c)
		}
	}
	// The order below moves the spots; follow them by their cell.
	placed := make([]int32, len(out))
	for k, s := range out {
		placed[k] = s.Cell
	}
	var narrows []strait
	for b, k := range index {
		for o, w := range touch[b] {
			m, named := index[o]
			if !named || b >= o {
				continue
			}
			// w is measured from the middle of a sea cell to the middle of
			// the land cell beside it; the shore lies halfway between.
			narrows = append(narrows, strait{cell: where[[2]int32{b, o}] - 1, a: k, b: m, widthKm: math.Max(2*w-g.SpacingKm(l.km), 0)})
		}
	}
	sort.Slice(narrows, func(x, y int) bool {
		p, q := narrows[x], narrows[y]
		if p.cell != q.cell {
			return p.cell < q.cell
		}
		if p.a != q.a {
			return p.a < q.a
		}
		return p.b < q.b
	})
	// Oceans before seas, each by size.
	sort.SliceStable(out, func(a, b int) bool {
		if (out[a].Kind == world.PlaceOcean) != (out[b].Kind == world.PlaceOcean) {
			return out[a].Kind == world.PlaceOcean
		}
		if out[a].Size != out[b].Size {
			return out[a].Size > out[b].Size
		}
		return out[a].Cell < out[b].Cell
	})
	now := map[int32]int{}
	for k, s := range out {
		now[s.Cell] = k
	}
	for i := range narrows {
		narrows[i].a, narrows[i].b = now[placed[narrows[i].a]], now[placed[narrows[i].b]]
	}
	return out, narrows
}

// riverFeatures traces the main stem of every large river: from where it ends
// (in the sea, in a lake, or in a larger river) upstream along whichever
// branch carries the most water, through any lake on the way. The largest
// rivers are traced first, so a tributary ends where it meets a stem already
// named. Size is the stem's length in km.
func riverFeatures(l *land) []spot {
	g := l.g
	n := g.N
	// Who drains into each cell. A lake's outflow may come from a cell that is
	// not a neighbour, so this cannot be read off the rings.
	off := make([]int32, n+1)
	for _, r := range l.receiver {
		if r >= 0 {
			off[r+1]++
		}
	}
	for i := 0; i < n; i++ {
		off[i+1] += off[i]
	}
	donors := make([]int32, off[n])
	fill := make([]int32, n)
	for i, r := range l.receiver {
		if r >= 0 {
			donors[off[r]+fill[r]] = int32(i)
			fill[r]++
		}
	}

	var ends []int32
	for i := int32(0); i < int32(n); i++ {
		if !l.water[i] && float64(l.discharge[i]) >= riverMouth {
			ends = append(ends, i)
		}
	}
	sort.Slice(ends, func(a, b int) bool {
		if l.discharge[ends[a]] != l.discharge[ends[b]] {
			return l.discharge[ends[a]] > l.discharge[ends[b]]
		}
		return ends[a] < ends[b]
	})
	used := make([]bool, n)
	var out []spot
	var path []int32
	for _, end := range ends {
		if used[end] {
			continue
		}
		if r := l.receiver[end]; r >= 0 && !l.water[r] && !used[r] {
			continue // not where this river ends
		}
		path = append(path[:0], end)
		used[end] = true
		km := 0.0
		for cur := end; ; {
			up := int32(-1)
			for _, d := range donors[off[cur]:off[cur+1]] {
				if used[d] || l.isSea(d) {
					continue
				}
				if up < 0 || l.discharge[d] > l.discharge[up] {
					up = d
				}
			}
			if up < 0 || l.discharge[up] < riverSmall {
				break
			}
			km += geo.Dist(g.Pos[cur], g.Pos[up]) * l.km
			path = append(path, up)
			used[up] = true
			cur = up
		}
		if km < minRiverKm || len(path) < minRiverCells {
			continue
		}
		// The name stands halfway up, on dry ground if the middle is a lake.
		mid := len(path) / 2
		for step := 0; step < len(path); step++ {
			if k := mid + step; k < len(path) && !l.water[path[k]] {
				mid = k
				break
			}
			if k := mid - step; k >= 0 && !l.water[path[k]] {
				mid = k
				break
			}
		}
		out = append(out, spot{feature(g, world.PlaceRiver, path[mid], km), append([]int32(nil), path...)})
		if len(out) == maxRivers {
			break
		}
	}
	return out
}

// root is one made-up word for a piece of geography.
func (lg language) root(r *rand.Rand) string {
	if r.Float64() < 0.5 {
		return title(join(lg.word(r, 1+r.IntN(2)), pick(r, lg.placeEnds)))
	}
	return title(lg.word(r, 2+r.IntN(2)))
}

// nameFeatures names every feature in the language of the culture it lies in,
// or at sea in that of the nearest capital: a made-up word, and for most
// kinds the plain word for what it is. No name is used twice, nor is one a
// country or a city already has.
func nameFeatures(l *land, speech *tongues, gy *geography) {
	g := l.g
	for i := range gy.spots {
		f := &gy.spots[i].Feature
		lg := speech.at(g, f.Cell)
		r := speech.names.of(streamPlace+placeStreams[f.Kind], f.Cell)
		if f.Kind == world.PlaceContinent {
			f.Name = speech.names.unique(r, lg.country, lg)
			continue
		}
		at := ground{lat: f.Lat}
		if !l.water[f.Cell] {
			at.height = float64(l.height[f.Cell])
		}
		var word string
		word, f.Meaning = speech.names.meaningful(r, lg, placeMeans, wordsFor(f.Kind, at), lg.root)
		p := r.Float64()
		switch f.Kind {
		case world.PlaceOcean:
			f.Name = word + " Ocean"
		case world.PlaceSea:
			switch {
			case f.Size >= gulfKm2 && p < 0.6:
				f.Name = word + " Sea"
			case f.Size >= gulfKm2:
				f.Name = "Sea of " + word
			case p < 0.4:
				f.Name = "Gulf of " + word
			case p < 0.7:
				f.Name = "Bay of " + word
			default:
				f.Name = word + " Sea"
			}
		case world.PlaceLake:
			f.Name = "Lake " + word
		case world.PlaceRange:
			f.Name = word + " Mountains"
			if p >= 0.6 {
				f.Name = word + " Range"
			}
		case world.PlaceDesert:
			switch {
			case p < 0.7:
				f.Name = word + " Desert"
			case p < 0.85:
				f.Name = word + " Sands"
			default:
				f.Name = word + " Waste"
			}
		case world.PlaceIsland:
			f.Name = word
			if p >= 0.75 {
				f.Name = "Isle of " + word
			}
		default: // a river goes by its bare name
			f.Name = word
		}
	}
}
