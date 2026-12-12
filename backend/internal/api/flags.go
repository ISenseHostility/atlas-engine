package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"planet/internal/heraldry"
	"planet/internal/pipeline"
	"planet/internal/script"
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
	// What the flag is lettered with, where it is asked for with its
	// people's script: the name, and the culture whose script it is.
	name, culture := "", 0
	var written *world.Countries
	switch o := e.Out.(type) {
	case *world.Countries:
		if id > len(o.Table) {
			writeErr(w, http.StatusNotFound, "no such country")
			return
		}
		spec = heraldry.ForCountry(seed, o, lands(o), id-1)
		name, culture, written = o.Table[id-1].Name, o.Table[id-1].Culture, o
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
		name, culture, written = o.Polities[id-1].Name, o.Polities[id-1].Culture, co
	default:
		writeErr(w, http.StatusNotFound, "flags come from the countries and history stages")
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", immutable)
	flag := heraldry.SVG(spec, width)
	if r.URL.Query().Get("script") == "1" {
		flag = letterFlag(flag, script.Build(seed, written).Of(culture), name)
	}
	w.Write([]byte(flag))
}

// letterFlag writes a name across the foot of a flag in a script: on a pale
// band, as large as fits. A flag without a script, or a name with no letter
// in it, is left as it is.
func letterFlag(flag string, sc *script.Script, name string) string {
	band := flagBand(sc, name)
	if at := strings.LastIndex(flag, "</svg>"); at >= 0 && band != "" {
		return flag[:at] + band + flag[at:]
	}
	return flag
}

// flagBand is a name in a script on a pale band across the foot of a flag
// of heraldry's 60 by 40, to draw over the flag; "" without a script or
// for a name with no letter in it.
func flagBand(sc *script.Script, name string) string {
	if sc == nil {
		return ""
	}
	size := 6.5
	wide := sc.Width(name, size)
	if wide <= 0 {
		return ""
	}
	if room := heraldry.W - 6; wide > room {
		size *= room / wide
		wide = room
	}
	return fmt.Sprintf(`<rect x="0" y="%.2f" width="%g" height="%.2f" fill="#f4efe2" fill-opacity="0.86"/><g stroke="#1b1b1b">%s</g>`,
		heraldry.H-size-3, heraldry.W, size+3, sc.Write(name, (heraldry.W-wide)/2, heraldry.H-1.5, size))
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
