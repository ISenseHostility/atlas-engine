// Package sealevel is stage 5: pick the sea level by percentile so the land
// share is exact, and precompute what the current solve needs from the mask.
// With the sea level held, land % was met at the start of the drift instead,
// and the level found then stays.
package sealevel

import (
	"context"
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages/climate"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string        { return "sealevel" }
func (Stage) Version() int        { return 2 }
func (Stage) Deps() []string      { return []string{"plates", "surface"} }
func (Stage) ParamKeys() []string { return []string{"landPct", "holdSeaLevel"} }

const (
	// A hollow below sea level is part of the ocean when it holds deep sea
	// floor, or is big enough to be a sea in its own right. Anything else
	// is a basin on land, like the Caspian, the Dead Sea or the Qattara
	// Depression: the climate decides whether it holds a lake.
	deepSea  = 2000.0 // m below sea level
	seaShare = 0.01   // of the sphere
)

// Fit returns the sea level that leaves landPct percent of the area above
// water, the ocean mask and the land fraction achieved. Basins below sea
// level that the ocean does not reach count as land, so the level is found
// by bisection rather than read off as a percentile.
func Fit(g *grid.Grid, elev []float32, landPct float64) (float32, []uint8, float64) {
	idx := make([]int32, len(elev))
	for i := range idx {
		idx[i] = int32(i)
	}
	sort.Slice(idx, func(a, b int) bool {
		fa, fb := elev[idx[a]], elev[idx[b]]
		if fa != fb {
			return fa < fb
		}
		return idx[a] < idx[b]
	})
	// level(k) is the sea level that puts the k lowest cells below it.
	level := func(k int) float32 {
		switch {
		case k <= 0:
			return elev[idx[0]]
		case k >= len(idx):
			return elev[idx[len(idx)-1]] + 1
		}
		lo, hi := elev[idx[k-1]], elev[idx[k]]
		if v := lo + (hi-lo)/2; v > lo {
			return v
		}
		return hi
	}
	target := landPct / 100
	// The land fraction only falls as the sea rises: the cells under water
	// only grow, and a hollow, once part of the ocean, stays part of it.
	// The percentile is the lowest the sea can be, since every cell below it
	// would have to be ocean.
	sea0, _ := world.Percentile(elev, g.Area, 1-target)
	lo := sort.Search(len(idx), func(k int) bool { return elev[idx[k]] >= sea0 })
	hi := len(idx)
	for lo < hi {
		mid := (lo + hi) / 2
		if _, land := Mask(g, elev, level(mid)); land <= target {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	// lo is the first cut at or below the target; the one before it may sit
	// closer.
	sea := level(lo)
	ocean, land := Mask(g, elev, sea)
	if lo > 0 {
		if s := level(lo - 1); s != sea {
			if o, l := Mask(g, elev, s); math.Abs(l-target) < math.Abs(land-target) {
				sea, ocean, land = s, o, l
			}
		}
	}
	return sea, ocean, land
}

// Held is the sea level for a world whose land % only holds at the start:
// the level that leaves landPct percent of the planet above water just as
// the supercontinent breaks into plates. The drift, the surface and erosion
// keep it, so whatever they raise or wear down moves the coast instead.
func Held(pl *world.Plates, landPct float64) float32 {
	sea, _, _ := Fit(grid.Get(pl.Level), pl.Elevation, landPct)
	return sea
}

// Mask returns the ocean mask for a given sea level and the land fraction it
// leaves. The ocean is the ground below sea level that is joined to deep sea
// floor (or to the lowest point on the planet), and any other hollow below
// sea level big enough to be a sea; the rest stays land.
func Mask(g *grid.Grid, elev []float32, sea float32) ([]uint8, float64) {
	n := g.N
	ocean := make([]uint8, n)
	below := func(i int32) bool { return elev[i] < sea }
	var stack []int32
	lowest := int32(0)
	for i := range elev {
		if elev[i] < elev[lowest] {
			lowest = int32(i)
		}
		if float64(elev[i]) < float64(sea)-deepSea {
			ocean[i] = 1
			stack = append(stack, int32(i))
		}
	}
	if below(lowest) && ocean[lowest] == 0 {
		ocean[lowest] = 1
		stack = append(stack, lowest)
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, j := range g.Neighbors(int(i)) {
			if ocean[j] == 0 && below(j) {
				ocean[j] = 1
				stack = append(stack, j)
			}
		}
	}
	// The hollows left over: a big one is a sea.
	seen := make([]bool, n)
	var part []int32
	for s := range elev {
		if ocean[s] != 0 || seen[s] || !below(int32(s)) {
			continue
		}
		part = append(part[:0], int32(s))
		seen[s] = true
		area := 0.0
		for k := 0; k < len(part); k++ {
			i := part[k]
			area += float64(g.Area[i])
			for _, j := range g.Neighbors(int(i)) {
				if !seen[j] && ocean[j] == 0 && below(j) {
					seen[j] = true
					part = append(part, j)
				}
			}
		}
		if area >= seaShare*4*math.Pi {
			for _, i := range part {
				ocean[i] = 1
			}
		}
	}
	land := 0.0
	for i, o := range ocean {
		if o == 0 {
			land += float64(g.Area[i])
		}
	}
	return ocean, land / (4 * math.Pi)
}

func (Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, _ *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	sf := in.Get("surface").(*world.Surface)
	g := grid.Get(sf.Level)
	var sea float32
	var ocean []uint8
	var land float64
	if p.HoldSeaLevel != 0 && p.Sketch == "" {
		sea = Held(in.Get("plates").(*world.Plates), p.LandPct)
		ocean, land = Mask(g, sf.Elevation, sea)
		progress(0.3, "sea level held from the start")
	} else {
		// A drawn sketch sets the land share itself.
		sea, ocean, land = Fit(g, sf.Elevation, p.LandTarget())
		progress(0.3, "sea level fitted")
	}
	out := &world.SeaLevel{Level: sf.Level, SeaLevel: sea, Ocean: ocean, LandFrac: land,
		Basis: climate.BuildBasis(sf.Level, ocean)}
	progress(1, "done")
	return out, ctx.Err()
}
