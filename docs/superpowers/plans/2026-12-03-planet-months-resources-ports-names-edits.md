# Planet settings, twelve months, resources, ports, names along features, hand edits: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Six additions: planet settings (day length, planet size, a sea-level what-if), a twelve-month climate with a month scrubber, natural resources, ports with sea routes, names that run along their river or range plus real polygons in the exports, and hand edits (renames, pinned capitals) carried in the recipe.

**Architecture:** Planet size becomes a setting threaded through every stage in place of the fixed Earth radius; day length and size set the number of wind belts. The climate stage keeps what it stores today and adds twelve monthly temperatures and rains. Resources are a new stage between habitability and countries. Ports, sea lanes, deposits, name paths and edits all live in the countries stage, each in its own file. The frontend follows the API contract below.

**Tech Stack:** Go 1.27 (standard library only), TypeScript, three.js, vitest.

**Spec:** none; the request was the six bullet points. The decisions are in this plan.

## Global Constraints

- Same seed and settings give the same world. Ties break on the lower cell index or the earlier pick.
- With every new setting at its default, the output of supercontinent, plates, drift, surface, sealevel, climate1, erosion, hydrology, biomes and habitability must stay bit-identical (their golden hashes may not move). Climate's hash moves only because it hashes the new monthly arrays; its existing fields stay bit-identical. Countries goes to version 5 and changes on purpose.
- Nobody runs the golden test with `-update` except the last integration step. Tasks run it without `-update` and report which stages moved.
- No new dependencies. No git commits, stashes or branch changes: the working tree holds uncommitted work.
- A `.planet` file still stores neither climate nor countries.
- Go is not on PATH: `export PATH="/c/Users/saxja/sdk/go1.27.4/bin:$PATH"`.
- Writing style of comments, hints and UI text: plain, short, like the existing ones. No em-dashes in UI text.

## Review Focus

- Planet radius 3,000 and 15,000 km, day length 6 h and 240 h: no panic, no NaN, a climate that is not frozen solid at Earth's star strength unless physics asks for it.
- A world with no sea, and one with no land: no ports, no lanes, no deposits; nothing panics.
- An island with one town and no road: it gets a port and a lane, and the measure tool finds the way.
- Edits that no longer match anything (other seed, other grid level), a pin in the sea, a pin on an existing capital, 10,000 characters of edits in a link: ignored or clamped, never an error.
- A country that spans the antimeridian or holds a pole, in the polygon export.

---

## API contract (backend and frontend build against this)

**Schema.** `ParamSpec` gains `hidden?: boolean` (never shown in the settings panel). `stages` gains `resources` between `habitability` and `countries`. New settings:

| Key | Stage | Kind | Range, default | Label |
| --- | --- | --- | --- | --- |
| `planetRadius` | supercontinent | number | 3000…15000 step 50, 6371 | Planet radius (km) |
| `dayLength` | climate | number | 6…240 step 1, 24 | Day length (hours) |
| `seaLevelShift` | erosion | number | −300…300 step 5, 0 | Sea level change (m) |
| `resourceAbundance` | resources | number | 0.2…3 step 0.1, 1 | Abundance |
| `resourcePull` | countries | number | 0…2 step 0.05, 0.5 | Pull of resources |
| `seaRoutes` | countries | number | 0…1 step 0.05, 0.5 | Sea routes |
| `edits` | countries | text, hidden | "" | Edits |

**Every manifest** gains `radiusKm`.

**Climate manifest** (final pass only): `months: 12` (absent or 0 on climate1). Layers `temperature01`…`temperature12` (gray16, −80…80 °C) and `precipitation01`…`precipitation12` (gray16, 0…2000, mm per month). Month 1 starts at the northern spring equinox; months 2 to 7 are the half-year "A" (north summer). The `koppen` layer is exact when months exist.

**Resources manifest:** `stage: "resources"`, layers `resource` (categorical: 0 none, 1 ore, 2 coal, 3 salt, 4 soil), `ore`, `coal`, `salt`, `soil` (gray16, 0…1), `resources: [{id, key, name, color}]` for ids 1 to 4, `stats: {sharePct: {ore, coal, salt, soil}}` (share of the land where that resource is the one drawn).

**Countries manifest** additions:
- rows of `countries`: `key`, `capitalKey`, `capitalPort?: boolean`, `resources?: {ore, coal, salt, soil}` (its share of the world's total, percent), `pinned?: boolean`; `peak.key`.
- rows of `cities`: `key`, `port?: boolean`. Rows of `features`: `key`, `path?: [lon, lat][]` (rivers and ranges: the line the name runs along). Rows of `sights` and `cultures`: `key`.
- `ports: [{site, lon, lat, harbour}]`: `site` is the town's number as in `/route`; lon/lat is the harbour; `harbour` is 0…1.
- `deposits: [{key, kind: "ore"|"coal"|"salt", what, name, lon, lat, richness, country, contested?: [idA, idB], note}]`.
- `stats`: `ports`, `laneKm`, `deposits`.

**`GET /api/stages/{key}/roads`** → `{roads: Road[], lanes: Road[]}`.

**`GET /api/stages/{key}/route`** → `{found, km, roadKm, seaKm, points, legs: [{mode: "road"|"sea", km, points}], via}`. `points` stays the whole way; `km = roadKm + seaKm`.

**Edits.** The `edits` setting is JSON text: `{"names": {"<key>": "New name"}, "capitals": [{"lon": 12.5, "lat": -3.25, "from": [10.1, -2.0]}]}`. A capital with `from` moves the generated capital nearest that point; without it, it adds a capital. The server canonicalises it (sorted keys, 3 decimals, names trimmed to 40 characters, at most 500 names and 250 capitals, at most 20,000 characters, anything unreadable becomes ""). Keys are opaque to the frontend: it reads them from the rows.

**Vector export.** GeoJSON: `country` becomes a `MultiPolygon`; new kinds `land` and `lake` (`MultiPolygon`), `sealane` (`MultiLineString`), `port` and `deposit` (`Point`), `nameline` (`LineString` with `type` and `name`, for rivers and ranges). `coast`, `lakeshore` and `border` stay lines. SVG: groups `sea-routes`, `ports`, `deposits`; river and range names on a `textPath`.

---

## Decisions

### Planet settings

- `Params.RadiusKm()` returns `planetRadius`. `geo.EarthRadiusKm` stays as the default's value and nothing but defaults and tests may use it: every stage, `vector.LengthKm`, `grid.SpacingKm`, `world.CmPerYr`/`RadPerMyr`, the route finder and the exports take the radius as an argument or from a field (`land.km`, `world.Countries.RadiusKm`, `world.Erosion.RadiusKm`). Plates keep their cm/yr, so they cross a small planet faster. Heights and gravity do not change.
- **Wind belts.** Cells per hemisphere `n` = the odd number nearest `3 × (24 / dayLength) × (radius / 6371)`, kept in 1…9: `n = 2·round((v − 1) / 2) + 1`. The belt coordinate `x` (0…90° from the thermal equator) is folded into the Earth-like coordinate the rest of the wind and rain code reads: cell width `w = 90/n`, cell `c = floor(x/w)`, `f = x/w − c`; first cell `30f`; last cell `60 + 30f`; odd middle cells `30 + 30f`; even middle cells `60 − 30f`; with `n = 1` only `30f`. With `n = 3` the function returns `x` itself, untouched.
- Coriolis `2Ω` is multiplied by `24 / dayLength`, in the winds and in the ocean currents.
- Heat spread in the energy balance is multiplied by `clamp(sqrt(dayLength/24) × (6371/radius)², 0.4, 2.5)`: a slow planet evens its heat out, a fast or large one keeps cold poles. At the defaults the factor is exactly 1 and must not be multiplied in (bit-identity).
- The moisture model's `scale` is multiplied by `radius/6371` (rain reaches less far, in degrees, on a big planet).
- **Sea level change** is applied at the very end of the erosion stage: `sea += seaLevelShift`, then the ocean mask, land fraction and current basis are computed again. Land % no longer holds exactly when it is not 0. Erosion lists `seaLevelShift` in its `ParamKeys`. At 0 nothing is recomputed.

### Twelve months

- `world.Climate` gains `TempMonth, PrecipMonth [][]float32` (12 each, nil on the draft pass). Existing fields are computed exactly as now.
- Temperature of month m at sea level: the energy balance's own monthly value, plus what the seasonal passes add (the carried sea anomaly and the dry-ground heat), spread over the year as `mean + k·cos(θm − θA)·(corrA − corrB)/2·…` such that the six months of each half-year average exactly to that half-year's stored temperature (`k = 6/3.864/2·…`; derive it in code from the twelve cosines, do not hard-code). Then the lapse rate on the fine terrain and the ice-sheet drop, as for the stored fields.
- Rain of month m: a third moisture run for the equinox state (declination 0, annual-mean temperature) gives `pE`. With `pA`, `pB` the stored half-year rains per month: `r(θ) = a0 + a1·cos(θ − θA) + a2·cos(2(θ − θA))`, `a0 = (pA + pB)/2`, `a1` fits the half-year totals, `a2 = a0 − pE`. Negative months are set to 0, then each half-year's six months are scaled to sum exactly to the stored half-year rain.
- `koppen.ClassifyMonths(t, p [12]float64) uint8` applies the Köppen–Geiger rules to real months (summer is the warmer of the two half-years; E before B as now); `koppen.Layer` uses it when months exist.
- Frontend: a month scrubber (Year, then 1…12, with "north summer/winter" under it) replaces nothing: the season buttons stay. With a month picked, Temperature and Precipitation show that month (rain ×12 on the yearly scale), the wind is that half-year's, the day/night line takes that month's declination, and the Terrain layer draws that month's snow (land colder than 0 °C, full at −8) and sea ice (sea colder than −3, full at −11) from the month's temperature texture.

### Resources (`stages/resources`)

- Deps: drift, erosion, climate, hydrology, biomes. Output `world.Resources{Level, Ore, Coal, Salt, Soil []float32 (0…1), Kind []uint8, Sites []ResourceSite, Stats}`.
- Ore: mountain belts (Andean and collision orogeny, strongest), old continental shields, hotspots and rifts a little. Coal: low, flat continental platform that is not shield or orogen, more where it is wet; and the forelands beside collision belts. Salt: closed basins and their lakes, dry coasts at sea level, rift floors in dry climates. Soil: floodplains of big rivers, land near volcanic arcs and hotspots, temperate grassland with moderate rain; none on ice, bare desert or steep ground. Each is broken into patches by seeded noise, scaled by `resourceAbundance`, 0 on water.
- `Kind` is the richest of ore, coal, salt where it is at least 0.5, else soil where that is at least 0.6, else 0.
- `Sites`: local maxima per kind, the richest first, at least 600 km apart within a kind: up to 24 ore, 14 coal, 10 salt. An ore site says what (`iron`, `copper`, `gold`, `silver`, `tin`) from its tectonic setting and the stage's random stream.

### Countries stage (version 5)

- **Resources feed towns.** `wealth(i) = max(ore, coal, salt)`. City candidates are ranked by `score × (1 + resourcePull × wealth)`. A capital's strength sums `score × (1 + resourcePull × max(wealth, soil)/2)`. A city's people are multiplied by `1 + resourcePull × (the highest wealth within one ring)`, a port's by `1 + 0.3 × harbour`.
- **Deposits** are the resource sites on land, named in the local language (`X Mines`, `X Coalfield`, `X Saltworks`). One whose nearest land of another country lies within `max(naturalBorders, 100)` km is `contested` between the two. Each country row lists its share of the world's ore, coal, salt and soil.
- **Ports** (`ports.go`). A harbour is a land cell with a sea neighbour; its quality is `0.7 × shelter + 0.3 × river` where shelter rises from 0 to 1 as the share of non-sea cells within three rings goes from 0.3 to 0.75, and river is `big(discharge)`; 0 on unscored land. A town is a port when a harbour lies within two rings of it; it uses the best one, and a spur of road is laid to it. A road network with no port, and a town with no road at all, gets one from its town nearest the sea, searching up to twelve rings.
- **Sea lanes** (`lanes.go`). One shortest-path sweep over the sea from every port at once; where two ports' waters touch, the cheapest meeting gives the lane between them. Lanes are built shortest first; one is left out when lanes already built, and roads at twice their km, connect its ends within `roadStretch(seaRoutes)` times its length. `seaRoutes` 0 builds none.
- **Route** runs over roads, lanes and the step between a harbour and the sea beside it, and reports its legs.
- **Names** are drawn per thing, not from one running stream: after the languages are drawn, `base = r.Uint64()`, and each name uses `rand.New(rand.NewPCG(base, kind<<32 | cell))`. Moving one capital then renames nothing else.
- **Keys:** country `c<origin cell>`, capital and city `t<cell>`, culture `u<hearth>`, place `p-<kind>-<cell>`, sight `s-<kind>-<cell>`, deposit `d<cell>`, a country's peak `k<cell>`.
- **Edits.** Capital edits apply right after the capitals are picked: a move changes the cell and keeps the origin (so name and key stay); an addition is appended. The target is the nearest land cell within five rings; a pin in the sea, on a capital, or past 250 countries is dropped. Pinned and moved capitals are never dissolved for being small. Strengths are computed after the edits. Renames apply in three steps: countries, capitals, cities and cultures before anything quotes them; places, sights and deposits once named; peaks last.
- **Name paths.** A river's path is the middle 60 % of its stem; a range's is the middle 70 % of its crest, found as the cheapest way between the two cells of the range farthest apart, where a step costs less the higher it runs. Smoothed and simplified, at most 40 points.

### Exports

- Polygons from the rings of `vector.Outlines`: unroll each ring's longitudes; a ring that ends a full turn away is closed along the pole its class lies toward; a ring is an outer ring when a cell of its class beside it lies inside it, else a hole; a hole goes to the smallest outer ring that contains it, and holes with none get the whole map as outer ring; polygons that leave ±180° are cut there. Outer rings counter-clockwise, holes clockwise.

### Frontend

- Radius: a `uRadius` uniform replaces the constant in the shaders; the measure tool, the lift of the globe and the search spans read `radiusKm`.
- A step **Resources** in the pipeline; a layer **Resources** (category colours, legend with shares, readout of what lies under the pointer); a switch **Resources** pinning the deposits; a country card line for its resources and its ports.
- A switch **Sea routes**; ports marked with an anchor at their town; the measure tool shows road and sea legs in two styles and gives both distances.
- River and range names follow their line, upright and left to right, hidden when the line is behind the globe or too short on screen for the name.
- An **Edit** tool (pencil button by the ruler): click a name or a town to rename it, click land for "New capital here" or "Move the capital of X here"; a list of the edits with undo per edit and "Clear all"; each edit regenerates the countries stage at once. Edits travel in the link and the recipe.

---

### Task B1: Planet settings (backend)
- [ ] Radius threaded everywhere, belts, Coriolis, heat spread, moisture scale, sea level change, `radiusKm` in manifests, `hidden` in the schema. Tests: belt fold is the identity at n = 3 and gives n by the table above; a 12 h day has more pressure belts than a 24 h day; radius 3,000 halves-and-more a country's km²; sea level −100 m gives more land than 0; golden test unmoved.

### Task B2: Twelve months (backend)
- [ ] Monthly arrays, the equinox run, `ClassifyMonths`, layers. Tests: each half-year's months average to the stored half-year temperature and sum to its rain; no negative rain; the warmest month is within 0.5 °C of `TempWarm` on ice-free land; Köppen fixtures for Af, Aw, BWh, Csa, Cfb, Dfc, ET.

### Task B3: Resources stage
- [ ] The stage, its layers and manifest. Tests: nothing on water; ore is richer on orogen than on platform; a closed basin has salt; sites are spaced and sorted; abundance 2 covers more than abundance 0.5; same seed, same output.

### Task B4: Resources in countries, ports, lanes, route
- [ ] Tests: a wealthy cell draws a city that plain scoring would not place; an island town gets a port and a lane to the mainland; no sea, no ports; `seaRoutes` 0 gives no lanes; the route between two islands reports a sea leg and `km = roadKm + seaKm`; a deposit beside a border is contested.

### Task B5: Names per thing, keys, edits, name paths, exports
- [ ] Tests: moving a capital leaves every other name as it was; a rename by key shows in the table and in what quotes it; a pin in the sea is dropped; canonical edits are stable under a second pass; a river's path lies on its cells; polygon export of a country across the antimeridian yields rings within ±180° with the right total area; version 5.

### Task F1: Radius, months, resources layer (frontend)
### Task F2: Ports, sea routes, deposits, card (frontend)
### Task F3: Names along lines, the Edit tool (frontend)

### Task I: Integration
- [ ] Build both sides, run the server, look at every feature in the browser, fix what does not meet, re-record the golden hashes after checking which stages moved, update the README.
