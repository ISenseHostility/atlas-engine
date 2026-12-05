package countries

import (
	"fmt"
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pq"
	"planet/internal/vector"
	"planet/internal/world"
)

// Ways of travelling a leg of a route.
const (
	ModeRoad = "road"
	ModeSea  = "sea"
)

// A Route is the way from one town to another over the roads and the sea lanes.
type Route struct {
	// Found is false when nothing links the two towns: one of them has no
	// road and no port, or nothing crosses the water between them.
	Found bool `json:"found"`
	// Km is the whole length, RoadKm + SeaKm; all three are 0 when there is
	// no way.
	Km     float64 `json:"km"`
	RoadKm float64 `json:"roadKm"`
	SeaKm  float64 `json:"seaKm"`
	// Points is the whole way, lon° and lat° per vertex.
	Points [][2]float64 `json:"points"`
	// Legs are the stretches by road and by sea, in order; two legs in a row
	// never go the same way.
	Legs []Leg `json:"legs"`
	// Via lists the towns passed on the way, in order, as sites.
	Via []int `json:"via"`
}

// A Leg is one stretch of a route travelled one way: ModeRoad or ModeSea.
type Leg struct {
	Mode   string       `json:"mode"`
	Km     float64      `json:"km"`
	Points [][2]float64 `json:"points"`
}

// Sites is the number of towns a route may start or end at. A site is a
// town's place in the list of capitals (in table order) followed by the
// cities (in their own order).
func Sites(out *world.Countries) int { return len(out.Table) + len(out.Cities) }

// siteCells lists the cell of every site, in site order.
func siteCells(out *world.Countries) []int32 {
	cells := make([]int32, 0, Sites(out))
	for _, c := range out.Table {
		cells = append(cells, c.Capital)
	}
	for _, c := range out.Cities {
		cells = append(cells, c.Cell)
	}
	return cells
}

// siteCell is the surface cell a site stands on, or -1 for no such site.
func siteCell(out *world.Countries, site int) int32 {
	n := len(out.Table)
	switch {
	case site >= 0 && site < n:
		return out.Table[site].Capital
	case site >= n && site < n+len(out.Cities):
		return out.Cities[site-n].Cell
	}
	return -1
}

// FindRoute finds the shortest way between two towns, given as sites, over
// the roads and the sea lanes. A lane begins and ends at a harbour, and a
// spur of road links each harbour to its town.
func FindRoute(out *world.Countries, from, to int) (Route, error) {
	return FindRouteAvoiding(out, from, to, nil)
}

// SiteCountry is the country a site lies in, 0 for none or for no such site.
func SiteCountry(out *world.Countries, site int) int {
	n := len(out.Table)
	switch {
	case site >= 0 && site < n:
		return out.Table[site].ID
	case site >= n && site < n+len(out.Cities):
		return out.Cities[site-n].Country
	}
	return 0
}

// FindRouteAvoiding is FindRoute for a traveller who keeps out of some
// countries: no step of the way is on the land of a country in avoid, by
// id. The countries the two towns lie in are never avoided. With nothing to
// avoid it is FindRoute.
func FindRouteAvoiding(out *world.Countries, from, to int, avoid []int) (Route, error) {
	a, b := siteCell(out, from), siteCell(out, to)
	var shut map[uint8]bool
	for _, id := range avoid {
		if id < 1 || id >= int(world.CountryUnclaimed) || id == SiteCountry(out, from) || id == SiteCountry(out, to) {
			continue
		}
		if shut == nil {
			shut = map[uint8]bool{}
		}
		shut[uint8(id)] = true
	}
	closed := func(c int32) bool {
		return shut != nil && int(c) < len(out.Country) && shut[out.Country[c]]
	}
	if a < 0 || b < 0 {
		return Route{}, fmt.Errorf("there are %d towns; %d and %d are not both among them", Sites(out), from, to)
	}
	g := grid.Get(out.Level)
	route := Route{Points: [][2]float64{}, Legs: []Leg{}, Via: []int{}}
	if a == b {
		route.Found = true
		return route, nil
	}

	type edge struct {
		to  int32
		km  float64
		sea bool
	}
	net := map[int32][]edge{}
	add := func(paths [][]int32, sea bool) {
		for _, path := range paths {
			for k := 1; k < len(path); k++ {
				p, q := path[k-1], path[k]
				km := geo.Dist(g.Pos[p], g.Pos[q]) * out.RadiusKm
				net[p] = append(net[p], edge{q, km, sea})
				net[q] = append(net[q], edge{p, km, sea})
			}
		}
	}
	add(out.RoadPaths, false)
	add(out.LanePaths, true)
	if len(net[a]) == 0 || len(net[b]) == 0 {
		return route, nil
	}

	type step struct {
		from int32
		km   float64
		sea  bool
	}
	dist := map[int32]float64{a: 0}
	prev := map[int32]step{}
	heap := pq.New(1024)
	heap.Push(pq.Item{Key: 0, Idx: a})
	reached := false
	for heap.Len() > 0 {
		it := heap.Pop()
		if it.Key != dist[it.Idx] {
			continue
		}
		if it.Idx == b {
			reached = true
			break
		}
		for _, e := range net[it.Idx] {
			if closed(e.to) {
				continue
			}
			d := it.Key + e.km
			if old, seen := dist[e.to]; !seen || d < old {
				dist[e.to], prev[e.to] = d, step{it.Idx, e.km, e.sea}
				heap.Push(pq.Item{Key: d, Idx: e.to})
			}
		}
	}
	if !reached {
		return route, nil
	}

	// The cells from a to b, and how each step into one was taken.
	var cells []int32
	var steps []step
	for c := b; c != a; c = prev[c].from {
		cells = append(cells, c)
		steps = append(steps, prev[c])
	}
	cells = append(cells, a)
	for i, j := 0, len(cells)-1; i < j; i, j = i+1, j-1 {
		cells[i], cells[j] = cells[j], cells[i]
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}
	// steps[k] leads from cells[k] to cells[k+1].

	line := func(cells []int32) [][2]float64 {
		pts := make([]geo.Vec3, len(cells))
		for k, c := range cells {
			pts[k] = g.Pos[c]
		}
		return vector.LonLat(vector.Simplify(vector.Smooth(pts), 0.08*g.Spacing))
	}
	roadKm, seaKm := 0.0, 0.0
	for start := 0; start < len(steps); {
		end, km := start, 0.0
		for ; end < len(steps) && steps[end].sea == steps[start].sea; end++ {
			km += steps[end].km
		}
		mode := ModeRoad
		if steps[start].sea {
			mode, seaKm = ModeSea, seaKm+km
		} else {
			roadKm += km
		}
		route.Legs = append(route.Legs, Leg{Mode: mode, Km: math.Round(km), Points: line(cells[start : end+1])})
		start = end
	}

	town := map[int32]int{}
	for site := Sites(out) - 1; site >= 0; site-- {
		town[siteCell(out, site)] = site
	}
	for k, c := range cells {
		if site, ok := town[c]; ok && k > 0 && k < len(cells)-1 {
			route.Via = append(route.Via, site)
		}
	}
	route.Found = true
	route.RoadKm, route.SeaKm = math.Round(roadKm), math.Round(seaKm)
	route.Km = route.RoadKm + route.SeaKm
	route.Points = line(cells)
	return route, nil
}
