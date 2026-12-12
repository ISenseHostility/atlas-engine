package api

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"planet/internal/export"
	"planet/internal/pipeline"
	"planet/internal/script"
	"planet/internal/sky"
	"planet/internal/world"
)

// countriesOf is the countries of the world a stage key belongs to: the
// stage's own output on a countries key, else the countries of its recipe.
func (s *Server) countriesOf(w http.ResponseWriter, r *http.Request) (*world.Countries, pipeline.Params, bool) {
	e, ok := s.entry(w, r)
	if !ok {
		return nil, pipeline.Params{}, false
	}
	co, _ := e.Out.(*world.Countries)
	if co == nil {
		co, _ = s.need(r, e.Params, "countries").(*world.Countries)
	}
	if co == nil {
		writeErr(w, http.StatusNotFound, "this world has no countries yet; generate it through the countries stage first")
		return nil, pipeline.Params{}, false
	}
	return co, e.Params, true
}

// scripts answers the writing systems of a world, one to a family of its
// languages: GET /api/stages/{key}/scripts. With ?text=…&culture=… it
// answers that text written in the culture's script instead, as SVG.
func (s *Server) scripts(w http.ResponseWriter, r *http.Request) {
	co, p, ok := s.countriesOf(w, r)
	if !ok {
		return
	}
	set := script.Build(p.MasterSeed(), co)
	q := r.URL.Query()
	w.Header().Set("Cache-Control", immutable)
	if text := q.Get("text"); text != "" {
		culture, _ := strconv.Atoi(q.Get("culture"))
		sc := set.Of(culture)
		if sc == nil {
			writeErr(w, http.StatusNotFound, "no such culture: a text is written in the script of a culture of this world")
			return
		}
		if len(text) > 200 {
			writeErr(w, http.StatusBadRequest, "a text of at most 200 letters")
			return
		}
		const size, pad = 40.0, 8.0
		wide := sc.Width(text, size)
		if wide <= 0 {
			writeErr(w, http.StatusBadRequest, "the text has no letter in it")
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.1f %.1f" width="%.0f" height="%.0f"><g stroke="currentColor">%s</g></svg>`,
			wide+2*pad, size+2*pad, wide+2*pad, size+2*pad, sc.Write(text, pad, size+pad, size))
		return
	}
	out := set.Scripts
	if out == nil {
		out = []script.Script{}
	}
	writeJSON(w, map[string]any{"scripts": out, "em": script.Em})
}

// lettersOf says which script each country and town of a world writes its
// name in, for a page lettered in the world's own scripts: a country in the
// script of its people, a town in that of the country it lies in.
func lettersOf(set *script.Set, co *world.Countries) map[string]export.Letterer {
	out := map[string]export.Letterer{}
	for _, c := range co.Table {
		if sc := set.Of(c.Culture); sc != nil {
			out[c.Name], out[c.CapitalName] = sc, sc
		}
	}
	for _, c := range co.Cities {
		if c.Country >= 1 && c.Country <= len(co.Table) {
			if sc := set.Of(co.Table[c.Country-1].Culture); sc != nil {
				out[c.Name] = sc
			}
		}
	}
	return out
}

// calendarOf is the calendar of a recipe's world, from its nature stage; a
// world without one counts a year of 360 days of 24 hours and has no moon.
func (s *Server) calendarOf(r *http.Request, p pipeline.Params) world.Calendar {
	if na, _ := s.need(r, p, "nature").(*world.Nature); na != nil {
		return na.Calendar
	}
	return world.Calendar{DayHours: 24, YearDays: 360}
}

// sky answers the night sky of a world: its stars, and the figures each of
// its cultures sees in them and what it calls them: GET
// /api/stages/{key}/sky. With ?chart=1 it answers the sky over one place at
// one hour instead, as SVG: &lat=… (degrees), &day=… (days from a northern
// spring equinox), &time=… (the hour there by the star as a share of the
// day, 0 midnight), &culture=… (whose names; 0 for none), &place=… (the
// title) and &w=… (pixels). &chart=read answers that sky in words, as JSON.
func (s *Server) sky(w http.ResponseWriter, r *http.Request) {
	co, p, ok := s.countriesOf(w, r)
	if !ok {
		return
	}
	sk := sky.Build(p.MasterSeed(), p.AxialTilt, co)
	q := r.URL.Query()
	chart := q.Get("chart")
	if chart == "" {
		w.Header().Set("Cache-Control", immutable)
		writeJSON(w, sk)
		return
	}
	num := func(key string, lo, hi, def float64) (float64, bool) {
		v := q.Get(key)
		if v == "" {
			return def, true
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || f < lo || f > hi {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("%s must be a number from %g to %g", key, lo, hi))
			return 0, false
		}
		return f, true
	}
	o := sky.ChartOptions{Place: q.Get("place"), Calendar: s.calendarOf(r, p)}
	if len(o.Place) > 80 {
		o.Place = o.Place[:80]
	}
	var okLat, okDay, okTime, okW bool
	var width float64
	o.LatDeg, okLat = num("lat", -90, 90, 0)
	if !okLat {
		return
	}
	if o.Day, okDay = num("day", 0, 1e7, 0); !okDay {
		return
	}
	if o.Time, okTime = num("time", 0, 1, 0); !okTime {
		return
	}
	if width, okW = num("w", 200, 4000, 760); !okW {
		return
	}
	o.Size = int(width)
	o.Culture, _ = strconv.Atoi(q.Get("culture"))
	w.Header().Set("Cache-Control", immutable)
	if chart == "read" {
		writeJSON(w, sk.Read(o))
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write(sk.Chart(o))
}

// skySection is the chapter of the book on the night sky: what each family
// of peoples sees in the stars, in the words of each.
func skySection(sk *sky.Sky, co *world.Countries) export.GazSection {
	s := export.GazSection{
		Title: "The night sky",
		Intro: fmt.Sprintf("The same %d stars stand over every country, but each people joins them up in its own way. Peoples whose languages are kin see the same figures and name them in words that are still alike.", len(sk.Stars)),
	}
	seen := map[int]bool{}
	for _, l := range sk.Lore {
		var figs []string
		for _, f := range l.Figures {
			figs = append(figs, fmt.Sprintf("%s (%s)", f.Name, f.Meaning))
		}
		// A line that starts with a name and a colon has the name set in bold.
		line := "The " + l.People + ": "
		if seen[l.Family] {
			line += "the figures of their kin, which they call "
		} else {
			line += fmt.Sprintf("%d figures, ", len(figs))
		}
		seen[l.Family] = true
		line += strings.Join(figs, ", ") + "."
		var road []string
		for _, f := range l.Figures {
			if f.Road {
				road = append(road, f.Name)
			}
		}
		if len(road) > 1 {
			line += " In the course of a year the star passes through " + listOf(road) + "."
		}
		line += fmt.Sprintf(" The pale band across the sky is %s (%s).", l.Band, l.BandMeaning)
		if l.Pole != nil {
			line += fmt.Sprintf(" They steer by %s (%s), the star that does not move.", l.Pole.Name, l.Pole.Meaning)
		} else {
			line += " No bright star marks the pole of their sky."
		}
		s.Lines = append(s.Lines, line)
	}
	return s
}

// writingSection is the chapter on the scripts of the world.
func writingSection(set *script.Set, co *world.Countries) export.GazSection {
	s := export.GazSection{
		Title: "Writing",
		Intro: "Each family of languages has a script of its own; the peoples who speak its languages all write in it.",
	}
	name := map[int]string{}
	for _, c := range co.Cultures {
		name[c.ID] = c.Name
	}
	for _, sc := range set.Scripts {
		var who []string
		for _, c := range sc.Cultures {
			if n := name[c]; n != "" {
				who = append(who, "the "+n)
			}
		}
		line := fmt.Sprintf("%s: %s", sc.Name, sc.Note)
		if len(who) > 0 {
			line += " Written by " + listOf(who) + "."
		}
		s.Lines = append(s.Lines, line)
	}
	return s
}
