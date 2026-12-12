package region

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
)

// The ground a town's plan is laid out on is read off the world's own grid
// at the town, not off the region the town is opened in: the water beside
// it, the river through it, the higher ground, the roads that leave it and
// the people who live around it. So a town has one plan, whatever the size
// and the centre of the square it is looked at in.

const (
	// The ground rises toward a side of the town when it climbs this many
	// metres a km there.
	uphillGrade = 1.5
	// Two roads leaving within this of each other are one street: the
	// cosine of the angle between them.
	sameRoad = 0.94
)

// grounds reads the ground of towns off a world.
type grounds struct {
	w          World
	gc, ge, gh *grid.Grid
	// The discharge of every vertex of the world's rivers, by where it lies.
	river map[[2]float32]float32
}

func newGrounds(w World) *grounds {
	g := &grounds{w: w, gc: grid.Get(w.Countries.Level), ge: grid.Get(w.Erosion.Level), gh: grid.Get(w.Hydrology.Level), river: map[[2]float32]float32{}}
	for _, rv := range w.Hydrology.Rivers {
		for _, p := range rv.Points {
			at := [2]float32{p[0], p[1]}
			if p[2] > g.river[at] {
				g.river[at] = p[2]
			}
		}
	}
	return g
}

// of is the ground of the town on a cell of the countries' grid. site is
// its number as the route finder counts the towns.
func (g *grounds) of(cell int32, site int, port bool) setting {
	var s setting
	c, er, hy := g.w.Countries, g.w.Erosion, g.w.Hydrology
	p := g.gc.Pos[cell]
	east := geo.East(p)
	north := p.Cross(east).Norm()
	// A direction on the plan: x east, y south.
	toward := func(from, to geo.Vec3) vec {
		d := to.Sub(from)
		return vec{d.Dot(east), -d.Dot(north)}
	}
	on := func(gr *grid.Grid, level int) int {
		if level == c.Level {
			return int(cell)
		}
		return int(gr.Nearest(p))
	}
	ce, ch := on(g.ge, er.Level), on(g.gh, hy.Level)

	// The water. A port lies on the sea its harbour opens on; another town
	// has a shore where a lake lies beside it, or where the sea takes up
	// half of what lies around it.
	shore := func(from int) (vec, int, int) {
		var sum vec
		sea, all := 0, 0
		for _, j := range g.ge.Neighbors(from) {
			all++
			if er.Ocean[j] == 1 {
				sea++
				sum = sum.add(toward(g.ge.Pos[from], g.ge.Pos[j]).unit())
			}
		}
		return sum, sea, all
	}
	if port {
		for _, pt := range c.Ports {
			if pt.Site != site {
				continue
			}
			harbour := g.gc.Pos[pt.Cell]
			from := int(pt.Cell)
			if er.Level != c.Level {
				from = int(g.ge.Nearest(harbour))
			}
			sum, _, _ := shore(from)
			if pt.Cell != cell {
				// The harbour lies a cell off: the water is that way.
				sum = sum.add(toward(p, harbour).unit().mul(2))
			}
			if sum.len() > 1e-6 {
				s.water, s.toWater = "sea", sum.unit()
			}
			break
		}
	}
	if s.water == "" {
		var lake vec
		for _, j := range g.gh.Neighbors(ch) {
			if hy.Lake[j] == 1 {
				lake = lake.add(toward(g.gh.Pos[ch], g.gh.Pos[j]).unit())
			}
		}
		sum, sea, all := shore(ce)
		switch {
		case lake.len() > 1e-6:
			s.water, s.toWater = "lake", lake.unit()
		case (port && sea > 0 || 2*sea >= all) && sum.len() > 1e-6:
			s.water, s.toWater = "sea", sum.unit()
		}
	}

	// The river: one of the world's runs through the town's cell.
	lon, lat := geo.LonLat(g.gh.Pos[ch])
	at := [2]float32{float32(lon * 180 / math.Pi), float32(lat * 180 / math.Pi)}
	if flow, ok := g.river[at]; ok && hy.Lake[ch] == 0 {
		if down := hy.Receiver[ch]; down >= 0 {
			if d := toward(g.gh.Pos[ch], g.gh.Pos[down]); d.len() > 1e-9 {
				s.river, s.along = true, d.unit()
				s.flow = math.Max(float64(flow), float64(hy.Discharge[ch]))
			}
		}
	}

	// The higher ground: the way the land climbs, the sea counted flat.
	level := func(j int) float64 { return math.Max(float64(er.Elevation[j]), float64(er.SeaLevel)) }
	var grade vec
	around := g.ge.Neighbors(ce)
	for _, j := range around {
		d := toward(g.ge.Pos[ce], g.ge.Pos[j])
		if km := d.len() * g.w.RadiusKm; km > 0 {
			grade = grade.add(d.unit().mul((level(int(j)) - level(ce)) / km))
		}
	}
	if len(around) > 0 {
		grade = grade.mul(2 / float64(len(around)))
	}
	if grade.len() > uphillGrade {
		s.uphill = grade.unit()
	}

	// The roads of the world that leave the town.
	for _, path := range c.RoadPaths {
		for k, q := range path {
			if q != cell {
				continue
			}
			for _, step := range []int{1, -1} {
				if k+step < 0 || k+step >= len(path) || path[k+step] == cell {
					continue
				}
				d := toward(p, g.gc.Pos[path[k+step]])
				if d.len() < 1e-9 {
					continue
				}
				d = d.unit()
				fresh := true
				for _, have := range s.roads {
					fresh = fresh && have.dot(d) < sameRoad
				}
				if fresh {
					s.roads = append(s.roads, d)
				}
			}
		}
	}
	s.hasRoads = len(s.roads) > 0
	return s
}

// strangers is the people other than a town's own with the most land
// around it, within two cells of the world's grid, and the share of that
// land they hold; 0 for none.
func (g *grounds) strangers(cell int32, own int) (int, float64) {
	c := g.w.Countries
	if c.Culture == nil || own < 1 {
		return 0, 0
	}
	seen := map[int32]bool{cell: true}
	ring := []int32{cell}
	count := map[int]int{}
	all := 0
	tally := func(i int32) {
		if u := int(c.Culture[i]); u >= 1 && u <= len(c.Cultures) {
			all++
			if u != own {
				count[u]++
			}
		}
	}
	tally(cell)
	for hop := 0; hop < 2; hop++ {
		var next []int32
		for _, i := range ring {
			for _, j := range g.gc.Neighbors(int(i)) {
				if !seen[j] {
					seen[j] = true
					next = append(next, j)
					tally(j)
				}
			}
		}
		ring = next
	}
	best, most := 0, 0
	for u, n := range count {
		if n > most || (n == most && u < best) {
			best, most = u, n
		}
	}
	if all == 0 || most == 0 {
		return 0, 0
	}
	return best, float64(most) / float64(all)
}
