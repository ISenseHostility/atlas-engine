package resources

import (
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/world"
)

// SiteSpacingKm is the least distance between two sites of one kind.
const SiteSpacingKm = 600.0

// A site is ranked by the rich ground within about bodyKm of it, smoothed in
// at most bodyPasses passes.
const (
	bodyKm     = 60.0
	bodyPasses = 16
)

// SiteCaps is the most sites a world holds of each kind.
var SiteCaps = map[string]int{"ore": 24, "coal": 14, "salt": 10}

// Noise per resource: the frequency sets the size of a patch (9 gives patches
// a few hundred km across on an Earth-size planet), the cut and width how
// much of the noise is left standing at the default abundance.
const (
	oreFreq, oreCut, oreWidth = 10.0, -0.02, 0.22
	// The districts of a shield, a thousand km or so apart.
	districtFreq, districtCut, districtWidth = 4.0, 0.10, 0.25
	coalFreq, coalCut, coalWidth             = 4.5, 0.10, 0.20
	saltFreq, saltCut, saltWidth             = 12.0, -0.05, 0.25
	soilFreq, soilCut, soilWidth             = 7.0, -0.20, 0.30
)

// What an ore site yields, by its tectonic setting: the chance of each metal
// in the order of metals. Arcs lean to copper, silver and gold, collision
// belts to tin and iron, old shields to iron and gold.
var metals = [...]string{"iron", "copper", "gold", "silver", "tin"}

var metalOdds = [nSettings][len(metals)]float64{
	setPlatform:  {0.40, 0.25, 0.10, 0.15, 0.10},
	setAndean:    {0.05, 0.45, 0.20, 0.20, 0.10},
	setCollision: {0.30, 0.10, 0.10, 0.15, 0.35},
	setArc:       {0.05, 0.45, 0.25, 0.20, 0.05},
	setShield:    {0.50, 0.10, 0.30, 0.05, 0.05},
	setHotspot:   {0.30, 0.35, 0.20, 0.10, 0.05},
	setRift:      {0.30, 0.40, 0.05, 0.10, 0.15},
}

func metalOf(set uint8, r *rand.Rand) string {
	odds := metalOdds[set]
	v := r.Float64()
	for k, share := range odds {
		if v < share {
			return metals[k]
		}
		v -= share
	}
	return metals[0]
}

// pickSites finds the sites of ore, coal and salt: local maxima of each field,
// the richest first, no two of a kind closer than SiteSpacingKm. setting says
// which tectonic setting each ore cell owes most to.
func pickSites(g *grid.Grid, radiusKm float64, land []bool, o *world.Resources, setting []uint8, r *rand.Rand) []world.ResourceSite {
	var sites []world.ResourceSite
	for kind := world.ResourceOre; kind <= world.ResourceSalt; kind++ {
		key := world.ResourceKeys[kind]
		for _, c := range spacedMaxima(g, radiusKm, land, o.Field(kind), SiteSpacingKm, SiteCaps[key]) {
			lon, lat := geo.LonLat(g.Pos[c.cell])
			s := world.ResourceSite{Kind: key, What: key, Cell: c.cell,
				Lon: lon * 180 / math.Pi, Lat: lat * 180 / math.Pi, Richness: c.richness}
			if kind == world.ResourceOre {
				s.What = metalOf(setting[c.cell], r)
			}
			sites = append(sites, s)
		}
	}
	return sites
}

type maximum struct {
	cell     int32
	richness float64
}

// bodies is f averaged over the land within about bodyKm of each cell: how
// much rich ground lies around it. One pass over a cell and its ring spreads a
// value by 3/7 of a cell spacing squared per axis.
func bodies(g *grid.Grid, radiusKm float64, land []bool, f []float32) []float32 {
	spacing := g.SpacingKm(radiusKm)
	passes := int(math.Round(bodyKm * bodyKm / (3.0 / 7.0 * spacing * spacing)))
	passes = max(1, min(bodyPasses, passes))
	cur := append([]float32(nil), f...)
	next := make([]float32, g.N)
	for range passes {
		par.For(g.N, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if !land[i] {
					continue
				}
				sum, count := cur[i], float32(1)
				for _, j := range g.Neighbors(i) {
					if land[j] {
						sum += cur[j]
						count++
					}
				}
				next[i] = sum / count
			}
		})
		cur, next = next, cur
	}
	return cur
}

// spacedMaxima returns up to limit sites of f, the richest first then the
// lower cell, each at least spacingKm from those before it. A site is a cell
// rich enough to draw where the body of rich ground around it peaks, and its
// richness is that body, so a wide field beats a lone rich cell.
func spacedMaxima(g *grid.Grid, radiusKm float64, land []bool, f []float32, spacingKm float64, limit int) []maximum {
	smooth := bodies(g, radiusKm, land, f)
	body := make([]float64, g.N)
	for i := range body {
		if f[i] >= RichFrom {
			body[i] = math.Round(1000*float64(smooth[i])) / 1000
		}
	}
	var found []maximum
	for i := range body {
		if f[i] < RichFrom {
			continue
		}
		top := true
		for _, j := range g.Neighbors(i) {
			// Between equals the lower cell is the maximum.
			if body[j] > body[i] || body[j] == body[i] && f[j] >= RichFrom && int(j) < i {
				top = false
				break
			}
		}
		if top {
			found = append(found, maximum{int32(i), body[i]})
		}
	}
	sort.Slice(found, func(a, b int) bool {
		if found[a].richness != found[b].richness {
			return found[a].richness > found[b].richness
		}
		return found[a].cell < found[b].cell
	})
	var picked []maximum
	for _, c := range found {
		if len(picked) >= limit {
			break
		}
		far := true
		for _, p := range picked {
			if geo.Dist(g.Pos[c.cell], g.Pos[p.cell])*radiusKm < spacingKm {
				far = false
				break
			}
		}
		if far {
			picked = append(picked, c)
		}
	}
	return picked
}
