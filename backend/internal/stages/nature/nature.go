// Package nature is the stage after resources that finds the natural
// hazards of each place (volcanoes, earthquakes, cyclones and floods) and the
// living shores and frozen ground: coral reefs, kelp forests, mangroves and
// permafrost. Each is read from what the earlier stages already know. Nothing
// later reads it, so it leaves the countries and their history as they were.
package nature

import (
	"context"
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/pq"
	"planet/internal/world"
)

const (
	// Reaches are e-folding distances in km.
	volcanoReach   = 70.0  // ash and lava around a hotspot
	arcReach       = 200.0 // an arc stands a few hundred km behind its trench
	riftReach      = 60.0  // volcanoes of a continental rift
	quakeReach     = 180.0 // a converging plate edge
	transformReach = 110.0 // plates sliding past
	cycloneReach   = 500.0 // over open water; a storm dies within a few hundred km over land
	cycloneLand    = 3.0   // a km over land costs a storm this many over water

	// A sea this warm in its warmest month breeds a few tropical cyclones,
	// and the most from cycloneSeaFull.
	cycloneSea, cycloneSeaFull = 27.0, 29.5
	// A cut on a sweep, in reaches: past it the effect is under 0.1 %.
	reachCutoff = 7.0

	// Ecosystems.
	reefDepth, reefCold     = 80.0, 19.0 // m, and °C in the coldest month
	kelpDepth, kelpWarm     = 60.0, 20.0 // m, and °C in the warmest month at most
	mangroveHigh, mangroveC = 15.0, 18.0 // m above the sea, and °C in the coldest month
	permafrostMean          = -2.0       // °C, mean of the year
	tropicLat               = 32.0       // reefs and mangroves keep within it, degrees
)

type Stage struct{}

func (Stage) Name() string   { return "nature" }
func (Stage) Version() int   { return 2 }
func (Stage) Deps() []string { return []string{"drift", "erosion", "climate", "hydrology"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "dayLength", "moons", "moonMonth"}
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	return Build(ctx, in.Get("drift").(*world.Drift), in.Get("erosion").(*world.Erosion),
		in.Get("climate").(*world.Climate), in.Get("hydrology").(*world.Hydrology), p.RadiusKm(), SkyOf(p), progress)
}

func smoothstep(lo, hi, v float64) float64 {
	t := math.Max(0, math.Min(1, (v-lo)/(hi-lo)))
	return t * t * (3 - 2*t)
}

// Build finds the hazards and ecosystems of a finished terrain, and the
// tides its moons raise.
func Build(ctx context.Context, dr *world.Drift, er *world.Erosion, cl *world.Climate, hy *world.Hydrology,
	radiusKm float64, sky Sky, progress func(float64, string)) (*world.Nature, error) {
	g := grid.Get(er.Level)
	gt := grid.Get(dr.Level)
	n := g.N
	sea := float64(er.SeaLevel)
	out := &world.Nature{Level: er.Level, Volcano: make([]float32, n), Earthquake: make([]float32, n),
		Cyclone: make([]float32, n), Flood: make([]float32, n), Hazard: make([]uint8, n), Eco: make([]uint8, n)}

	land := make([]bool, n)
	lat := make([]float64, n) // degrees
	for i := range n {
		land[i] = er.Ocean[i] == 0 && hy.Lake[i] == 0
		_, la := geo.LonLat(g.Pos[i])
		lat[i] = la * 180 / math.Pi
	}

	// Plate edges, measured on the tectonic grid and carried to the surface.
	near := func(source func(c int) bool, reachKm float64) []float32 {
		cost := infinite(gt.N)
		for c := range cost {
			if source(c) {
				cost[c] = 0
			}
		}
		spread(gt, radiusKm, cost, reachCutoff*reachKm)
		return grid.Prolong(gt, g, nearness(cost, reachKm))
	}
	// The orogeny remembers every belt the drift ever raised; volcanoes burn
	// where one still sits on a converging plate edge, and over hotspots.
	belt := make([]float32, gt.N)
	for c := range belt {
		if o := dr.Orogeny[c]; o == world.OroAndean || o == world.OroIslandArc {
			belt[c] = 1
		}
	}
	belt = grid.Prolong(gt, g, belt)
	trench := near(func(c int) bool { return dr.Boundary[c] == world.BoundConvergent }, arcReach)
	hotspot := near(func(c int) bool { return dr.Orogeny[c] == world.OroHotspot }, volcanoReach)
	rift := near(func(c int) bool { return dr.Orogeny[c] == world.OroRift }, riftReach)
	converge := near(func(c int) bool { return dr.Boundary[c] == world.BoundConvergent }, quakeReach)
	slide := near(func(c int) bool { return dr.Boundary[c] == world.BoundTransform }, transformReach)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.3, "plate edges")

	// Cyclones form over warm tropical seas, away from the equator, and drift
	// out from there; over land they die within a few hundred km.
	cost := infinite(n)
	cycloneSeaCells, seaCells := 0, 0
	for i := range n {
		if er.Ocean[i] == 0 {
			continue
		}
		seaCells++
		a := math.Abs(lat[i])
		if a >= 5 && a <= 30 {
			// A start cost of -reach·ln(strength) makes the risk strength·e^(-d/reach).
			if strength := smoothstep(cycloneSea, cycloneSeaFull, float64(cl.TempWarm[i])); strength > 0.01 {
				cost[i] = -cycloneReach * math.Log(strength)
			}
		}
	}
	weight := make([]float64, n)
	for i := range weight {
		weight[i] = 1
		if er.Ocean[i] == 0 {
			weight[i] = cycloneLand
		}
	}
	weightedSpread(g, radiusKm, cost, weight, reachCutoff*cycloneReach)
	storm := nearness(cost, cycloneReach)
	progress(0.55, "storm tracks")

	// Floods: the plains beside great rivers, low coasts, and both the worse
	// where the rain comes in one season.
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			a := math.Abs(lat[i])
			// No storm turns at the equator, and few reach past 45°.
			out.Cyclone[i] = float32(float64(storm[i]) * smoothstep(1, 7, a) * smoothstep(48, 36, a))
			if !land[i] {
				continue
			}
			h := float64(er.Elevation[i]) - sea
			arc := float64(belt[i]) * float64(trench[i])
			out.Volcano[i] = float32(math.Max(arc, math.Max(float64(hotspot[i]), 0.6*float64(rift[i]))))
			out.Earthquake[i] = float32(math.Max(float64(converge[i]), math.Max(0.85*float64(slide[i]), 0.5*float64(rift[i]))))
			plain := bigRiver(float64(hy.Discharge[i]))
			coast := 0.0
			for _, j := range g.Neighbors(i) {
				hj := float64(er.Elevation[j]) - sea
				if er.Ocean[j] != 0 {
					coast = math.Max(coast, 0.6*smoothstep(12, 2, h))
					continue
				}
				// A river floods the low ground beside it.
				plain = math.Max(plain, bigRiver(float64(hy.Discharge[j]))*smoothstep(40, 0, h-math.Max(hj, 0)))
			}
			flood := math.Max(plain, coast)
			if flood > 0 && len(cl.PrecipMonth) == 12 {
				sum, top := 0.0, 0.0
				for m := range 12 {
					v := float64(cl.PrecipMonth[m][i])
					sum += v
					top = math.Max(top, v)
				}
				if sum > 0 {
					flood *= 0.6 + 0.4*smoothstep(1, 3, top*12/sum)
				}
			}
			out.Flood[i] = float32(flood)
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.8, "floods")

	// The greatest hazard, and the ecosystems.
	hazardCount := map[uint8]int{}
	ecoCount := map[uint8]int{}
	landCells := 0
	for i := range n {
		a := math.Abs(lat[i])
		if land[i] {
			landCells++
			best, kind := world.HazardFrom, world.HazardNone
			for k := world.HazardVolcano; k <= world.HazardFlood; k++ {
				if v := float64(out.Field(k)[i]); v >= best {
					best, kind = v, k
				}
			}
			out.Hazard[i] = kind
			hazardCount[kind]++
		} else if er.Ocean[i] != 0 && float64(out.Cyclone[i]) >= world.HazardFrom {
			out.Hazard[i] = world.HazardCyclone
			cycloneSeaCells++
		}

		warm, cold := float64(cl.TempWarm[i]), float64(cl.TempCold[i])
		switch {
		case er.Ocean[i] != 0:
			depth := sea - float64(er.Elevation[i])
			muddy := false
			for _, j := range g.Neighbors(i) {
				if er.Ocean[j] == 0 && hy.Discharge[j] > 2000 {
					muddy = true // a great river's silt smothers coral
				}
			}
			switch {
			case depth <= reefDepth && cold >= reefCold && a <= tropicLat && !muddy:
				out.Eco[i] = world.EcoReef
			case depth <= kelpDepth && warm <= kelpWarm && cold >= -1 && a >= 20 && a <= 70:
				out.Eco[i] = world.EcoKelp
			}
		case land[i]:
			mean := float64(cl.TempA[i]+cl.TempB[i]) / 2
			if mean <= permafrostMean && cl.Ice[i] <= 0 {
				out.Eco[i] = world.EcoPermafrost
				break
			}
			h := float64(er.Elevation[i]) - sea
			if h > mangroveHigh || cold < mangroveC || a > tropicLat {
				break
			}
			shore := false
			for _, j := range g.Neighbors(i) {
				shore = shore || er.Ocean[j] != 0
			}
			wet := float64(cl.PrecipA[i]+cl.PrecipB[i]) >= 700 || hy.Discharge[i] > 100
			if shore && wet {
				out.Eco[i] = world.EcoMangrove
			}
		}
		ecoCount[out.Eco[i]]++
	}
	// The moons, their tides along the shores, and the flats those run over.
	out.Calendar = calendar(sky)
	flats := tides(g, out, er, land, out.Calendar.Tide)
	ecoCount[world.EcoNone] -= flats
	ecoCount[world.EcoTidalFlat] += flats

	st := &out.Stats
	st.HazardPct, st.EcoPct = map[string]float64{}, map[string]float64{}
	pct := func(c, of int) float64 {
		if of == 0 {
			return 0
		}
		return math.Round(10000*float64(c)/float64(of)) / 100
	}
	for k := world.HazardVolcano; k <= world.HazardFlood; k++ {
		st.HazardPct[world.HazardKeys[k]] = pct(hazardCount[k], landCells)
	}
	for k := world.EcoReef; k <= world.EcoTidalFlat; k++ {
		st.EcoPct[world.EcoKeys[k]] = pct(ecoCount[k], n)
	}
	shores, sum := 0, 0.0
	for i, t := range out.Tide {
		if t > 0 && land[i] {
			shores++
			sum += float64(t)
			st.TideMaxM = math.Max(st.TideMaxM, float64(t))
		}
	}
	if shores > 0 {
		st.TideMeanM = math.Round(100*sum/float64(shores)) / 100
		st.TideMaxM = math.Round(100*st.TideMaxM) / 100
	}
	st.CycloneSeaPct = pct(cycloneSeaCells, seaCells)
	progress(1, "done")
	return out, nil
}

// bigRiver is how much a river of this discharge (m³/s) floods its plain:
// nothing under about 300, fully from 6,000.
func bigRiver(q float64) float64 {
	if q <= 0 {
		return 0
	}
	return smoothstep(math.Log(300), math.Log(6000), math.Log(q))
}

// spread is a multi-source shortest-path sweep: cost holds 0 at every source
// and +Inf elsewhere, and on return the distance in km to the nearest
// source, up to limit.
func spread(g *grid.Grid, radiusKm float64, cost []float64, limit float64) {
	weightedSpread(g, radiusKm, cost, nil, limit)
}

// weightedSpread is spread where entering cell j costs weight[j] times its
// distance (nil = 1 everywhere).
func weightedSpread(g *grid.Grid, radiusKm float64, cost, weight []float64, limit float64) {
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
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(i) {
			w := 1.0
			if weight != nil {
				w = weight[j]
			}
			d := it.Key + float64(g.Dist[o+k])*radiusKm*w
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
	for i, c := range cost {
		if !math.IsInf(c, 1) {
			out[i] = float32(math.Exp(-c / reachKm))
		}
	}
	return out
}
