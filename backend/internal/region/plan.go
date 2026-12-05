package region

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"planet/internal/rng"
)

// A town plan is the last step of the zoom: the streets of one town of a
// region, a few hundred metres to a few km across. A region's raster is
// about a km a pixel, so the plan is not read off it: it is laid out from
// what the region knows of the town. How many people live there sets its
// size and its blocks, the sea or lake beside it gives it a quay and piers,
// the river through it its banks and bridges, the roads of the world its
// main streets and gates, the higher ground its castle, and its wealth its
// walls, its market and its rich and poor quarters.

// Kinds of wall.
const (
	WallStone    = "stone"
	WallPalisade = "palisade"
)

// Districts of a town.
const (
	DistrictHomes    = "homes"
	DistrictMerchant = "merchant"
	DistrictHarbour  = "harbour"
	DistrictCraft    = "craft"
	DistrictPoor     = "poor"
	DistrictNoble    = "noble"
	DistrictCastle   = "castle"
	DistrictTemple   = "temple"
	DistrictSuburb   = "suburb"
	// DistrictQuarter is the quarter of a people who are not the town's own.
	DistrictQuarter = "quarter"
)

// Point is a place on a plan, m east and south of its top left corner.
type Point [2]float64

// PlanBlock is one block of houses.
type PlanBlock struct {
	District string  `json:"district"`
	Points   []Point `json:"points"`
	// Old marks a block of the old town: the streets the town was founded with.
	Old bool `json:"old,omitempty"`
}

// PlanStreet is a main street inside the walls, or the road it becomes outside.
type PlanStreet struct {
	Points []Point `json:"points"`
	// Outside is true for the road beyond the gate.
	Outside bool `json:"outside,omitempty"`
}

// PlanPlace is a named spot: the market, a gate, a bridge, the keep, a
// temple or the harbour.
type PlanPlace struct {
	Kind string  `json:"kind"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// PlanBridge crosses the river from A to B.
type PlanBridge struct {
	A Point `json:"a"`
	B Point `json:"b"`
}

// Plan is the street plan of one town.
type Plan struct {
	Name       string  `json:"name"`
	Country    string  `json:"country,omitempty"`
	Capital    bool    `json:"capital,omitempty"`
	Port       bool    `json:"port,omitempty"`
	Population float64 `json:"population"`
	// Wealth is the town's index, 100 for the world's mean; 0 when not known.
	Wealth float64 `json:"wealth"`
	// SizeM is the side of the square the plan is drawn on, m. North is up.
	SizeM float64 `json:"sizeM"`
	// Walls is the kind of wall, "" for an open town; Wall its stretches,
	// Towers its towers.
	Walls  string    `json:"walls"`
	Wall   [][]Point `json:"wall"`
	Towers []Point   `json:"towers"`
	// Water is "sea" or "lake" when the town lies on one, and Shore the
	// outline of that water. Piers run out from the quay.
	Water string     `json:"water,omitempty"`
	Shore []Point    `json:"shore"`
	Piers [][2]Point `json:"piers"`
	// River is the middle of the river through the town, RiverM its width.
	River   []Point      `json:"river"`
	RiverM  float64      `json:"riverM,omitempty"`
	Bridges []PlanBridge `json:"bridges"`
	// MarketM is the radius of the market square, at Market.
	Market  Point        `json:"market"`
	MarketM float64      `json:"marketM"`
	Streets []PlanStreet `json:"streets"`
	Blocks  []PlanBlock  `json:"blocks"`
	Places  []PlanPlace  `json:"places"`
	// Districts counts the blocks of each district.
	Districts map[string]int `json:"districts"`
	// What the chronicle knows of the town; all zero without a history.
	// FoundedYearsAgo is when it was founded and Ancient says it stood when
	// the history begins. OldM is how far the old town reaches from the
	// market, m, and OldBlocks how many blocks stand in it; 0 for a town
	// that has not outgrown the streets it began with.
	FoundedYearsAgo int     `json:"foundedYearsAgo,omitempty"`
	Ancient         bool    `json:"ancient,omitempty"`
	OldM            float64 `json:"oldM,omitempty"`
	OldBlocks       int     `json:"oldBlocks,omitempty"`
	// Quarter is the people who have a quarter of their own in the town, ""
	// for none.
	Quarter string `json:"quarter,omitempty"`
	// Note says in a sentence or two what kind of town it is.
	Note string `json:"note"`
}

type vec struct{ x, y float64 }

func (a vec) add(b vec) vec     { return vec{a.x + b.x, a.y + b.y} }
func (a vec) sub(b vec) vec     { return vec{a.x - b.x, a.y - b.y} }
func (a vec) mul(s float64) vec { return vec{a.x * s, a.y * s} }
func (a vec) dot(b vec) float64 { return a.x*b.x + a.y*b.y }
func (a vec) len() float64      { return math.Hypot(a.x, a.y) }
func (a vec) perp() vec         { return vec{-a.y, a.x} }
func polar(angle float64) vec   { return vec{math.Cos(angle), math.Sin(angle)} }
func (a vec) unit() vec {
	if l := a.len(); l > 0 {
		return vec{a.x / l, a.y / l}
	}
	return vec{1, 0}
}

// clipHalf keeps the part of a convex polygon where p·n ≤ d.
func clipHalf(poly []vec, n vec, d float64) []vec {
	var out []vec
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		da, db := a.dot(n)-d, b.dot(n)-d
		if da <= 0 {
			out = append(out, a)
		}
		if (da < 0 && db > 0) || (da > 0 && db < 0) {
			out = append(out, a.add(b.sub(a).mul(da/(da-db))))
		}
	}
	return out
}

// shoelace is the signed area of a polygon and its centroid.
func shoelace(poly []vec) (float64, vec) {
	a, c := 0.0, vec{}
	for i := range poly {
		p, q := poly[i], poly[(i+1)%len(poly)]
		cross := p.x*q.y - q.x*p.y
		a += cross
		c = c.add(p.add(q).mul(cross))
	}
	if math.Abs(a) < 1e-9 {
		return 0, vec{}
	}
	return a / 2, c.mul(1 / (3 * a))
}

// inset moves every side of a convex polygon inward by m.
func inset(poly []vec, m float64) []vec {
	_, c := shoelace(poly)
	out := poly
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		if b.sub(a).len() < 1e-6 {
			continue
		}
		n := b.sub(a).perp().unit()
		if n.dot(c.sub(a)) > 0 {
			n = n.mul(-1) // outward
		}
		if out = clipHalf(out, n, a.dot(n)-m); len(out) < 3 {
			return nil
		}
	}
	return out
}

// hull is the convex hull of points.
func hull(pts []vec) []vec {
	p := append([]vec(nil), pts...)
	sort.Slice(p, func(a, b int) bool { return p[a].x < p[b].x || (p[a].x == p[b].x && p[a].y < p[b].y) })
	cross := func(o, a, b vec) float64 { return (a.x-o.x)*(b.y-o.y) - (a.y-o.y)*(b.x-o.x) }
	var h []vec
	for pass := 0; pass < 2; pass++ {
		start := len(h)
		for _, q := range p {
			for len(h) >= start+2 && cross(h[len(h)-2], h[len(h)-1], q) <= 0 {
				h = h[:len(h)-1]
			}
			h = append(h, q)
		}
		h = h[:len(h)-1]
		for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
			p[i], p[j] = p[j], p[i]
		}
	}
	return h
}

// inside reports whether p lies in a convex polygon.
func inside(poly []vec, p vec) bool {
	sign := 0.0
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		c := (b.x-a.x)*(p.y-a.y) - (b.y-a.y)*(p.x-a.x)
		if c != 0 {
			if sign != 0 && (c > 0) != (sign > 0) {
				return false
			}
			sign = c
		}
	}
	return true
}

// reach is how far a ray from the origin along d goes before it leaves a
// convex polygon around the origin.
func reach(poly []vec, d vec) float64 {
	best := math.Inf(1)
	for i := range poly {
		a, e := poly[i], poly[(i+1)%len(poly)].sub(poly[i])
		den := d.x*e.y - d.y*e.x
		if math.Abs(den) < 1e-12 {
			continue
		}
		t := (a.x*e.y - a.y*e.x) / den
		u := (a.x*d.y - a.y*d.x) / den
		if t > 0 && u >= -1e-9 && u <= 1+1e-9 && t < best {
			best = t
		}
	}
	return best
}

// compass names a direction on a plan, y pointing south.
func compass(d vec) string {
	names := []string{"East", "South-East", "South", "South-West", "West", "North-West", "North", "North-East"}
	a := math.Atan2(d.y, d.x)
	return names[((int(math.Round(a/(math.Pi/4)))%8)+8)%8]
}

// setting is what the region knows of a town's ground.
type setting struct {
	water    string // "sea" or "lake", "" for none near
	toWater  vec    // unit, toward the water
	river    bool
	flow     float64 // m³/s
	along    vec     // unit, downstream
	uphill   vec     // unit, toward the higher ground; zero on flat land
	roads    []vec   // unit directions of the roads that leave the town
	hasRoads bool
}

// settingOf reads the ground of a town off the region's raster.
func (r *Region) settingOf(t Town) setting {
	var s setting
	wd := r.Size
	cx, cy := int(t.X), int(t.Y)
	at := func(x, y int) int { return max(0, min(wd-1, y))*wd + max(0, min(wd-1, x)) }
	// Water: the nearest sea or lake, and the way to it.
	look := 2.2
	if t.Port {
		look = 6
	}
	near, kind := math.Inf(1), ""
	for dy := -6; dy <= 6; dy++ {
		for dx := -6; dx <= 6; dx++ {
			x, y := cx+dx, cy+dy
			if x < 0 || y < 0 || x >= wd || y >= wd {
				continue
			}
			i := y*wd + x
			if d := math.Hypot(float64(dx), float64(dy)); (r.Ocean[i] == 1 || r.Lake[i] == 1) && d < near {
				near, kind = d, "sea"
				if r.Ocean[i] == 0 {
					kind = "lake"
				}
			}
		}
	}
	if near <= look {
		var sum vec
		for dy := -7; dy <= 7; dy++ {
			for dx := -7; dx <= 7; dx++ {
				x, y := cx+dx, cy+dy
				if x < 0 || y < 0 || x >= wd || y >= wd {
					continue
				}
				d := math.Hypot(float64(dx), float64(dy))
				if i := y*wd + x; (r.Ocean[i] == 1 || r.Lake[i] == 1) && d <= near+1.6 && d > 0 {
					sum = sum.add(vec{float64(dx) / d, float64(dy) / d})
				}
			}
		}
		if sum.len() > 1e-6 {
			s.water, s.toWater = kind, sum.unit()
		}
	}
	if s.water == "" && t.Port {
		// A port's harbour is on the water, however far the raster puts the
		// town from it: toward the nearest water of the region.
		far := math.Inf(1)
		for y := 0; y < wd; y += 2 {
			for x := 0; x < wd; x += 2 {
				i := y*wd + x
				if d := math.Hypot(float64(x-cx), float64(y-cy)); (r.Ocean[i] == 1 || r.Lake[i] == 1) && d < far && d > 0 {
					far = d
					s.toWater = vec{float64(x-cx) / d, float64(y-cy) / d}
					s.water = "sea"
					if r.Ocean[i] == 0 {
						s.water = "lake"
					}
				}
			}
		}
	}
	// The river: the nearest stretch of one that passes the town.
	best := 1.8
	p := vec{t.X, t.Y}
	for _, rv := range r.Rivers {
		for k := 1; k < len(rv.Points); k++ {
			a, b := vec{float64(rv.Points[k-1][0]), float64(rv.Points[k-1][1])}, vec{float64(rv.Points[k][0]), float64(rv.Points[k][1])}
			e := b.sub(a)
			l2 := e.dot(e)
			if l2 < 1e-9 {
				continue
			}
			u := math.Max(0, math.Min(1, p.sub(a).dot(e)/l2))
			if d := p.sub(a.add(e.mul(u))).len(); d < best {
				best = d
				s.river, s.along = true, e.unit()
				s.flow = math.Max(float64(rv.Points[k-1][2]), float64(rv.Points[k][2]))
				if rv.Points[k][2] < rv.Points[k-1][2] {
					s.along = s.along.mul(-1)
				}
			}
		}
	}
	// The higher ground.
	g := vec{float64(r.Height[at(cx+2, cy)] - r.Height[at(cx-2, cy)]), float64(r.Height[at(cx, cy+2)] - r.Height[at(cx, cy-2)])}
	if g.len() > 8 {
		s.uphill = g.unit()
	}
	// The roads of the world that leave the town.
	for _, line := range r.Roads {
		hit, d0 := -1, 2.5
		for k, q := range line {
			if d := math.Hypot(float64(q[0])-t.X, float64(q[1])-t.Y); d < d0 {
				hit, d0 = k, d
			}
		}
		if hit < 0 {
			continue
		}
		for _, step := range []int{1, -1} {
			for k := hit + step; k >= 0 && k < len(line); k += step {
				d := vec{float64(line[k][0]) - t.X, float64(line[k][1]) - t.Y}
				if d.len() >= 5 || ((k == 0 || k == len(line)-1) && d.len() >= 2) {
					s.roads = append(s.roads, d.unit())
					break
				}
			}
		}
	}
	s.hasRoads = len(s.roads) > 0
	return s
}

// Plan lays out the streets of town n of the region.
func (r *Region) Plan(n int) (*Plan, bool) {
	if n < 0 || n >= len(r.Towns) {
		return nil, false
	}
	t := r.Towns[n]
	if !r.Inside(t.X, t.Y) {
		return nil, false
	}
	lon, lat := r.LonLat(t.X, t.Y)
	rnd := rand.New(rand.NewPCG(uint64(rng.Derive(r.seed, "town-plan")), uint64(placeID(lon, lat))))
	s := r.settingOf(t)
	wealth := t.Wealth
	if wealth <= 0 {
		wealth = 100
	}
	people := math.Max(t.Population, 300)

	// ---- size -----------------------------------------------------------------
	// About 200 people live on a hectare inside the walls.
	R := math.Sqrt(people / 200 * 1e4 / math.Pi)
	whole := R <= 1400
	R = math.Max(90, math.Min(1400, R))
	half := R * 1.75
	pl := &Plan{Name: t.Name, Country: t.Country, Capital: t.Capital, Port: t.Port, Population: t.Population, Wealth: math.Round(t.Wealth),
		SizeM: math.Round(2 * half), Wall: [][]Point{}, Towers: []Point{}, Shore: []Point{}, Piers: [][2]Point{}, River: []Point{},
		Bridges: []PlanBridge{}, Streets: []PlanStreet{}, Blocks: []PlanBlock{}, Places: []PlanPlace{}, Districts: map[string]int{}}
	out := func(p vec) Point {
		return Point{math.Round((p.x+half)*10) / 10, math.Round((p.y+half)*10) / 10}
	}
	place := func(kind, name string, p vec) {
		q := out(p)
		pl.Places = append(pl.Places, PlanPlace{Kind: kind, Name: name, X: q[0], Y: q[1]})
	}
	marketR := math.Max(14, math.Min(70, R*0.1*math.Max(0.7, math.Min(1.5, wealth/100))))

	// ---- water ----------------------------------------------------------------
	sea := s.water != ""
	seaN, quay := s.toWater, 0.0
	if sea {
		pl.Water = s.water
		quay = R * (0.5 + 0.25*rnd.Float64())
	}
	// The river: a line through the town, clear of the market.
	river := s.river
	var riverAt, riverDir, riverN vec
	riverHalf := 0.0
	if river {
		riverDir = s.along
		if sea {
			// It runs out into the water the town lies on.
			if riverDir.dot(seaN) < 0 {
				riverDir = riverDir.mul(-1)
			}
			if riverDir.dot(seaN) < 0.45 {
				riverDir = riverDir.add(seaN.mul(0.8)).unit()
			}
		}
		riverN = riverDir.perp()
		// A few m of width for a stream, some 70 for a great river.
		riverHalf = math.Min(math.Max(8, math.Min(70, 4*math.Sqrt(math.Max(s.flow, 1))))/2, R*0.13)
		side := 1.0
		if rnd.Float64() < 0.5 {
			side = -1
		}
		riverAt = riverN.mul(side * (marketR + riverHalf + R*(0.1+0.22*rnd.Float64())))
		pl.RiverM = math.Round(2 * riverHalf)
	}

	// ---- the ground inside the walls ------------------------------------------
	count := 10 + int(math.Round(R/55))
	var ring []vec
	for k := 0; k < count; k++ {
		a := 2 * math.Pi * (float64(k) + 0.5*rnd.Float64()) / float64(count)
		ring = append(ring, polar(a).mul(R*(0.9+0.18*rnd.Float64())))
	}
	town := hull(ring)
	if sea {
		town = clipHalf(town, seaN, quay)
	}
	if len(town) < 3 {
		return nil, false
	}
	onQuay := func(p vec) bool { return sea && math.Abs(p.dot(seaN)-quay) < 0.5 }
	switch {
	case (people >= 6000 || t.Capital) && wealth >= 75, people >= 2500 && wealth >= 130:
		pl.Walls = WallStone
	case people >= 2000 || t.Capital:
		pl.Walls = WallPalisade
	}
	if pl.Walls != "" {
		// The wall stands open along the quay.
		var run []Point
		flush := func() {
			if len(run) >= 2 {
				pl.Wall = append(pl.Wall, run)
			}
			run = nil
		}
		start := 0
		for i := range town {
			if onQuay(town[i]) && onQuay(town[(i+1)%len(town)]) {
				start = (i + 1) % len(town)
				break
			}
		}
		for k := 0; k < len(town); k++ {
			a, b := town[(start+k)%len(town)], town[(start+k+1)%len(town)]
			if onQuay(a) && onQuay(b) {
				flush()
				continue
			}
			if len(run) == 0 {
				run = append(run, out(a))
			}
			run = append(run, out(b))
		}
		flush()
		if pl.Walls == WallStone {
			for _, p := range town {
				pl.Towers = append(pl.Towers, out(p))
			}
		}
	}

	// ---- main streets, gates and bridges --------------------------------------
	dirs := append([]vec(nil), s.roads...)
	if len(dirs) == 0 {
		a := 2 * math.Pi * rnd.Float64()
		for k := 0; k < 2+min(2, int(people/8000)); k++ {
			dirs = append(dirs, polar(a+2*math.Pi*float64(k)/float64(2+min(2, int(people/8000)))+0.5*(rnd.Float64()-0.5)))
		}
	}
	var mains []vec
	for _, d := range dirs {
		if sea && d.dot(seaN) > 0.55 {
			continue // no road leads into the water
		}
		apartEnough := true
		for _, m := range mains {
			apartEnough = apartEnough && d.dot(m) < math.Cos(35*math.Pi/180)
		}
		if apartEnough && len(mains) < 5 {
			mains = append(mains, d)
		}
	}
	if len(mains) == 0 {
		d := polar(2 * math.Pi * rnd.Float64())
		if sea {
			d = seaN.mul(-1)
		}
		mains = append(mains, d)
	}
	type street struct {
		dir vec
		len float64
	}
	var streets []street
	used := map[string]int{}
	crossed := false
	bridge := func(d vec, length float64) {
		// Where the street meets the river.
		den := d.dot(riverN)
		if !river || math.Abs(den) < 0.2 {
			return
		}
		if u := riverAt.dot(riverN) / den; u > 0 && u < length {
			span := (riverHalf + 4) / math.Abs(den)
			pl.Bridges = append(pl.Bridges, PlanBridge{A: out(d.mul(u - span)), B: out(d.mul(u + span))})
			name := "Bridge"
			if len(pl.Bridges) == 1 {
				name = t.Name + " Bridge"
			}
			place("bridge", name, d.mul(u))
			crossed = true
		}
	}
	for _, d := range mains {
		l := reach(town, d)
		if math.IsInf(l, 1) {
			continue
		}
		streets = append(streets, street{d, l})
		pl.Streets = append(pl.Streets, PlanStreet{Points: []Point{out(d.mul(marketR * 0.8)), out(d.mul(l))}},
			PlanStreet{Points: []Point{out(d.mul(l)), out(d.mul(half * 1.6))}, Outside: true})
		name := compass(d) + " Gate"
		if used[name]++; used[name] > 1 {
			name = "New " + name
		}
		if pl.Walls != "" {
			place("gate", name, d.mul(l))
		}
		bridge(d, l)
	}
	if sea {
		// A street from the market down to the quay.
		streets = append(streets, street{seaN, quay})
		pl.Streets = append(pl.Streets, PlanStreet{Points: []Point{out(seaN.mul(marketR * 0.8)), out(seaN.mul(quay))}})
		bridge(seaN, quay)
	}
	if river && !crossed {
		// A river through a town is bridged somewhere: straight from the market.
		d := riverAt.unit()
		l := math.Min(reach(town, d), riverAt.len()+riverHalf+R*0.3)
		streets = append(streets, street{d, l})
		pl.Streets = append(pl.Streets, PlanStreet{Points: []Point{out(d.mul(marketR * 0.8)), out(d.mul(l))}})
		bridge(d, l)
	}

	// ---- blocks ---------------------------------------------------------------
	area, _ := shoelace(town)
	area = math.Abs(area)
	want := max(10, min(170, int(math.Round(people/230))))
	gap := 0.72 * math.Sqrt(area/float64(want))
	lo, hi := vec{math.Inf(1), math.Inf(1)}, vec{math.Inf(-1), math.Inf(-1)}
	for _, p := range town {
		lo, hi = vec{math.Min(lo.x, p.x), math.Min(lo.y, p.y)}, vec{math.Max(hi.x, p.x), math.Max(hi.y, p.y)}
	}
	var sites []vec
	for try := 0; try < 40*want && len(sites) < want; try++ {
		p := vec{lo.x + (hi.x-lo.x)*rnd.Float64(), lo.y + (hi.y-lo.y)*rnd.Float64()}
		if !inside(town, p) || p.len() < marketR*1.35 || (river && math.Abs(p.sub(riverAt).dot(riverN)) < riverHalf+8) {
			continue
		}
		ok := true
		for _, q := range sites {
			if p.sub(q).len() < gap {
				ok = false
				break
			}
		}
		if ok {
			sites = append(sites, p)
		}
	}
	lane := math.Max(1.5, math.Min(3, R/200))
	mainHalf := lane + 2.5
	type block struct {
		poly []vec
		at   vec
	}
	var blocks []block
	for i, p := range sites {
		cell := town
		for j, q := range sites {
			if i == j {
				continue
			}
			d := q.sub(p)
			if cell = clipHalf(cell, d, (q.dot(q)-p.dot(p))/2); len(cell) < 3 {
				break
			}
		}
		if len(cell) < 3 {
			continue
		}
		// The market square, the river and the main streets are kept clear.
		cell = clipHalf(cell, p.unit().mul(-1), -marketR)
		if river && len(cell) >= 3 {
			side := 1.0
			if p.sub(riverAt).dot(riverN) < 0 {
				side = -1
			}
			cell = clipHalf(cell, riverN.mul(-side), -side*riverAt.dot(riverN)-riverHalf-5)
		}
		for _, st := range streets {
			if len(cell) < 3 {
				break
			}
			if u := p.dot(st.dir); u < 0 || u > st.len {
				continue
			}
			n := st.dir.perp()
			side := 1.0
			if p.dot(n) < 0 {
				side = -1
			}
			cell = clipHalf(cell, n.mul(-side), -mainHalf)
		}
		if len(cell) < 3 {
			continue
		}
		if cell = inset(cell, lane); len(cell) < 3 {
			continue
		}
		if a, c := shoelace(cell); math.Abs(a) >= 80 {
			blocks = append(blocks, block{cell, c})
		}
	}
	if len(blocks) == 0 {
		return nil, false
	}

	// ---- districts ------------------------------------------------------------
	district := make([]string, len(blocks))
	nearest := func(p vec, free bool) int {
		best, d0 := -1, math.Inf(1)
		for i, b := range blocks {
			if d := b.at.sub(p).len(); d < d0 && (!free || district[i] == "") {
				best, d0 = i, d
			}
		}
		return best
	}
	// The castle stands on the higher ground, away from the water.
	keepDir := s.uphill
	if keepDir.len() == 0 {
		keepDir = polar(2 * math.Pi * rnd.Float64())
	}
	if sea && keepDir.dot(seaN) > 0 {
		keepDir = keepDir.sub(seaN.mul(1.5 * keepDir.dot(seaN))).unit()
	}
	castle := t.Capital || people >= 8000
	if castle {
		i := nearest(keepDir.mul(reach(town, keepDir)*0.78), true)
		district[i] = DistrictCastle
		name := t.Name + " Castle"
		if t.Capital {
			name = "The Palace"
			if wealth < 90 {
				name = "The Citadel"
			}
		}
		place("keep", name, blocks[i].at)
	}
	temples := 1 + min(2, int(people/30000))
	for k := 0; k < temples; k++ {
		a := math.Atan2(keepDir.y, keepDir.x) + 2*math.Pi*(float64(k)+1)/float64(temples+1) + 0.4*(rnd.Float64()-0.5)
		if i := nearest(polar(a).mul(R*(0.3+0.15*float64(k))), true); i >= 0 {
			district[i] = DistrictTemple
			name := "Temple"
			if k == 0 && people >= 15000 {
				name = "Great Temple"
			}
			place("temple", name, blocks[i].at)
		}
	}
	for i, b := range blocks {
		if district[i] != "" {
			continue
		}
		rr := b.at.len() / R
		switch {
		case sea && quay-b.at.dot(seaN) < 0.24*R:
			district[i] = DistrictHarbour
		case river && math.Abs(b.at.sub(riverAt).dot(riverN)) < riverHalf+0.14*R && b.at.dot(riverDir) > 0.1*R:
			// The mills, tanners and dyers work downstream of the market.
			district[i] = DistrictCraft
		case rr < 0.36:
			district[i] = DistrictMerchant
		case castle && wealth >= 110 && rr < 0.75 && b.at.unit().dot(keepDir) > 0.6:
			district[i] = DistrictNoble
		case rr > 0.7 && wealth < 95:
			district[i] = DistrictPoor
		default:
			district[i] = DistrictHomes
		}
	}
	// ---- the old town and the quarter of another people --------------------------
	// The town began with fewer people on fewer streets: the blocks that far
	// from the market are its old town.
	old := make([]bool, len(blocks))
	if t.province >= 0 && (t.Ancient || t.FoundedYearsAgo > 0) {
		pl.FoundedYearsAgo, pl.Ancient = t.FoundedYearsAgo, t.Ancient
		share := 1.0
		if t.firstPeople > 0 && t.firstPeople < people {
			share = t.firstPeople / people
		}
		oldR := R * clamp(math.Sqrt(share), 0.32, 1.5)
		count := 0
		for i, b := range blocks {
			if old[i] = b.at.len() <= oldR; old[i] {
				count++
			}
		}
		if count > 0 && count < len(blocks) {
			pl.OldM, pl.OldBlocks = math.Round(oldR), count
		} else {
			clear(old)
		}
	}
	if qc, share := r.quarterOf(t); qc > 0 && len(blocks) >= 8 {
		// Its own stream of numbers, so a town without one is laid out as before.
		qr := rand.New(rand.NewPCG(uint64(rng.Derive(r.seed, "town-quarter")), uint64(placeID(lon, lat))))
		dir := polar(2 * math.Pi * qr.Float64())
		for try := 0; try < 12 && ((castle && dir.dot(keepDir) > 0.3) || (sea && dir.dot(seaN) > 0.4)); try++ {
			dir = polar(2 * math.Pi * qr.Float64())
		}
		centre := dir.mul(math.Min(reach(town, dir), R) * 0.72)
		order := make([]int, 0, len(blocks))
		for i := range blocks {
			if d := district[i]; d == DistrictHomes || d == DistrictPoor || d == DistrictCraft {
				order = append(order, i)
			}
		}
		sort.SliceStable(order, func(a, b int) bool {
			return blocks[order[a]].at.sub(centre).len() < blocks[order[b]].at.sub(centre).len()
		})
		want := min(len(order), max(2, int(math.Round(share*float64(len(blocks))))))
		if want >= 2 {
			var mid vec
			for _, i := range order[:want] {
				district[i] = DistrictQuarter
				mid = mid.add(blocks[i].at)
			}
			pl.Quarter = r.countries.Cultures[qc-1].Name
			place("quarter", pl.Quarter+" Quarter", mid.mul(1/float64(want)))
		}
	}
	for i, b := range blocks {
		pts := make([]Point, len(b.poly))
		for k, p := range b.poly {
			pts[k] = out(p)
		}
		pl.Blocks = append(pl.Blocks, PlanBlock{District: district[i], Points: pts, Old: old[i]})
		pl.Districts[district[i]]++
	}
	// Houses along the roads outside the gates of a town that has outgrown its walls.
	if people >= 4000 {
		for _, st := range streets[:min(len(mains), len(streets))] {
			if st.len > half {
				continue
			}
			n := st.dir.perp()
			u := st.len + 14
			for k := 0; k < 3+int(math.Min(6, people/9000)) && u < half*1.2; k++ {
				w, d := 12+10*rnd.Float64(), 10+8*rnd.Float64()
				side := 1.0
				if k%2 == 1 {
					side = -1
				}
				a := st.dir.mul(u).add(n.mul(side * (mainHalf + 3)))
				if !(sea && a.dot(seaN) > quay-10) && !(river && math.Abs(a.sub(riverAt).dot(riverN)) < riverHalf+d+8) {
					q := []vec{a, a.add(st.dir.mul(w)), a.add(st.dir.mul(w)).add(n.mul(side * d)), a.add(n.mul(side * d))}
					pts := make([]Point, 4)
					for j, p := range q {
						pts[j] = out(p)
					}
					pl.Blocks = append(pl.Blocks, PlanBlock{District: DistrictSuburb, Points: pts})
					pl.Districts[DistrictSuburb]++
				}
				if side < 0 {
					u += w + 6 + 10*rnd.Float64()
				}
			}
		}
	}

	// ---- the market, the shore, the river -------------------------------------
	pl.Market, pl.MarketM = out(vec{}), math.Round(marketR)
	name := "Market Square"
	if people < 2500 {
		name = "Market"
	} else if wealth >= 125 {
		name = "Great Market"
	}
	place("market", name, vec{})
	far := half * 2.2
	if sea {
		along := seaN.perp()
		// The quay is straight as far as the town reaches; beyond it the shore wanders.
		reachL, reachR := 0.0, 0.0
		for _, p := range town {
			if onQuay(p) {
				reachL, reachR = math.Min(reachL, p.dot(along)), math.Max(reachR, p.dot(along))
			}
		}
		ph1, ph2 := 2*math.Pi*rnd.Float64(), 2*math.Pi*rnd.Float64()
		for v := -far; v <= far; v += far / 40 {
			over := math.Max(reachL-v, v-reachR)
			wob := 0.0
			if over > 0 {
				ease := smoothstep(0, R*0.5, over)
				wob = ease * R * (0.13*math.Sin(v/(R*0.55)+ph1) + 0.07*math.Sin(v/(R*0.21)+ph2) - 0.1)
			}
			pl.Shore = append(pl.Shore, out(along.mul(v).add(seaN.mul(quay+wob))))
		}
		pl.Shore = append(pl.Shore, out(along.mul(far).add(seaN.mul(far))), out(along.mul(-far).add(seaN.mul(far))))
		piers := 2 + int(math.Min(6, people/7000))
		if !t.Port {
			piers = 1
		}
		for k := 0; k < piers; k++ {
			v := reachL + (reachR-reachL)*(float64(k)+0.5)/float64(piers)
			if river && math.Abs(along.mul(v).add(seaN.mul(quay)).sub(riverAt).dot(riverN)) < riverHalf+12 {
				continue
			}
			l := math.Min(R*0.3, 25+35*rnd.Float64()+wealth/8)
			pl.Piers = append(pl.Piers, [2]Point{out(along.mul(v).add(seaN.mul(quay))), out(along.mul(v).add(seaN.mul(quay + l)))})
		}
		what := "Harbour"
		if !t.Port {
			what = "Landing"
		}
		place("harbour", what, seaN.mul(quay))
	}
	if river {
		ph := 2 * math.Pi * rnd.Float64()
		for u := -far; u <= far; u += far / 40 {
			p := riverAt.add(riverDir.mul(u))
			// Straight between its banks in town, winding outside it.
			bend := smoothstep(R*0.9, R*1.6, math.Abs(u)) * R * 0.16 * math.Sin(u/(R*0.6)+ph)
			p = p.add(riverN.mul(bend))
			pl.River = append(pl.River, out(p))
			if sea && p.dot(seaN) > quay+riverHalf {
				break
			}
		}
	}

	// ---- in words -------------------------------------------------------------
	kind := "town"
	switch {
	case people < 1500:
		kind = "small town"
	case people >= 40000:
		kind = "great city"
	case people >= 12000:
		kind = "city"
	}
	var first []string
	switch pl.Walls {
	case WallStone:
		first = append(first, "walled")
	case WallPalisade:
		first = append(first, "palisaded")
	default:
		first = append(first, "open")
	}
	where := ""
	switch {
	case sea && river:
		where = fmt.Sprintf(" where a river runs into the %s", s.water)
	case sea:
		where = fmt.Sprintf(" on the %s", s.water)
		if s.water == "lake" {
			where = " on a lake"
		}
	case river:
		where = " on a river"
	}
	head := kind
	if t.Port {
		head = "port " + kind
		if kind == "great city" {
			head = "great port city"
		}
	}
	if t.Capital {
		head += " and capital"
	}
	inWalls := len(blocks)
	parts := []string{fmt.Sprintf("%d blocks around %s", inWalls, strings.ToLower(indefinite(name)))}
	if gates := len(mains); pl.Walls != "" {
		parts = append(parts, plural(gates, "gate"))
	}
	if len(pl.Bridges) > 0 {
		parts = append(parts, plural(len(pl.Bridges), "bridge"))
	}
	if len(pl.Piers) > 0 {
		parts = append(parts, plural(len(pl.Piers), "pier"))
	}
	if castle {
		parts = append(parts, "a castle on the higher ground")
	}
	pl.Note = fmt.Sprintf("%s is %s %s %s%s: %s.", t.Name, indefiniteArticle(first[0]), first[0], head, where, joinAnd(parts))
	switch {
	case wealth >= 125:
		pl.Note += " It is a rich place: stone houses, a wide market and a quarter of great families."
	case wealth < 80:
		pl.Note += " It is a poor place, and its outer streets are crowded and mean."
	}
	if !whole {
		pl.Note += " The plan shows the old town; the city has long since spread far beyond it."
	}
	switch {
	case pl.Ancient && pl.OldM > 0:
		pl.Note += fmt.Sprintf(" The streets around the market are its oldest: they stood when the chronicle begins, %s years ago.", thousands(float64(pl.FoundedYearsAgo)))
	case pl.Ancient:
		pl.Note += fmt.Sprintf(" It stood when the chronicle begins, %s years ago.", thousands(float64(pl.FoundedYearsAgo)))
	case pl.FoundedYearsAgo > 0 && pl.OldM > 0:
		pl.Note += fmt.Sprintf(" It was founded about %s years ago, and the streets around the market are the ones it began with.", thousands(float64(pl.FoundedYearsAgo)))
	case pl.FoundedYearsAgo > 0:
		pl.Note += fmt.Sprintf(" It was founded about %s years ago.", thousands(float64(pl.FoundedYearsAgo)))
	}
	if t.PeakPeople > 1.25*t.Population && t.PeakYearsAgo > 0 {
		pl.Note += fmt.Sprintf(" It has seen better days: some %s people lived here %s years ago.", thousands(t.PeakPeople), thousands(float64(t.PeakYearsAgo)))
	}
	if pl.Quarter != "" {
		pl.Note += fmt.Sprintf(" The %s keep a quarter of their own, with their own speech in its streets.", pl.Quarter)
	}
	return pl, true
}

func plural(n int, word string) string {
	if n == 1 {
		return "one " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func indefiniteArticle(word string) string {
	if strings.ContainsRune("aeiou", rune(strings.ToLower(word)[0])) {
		return "an"
	}
	return "a"
}

func indefinite(name string) string { return indefiniteArticle(name) + " " + name }

func joinAnd(parts []string) string {
	if len(parts) <= 1 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// quarterOf is the people who keep a quarter of their own in a town: one
// whose land begins within a short ride of it, or, in a capital, a port or
// a town of some size, the largest other people of its country. It answers
// with their culture, 0 for none, and the share of the town's blocks that
// are theirs.
func (r *Region) quarterOf(t Town) (int, float64) {
	c, ch := r.countries, r.chronicle
	if c == nil || ch == nil || t.culture < 1 || t.culture > len(c.Cultures) {
		return 0, 0
	}
	if r.Culture != nil {
		wd := r.Size
		rad := max(3, min(30, int(math.Round(40/r.KmPerPixel))))
		step := max(1, rad/10)
		count := map[int]int{}
		all := 0
		for dy := -rad; dy <= rad; dy += step {
			for dx := -rad; dx <= rad; dx += step {
				x, y := int(t.X)+dx, int(t.Y)+dy
				if x < 0 || y < 0 || x >= wd || y >= wd || dx*dx+dy*dy > rad*rad {
					continue
				}
				if u := int(r.Culture[y*wd+x]); u >= 1 && u <= len(c.Cultures) {
					all++
					if u != t.culture {
						count[u]++
					}
				}
			}
		}
		best, most := 0, 0
		for u, n := range count {
			if n > most || (n == most && u < best) {
				best, most = u, n
			}
		}
		if all > 0 && float64(most) >= 0.12*float64(all) {
			return best, clamp(0.6*float64(most)/float64(all), 0.08, 0.3)
		}
	}
	if (t.Capital || t.Port || t.Population >= 5000) && t.country >= 1 && t.country <= len(ch.Tongues.Countries) {
		for _, l := range ch.Tongues.Countries[t.country-1].Languages {
			if l.Culture != t.culture && l.Culture >= 1 && l.Culture <= len(c.Cultures) && l.Pct >= 4 {
				return l.Culture, clamp(l.Pct/100, 0.06, 0.25)
			}
		}
	}
	return 0, 0
}
