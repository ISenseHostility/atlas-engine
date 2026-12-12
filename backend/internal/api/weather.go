package api

import (
	"fmt"
	"math"
	"net/http"
	"strconv"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/render"
	"planet/internal/stages/nature"
	"planet/internal/travel"
	"planet/internal/weather"
	"planet/internal/world"
)

// The weather: what one day is like at a place, made from the final
// climate. It is no stage of its own, since a day is cheap to work out and
// there is no end of days; it is asked for by the key of any stage of the
// world, and answered from what the cache holds of that world.

// weatherMostDays is the longest run of days one request may ask for: a
// year of a planet with a short day.
const weatherMostDays = 800

// weatherOf gathers what the weather of a world is read from. cyclones says
// the hazards were at hand, so great storms blow; ok is false while the
// world has no final climate in the cache.
func (s *Server) weatherOf(p pipeline.Params) (src weather.Source, cyclones, ok bool) {
	keys := s.runner.Pipeline().Keys(p)
	cached := func(stage string) pipeline.Output {
		if e, found := s.runner.Cache().Get(keys[stage]); found {
			return e.Out
		}
		return nil
	}
	cl, _ := cached("climate").(*world.Climate)
	if cl == nil {
		return src, false, false
	}
	cal := nature.CalendarOf(p)
	src = weather.Source{Seed: p.MasterSeed(), Climate: cl, YearDays: cal.YearDays, DayHours: cal.DayHours, RadiusKm: p.RadiusKm()}
	if er, _ := cached("erosion").(*world.Erosion); er != nil && er.Level == cl.Level {
		src.Ocean = er.Ocean
	}
	if na, _ := cached("nature").(*world.Nature); na != nil && na.Level == cl.Level {
		src.Cyclone, cyclones = na.Cyclone, true
	}
	return src, cyclones, src.OK()
}

// dayArg reads a day of the clock from a request: a whole number from 0.
func dayArg(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return 0, true
	}
	day, err := strconv.Atoi(text)
	if err != nil || day < 0 || day > 100_000_000 {
		writeErr(w, http.StatusBadRequest, name+" must be a day of the clock: a whole number from 0")
		return 0, false
	}
	return day, true
}

// Forecast is the weather of a run of days at one place.
type Forecast struct {
	Lon float64 `json:"lon"` // degrees, of the cell read
	Lat float64 `json:"lat"`
	Sea bool    `json:"sea,omitempty"`
	// YearDays is the planet's own days in a year, so a reader can tell
	// where in the year a day falls.
	YearDays float64       `json:"yearDays"`
	Days     []weather.Day `json:"days"`
}

// weather answers the weather at one place: GET
// /api/stages/{key}/weather?lon=&lat=&day=&days=, for days days from day on.
func (s *Server) weather(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	lon, errLon := strconv.ParseFloat(q.Get("lon"), 64)
	lat, errLat := strconv.ParseFloat(q.Get("lat"), 64)
	if errLon != nil || errLat != nil || math.IsNaN(lon) || math.IsNaN(lat) || math.Abs(lat) > 90 || math.Abs(lon) > 360 {
		writeErr(w, http.StatusBadRequest, "lon and lat must be degrees")
		return
	}
	day, ok := dayArg(w, r, "day")
	if !ok {
		return
	}
	days := 1
	if text := q.Get("days"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > weatherMostDays {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("days must be 1 to %d", weatherMostDays))
			return
		}
		days = n
	}
	src, cyclones, ok := s.weatherOf(e.Params)
	if !ok {
		writeErr(w, http.StatusNotFound, "the weather is made from the final climate, month by month; generate the world as far as that first")
		return
	}
	g := grid.Get(src.Climate.Level)
	cell := g.Nearest(geo.FromLonLat(lon*math.Pi/180, lat*math.Pi/180))
	clon, clat := geo.LonLat(g.Pos[cell])
	out := Forecast{Lon: math.Round(clon*180/math.Pi*1000) / 1000, Lat: math.Round(clat*180/math.Pi*1000) / 1000,
		YearDays: src.YearDays, Days: src.Spell(cell, day, days)}
	out.Sea = src.Ocean != nil && src.Ocean[cell] != 0
	// Once the hazards are known the weather of a day never changes again.
	if cyclones {
		w.Header().Set("Cache-Control", immutable)
	}
	writeJSON(w, out)
}

// weatherLayer draws the sky of one day over the whole planet, as a layer
// of categories: GET /api/stages/{key}/weather/layer?day=&size=. The ids
// are those of the sky table.
func (s *Server) weatherLayer(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	day, ok := dayArg(w, r, "day")
	if !ok {
		return
	}
	size := 1024
	if q := r.URL.Query().Get("size"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || !layerSizes[n] {
			writeErr(w, http.StatusBadRequest, "size must be 256, 512, 1024, 2048, 4096 or 8192")
			return
		}
		size = n
	}
	src, cyclones, ok := s.weatherOf(e.Params)
	if !ok {
		writeErr(w, http.StatusNotFound, "the weather is made from the final climate, month by month; generate the world as far as that first")
		return
	}
	// The picture is kept with the climate it was made from.
	key := s.runner.Pipeline().Keys(e.Params)["climate"]
	name := fmt.Sprintf("weather/%d/%t@%d", day, cyclones, size)
	send := func(png []byte) {
		w.Header().Set("Content-Type", "image/png")
		if cyclones {
			w.Header().Set("Cache-Control", immutable)
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(png)))
		w.Write(png)
	}
	if png, ok := s.runner.Cache().Layer(key, name); ok {
		send(png)
		return
	}
	v, err, _ := s.render.Do(key+"/"+name, func() (any, error) {
		png, err := render.Category(src.Climate.Level, src.Layer(day), size)
		if err == nil {
			s.runner.Cache().PutLayer(key, name, png)
		}
		return png, err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	send(v.([]byte))
}

// journey follows a journey between two towns day by day from a moment of
// the clock: GET /api/stages/{key}/journey?from=&to=&start=&avoid=. The key
// is the countries stage's, as for the profile; start is the clock in days
// at longitude 0, such as 12.375 for nine in the morning of day 13.
func (s *Server) journey(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	tw, from, to, ok := s.travelWorld(w, r, e)
	if !ok {
		return
	}
	start := 0.0
	if text := r.URL.Query().Get("start"); text != "" {
		v, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(v) || v < 0 || v > 100_000_000 {
			writeErr(w, http.StatusBadRequest, "start must be the clock in days, from 0")
			return
		}
		start = v
	}
	src, _, ok := s.weatherOf(e.Params)
	if !ok {
		writeErr(w, http.StatusNotFound, "a journey day by day needs the weather, and that the final climate, month by month; generate the world as far as that first")
		return
	}
	found, err := travel.Between(tw, from, to)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, tw.SetOut(found, src, start))
}
