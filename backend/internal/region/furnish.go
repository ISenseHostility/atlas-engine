package region

import (
	"container/heap"
	"math"
	"sort"

	"planet/internal/rng"
	"planet/internal/stages/countries"
	"planet/internal/world"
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
	gap := math.Max(10, float64(wd)/22)
	edge := max(4, wd/64)
	var cand []pin
	settled := 0
	for y := edge; y < wd-edge; y += 2 {
		for x := edge; x < wd-edge; x += 2 {
			i := y*wd + x
			d := float64(r.Density[i])
			if !land(i) || river[i] || d < villageMinDensity || float64(r.TempWarm[i]) < villageMinWarm || r.Ice[i] > 0 ||
				r.Country[i] == world.CountryUnclaimed || r.Country[i] == world.CountryWater {
				continue
			}
			settled++
			near := false
			for _, t := range r.Towns {
				if math.Hypot(t.X-float64(x), t.Y-float64(y)) < gap {
					near = true
					break
				}
			}
			if near {
				continue
			}
			s := float64(slope[i])
			flat := 1 / (1 + (s/40)*(s/40))
			wet := 1 + 1.5*math.Exp(-waterKm(i)/math.Max(3, 4*px))
			cand = append(cand, pin{at: i, score: math.Sqrt(d) * flat * wet * (0.7 + 0.6*speck(x, y, seed))})
		}
	}
	// As many as the settled land has room for.
	most := min(maxVillages, int(math.Round(float64(settled)*4/float64(n)*maxVillages)))
	picked := apart(wd, cand, most, gap)
	// In the order of the raster, so a village's name does not hang on the others' scores.
	sort.Slice(picked, func(a, b int) bool { return picked[a].at < picked[b].at })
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
	// The people a village holds: those of the ground a short walk around it.
	reach := math.Max(1.5, math.Min(6, gap*px/4))
	for _, c := range picked {
		x, y := float64(c.at%wd)+0.5, float64(c.at/wd)+0.5
		lon, lat := r.LonLat(x, y)
		// Some are a hamlet and some nearly a town, on the same ground.
		people := float64(r.Density[c.at]) * math.Pi * reach * reach * 0.35 * (0.45 + 1.4*speck(c.at%wd, c.at/wd, seed^0xB16))
		people = math.Round(math.Max(120, math.Min(9000, people))/10) * 10
		r.Villages = append(r.Villages, Village{
			Name: namer.Place(r.cultureNear(c.at), streamVillage, placeID(lon, lat)), Country: nameOf[int(r.Country[c.at])],
			Population: people, X: x, Y: y,
		})
	}

	// ---- farmland -----------------------------------------------------------
	r.Farm = make([]uint8, n)
	arable := func(i int) bool {
		return land(i) && !river[i] && r.Ice[i] == 0 && float64(slope[i]) <= farmMaxSlope && float64(r.TempWarm[i]) >= farmMinWarm &&
			(float64(r.Precip[i]) >= farmMinRain || waterKm(i) <= 4)
	}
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

	// ---- tracks -------------------------------------------------------------
	r.Tracks = r.tracks(slope, river)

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

// tracks routes a way from every village to the nearest town, road or way
// already made, over the easiest ground, on a raster of trackCells a side:
// a search outward from each village in turn, the largest first, so the ways
// gather into a few that many villages share.
func (r *Region) tracks(slope []float32, river []bool) []Line {
	if len(r.Villages) == 0 {
		return nil
	}
	wd := r.Size
	step := max(1, (wd+trackCells-1)/trackCells)
	cw := (wd + step - 1) / step
	nc := cw * cw
	cellOf := func(x, y float64) int {
		return min(cw-1, max(0, int(y)/step))*cw + min(cw-1, max(0, int(x)/step))
	}
	// What a step into each cell costs: steep ground more, a river as much
	// as a long detour, water nothing can cross.
	cost := make([]float64, nc)
	for cy := 0; cy < cw; cy++ {
		for cx := 0; cx < cw; cx++ {
			i := min(wd-1, cy*step+step/2)*wd + min(wd-1, cx*step+step/2)
			switch {
			case r.Ocean[i] != 0 || r.Lake[i] != 0:
				cost[cy*cw+cx] = math.Inf(1)
			default:
				s := float64(slope[i]) / 50
				c := 1 + s*s
				if river[i] {
					c += 8
				}
				cost[cy*cw+cx] = c
			}
		}
	}
	// Where a way may end: at a town, on a road, or on a way already made.
	goal := make([]bool, nc)
	goals := 0
	mark := func(c int) {
		if !goal[c] && !math.IsInf(cost[c], 1) {
			goal[c] = true
			goals++
		}
	}
	for _, t := range r.Towns {
		if r.Inside(t.X, t.Y) {
			mark(cellOf(t.X, t.Y))
		}
	}
	for _, road := range r.Roads {
		for k := 1; k < len(road); k++ {
			ax, ay, bx, by := float64(road[k-1][0]), float64(road[k-1][1]), float64(road[k][0]), float64(road[k][1])
			steps := max(1, int(math.Hypot(bx-ax, by-ay)/float64(step)*2))
			for s := 0; s <= steps; s++ {
				t := float64(s) / float64(steps)
				if x, y := ax+(bx-ax)*t, ay+(by-ay)*t; r.Inside(x, y) {
					mark(cellOf(x, y))
				}
			}
		}
	}
	// The largest village first: the others' ways join its own. In a region
	// without a town or a road, all ways lead to it.
	order := make([]int, len(r.Villages))
	for k := range order {
		order[k] = k
	}
	sort.SliceStable(order, func(a, b int) bool { return r.Villages[order[a]].Population > r.Villages[order[b]].Population })
	if goals == 0 {
		mark(cellOf(r.Villages[order[0]].X, r.Villages[order[0]].Y))
	}
	centre := func(c int32) [2]float32 {
		return [2]float32{float32(int(c)%cw*step) + float32(step)/2, float32(int(c)/cw*step) + float32(step)/2}
	}
	best := make([]float64, nc)
	from := make([]int32, nc)
	var out []Line
	for _, k := range order {
		v := r.Villages[k]
		start := cellOf(v.X, v.Y)
		if goal[start] || math.IsInf(cost[start], 1) {
			continue // already on a road, or cut off on a rock in the water
		}
		for i := range best {
			best[i], from[i] = math.Inf(1), -1
		}
		h := &trackHeap{{int32(start), 0}}
		best[start] = 0
		end := int32(-1)
		for h.Len() > 0 {
			cur := heap.Pop(h).(trackNode)
			if cur.cost > best[cur.cell] {
				continue
			}
			if goal[cur.cell] {
				end = cur.cell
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
					if math.IsInf(cost[j], 1) {
						continue
					}
					if c := cur.cost + cost[j]*math.Hypot(float64(dx), float64(dy)); c < best[j] {
						best[j], from[j] = c, cur.cell
						heap.Push(h, trackNode{int32(j), c})
					}
				}
			}
		}
		if end < 0 {
			continue // on an island of its own
		}
		// From the goal back to the village, then turned round.
		var line Line
		for c := end; c >= 0 && int(c) != start; c = from[c] {
			line = append(line, centre(c))
			goal[c] = true
		}
		goal[start] = true
		line = append(line, [2]float32{float32(v.X), float32(v.Y)})
		for a, b := 0, len(line)-1; a < b; a, b = a+1, b-1 {
			line[a], line[b] = line[b], line[a]
		}
		if len(line) >= 2 {
			out = append(out, easeLine(line))
		}
	}
	return out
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
