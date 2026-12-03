package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"planet/internal/export"
	"planet/internal/heraldry"
	"planet/internal/koppen"
	"planet/internal/world"
)

// exportGazetteer downloads the world written up as a book of its
// countries: GET /api/export/gazetteer?key=…&format=html|md.
func (s *Server) exportGazetteer(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "html"
	}
	if format != "html" && format != "md" {
		writeErr(w, http.StatusBadRequest, "format must be html or md")
		return
	}
	p, need, ok := s.exported(w, r)
	if !ok {
		return
	}
	co, _ := need("countries").(*world.Countries)
	bi, _ := need("biomes").(*world.Biomes)
	er, _ := need("erosion").(*world.Erosion)
	if co == nil || bi == nil || er == nil {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	// The rest is told where it is there.
	cl, _ := need("climate").(*world.Climate)
	tr, _ := need("trade").(*world.Trade)
	fa, _ := need("faiths").(*world.Faiths)
	na, _ := need("nature").(*world.Nature)
	g := gazetteer(p.Seed, p.MasterSeed(), co, bi, er, cl, tr, fa, na)
	if format == "md" {
		attach(w, "text/markdown; charset=utf-8", fileStem(p.Seed)+"-gazetteer.md", export.GazetteerMarkdown(g))
		return
	}
	attach(w, "text/html; charset=utf-8", fileStem(p.Seed)+"-gazetteer.html", export.GazetteerHTML(g))
}

func pctText(v float64) string {
	if v >= 10 {
		return fmt.Sprintf("%.0f%%", v)
	}
	return fmt.Sprintf("%.1f%%", v)
}

// gazetteer gathers the book from a world's outputs; any but the countries,
// biomes and terrain may be nil.
func gazetteer(seed string, master uint64, co *world.Countries, bi *world.Biomes, er *world.Erosion,
	cl *world.Climate, tr *world.Trade, fa *world.Faiths, na *world.Nature) export.Gazetteer {
	title := seed
	if title == "" {
		title = "An unnamed world"
	}
	g := export.Gazetteer{Title: strings.ToUpper(title[:1]) + title[1:], Seed: seed}
	g.Summary = append(g.Summary,
		fmt.Sprintf("%d countries, home to %s people", co.Stats.Countries, export.People(co.Stats.Population)),
		fmt.Sprintf("%s of the world is land, %s of it claimed by a country", pctText(100*er.LandFrac), pctText(co.Stats.ClaimedPct)),
		fmt.Sprintf("%d cities, %d ports, %s km of road", co.Stats.Cities, co.Stats.Ports, export.Whole(co.Stats.RoadKm)),
	)
	if co.Stats.Cultures > 0 {
		g.Summary = append(g.Summary, fmt.Sprintf("%d peoples, each with its own language", co.Stats.Cultures))
	}
	if fa != nil {
		g.Summary = append(g.Summary, fmt.Sprintf("%d faiths: %d founded, the rest broken away from them", fa.Stats.Faiths, fa.Stats.Founded))
	}
	if tr != nil {
		g.Summary = append(g.Summary, fmt.Sprintf("%d trade routes, %s of the goods carried by sea", tr.Stats.Links, pctText(tr.Stats.SeaPct)))
	}

	name := func(id int) string {
		if id < 1 || id > len(co.Table) {
			return ""
		}
		return co.Table[id-1].Name
	}
	goodName := map[string]string{}
	for _, gd := range world.TradeGoods {
		goodName[gd.Key] = gd.Name
	}
	goods := func(list []world.GoodAmount) []string {
		var out []string
		for k, a := range list {
			if k == 3 || a.Amount < 0.5 {
				break
			}
			out = append(out, fmt.Sprintf("%s (%s of the world's)", strings.ToLower(goodName[a.Good]), pctText(a.Amount)))
		}
		return out
	}
	faithName := func(id int) string {
		if fa == nil || id < 1 || id > len(fa.Faiths) {
			return ""
		}
		return fa.Faiths[id-1].Name
	}

	// The share of each country's land at risk from each hazard.
	var risk [][]float64 // [country][hazard]
	if na != nil && na.Level == co.Level {
		land := make([]float64, len(co.Table))
		risk = make([][]float64, len(co.Table))
		for k := range risk {
			risk[k] = make([]float64, len(world.HazardTable))
		}
		fields := make([][]float32, len(world.HazardTable))
		for h, d := range world.HazardTable {
			fields[h] = na.Field(uint8(d.ID))
		}
		for i, c := range co.Country {
			if c == world.CountryWater || c == world.CountryUnclaimed || int(c) > len(co.Table) {
				continue
			}
			land[c-1]++
			for h, f := range fields {
				if f != nil && f[i] >= world.HazardFrom {
					risk[c-1][h]++
				}
			}
		}
		for k := range risk {
			for h := range risk[k] {
				if land[k] > 0 {
					risk[k][h] *= 100 / land[k]
				}
			}
		}
	}

	var lands []heraldry.Land
	order := make([]int, len(co.Table))
	for k := range order {
		order[k] = k
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if co.Table[a].Population > co.Table[b].Population {
			return -1
		}
		if co.Table[a].Population < co.Table[b].Population {
			return 1
		}
		return 0
	})
	lands = heraldry.CountryLands(co, bi)
	for _, k := range order {
		c := co.Table[k]
		e := export.GazCountry{
			Name: c.Name, Capital: c.CapitalName, Population: c.Population, CapitalPopulation: c.CapitalPopulation,
			AreaKm2: c.AreaKm2, Landlocked: c.Landlocked,
			FlagSVG: heraldry.SVG(heraldry.ForCountry(master, co, lands, k), 72),
		}
		if c.Culture > 0 && c.Culture <= len(co.Cultures) {
			e.Language = co.Cultures[c.Culture-1].Name
		}
		for _, n := range c.Neighbours {
			if s := name(n); s != "" {
				e.Neighbours = append(e.Neighbours, s)
			}
		}
		if pk := c.Peak; pk != nil {
			e.Peak = fmt.Sprintf("%s, %s m", pk.Name, export.Whole(pk.Height))
			if pk.Range != "" {
				e.Peak += " in the " + pk.Range
			}
		}
		if rv := c.River; rv != nil {
			e.River = fmt.Sprintf("the %s, %s km of its %s km", rv.Name, export.Whole(rv.Km), export.Whole(rv.TotalKm))
			if export.Whole(rv.Km) == export.Whole(rv.TotalKm) {
				e.River = fmt.Sprintf("the %s, all %s km of it", rv.Name, export.Whole(rv.TotalKm))
			}
		}
		if cl != nil {
			if chart, _, ok := ChartAt(cl, c.CapitalLon, c.CapitalLat); ok {
				gc := &export.GazClimate{Temp: chart.Temp, Rain: chart.Rain, TempMean: chart.TempMean, RainYear: chart.RainYear}
				if id := koppen.ClassifyMonths(chart.Temp, chart.Rain); id > 0 && int(id) <= len(koppen.Classes) {
					gc.Code, gc.Zone = koppen.Classes[id-1].Code, koppen.Classes[id-1].Name
				}
				e.Climate = gc
			}
		}
		if tr != nil && k < len(tr.Countries) {
			t := tr.Countries[k]
			e.Exports, e.Imports = goods(t.Exports), goods(t.Imports)
			for j, id := range t.Partners {
				if j == 3 {
					break
				}
				if s := name(id); s != "" {
					e.Partners = append(e.Partners, s)
				}
			}
		}
		if fa != nil && k < len(fa.Countries) {
			cf := fa.Countries[k]
			if n := faithName(cf.Faith); n != "" {
				e.Faith = fmt.Sprintf("%s, held by %s", n, pctText(cf.Pct))
			}
			for _, o := range cf.Others {
				if n := faithName(o); n != "" {
					e.OtherFaiths = append(e.OtherFaiths, n)
				}
			}
		}
		if risk != nil {
			for h, d := range world.HazardTable {
				if v := risk[k][h]; v >= 5 {
					e.Hazards = append(e.Hazards, fmt.Sprintf("%s over %s of its land", strings.ToLower(d.Name), pctText(v)))
				}
			}
		}
		if rs := c.Resources; rs != nil {
			var parts []string
			for _, x := range []struct {
				v    float64
				name string
			}{{rs.Ore, "ore"}, {rs.Coal, "coal"}, {rs.Salt, "salt"}, {rs.Soil, "good soil"}} {
				if x.v >= 1 {
					parts = append(parts, fmt.Sprintf("%s of the world's %s", pctText(x.v), x.name))
				}
			}
			e.Resources = strings.Join(parts, ", ")
		}
		g.Countries = append(g.Countries, e)
	}
	if fa != nil {
		for _, f := range fa.Faiths {
			gf := export.GazFaith{Name: f.Name, YearsAgo: f.YearsAgo, People: f.People, From: faithName(f.Parent)}
			g.Faiths = append(g.Faiths, gf)
		}
		slices.SortStableFunc(g.Faiths, func(a, b export.GazFaith) int {
			if a.People > b.People {
				return -1
			}
			if a.People < b.People {
				return 1
			}
			return 0
		})
	}
	return g
}
