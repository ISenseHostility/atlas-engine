package region

import (
	"fmt"

	"planet/internal/pipeline"
	"planet/internal/stages/biomes"
	"planet/internal/world"
)

// Stages are the stages a region is cut from. Countries is optional.
var Stages = []string{"erosion", "climate", "hydrology", "biomes", "countries", "trade"}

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
	}
	return w, nil
}
