package heraldry

import (
	"math"
	"strconv"
	"strings"

	"planet/internal/world"
)

// CountryLands reads, for every country of a finished world, what its land
// says about its flag. bi may be nil: the flags then know nothing of desert
// and forest.
func CountryLands(co *world.Countries, bi *world.Biomes) []Land {
	n := len(co.Table)
	lands := make([]Land, n)
	// Share of each country's cells that are desert, and that are forest.
	cells := make([]float64, n+1)
	desert := make([]float64, n+1)
	forest := make([]float64, n+1)
	if bi != nil && len(bi.Biome) == len(co.Country) {
		var isDesert, isForest [256]bool
		for _, b := range bi.Table {
			if b.ID < 0 || b.ID > 255 {
				continue
			}
			name := strings.ToLower(b.Name)
			isDesert[b.ID] = strings.Contains(name, "desert")
			isForest[b.ID] = strings.Contains(name, "forest")
		}
		for i, c := range co.Country {
			if c == world.CountryWater || c == world.CountryUnclaimed || int(c) > n {
				continue
			}
			cells[c]++
			if isDesert[bi.Biome[i]] {
				desert[c]++
			}
			if isForest[bi.Biome[i]] {
				forest[c]++
			}
		}
	}
	for k, c := range co.Table {
		l := Land{
			Coastal:   !c.Landlocked,
			Island:    !c.Landlocked && len(c.Neighbours) == 0,
			Mountains: c.Peak != nil && c.Peak.Height > 2500,
			River:     c.River != nil && c.River.TotalKm > 1500,
			Cold:      math.Abs(c.CapitalLat) > 55,
			Tropical:  math.Abs(c.CapitalLat) < 20,
		}
		if id := c.ID; id > 0 && id <= n && cells[id] > 0 {
			l.Desert = desert[id]/cells[id] > 0.35
			l.Forest = forest[id]/cells[id] > 0.4
		}
		lands[k] = l
	}
	return lands
}

// CountryKey is the key a country's flag is drawn from: its own key, which
// stays the same when it is renamed or its neighbours change.
func CountryKey(c world.CountryInfo) string {
	if c.Key != "" {
		return c.Key
	}
	return "country-" + strconv.Itoa(c.ID)
}

// ForCountry is the spec of the flag of the country in row k of the table.
func ForCountry(seed uint64, co *world.Countries, lands []Land, k int) Spec {
	c := co.Table[k]
	s := Spec{Seed: seed, Key: CountryKey(c), Culture: c.Culture}
	if k < len(lands) {
		s.Land = lands[k]
	}
	return s
}

// ForPolity is the spec of the flag of a state of the history. A state that
// lasts to the present flies its country's flag; one that is gone gets its
// own, from its name and culture.
func ForPolity(seed uint64, h *world.History, co *world.Countries, lands []Land, idx int) Spec {
	p := h.Polities[idx]
	if p.Country > 0 && p.Country <= len(co.Table) {
		return ForCountry(seed, co, lands, p.Country-1)
	}
	return Spec{Seed: seed, Key: "polity-" + strconv.Itoa(p.ID) + "-" + p.Name, Culture: p.Culture, Land: Land{Empire: p.Empire}}
}
