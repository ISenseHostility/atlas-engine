package region

import (
	"fmt"

	"planet/internal/folk"
	"planet/internal/pipeline"
	"planet/internal/stages/biomes"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// Stages are the stages a region is cut from. Countries and what follows
// them are optional.
var Stages = []string{"erosion", "climate", "hydrology", "biomes", "countries", "trade", "history", "faiths", "chronicle"}

// Assemble gathers the finished world of a recipe. get returns a stage's
// output, or nil when it cannot.
func Assemble(p pipeline.Params, get func(stage string) pipeline.Output) (World, error) {
	w := World{MasterSeed: p.MasterSeed(), RadiusKm: p.RadiusKm()}
	w.Erosion, _ = get("erosion").(*world.Erosion)
	w.Climate, _ = get("climate").(*world.Climate)
	w.Hydrology, _ = get("hydrology").(*world.Hydrology)
	w.Biomes, _ = get("biomes").(*world.Biomes)
	if w.Erosion == nil || w.Climate == nil || w.Hydrology == nil || w.Biomes == nil {
		return w, fmt.Errorf("this world's climate, rivers and biomes are needed for a region; generate it first")
	}
	table, err := biomes.ParseTable(biomes.TableFor(p))
	if err != nil {
		return w, err
	}
	w.Table = table
	w.Countries, _ = get("countries").(*world.Countries)
	if w.Countries != nil {
		w.Trade, _ = get("trade").(*world.Trade)
		// The chronicle reads the history: one without the other tells nothing.
		w.History, _ = get("history").(*world.History)
		w.Chronicle, _ = get("chronicle").(*world.Chronicle)
		if w.History == nil || w.Chronicle == nil || len(w.Chronicle.Towns) != len(w.History.Provinces) {
			w.History, w.Chronicle = nil, nil
		}
		if w.History != nil {
			if fa, _ := get("faiths").(*world.Faiths); fa != nil && len(fa.Province) == len(w.History.Province) {
				w.Faiths = fa
			}
		}
		if p.FantasyRaces != 0 {
			if hab := wildlife.HabitatMap(w.Biomes, w.Erosion, w.Climate); hab != nil {
				for _, f := range folk.Assign(folk.Input{Seed: p.MasterSeed(), Countries: w.Countries, Habitat: hab, Made: p.MadeRaces != 0}) {
					w.Races = append(w.Races, f.Race)
				}
			}
		}
	}
	return w, nil
}
