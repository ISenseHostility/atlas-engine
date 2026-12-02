// Package biomes is stage 10: a small rules engine that classifies every
// cell from a JSON threshold table. The table can be tuned without touching
// code, and its hash is part of the stage's cache key.
package biomes

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sync"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/hydro"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/world"
)

//go:embed biomes.json
var builtin []byte

var (
	mu       sync.RWMutex
	override []byte
)

// DefaultTable returns the table used when a recipe carries none: the
// built-in file, or the one the server was started with.
func DefaultTable() []byte {
	mu.RLock()
	defer mu.RUnlock()
	if override != nil {
		return override
	}
	return builtin
}

// SetDefaultTable replaces the built-in table (the server's -biomes flag).
func SetDefaultTable(raw []byte) error {
	if _, err := ParseTable(raw); err != nil {
		return err
	}
	mu.Lock()
	override = raw
	mu.Unlock()
	return nil
}

// Variables a rule may test, in the order they are evaluated per cell.
var variables = []string{"ocean", "lake", "depth", "elevation", "tWarm", "tCold", "tMean",
	"pAnnual", "pWarm", "pCold", "pDry", "pDryFrac", "pWarmColdRatio", "aridity", "slope", "discharge", "wet", "ice"}

type condition struct {
	Var   string  `json:"var"`
	Op    string  `json:"op"`
	Value float64 `json:"value"`
	idx   int
}

type rule struct {
	ID    int         `json:"id"`
	Name  string      `json:"name"`
	Color string      `json:"color"`
	When  []condition `json:"when"`
}

// Table is a parsed biome table.
type Table struct {
	Version int    `json:"version"`
	Biomes  []rule `json:"biomes"`
}

// ParseTable validates a table: known variables and operators, ids 0…255,
// and a final catch-all so every cell gets a biome.
func ParseTable(raw []byte) (*Table, error) {
	var t Table
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("biome table: %w", err)
	}
	if t.Version != 1 {
		return nil, fmt.Errorf("biome table: unsupported version %d", t.Version)
	}
	if len(t.Biomes) == 0 || len(t.Biomes) > 256 {
		return nil, fmt.Errorf("biome table: need between 1 and 256 rules")
	}
	index := map[string]int{}
	for i, v := range variables {
		index[v] = i
	}
	for r := range t.Biomes {
		b := &t.Biomes[r]
		if b.ID < 0 || b.ID > 255 {
			return nil, fmt.Errorf("biome %q: id %d is outside 0…255", b.Name, b.ID)
		}
		var cr, cg, cb int
		if n, _ := fmt.Sscanf(b.Color, "#%02x%02x%02x", &cr, &cg, &cb); n != 3 || len(b.Color) != 7 {
			return nil, fmt.Errorf("biome %q: color %q must look like #rrggbb", b.Name, b.Color)
		}
		for c := range b.When {
			cond := &b.When[c]
			i, ok := index[cond.Var]
			if !ok {
				return nil, fmt.Errorf("biome %q: unknown variable %q", b.Name, cond.Var)
			}
			cond.idx = i
			switch cond.Op {
			case "<", "<=", ">", ">=", "==", "!=":
			default:
				return nil, fmt.Errorf("biome %q: unknown operator %q", b.Name, cond.Op)
			}
		}
	}
	if len(t.Biomes[len(t.Biomes)-1].When) != 0 {
		return nil, fmt.Errorf("biome table: the last rule must have an empty `when` so every cell matches something")
	}
	return &t, nil
}

func (c *condition) holds(v float64) bool {
	switch c.Op {
	case "<":
		return v < c.Value
	case "<=":
		return v <= c.Value
	case ">":
		return v > c.Value
	case ">=":
		return v >= c.Value
	case "==":
		return v == c.Value
	default:
		return v != c.Value
	}
}

func (t *Table) classify(vars *[18]float64) uint8 {
	for r := range t.Biomes {
		b := &t.Biomes[r]
		ok := true
		for c := range b.When {
			if !b.When[c].holds(vars[b.When[c].idx]) {
				ok = false
				break
			}
		}
		if ok {
			return uint8(b.ID)
		}
	}
	return uint8(t.Biomes[len(t.Biomes)-1].ID)
}

// Defs lists the distinct biomes of a table for the UI.
func (t *Table) Defs() []world.BiomeDef {
	seen := map[int]bool{}
	var out []world.BiomeDef
	for _, b := range t.Biomes {
		if !seen[b.ID] {
			seen[b.ID] = true
			out = append(out, world.BiomeDef{ID: b.ID, Name: b.Name, Color: b.Color})
		}
	}
	return out
}

type Stage struct{}

func (Stage) Name() string        { return "biomes" }
func (Stage) Version() int        { return 2 }
func (Stage) Deps() []string      { return []string{"erosion", "climate", "hydrology"} }
func (Stage) ParamKeys() []string { return []string{"biomeTable"} }

func tableFor(p pipeline.Params) []byte {
	if len(p.BiomeTable) > 0 {
		return p.BiomeTable
	}
	return DefaultTable()
}

// KeyExtra puts the hash of the table in use into the cache key.
func (Stage) KeyExtra(p pipeline.Params) string {
	sum := sha256.Sum256(tableFor(p))
	return hex.EncodeToString(sum[:])
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	table, err := ParseTable(tableFor(p))
	if err != nil {
		return nil, err
	}
	er := in.Get("erosion").(*world.Erosion)
	cl := in.Get("climate").(*world.Climate)
	hy := in.Get("hydrology").(*world.Hydrology)
	g := grid.Get(er.Level)
	sea := float64(er.SeaLevel)
	const metresPerKm = geo.EarthRadiusKm // gradient is per radian: ÷ radius in km gives m/km

	out := &world.Biomes{Level: er.Level, Biome: make([]uint8, g.N), Table: table.Defs(), Share: make([]float64, 256)}
	par.For(g.N, func(lo, hi int) {
		var v [18]float64
		for i := lo; i < hi; i++ {
			ta, tb := float64(cl.TempA[i]), float64(cl.TempB[i])
			pa, pb := float64(cl.PrecipA[i]), float64(cl.PrecipB[i])
			tWarm, tCold, pWarm, pCold := ta, tb, pa, pb
			if tb > ta {
				tWarm, tCold, pWarm, pCold = tb, ta, pb, pa
			}
			tMean, pAnn := 0.5*(ta+tb), pa+pb
			e := float64(er.Elevation[i]) - sea
			// Köppen dryness threshold: hot regions need more rain to count as wet.
			pth := 20*tMean + 140
			if pAnn > 0 {
				switch {
				case pWarm >= 0.7*pAnn:
					pth = 20*tMean + 280
				case pCold >= 0.7*pAnn:
					pth = 20 * tMean
				}
			}
			aridity := 99.0
			if pth > 0 {
				aridity = pAnn / pth
			}
			dryFrac, ratio := 0.5, 1.0
			if pAnn > 0 {
				dryFrac = math.Min(pa, pb) / pAnn
			}
			if pCold > 0 {
				ratio = pWarm / pCold
			} else if pWarm > 0 {
				ratio = 99
			}
			wet := 0.0
			if pAnn > hydro.PET(tMean) {
				wet = 1
			}
			ice := 0.0
			if len(cl.Ice) == g.N {
				ice = float64(cl.Ice[i])
			}
			v = [18]float64{float64(er.Ocean[i]), float64(hy.Lake[i]), math.Max(0, -e), math.Max(0, e),
				tWarm, tCold, tMean, pAnn, pWarm, pCold, math.Min(pa, pb), dryFrac, ratio, aridity,
				g.Gradient(er.Elevation, i).Len() / metresPerKm, float64(hy.Discharge[i]), wet, ice}
			out.Biome[i] = table.classify(&v)
		}
	})
	for i, b := range out.Biome {
		out.Share[b] += float64(g.Area[i]) / (4 * math.Pi)
	}
	progress(1, "done")
	return out, ctx.Err()
}
