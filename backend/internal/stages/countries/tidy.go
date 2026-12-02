package countries

import (
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

const (
	// A patch cut off from the rest of its kind is a speck, and joins the land
	// around it, when it has fewer cells than this or is smaller than this
	// share of an even share of the land.
	speckCells = 4
	speckShare = 0.005
	// A country smaller than this many cells, or than this share of an even
	// share of the land, is dissolved.
	minCountryCells = 4.0
	minCountryShare = 0.02
)

func cellKm2(g *grid.Grid, i int) float64 {
	return float64(g.Area[i]) * geo.EarthRadiusKm * geo.EarthRadiusKm
}

// minCountryKm2 is the smallest area a country may have.
func minCountryKm2(g *grid.Grid, spacingKm float64) float64 {
	meanCell := 4 * math.Pi * geo.EarthRadiusKm * geo.EarthRadiusKm / float64(g.N)
	return math.Max(minCountryCells*meanCell, minCountryShare*spacingKm*spacingKm)
}

// build is buildWith under a fixed seed, for tests that do not look at names.
func build(l *land, s settings, level int) *world.Countries {
	return buildWith(l, s, level, rand.New(rand.NewPCG(1, 1)))
}

// buildWith runs the whole stage on prepared inputs. The map itself follows
// from the world alone; r only chooses the names.
func buildWith(l *land, s settings, level int, r *rand.Rand) *world.Countries {
	s.count = min(s.count, world.MaxCountries)
	caps, spacingKm := pickCapitals(l, s)
	cities := pickCities(l, s, caps)
	hearths := growCultures(l, s)
	out, speech := assemble(l, s, caps, cities, hearths, spacingKm, level, r)
	furnish(l, s, out, speech)
	return out
}

// furnish fills the finished political map with what follows from it: people,
// roads, and the names of the geography. Those names are drawn after every
// country and city has its own, so adding to this never changes the earlier ones.
func furnish(l *land, s settings, out *world.Countries, speech *tongues) {
	populate(l, s, out)
	var roads [][]int32
	out.Roads, roads, out.Stats.RoadKm = buildRoads(l, s, out)
	gy := findFeatures(l)
	nameFeatures(l, speech, gy)
	out.Features = gy.features()
	out.Stats.Places = len(out.Features)
	out.Sights = findSights(l, speech, gy, roads)
	out.Stats.Sights = len(out.Sights)
}

// assemble grows the given capitals into countries, with the given cities on
// the map. A country that ends up under the minimum size loses its capital
// and the rest grow again without it, so the result is exactly what growth
// gives for the capitals that last. It also returns who speaks what, for the
// names that come later.
//
// hearths are the cultures' starting cells from growCultures, or nil when
// l.culture was never grown: the world then has one language and borders
// take no account of culture.
func assemble(l *land, s settings, caps []capital, cities []int32, hearths []int32, spacingKm float64, level int, r *rand.Rand) (*world.Countries, *tongues) {
	g := l.g
	if l.basin == nil {
		l.findBasins()
	}
	ids := make([]uint8, g.N)
	for i := range ids {
		if !l.water[i] {
			ids[i] = world.CountryUnclaimed
		}
	}
	smallest := minCountryKm2(g, spacingKm)
	for len(caps) > 0 {
		grown := claim(l, s, caps, growCities(l, s, caps, cities, spacingKm))
		mergeSpecks(l, caps, grown, speckShare*spacingKm*spacingKm)
		settle(l, s, caps, grown)
		area := make([]float64, len(caps)+1)
		for i, id := range grown {
			if id != world.CountryWater && id != world.CountryUnclaimed {
				area[id] += cellKm2(g, i)
			}
		}
		// Every round either keeps all capitals and ends, or drops at least one.
		kept := caps[:0:0]
		for k, c := range caps {
			if area[k+1] >= smallest {
				kept = append(kept, c)
			}
		}
		if len(kept) == len(caps) {
			ids = grown
			break
		}
		caps = kept
	}
	out := &world.Countries{Level: level, Country: ids}
	describe(l, caps, out)
	deg := 180 / math.Pi
	out.Cities = make([]world.City, len(cities))
	for k, c := range cities {
		lon, lat := geo.LonLat(g.Pos[c])
		city := world.City{Cell: c, Lon: lon * deg, Lat: lat * deg}
		if id := ids[c]; id != world.CountryWater && id != world.CountryUnclaimed {
			city.Country = int(id)
		}
		out.Cities[k] = city
	}
	out.Stats.Cities = len(cities)
	placeLabels(l, out)
	describeCultures(l, hearths, out)
	return out, nameWorld(r, l, out)
}

// placeLabels finds where each country's name should stand: the cell deepest
// inside it, counted in cells from the nearest border or coast. On a tie the
// lower cell index wins.
func placeLabels(l *land, out *world.Countries) {
	g := l.g
	ids := out.Country
	depth := make([]int32, g.N)
	var ring, next []int32
	for i := 0; i < g.N; i++ {
		depth[i] = -1
		if ids[i] == world.CountryWater || ids[i] == world.CountryUnclaimed {
			continue
		}
		for _, j := range g.Neighbors(i) {
			if ids[j] != ids[i] {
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
				if depth[j] < 0 && ids[j] == ids[i] {
					depth[j] = d
					next = append(next, j)
				}
			}
		}
		ring, next = next, ring
	}
	best := make([]int32, len(out.Table)+1)
	for i := range best {
		best[i] = -1
	}
	for i := 0; i < g.N; i++ {
		id := ids[i]
		if id == world.CountryWater || id == world.CountryUnclaimed {
			continue
		}
		// A country with no border at all (it fills its island) has depth -1 everywhere.
		if best[id] < 0 || depth[i] > depth[best[id]] {
			best[id] = int32(i)
		}
	}
	deg := 180 / math.Pi
	for k := range out.Table {
		cell := out.Table[k].Capital
		if best[k+1] >= 0 {
			cell = best[k+1]
		}
		lon, lat := geo.LonLat(g.Pos[cell])
		out.Table[k].LabelLon, out.Table[k].LabelLat = lon*deg, lat*deg
	}
}

// claim turns owners into ids: capital k's land is country k+1. Land below
// the wilderness threshold stays unclaimed, though a claim may have crossed
// it; with no threshold all land a claim reached is owned.
func claim(l *land, s settings, caps []capital, owner []int16) []uint8 {
	ids := make([]uint8, len(owner))
	for i, o := range owner {
		switch {
		case l.water[i]:
			ids[i] = world.CountryWater
		case o >= 0 && (s.wilderness <= 0 || (l.scored[i] && float64(l.score[i]) >= s.wilderness)):
			ids[i] = uint8(o + 1)
		default:
			ids[i] = world.CountryUnclaimed
		}
	}
	for k, c := range caps {
		ids[c.cell] = uint8(k + 1)
	}
	return ids
}

// mergeSpecks gives every speck the id of the nearest land that is not one.
// A speck is a patch of land cells sharing an id (unclaimed counts as one)
// that is under speckCells cells or speckKm2 in area, and holds no capital. Ids flood in from
// the solid land one ring of cells at a time; where two meet, the lower id
// wins. An island made of nothing but specks has no solid land to reach; it
// goes whole to the id that holds most of it.
func mergeSpecks(l *land, caps []capital, ids []uint8, speckKm2 float64) {
	g := l.g
	isCapital := make([]bool, g.N)
	for _, c := range caps {
		isCapital[c.cell] = true
	}
	solid := make([]bool, g.N)
	seen := make([]bool, g.N)
	var patch, stack, specks []int32
	for start := 0; start < g.N; start++ {
		if seen[start] || l.water[start] {
			continue
		}
		id := ids[start]
		holdsCapital, area := false, 0.0
		patch, stack = patch[:0], append(stack[:0], int32(start))
		seen[start] = true
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			patch = append(patch, i)
			area += cellKm2(g, int(i))
			holdsCapital = holdsCapital || isCapital[i]
			for _, j := range g.Neighbors(int(i)) {
				if !seen[j] && !l.water[j] && ids[j] == id {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
		if (len(patch) >= speckCells && area >= speckKm2) || holdsCapital {
			for _, i := range patch {
				solid[i] = true
			}
		} else {
			specks = append(specks, patch...)
		}
	}

	type change struct {
		cell int32
		id   uint8
	}
	var ring []change
	for len(specks) > 0 {
		ring = ring[:0]
		rest := specks[:0]
		for _, i := range specks {
			found, best := false, uint8(0)
			for _, j := range g.Neighbors(int(i)) {
				if solid[j] && (!found || ids[j] < best) {
					found, best = true, ids[j]
				}
			}
			if found {
				ring = append(ring, change{i, best})
			} else {
				rest = append(rest, i)
			}
		}
		if len(ring) == 0 {
			break
		}
		// Only now does this ring count as solid, so a ring never reads its
		// own half-finished ids.
		for _, c := range ring {
			ids[c.cell], solid[c.cell] = c.id, true
		}
		specks = rest
	}

	// What is left has no solid land to reach: an island made of nothing but
	// specks. Each such island goes to whichever id holds most of its cells.
	left := make([]bool, g.N)
	for _, i := range specks {
		left[i] = true
	}
	for _, start := range specks {
		if !left[start] {
			continue
		}
		var count [256]int
		patch, stack = patch[:0], append(stack[:0], start)
		left[start] = false
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			patch = append(patch, i)
			count[ids[i]]++
			for _, j := range g.Neighbors(int(i)) {
				if left[j] {
					left[j] = false
					stack = append(stack, j)
				}
			}
		}
		most := 0
		for id, n := range count {
			if n > count[most] {
				most = id
			}
		}
		for _, i := range patch {
			ids[i] = uint8(most)
		}
	}
}

// describe fills in the table and the stats: capitals, areas, mean
// habitability, and a colour index per country that no neighbour shares.
func describe(l *land, caps []capital, out *world.Countries) {
	g := l.g
	n := len(caps)
	ids := out.Country
	area := make([]float64, n+1)
	scoredArea := make([]float64, n+1)
	scoreSum := make([]float64, n+1)
	borders := make([]bool, (n+1)*(n+1)) // borders[a*(n+1)+b]: a and b touch on land
	landArea, claimed := 0.0, 0.0
	for i, id := range ids {
		if id == world.CountryWater {
			continue
		}
		a := cellKm2(g, i)
		landArea += a
		if id == world.CountryUnclaimed {
			continue
		}
		claimed += a
		area[id] += a
		if l.scored[i] {
			scoredArea[id] += a
			scoreSum[id] += a * float64(l.score[i])
		}
		for _, j := range g.Neighbors(i) {
			if other := ids[j]; other != id && other != world.CountryWater && other != world.CountryUnclaimed {
				borders[int(id)*(n+1)+int(other)] = true
			}
		}
	}

	deg := 180 / math.Pi
	out.Table = make([]world.CountryInfo, n)
	used := make([]bool, n+1)
	for k, c := range caps {
		id := k + 1
		lon, lat := geo.LonLat(g.Pos[c.cell])
		row := world.CountryInfo{ID: id, Capital: c.cell, CapitalLon: lon * deg, CapitalLat: lat * deg, AreaKm2: math.Round(area[id])}
		if scoredArea[id] > 0 {
			row.Habitability = math.Round(1000*scoreSum[id]/scoredArea[id]) / 1000
		}
		// The lowest colour no neighbour coloured so far has taken.
		for i := range used {
			used[i] = false
		}
		for other := 1; other < id; other++ {
			if borders[id*(n+1)+other] {
				used[out.Table[other-1].Color] = true
			}
		}
		for used[row.Color] {
			row.Color++
		}
		out.Table[k] = row
	}

	st := world.CountryStats{Countries: n}
	if landArea > 0 {
		st.ClaimedPct = math.Round(10000*claimed/landArea) / 100
	}
	for k, row := range out.Table {
		if k == 0 || row.AreaKm2 < st.SmallestKm2 {
			st.SmallestKm2 = row.AreaKm2
		}
		st.LargestKm2 = math.Max(st.LargestKm2, row.AreaKm2)
	}
	out.Stats = st
}
