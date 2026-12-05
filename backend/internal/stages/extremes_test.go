package stages_test

import (
	"context"
	"math"
	"testing"
	"time"

	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// Every setting at the edge of its allowed range must still produce a whole,
// finite world: no panics, no hangs, no NaNs.
func TestExtremeSettingsStillProduceAWorld(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: runs the whole pipeline once per case")
	}
	cases := map[string]func(p *pipeline.Params){
		"almost no land":       func(p *pipeline.Params) { p.LandPct = 5 },
		"almost all land":      func(p *pipeline.Params) { p.LandPct = 95 },
		"crust lock at max":    func(p *pipeline.Params) { p.ContinentalLock = 95; p.LandPct = 20 },
		"one plate of each":    func(p *pipeline.Params) { p.ContinentalPlates, p.OceanicPlates = 1, 1 },
		"forty plates":         func(p *pipeline.Params) { p.ContinentalPlates, p.OceanicPlates = 20, 20 },
		"twelve cratons":       func(p *pipeline.Params) { p.CratonCount = 12; p.CoastRoughness = 1 },
		"smooth coast":         func(p *pipeline.Params) { p.CoastRoughness = 0; p.RiftWiggle = 0 },
		"one drift step":       func(p *pipeline.Params) { p.DriftSteps = 1; p.SnapshotInterval = 50 },
		"fast plates":          func(p *pipeline.Params) { p.SpeedMin, p.SpeedMax = 15, 15; p.MyrPerStep = 10; p.DriftSteps = 12 },
		"no plumes":            func(p *pipeline.Params) { p.Hotspots = 0 },
		"strong tectonics":     func(p *pipeline.Params) { p.SubductionStrength, p.CollisionStrength, p.DriftErosion = 3, 3, 0 },
		"no tectonic uplift":   func(p *pipeline.Params) { p.SubductionStrength, p.CollisionStrength, p.DriftErosion = 0, 0, 5 },
		"flat detail":          func(p *pipeline.Params) { p.DetailAmplitude = 0; p.DetailOctaves = 1; p.CoastDetail = 0 },
		"rough detail":         func(p *pipeline.Params) { p.DetailAmplitude = 3; p.DetailOctaves = 10; p.CoastDetail = 1 },
		"no tilt, dim star":    func(p *pipeline.Params) { p.AxialTilt = 0; p.StarStrength = 0.7; p.Monsoon = 0 },
		"steep tilt, hot star": func(p *pipeline.Params) { p.AxialTilt = 60; p.StarStrength = 1.3; p.Monsoon = 2 },
		"heavy erosion": func(p *pipeline.Params) {
			p.ErosionIterations = 60
			p.Erodibility = 5
			p.TalusAngle = 1
			p.ErosionM = 0.7
		},
		"rivers at the limits": func(p *pipeline.Params) { p.RiverThreshold = 20; p.LakeEvaporation = 5 },
		"no small rivers":      func(p *pipeline.Params) { p.RiverThreshold = 5000; p.LakeEvaporation = 0 },
	}
	finite := func(name string, f []float32) {
		t.Helper()
		for i, v := range f {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatalf("%s is not finite at cell %d", name, i)
			}
		}
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			p := stagetest.Small()
			p.DriftSteps = 30
			edit(&p)
			if n := pipeline.Normalize(p); n.LandPct != p.LandPct || n.DriftSteps != p.DriftSteps || n.SpeedMax != p.SpeedMax {
				t.Fatalf("case is outside the allowed ranges")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			r := pipeline.NewRunner(stages.New(), pipeline.NewCache(1<<30), 1, nil)
			if err := computeAll(ctx, r, p); err != nil {
				t.Fatalf("pipeline failed: %v", err)
			}
			keys := r.Pipeline().Keys(p)
			all := map[string]pipeline.Output{}
			for name, key := range keys {
				if e, ok := r.Cache().Get(key); ok {
					all[name] = e.Out
				}
			}
			checkResources(t, all, p.RadiusKm())
			get := func(stage string) pipeline.Output {
				e, ok := r.Cache().Get(keys[stage])
				if !ok {
					t.Fatalf("stage %s missing", stage)
				}
				return e.Out
			}
			er := get("erosion").(*world.Erosion)
			cl := get("climate").(*world.Climate)
			hy := get("hydrology").(*world.Hydrology)
			finite("drift elevation", get("drift").(*world.Drift).Elevation)
			finite("eroded elevation", er.Elevation)
			finite("temperature", cl.TempA)
			finite("temperature", cl.TempB)
			finite("precipitation", cl.PrecipA)
			finite("precipitation", cl.PrecipB)
			finite("wind", cl.WindA[0])
			finite("current", cl.Current[1])
			finite("discharge", hy.Discharge)
			// A sea shut in by land (a young rift, say) floods all at once
			// when the level reaches its sill, so the fit lands near the
			// target, not on it.
			if math.Abs(er.LandFrac-p.LandPct/100) > 0.006 {
				t.Fatalf("land fraction %v, want %v", er.LandFrac, p.LandPct/100)
			}
			if hy.Stats.Undrained != 0 {
				t.Fatalf("%d undrained cells", hy.Stats.Undrained)
			}
		})
	}
}
