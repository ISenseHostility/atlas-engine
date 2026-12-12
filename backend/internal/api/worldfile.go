package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"planet/internal/export"
	"planet/internal/heraldry"
	"planet/internal/pipeline"
	"planet/internal/planetfile"
	"planet/internal/render"
	"planet/internal/world"
)

// countingWriter remembers whether anything has gone out yet: until then an
// error can still be answered as one.
type countingWriter struct {
	w http.ResponseWriter
	n int64
}

func (c *countingWriter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n += int64(n)
	return n, err
}

// exportWorld downloads everything generated for a world as one .world file:
// every stage up to the one the key names, with its arrays, tables and
// texts, every drift frame, and the documents the other exports make: the
// gazetteer, the history in words, the maps, the heightmap and the flags.
// The file is large and is written straight to the response.
func (s *Server) exportWorld(w http.ResponseWriter, r *http.Request, last string, p pipeline.Params) {
	order := s.runner.Pipeline().Order()
	end := slices.Index(order, last)
	if end < slices.Index(order, "erosion") {
		writeErr(w, http.StatusConflict, "a .world file starts from the finished terrain: generate the world at least through erosion first")
		return
	}
	// One at a time: a world's every array passes through here.
	select {
	case s.worlds <- struct{}{}:
		defer func() { <-s.worlds }()
	case <-r.Context().Done():
		return
	}
	// Stages are evicted one by one, so part of this world may be gone from
	// the cache. Compute brings back whatever is missing.
	ev := &planetfile.Everything{Params: p}
	ev.Params.ImportID = "" // a file never carries an import id
	outs := map[string]pipeline.Output{}
	for _, name := range order[:end+1] {
		out, err := s.runner.Compute(r.Context(), p, name)
		if err != nil || out == nil {
			writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
			return
		}
		outs[name] = out
		ev.Stages = append(ev.Stages, planetfile.StageOutput{Name: name, Out: out})
	}
	have := func(stage string) pipeline.Output { return outs[stage] } // nil for a stage not in the file
	er := outs["erosion"].(*world.Erosion)
	hy, _ := have("hydrology").(*world.Hydrology)
	bi, _ := have("biomes").(*world.Biomes)
	co, _ := have("countries").(*world.Countries)
	hi, _ := have("history").(*world.History)

	var biome, lake []uint8
	var table []world.BiomeDef
	if bi != nil {
		biome, table = bi.Biome, bi.Table
	}
	if hy != nil {
		lake = hy.Lake
	}
	ev.Preview = render.Preview(512, er.Level, p.RadiusKm(), er.Elevation, er.SeaLevel, er.Ocean, biome, table, lake)

	add := func(file, about string, data []byte) {
		ev.Extras = append(ev.Extras, planetfile.Extra{File: file, About: about, Data: data})
	}
	add("recipe.planet.json", "the seed and the settings alone: opens here and grows the same world again", planetfile.WriteRecipe(ev.Params))
	if png, err := s.heightmap(p, er, 4096); err == nil {
		add("maps/heightmap.png", "the terrain as a 16-bit greyscale picture, 4096 × 2048; mid-grey is sea level", png)
	}
	if co != nil && hy != nil {
		m := &export.Map{Seed: p.Seed, Level: er.Level, Ocean: er.Ocean, Lake: hy.Lake, Rivers: hy.Rivers, Countries: co}
		add("maps/map.svg", "the map as a drawing: coast, countries, rivers, roads, towns and names", export.SVG(m))
		if data, err := export.GeoJSON(m); err == nil {
			add("maps/map.geojson", "the same map as data, for QGIS and other map software", data)
		}
	}
	if g, ok := gazetteerOf(p, have); ok {
		add("texts/gazetteer.html", "the world as a book of its countries, for reading and print", export.GazetteerHTML(g))
		add("texts/gazetteer.md", "the same book as plain text", export.GazetteerMarkdown(g))
	}
	if hi != nil && co != nil {
		fa, _ := have("faiths").(*world.Faiths)
		ch, _ := have("chronicle").(*world.Chronicle)
		add("texts/history.md", "the history in words: what happened era by era, every state that ever was, its rulers, and the towns that are gone", historyText(p.Seed, co, hi, fa, ch))
	}
	if co != nil {
		lands := heraldry.CountryLands(co, bi)
		for k, c := range co.Table {
			add(fmt.Sprintf("flags/countries/%03d-%s.svg", c.ID, fileStem(c.Name)), "the flag of "+c.Name,
				[]byte(heraldry.SVG(heraldry.ForCountry(p.MasterSeed(), co, lands, k), 240)))
		}
		if hi != nil {
			// A state that lasts to the present flies its country's flag: those are above.
			for k, st := range hi.Polities {
				if st.Country > 0 {
					continue
				}
				add(fmt.Sprintf("flags/states/%03d-%s.svg", st.ID, fileStem(st.Name)), "the flag of "+st.Name+", a state of the past",
					[]byte(heraldry.SVG(heraldry.ForPolity(p.MasterSeed(), hi, co, lands, k), 240)))
			}
		}
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fileStem(p.Seed)+`.world"`)
	cw := &countingWriter{w: w}
	if err := planetfile.WriteWorld(cw, ev, s.runner.Pipeline().Keys(ev.Params)); err != nil {
		if cw.n == 0 {
			w.Header().Del("Content-Disposition")
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		// Too late to say so: the download breaks off, and the browser reports it.
		s.log.Printf("export of %q as a .world broke off: %v", p.Seed, err)
	}
}

// yearsAgo words a time in the past.
func yearsAgo(n int) string {
	if n <= 0 {
		return "Today"
	}
	return export.Whole(float64(n)) + " years ago"
}

// historyText tells a world's history as a Markdown document: what happened
// era by era, then every state that ever held land with its rulers, then the
// towns that are gone. The faiths and the chronicle may be nil.
func historyText(seed string, co *world.Countries, hi *world.History, fa *world.Faiths, ch *world.Chronicle) []byte {
	title := seed
	if title == "" {
		title = "an unnamed world"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# The history of %s\n\n", title)
	fmt.Fprintf(&b, "%s years in %d eras: %d states rose, %d of them empires, and %d still stand as the countries of today.\n",
		export.Whole(float64(hi.Stats.Years)), len(hi.Eras), len(hi.Polities), hi.Stats.Empires, len(co.Table))

	// What happened, the oldest first; things of one time in the order the
	// states', the faiths' and the chronicle's stories tell them.
	type moment struct {
		yearsAgo int
		lines    []string
	}
	var moments []moment
	at := func(years int) *moment {
		for i := range moments {
			if moments[i].yearsAgo == years {
				return &moments[i]
			}
		}
		moments = append(moments, moment{yearsAgo: years})
		return &moments[len(moments)-1]
	}
	for _, e := range hi.Eras {
		m := at(e.YearsAgo)
		for _, ev := range e.Events {
			m.lines = append(m.lines, ev.Text)
		}
	}
	if fa != nil {
		for _, st := range fa.Steps {
			for _, ev := range st.Events {
				m := at(st.YearsAgo)
				m.lines = append(m.lines, ev.Text)
			}
		}
	}
	if ch != nil {
		for _, d := range ch.Disasters {
			m := at(d.YearsAgo)
			m.lines = append(m.lines, d.Text)
		}
	}
	slices.SortStableFunc(moments, func(a, b moment) int { return b.yearsAgo - a.yearsAgo })
	b.WriteString("\n## What happened\n")
	for _, m := range moments {
		if len(m.lines) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n### %s\n\n", yearsAgo(m.yearsAgo))
		for _, l := range m.lines {
			b.WriteString("- " + l + "\n")
		}
	}

	// An era's number as a time: one past the last era is the present.
	when := func(era int) int {
		if era < 0 || era >= len(hi.Eras) {
			return 0
		}
		return hi.Eras[era].YearsAgo
	}
	b.WriteString("\n## The states\n")
	for k, st := range hi.Polities {
		kind := "a state"
		if st.Empire {
			kind = "an empire"
		}
		span := fmt.Sprintf("from %s", strings.ToLower(yearsAgo(when(st.From))))
		switch {
		case st.Country > 0:
			span += " to this day"
		case when(st.To) > 0:
			span += fmt.Sprintf(" until %s", strings.ToLower(yearsAgo(when(st.To))))
		}
		fmt.Fprintf(&b, "\n### %s\n\n%s, %s.\n", st.Name, strings.ToUpper(kind[:1])+kind[1:], span)
		if lines := reignLines(hi, k); len(lines) > 0 {
			b.WriteString("\n")
			for _, l := range lines {
				b.WriteString("- " + l + "\n")
			}
		}
	}

	if len(hi.Lost) > 0 {
		b.WriteString("\n## Towns that are gone\n\n")
		polity := func(id int) string {
			if id < 1 || id > len(hi.Polities) {
				return ""
			}
			return hi.Polities[id-1].Name
		}
		for _, t := range hi.Lost {
			line := fmt.Sprintf("- %s: stood from %s until %s, with %s people at its most; ", t.Name,
				strings.ToLower(yearsAgo(when(t.From))), strings.ToLower(yearsAgo(when(t.To))), export.People(t.Peak))
			switch t.Cause {
			case world.LostWar:
				line += "sacked"
				if by := polity(t.By); by != "" {
					line += " by " + by
				}
			case world.LostDisaster:
				line += "destroyed by a calamity"
			case world.LostMine:
				what := "mine"
				if t.What != "" {
					what = t.What
				}
				line += "left when its " + what + " gave out"
			case world.LostMarch:
				line += "an outpost in the wild, left"
				if of := polity(t.Of); of != "" {
					line += " when " + of + " gave the land up"
				}
			default:
				line += "left as its people drifted away"
			}
			b.WriteString(line + ".\n")
		}
	}
	return []byte(b.String())
}
