package region

import (
	"container/heap"
	"math"
	"sort"
	"strings"

	"planet/internal/folk"
	"planet/internal/rng"
	"planet/internal/stages/countries"
)

// Furnishing: what people have made of a region that the world's grid is too
// coarse to hold. Villages stand on its best ground, fields lie around every
// settlement, a track runs from each village to the nearest town or road,
// and where a road or a track crosses a river there is a bridge. All of it
// follows from the region's own raster and the world's people; it draws no
// random numbers, so the same square is furnished the same way every time.

const (
	maxVillages = 48
	maxBridges  = 60
	// trackCells is the side of the raster the tracks are routed on.
	trackCells = 192

	villageMinDensity = 1.0  // people per km² under which no village stands
	villageMinWarm    = 6.0  // °C of the warmest month
	farmMinWarm       = 8.0  // °C of the warmest month
	farmMinRain       = 250. // mm a year, unless water is near
	farmMaxSlope      = 60.0 // m per km
	farmPerPerson     = 0.006
	streamVillage     = streamIsland + 1
)

// Village is a settlement too small for the world's map.
type Village struct {
	Name       string  `json:"name"`
	Country    string  `json:"country,omitempty"`
	Population float64 `json:"population"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
}

// Bridge is where a road or a track crosses a river.
type Bridge struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// Track is true for a bridge on a track, false for one on a road.
	Track bool `json:"track,omitempty"`
	// Flow is the river under it, m³/s.
	Flow float64 `json:"flow"`
}

// speck is a fixed pseudo-random number in 0…1 for a pixel.
func speck(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed
	h ^= h >> 31
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 29
	return float64(h>>11) / float64(1<<53)
}

// furnish sets the villages, the farmland, the tracks and the bridges.
func (r *Region) furnish(w World, q []float64) {
	if r.Density == nil || r.Country == nil || w.Countries == nil {
		return
	}
	wd := r.Size
	n := wd * wd
	px := r.KmPerPixel
	seed := uint64(rng.Derive(w.MasterSeed, "region-furnish"))
	land := func(i int) bool { return r.Ocean[i] == 0 && r.Lake[i] == 0 }

	// The slope of the ground, m per km.
	slope := make([]float32, n)
	for y := 0; y < wd; y++ {
		for x := 0; x < wd; x++ {
			at := func(xx, yy int) float64 {
				return float64(r.Height[max(0, min(wd-1, yy))*wd+max(0, min(wd-1, xx))])
			}
			slope[y*wd+x] = float32(math.Hypot(at(x+1, y)-at(x-1, y), at(x, y+1)-at(x, y-1)) / (2 * px))
		}
	}
	// How far each pixel is from water a village can use: a river, a lake
	// or the shore. In pixels, by steps along rows and columns.
	thr := riverThreshold(q, r)
	river := make([]bool, n)
	far := int32(math.MaxInt32)
	dist := make([]int32, n)
	var queue []int32
	for i := 0; i < n; i++ {
		dist[i] = far
		river[i] = land(i) && q[i] >= thr && float64(r.Ice[i]) < iceCover
		if river[i] || !land(i) {
			dist[i] = 0
			queue = append(queue, int32(i))
		}
	}
	for k := 0; k < len(queue); k++ {
		i := int(queue[k])
		x, y := i%wd, i/wd
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			xx, yy := x+d[0], y+d[1]
			if xx < 0 || yy < 0 || xx >= wd || yy >= wd {
				continue
			}
			if j := yy*wd + xx; dist[j] == far {
				dist[j] = dist[i] + 1
				queue = append(queue, int32(j))
			}
		}
	}
	waterKm := func(i int) float64 {
		if dist[i] == far {
			return math.Inf(1)
		}
		return float64(dist[i]) * px
	}

	nameOf := map[int]string{}
	for _, row := range w.Countries.Table {
		nameOf[row.ID] = row.Name
	}

	// ---- villages -----------------------------------------------------------
	// They stand on a lattice fixed to the planet (lattice.go), so a region
	// beside this one, or over it, has the same ones.
	gap := math.Max(10, float64(wd)/22)
	sites, cellKm := r.villageSites(w, gap*px)
	namer := countries.NewStateNamer(w.Countries, uint64(rng.Derive(w.MasterSeed, "region-villages")))
	for _, f := range w.Countries.Features {
		namer.Taken(f.Name)
	}
	for _, s := range w.Countries.Sights {
		namer.Taken(s.Name)
	}
	for _, s := range r.Sights {
		namer.Taken(s.Name)
	}
	for _, t := range r.Towns {
		namer.Taken(t.Name)
	}
	dry := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < wd && y < wd && land(y*wd+x) && !river[y*wd+x]
	}
	kept := sites[:0]
	for _, s := range sites {
		if r.Inside(s.x, s.y) && len(r.Villages) < maxVillages {
			// On this raster the spot may be a river or a pond: the dry ground beside it.
			x, y := int(s.x), int(s.y)
			if !dry(x, y) {
				best := math.Inf(1)
				bx, by := -1, -1
				for dy := -3; dy <= 3; dy++ {
					for dx := -3; dx <= 3; dx++ {
						if d := math.Hypot(float64(dx), float64(dy)); d < best && dry(x+dx, y+dy) {
							best, bx, by = d, x+dx, y+dy
						}
					}
				}
				if bx < 0 {
					continue // under water at this detail
				}
				s.x, s.y = float64(bx)+0.5, float64(by)+0.5
			}
			// Kept as the raster's lines are: a track starts on the very spot.
			s.x, s.y = float64(float32(s.x)), float64(float32(s.y))
			s.placed = true
			r.Villages = append(r.Villages, Village{
				Name: namer.Place(s.culture, streamVillage, placeID(s.lon, s.lat)), Country: nameOf[s.country],
				Population: s.people, X: s.x, Y: s.y,
			})
		} else if r.Inside(s.x, s.y) {
			continue
		}
		kept = append(kept, s)
	}
	sites = kept
	// In the order of the raster.
	sort.SliceStable(r.Villages, func(a, b int) bool {
		if int(r.Villages[a].Y) != int(r.Villages[b].Y) {
			return r.Villages[a].Y < r.Villages[b].Y
		}
		return r.Villages[a].X < r.Villages[b].X
	})

	// ---- farmland -----------------------------------------------------------
	r.Farm = make([]uint8, n)
	arable := func(i int) bool {
		return land(i) && !river[i] && r.Ice[i] == 0 && float64(slope[i]) <= farmMaxSlope && float64(r.TempWarm[i]) >= farmMinWarm &&
			(float64(r.Precip[i]) >= farmMinRain || waterKm(i) <= 4)
	}
	// Elves and fauns live in the wood and do not fell it: on their land the
	// forest stands right up to the houses.
	wooded := map[uint8]bool{}
	for _, bd := range r.BiomeTable {
		name := strings.ToLower(bd.Name)
		for _, word := range []string{"forest", "wood", "taiga", "jungle"} {
			if strings.Contains(name, word) {
				wooded[uint8(bd.ID)] = true
			}
		}
	}
	keptWood := func(i int) bool {
		if len(w.Races) == 0 || r.Culture == nil || !wooded[r.Biome[i]] {
			return false
		}
		k := int(r.Culture[i])
		return k >= 1 && k <= len(w.Races) && folk.KeepsWoods(w.Races[k-1])
	}
	standing := make([]bool, n)
	fields := func(cx, cy, people float64) {
		// The fields that feed a place, and a ragged edge to them.
		rad := math.Max(1.5, math.Sqrt(people*farmPerPerson/math.Pi)*1.5/px)
		rad = math.Min(rad, float64(wd)/5)
		x0, x1 := max(0, int(cx-rad*1.3)), min(wd-1, int(cx+rad*1.3))
		y0, y1 := max(0, int(cy-rad*1.3)), min(wd-1, int(cy+rad*1.3))
		block := max(2, int(rad/3))
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				ragged := rad * (0.7 + 0.6*speck(x/block, y/block, seed^0xF1E1D))
				if i := y*wd + x; math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) <= ragged && arable(i) {
					if keptWood(i) {
						standing[i] = true
						continue
					}
					r.Farm[i] = 1
				}
			}
		}
	}
	for _, t := range r.Towns {
		if r.Inside(t.X, t.Y) {
			fields(t.X, t.Y, t.Population)
		}
	}
	for _, v := range r.Villages {
		fields(v.X, v.Y, v.Population)
	}
	farm := 0
	for _, f := range r.Farm {
		farm += int(f)
	}
	r.Stats.FarmKm2 = math.Round(float64(farm) * px * px)
	wood := 0
	for _, k := range standing {
		if k {
			wood++
		}
	}
	r.Stats.WoodKeptKm2 = math.Round(float64(wood) * px * px)

	// ---- tracks -------------------------------------------------------------
	r.Tracks = r.ways(w, sites, cellKm, slope, river)

	// ---- bridges ------------------------------------------------------------
	var found []Bridge
	cross := func(lines []Line, track bool) {
		for _, line := range lines {
			run, flow := 0, 0.0
			var sx, sy float64
			for k := 1; k < len(line); k++ {
				ax, ay, bx, by := float64(line[k-1][0]), float64(line[k-1][1]), float64(line[k][0]), float64(line[k][1])
				steps := max(1, int(math.Hypot(bx-ax, by-ay)*2))
				for s := 0; s < steps; s++ {
					t := float64(s) / float64(steps)
					x, y := ax+(bx-ax)*t, ay+(by-ay)*t
					xi, yi := int(x), int(y)
					wet := xi >= 0 && yi >= 0 && xi < wd && yi < wd && river[yi*wd+xi]
					switch {
					case wet:
						run++
						sx, sy = sx+x, sy+y
						flow = math.Max(flow, q[yi*wd+xi])
					case run > 0:
						// A short wet run is a crossing; a long one is a way along the bank.
						if run <= 10 {
							found = append(found, Bridge{X: sx / float64(run), Y: sy / float64(run), Track: track, Flow: math.Round(flow*10) / 10})
						}
						run, flow, sx, sy = 0, 0, 0, 0
					}
				}
			}
		}
	}
	cross(r.Roads, false)
	cross(r.Tracks, true)
	sort.SliceStable(found, func(a, b int) bool { return found[a].Flow > found[b].Flow })
	for _, b := range found {
		if len(r.Bridges) == maxBridges {
			break
		}
		ok := true
		for _, o := range r.Bridges {
			if math.Hypot(b.X-o.X, b.Y-o.Y) < 6 {
				ok = false
				break
			}
		}
		if ok {
			r.Bridges = append(r.Bridges, b)
		}
	}
	r.Stats.Villages, r.Stats.Bridges = len(r.Villages), len(r.Bridges)
}

type trackNode struct {
	cell int32
	cost float64
}
type trackHeap []trackNode

func (h trackHeap) Len() int           { return len(h) }
func (h trackHeap) Less(a, b int) bool { return h[a].cost < h[b].cost }
func (h trackHeap) Swap(a, b int)      { h[a], h[b] = h[b], h[a] }
func (h *trackHeap) Push(x any)        { *h = append(*h, x.(trackNode)) }
func (h *trackHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// trackGrid is the raster a way round the water is found on.
type trackGrid struct {
	cw, step int
	cost     []float64
	best     []float64
	from     []int32
}

// newTrackGrid reads what a step into each cell costs: steep ground more, a
// river as much as a long detour, water nothing can cross.
func (r *Region) newTrackGrid(slope []float32, river []bool) *trackGrid {
	wd := r.Size
	step := max(1, (wd+trackCells-1)/trackCells)
	cw := (wd + step - 1) / step
	g := &trackGrid{cw: cw, step: step, cost: make([]float64, cw*cw), best: make([]float64, cw*cw), from: make([]int32, cw*cw)}
	for cy := 0; cy < cw; cy++ {
		for cx := 0; cx < cw; cx++ {
			i := min(wd-1, cy*step+step/2)*wd + min(wd-1, cx*step+step/2)
			switch {
			case r.Ocean[i] != 0 || r.Lake[i] != 0:
				g.cost[cy*cw+cx] = math.Inf(1)
			default:
				s := float64(slope[i]) / 50
				c := 1 + s*s
				if river[i] {
					c += 8
				}
				g.cost[cy*cw+cx] = c
			}
		}
	}
	return g
}

// path is the cheapest way from one raster spot to another, nil when the
// water leaves none.
func (g *trackGrid) path(ax, ay, bx, by float64) Line {
	cw, step := g.cw, g.step
	cellOf := func(x, y float64) int {
		return min(cw-1, max(0, int(y)/step))*cw + min(cw-1, max(0, int(x)/step))
	}
	start, goal := cellOf(ax, ay), cellOf(bx, by)
	if start == goal {
		return Line{{float32(ax), float32(ay)}, {float32(bx), float32(by)}}
	}
	if math.IsInf(g.cost[start], 1) {
		return nil
	}
	for i := range g.best {
		g.best[i], g.from[i] = math.Inf(1), -1
	}
	h := &trackHeap{{int32(start), 0}}
	g.best[start] = 0
	found := false
	for h.Len() > 0 {
		cur := heap.Pop(h).(trackNode)
		if cur.cost > g.best[cur.cell] {
			continue
		}
		if int(cur.cell) == goal {
			found = true
			break
		}
		cx, cy := int(cur.cell)%cw, int(cur.cell)/cw
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				xx, yy := cx+dx, cy+dy
				if (dx == 0 && dy == 0) || xx < 0 || yy < 0 || xx >= cw || yy >= cw {
					continue
				}
				j := yy*cw + xx
				// The far end may stand on a quay the coarse raster calls water.
				if math.IsInf(g.cost[j], 1) && j != goal {
					continue
				}
				c := g.cost[j]
				if math.IsInf(c, 1) {
					c = 1
				}
				if c = cur.cost + c*math.Hypot(float64(dx), float64(dy)); c < g.best[j] {
					g.best[j], g.from[j] = c, cur.cell
					heap.Push(h, trackNode{int32(j), c})
				}
			}
		}
	}
	if !found {
		return nil
	}
	centre := func(c int32) [2]float32 {
		return [2]float32{float32(int(c)%cw*step) + float32(step)/2, float32(int(c)/cw*step) + float32(step)/2}
	}
	// From the far end back to the start, then turned round.
	line := Line{{float32(bx), float32(by)}}
	for c := g.from[goal]; c >= 0 && int(c) != start; c = g.from[c] {
		line = append(line, centre(c))
	}
	line = append(line, [2]float32{float32(ax), float32(ay)})
	for a, b := 0, len(line)-1; a < b; a, b = a+1, b-1 {
		line[a], line[b] = line[b], line[a]
	}
	return easeLine(line)
}

// easeLine rounds the corners a raster gives a way: each inner point moves
// half way to the middle of its neighbours.
func easeLine(l Line) Line {
	if len(l) < 3 {
		return l
	}
	out := make(Line, len(l))
	out[0], out[len(l)-1] = l[0], l[len(l)-1]
	for i := 1; i < len(l)-1; i++ {
		out[i] = [2]float32{0.5*l[i][0] + 0.25*(l[i-1][0]+l[i+1][0]), 0.5*l[i][1] + 0.25*(l[i-1][1]+l[i+1][1])}
	}
	return out
}
