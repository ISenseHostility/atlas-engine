package api

import (
	"math"
	"net/http"
	"strconv"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/koppen"
	"planet/internal/stages/climate"
	"planet/internal/world"
)

// ClimateChart is the year at one place: what a climate chart draws.
type ClimateChart struct {
	Lon float64 `json:"lon"` // degrees, of the cell read
	Lat float64 `json:"lat"`
	// Temp is each month's mean temperature, °C; Rain each month's rain and
	// snow, mm. Month 0 starts at the northern spring equinox.
	Temp [12]float64 `json:"temp"`
	Rain [12]float64 `json:"rain"`
	// The year's mean temperature and its total rain.
	TempMean float64 `json:"tempMean"`
	RainYear float64 `json:"rainYear"`
	// Swing is each month's daily swing, °C: an afternoon is about half of
	// it warmer than the month's mean and the hour before dawn half of it
	// colder. A dry month swings more than a wet one. SwingMean is the
	// year's. Both are missing where the climate does not know the swing.
	Swing     *[12]float64 `json:"swing,omitempty"`
	SwingMean float64      `json:"swingMean,omitempty"`
	// The Köppen class, "" where there is none (the sea).
	Code string `json:"code,omitempty"`
	Zone string `json:"zone,omitempty"`
	// Height above the sea, m, and whether the place is under the sea; only
	// when the terrain of the same world is still cached.
	Height *float64 `json:"height,omitempty"`
	Sea    bool     `json:"sea,omitempty"`
}

// ChartAt reads the twelve months of a final climate at the cell nearest a
// point given in degrees. ok is false for a climate without months.
func ChartAt(c *world.Climate, lonDeg, latDeg float64) (ClimateChart, int32, bool) {
	var out ClimateChart
	if len(c.TempMonth) != 12 || len(c.PrecipMonth) != 12 {
		return out, -1, false
	}
	g := grid.Get(c.Level)
	cell := g.Nearest(geo.FromLonLat(lonDeg*math.Pi/180, latDeg*math.Pi/180))
	lon, lat := geo.LonLat(g.Pos[cell])
	out.Lon, out.Lat = math.Round(lon*180/math.Pi*1000)/1000, math.Round(lat*180/math.Pi*1000)/1000
	for m := 0; m < 12; m++ {
		out.Temp[m] = math.Round(float64(c.TempMonth[m][cell])*10) / 10
		out.Rain[m] = math.Round(float64(max(0, c.PrecipMonth[m][cell])))
		out.TempMean += float64(c.TempMonth[m][cell]) / 12
		out.RainYear += float64(max(0, c.PrecipMonth[m][cell]))
	}
	out.TempMean = math.Round(out.TempMean*10) / 10
	out.RainYear = math.Round(out.RainYear)
	if int(cell) < len(c.Swing) {
		// The year's swing, shared out among the months by how dry each is.
		year := float64(c.Swing[cell])
		var damp [12]float64
		mean := 0.0
		for m := range damp {
			damp[m] = climate.SwingMoisture(float64(c.PrecipMonth[m][cell]))
			mean += damp[m] / 12
		}
		var swing [12]float64
		for m := range swing {
			swing[m] = math.Round(year*damp[m]/mean*10) / 10
		}
		out.Swing, out.SwingMean = &swing, math.Round(year*10)/10
	}
	return out, cell, true
}

// climate answers the climate chart of one place: the twelve months of the
// final climate at the cell nearest lon, lat (degrees).
func (s *Server) climate(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	c, ok := e.Out.(*world.Climate)
	if !ok {
		writeErr(w, http.StatusNotFound, "climate charts come from the climate stage")
		return
	}
	lon, errLon := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
	lat, errLat := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	if errLon != nil || errLat != nil || math.IsNaN(lon) || math.IsNaN(lat) || math.Abs(lat) > 90 || math.Abs(lon) > 360 {
		writeErr(w, http.StatusBadRequest, "lon and lat must be degrees")
		return
	}
	chart, cell, ok := ChartAt(c, lon, lat)
	if !ok {
		writeErr(w, http.StatusNotFound, "this climate has no months: it is the pass before erosion")
		return
	}
	// The terrain says whether the place is land, and so whether it has a class.
	sea := false
	if er, found := s.runner.Cache().Get(s.runner.Pipeline().Keys(e.Params)["erosion"]); found {
		if o, isErosion := er.Out.(*world.Erosion); isErosion && o.Level == c.Level {
			h := math.Round(float64(o.Elevation[cell] - o.SeaLevel))
			chart.Height = &h
			sea = o.Ocean[cell] != 0
			chart.Sea = sea
		}
	}
	if !sea {
		if id := koppen.ClassifyMonths(chart.Temp, chart.Rain); id > 0 && int(id) <= len(koppen.Classes) {
			k := koppen.Classes[id-1]
			chart.Code, chart.Zone = k.Code, k.Name
		}
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, chart)
}
