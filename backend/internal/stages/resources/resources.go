// Package resources is the stage between habitability and countries: where
// metal ores, coal, salt and fertile soil lie, 0 to 1 per land cell. Each is
// read from what the earlier stages already know (the tectonic history, the
// terrain, the climate, the rivers) and broken into patches by seeded noise,
// so a field has rich cores and empty gaps.
package resources

import (
	"context"
	"math"
	"math/rand/v2"
	"strings"

	"planet/internal/grid"
	"planet/internal/noise"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/rng"
	"planet/internal/world"
)

const (
	// RichFrom is the richness from which ore, coal or salt is drawn on the
	// map and may hold a site; SoilFrom is the same for fertile soil.
	RichFrom = 0.5
	SoilFrom = 0.6

	// Continental crust is 35 km thick at its young edges and 42 in the heart of
	// a craton: between these thicknesses, in km, quiet crust turns from
	// platform to shield.
	shieldFrom, shieldFull = 39.0, 41.5

	// Reaches are e-folding distances in km.
	forelandReach = 300.0 // coal basins beside a collision belt
	ashReach      = 150.0 // volcanic soil around arcs and hotspots
	// A reach on the surface grid is never shorter than this many cells, so
	// a shore still counts on a coarse grid.
	saltLakeReach, saltLakeCells = 150.0, 1.5
	seaShoreReach, seaShoreCells = 60.0, 1.0
	riverReach, riverCells       = 50.0, 0.8

	// Abundance moves the noise cut by this much per doubling, and scales the
	// values by its power.
	cutPerDoubling = 0.09
	abundancePower = 0.25
	underIce       = 0.5 // ore, coal and salt under an ice sheet keep this share
)

type Stage struct{}

func (Stage) Name() string   { return "resources" }
func (Stage) Version() int   { return 1 }
func (Stage) Deps() []string { return []string{"drift", "erosion", "climate", "hydrology", "biomes"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "resourceAbundance"}
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	w := &inputs{
		dr: in.Get("drift").(*world.Drift),
		er: in.Get("erosion").(*world.Erosion),
		cl: in.Get("climate").(*world.Climate),
		hy: in.Get("hydrology").(*world.Hydrology),
		bi: in.Get("biomes").(*world.Biomes),

		radiusKm:  p.RadiusKm(),
		abundance: p.ResourceAbundance,
		seed:      p.MasterSeed(),
	}
	return build(ctx, w, r, progress)
}

// inputs is everything the stage reads.
type inputs struct {
	dr *world.Drift
	er *world.Erosion
	cl *world.Climate
	hy *world.Hydrology
	bi *world.Biomes

	radiusKm  float64
	abundance float64
	seed      uint64
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}

func smoothstep(lo, hi, v float64) float64 {
	t := clamp01((v - lo) / (hi - lo))
	return t * t * (3 - 2*t)
}

// biomeFlags reads from the biome table, by name, which biomes are grassland
// (and how good), desert or ice. A custom table may name none of them; the
// climate then decides alone.
func biomeFlags(bi *world.Biomes) (grass [256]float64, desert, ice [256]bool) {
	for _, b := range bi.Table {
		if b.ID < 0 || b.ID > 255 {
			continue
		}
		name := strings.ToLower(b.Name)
		switch {
		case strings.Contains(name, "grassland"):
			grass[b.ID] = 1
		case strings.Contains(name, "steppe"):
			grass[b.ID] = 0.7
		}
		desert[b.ID] = strings.Contains(name, "desert")
		ice[b.ID] = strings.Contains(name, "ice sheet")
	}
	return
}

func build(ctx context.Context, w *inputs, r *rand.Rand, progress func(float64, string)) (*world.Resources, error) {
	er, cl, hy, bi := w.er, w.cl, w.hy, w.bi
	g := grid.Get(er.Level)
	gt := grid.Get(w.dr.Level)
	n := g.N
	radiusKm := w.radiusKm
	sea := er.SeaLevel
	spacing := g.SpacingKm(radiusKm)
	abundance := w.abundance
	if !(abundance > 0) {
		abundance = 1 // a recipe built by hand without one
	}
	amp := math.Pow(abundance, abundancePower)
	lift := cutPerDoubling * math.Log2(abundance)
	// patch turns noise into rich cores and empty gaps: 0 up to the cut, 1
	// from cut + width. A higher abundance lowers the cut, so more land holds
	// something.
	patch := func(v, cut, width float64) float64 {
		return smoothstep(cut-lift, cut-lift+width, v)
	}

	// Land is every cell that is neither sea nor lake.
	land := make([]bool, n)
	ground := make([]float32, n)
	for i := range land {
		land[i] = er.Ocean[i] == 0 && hy.Lake[i] == 0
		ground[i] = max(er.Elevation[i], sea)
	}

	tect := readTectonics(gt, w.dr, radiusKm)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.15, "tectonic settings read")

	// Salt gathers around the lakes of closed basins and on low, dry coasts.
	saltLake := saltLakes(g, hy)
	reach := math.Max(saltLakeReach, saltLakeCells*spacing)
	nearSaltLake := shoreNearness(g, radiusKm, land, func(j int32) bool { return saltLake[j] }, reach)
	reach = math.Max(seaShoreReach, seaShoreCells*spacing)
	nearSea := shoreNearness(g, radiusKm, land, func(j int32) bool { return er.Ocean[j] != 0 }, reach)
	drop := basinDrop(g, er, hy, land, saltLake)

	// Floodplains: a big river enriches its own cells and, fading fast, the
	// land beside them. Starting a river cell at cost -reach·ln(strength)
	// makes the sweep find the best strength·exp(-distance/reach) on offer.
	reach = math.Max(riverReach, riverCells*spacing)
	cost := infinite(n)
	for i := 0; i < n; i++ {
		if !land[i] {
			continue
		}
		if s := bigRiver(float64(hy.Discharge[i])); s > 0 {
			cost[i] = -reach * math.Log(s)
		}
	}
	spread(g, radiusKm, cost, land, reachCutoff*reach)
	river := nearness(cost, reach)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.4, "shores and floodplains measured")

	grassOf, desertOf, iceOf := biomeFlags(bi)
	oreNoise := noise.New(rng.Derive(w.seed, "resources/ore"))
	shieldNoise := noise.New(rng.Derive(w.seed, "resources/shield"))
	coalNoise := noise.New(rng.Derive(w.seed, "resources/coal"))
	saltNoise := noise.New(rng.Derive(w.seed, "resources/salt"))
	soilNoise := noise.New(rng.Derive(w.seed, "resources/soil"))
	warp := noise.New(rng.Derive(w.seed, "resources/warp"))

	out := &world.Resources{Level: er.Level, Ore: make([]float32, n), Coal: make([]float32, n),
		Salt: make([]float32, n), Soil: make([]float32, n), Kind: make([]uint8, n)}
	setting := make([]uint8, n) // the tectonic setting an ore cell owes most to
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if !land[i] {
				continue
			}
			pos := g.Pos[i]
			// Bend the boundaries so they do not follow the tectonic triangles.
			t := tect.at(warp.Warp(pos, 6, 0.6*gt.Spacing))

			height := float64(er.Elevation[i] - sea)
			slope := g.Gradient(ground, i).Len() / radiusKm // m per km
			rain := float64(cl.PrecipA[i] + cl.PrecipB[i])  // mm per year
			ta, tb := float64(cl.TempA[i]), float64(cl.TempB[i])
			mean := 0.5 * (ta + tb)
			// Köppen's dryness: rain over the amount a place this warm needs.
			// Under 0.5 is desert, under 1 steppe.
			humid := rain / math.Max(20*mean+140, 1)
			dry := 1 - smoothstep(0.4, 1.0, humid)
			iced := cl.Ice[i] > 0 || iceOf[bi.Biome[i]]
			buried := 1.0
			if iced {
				buried = underIce
			}

			// Ore: mountain belts first, where the rock is lifted and cut
			// open; then old shields; volcanic arcs, hotspots and rifts a
			// little; a trace everywhere else.
			exposed := 0.45 + 0.55*smoothstep(300, 1800, height)
			// On a shield the ore gathers in a few districts.
			district := smoothstep(districtCut, districtCut+districtWidth, shieldNoise.FBM(pos, districtFreq, 3, 2, 0.5)+lift)
			ore, set := 0.05, setPlatform
			for _, c := range [...]struct {
				set int
				v   float64
			}{
				{setAndean, t.set[setAndean] * exposed},
				{setCollision, t.set[setCollision] * exposed},
				{setShield, 0.75 * t.set[setShield] * district},
				{setArc, 0.6 * t.set[setArc]},
				{setHotspot, 0.35 * t.set[setHotspot]},
				{setRift, 0.35 * t.set[setRift]},
			} {
				if c.v > ore {
					ore, set = c.v, c.set
				}
			}
			// A belt is one body, whichever of its two kinds a cell is.
			if belt := (t.set[setAndean] + t.set[setCollision]) * exposed; belt > ore {
				ore = belt
			}
			ore *= patch(oreNoise.FBM(pos, oreFreq, 4, 2, 0.5), oreCut, oreWidth)
			out.Ore[i] = float32(clamp01(amp * buried * ore))
			setting[i] = uint8(set)

			// Coal: low, flat platform that is neither shield nor mountain,
			// more where it is wet, and the forelands beside collision belts.
			low := 1 - smoothstep(250, 900, height)
			flat := 1 - smoothstep(3, 12, slope)
			wet := 0.5 + 0.5*smoothstep(300, 1200, rain)
			coal := math.Max(0.85*t.set[setPlatform], t.foreland) * low * flat * wet
			coal *= patch(coalNoise.FBM(pos, coalFreq, 3, 2, 0.5), coalCut, coalWidth)
			out.Coal[i] = float32(clamp01(amp * buried * coal))

			// Salt: around the lake or playa at the bottom of a closed
			// basin, on low dry coasts where sea water evaporates, and on
			// rift floors in dry climates.
			grain := patch(saltNoise.FBM(pos, saltFreq, 3, 2, 0.5), saltCut, saltWidth)
			basin := math.Min(1, float64(nearSaltLake[i])/0.7) * (0.6 + 0.4*dry) * (0.55 + 0.45*grain)
			if d := float64(drop[i]); d >= 0 {
				// The flats of the basin floor, as far as they lie low and dry.
				basin = math.Max(basin, 0.9*(1-smoothstep(20, 250, d))*dry*(0.3+0.7*grain))
			}
			// A coast need not be desert to dry sea water out: a warm steppe will do.
			hot := smoothstep(5, 18, mean)
			parched := 1 - smoothstep(0.5, 1.5, humid)
			shore := math.Min(1, float64(nearSea[i])/0.6) * (1 - smoothstep(60, 400, height)) * flat * parched * hot * (0.4 + 0.6*grain)
			floor := t.set[setRift] * dry * (1 - smoothstep(4, 15, slope)) * grain
			salt := math.Max(basin, math.Max(0.9*shore, 0.8*floor))
			out.Salt[i] = float32(clamp01(amp * buried * salt))

			// Soil: floodplains of big rivers, ash around volcanoes, and
			// grassland with moderate rain. None under ice, on bare desert
			// (a river still feeds its banks there) or on steep ground.
			if iced {
				continue
			}
			season := smoothstep(5, 13, math.Max(ta, tb)) // something must grow
			flood := float64(river[i]) * (1 - smoothstep(2, 8, slope))
			ash, grass := 0.0, 0.0
			if !desertOf[bi.Biome[i]] {
				ash = t.ash * smoothstep(250, 700, rain) * (1 - smoothstep(10, 35, slope))
				grass = grassOf[bi.Biome[i]] * smoothstep(300, 450, rain) * (1 - smoothstep(800, 1100, rain)) *
					(1 - smoothstep(3, 10, slope))
			}
			soil := math.Max(flood, math.Max(0.9*ash, grass)) * season
			soil *= 0.5 + 0.5*patch(soilNoise.FBM(pos, soilFreq, 3, 2, 0.5), soilCut, soilWidth)
			out.Soil[i] = float32(clamp01(amp * soil))
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.8, "ores, coal, salt and soil laid down")

	for i := range out.Kind {
		out.Kind[i] = kindOf(out.Ore[i], out.Coal[i], out.Salt[i], out.Soil[i])
	}
	out.Sites = pickSites(g, radiusKm, land, out, setting, r)
	out.Stats = stats(g, land, out)
	progress(1, "done")
	return out, ctx.Err()
}

// kindOf is the resource drawn at a cell: the richest of ore, coal and salt
// where it is rich enough, else soil where that is good enough. On a tie the
// earlier of ore, coal, salt wins.
func kindOf(ore, coal, salt, soil float32) uint8 {
	kind, most := world.ResourceNone, float32(0)
	for _, c := range [...]struct {
		id uint8
		v  float32
	}{{world.ResourceOre, ore}, {world.ResourceCoal, coal}, {world.ResourceSalt, salt}} {
		if c.v >= RichFrom && c.v > most {
			kind, most = c.id, c.v
		}
	}
	if kind == world.ResourceNone && soil >= SoilFrom {
		kind = world.ResourceSoil
	}
	return kind
}

func stats(g *grid.Grid, land []bool, o *world.Resources) world.ResourceStats {
	var area float64
	var by [5]float64
	for i, l := range land {
		if l {
			a := float64(g.Area[i])
			area += a
			by[o.Kind[i]] += a
		}
	}
	s := world.ResourceStats{SharePct: map[string]float64{}, Sites: len(o.Sites)}
	for id := world.ResourceOre; id <= world.ResourceSoil; id++ {
		share := 0.0
		if area > 0 {
			share = math.Round(10000*by[id]/area) / 100
		}
		s.SharePct[world.ResourceKeys[id]] = share
	}
	return s
}
