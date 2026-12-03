// Package export writes a finished world as a vector map: land, coastline,
// lakes, countries, rivers, roads, sea lanes, towns and their ports, sights,
// deposits of ore, coal and salt, and names, as GeoJSON for map software or as
// SVG for a drawing program.
package export

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/vector"
	"planet/internal/world"
)

// Map is what a vector map is drawn from.
type Map struct {
	Seed      string
	Level     int
	Ocean     []uint8 // 1 = sea
	Lake      []uint8 // 1 = lake
	Rivers    []world.River
	Countries *world.Countries
}

// shapes holds the outlines of a map, as lines on the sphere.
type shapes struct {
	g       *grid.Grid
	land    [][]geo.Vec3           // rings around everything that is not sea
	lakes   [][]geo.Vec3           // rings around lakes
	country map[int32][][]geo.Vec3 // rings around each country, by id
	borders [][]geo.Vec3           // lines between countries, and between a country and unclaimed land
	// Whether the south pole lies on land, in a lake, and in which country (0
	// for none): a filled outline that runs right round the planet needs to
	// know which side of it is inside.
	southLand, southLake bool
	southCountry         int32
}

// tidy smooths the grid's zigzag out of every line and drops the points that
// then no longer matter.
func tidy(g *grid.Grid, lines [][]geo.Vec3) [][]geo.Vec3 {
	out := make([][]geo.Vec3, len(lines))
	for i, l := range lines {
		out[i] = vector.Simplify(vector.Smooth(l), 0.1*g.Spacing)
	}
	return out
}

func outline(m *Map) *shapes {
	g := grid.Get(m.Level)
	n := g.N
	land := make([]int32, n)
	lake := make([]int32, n)
	owner := make([]int32, n)  // country id, 0 elsewhere
	border := make([]int32, n) // country id, one more id for unclaimed land, 0 on water
	ids := m.Countries.Country
	unclaimed := int32(len(m.Countries.Table) + 1)
	for i := 0; i < n; i++ {
		if m.Ocean[i] == 0 {
			land[i] = 1
		}
		if m.Ocean[i] == 0 && m.Lake[i] != 0 {
			lake[i] = 1
		}
		switch id := ids[i]; id {
		case world.CountryWater:
		case world.CountryUnclaimed:
			border[i] = unclaimed
		default:
			owner[i], border[i] = int32(id), int32(id)
		}
	}
	s := &shapes{g: g, country: map[int32][][]geo.Vec3{}}
	s.land = tidy(g, vector.Outlines(g, land)[1])
	s.lakes = tidy(g, vector.Outlines(g, lake)[1])
	for id, rings := range vector.Outlines(g, owner) {
		s.country[id] = tidy(g, rings)
	}
	s.borders = tidy(g, vector.Borders(g, border))
	south := g.Nearest(geo.Vec3{Z: -1})
	s.southLand, s.southLake, s.southCountry = land[south] == 1, lake[south] == 1, owner[south]
	return s
}

// round4 keeps four decimals of a degree, about 11 m.
func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// degrees turns a line on the sphere into parts in lon/lat degrees, cut at
// the antimeridian.
func degrees(line []geo.Vec3) [][][2]float64 {
	return vector.SplitAntimeridian(vector.LonLat(line))
}

// riverLine and roadLine give a stored polyline as parts in lon/lat degrees;
// roadLine serves the sea lanes too.
func riverLine(r world.River) [][][2]float64 {
	line := make([][2]float64, len(r.Points))
	for i, p := range r.Points {
		line[i] = [2]float64{float64(p[0]), float64(p[1])}
	}
	return vector.SplitAntimeridian(line)
}

func roadLine(r world.Road) [][][2]float64 {
	line := make([][2]float64, len(r.Points))
	for i, p := range r.Points {
		line[i] = [2]float64{float64(p[0]), float64(p[1])}
	}
	return vector.SplitAntimeridian(line)
}

// townName is the name of the town at a site: the capitals in table order,
// then the cities.
func townName(co *world.Countries, site int) string {
	n := len(co.Table)
	switch {
	case site >= 0 && site < n:
		return co.Table[site].CapitalName
	case site >= n && site < n+len(co.Cities):
		return co.Cities[site-n].Name
	}
	return ""
}

// countryName is the name of a country by id, or "" for none.
func countryName(co *world.Countries, id int) string {
	if id >= 1 && id <= len(co.Table) {
		return co.Table[id-1].Name
	}
	return ""
}
