// Package countries is stage 12: a plausible political map of the finished
// world. Capitals go to the best habitable land, every country grows outward
// from its capital at once, and borders settle where two meet. Growing costs
// more over mountains, poor land, big rivers and water, so that is where the
// borders end up. Ore, coal and salt draw cities and strengthen capitals.
// People, roads, ports and sea lanes, the named deposits and the names of
// seas, ranges and rivers follow from that map. Nothing but the names uses
// randomness: the map follows from the world alone.
package countries

import (
	"math"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// land is everything the stage reads, one entry per surface cell.
type land struct {
	g         *grid.Grid
	km        float64   // the planet's radius
	height    []float32 // m above sea level; 0 on water
	water     []bool    // ocean or lake
	scored    []bool    // has a habitability score
	score     []float32 // 0…1; 0 where not scored
	receiver  []int32   // downstream cell, -1 for none
	discharge []float32 // m³/s
	// Only the place names read these two; nil means no lakes and no deserts.
	lake   []bool // the water cells that are lakes, not sea
	desert []bool // land under a desert biome
	// Only the sights read these two; nil means no depths and no volcanoes.
	rel     []float32 // m against sea level everywhere: below zero under water
	volcano []uint8   // the orogeny type where volcanoes stand, else 0
	// Set by growCultures: world.CultureWater, a culture id, or
	// world.CultureNone. nil until then, and growth then ignores culture.
	culture []uint8
	// How rich the ground is in each resource, 0…1, and the richest spots of
	// ore, coal and salt. nil means a world without resources.
	ore, coal, salt, soil []float32
	sites                 []world.ResourceSite

	// Set by findBasins; nil until then, and stepCost then ignores divides.
	basin    []int32   // the cell this cell's water ends up in
	basinBig []float32 // how much its river basin counts, 0…1
}

// wealth is what the ground of a cell is worth to mine: the richest of its
// ore, coal and salt, 0…1.
func (l *land) wealth(i int32) float64 {
	if l.ore == nil {
		return 0
	}
	return float64(max(l.ore[i], l.coal[i], l.salt[i]))
}

// A basin starts to count at basinSmall km² and counts in full at
// 10^basinDecades times that.
const (
	basinSmall   = 20000.0
	basinDecades = 1.5
)

// findBasins labels every land cell with the cell its water ends up in (a
// sea cell, or the bottom of a closed basin) and sizes up each basin.
func (l *land) findBasins() {
	g := l.g
	l.basin = make([]int32, g.N)
	for i := range l.basin {
		l.basin[i] = -1
	}
	var path []int32
	for start := 0; start < g.N; start++ {
		path = path[:0]
		i := int32(start)
		// The length guard only matters if the receivers ever held a loop.
		for l.basin[i] < 0 && l.receiver[i] >= 0 && len(path) <= g.N {
			path = append(path, i)
			i = l.receiver[i]
		}
		root := l.basin[i]
		if root < 0 {
			root = i
			l.basin[i] = i
		}
		for _, c := range path {
			l.basin[c] = root
		}
	}
	area := make([]float64, g.N)
	for i := 0; i < g.N; i++ {
		if !l.water[i] {
			area[l.basin[i]] += float64(g.Area[i]) * l.km * l.km
		}
	}
	l.basinBig = make([]float32, g.N)
	for i := 0; i < g.N; i++ {
		if a := area[l.basin[i]]; a > basinSmall {
			l.basinBig[i] = float32(math.Min(1, math.Log10(a/basinSmall)/basinDecades))
		}
	}
}

type settings struct {
	count, cities                      int
	cityPullKm                         float64
	spread, wilderness                 float64
	mountain, river, wasteland         float64
	riverTravel, heartland, seaReachKm float64
	people                             float64 // on the whole world
	roads                              float64 // 0…1; 0 builds none
	cultures                           int
	culture                            float64 // how strongly a country keeps to its own culture
	settleKm                           float64 // how far a border may move to a natural line
	pull                               float64 // how strongly resources draw towns; 0 for not at all
	sea                                float64 // sea routes, 0…1; 0 builds none
	edits                              pipeline.Edits
}

func settingsFrom(p pipeline.Params) settings {
	return settings{
		count: p.CountryCount, cities: p.CityCount, cityPullKm: p.CityPull,
		spread: p.CapitalSpread, wilderness: p.Wilderness,
		mountain: p.MountainBarrier, river: p.RiverBarrier, wasteland: p.WastelandBarrier,
		riverTravel: p.RiverTravel, heartland: p.HeartlandAdvantage, seaReachKm: p.SeaReach,
		people: p.WorldPopulation * 1e6, roads: p.RoadDensity,
		cultures: p.CultureCount, culture: p.CultureBarrier, settleKm: p.NaturalBorders,
		pull: p.ResourcePull, sea: p.SeaRoutes,
		edits: pipeline.ParseEdits(p.Edits),
	}
}
