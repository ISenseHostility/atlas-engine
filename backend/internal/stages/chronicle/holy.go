package chronicle

import (
	"fmt"
	"sort"

	"planet/internal/geo"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

const (
	// The towns whose pilgrims' way to a holy city is drawn, per faith and
	// in all.
	routesPerFaith = 4
	maxRoutes      = 48
)

// What a sight is to a faith that holds it sacred.
var holySight = map[string]string{
	world.SightPeak: "holy mountain", world.SightVolcano: "mountain of fire", world.SightWaterfall: "holy falls", world.SightLake: "holy lake",
}

// holyPlaces gives every living faith its holy city (the town it began in),
// a sight of its own lands, and the ways its people take to the city.
func (w *writer) holyPlaces() {
	fa, h := w.fa, w.h
	if len(fa.Steps) == 0 {
		return
	}
	now := fa.Steps[len(fa.Steps)-1].Faith
	claimed := map[string][]int{} // sight key → places in out.Holy
	for _, f := range fa.Faiths {
		if f.Provinces == 0 || f.Hearth < 0 || f.Hearth >= len(h.Provinces) || f.Hearth >= len(now) {
			continue
		}
		town := h.Provinces[f.Hearth]
		note := fmt.Sprintf("Where %s was first preached, %s.", f.Name, ago(f.YearsAgo))
		if f.Parent >= 1 && f.Parent <= len(fa.Faiths) {
			note = fmt.Sprintf("Where the followers of %s broke away as %s, %s.", fa.Faiths[f.Parent-1].Name, f.Name, ago(f.YearsAgo))
		}
		lost := int(now[f.Hearth]) != f.ID
		if lost {
			if other := int(now[f.Hearth]); other >= 1 && other <= len(fa.Faiths) {
				note += fmt.Sprintf(" The town itself now follows %s.", fa.Faiths[other-1].Name)
			} else {
				note += " The town itself has left the faith."
			}
		}
		w.out.Holy = append(w.out.Holy, world.HolyPlace{Faith: f.ID, Kind: world.HolyCity, Name: town.Name, Lon: town.Lon, Lat: town.Lat,
			Province: f.Hearth, Site: w.site[f.Hearth], Note: note, Lost: lost})
		if w.out.Towns[f.Hearth].Holy == 0 {
			w.out.Towns[f.Hearth].Holy = f.ID
		}

		// The sight of its own lands nearest the city.
		best, near := -1, 0.0
		for k, s := range w.co.Sights {
			if holySight[s.Kind] == "" || int(s.Cell) >= len(h.Province) {
				continue
			}
			p := h.Province[s.Cell]
			if p < 0 || int(p) >= len(now) || int(now[p]) != f.ID {
				continue
			}
			if d := geo.Dist(w.g.Pos[s.Cell], w.g.Pos[town.Town]); best < 0 || d < near {
				best, near = k, d
			}
		}
		if best >= 0 {
			s := w.co.Sights[best]
			claimed[s.Key] = append(claimed[s.Key], len(w.out.Holy))
			w.out.Holy = append(w.out.Holy, world.HolyPlace{Faith: f.ID, Kind: s.Kind, Name: s.Name, Lon: s.Lon, Lat: s.Lat,
				Province: int(h.Province[s.Cell]), Site: -1, Note: fmt.Sprintf("The %s of %s.", holySight[s.Kind], f.Name)})
		}

		// The pilgrims' ways: from the largest town of each country that
		// holds the faith, the most people first.
		to := w.site[f.Hearth]
		if to < 0 {
			continue
		}
		largest := map[int]int{}
		for k, p := range h.Provinces {
			if k == f.Hearth || int(now[k]) != f.ID || w.site[k] < 0 {
				continue
			}
			if b, ok := largest[p.Country]; !ok || p.People > h.Provinces[b].People {
				largest[p.Country] = k
			}
		}
		from := make([]int, 0, len(largest))
		for _, k := range largest {
			from = append(from, k)
		}
		sort.Slice(from, func(a, b int) bool {
			if pa, pb := h.Provinces[from[a]].People, h.Provinces[from[b]].People; pa != pb {
				return pa > pb
			}
			return from[a] < from[b]
		})
		for _, k := range from[:min(len(from), routesPerFaith)] {
			if len(w.out.Routes) >= maxRoutes {
				break
			}
			route, err := countries.FindRoute(w.co, w.site[k], to)
			if err != nil || !route.Found || len(route.Points) < 2 {
				continue
			}
			pts := make([][2]float32, len(route.Points))
			for i, p := range route.Points {
				pts[i] = [2]float32{float32(p[0]), float32(p[1])}
			}
			w.out.Routes = append(w.out.Routes, world.PilgrimRoute{Faith: f.ID, From: h.Provinces[k].Name, To: town.Name,
				Km: route.Km, SeaKm: route.SeaKm, Points: pts})
		}
	}
	// A sight two faiths hold sacred says so.
	for _, places := range claimed {
		if len(places) < 2 {
			continue
		}
		for _, i := range places {
			var others []string
			for _, j := range places {
				if j != i {
					others = append(others, fa.Faiths[w.out.Holy[j].Faith-1].Name)
				}
			}
			sort.Strings(others)
			w.out.Holy[i].Note += " Also sacred to " + list(others, 3) + "."
		}
	}
}
