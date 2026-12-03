// Package pipeline runs the generation stages. Every stage is a pure
// function of (its own params, its upstream outputs, its seed); that one rule
// gives both reproducibility and the cache.
package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
)

// Output is what a stage produces. It must be immutable once returned.
type Output interface {
	SizeBytes() int64
	// HashTo writes the output's data in a fixed order, for golden tests.
	HashTo(w io.Writer)
}

// Inputs hands a stage its upstream outputs.
type Inputs struct {
	out map[string]Output
	// Frame, when set, receives live snapshots (the drift timeline).
	Frame func(n int, myr float64, frame any)
}

// NewInputs builds Inputs from a name → output map.
func NewInputs(out map[string]Output) Inputs { return Inputs{out: out} }

// Get returns the output of an upstream stage listed in Deps.
func (in Inputs) Get(stage string) Output {
	o, ok := in.out[stage]
	if !ok {
		panic(fmt.Sprintf("pipeline: stage reads %q without declaring it in Deps", stage))
	}
	return o
}

type Stage interface {
	Name() string
	Version() int        // bump when the code changes
	Deps() []string      // upstream stage names
	ParamKeys() []string // only these go into the cache key
	Run(ctx context.Context, in Inputs, p Params, rng *rand.Rand,
		progress func(frac float64, msg string)) (Output, error)
}

// KeyExtra is implemented by stages whose key depends on something outside
// Params (the biome table file).
type KeyExtra interface {
	KeyExtra(p Params) string
}

// Pipeline is the ordered list of stages.
type Pipeline struct {
	stages []Stage
	byName map[string]Stage
}

// New builds a pipeline; stages must be listed after their dependencies.
func New(stages ...Stage) *Pipeline {
	pl := &Pipeline{stages: stages, byName: map[string]Stage{}}
	for _, s := range stages {
		for _, d := range s.Deps() {
			if _, ok := pl.byName[d]; !ok {
				panic(fmt.Sprintf("pipeline: %s depends on %s, which is not listed before it", s.Name(), d))
			}
		}
		pl.byName[s.Name()] = s
	}
	return pl
}

// Order returns stage names in run order.
func (pl *Pipeline) Order() []string {
	out := make([]string, len(pl.stages))
	for i, s := range pl.stages {
		out[i] = s.Name()
	}
	return out
}

// Ancestors is every stage a stage reads, directly or through others.
func (pl *Pipeline) Ancestors(name string) map[string]bool {
	out := map[string]bool{}
	var visit func(string)
	visit = func(n string) {
		s, ok := pl.byName[n]
		if !ok {
			return
		}
		for _, d := range s.Deps() {
			if !out[d] {
				out[d] = true
				visit(d)
			}
		}
	}
	visit(name)
	return out
}

// Stage looks a stage up by name.
func (pl *Pipeline) Stage(name string) (Stage, bool) {
	s, ok := pl.byName[name]
	return s, ok
}

// Keys computes every stage key:
// SHA-256(name, version, canonical JSON of the stage's own params, upstream keys).
func (pl *Pipeline) Keys(p Params) map[string]string {
	all := p.keyMap()
	keys := make(map[string]string, len(pl.stages))
	for _, s := range pl.stages {
		own := map[string]any{}
		for _, k := range s.ParamKeys() {
			v, ok := all[k]
			if !ok {
				panic(fmt.Sprintf("pipeline: stage %s lists unknown param %q", s.Name(), k))
			}
			own[k] = v
		}
		canon, _ := json.Marshal(own) // map keys are emitted sorted
		h := sha256.New()
		fmt.Fprintf(h, "%s\x00%d\x00%s\x00", s.Name(), s.Version(), canon)
		for _, d := range s.Deps() {
			fmt.Fprintf(h, "%s\x00", keys[d])
		}
		if x, ok := s.(KeyExtra); ok {
			fmt.Fprintf(h, "extra\x00%s\x00", x.KeyExtra(p))
		}
		keys[s.Name()] = hex.EncodeToString(h.Sum(nil))
	}
	return keys
}
