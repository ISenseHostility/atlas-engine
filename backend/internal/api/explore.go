package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"planet/internal/explore"
	"planet/internal/render"
	"planet/internal/world"
)

// exploreSurfaceLevel is the surface grid a seed is looked over at: the
// coarsest, about 55 km. The plates and their drift are worked out at the
// recipe's own detail, so the continents are the ones Generate makes (and
// stay cached for it); only the fine terrain and the coast are rougher.
const exploreSurfaceLevel = 7

// exploreTimeout bounds one look at a seed.
const exploreTimeout = 90 * time.Second

// Explored is one seed looked over: a small picture and its sums.
type Explored struct {
	Seed  string        `json:"seed"`
	Stats explore.Stats `json:"stats"`
	// Thumb is a 320 × 160 picture of the world as a data: URL.
	Thumb string `json:"thumb"`
}

// explore works a recipe out as far as its sea level, coarsely, and sums it
// up: POST /api/explore with the recipe (its seed being the one to look at).
func (s *Server) explore(w http.ResponseWriter, r *http.Request) {
	p, _, ok := readParams(w, r)
	if !ok {
		return
	}
	p.SurfaceLevel = max(exploreSurfaceLevel, p.TectonicLevel)
	// The explorer compares what seeds make: a drawn sketch or an imported
	// world would make them all the same.
	p.Sketch, p.Brushes, p.ImportID = "", "", ""
	key := s.runner.Pipeline().Keys(p)["sealevel"]
	const name = "explore"
	if raw, ok := s.runner.Cache().Layer(key, name); ok {
		w.Header().Set("Content-Type", "application/json")
		w.Write(raw)
		return
	}
	select {
	case s.exploring <- struct{}{}:
		defer func() { <-s.exploring }()
	case <-r.Context().Done():
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), exploreTimeout)
	defer cancel()
	out, err := s.runner.Compute(ctx, p, "sealevel")
	if err != nil {
		if r.Context().Err() == nil {
			writeErr(w, http.StatusInternalServerError, "could not work this seed out: "+err.Error())
		}
		return
	}
	sl := out.(*world.SeaLevel)
	sf, err := s.runner.Compute(ctx, p, "surface")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	elev := sf.(*world.Surface).Elevation
	png := render.Preview(320, sl.Level, p.RadiusKm(), elev, sl.SeaLevel, sl.Ocean, nil, nil, nil)
	raw, _ := json.Marshal(Explored{
		Seed:  p.Seed,
		Stats: explore.Summarize(sl.Level, elev, sl.SeaLevel, sl.Ocean),
		Thumb: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
	})
	s.runner.Cache().PutLayer(key, name, raw)
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw)
}
