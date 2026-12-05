// Package stages wires the generation stages into one pipeline.
package stages

import (
	"planet/internal/pipeline"
	"planet/internal/stages/biomes"
	"planet/internal/stages/chronicle"
	"planet/internal/stages/climate"
	"planet/internal/stages/countries"
	"planet/internal/stages/drift"
	"planet/internal/stages/erosion"
	"planet/internal/stages/faiths"
	"planet/internal/stages/habitability"
	"planet/internal/stages/history"
	"planet/internal/stages/hydrology"
	"planet/internal/stages/nature"
	"planet/internal/stages/plates"
	"planet/internal/stages/resources"
	"planet/internal/stages/sealevel"
	"planet/internal/stages/supercontinent"
	"planet/internal/stages/surface"
	"planet/internal/stages/trade"
)

// Final is the last stage of a full generation: the trade as the diplomacy
// of the chronicle lets it run.
const Final = "trade"

// New returns the pipeline in run order.
func New() *pipeline.Pipeline {
	return pipeline.New(
		supercontinent.Stage{},
		plates.Stage{},
		drift.Stage{},
		surface.Stage{},
		sealevel.Stage{},
		climate.Stage{First: true},
		erosion.Stage{},
		climate.Stage{},
		hydrology.Stage{},
		biomes.Stage{},
		habitability.Stage{},
		resources.Stage{},
		countries.Stage{},
		nature.Stage{},
		// The trade of open borders: the history and the diplomacy read it.
		trade.Stage{First: true},
		history.Stage{},
		faiths.Stage{},
		chronicle.Stage{},
		// And the trade of today, which reads the diplomacy back.
		trade.Stage{},
	)
}
