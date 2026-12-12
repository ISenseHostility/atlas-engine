package folk

import (
	"math"
	"sort"

	"planet/internal/grid"
	"planet/internal/world"
)

// Share is the part of a country's people who are of one race.
type Share struct {
	Race string  `json:"race"`
	Pct  float64 `json:"pct"`
}

// CountryMix is the races of a country's people, the most numerous first.
// A country is seldom one people's alone: the land of a culture does not
// end where a border was drawn or fought to.
type CountryMix struct {
	Country int     `json:"country"`
	Races   []Share `json:"races"`
}

// Mixed says the country is of more than one race in earnest: the second
// is at least a tenth of its people.
func (m CountryMix) Mixed() bool { return len(m.Races) > 1 && m.Races[1].Pct >= 10 }

// Mix counts the people of every country by race, given what race each
// culture is: a row to a country, in table order. A race with under one
// person in a hundred is left out.
func Mix(co *world.Countries, kin []Folk) []CountryMix {
	out := make([]CountryMix, len(co.Table))
	for i := range out {
		out[i] = CountryMix{Country: i + 1, Races: []Share{}}
	}
	g := grid.Get(co.Level)
	if len(co.Culture) != g.N || len(co.Country) != g.N {
		return out
	}
	raceOf := make([]string, len(co.Cultures)+1)
	for _, f := range kin {
		if f.Culture >= 1 && f.Culture < len(raceOf) {
			raceOf[f.Culture] = f.Race
		}
	}
	counted := len(co.Density) == g.N
	people := make([]map[string]float64, len(co.Table))
	for c := 0; c < g.N; c++ {
		id, k := int(co.Country[c]), int(co.Culture[c])
		if id < 1 || id > len(co.Table) || k < 1 || k >= len(raceOf) || raceOf[k] == "" {
			continue
		}
		n := float64(g.Area[c])
		if counted {
			n *= float64(co.Density[c])
		}
		if people[id-1] == nil {
			people[id-1] = map[string]float64{}
		}
		people[id-1][raceOf[k]] += n
	}
	for i, by := range people {
		total := 0.0
		for _, n := range by {
			total += n
		}
		if total <= 0 {
			continue
		}
		for race, n := range by {
			if pct := math.Round(1000*n/total) / 10; pct >= 1 {
				out[i].Races = append(out[i].Races, Share{Race: race, Pct: pct})
			}
		}
		sort.Slice(out[i].Races, func(a, b int) bool {
			ra, rb := out[i].Races[a], out[i].Races[b]
			if ra.Pct != rb.Pct {
				return ra.Pct > rb.Pct
			}
			return ra.Race < rb.Race
		})
	}
	return out
}
