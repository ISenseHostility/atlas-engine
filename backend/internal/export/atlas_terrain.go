package export

import (
	"math"
	"strings"

	"planet/internal/grid"
)

// terrain is what a printed map draws a place as: the classes of an atlas
// or a hex map, coarser than the biomes.
type terrain uint8

const (
	terWater terrain = iota
	terShelf
	terLake
	terIce
	terMountain
	terHills
	terForest
	terConifer
	terJungle
	terSwamp
	terDesert
	terGrass
	terTundra
	terrainCount
)

// terrainNames are the names the hex map's key gives the classes.
var terrainNames = [terrainCount]string{"Deep sea", "Shallow sea", "Lake", "Ice", "Mountains", "Hills", "Forest", "Pine forest", "Jungle", "Marsh", "Desert", "Grassland", "Tundra"}

// isLand reports whether a class is dry land.
func (t terrain) isLand() bool { return t >= terIce }

// biomeTerrain reads a class from a biome's name, so a custom biome table
// still prints sensibly.
func biomeTerrain(name string) terrain {
	n := strings.ToLower(name)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(n, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("ice sheet", "glacier", "icecap", "ice cap"):
		return terIce
	case has("sea ice", "ocean", "shelf"):
		return terWater
	case has("lake"):
		return terLake
	case has("tundra", "alpine", "polar"): // before the pines: "alpine" holds "pine"
		return terTundra
	case has("tropical rainforest", "jungle"):
		return terJungle
	case has("boreal", "taiga", "conifer", "pine"):
		return terConifer
	case has("forest", "woodland"):
		return terForest
	case has("wetland", "swamp", "marsh", "bog", "mangrove", "fen"):
		return terSwamp
	case has("desert", "dune", "barren"):
		return terDesert
	}
	return terGrass
}

// Relief thresholds: height above the sea in m, and the steepest drop to a
// neighbour in m per km.
const (
	mountainHeight      = 1700.0
	mountainLowHeight   = 800.0
	mountainSlope       = 20.0
	hillsHeight         = 950.0
	hillsLowHeight      = 300.0
	hillsSlope          = 8.0
	shelfDepth          = 250.0
	mountainHeightScale = 4000.0 // how much taller a glyph grows from mountainLowHeight up
)

// terrains gives every cell its class. The sea goes by depth, lakes are
// lakes, and land by its relief first (mountains and hills) and its biome
// after. Ice sheets stay ice however high they stand. base is the class from
// the biome alone, before the relief.
func terrains(aw *AtlasWorld) (out, base []terrain) {
	g := grid.Get(aw.Level)
	byID := map[int]terrain{}
	for _, b := range aw.Biomes {
		byID[b.ID] = biomeTerrain(b.Name)
	}
	spacingKm := g.SpacingKm(max(aw.RadiusKm, 1))
	out = make([]terrain, g.N)
	base = make([]terrain, g.N)
	for i := 0; i < g.N; i++ {
		e := float64(aw.Elevation[i])
		sea := float64(aw.SeaLevel)
		if aw.Ocean[i] != 0 {
			if sea-e < shelfDepth {
				out[i] = terShelf
			} else {
				out[i] = terWater
			}
			base[i] = out[i]
			continue
		}
		if aw.Lake != nil && aw.Lake[i] != 0 {
			out[i], base[i] = terLake, terLake
			continue
		}
		t := terGrass
		if aw.Biome != nil {
			if b, ok := byID[int(aw.Biome[i])]; ok {
				t = b
			}
		}
		if !t.isLand() {
			t = terGrass
		}
		base[i] = t
		if t == terIce {
			out[i] = t
			continue
		}
		h := e - sea
		drop := 0.0
		for _, j := range g.Neighbors(i) {
			drop = math.Max(drop, math.Abs(float64(aw.Elevation[j])-e))
		}
		slope := drop / spacingKm
		switch {
		case h >= mountainHeight || (h >= mountainLowHeight && slope >= mountainSlope):
			t = terMountain
		case h >= hillsHeight || (h >= hillsLowHeight && slope >= hillsSlope):
			t = terHills
		}
		out[i] = t
	}
	return out, base
}
