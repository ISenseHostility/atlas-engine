package export

import (
	"fmt"

	"planet/internal/world"
)

// A page of the past: the world as it stood in one era of its history. The
// ground, the rivers and the names of seas and ranges are today's; the
// states, their seats and the towns are the era's.

// EraCountries is the political map of one era of a history (the last of
// which is the present, as the history tells it), in the shape
// the map of today has, so that everything that draws countries can draw
// the states of the past: a state to a row of the table, its seat for a
// capital, and for towns those that stood then, the ones that are gone
// today among them. Row k is the state with id k+1 on the map, and the
// second answer gives the id of its polity. The roads, sea lanes, ports and
// deposits of the past are not known, and it has none; the names of the land
// and the water are today's.
func EraCountries(co *world.Countries, h *world.History, e int) (*world.Countries, []int, error) {
	if co == nil || h == nil {
		return nil, nil, fmt.Errorf("this world has no history")
	}
	if e < 0 || e >= len(h.Eras) {
		return nil, nil, fmt.Errorf("era must be a whole number from 0 to %d, the oldest being 0", len(h.Eras)-1)
	}
	if len(h.Province) != len(co.Country) {
		return nil, nil, fmt.Errorf("the history and the countries are not of one world")
	}
	era := h.Eras[e]
	out := &world.Countries{
		Level: co.Level, RadiusKm: co.RadiusKm, Features: co.Features, Sights: co.Sights,
		Culture: co.Culture, Cultures: co.Cultures, Families: co.Families, Languages: co.Languages,
	}
	// The states, renumbered 1, 2, 3… in the order the era lists them.
	row := make(map[int]int, len(era.States)) // polity id to row + 1
	var polities []int
	seat := map[int]bool{} // provinces that seat a state
	for _, s := range era.States {
		if s.Polity < 1 || s.Polity > len(h.Polities) || len(out.Table) >= 254 {
			continue
		}
		pol := h.Polities[s.Polity-1]
		c := world.CountryInfo{
			ID: len(out.Table) + 1, Key: fmt.Sprintf("p%d", pol.ID), Name: pol.Name, Color: pol.Color, Culture: pol.Culture,
			AreaKm2: s.AreaKm2, Population: s.People, LabelLon: s.LabelLon, LabelLat: s.LabelLat,
			CapitalLon: s.LabelLon, CapitalLat: s.LabelLat, Capital: -1, Origin: -1,
		}
		if s.Capital >= 0 && s.Capital < len(h.Provinces) {
			p := h.Provinces[s.Capital]
			c.Capital, c.Origin, c.CapitalLon, c.CapitalLat, c.CapitalName = p.Town, p.Town, p.Lon, p.Lat, p.Name
			c.CapitalKey = fmt.Sprintf("t%d", p.Town)
			if s.Capital < len(era.Towns) {
				c.CapitalPopulation = era.Towns[s.Capital]
			}
			seat[s.Capital] = true
		}
		out.Table = append(out.Table, c)
		polities = append(polities, s.Polity)
		row[s.Polity] = c.ID
	}
	owner := func(province int) int {
		if province < 0 || province >= len(era.Owner) {
			return 0
		}
		return row[era.Owner[province]]
	}
	out.Country = make([]uint8, len(h.Province))
	for i, p := range h.Province {
		switch {
		case p == world.ProvinceWater:
			out.Country[i] = world.CountryWater
		case p < 0 || owner(int(p)) == 0:
			out.Country[i] = world.CountryUnclaimed
		default:
			out.Country[i] = uint8(owner(int(p)))
		}
	}
	// The towns that stood: each province's own once it is founded, where a
	// state holds it, and the towns that have since been left.
	for k, p := range h.Provinces {
		if seat[k] || k >= len(era.Towns) || era.Towns[k] <= 0 || owner(k) == 0 {
			continue
		}
		out.Cities = append(out.Cities, world.City{
			Key: fmt.Sprintf("t%d", p.Town), Name: p.Name, Cell: p.Town, Lon: p.Lon, Lat: p.Lat, Country: owner(k), Population: era.Towns[k],
		})
	}
	for _, t := range h.Lost {
		if e < t.From || e > t.To {
			continue
		}
		// How many lived there in this era is not kept: a lost town counts as half its best days.
		out.Cities = append(out.Cities, world.City{
			Key: fmt.Sprintf("l%d", t.Cell), Name: t.Name, Cell: t.Cell, Lon: t.Lon, Lat: t.Lat, Country: owner(t.Province), Population: t.Peak / 2,
		})
	}
	out.Stats.Countries = len(out.Table)
	return out, polities, nil
}

// EraWhen says when an era was, for the line under a page's title: "1,200
// years ago", or "in the last years before the present" for an era that is
// no time ago.
func EraWhen(h *world.History, e int) string {
	if h == nil || e < 0 || e >= len(h.Eras) {
		return ""
	}
	if y := h.Eras[e].YearsAgo; y > 0 {
		return thousands(int64(y)) + " years ago"
	}
	return "in the last years before the present"
}
