package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"planet/internal/export"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/render"
	"planet/internal/world"
)

// The world as map tiles: a ZIP that unpacks into a folder a web map reads.
// The tiles are the usual pyramid, tiles/{z}/{x}/{y}, in Web Mercator; with
// them come the lines and names of the map as data, a page that shows the
// lot with Leaflet, and the two files that tell other map software where
// the tiles are.

// tileSource is how wide the flat picture is that the tiles are cut from:
// as fine as the tiles of zoom 4, and about what the world's cells hold.
const tileSource = 4096

// exportTiles downloads the tile pyramid:
// GET /api/export/tiles?key=…&zoom=5&format=jpg|png.
func (s *Server) exportTiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	zoom := 5
	if v := q.Get("zoom"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > render.MaxTileZoom {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("zoom must be a whole number from 0 to %d: the deepest zoom to cut tiles for", render.MaxTileZoom))
			return
		}
		zoom = n
	}
	format := q.Get("format")
	if format == "" {
		format = "jpg"
	}
	if format != "jpg" && format != "png" {
		writeErr(w, http.StatusBadRequest, "format must be jpg or png")
		return
	}
	p, need, ok := s.exported(w, r)
	if !ok {
		return
	}
	er, _ := need("erosion").(*world.Erosion)
	hy, _ := need("hydrology").(*world.Hydrology)
	bi, _ := need("biomes").(*world.Biomes)
	if er == nil || hy == nil || bi == nil {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	// The lines and names are the countries'; a world without them has tiles alone.
	co, _ := need("countries").(*world.Countries)

	pyramid := render.NewPyramid(render.Flat(tileSource, er.Level, p.RadiusKm(), er.Elevation, er.SeaLevel, er.Ocean, bi.Biome, bi.Table, hy.Lake))
	type tile struct {
		z, x, y int
		data    []byte
	}
	var tiles []tile
	for z := 0; z <= zoom; z++ {
		for x := 0; x < 1<<z; x++ {
			for y := 0; y < 1<<z; y++ {
				tiles = append(tiles, tile{z: z, x: x, y: y})
			}
		}
	}
	var failed error
	var mu sync.Mutex
	ctx := r.Context()
	par.Do(len(tiles), func(i int) {
		if ctx.Err() != nil {
			return
		}
		t := &tiles[i]
		img, err := pyramid.Tile(t.z, t.x, t.y)
		if err == nil {
			t.data, err = render.EncodeTile(img, format)
		}
		if err != nil {
			mu.Lock()
			failed = err
			mu.Unlock()
		}
	})
	if ctx.Err() != nil {
		return
	}
	if failed != nil {
		writeErr(w, http.StatusInternalServerError, failed.Error())
		return
	}

	title := p.Seed
	if title == "" {
		title = "An unnamed world"
	}
	about := tilesAbout{Name: title, Format: format, MaxZoom: zoom, RadiusKm: math.Round(p.RadiusKm()), Attribution: "Made with Atlas Engine"}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	now := time.Now()
	put := func(name string, method uint16, data []byte) {
		out, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: now})
		if err == nil {
			_, err = out.Write(data)
		}
		if err != nil && failed == nil {
			failed = err
		}
	}
	mapJS, err := tilesMapData(about, p, er, hy, co)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	put("index.html", zip.Deflate, []byte(strings.ReplaceAll(tilesPage, "{{title}}", html.EscapeString(title))))
	put("map.js", zip.Deflate, mapJS)
	put("tiles.json", zip.Deflate, about.tileJSON())
	put("style.json", zip.Deflate, about.mapLibreStyle())
	put("README.txt", zip.Deflate, []byte(about.readme(len(tiles), co != nil)))
	for _, t := range tiles {
		// A tile is packed already.
		put(fmt.Sprintf("tiles/%d/%d/%d.%s", t.z, t.x, t.y, format), zip.Store, t.data)
	}
	if err := zw.Close(); err != nil && failed == nil {
		failed = err
	}
	if failed != nil {
		writeErr(w, http.StatusInternalServerError, failed.Error())
		return
	}
	attach(w, "application/zip", fileStem(p.Seed)+"-tiles.zip", buf.Bytes())
}

// tilesAbout is what the files beside the tiles say of them.
type tilesAbout struct {
	Name        string  `json:"name"`
	Format      string  `json:"format"`
	MaxZoom     int     `json:"maxZoom"`
	RadiusKm    float64 `json:"radiusKm"`
	Attribution string  `json:"attribution"`
}

func (a tilesAbout) template() string { return "tiles/{z}/{x}/{y}." + a.Format }

// tileJSON describes the tiles as TileJSON 3.0.0, which most map software reads.
func (a tilesAbout) tileJSON() []byte {
	data, _ := json.MarshalIndent(map[string]any{
		"tilejson": "3.0.0", "name": a.Name, "version": "1.0.0", "scheme": "xyz",
		"description": fmt.Sprintf("The world of seed %s, on a planet of %g km radius. Longitude and latitude are the world's own.", a.Name, a.RadiusKm),
		"tiles":       []string{a.template()}, "minzoom": 0, "maxzoom": a.MaxZoom,
		"bounds": []float64{-180, -render.MercatorLimit, 180, render.MercatorLimit}, "center": []float64{0, 0, 1},
		"attribution": a.Attribution,
	}, "", " ")
	return data
}

// mapLibreStyle is a style for MapLibre GL that draws the tiles and nothing else.
func (a tilesAbout) mapLibreStyle() []byte {
	data, _ := json.MarshalIndent(map[string]any{
		"version": 8, "name": a.Name,
		"sources": map[string]any{"world": map[string]any{
			"type": "raster", "tiles": []string{a.template()}, "tileSize": render.TileSize, "minzoom": 0, "maxzoom": a.MaxZoom, "attribution": a.Attribution,
		}},
		"layers": []any{map[string]any{"id": "world", "type": "raster", "source": "world"}},
	}, "", " ")
	return data
}

func (a tilesAbout) readme(tiles int, named bool) string {
	lines := []string{
		"Map tiles: " + a.Name,
		"",
		"The world as a web map. Made with Atlas Engine.",
		"",
		"index.html   Open it to look round the world: it shows the tiles with Leaflet,",
		"             which it fetches from unpkg.com, so it needs the internet once.",
		fmt.Sprintf("tiles/       %d tiles, %s: zoom 0 to %d, 256 pixels a side, Web Mercator (EPSG:3857),", tiles, strings.ToUpper(a.Format), a.MaxZoom),
		"             named tiles/{z}/{x}/{y}." + a.Format + " with y counted from the north (XYZ, not TMS).",
	}
	if named {
		lines = append(lines, "map.js       The borders, rivers, roads and names the page draws over the tiles, as",
			"             window.ATLAS_MAP: lines is GeoJSON, names a list of points.")
	} else {
		lines = append(lines, "map.js       What the page needs to know of the tiles. This world has no countries yet,",
			"             so there are no borders or names to draw over them.")
	}
	lines = append(lines,
		"tiles.json   The tiles described as TileJSON 3.0.0.",
		"style.json   A MapLibre GL style that draws the tiles.",
		"",
		"Longitude and latitude are the world's own, the same as everywhere else in",
		"Atlas Engine. The tiles end at 85.05 degrees north and south, as every web",
		"map does. Map software measures distances as on Earth, 6,371 km in radius:",
		fmt.Sprintf("this planet's is %g km, so multiply what it says by %.3f.", a.RadiusKm, a.RadiusKm/6371),
		"",
		"In Leaflet:",
		"",
		"  L.tileLayer('"+a.template()+"', { maxNativeZoom: "+strconv.Itoa(a.MaxZoom)+", noWrap: true }).addTo(map);",
		"",
		"In MapLibre GL, with the folder on a web server:",
		"",
		"  new maplibregl.Map({ container: 'map', style: 'style.json' });",
		"",
		"style.json and tiles.json name the tiles by a path beside themselves. Where",
		"your map software wants a full address, put the folder's in front of it:",
		"https://example.org/world/"+a.template(),
		"",
	)
	return strings.Join(lines, "\r\n")
}

// tilesMapData is map.js: what the page draws over the tiles.
func tilesMapData(about tilesAbout, p pipeline.Params, er *world.Erosion, hy *world.Hydrology, co *world.Countries) ([]byte, error) {
	type name struct {
		Kind string  `json:"kind"`
		Name string  `json:"name"`
		Lon  float64 `json:"lon"`
		Lat  float64 `json:"lat"`
		// Size ranks names of a kind: people for a town or a country, km² (km for a river) for a place.
		Size float64 `json:"size,omitempty"`
		Type string  `json:"type,omitempty"`
	}
	out := struct {
		tilesAbout
		Lines json.RawMessage `json:"lines"`
		Names []name          `json:"names"`
	}{tilesAbout: about, Lines: json.RawMessage(`{"type":"FeatureCollection","features":[]}`), Names: []name{}}
	if co != nil {
		data, err := export.GeoJSON(&export.Map{Seed: p.Seed, Level: er.Level, Ocean: er.Ocean, Lake: hy.Lake, Rivers: hy.Rivers, Countries: co})
		if err != nil {
			return nil, err
		}
		var all struct {
			Type     string `json:"type"`
			Features []struct {
				Type       string          `json:"type"`
				Properties map[string]any  `json:"properties"`
				Geometry   json.RawMessage `json:"geometry"`
			} `json:"features"`
		}
		if err := json.Unmarshal(data, &all); err != nil {
			return nil, err
		}
		kept := all.Features[:0]
		for _, f := range all.Features {
			switch f.Properties["kind"] {
			case "border", "river", "road":
				kept = append(kept, f)
			}
		}
		all.Features = kept
		if out.Lines, err = json.Marshal(all); err != nil {
			return nil, err
		}
		round := func(v float64) float64 { return math.Round(v*1000) / 1000 }
		for _, c := range co.Table {
			out.Names = append(out.Names, name{Kind: "country", Name: c.Name, Lon: round(c.LabelLon), Lat: round(c.LabelLat), Size: math.Round(c.Population)})
			if c.CapitalName != "" {
				out.Names = append(out.Names, name{Kind: "capital", Name: c.CapitalName, Lon: round(c.CapitalLon), Lat: round(c.CapitalLat), Size: math.Round(c.CapitalPopulation)})
			}
		}
		for _, c := range co.Cities {
			out.Names = append(out.Names, name{Kind: "city", Name: c.Name, Lon: round(c.Lon), Lat: round(c.Lat), Size: math.Round(c.Population)})
		}
		for _, f := range co.Features {
			out.Names = append(out.Names, name{Kind: "place", Type: f.Kind, Name: f.Name, Lon: round(f.Lon), Lat: round(f.Lat), Size: math.Round(f.Size)})
		}
	}
	data, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return append(append([]byte("window.ATLAS_MAP = "), data...), ";\n"...), nil
}

// tilesPage is index.html: the tiles in Leaflet, with the lines and names
// of map.js over them. Names are put in as text, never as markup.
const tilesPage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{title}}</title>
<link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css">
<style>
html, body, #map { height: 100%; margin: 0; }
body { background: #0b1220; font: 14px/1.4 system-ui, -apple-system, "Segoe UI", sans-serif; }
#map { background: #0b1220; }
#missing { position: absolute; inset: 0; display: grid; place-items: center; color: #dfe5ee; padding: 2em; text-align: center; }
.name { color: #fff; white-space: nowrap; text-shadow: 0 0 3px #05080d, 0 0 3px #05080d, 0 0 2px #05080d; pointer-events: none; }
.name span { position: absolute; transform: translate(-50%, -50%); }
.name.country span { font-weight: 600; letter-spacing: .14em; text-transform: uppercase; font-size: 13px; }
.name.capital span, .name.city span { transform: translate(7px, -50%); font-size: 12px; }
.name.capital span { font-weight: 600; }
.name.capital::before, .name.city::before { content: ""; position: absolute; left: -3px; top: -3px; width: 5px; height: 5px; border-radius: 50%; background: #fff; border: 1px solid #1b1b1b; }
.name.capital::before { left: -4px; top: -4px; width: 7px; height: 7px; }
.name.place span { font-style: italic; font-size: 12px; color: #dbe7f5; }
</style>
</head>
<body>
<div id="map"></div>
<script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js"></script>
<script src="map.js"></script>
<script>
(function () {
  var W = window.ATLAS_MAP;
  if (!window.L || !W) {
    var note = document.createElement('p');
    note.id = 'missing';
    note.textContent = window.L ? 'map.js is missing: keep index.html beside it.' : 'The map could not be shown: Leaflet did not load from unpkg.com. The tiles are in the tiles folder all the same.';
    document.body.appendChild(note);
    return;
  }
  var limit = 85.0511;
  var map = L.map('map', { minZoom: 0, maxZoom: W.maxZoom + 2, maxBounds: [[-limit, -180], [limit, 180]], maxBoundsViscosity: 1, zoomSnap: 0.5 });
  map.attributionControl.setPrefix(false);
  L.tileLayer('tiles/{z}/{x}/{y}.' + W.format, { maxNativeZoom: W.maxZoom, noWrap: true, bounds: [[-limit, -180], [limit, 180]], attribution: W.attribution }).addTo(map);
  map.fitBounds([[-60, -180], [72, 180]]);

  // Each layer shows from a zoom on, so the whole world is not crowded.
  var layers = [];
  function from(zoom, layer) {
    layers.push({ zoom: zoom, layer: layer });
    return layer;
  }
  function lines(kind, style, keep) {
    return L.geoJSON(W.lines, {
      interactive: false,
      filter: function (f) { return f.properties.kind === kind && (!keep || keep(f.properties)); },
      style: style
    });
  }
  var top = 1;
  W.lines.features.forEach(function (f) { if (f.properties.kind === 'river') top = Math.max(top, f.properties.order || 1); });
  var river = function (f) { return { color: '#3f86c9', weight: 0.6 + 0.45 * Math.max(0, (f.properties.order || 1) - top + 4), opacity: 0.9 }; };
  var rivers = L.layerGroup([
    from(0, lines('river', river, function (p) { return p.order >= top - 1; })),
    from(3, lines('river', river, function (p) { return p.order === top - 2; })),
    from(4, lines('river', river, function (p) { return p.order === top - 3; })),
    from(5, lines('river', river, function (p) { return p.order < top - 3; }))
  ]);
  var borders = lines('border', { color: '#1b1b1b', weight: 1.4, opacity: 0.75, dashArray: '5 4' });
  var roads = L.layerGroup([from(4, lines('road', { color: '#f1e3b8', weight: 1.1, opacity: 0.8 }))]);

  function names(kind, zoomOf) {
    var byZoom = {};
    W.names.forEach(function (n, i) {
      if (n.kind !== kind) return;
      var span = document.createElement('span');
      span.textContent = n.name;
      var z = zoomOf(n, i);
      (byZoom[z] = byZoom[z] || []).push(L.marker([n.lat, n.lon], { interactive: false, keyboard: false, icon: L.divIcon({ className: 'name ' + kind, html: span, iconSize: [0, 0] }) }));
    });
    return L.layerGroup(Object.keys(byZoom).map(function (z) { return from(Number(z), L.layerGroup(byZoom[z])); }));
  }
  // The larger a thing of its kind, the sooner its name shows.
  function ranked(kind, steps) {
    var sizes = W.names.filter(function (n) { return n.kind === kind; }).map(function (n) { return n.size || 0; }).sort(function (a, b) { return b - a; });
    return function (n) {
      var rank = sizes.indexOf(n.size || 0);
      for (var k = 0; k < steps.length; k++) if (rank < steps[k][0]) return steps[k][1];
      return steps[steps.length - 1][1] + 1;
    };
  }
  var countries = names('country', ranked('country', [[12, 1], [40, 2], [1e9, 3]]));
  var capitals = names('capital', ranked('capital', [[20, 3], [1e9, 4]]));
  var cities = names('city', ranked('city', [[60, 5], [1e9, 6]]));
  var places = names('place', ranked('place', [[10, 2], [40, 3], [120, 4], [1e9, 5]]));

  var overlays = { 'Borders': borders, 'Rivers': rivers, 'Roads': roads, 'Countries': countries, 'Capitals': capitals, 'Towns': cities, 'Seas, ranges and rivers': places };
  if (W.names.length || W.lines.features.length) {
    Object.keys(overlays).forEach(function (k) { overlays[k].addTo(map); });
    L.control.layers(null, overlays, { collapsed: true }).addTo(map);
  }
  function show() {
    var z = map.getZoom();
    layers.forEach(function (l) {
      var el = l.layer;
      if (z >= l.zoom) { if (el._hidden) { el._hidden.addLayer(el); el._hidden = null; } }
      else if (!el._hidden) {
        // Taken out of the group it belongs to, and put back when the map is near enough.
        Object.keys(overlays).forEach(function (k) { if (overlays[k].hasLayer && overlays[k].hasLayer(el)) { overlays[k].removeLayer(el); el._hidden = overlays[k]; } });
      }
    });
  }
  map.on('zoomend', show);
  show();
})();
</script>
</body>
</html>
`
