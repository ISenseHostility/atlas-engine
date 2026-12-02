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
// from: bumping it renames every country and city of every seed. People, roads
// and place names were added without a bump for that reason; the stage's key
// changed anyway, through its new settings and its new dependency.
func (Stage) Version() int   { return 3 }
func (Stage) Deps() []string { return []string{"erosion", "hydrology", "biomes", "habitability"} }
func (Stage) ParamKeys() []string {
	return []string{"countryCount", "capitalSpread", "wilderness", "mountainBarrier", "riverBarrier",
		"seaReach", "wastelandBarrier", "riverTravel", "heartlandAdvantage", "cityCount", "cityPull",
		"worldPopulation", "roadDensity"}
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	er := in.Get("erosion").(*world.Erosion)
	hy := in.Get("hydrology").(*world.Hydrology)
	bi := in.Get("biomes").(*world.Biomes)
	hb := in.Get("habitability").(*world.Habitability)
	g := grid.Get(er.Level)
	l := &land{g: g, height: make([]float32, g.N), water: make([]bool, g.N), scored: make([]bool, g.N),
		score: hb.Score, receiver: hy.Receiver, discharge: hy.Discharge,
		lake: make([]bool, g.N), desert: make([]bool, g.N)}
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
		if !l.water[i] {
			l.height[i] = max(er.Elevation[i]-er.SeaLevel, 0)
			l.desert[i] = isDesert[bi.Biome[i]]
		}
	}
	s := settingsFrom(p)
	s.count = min(s.count, world.MaxCountries)

	caps, spacingKm := pickCapitals(l, s)
	cities := pickCities(l, s, caps)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.2, "capitals and cities placed")
	// The map follows from the world alone; the seed only chooses the names.
	out, speech := assemble(l, s, caps, cities, spacingKm, er.Level, r)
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
