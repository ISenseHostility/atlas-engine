// Package stagetest runs the real pipeline on a small world for tests.
package stagetest

import (
	"context"
	"sync"
	"testing"

	"planet/internal/pipeline"
	"planet/internal/stages"
)

var (
	once   sync.Once
	runner *pipeline.Runner
)

// Runner is one shared runner (and cache) per test binary.
func Runner() *pipeline.Runner {
	once.Do(func() {
		runner = pipeline.NewRunner(stages.New(), pipeline.NewCache(4<<30), 2, nil)
	})
	return runner
}

// Small is the default recipe on coarse grids, quick enough for unit tests.
func Small() pipeline.Params {
	p := pipeline.Defaults()
	p.TectonicLevel = 5
	p.SurfaceLevel = 6
	p.DriftSteps = 60
	p.SnapshotInterval = 20
	return p
}

// Run computes a recipe through a stage and returns every cached output by
// stage name.
func Run(t testing.TB, p pipeline.Params, through string) map[string]pipeline.Output {
	t.Helper()
	r := Runner()
	if _, err := r.Compute(context.Background(), p, through); err != nil {
		t.Fatalf("pipeline through %s: %v", through, err)
	}
	out := map[string]pipeline.Output{}
	for name, key := range r.Pipeline().Keys(p) {
		if e, ok := r.Cache().Get(key); ok {
			out[name] = e.Out
		}
	}
	return out
}
