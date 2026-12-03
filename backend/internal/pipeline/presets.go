package pipeline

import (
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"strings"
)

// Preset is a starting point: a handful of settings that give a kind of
// world. Picking one sets these and puts every other setting back to its
// default; the seed stays.
type Preset struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	About  string         `json:"about"`
	Params map[string]any `json:"params"`
}

var presets = []Preset{
	{ID: "earth", Name: "Earth-like", About: "The defaults: 29% land in several continents, a 23.5° tilt, 40 countries.",
		Params: map[string]any{}},
	{ID: "water", Name: "Water world", About: "8% land: a few small continents and long chains of volcanic islands, thinly peopled.",
		Params: map[string]any{"landPct": 8.0, "cratonCount": 3, "continentalPlates": 4, "oceanicPlates": 10, "hotspots": 16,
			"islandHeight": 2.2, "countryCount": 14, "cityCount": 50, "cultureCount": 6, "seaReach": 700.0, "worldPopulation": 60.0}},
	{ID: "iceage", Name: "Ice age", About: "A dimmer star and a lower sea: ice covers about a third of the land and people keep to the warm belt.",
		Params: map[string]any{"starStrength": 0.92, "landPct": 33.0, "countryCount": 30, "cityCount": 100, "worldPopulation": 120.0}},
	{ID: "pangaea", Name: "One supercontinent", About: "All the land on one plate that never rifts: one vast continent with a dry heart, and a single ocean around it.",
		Params: map[string]any{"continentalPlates": 1, "oceanicPlates": 9, "cratonCount": 7, "plateReorg": 0.0, "monsoon": 1.5, "seaReach": 200.0}},
	{ID: "small", Name: "Many small countries", About: "200 countries of much the same size, 20 cultures and a town every few hundred km.",
		Params: map[string]any{"countryCount": 200, "capitalSpread": 0.9, "heartlandAdvantage": 0.1, "cityCount": 400, "cityPull": 60.0,
			"cultureCount": 20, "naturalBorders": 60.0, "wilderness": 0.05, "roadDensity": 0.6}},
}

// Presets lists the starting points, in menu order.
func Presets() []Preset { return append([]Preset(nil), presets...) }

// FromQuery reads a recipe from URL query values: the defaults, with every
// setting the query names laid over them, clamped into range. Keys that are
// not settings and values that do not parse are left out. given says whether
// the query named any setting at all.
func FromQuery(q url.Values) (p Params, given bool) {
	raw, _ := json.Marshal(Defaults())
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	for _, s := range specs {
		if !q.Has(s.Key) {
			continue
		}
		v := q.Get(s.Key)
		if s.Kind == "text" {
			m[s.Key], given = v, true
			continue
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			if s.Kind == "int" {
				f = math.Round(f)
			}
			m[s.Key], given = f, true
		}
	}
	raw, _ = json.Marshal(m)
	_ = json.Unmarshal(raw, &p)
	return Normalize(p), given
}

// Query writes a recipe as a URL query: the settings that differ from the
// defaults, in schema order. It is what a link to a world carries, and
// FromQuery reads it back. A custom biome table does not travel in a link.
func (p Params) Query() string {
	read := func(p Params) map[string]any {
		raw, _ := json.Marshal(p)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return m
	}
	own, def := read(p), read(Defaults())
	var parts []string
	for _, s := range specs {
		if own[s.Key] == def[s.Key] {
			continue
		}
		text := ""
		switch v := own[s.Key].(type) {
		case string:
			text = v
		case float64:
			text = strconv.FormatFloat(v, 'f', -1, 64)
		}
		parts = append(parts, s.Key+"="+url.QueryEscape(text))
	}
	return strings.Join(parts, "&")
}
