package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"planet/internal/export"
	"planet/internal/heraldry"
	"planet/internal/koppen"
	"planet/internal/pipeline"
	"planet/internal/script"
	"planet/internal/sky"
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
	g, ok := gazetteerOf(p, need)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	if format == "md" {
		attach(w, "text/markdown; charset=utf-8", fileStem(p.Seed)+"-gazetteer.md", export.GazetteerMarkdown(g))
		return
	}
	attach(w, "text/html; charset=utf-8", fileStem(p.Seed)+"-gazetteer.html", export.GazetteerHTML(g))
}

// gazetteerOf writes the whole book of a world: its countries, and the
// chapters the rest of it adds. need hands it a stage's output, or nil for
// one the world does not have; false when the countries, the biomes or the
// terrain are among those.
func gazetteerOf(p pipeline.Params, need func(stage string) pipeline.Output) (export.Gazetteer, bool) {
	co, _ := need("countries").(*world.Countries)
	bi, _ := need("biomes").(*world.Biomes)
	er, _ := need("erosion").(*world.Erosion)
	if co == nil || bi == nil || er == nil {
		return export.Gazetteer{}, false
	}
	// The rest is told where it is there.
	cl, _ := need("climate").(*world.Climate)
	tr, _ := need("trade").(*world.Trade)
	fa, _ := need("faiths").(*world.Faiths)
	na, _ := need("nature").(*world.Nature)
	ch, _ := need("chronicle").(*world.Chronicle)
	hi, _ := need("history").(*world.History)
	g := gazetteer(p.Seed, p.MasterSeed(), co, bi, er, cl, tr, fa, na, ch, hi)
	if b := wildlifeFrom(p, need); b != nil {
		addPeoples(&g, co, peoplesFrom(p, co, b))
		addWildlife(&g, co, b)
	}
	addTowns(&g, p, co, need)
	addLore(&g, co, loreFrom(p, need))
	if s := writingSection(script.Build(p.MasterSeed(), co), co); len(s.Lines) > 0 {
		g.Sections = append(g.Sections, s)
	}
	if s := skySection(sky.Build(p.MasterSeed(), p.AxialTilt, co), co); len(s.Lines) > 0 {
		g.Sections = append(g.Sections, s)
	}
	if hi != nil {
		if s := housesSection(hi, co); len(s.Lines) > 0 {
			g.Sections = append(g.Sections, s)
		}
	}
	if s := notesSection(pipeline.ParseNotes(p.Notes), co); len(s.Lines) > 0 {
		g.Sections = append(g.Sections, s)
	}
	return g, true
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
	cl *world.Climate, tr *world.Trade, fa *world.Faiths, na *world.Nature, ch *world.Chronicle, hi *world.History) export.Gazetteer {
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
		if tr.Diplomatic && (tr.Stats.Rivalries > 0 || tr.Stats.ClosedRoads > 0) {
			g.Summary = append(g.Summary, fmt.Sprintf("%s of rivals trade little with each other, %s closed by a quarrel over land, and %s of the goods go a longer way round because of it",
				countOf(tr.Stats.Rivalries, "pair", "pairs"), countOf(tr.Stats.ClosedRoads, "road is", "roads are"), pctText(tr.Stats.DetourPct)))
		}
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
	order := countryOrder(co)
	lands = heraldry.CountryLands(co, bi)
	for _, k := range order {
		c := co.Table[k]
		e := export.GazCountry{
			Name: c.Name, Capital: c.CapitalName, Population: c.Population, CapitalPopulation: c.CapitalPopulation,
			AreaKm2: c.AreaKm2, Landlocked: c.Landlocked,
			FlagSVG: heraldry.SVG(heraldry.ForCountry(master, co, lands, k), 72),
		}
		e.CapitalMeaning = c.CapitalMeaning
		if c.Culture > 0 && c.Culture <= len(co.Cultures) {
			cu := co.Cultures[c.Culture-1]
			e.Language = cu.Name
			if cu.Family > 0 && cu.Family <= len(co.Families) {
				e.Language += ", of the " + co.Families[cu.Family-1].Name + " family"
			}
		}
		for _, n := range c.Neighbours {
			if s := name(n); s != "" {
				e.Neighbours = append(e.Neighbours, s)
			}
		}
		if pk := c.Peak; pk != nil {
			e.Peak = fmt.Sprintf("%s, %s m", pk.Name, export.Whole(pk.Height))
			if pk.Meaning != "" {
				e.Peak = fmt.Sprintf("%s (“%s”), %s m", pk.Name, pk.Meaning, export.Whole(pk.Height))
			}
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
				gc := &export.GazClimate{Temp: chart.Temp, Rain: chart.Rain, TempMean: chart.TempMean, RainYear: chart.RainYear, Swing: chart.SwingMean}
				if id := koppen.ClassifyMonths(chart.Temp, chart.Rain); id > 0 && int(id) <= len(koppen.Classes) {
					gc.Code, gc.Zone = koppen.Classes[id-1].Code, koppen.Classes[id-1].Name
				}
				e.Climate = gc
			}
		}
		if tr != nil && k < len(tr.Countries) {
			t := tr.Countries[k]
			if t.Wealth > 0 {
				e.More = append(e.More, [2]string{"Wealth", fmt.Sprintf("%s, at %.0f against a world mean of 100", wealthWord(t.Wealth), t.Wealth)})
			}
			e.Exports, e.Imports = goods(t.Exports), goods(t.Imports)
			for j, id := range t.Partners {
				if j == 3 {
					break
				}
				if s := name(id); s != "" {
					e.Partners = append(e.Partners, s)
				}
			}
			// What the diplomacy costs its trade: the rivals it deals little with, and the roads a quarrel has closed.
			if line := barredText(tr, t, name); line != "" {
				e.More = append(e.More, [2]string{"Trade barred", line})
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
		if ch != nil && k < len(ch.Lineage) && ch.Lineage[k].Text != "" {
			e.More = append(e.More, [2]string{"History", ch.Lineage[k].Text})
		}
		if ch != nil && k < len(ch.Tongues.Countries) && len(ch.Tongues.Countries[k].Languages) > 1 {
			e.More = append(e.More, [2]string{"Languages", ch.Tongues.Countries[k].Text})
		}
		if ch != nil && k < len(ch.Diplomacy.Countries) && ch.Diplomacy.Countries[k].Text != "" {
			e.More = append(e.More, [2]string{"Diplomacy", ch.Diplomacy.Countries[k].Text})
		}
		// Everyone who ruled it, and how the water runs in each of its harbours.
		e.Reigns = reignLines(hi, k)
		if n := len(e.Reigns); n > 0 {
			e.More = append(e.More, [2]string{"Ruler", hi.Reigns[k][n-1].Styled() + fmt.Sprintf(", the %s to rule it", ordinalWord(n))})
		}
		e.Tides = tideLines(co, na, ch, c.ID)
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
	if tr != nil {
		if s := markets(co, tr, goodName); len(s.Lines) > 0 {
			g.Sections = append(g.Sections, s)
		}
	}
	if s := languages(co); len(s.Lines) > 0 {
		g.Sections = append(g.Sections, s)
	}
	if na != nil {
		if s := calendarSection(co, na, ch); len(s.Lines) > 0 {
			g.Sections = append(g.Sections, s)
		}
	}
	if ch != nil {
		names := make([]string, len(co.Table))
		for i, c := range co.Table {
			names[i] = c.Name
		}
		g.Sections = append(g.Sections, chronicleSections(ch, fa, names)...)
	}
	return g
}

// wealthWord puts a wealth index in a word, as the app does.
func wealthWord(index float64) string {
	switch {
	case index >= 220:
		return "Rich"
	case index >= 135:
		return "Well off"
	case index >= 75:
		return "Middling"
	case index >= 45:
		return "Poor"
	}
	return "Very poor"
}

// markets is the chapter on the towns the trade runs through: the hubs, the
// busiest first.
func markets(co *world.Countries, tr *world.Trade, goodName map[string]string) export.GazSection {
	s := export.GazSection{
		Title: "Market towns",
		Intro: "The towns the most goods pass through on their way from one country to another, the busiest first.",
	}
	var hubs []world.TownTrade
	for _, t := range tr.Towns {
		if t.Hub {
			hubs = append(hubs, t)
		}
	}
	slices.SortStableFunc(hubs, func(a, b world.TownTrade) int {
		switch {
		case a.Traffic > b.Traffic:
			return -1
		case a.Traffic < b.Traffic:
			return 1
		}
		return 0
	})
	for _, t := range hubs {
		line := t.Name + ": "
		switch {
		case t.Capital && t.Country >= 1 && t.Country <= len(co.Table):
			line += "capital of " + co.Table[t.Country-1].Name
		case t.Country >= 1 && t.Country <= len(co.Table):
			line += "in " + co.Table[t.Country-1].Name
		default:
			line += "a free town"
		}
		if t.Port {
			line += ", a port"
		}
		if n := goodName[t.Good]; n != "" {
			line += "; deals most in " + strings.ToLower(n)
		}
		line += fmt.Sprintf("; wealth %.0f", t.Wealth)
		s.Lines = append(s.Lines, line)
	}
	return s
}

// languages is the chapter on the world's languages: family by family, each
// from its homeland outward, with who branched from whom and a few words.
func languages(co *world.Countries) export.GazSection {
	s := export.GazSection{
		Title: "Languages",
		Intro: "The names on the map are made of these words. Languages of one family grew from one older language, and their words still show it.",
	}
	const shown = 8
	words := func(k int) string {
		if k < 0 || k >= len(co.Languages) {
			return ""
		}
		var parts []string
		for _, w := range co.Languages[k].Words {
			if len(parts) == shown {
				break
			}
			parts = append(parts, fmt.Sprintf("%s “%s”", w.Root, w.Means))
		}
		return strings.Join(parts, ", ")
	}
	for _, f := range co.Families {
		for _, id := range f.Cultures {
			if id < 1 || id > len(co.Cultures) {
				continue
			}
			cu := co.Cultures[id-1]
			line := cu.Name + ": " + f.Name + " family"
			switch {
			case len(f.Cultures) == 1:
				line += ", its only language"
			case cu.Parent > 0 && cu.Parent <= len(co.Cultures):
				line += fmt.Sprintf(", branched from %s %s years ago", co.Cultures[cu.Parent-1].Name, export.Whole(float64(cu.SplitYearsAgo)))
			default:
				line += ", spoken in its homeland"
			}
			line += fmt.Sprintf("; %s speakers", export.People(cu.Speakers))
			if w := words(id - 1); w != "" {
				line += ". Words: " + w
			}
			s.Lines = append(s.Lines, line)
		}
	}
	return s
}
