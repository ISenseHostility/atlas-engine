package erosion

import (
	"math"

	"planet/internal/grid"
	"planet/internal/noise"
	"planet/internal/par"
	"planet/internal/rng"
	"planet/internal/world"
)

// How easily each kind of bedrock wears, relative to 1. The tectonic history
// says what lies where: the old cores of continents are hard crystalline
// rock, mountain belts are hard but broken up, the younger parts of a
// continent carry soft sedimentary cover, and volcanic rock sits in between.
const (
	rockShield   = 0.55
	rockOrogen   = 0.75
	rockVolcanic = 1.1
	rockRift     = 1.3
	rockPlatform = 1.4

	shieldFrom, shieldFull = 0.45, 0.85 // share of the oldest continental age
	rockPatchFreq          = 9.0        // patches a few hundred km across
	rockPatchSpread        = 0.5        // patches vary the rock by e^±this
)

// rockErodibility returns the erodibility multiplier per surface cell. Rock
// type is read from the tectonic grid and broken into patches by noise, so
// neighbouring valleys do not all cut at the same rate: hard beds are left
// standing as ridges and scarps.
func rockErodibility(g *grid.Grid, dr *world.Drift, seed uint64) []float64 {
	gt := grid.Get(dr.Level)
	oldest := float32(1)
	for c, a := range dr.Age {
		if dr.Crust[c] == world.Continental {
			oldest = max(oldest, a)
		}
	}
	kind := make([]float64, gt.N)
	for c := range kind {
		switch {
		case dr.Orogeny[c] == world.OroAndean || dr.Orogeny[c] == world.OroCollision:
			kind[c] = rockOrogen
		case dr.Orogeny[c] == world.OroRift:
			kind[c] = rockRift
		case dr.Crust[c] == world.Oceanic:
			kind[c] = rockVolcanic
		default:
			old := smoothstep(shieldFrom, shieldFull, float64(dr.Age[c]/oldest))
			kind[c] = rockPlatform + old*(rockShield-rockPlatform)
		}
	}
	patch := noise.New(rng.Derive(seed, "erosion/rock"))
	warp := noise.New(rng.Derive(seed, "erosion/rockwarp"))
	out := make([]float64, g.N)
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			pos := g.Pos[i]
			// Bend the boundaries so they do not follow the tectonic triangles.
			t, w := gt.Locate(warp.Warp(pos, 6, 0.6*gt.Spacing))
			v := gt.Tris[t]
			k := kind[v[0]]*w[0] + kind[v[1]]*w[1] + kind[v[2]]*w[2]
			out[i] = k * math.Exp(rockPatchSpread*patch.FBM(pos, rockPatchFreq, 4, 2, 0.5))
		}
	})
	return out
}
