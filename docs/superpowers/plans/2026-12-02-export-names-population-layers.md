# Map export, place names, population and roads, two layers: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Let a finished world leave the app (picture, heightmap, vector map), name its geography, give it people and roads, and show ice thickness and Köppen climate zones.

**Architecture:** The countries stage grows three parts in their own files (population, roads, place names); its output carries them and the API serves them. A new `vector` package turns cell sets into outlines and polylines, used by the roads and by a GeoJSON/SVG export. Köppen classes are derived from the climate output when the layer is rendered, so the climate stage and its hashes do not change. The frontend gets three layers, two overlay switches and four Save menu entries.

**Tech Stack:** Go 1.27 (standard library only), TypeScript, three.js, Vite, vitest.

**Spec:** none; the request was "export, names for geography, population and roads, two small layers", decided in conversation on 2026-12-02. The decisions are in this plan.

## Global Constraints

- Same seed and settings give the same world. Every new loop that picks or orders something breaks ties on the lower cell index.
- The political map and the existing names must not change for a given seed: new random draws come after the existing ones in `nameWorld`.
- Only the countries stage changes its output, and the golden hashes are re-recorded for it. No other stage's hash may move. Its `Version()` stays 3: the version seeds the stage's random stream, so a bump would rename every country. Its cache key changes anyway, through the two new settings and the new dependency.
- No new dependencies, backend or frontend.
- A `.planet` file still does not store countries.
- UI text follows the app's voice: plain sentences, no jargon.

## Review Focus

- A world with no countries (no habitable land): place names, population and roads must come out empty without a panic.
- Features that cross the antimeridian or enclose a pole: outlines in GeoJSON and fills in SVG.
- `roadDensity` 0 and `worldPopulation` at both ends of their range.
- A custom biome table with no desert biome: no deserts are named, nothing fails.
- An export asked for with a key that is no longer cached, or with a bad format or size.

---

## Decisions

### Export (feature 1)

- **Picture of the view:** client side. Render one frame at pixel ratio `max(2, current)`, copy the WebGL canvas to a 2D canvas, draw the visible names onto it, download as PNG. `LabelOverlay.shown()` returns `{text, kind, x, y}[]` for the names drawn in the last frame.
- **Heightmap:** `GET /api/export/heightmap?key=…&size=4096|8192`. 16-bit greyscale PNG, equirectangular, metres relative to sea level mapped linearly from −12 000 m (black) to +12 000 m (white); the shore is mid-grey. `render.Heightmap(level, elev, sea, size)`.
- **Vector map:** `GET /api/export/vector?key=…&format=geojson|svg`. Both hold coastline, lake shores, country outlines, rivers, roads, capitals, cities and place names. GeoJSON gives outlines as `MultiLineString` (split at the antimeridian) and places as `Point`. SVG is equirectangular, 10 units per degree, one `<g>` per kind, land and countries filled with `fill-rule="evenodd"`.
- All three exports rebuild evicted stages with `runner.Compute`, like the `.planet` export.

### `vector` package

- `Outlines(g, class []int32) map[int32][][]geo.Vec3`: closed rings around the cells of each class ≥ 1. A ring runs through the midpoints of grid edges whose ends differ, the line the raster layer draws.
- `Borders(g, class []int32) [][]geo.Vec3`: the lines between two different classes ≥ 1 (land against land), meeting at triangle centres.
- `Chain(segs [][2]int32) [][]int32`: joins segments into paths, cutting at nodes that do not have exactly two segments. A closed path repeats its first node at the end.
- `Smooth`, `Simplify`: on unit vectors, so the antimeridian and the poles need no special case.
- `LonLat(pts) [][2]float64` and `SplitAntimeridian`.

### Population (feature 3)

- Setting `worldPopulation` (millions, 1 to 20 000, default 500), stage `countries`.
- Density per cell is proportional to `score³` on scored land; the sum over the world is the setting. `Countries.Density` holds people per km² and is served as the log-scaled layer `population`.
- A country's population is the sum over its cells. A city gets 7 % of the people living nearer to it than to any other settlement of its country; a capital also gets 3 % of its whole country. Figures are rounded to 3 significant digits.

### Roads (feature 3)

- Setting `roadDensity` (0 to 1, default 0.5), stage `countries`. 0 draws none.
- One shortest-path sweep from every settlement over land only, with `stepCost` under fixed road settings. Where two settlements' areas meet, the cheapest meeting gives the link between them.
- Links are taken cheapest first; a link is built unless the roads so far already connect its ends within `1 + 4·(1−density)²` times its cost.
- The cells of every built link are merged into one network, chained into polylines, smoothed and simplified. Served at `GET /api/stages/{key}/roads`.

### Place names (feature 2)

`world.Feature{Kind, Name, Lon, Lat, Size}`; `Size` is km² (km of length for a river). Kinds and rules:

| Kind | Found as | Named when |
| --- | --- | --- |
| `ocean`, `sea` | watershed of the distance from land over ocean cells; two basins stay apart when the strait between them is under 60 % of the smaller one's depth | ≥ 100 000 km² and ≥ 6 cells; an ocean is ≥ 8 M km² |
| `lake` | connected lake cells | ≥ 2 cells; the 40 largest |
| `continent`, `island` | connected non-ocean cells | island ≥ 3 cells, the 60 largest; a continent is ≥ 5 M km² |
| `range` | connected land above the 85th percentile of land height (kept between 800 and 2500 m) | ≥ 6 cells and ≥ 40 000 km²; the 40 largest |
| `desert` | connected land whose biome name contains "desert" | ≥ 6 cells and ≥ 80 000 km²; the 30 largest |
| `river` | main stems traced upstream from the largest mouths along the largest donor | mouth ≥ 500 m³/s, length ≥ 300 km; the 60 largest |

Each is named in the language of the capital nearest to its label point, after all existing draws. The countries stage now also depends on `biomes`.

### Layers (feature 4)

- **Ice sheets:** the existing `ice` layer of the climate stage, new shader mode 9: muted terrain, ice from pale blue to white by thickness.
- **Climate zones (Köppen):** package `koppen` classifies from the two half-year means and the warmest and coldest month; monthly rain is estimated by a sine through the two half-year sums. 30 classes with the usual colours; the climate manifest lists them. Rendered lazily as category layer `koppen`; drawn on land only.
- **Population:** shader mode 8, log scale.

---

### Task 1: `vector` package

**Files:** Create `backend/internal/vector/vector.go`, `vector_test.go`.

- [x] Tests: a cap of cells on a level-4 grid gives one closed ring whose points are all about the cap's radius from its centre; two caps give two rings; three classes meeting give borders that end at a shared triangle centre; `Chain` on a Y of segments gives three paths; `SplitAntimeridian` splits a line crossing ±180° and puts a point on the edge on both sides.
- [x] Implement, run `go test ./internal/vector`.

### Task 2: Köppen classes and the two climate layers (backend)

**Files:** Create `backend/internal/koppen/koppen.go`, `koppen_test.go`. Modify `backend/internal/render/render.go` (lazy category source, `koppen` layer), `backend/internal/render/preview.go`, `backend/internal/api/api.go` (manifest `koppen`).

- [x] Test: twenty real places get their Köppen class (Singapore Af, Cairo BWh, London Cfb, Moscow Dfb, Yakutsk Dfd, Rome Csa, Delhi Cwa …).
- [x] `koppen.Classify(tA, tB, tWarm, tCold, pA, pB float64) uint8`, `koppen.Classes []Class{ID, Code, Name, Color}`, `koppen.Layer(c *world.Climate) []uint8`.
- [x] Render test: the climate stage lists `koppen`; rendering it yields only ids 1 to 30.

### Task 3: Population

**Files:** Create `backend/internal/stages/countries/population.go`, `population_test.go`. Modify `world.go`, `params.go`, `countries.go`, `tidy.go`, `render.go`.

- [x] Tests: densities sum to the setting; a country with twice the score cubed has eight times the density; city populations are below their country's; no countries gives zero population without a panic.

### Task 4: Roads

**Files:** Create `backend/internal/stages/countries/roads.go`, `roads_test.go`. Modify `world.go`, `params.go`, `countries.go`, `api.go` (`/roads`).

- [x] Tests: on flat land every settlement is on the network and the network is connected; density 0 gives none; density 1 gives at least as many km as density 0.1; a sea belt is never crossed; a mountain wall between two cities with a pass makes the road take the pass.

### Task 5: Place names

**Files:** Create `backend/internal/stages/countries/features.go`, `features_test.go`. Modify `names.go` (return the languages), `tidy.go`, `countries.go`, `world.go`, `api.go` (manifest `features`).

- [x] Tests: two oceans joined by a narrow strait get two names and one wide ocean gets one; an island and a continent are told apart by area; a ridge above the plain is named as a range; a river's stem follows the larger tributary; existing country and city names are unchanged for a seed (compare with a build that skips features); no name is used twice.

### Task 6: Exports (backend)

**Files:** Create `backend/internal/export/geojson.go`, `svg.go`, `export_test.go`. Modify `render.go` (`Heightmap`), `api.go` (two routes), `api_test.go`.

- [x] Tests: the heightmap is 16-bit, its sea-level pixels are mid-grey within one step; the GeoJSON parses, has every kind, and no line jumps more than 180° of longitude; the SVG parses as XML and holds one group per kind; bad format, bad size and unknown key answer 400 or 404.

### Task 7: Stage wiring, golden hashes, integration tests

- [x] Countries `Version()` stays 3 (see Global Constraints), `Deps` gains `biomes`, `ParamKeys` gains the two settings; `HashTo` covers population, roads and features.
- [x] `countries_test.go` (stages): 13 settings; every feature has a name and a kind; roads stay on land.
- [x] `go test ./internal/stages -run Golden -update`, then check only `countries` changed in the three golden files.

### Task 8: Frontend

**Files:** Modify `client.ts`, `ui/stages.ts`, `ui/toolbar.ts`, `shading.ts`, `shaders/shading.glsl`, `overlays/rivers.ts` (road overlay), `overlays/labels.ts`, `countries.ts`, `main.ts`, `index.html`, `style.css`; create `places.ts`, `places.test.ts`, `capture.ts`.

- [x] Layers `koppen`, `ice`, `population` in the picker, each with legend and readout.
- [x] Switches `Roads` (off) and `Names` (on) in the toolbar.
- [x] Place names: a feature's name shows once the feature is drawn at least 60 px across; water names are italic blue, land names italic sand.
- [x] Country readout gains population; city readout gains population.
- [x] Save menu: Picture of this view, Heightmap, Vector map (SVG), Map data (GeoJSON).
- [x] vitest for the pure parts (`places.ts`, readouts).

### Task 9: Docs and check in the browser

- [x] README: Using it, Layout, Pipeline table, API table, new sections on exports, place names, population and roads, climate zones; "Not built yet" gains hand edits (rename a country, pin or move a capital, carried in the recipe) as a future idea and loses the ice layer line.
- [x] Run the app, generate the default world, look at every new layer and switch, download each export and open it.
