// Package habitability is stage 11: how well people could settle and feed
// themselves, 0 to 1 per land cell, from the climate, rivers, terrain and
// biomes already computed. Weights, bonuses and distances are stage params;
// the curve behind each factor and the food value of each biome live in a
// JSON settings file, whose hash is part of the stage's cache key.
package habitability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"math/rand/v2"

	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/pq"
	"planet/internal/world"
)

const (
	// A reach is an e-folding distance; past this many of them the effect is
	// under 0.1 % and the search stops.
	reachCutoff = 7.0
	// GoodScore is the score from which land counts as good in the stats.
	GoodScore = 0.6
	// fillRings is how many cells the drawn score is carried past its edge.
	fillRings = 3
	// One smoothing pass over a cell and its ring spreads a value by this
	// variance per axis, in cell spacings squared (3/7 on a hexagonal ring).
	passVariance = 3.0 / 7.0
	maxPasses    = 64
)

type Stage struct{}

func (Stage) Name() string   { return "habitability" }
func (Stage) Version() int   { return 1 }
func (Stage) Deps() []string { return []string{"drift", "erosion", "climate", "hydrology", "biomes"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "weightTemperature", "weightWater", "weightFood", "weightTerrain",
		"coastBonus", "coastReach", "hazardPenalty", "hazardReach", "regionalShare", "regionalRadius",
		"riverReach", "lakeWater", "floodplainBonus", "volcanicBonus", "volcanicReach"}
}

// KeyExtra puts the hash of the settings file in use into the cache key.
func (Stage) KeyExtra(pipeline.Params) string {
	sum := sha256.Sum256(DefaultConfig())
	return hex.EncodeToString(sum[:])
}

// spread is a multi-source shortest-path sweep. cost holds the start cost of
// every source and +Inf elsewhere; on return it holds the cheapest cost to
// reach each cell, in km, up to limit. Cells where open is false are never
// entered (nil = every cell is open). radiusKm is the planet's radius.
func spread(g *grid.Grid, radiusKm float64, cost []float64, open []bool, limit float64) {
	heap := pq.New(1024)
	for i, c := range cost {
		if c <= limit {
			heap.Push(pq.Item{Key: c, Idx: int32(i)})
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := int(it.Idx)
		if it.Key > cost[i] {
			continue // a cheaper way here was found after this entry was queued
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			if open != nil && !open[j] {
				continue
			}
			d := it.Key + float64(g.Dist[o+k])*radiusKm
			if d < cost[j] && d <= limit {
				cost[j] = d
				heap.Push(pq.Item{Key: d, Idx: j})
			}
		}
	}
}

func infinite(n int) []float64 {
	c := make([]float64, n)
	for i := range c {
		c[i] = math.Inf(1)
	}
	return c
}

// nearness turns a cost field into exp(-cost/reach): 1 at a source, fading
// with distance, 0 where the sweep never arrived.
func nearness(cost []float64, reachKm float64) []float32 {
	out := make([]float32, len(cost))
	par.For(len(cost), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if !math.IsInf(cost[i], 1) {
				out[i] = float32(math.Exp(-cost[i] / reachKm))
			}
		}
	})
	return out
}

// tectonicNearness is how close each surface cell is to the tectonic cells
// picked by source: 1 on them, fading with reachKm. Distances are measured on
// the coarse tectonic grid, where plate boundaries and orogeny live.
func tectonicNearness(gt, gs *grid.Grid, radiusKm float64, source func(c int) bool, reachKm float64) []float32 {
	cost := infinite(gt.N)
	for c := range cost {
		if source(c) {
			cost[c] = 0
		}
	}
	spread(gt, radiusKm, cost, nil, reachCutoff*reachKm)
	return grid.Prolong(gt, gs, nearness(cost, reachKm))
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}

// freshLakes marks the lake cells that count as fresh water: every lake but
// the ones at the bottom of a closed basin, where water only leaves by
// evaporating and so turns salt. Such a lake holds a cell that drains nowhere.
func freshLakes(g *grid.Grid, hy *world.Hydrology) []bool {
	fresh := make([]bool, g.N)
	seen := make([]bool, g.N)
	var cells, stack []int32
	for s := 0; s < g.N; s++ {
		if hy.Lake[s] == 0 || seen[s] {
			continue
		}
		seen[s] = true
		cells, stack = cells[:0], append(stack[:0], int32(s))
		closed := false
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cells = append(cells, i)
			closed = closed || hy.Receiver[i] < 0
			for _, j := range g.Neighbors(int(i)) {
				if hy.Lake[j] != 0 && !seen[j] {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
		if !closed {
			for _, i := range cells {
				fresh[i] = true
			}
		}
	}
	return fresh
}

// weights returns the four factor weights as shares that sum to 1. With every
// weight at 0 the factors count equally.
func weights(p pipeline.Params) (temp, water, food, terrain float64) {
	sum := p.WeightTemperature + p.WeightWater + p.WeightFood + p.WeightTerrain
	if !(sum > 0) {
		return 0.25, 0.25, 0.25, 0.25
	}
	return p.WeightTemperature / sum, p.WeightWater / sum, p.WeightFood / sum, p.WeightTerrain / sum
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	cfg, err := ParseConfig(DefaultConfig())
	if err != nil {
		return nil, err
	}
	dr := in.Get("drift").(*world.Drift)
	er := in.Get("erosion").(*world.Erosion)
	cl := in.Get("climate").(*world.Climate)
	hy := in.Get("hydrology").(*world.Hydrology)
	bi := in.Get("biomes").(*world.Biomes)
	radiusKm := p.RadiusKm()
	g := grid.Get(er.Level)
	gt := grid.Get(dr.Level)
	n := g.N
	sea := er.SeaLevel
	ocean := er.Ocean

	// Food value and the no-data flag per biome id, looked up by name so a
	// custom biome table keeps working; names the settings do not list get
	// the default.
	var foodOf [256]float64
	var skip [256]bool
	for id := range foodOf {
		foodOf[id] = cfg.Food.Default
	}
	for _, b := range bi.Table {
		if b.ID < 0 || b.ID > 255 {
			continue
		}
		key := biomeKey(b.Name)
		if v, ok := cfg.food[key]; ok {
			foodOf[b.ID] = v
		}
		skip[b.ID] = cfg.noData[key]
	}

	land := make([]bool, n)
	for i := range land {
		land[i] = ocean[i] == 0
	}

	// Rivers and lakes: every land cell with enough water is a source as
	// strong as its discharge curve says, a freshwater lake is one at least
	// as strong as the lake setting, and a source's pull fades with distance.
	// Starting a source at cost -reach·ln(strength) makes the sweep find, for
	// each cell, the best strength·exp(-distance/reach) on offer: a great
	// river two cells away beats a creek next door.
	riverReach := p.RiverReach
	fresh := freshLakes(g, hy)
	cost := infinite(n)
	for i := 0; i < n; i++ {
		if !land[i] {
			continue
		}
		s := cfg.riverLog.At(math.Log10(float64(hy.Discharge[i])))
		if fresh[i] {
			s = math.Max(s, p.LakeWater)
		}
		if s > 0 {
			cost[i] = -riverReach * math.Log(s)
		}
	}
	// A lake shore, like a sea shore, is about half a cell from the water.
	if p.LakeWater > 0 {
		lake := -riverReach * math.Log(p.LakeWater)
		for i := 0; i < n; i++ {
			if !land[i] || hy.Lake[i] != 0 {
				continue
			}
			o := int(g.NbrOff[i])
			for k, j := range g.Neighbors(i) {
				if fresh[j] {
					cost[i] = math.Min(cost[i], lake+0.5*float64(g.Dist[o+k])*radiusKm)
				}
			}
		}
	}
	spread(g, radiusKm, cost, land, reachCutoff*riverReach)
	river := nearness(cost, riverReach)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.25, "rivers and lakes reached")

	// Coast: a shore cell's centre is about half a cell from the water.
	cost = infinite(n)
	for i := 0; i < n; i++ {
		if !land[i] {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			if !land[j] {
				cost[i] = math.Min(cost[i], 0.5*float64(g.Dist[o+k])*radiusKm)
			}
		}
	}
	spread(g, radiusKm, cost, land, reachCutoff*p.CoastReach)
	coast := nearness(cost, p.CoastReach)

	// Earthquakes and volcanoes cluster where plates converge; volcanic arcs
	// and hotspots also leave rich soils.
	quake := tectonicNearness(gt, g, radiusKm, func(c int) bool { return dr.Boundary[c] == world.BoundConvergent }, p.HazardReach)
	ash := tectonicNearness(gt, g, radiusKm, func(c int) bool {
		o := dr.Orogeny[c]
		return o == world.OroAndean || o == world.OroIslandArc || o == world.OroHotspot
	}, p.VolcanicReach)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.5, "coasts and plate edges measured")

	// Slope is taken on the land surface: the sea floor next to a coast cell
	// would otherwise make every shore look like a cliff.
	ground := make([]float32, n)
	for i, e := range er.Elevation {
		ground[i] = max(e, sea)
	}

	wT, wW, wF, wTe := weights(p)
	out := &world.Habitability{Level: er.Level, Score: make([]float32, n), Limit: make([]uint8, n)}
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if !land[i] || hy.Lake[i] != 0 {
				continue
			}
			if skip[bi.Biome[i]] {
				out.Limit[i] = world.LimitUnscored
				continue
			}
			ta, tb := float64(cl.TempA[i]), float64(cl.TempB[i])
			temp := cfg.Temperature.Mean.At(0.5*(ta+tb)) *
				cfg.Temperature.ColdSeason.At(math.Min(ta, tb)) *
				cfg.Temperature.WarmSeason.At(math.Max(ta, tb))

			water := math.Max(cfg.Water.Rain.At(float64(cl.PrecipA[i]+cl.PrecipB[i])), float64(river[i]))

			slope := g.Gradient(ground, i).Len() / radiusKm // m per km
			terrain := cfg.Terrain.Slope.At(slope) * cfg.Terrain.Elevation.At(float64(ground[i]-sea))

			flood := p.FloodplainBonus * cfg.Food.Floodplain.Slope.At(slope) *
				cfg.floodLog.At(math.Log10(float64(hy.Discharge[i])))
			food := clamp01(foodOf[bi.Biome[i]] + flood + p.VolcanicBonus*float64(ash[i]))

			base := math.Pow(temp, wT) * math.Pow(water, wW) * math.Pow(food, wF) * math.Pow(terrain, wTe)
			access := 1 + p.CoastBonus*float64(coast[i])
			hazard := 1 - p.HazardPenalty*float64(quake[i])
			out.Score[i] = float32(clamp01(base * access * hazard))

			// The lowest factor; on a tie the earlier one in this order.
			limit, low := world.LimitTemperature, temp
			for _, f := range [...]struct {
				id uint8
				v  float64
			}{{world.LimitWater, water}, {world.LimitTerrain, terrain}, {world.LimitFood, food}} {
				if f.v < low {
					limit, low = f.id, f.v
				}
			}
			out.Limit[i] = limit
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.75, "factors scored")

	// One good cell among mountains is worth less than a good region: mix in
	// the average of the scored land around each cell.
	if share := p.RegionalShare; share > 0 && p.RegionalRadius > 0 {
		sigma := p.RegionalRadius / 2 // the radius holds about two standard deviations
		spacing := g.SpacingKm(radiusKm)
		passes := int(math.Round(sigma * sigma / (passVariance * spacing * spacing)))
		passes = max(1, min(maxPasses, passes))
		cur := append([]float32(nil), out.Score...)
		next := make([]float32, n)
		for range passes {
			par.For(n, func(lo, hi int) {
				for i := lo; i < hi; i++ {
					if !world.Scored(out.Limit[i]) {
						continue
					}
					sum, count := cur[i], float32(1)
					for _, j := range g.Neighbors(i) {
						if world.Scored(out.Limit[j]) {
							sum += cur[j]
							count++
						}
					}
					next[i] = sum / count
				}
			})
			cur, next = next, cur
		}
		for i := range out.Score {
			if world.Scored(out.Limit[i]) {
				out.Score[i] = float32(clamp01((1-share)*float64(out.Score[i]) + share*float64(cur[i])))
			}
		}
	}

	out.Filled = fill(g, out.Score, out.Limit)
	out.Stats = stats(g, out)
	progress(1, "done")
	return out, ctx.Err()
}

// fill carries the score a few rings into the no-data area: each ring takes
// the mean of the neighbours that already hold a value.
func fill(g *grid.Grid, score []float32, limit []uint8) []float32 {
	out := append([]float32(nil), score...)
	has := make([]bool, g.N)
	var edge []int32 // cells without a value that touch one with a value
	queued := make([]bool, g.N)
	for i := 0; i < g.N; i++ {
		has[i] = world.Scored(limit[i])
	}
	touch := func(i int) {
		for _, j := range g.Neighbors(i) {
			if !has[j] && !queued[j] {
				queued[j] = true
				edge = append(edge, j)
			}
		}
	}
	for i := 0; i < g.N; i++ {
		if has[i] {
			touch(i)
		}
	}
	for ring := 0; ring < fillRings && len(edge) > 0; ring++ {
		cells := edge
		edge = nil
		for _, i := range cells {
			sum, count := float32(0), float32(0)
			for _, j := range g.Neighbors(int(i)) {
				if has[j] {
					sum += out[j]
					count++
				}
			}
			out[i] = sum / count
		}
		// Only now do this ring's cells count as filled, so a ring never
		// reads its own half-finished values.
		for _, i := range cells {
			has[i] = true
		}
		for _, i := range cells {
			touch(int(i))
		}
	}
	return out
}

func stats(g *grid.Grid, o *world.Habitability) world.HabitabilityStats {
	var area, weighted, good float64
	var by [5]float64
	for i, l := range o.Limit {
		if !world.Scored(l) {
			continue
		}
		a := float64(g.Area[i])
		area += a
		weighted += a * float64(o.Score[i])
		if o.Score[i] >= GoodScore {
			good += a
		}
		by[l] += a
	}
	s := world.HabitabilityStats{LimitedByPct: map[string]float64{}}
	if area == 0 {
		return s
	}
	round := func(v float64) float64 { return math.Round(v*100) / 100 }
	s.ScoredPct = round(100 * area / (4 * math.Pi))
	s.MeanScore = math.Round(1000*weighted/area) / 1000
	s.GoodPct = round(100 * good / area)
	for id := world.LimitTemperature; id <= world.LimitFood; id++ {
		s.LimitedByPct[world.LimitNames[id]] = round(100 * by[id] / area)
	}
	return s
}
