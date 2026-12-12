package countries

import (
	"context"
	"math/rand/v2"
	"strings"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string { return "countries" }

// Version also seeds the stage's random stream, which only the names draw
// from: bumping it renames every country and city of every seed. Bump it when
// the map itself changes, as it did when borders began to follow cultures and
// settle on natural lines, when names came to be drawn one thing at a time,
// and when languages got words and families; not for something merely added
// to the output.
func (Stage) Version() int { return 6 }
func (Stage) Deps() []string {
	return []string{"drift", "erosion", "hydrology", "biomes", "habitability", "resources"}
}
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "countryCount", "capitalSpread", "wilderness", "mountainBarrier", "riverBarrier",
		"seaReach", "wastelandBarrier", "riverTravel", "heartlandAdvantage", "cityCount", "cityPull",
		"worldPopulation", "roadDensity", "cultureCount", "cultureBarrier", "naturalBorders", "resourcePull", "seaRoutes", "edits"}
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	l, level := landOf(in, p)
	s := settingsFrom(p)
	s.count = min(s.count, world.MaxCountries)

	caps, seats, cities, placed, spacingKm := townsPlaced(l, s)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	hearths := growCultures(l, s)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.2, "cultures spread, capitals and cities placed")
	// The map follows from the world and the hand edits alone; the seed only
	// chooses the names.
	out, speech := assemble(l, s, caps, seats, cities, hearths, spacingKm, level, r)
	markPlaced(out, placed)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.7, "borders drawn")
	furnish(l, s, out, speech)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(1, "done")
	return out, nil
}

// landOf reads the stage's inputs into the land it works on, and gives the
// level of its grid.
func landOf(in pipeline.Inputs, p pipeline.Params) (*land, int) {
	dr := in.Get("drift").(*world.Drift)
	er := in.Get("erosion").(*world.Erosion)
	hy := in.Get("hydrology").(*world.Hydrology)
	bi := in.Get("biomes").(*world.Biomes)
	hb := in.Get("habitability").(*world.Habitability)
	rs := in.Get("resources").(*world.Resources)
	g := grid.Get(er.Level)
	l := &land{g: g, km: p.RadiusKm(), height: make([]float32, g.N), water: make([]bool, g.N), scored: make([]bool, g.N),
		score: hb.Score, receiver: hy.Receiver, discharge: hy.Discharge,
		lake: make([]bool, g.N), desert: make([]bool, g.N), rel: make([]float32, g.N), volcano: make([]uint8, g.N)}
	// Volcanoes stand where the drift built arcs and hotspots, on its coarser grid.
	tect := grid.Get(dr.Level)
	// A custom biome table may name its deserts anything, or have none.
	var isDesert [256]bool
	for _, b := range bi.Table {
		if b.ID >= 0 && b.ID < len(isDesert) {
			isDesert[b.ID] = strings.Contains(strings.ToLower(b.Name), "desert")
		}
	}
	for i := 0; i < g.N; i++ {
		l.lake[i] = er.Ocean[i] == 0 && hy.Lake[i] != 0
		l.water[i] = er.Ocean[i] != 0 || l.lake[i]
		l.scored[i] = world.Scored(hb.Limit[i])
		l.rel[i] = er.Elevation[i] - er.SeaLevel
		if !l.water[i] {
			l.height[i] = max(l.rel[i], 0)
			l.desert[i] = isDesert[bi.Biome[i]]
			at := int32(i)
			if i >= tect.N {
				at = tect.Nearest(g.Pos[i])
			}
			if o := dr.Orogeny[at]; o == world.OroAndean || o == world.OroIslandArc || o == world.OroHotspot {
				l.volcano[i] = o
			}
		}
	}
	if len(rs.Ore) == g.N {
		l.ore, l.coal, l.salt, l.soil, l.sites = rs.Ore, rs.Coal, rs.Salt, rs.Soil, rs.Sites
	}
	return l, er.Level
}
