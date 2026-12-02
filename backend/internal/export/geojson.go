package export

import (
	"encoding/json"

	"planet/internal/geo"
	"planet/internal/world"
)

type geometry struct {
	Type        string `json:"type"`
	Coordinates any    `json:"coordinates"`
}

type gjFeature struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
	Geometry   geometry       `json:"geometry"`
}

type collection struct {
	Type     string      `json:"type"`
	Name     string      `json:"name"`
	Features []gjFeature `json:"features"`
}

func rounded(parts [][][2]float64) [][][2]float64 {
	out := make([][][2]float64, len(parts))
	for i, part := range parts {
		out[i] = make([][2]float64, len(part))
		for k, p := range part {
			out[i][k] = [2]float64{round4(p[0]), round4(p[1])}
		}
	}
	return out
}

// multiLine gathers several lines on the sphere into one MultiLineString.
func multiLine(lines [][]geo.Vec3) geometry {
	parts := [][][2]float64{}
	for _, l := range lines {
		parts = append(parts, rounded(degrees(l))...)
	}
	return geometry{Type: "MultiLineString", Coordinates: parts}
}

func point(lon, lat float64) geometry {
	return geometry{Type: "Point", Coordinates: [2]float64{round4(lon), round4(lat)}}
}

// GeoJSON writes the map as one FeatureCollection in lon/lat degrees. Every
// feature has a "kind": coast, lakeshore, country, border, river, road,
// capital, city, place or sight. A place is a named piece of geography; its
// "type" says which (ocean, sea, lake, river, range, desert, island,
// continent). A sight is a pinned natural wonder, with its type and a note.
//
// Outlines are lines, not polygons: a country is the MultiLineString around
// it. No line crosses the antimeridian; one that would is cut there.
func GeoJSON(m *Map) ([]byte, error) {
	s := outline(m)
	co := m.Countries
	fc := collection{Type: "FeatureCollection", Name: m.Seed, Features: []gjFeature{}}
	add := func(kind string, props map[string]any, g geometry) {
		if props == nil {
			props = map[string]any{}
		}
		props["kind"] = kind
		fc.Features = append(fc.Features, gjFeature{Type: "Feature", Properties: props, Geometry: g})
	}
	add("coast", nil, multiLine(s.land))
	add("lakeshore", nil, multiLine(s.lakes))
	for _, c := range co.Table {
		add("country", map[string]any{
			"id": c.ID, "name": c.Name, "capital": c.CapitalName, "areaKm2": c.AreaKm2,
			"population": c.Population, "habitability": c.Habitability, "language": language(co, c.Culture),
		}, multiLine(s.country[int32(c.ID)]))
	}
	add("border", nil, multiLine(s.borders))
	for _, r := range m.Rivers {
		discharge := 0.0
		if n := len(r.Points); n > 0 {
			discharge = float64(r.Points[n-1][2])
		}
		add("river", map[string]any{"order": r.Order, "discharge": round4(discharge)},
			geometry{Type: "MultiLineString", Coordinates: rounded(riverLine(r))})
	}
	for _, r := range co.Roads {
		add("road", nil, geometry{Type: "MultiLineString", Coordinates: rounded(roadLine(r))})
	}
	for _, c := range co.Table {
		add("capital", map[string]any{"name": c.CapitalName, "country": c.Name, "population": c.CapitalPopulation},
			point(c.CapitalLon, c.CapitalLat))
	}
	for _, c := range co.Cities {
		props := map[string]any{"name": c.Name, "population": c.Population}
		if c.Country > 0 && c.Country <= len(co.Table) {
			props["country"] = co.Table[c.Country-1].Name
		}
		add("city", props, point(c.Lon, c.Lat))
	}
	for _, f := range co.Features {
		// Size is km², or km of length for a river.
		add("place", map[string]any{"type": f.Kind, "name": f.Name, "size": f.Size}, point(f.Lon, f.Lat))
	}
	for _, v := range co.Sights {
		add("sight", map[string]any{"type": v.Kind, "name": v.Name, "note": v.Note, "major": v.Major}, point(v.Lon, v.Lat))
	}
	return json.Marshal(fc)
}

// language is the name of a culture by id, or "" for none.
func language(co *world.Countries, id int) string {
	if id >= 1 && id <= len(co.Cultures) {
		return co.Cultures[id-1].Name
	}
	return ""
}
