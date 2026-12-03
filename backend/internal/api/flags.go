package api

import (
	"net/http"
	"strconv"
	"strings"

	"planet/internal/heraldry"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// flag serves the flag of a country (on a countries stage key) or of a state
// of the history (on a history stage key) as SVG: /flags/{id}.svg, where id
// is the country's id or the polity's.
func (s *Server) flag(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	id, err := strconv.Atoi(strings.TrimSuffix(r.PathValue("id"), ".svg"))
	if err != nil || id < 1 {
		writeErr(w, http.StatusBadRequest, "a flag is asked for by the id of its country or state")
		return
	}
	width := 120
	if q := r.URL.Query().Get("w"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n >= 12 && n <= 2400 {
			width = n
		}
	}
	p := e.Params
	seed := p.MasterSeed()
	lands := func(co *world.Countries) []heraldry.Land {
		bi, _ := s.need(r, p, "biomes").(*world.Biomes)
		return heraldry.CountryLands(co, bi)
	}
	var spec heraldry.Spec
	switch o := e.Out.(type) {
	case *world.Countries:
		if id > len(o.Table) {
			writeErr(w, http.StatusNotFound, "no such country")
			return
		}
		spec = heraldry.ForCountry(seed, o, lands(o), id-1)
	case *world.History:
		if id > len(o.Polities) {
			writeErr(w, http.StatusNotFound, "no such state")
			return
		}
		co, _ := s.need(r, p, "countries").(*world.Countries)
		if co == nil {
			writeErr(w, http.StatusInternalServerError, "could not rebuild the countries of this world")
			return
		}
		spec = heraldry.ForPolity(seed, o, co, lands(co), id-1)
	default:
		writeErr(w, http.StatusNotFound, "flags come from the countries and history stages")
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", immutable)
	w.Write([]byte(heraldry.SVG(spec, width)))
}

// need returns a stage's output for a recipe, computing it (and whatever it
// needs) if the cache has let it go; nil if it cannot.
func (s *Server) need(r *http.Request, p pipeline.Params, stage string) pipeline.Output {
	out, err := s.runner.Compute(r.Context(), p, stage)
	if err != nil {
		return nil
	}
	return out
}
