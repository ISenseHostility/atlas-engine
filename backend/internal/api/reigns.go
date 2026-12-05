package api

import (
	"net/http"
	"strconv"

	"planet/internal/world"
)

// reigns serves the rulers of one state of the history, the first first:
// GET /api/stages/{key}/reigns?polity=ID. The manifest names only who rules
// each state today, or ruled it last; the whole lists are too long for it.
func (s *Server) reigns(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	h, ok := e.Out.(*world.History)
	if !ok {
		writeErr(w, http.StatusBadRequest, "reigns are read from the history stage")
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("polity"))
	if err != nil || id < 1 || id > len(h.Polities) {
		writeErr(w, http.StatusNotFound, "no such state")
		return
	}
	list := []world.Reign{}
	if id <= len(h.Reigns) && h.Reigns[id-1] != nil {
		list = h.Reigns[id-1]
	}
	p := h.Polities[id-1]
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, map[string]any{"polity": id, "name": p.Name, "empire": p.Empire, "reigns": list})
}
