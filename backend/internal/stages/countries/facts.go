package countries

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/world"
)

// A country's highest point is a mountain from this height up, and a hill below it.
const mountHeight = 600.0

// countryFacts fills in what a country's card tells beyond its figures: the
// neighbours it shares a land border with, whether it has a coast, its
// highest point and the named river with the longest run inside it. A summit
// that is not a sight already gets a name here, drawn from a stream of its
// own after every other name, so that the earlier ones stay as they were.
func countryFacts(l *land, speech *tongues, gy *geography, out *world.Countries) {
	g := l.g
	n := len(out.Table)
	if n == 0 {
		return
	}
	ids := out.Country
	const deg = 180 / math.Pi

	// Borders, as the number of cell pairs that meet across each, and coasts.
	shared := make([]int32, (n+1)*(n+1))
	coast := make([]bool, n+1)
	top := make([]int32, n+1) // the highest cell of each country
	for i := range top {
		top[i] = -1
	}
	for i := int32(0); i < int32(g.N); i++ {
		id := ids[i]
		if !isCountry(id) {
			continue
		}
		for _, j := range g.Neighbors(int(i)) {
			switch other := ids[j]; {
			case isCountry(other) && other != id:
				shared[int(id)*(n+1)+int(other)]++
			case l.isSea(j):
				coast[id] = true
			}
		}
		if t := top[id]; t < 0 || l.height[i] > l.height[t] {
			top[id] = i
		}
	}

	// Sights that stand on a summit already have a name.
	sightAt := map[int32]string{}
	for _, s := range out.Sights {
		if s.Kind == world.SightPeak || s.Kind == world.SightVolcano {
			sightAt[s.Cell] = s.Name
		}
	}

	// How far every named river runs inside each country. A step counts for
	// the country its upstream end lies in, or else its downstream end.
	type run struct {
		spot int
		km   float64
	}
	best := make([]run, n+1)
	inside := make([]float64, n+1)
	for k, s := range gy.spots {
		if s.Kind != world.PlaceRiver {
			continue
		}
		for i := range inside {
			inside[i] = 0
		}
		for c := 1; c < len(s.cells); c++ {
			down, up := s.cells[c-1], s.cells[c]
			id := ids[up]
			if !isCountry(id) {
				id = ids[down]
			}
			if isCountry(id) {
				inside[id] += geo.Dist(g.Pos[down], g.Pos[up]) * l.km
			}
		}
		for id := 1; id <= n; id++ {
			if inside[id] > best[id].km {
				best[id] = run{k, inside[id]}
			}
		}
	}

	for k := range out.Table {
		row := &out.Table[k]
		id := k + 1
		row.Landlocked = !coast[id]
		row.Neighbours = []int{}
		for other := 1; other <= n; other++ {
			if shared[id*(n+1)+other] > 0 {
				row.Neighbours = append(row.Neighbours, other)
			}
		}
		sort.SliceStable(row.Neighbours, func(a, b int) bool {
			return shared[id*(n+1)+row.Neighbours[a]] > shared[id*(n+1)+row.Neighbours[b]]
		})

		if t := top[id]; t >= 0 {
			lon, lat := geo.LonLat(g.Pos[t])
			peak := &world.CountryPeak{Key: peakKey(t), Cell: t, Lon: lon * deg, Lat: lat * deg, Height: math.Round(float64(l.height[t]))}
			if r := gy.rangeOf[t]; r >= 0 {
				peak.Range = gy.spots[r].Name
			}
			if name, ok := sightAt[t]; ok {
				peak.Name = name
			} else {
				lg := speech.at(g, t)
				var word string
				word, peak.Meaning = speech.names.meaningful(speech.names.of(streamPeak, t), lg, placeMeans,
					wordsFor("hill", ground{lat: lat * deg, height: peak.Height}), lg.root)
				if peak.Height >= mountHeight {
					peak.Name = "Mount " + word
				} else {
					peak.Name = word + " Hill"
				}
			}
			row.Peak = peak
		}
		if b := best[id]; b.km > 0 {
			f := gy.spots[b.spot].Feature
			row.River = &world.CountryRiver{Name: f.Name, Km: math.Round(b.km), TotalKm: f.Size, Lon: f.Lon, Lat: f.Lat}
		}
	}
}
