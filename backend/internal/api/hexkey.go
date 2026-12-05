package api

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"planet/internal/export"
	"planet/internal/region"
	"planet/internal/world"
)

// The key to a hex map, for the table: one row a hex, as CSV for a
// spreadsheet or JSON for a tool. It goes with the hex atlas of the same
// options, and numbers the hexes as the map does.

// table is a key's rows as text: the column names, then a row a hex.
type table [][]string

func (t table) csv() []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	_ = w.WriteAll(t)
	return buf.Bytes()
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return ""
}

func number(v float64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// sendKey answers with a key as the format asks: rows for JSON, t for CSV.
func sendKey(w http.ResponseWriter, format, stem string, rows any, about map[string]any, t table) {
	if format == "json" {
		about["hexes"] = rows
		data, err := json.MarshalIndent(about, "", " ")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		attach(w, "application/json", stem+"-hexkey.json", data)
		return
	}
	attach(w, "text/csv; charset=utf-8", stem+"-hexkey.csv", t.csv())
}

func keyFormat(w http.ResponseWriter, r *http.Request) (string, bool) {
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "json" {
		writeErr(w, http.StatusBadRequest, "format must be csv or json")
		return "", false
	}
	return format, true
}

// exportHexKey is the key to the world's hex atlas:
// GET /api/export/hexkey?key=…&format=csv|json&hexes=…&bbox=…&paper=…&orient=….
func (s *Server) exportHexKey(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format, ok := keyFormat(w, r)
	if !ok {
		return
	}
	o := export.AtlasOptions{Style: export.StyleHex, Paper: q.Get("paper"), Orient: q.Get("orient")}
	if v := q.Get("hexes"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "hexes must be a whole number from 8 to 200")
			return
		}
		o.Hexes = n
	}
	if v := q.Get("bbox"); v != "" {
		b, err := export.ParseBBox(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		o.BBox = b
	}
	// Check the options before any work is done on the world.
	if _, err := export.HexKey(nil, o); err != nil && !errors.Is(err, export.ErrNoWorld) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	p, need, ok := s.exported(w, r)
	if !ok {
		return
	}
	er, _ := need("erosion").(*world.Erosion)
	hy, _ := need("hydrology").(*world.Hydrology)
	bi, _ := need("biomes").(*world.Biomes)
	co, _ := need("countries").(*world.Countries)
	if er == nil || hy == nil || bi == nil || co == nil {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	aw := export.NewAtlasWorld(p.Seed, er, hy, bi, co)
	// The ruins are the chronicle's, where this world has one: a key is not
	// worth working the whole history out for.
	if e, found := s.runner.Cache().Get(s.runner.Pipeline().Keys(p)["chronicle"]); found {
		if ch, _ := e.Out.(*world.Chronicle); ch != nil {
			for _, ru := range ch.Ruins {
				aw.Ruins = append(aw.Ruins, export.HexNote{Name: ru.Name, Lon: ru.Lon, Lat: ru.Lat, People: ru.People})
			}
		}
	}
	rows, err := export.HexKey(aw, o)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	t := table{{"hex", "col", "row", "lon", "lat", "terrain", "country", "river", "road", "settlement", "kind", "people", "sights", "ruin", "minority"}}
	for _, h := range rows {
		t = append(t, []string{h.Hex, strconv.Itoa(h.Col), strconv.Itoa(h.Row), strconv.FormatFloat(h.Lon, 'f', -1, 64), strconv.FormatFloat(h.Lat, 'f', -1, 64),
			h.Terrain, h.Country, number(float64(h.River)), yesNo(h.Road), h.Settlement, h.Kind, number(math.Round(h.People)), strings.Join(h.Sights, "; "),
			h.Ruin, h.Minority})
	}
	about := map[string]any{"seed": p.Seed, "columns": map[string]string{
		"river":    "the Strahler order of the largest river through the hex that the map draws, 0 for none",
		"kind":     "capital or city",
		"ruin":     "the ruin in the hex that held the most people in its day, and how many more ruins the hex holds; empty for a world generated short of its chronicle",
		"minority": "the people of the hex where they are not the people of its country",
	}}
	sendKey(w, format, fileStem(p.Seed), rows, about, t)
}

// regionHexKey is the key to a region's hex atlas:
// GET /api/regions/{id}/hexkey?format=csv|json&hexKm=….
func (s *Server) regionHexKey(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format, ok := keyFormat(w, r)
	if !ok {
		return
	}
	hexKm := 0.0
	if v := q.Get("hexKm"); v != "" {
		km, err := strconv.ParseFloat(v, 64)
		if err != nil || !(km > 0) || math.IsInf(km, 0) {
			writeErr(w, http.StatusBadRequest, "hexKm must be a number of km above 0")
			return
		}
		hexKm = km
	}
	reg, ok := s.regionOf(w, r)
	if !ok {
		return
	}
	rows := reg.HexKey(hexKm)
	t := table{{"hex", "col", "row", "lon", "lat", "terrain", "relief", "fields", "country", "river_m3s", "road", "bridge", "settlement", "kind", "people", "sights", "ruin", "minority"}}
	for _, h := range rows {
		t = append(t, []string{h.Hex, strconv.Itoa(h.Col), strconv.Itoa(h.Row), strconv.FormatFloat(h.Lon, 'f', -1, 64), strconv.FormatFloat(h.Lat, 'f', -1, 64),
			h.Terrain, h.Relief, yesNo(h.Fields), h.Country, number(h.River), h.Road, yesNo(h.Bridge), h.Settlement, h.Kind, number(math.Round(h.People)),
			strings.Join(h.Sights, "; "), h.Ruin, h.Minority})
	}
	km := region.HexKmFor(reg.SizeKm, hexKm)
	about := map[string]any{"lon": reg.Lon, "lat": reg.Lat, "sizeKm": reg.SizeKm, "hexKm": km, "columns": map[string]string{
		"river":    "the flow of the largest river through the hex, m³/s, 0 for none",
		"road":     "road for a road of the world, track for a village track",
		"kind":     "capital, town or village",
		"ruin":     "the ruin in the hex: a lost town, the court of a fallen state or what a disaster left; empty without a history",
		"minority": "the people of the hex when they are not the people of its country",
	}}
	sendKey(w, format, fmt.Sprintf("region-%s-%gkm", regionPlace(reg), reg.SizeKm), rows, about, t)
}
