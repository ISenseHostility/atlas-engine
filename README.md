# Planet Map Generator

Grows a planet from a seed. A supercontinent rifts apart under real plate
advection; climate, erosion, rivers, biomes, a habitability score and a map of countries follow. A Go server does all the
computation. The web frontend only renders textures, on a 3D globe and a 2D map.

- No accounts, no database. The server keeps an in-memory cache only.
- Saving means downloading a `.planet` file; opening it restores the world.
- Same seed + same settings = same world.

The design is in [Planet Map Generator — Implementation Plan.md](Planet%20Map%20Generator%20—%20Implementation%20Plan.md).

## Run it

You need Go 1.27+ and Node 22+ (or just Docker).

**Docker (one container serves API and UI):**

```sh
docker build -t planet .
docker run --rm -p 8080:8080 planet
# open http://localhost:8080
```

**Locally, production-style:**

```sh
cd frontend && npm ci && npm run build        # writes backend/internal/web/dist
cd ../backend && go run -tags embed ./cmd/server
```

**Locally, for development** (hot reload; Vite proxies `/api` to the Go server):

```sh
cd backend  && go run ./cmd/server            # API on :8080
cd frontend && npm run dev                    # UI on http://localhost:5173
```

Server flags: `-addr :8080`, `-cache-mb 2048`, `-jobs 2`, `-static <dir>`,
`-biomes <file.json>`, `-habitability <file.json>`, `-max-upload-mb 100`,
`-allow-origin <host:port,…>`.

**Headless:** `go run ./cmd/planetgen -seed terra -out out` runs the pipeline
and writes a coloured PNG of every layer, plus `preview.png`.

## Using it

Type a seed in the top bar, press **Generate**. The pipeline on the left lists
the stages in order, each with a chip: *Cached*, *Changed* (its own settings
differ from the world on screen), *To run*, *Running* or *Failed*. Pick a stage
to edit its settings on the right. Changing a setting only reruns the stages
from there down — tilt the axis and the drift is left alone. The top bar says
how many stages the next run covers.

The strip over the planet switches between globe and flat map, picks the layer
and season, and toggles rivers, country borders, wind streaks, ocean current streaks and grid lines. Move
the pointer over the planet to read the height, temperature, rain, biome,
habitability, country and plate there. The **Display** tab holds relief, shading, the map projection
(equirectangular, Mollweide, Robinson) and texture size. The timeline at the
bottom replays the drift. The seed and settings live in the URL, so a link is
a recipe; the link button copies it.

**Save** downloads the full world (`.planet`, about 6 MB; drift frames
optional) or the recipe (`.planet.json`, about 1 KB). **Open…** reads either.

## Layout

```
backend/
  cmd/server        the HTTP server
  cmd/planetgen     headless generator → PNGs
  internal/
    geo grid noise rng par pq   sphere maths, icosphere grids, OpenSimplex2, seeds, parallel-for, heap
    pipeline        Stage interface, keys, LRU cache, single-flight job runner
    stages/         supercontinent plates drift surface sealevel climate erosion hydrology biomes habitability countries
    hydro           priority-flood, receivers, runoff (shared by erosion and hydrology)
    world           the data each stage produces
    render          fields → equirectangular PNG layers, normals, frames, preview
    planetfile      .planet ZIP and recipe, with validation
    api             HTTP handlers and the WebSocket progress stream
    web             the embedded frontend build (build tag `embed`)
  testdata/golden   per-stage output hashes for three fixed seeds
frontend/src/
  api               REST + WebSocket client, 16-bit PNG decoder
  shaders           shading.glsl (shared), projections.glsl, globe.vert/frag, map.frag
  globe map2d       the two views
  overlays          rivers, wind/current arrows and particles, plate arrows, capital and city rings, name labels
  countries.ts      country colours, readout and legend text, marker shape, which names show
  ui                top-bar wiring, pipeline list, settings panel, toolbar, timeline, legend, cursor readout
```

## Pipeline

| # | Stage | Reruns when you change |
| --- | --- | --- |
| 1 | supercontinent | seed, land % (unless the crust lock is set), cratons, roughness, tectonic level |
| 2 | plates | plate counts, rift wiggle, speed range |
| 3 | drift | steps, Myr per step, subduction/collision strength, erosion, snapshots, slab pull, hotspots, island height |
| 4 | surface | surface level, detail noise, coastline detail |
| 5 | sealevel | land % |
| 6 | climate1 | axial tilt, star strength, monsoon |
| 7 | erosion | iterations, K, m, talus angle |
| 8 | climate | same as stage 6 |
| 9 | hydrology | river threshold, lake evaporation |
| 10 | biomes | the biome table |
| 11 | habitability | weights, coast bonus, plate hazard, lake water, reaches, regional mix; the curves file |
| 12 | countries | country count, capital spread, wilderness, the barriers, reach across water, city count, city pull |

A stage's cache key is `SHA-256(name, version, its own params, upstream keys)`.
The server log shows `RUN` or `HIT` per stage for every job.

On a 16-core desktop the default world (tectonic level 6, surface level 8)
takes about 7 seconds; the 200 Myr drift is about 2.5 of those.

## API

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/schema` | every setting with its range and default |
| POST | `/api/plan` | stage keys for a recipe, and which are cached |
| POST | `/api/jobs` | start a run (`through` defaults to `countries`) |
| WS | `/api/jobs/{id}/events` | started, progress, frame, done, error, cancelled, finished |
| DELETE | `/api/jobs/{id}` | cancel |
| GET | `/api/stages/{key}/manifest` | layers, decode ranges, sea level, plate table, country table, stats |
| GET | `/api/stages/{key}/layers/{layer}?size=2048` | PNG texture; size is 256, 512, 1024, 2048, 4096 or 8192 |
| GET | `/api/stages/{key}/frames/{n}?layer=elevation` | drift frame PNG |
| GET | `/api/stages/{key}/rivers` | river polylines |
| GET | `/api/export?key=…&kind=full\|recipe&frames=1` | download |
| POST | `/api/import` | multipart upload of a `.planet` or recipe |
| GET | `/api/biomes/default` | the biome table in use |
| GET | `/api/habitability/default` | the habitability curves file in use |

Layer responses are addressed by stage key and served `immutable`.

## Climate

Temperature comes from a seasonal energy balance, solved per cell for the
whole year: sunlight absorbed, heat radiated to space, heat spread by the
air, and heat carried along the wind. Land has little heat capacity and the
sea a lot, so continents swing between summer and winter while oceans lag;
snow and sea ice reflect sunlight and so keep themselves cold. Star strength
and axial tilt feed in as sunlight, nothing else: 1 % of star strength is
worth about 1.2 °C, and below about 0.9 the planet freezes over.

Winds follow a pressure field: belts that move with the sun, plus the lows
that hot land draws in summer and the highs that cold land builds in winter.
The wind drives the ocean gyres. Currents carry warm water poleward along
western ocean edges and cold water equatorward along eastern ones, and where
the wind pushes surface water away from a coast or the equator, cold water
wells up. Rain is humidity carried on that wind and rained out under rising
air, along the mid-latitude storm tracks and up mountainsides; sinking air
and cold coastal water keep it dry. The storms also push air poleward, where
it is crowded together and snows out, so the poles are dry but not rainless.
Land hands part of its rain back to the air, as much as the season's warmth
can evaporate and never more than 60 %, so a downpour or rain on cold ground
mostly runs off. Moisture and temperature run on a coarser grid than the
surface; within one of its cells the rain is then moved toward the slopes
that face the wind and away from those behind them.

Land whose warm half-year stays cold enough keeps its snow and grows an ice
sheet (the wetter the place, the warmer that may be). The **ice** layer of
the climate stage holds its thickness in metres; the ice stands high, which
cools its own surface.

The stage stores the two half-year means and, for temperature, the warmest
and the coldest month. The pass that feeds erosion runs one grid level
coarser than the final one: erosion only needs to know where the rain falls
and where the ice lay.

## Erosion

Rivers cut by stream power, faster through soft rock than hard. Rock comes
from the tectonic history: old continental cores are hard, mountain belts a
little less so, younger platforms soft, and noise breaks each into patches.
What rivers cut travels downstream. Small streams drop it at once, big rivers
carry it far, and about a third of what reaches the coast builds a delta
just under the surface (the rest is lost to deep water). Where the land was
under ice in the last cold spell (summers 6 °C colder than now), glaciers
scour the main valleys and may cut them up to 500 m below sea level, which
leaves fjords and lake basins. The crust floats: where a region loses rock it
rises again by about four fifths of the loss, spread over a few hundred km,
so valleys deepen while the range between them stays high. Sea level is
fitted again afterwards, so land % stays exact: fjords flood and the
shallowest deltas become land.

## Tuning biomes

Biomes come from a JSON rule table: rules run top to bottom and the first
match wins. Download the built-in table from the Biomes stage, edit it, and
load it back (or start the server with `-biomes file.json`). The table's hash
is part of the biome stage's cache key, so only that stage reruns.

In a rule, `tWarm` and `tCold` are the warmest and the coldest month, as in
Köppen's classification, and `tSummer` and `tWinter` the means of the warm
and the cold half of the year. The built-in table puts the tree line where
the warm half-year averages 6 °C and ends the boreal forest where it reaches
12 °C, which is about four months above 10 °C; a place with cold winters and
a longer summer than that grows temperate forest or grassland.

## Habitability

The last stage scores every land cell from 0 to 1 for how well people could
settle and feed themselves there. Four factors each score 0 to 1:

| Factor | From |
| --- | --- |
| Temperature | mean temperature, with penalties for a harsh cold or warm season |
| Water | rain, or a river or freshwater lake nearby if that is better (a big river makes a desert livable) |
| Terrain | slope and elevation |
| Food | the biome, plus bonuses for floodplains and volcanic soils |

They combine as a weighted geometric mean, so one dealbreaker sinks the score.
The result gets a bonus near the coast, a penalty near convergent plate
boundaries, and is then mixed 70/30 with the average of the land around it.
Ocean, lakes and ice sheets get no score rather than a zero.

Two layers show it: **Habitability** (dark to amber; grey has no score) and
**Limiting factor**, which colours each place by its lowest factor. The readout
under the pointer gives both, such as "0.34 · limited by water".

The weights, bonuses and distances are settings of the Habitability stage,
like any other stage's: the four factor weights (only their ratio matters), the
coast bonus, the plate boundary hazard, how well a lake supplies its shore, and
the regional share; the reaches and the floodplain and volcanic-soil bonuses
sit under Advanced. They travel in the link and the recipe.

A lake counts as fresh water unless it sits at the bottom of a closed basin,
where water only leaves by evaporating: those are salt lakes and playas.

The calculation itself is not in the app. The curve behind each factor and the
food value of each biome live in
`backend/internal/stages/habitability/habitability.json`. Download the file in
use from the Habitability stage, edit it, and start the server with
`-habitability file.json`. Its hash is part of the stage's cache key. Biomes
are matched by name, so a custom biome table keeps working: names the file
does not list get `food.default`.

Slope is measured between cells about 30 km apart and erosion caps it at the
talus angle, so the slope curve is in m per km (most land is under 3), not in
degrees. Plate boundaries live on the coarser tectonic grid, so the hazard and
volcanic-soil distances are only good to about one tectonic cell (~110 km).

## Countries

The last stage draws a plausible political map from the finished world, with
named countries, capitals and cities. It is one snapshot for worldbuilding,
with no history behind it. The map itself follows from the world alone; the
seed chooses the names. The same seed and settings always give the same map
and the same names.

**Capitals** go to the best habitable land, one at a time. Each pick is the
place with the best score that is not yet crowded by an earlier capital.
*Capital spread* sets how far that crowding reaches: 0 puts capitals on the
very best land wherever it is, 1 spreads them evenly.

**Cities** come next, picked the same way from the land still free of
capitals and earlier cities. *Cities* sets how many.

**Countries grow** from all capitals at once, and a border forms where two
meet. The first country to reach a city gets a discount there (*City pull*,
in km of ordinary land) that it pays back as it moves away, so it takes the
land around the city, even land a neighbour had already reached. Taking one
city brings the next one no closer. Growing costs more over some ground, which is where borders settle:

| Cost | Setting |
| --- | --- |
| High and steep ground, and the divide between two large river basins | Mountain barrier |
| Land with a low habitability score | Poor land barrier (Advanced) |
| Stepping into a big river from the side | River barrier |
| Sea and lakes, up to a longest single crossing | Reach across water |

Moving up or down a river is cheaper than open ground (*Travel along rivers*),
so a country that starts on a river holds both banks, while one that arrives
from outside stops at it. A capital with rich land around it gets a head start
(*Heartland advantage*) and grows a larger country.

**Wilderness.** Land scoring under *Wilderness below* belongs to no one, though
a country may reach across it. Ice sheets have no score and stay empty unless
the setting is 0. Patches of a few cells are merged into what surrounds them.

You can get fewer countries than you ask for: the land may run out of room
for capitals, and a country squeezed to almost nothing by a strong neighbour
is dissolved. An island beyond every country's reach across water stays
unclaimed unless a capital was placed on it.

**Names** come from made-up languages. A world has a handful of them, about
the square root of the number of countries, each with its own small set of
sounds and endings. Neighbouring countries share a language, and a country's
capital and cities are named in it. No name is used twice.

The **Countries** layer fills each country with a colour no neighbour shares,
rings each capital and puts a smaller ring on each city. The **Borders** switch
draws the same lines and markers over any other layer. Names are drawn with
them: country names always, capital names once you zoom in a little, city
names when you zoom in further; a name that would cover a more important one
is left out. The readout gives a country's name, area and average
habitability, such as "Monora · 662,669 km² · habitability 0.86", and the name
of a capital or city under the pointer.

A `.planet` file does not store countries. They are worked out again when the
file is opened, like climate and biomes.

## Tests

```sh
cd backend  && go test ./...     # add -short to skip the level-6 timing run
cd frontend && npm test
```

The golden test hashes every stage's output for three seeds and fails on any
change. After an intended change, bump that stage's `Version()` and re-record:

```sh
cd backend && go test ./internal/stages -run Golden -update
```

Golden hashes are recorded on amd64. Go may fuse multiply-adds on arm64, so
results can differ across architectures; a full `.planet` file stores the
computed terrain and is unaffected, and a recipe import warns.

## Not built yet

From the plan's "extras" milestone: rifts that open mid-simulation and a
12-month climate (the energy balance works per month, but only the two
half-year means and the warmest and coldest month are stored). Ice sheets do
not lower the sea, since land % is a setting, and the map has no layer for
ice thickness yet, though the API serves it. Ice sheets are placed from the
climate of bare ground and do not feed back into it: an ice sheet's own
height and brightness are stood in for by a fixed margin, not computed.
