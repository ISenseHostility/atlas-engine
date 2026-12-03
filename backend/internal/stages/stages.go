// Package stages wires the generation stages into one pipeline.
package stages

import (
	"planet/internal/pipeline"
	"planet/internal/stages/biomes"
	"planet/internal/stages/climate"
	"planet/internal/stages/countries"
	"planet/internal/stages/drift"
	"planet/internal/stages/erosion"
	"planet/internal/stages/habitability"
	"planet/internal/stages/history"
	"planet/internal/stages/hydrology"
	"planet/internal/stages/plates"
	"planet/internal/stages/resources"
	"planet/internal/stages/sealevel"
	"planet/internal/stages/supercontinent"
	"planet/internal/stages/surface"
)

// Final is the last stage of a full generation.
const Final = "history"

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
		history.Stage{},
	)
}
