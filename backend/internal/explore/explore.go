// Package explore sums up a world from its sea level alone, cheaply enough to
// look over many seeds side by side: how much land, in how many continents
// and islands, whether there are inland seas, and how mountainous it is.
package explore

import (
	"sort"

	"planet/internal/grid"
)

// What counts as what, as shares of the globe's area.
const (
	ContinentShare = 0.01   // a landmass of 1 % of the globe or more is a continent (Australia is 1.5 %)
	IslandShare    = 0.0001 // smaller ones down to this are islands
	InlandSeaShare = 0.0004 // a sea cut off from the world ocean, this big or bigger
	MountainMetres = 1500   // ground this far above the sea is upland (heights here are before erosion)
)

// Stats sums up one world.
type Stats struct {
	LandPct float64 `json:"landPct"`
	// Continents and islands are landmasses by size; LargestPct is the
	// biggest landmass's share of all the land.
	Continents int     `json:"continents"`
	Islands    int     `json:"islands"`
	LargestPct float64 `json:"largestPct"`
	// InlandSeas are bodies of sea not joined to the world ocean.
	InlandSeas int `json:"inlandSeas"`
	// MountainPct is the share of the land standing MountainMetres or more above the sea.
	MountainPct float64 `json:"mountainPct"`
}

// Summarize sums up a world from its heights, sea level and ocean mask (1 = sea).
func Summarize(level int, elev []float32, sea float32, ocean []uint8) Stats {
	g := grid.Get(level)
	total := 0.0
	for _, a := range g.Area {
		total += float64(a)
	}
	parts := func(want uint8) []float64 {
		seen := make([]bool, g.N)
		var sizes []float64
		var stack []int32
		for s := 0; s < g.N; s++ {
			if seen[s] || ocean[s] != want {
				continue
			}
			seen[s] = true
			stack = append(stack[:0], int32(s))
			size := 0.0
			for len(stack) > 0 {
				i := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				size += float64(g.Area[i])
				for _, j := range g.Neighbors(int(i)) {
					if !seen[j] && ocean[j] == want {
						seen[j] = true
						stack = append(stack, j)
					}
				}
			}
			sizes = append(sizes, size/total)
		}
		sort.Sort(sort.Reverse(sort.Float64Slice(sizes)))
		return sizes
	}

	var st Stats
	land, high := 0.0, 0.0
	for i := 0; i < g.N; i++ {
		if ocean[i] != 0 {
			continue
		}
		a := float64(g.Area[i])
		land += a
		if elev[i]-sea >= MountainMetres {
			high += a
		}
	}
	st.LandPct = 100 * land / total
	if land > 0 {
		st.MountainPct = 100 * high / land
	}
	masses := parts(0)
	for _, m := range masses {
		switch {
		case m >= ContinentShare:
			st.Continents++
		case m >= IslandShare:
			st.Islands++
		}
	}
	if len(masses) > 0 && land > 0 {
		st.LargestPct = 100 * masses[0] * total / land
	}
	seas := parts(1)
	for k, s := range seas {
		if k > 0 && s >= InlandSeaShare {
			st.InlandSeas++
		}
	}
	return st
}
