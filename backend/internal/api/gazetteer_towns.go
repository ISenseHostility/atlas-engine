package api

import (
	"fmt"
	"strings"

	"planet/internal/export"
	"planet/internal/pipeline"
	"planet/internal/region"
	"planet/internal/world"
)

// addTowns writes into the book what is in each country's capital: its
// inns, its shops, its temples and a few people worth knowing, the same a
// plan of the town shows. A world short of its rivers is left as it is.
func addTowns(g *export.Gazetteer, p pipeline.Params, co *world.Countries, need func(stage string) pipeline.Output) {
	w, err := region.Assemble(p, need)
	if err != nil || w.Countries == nil {
		return
	}
	books := region.NewTownBooks(w)
	site := map[string]int{}
	for k, c := range co.Table {
		site[c.Name] = k
	}
	for i := range g.Countries {
		k, ok := site[g.Countries[i].Name]
		if !ok {
			continue
		}
		book := books.Of(k)
		by := map[string][]string{}
		for _, v := range book.Venues {
			line := v.Name + " (" + v.What
			if v.Keeper != "" {
				line += ", kept by " + v.Keeper
			}
			by[v.Kind] = append(by[v.Kind], line+")")
		}
		add := func(label string, items []string) {
			if len(items) > 0 {
				g.Countries[i].More = append(g.Countries[i].More, [2]string{label, strings.Join(items, "; ")})
			}
		}
		at := g.Countries[i].Capital
		add("Inns of "+at, by[region.VenueInn])
		add("Shops of "+at, by[region.VenueShop])
		add("Temples of "+at, by[region.VenueTemple])
		var who []string
		for _, n := range book.Notables {
			who = append(who, fmt.Sprintf("%s, %s", n.Name, n.Role))
		}
		add("People of "+at, who)
	}
}
