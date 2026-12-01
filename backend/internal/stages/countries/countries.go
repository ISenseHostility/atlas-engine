package countries

import (
	"context"
	"math/rand/v2"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string   { return "countries" }
func (Stage) Version() int   { return 3 }
func (Stage) Deps() []string { return []string{"erosion", "hydrology", "habitability"} }
func (Stage) ParamKeys() []string {
	return []string{"countryCount", "capitalSpread", "wilderness", "mountainBarrier", "riverBarrier",
		"seaReach", "wastelandBarrier", "riverTravel", "heartlandAdvantage", "cityCount", "cityPull"}
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	er := in.Get("erosion").(*world.Erosion)
	hy := in.Get("hydrology").(*world.Hydrology)
	hb := in.Get("habitability").(*world.Habitability)
	g := grid.Get(er.Level)
	l := &land{g: g, height: make([]float32, g.N), water: make([]bool, g.N), scored: make([]bool, g.N),
		score: hb.Score, receiver: hy.Receiver, discharge: hy.Discharge}
	for i := 0; i < g.N; i++ {
		l.water[i] = er.Ocean[i] != 0 || hy.Lake[i] != 0
		l.scored[i] = world.Scored(hb.Limit[i])
		if !l.water[i] {
			l.height[i] = max(er.Elevation[i]-er.SeaLevel, 0)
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
	out := assemble(l, s, caps, cities, spacingKm, er.Level, r)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(1, "done")
	return out, nil
}
