# Planet Map Generator

Grows a planet from a seed. A supercontinent rifts apart under real plate
advection; climate, erosion, rivers, biomes, a habitability score and a map of countries follow, with cultures and their languages, people, roads,
names for the seas, ranges and rivers, and pins on the world's natural sights, and a history of how those countries came to be. A Go server does all the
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
`-allow-origin <host:port,…>`, `-public-url https://planet.example` (the
address the site is reached at, for the pictures of shared links; see
[Shared links](#shared-links)).

**Headless:** `go run ./cmd/planetgen -seed terra -out out` runs the pipeline
and writes a coloured PNG of every layer, plus `preview.png`. Add
`-region "lon,lat,km"` (or the name of a sight or town, with an optional `,km`)
and `-region-size 768` for the regional zoom of that square as `region_*.png`.
Add `-atlas parchment,ink,hex` for [atlas pages](#atlas-print) as `atlas_*.svg`,
with `-paper a2`, `-orient portrait`, `-bbox west,south,east,north` and `-hexes 60`.

## Using it

Type a seed in the top bar, press **Generate**. The pipeline on the left lists
the stages in order, each with a chip: *Cached*, *Changed* (its own settings
differ from the world on screen), *To run*, *Running* or *Failed*. Pick a stage
to edit its settings on the right. Changing a setting only reruns the stages
from there down — tilt the axis and the drift is left alone. The top bar says
how many stages the next run covers.

The strip over the planet switches between globe and flat map, picks the layer
and season, and toggles rivers, country borders, roads, sea routes, place names, sights, deposits, trade routes, wind streaks, ocean current streaks, grid lines, clouds and the night side.
The month slider beside the seasons steps through the year: month 1 starts at
the northern spring equinox, and months 2 to 7 are the north's summer. On a
month the Terrain layer shows that month's snow and sea ice, and Temperature
and Precipitation show that month alone. Move
the pointer over the planet to read the height, temperature, rain, biome,
habitability, country and plate there. The **Display** tab holds relief, shading, the map projection
(equirectangular, Mollweide, Robinson) and texture size. The timeline at the
bottom replays the drift, or, switched to **History**, the centuries in which
the countries rose, conquered each other, broke apart and gathered into
empires (see [History](#history)). The seed and settings live in the URL, so a link is
a recipe; the link button copies it.

**Presets** in the top bar are starting points: *Earth-like* (the defaults),
*Water world*, *Ice age*, *One supercontinent* and *Many small countries*.
Picking one sets every setting to its default and then lays the preset's own
few on top; the seed stays. Nothing runs until you press Generate, and the
menu ticks the preset the settings match.

**Find** (or `/`, or Ctrl+K) looks up anything with a name: countries,
capitals, cities, cultures, seas, ranges, deserts, lakes, rivers, islands,
sights and deposits. Type a few letters, pick a result, and the view flies there and pins
it. Accents do not matter, and a name that starts with what you typed comes
before one that only holds it. Once the history and the chronicle are
written it also finds **who rules** each country and the **house** they are
of (the country's card opens), the **dialects** (the card of the country that
speaks one opens, with its words), the **rulers of the past** and the **lost
towns**: for those two the history's timeline turns to the era they are told
of, where the ruler's state opens its card of then and the town stands on
the map. With a region open, Find looks through **the region's own names**
instead: its towns, its villages, its sights (the finer ones only that raster
finds among them), its ruins and the names written across it; the region's
view turns to what was found and rings it.

Click a country for its card: capital, people and their share of the world,
area, language and who else speaks it, highest point, longest river, largest
cities, neighbours, its share of the world's ore, coal, salt and good soil,
its deposits and its ports. The country is outlined on the planet while its card
is open. The underlined names fly to that place; a neighbour opens its own
card. Escape, the ✕ or a click on the sea closes it.

**Night** in the strip darkens half the planet and lights it from the
population layer: towns glow by their size, roads show faintly, and crowded
countryside glitters. Once the trade is worked out, a country burns brighter
or dimmer by its wealth. On the globe the day/night line stays in view as you
turn the planet; on the flat map it follows the map's centre. The season
buttons tilt it. Beside the switches a **clock** appears: drag it to set the
hour at longitude 0, which puts the star where that hour has it, or press
play to let a day run by in 48 seconds. The ✕ hands the star back to the
view. With the night side on, the readout gives the local time under the
pointer, on a clock of the planet's own day length, and says whether it is
day, night, dawn or dusk there.

The ruler button above the zoom buttons is the **measure tool**. Every town
is ringed while it is out. Pick two towns for the distance as the crow flies
and by road and sea, the towns passed on the way, and how long the journey is
(30 km a day on foot, 150 under sail); the road legs and the sea legs are
drawn on the planet in their own styles. Two towns with no way between them
get the straight distance only. Under the distances the panel draws the
**elevation profile** of the way (the ground along the road, the sea legs
flat, the towns and the highest pass marked, with the climb and the descent),
and a strip of the twelve months with the **days the journey takes** in each:
snow on the passes, mud in the wet months, heat, sea ice and storms slow it or
close it, and the best and the worst month are named.

A journey also **sets out on the clock**. *Setting out now* gives its days in
the month shown on the month scrubber, or else the month the clock's day
falls in (the clock's first day is the northern spring equinox), and *On the
way* the afternoons and the nights along it in that month, from the daily
swing, with the coldest night and the warmest afternoon met anywhere on the
road. Each **sea leg leaves on the next high water** at its harbour after the
traveller reaches the quay: the panel gives the day and the hour by the
harbour's own clock and the water the ship sails on, and the wait is counted
into the journey and makes the traveller later at the next harbour; where the
tide hardly moves the ship sails at once. Step the clock and the sailings
move with it. **Borders** lists every border crossed, each with how the
country the journey began in stands to the one entered and whether the two
quarrel over that border, and the profile marks them as dashed lines in the
Diplomacy layer's colours. For a rival's land, a tense neighbour's or a
disputed border on the way there is a **Go round** button: the way is found
again keeping out of that country (never out of the countries the two towns
lie in), the panel says so when nothing leads round, and *Take the direct
way* goes back.

The pin button is the **Notes tool**. Click a spot to pin a note there: a
title, a few lines, and one of five marks. Click a note to change it or take
it away. Notes are ringed and named on the planet on every layer, turn up in
Find and in the readout, and are printed as a chapter of the gazetteer. They
travel in the link and the saved file, and no stage reads them, so writing
one draws nothing again. A new seed clears them.

The square-and-glass button beside the ruler is the **regional zoom**. With
it out, click the planet to place a square there, pick how wide it is (150 to
2,400 km, up to half the planet's radius) and how fine (512, 768 or 1,024
pixels a side), then press **Zoom in**. A few seconds later the square fills
the stage, worked out again at a fraction of a kilometre a pixel: often thirty
or more times finer than the world's grid of about 30 km. Its ground is the
world's at the world's scale, with finer relief laid on and worn down again by
rain and rivers, so it has valleys, ridges, a coast with coves and islands,
and rivers that branch all the way up. Lakes stay where the world has a basin
or where ice once scoured the ground. Temperature follows the finer height,
and rain the finer slopes, keeping the region's total. The biomes are read
again from both. The world's towns, roads, sea lanes, borders, names and
sights are laid on top, and what only the finer raster shows is found and
named in the local language: peaks, falls, gorges, lakes and small islands,
listed beside the map. Drag to pan, scroll or pinch to zoom, and point at the
ground for its height, climate, biome, water and people. The layer buttons
switch between terrain, biomes, temperature and rain; the switches show or
hide the rivers, borders, towns, sights and names. **Picture** saves what is
on screen at twice the raster's size, and **Heightmap** the ground as a 16-bit
PNG. **Planet** or Escape goes back. A region is built from the world, not
saved with it: the same square of the same world always comes out the same.

A region of a world with countries is **furnished**: villages stand on
settled ground that is warm enough, away from the towns, named in the local
language; fields lie around every town and village, as many as its people
need, where the ground can be farmed; a track runs from each village to the
nearest larger village, town or road; and where a road or a track crosses a
river there is a bridge. Villages and tracks are **the planet's, not the
square's**: each village sits on a lattice fixed to the planet and is decided
by the world's own data and a hash of its place, so two regions of the same
size that overlap hold the same villages, with the same names and people,
and the same tracks between them. Click a town for its **street plan**: its
walls, districts, market, harbour and bridges, laid out on the river, the
coast and the roads that the region gives it and sized by its people and its
wealth; the plan saves as an SVG. A region of a world whose history and
chronicle have run **knows the past**: the chronicle's lost towns and fallen
capitals lie in it as **ruins**, dashed rings on the map with the Sights
switch, listed beside it and read out under the pointer with how many lived
there and how long ago they left; each town in the list says when it was
founded; and a street plan shows the **old town**, the blocks that stood
within the town of its founding era, darker on older ground about the market,
and gives a people of another language that lives in or beside the town a
**quarter of its own**, named for it. The **Fields** switch shows the
farmland on the terrain and the biomes; villages, tracks and bridges go with
**Towns**. **Atlas page** saves the region as an SVG for print in the style
picked beside it: parchment, ink, or a hex map whose hexes are a round number
of km across (the smallest that puts at most 32 down the page), numbered
column and row. With the hex map picked, **Hex key CSV** and **Hex key
JSON** save a table of every numbered hex: terrain, relief, fields, country,
river, road or track, bridge, settlement, sights, the ruin in it and the
people of another language than the country's own that lives there. The open region is part of the link, so a shared link opens
on it. **Keep** stores the square under a name with the recipe; the regional
zoom's panel lists the kept regions (24 at most) and opens them again.

The pencil button beside the ruler is the **Edit tool**. Click a town or a
name to rename it, or click land to put a new capital or a new town there
(up to 250 towns by hand; each is named in the language of its ground) or
move the capital of the country you clicked. Every edit reruns the Countries stage at
once, and the panel lists them, each with an undo. The edits are part of the
recipe, so they travel in the link and the saved file. A new seed or a preset
clears them; a pencil on the country card renames the country or its capital.

On a tablet or a phone the planet stays on screen and the rest folds around it.
The pipeline becomes a rail of numbered steps, down the side on a wide screen
and along the bottom on an upright one. Tap a step to open its settings in a
panel beside or under the planet; tap it again, or the ✕, to fold the panel
away. Drag with one finger to turn the planet, pinch to zoom, and tap a spot to
pin its readout (tap the pin or the readout to let it go); a tap on a country
also opens its card. Where there is no room to keep the map key out, a button
above the zoom buttons brings it up.

**Save** downloads the full world (`.planet`, about 6 MB; drift frames
optional), everything that was generated for it (`.world`, about 170 MB; see
[The .world file](#the-world-file)) or the recipe (`.planet.json`, about
1 KB). **Open…** reads all three. The same menu exports the world for use elsewhere: see
[Taking the world elsewhere](#taking-the-world-elsewhere).

## Layout

```
backend/
  cmd/server        the HTTP server
  cmd/planetgen     headless generator → PNGs
  internal/
    geo grid noise rng par pq   sphere maths, icosphere grids, OpenSimplex2, seeds, parallel-for, heap
    vector          cells → lines: outlines, borders, chained paths, antimeridian cuts
    koppen          Köppen climate classes from the stored climate
    pipeline        Stage interface, keys, LRU cache, single-flight job runner, the presets, recipes in a query string
    stages/         supercontinent plates drift surface sealevel climate erosion hydrology biomes habitability resources countries nature trade (twice: before the history, and last) history faiths chronicle
    travel          a journey between two towns: the heights along it, and the days it takes in each month
    tect            the forces on the plates: slab pull, trench suction, ridge push, drag, collision, the swell (shared by plates and drift)
    hydro           priority-flood, receivers, runoff (shared by erosion and hydrology)
    world           the data each stage produces
    render          fields → equirectangular PNG layers, normals, frames, preview, heightmap, the link picture
    export          the finished map as GeoJSON and SVG, the atlas pages (parchment, ink and hex) and the key to the hex page
    planetfile      .planet ZIP and recipe, with validation, and the .world ZIP of every stage's output
    region          the regional zoom: a square of the world on a fine raster, its erosion, water, climate, biomes, sights and pictures, its villages and tracks from a lattice fixed to the planet, its fields and bridges, its towns' street plans, its atlas pages and the key to its hexes
    api             HTTP handlers, the WebSocket progress stream, link pictures and page tags
    web             the embedded frontend build (build tag `embed`)
  testdata/golden   per-stage output hashes for three fixed seeds
frontend/src/
  main.ts           starts the page: asks the server what it can do, makes the parts under app/, paints the first world
  app               the page, a part to a file: what the parts share (app.ts), the picture and its overlays (scene), what each layer draws (layers) and its loading (display), the readout (probe), clicks, places and the search, the five tools (tools/), runs on the server (run), the controls, the top bar, the Save menu, the keys and the view in the link (link)
  api               REST + WebSocket client, 16-bit PNG decoder, the .planet inside a .world file
  shaders           shading.glsl (shared), projections.glsl, globe.vert/frag, map.frag
  globe map2d       the two views
  overlays          rivers, roads, sea lanes, wind/current arrows and particles, plate arrows, capital and city rings, name labels, the measured lines, the region square
  countries.ts      country colours, readout, legend and card text, marker shape, which names show
  history.ts        an era as rows for the names and rings, its colours, readout and key, the timeline's stops and events
  erastate.ts       a state of the past: how the states of an era stood to each other, the tongues spoken then, and its card
  search.ts         every name in one list, and how a typed word ranks them
  region.ts         the regional zoom: its square on the planet, sizes, readout, scale bar and pan-and-zoom camera, and the regions kept with the recipe
  notes.ts          the notes pinned on the planet: read, write, add, change, find
  daytime.ts        the time of day: where the star stands at an hour, the local time, how brightly a country's lamps burn
  calendar.ts       the planet's calendar: its day, year, moons and months, and the tides in words
  moons.ts          the moons on the clock: each one's phase and place in the sky, and the tide at a harbour by the hour
  diplomacy.ts      how countries stand to each other: the layer's colours, the key and the card's lines
  tongues.ts        languages, dialects and minorities: the layer's colours, the key and the card's lines
  townplan.ts       a town's street plan as an SVG
  climatechart.ts   the climate chart of a place, with its band from cold nights to warm afternoons
  chronicle.ts      the chronicle: a country's history in lines, a town's past, ruins and holy places, the months' names
  journey.ts        a journey's elevation profile and its days by month, as pictures
  peoples.ts        culture families and migrations, and what a name means
  trade.ts          the trade's key and readout, wealth in words
  measure.ts        which town a click means, the distance as the crow flies, the road and sea legs, the journey time
  months.ts         the month slider: which layer, season and sun a month means
  resources.ts      the Resources layer's key and readout, deposit pins and notes
  namepath.ts       a river's or range's name laid out letter by letter along its line
  edits.ts          the hand edits: read, write, add, undo, describe
  renames.ts        every renamable thing, and which one a click means
  lights.ts         the lamplight texture of the night side
  state.ts          the recipe in the address, and what a preset changes
  viewlink.ts       what a link says of the view: the layer, the clock, the month, the era, the open card and the pin
  zones.ts          share of the land each climate zone covers
  capture.ts        the planet view with its names as a PNG
  atlas.ts          atlas print: paper sizes, the part of the world on screen, the page as a PNG at a dpi
  ui                top-bar wiring, pipeline list, settings panel, toolbar, timeline, legend, cursor readout, finder, country card, measure panel, edit panel, region panel and region view, atlas print dialog
```

## Pipeline

| # | Stage | Reruns when you change |
| --- | --- | --- |
| 1 | supercontinent | seed, land % (unless the crust lock is set), cratons, roughness, tectonic level, planet radius |
| 2 | plates | block and plate counts, rift wiggle, slab speeds, the age sea floor sinks at |
| 3 | drift | steps, Myr per step, subduction/collision strength, erosion, snapshots, slab speeds, the age sea floor sinks at, hotspots, island height |
| 4 | surface | surface level, detail noise, coastline detail, the sketch and brush strokes |
| 5 | sealevel | land % (or the sketch's) |
| 6 | climate1 | axial tilt, star strength, monsoon, day length, eccentricity, perihelion |
| 7 | erosion | iterations, K, m, talus angle, sea level change |
| 8 | climate | same as stage 6 |
| 9 | hydrology | river threshold, lake evaporation |
| 10 | biomes | the biome table |
| 11 | habitability | weights, coast bonus, plate hazard, lake water, reaches, regional mix; the curves file |
| 12 | resources | abundance |
| 13 | countries | country count, capital spread, wilderness, the barriers, reach across water, city count, city pull, cultures, culture barrier, natural borders, world population, road network, pull of resources, sea routes, the hand edits |
| 14 | nature | day length, moons, the first moon's month (hazards, ecosystems, tides and the calendar from the terrain, climate and rivers) |
| 15 | trade1 | (nothing of its own: the countries' goods and the road and sea network) |
| 16 | history | centuries, turmoil, disasters |
| 17 | faiths | first faiths, turmoil |
| 18 | chronicle | (nothing of its own: it words what the stages before it worked out) |
| 19 | trade | (nothing of its own: the same goods and network as stage 15, and the chronicle's diplomacy) |

The history reads the resources, nature and trade as well as the countries:
deposits are fought over, rich harbours found colonies, and a disaster where
the land is dangerous can bring a state down. The chronicle reads the
countries, nature, trade, history and faiths; it adds to the history and
changes none of it.

**Trade runs twice**, as the climate does. Diplomacy is read from who trades
with whom, and trade from who is on what terms, so one of them has to go
first. Stage 15 is the trade with every border open: the history takes its
trading towns from it, and the chronicle its diplomacy. Stage 19, the last,
reads that diplomacy back, and is the trade the map, the card, the Wealth
layer and the gazetteer show. Until a world is generated to the end, the
page shows the first pass and says so in the Wealth key. A change to the
history, the faiths or the moons therefore works the last trade out again,
and nothing before the history.

Four settings belong to no stage: the notes, the open region, the kept
regions and the view of a shared link. They are saved with the recipe and
change no key.

The planet radius is in every stage's key but those of surface and sealevel,
so changing it reruns nearly everything.

A stage's cache key is `SHA-256(name, version, its own params, upstream keys)`.
The server log shows `RUN` or `HIT` per stage for every job.

On a 16-core desktop the default world (tectonic level 6, surface level 8)
takes about 7 seconds; the 200 Myr drift is about 2.5 of those.

## API

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/schema` | every setting with its range and default, and the presets |
| POST | `/api/plan` | stage keys for a recipe, and which are cached |
| POST | `/api/jobs` | start a run (`through` defaults to `chronicle`) |
| WS | `/api/jobs/{id}/events` | started, progress, frame, done, error, cancelled, finished |
| DELETE | `/api/jobs/{id}` | cancel |
| GET | `/api/stages/{key}/manifest` | layers, decode ranges, sea level, planet radius, plate table, country and culture tables, place names, sights, ports, deposits, the resource table, Köppen classes, the number of months, the history (provinces, states that ever held land, and each era's states and events), stats |
| GET | `/api/stages/{key}/layers/{layer}?size=2048` | PNG texture; size is 256, 512, 1024, 2048, 4096 or 8192 |
| GET | `/api/stages/{key}/frames/{n}?layer=elevation` | drift frame PNG |
| GET | `/api/stages/{key}/rivers` | river polylines |
| GET | `/api/stages/{key}/roads` | road and sea lane polylines: `{roads, lanes}` |
| GET | `/api/stages/{key}/route?from=3&to=57&avoid=4,9` | the shortest way by road and sea between two towns of a countries stage: `found`, `km`, `roadKm`, `seaKm`, the line, its `legs` (each `road` or `sea`, with its km and line) and the towns passed. A town's number is its place among the capitals (in table order) followed by the cities. `avoid` lists countries, by id, the way keeps out of; the two towns' own countries are never avoided |
| GET | `/api/stages/{key}/profile?from=3&to=57` | the journey between two towns of a countries stage, numbered as for `route`: samples along the way (km, height, biome, sea or land), the marks on it (towns, the highest point, river crossings), the climb and the descent, and for each month the days it takes, what slows it, whether it is closed, and the afternoons and nights along the way (`dayC`, `nightC`, `hotC`, `coldC`); the `borders` crossed, each with the relation of the home country to the one entered and whether the border is disputed (from the chronicle, when it is cached); and the `sailings`, one for each sea leg, with the port, its harbour, its tide at springs and the days to the quay in fair weather and in each month. `avoid` works as for `route`. The other stages it reads must be cached |
| GET | `/api/stages/{key}/climate?lon=…&lat=…` | a climate chart: the twelve months' temperature and rain at the cell nearest a point of a final climate, each month's daily swing (`swing`, with `swingMean` for the year), its Köppen class, and its height when the terrain is cached |
| GET | `/api/stages/{key}/reigns?polity=7` | the rulers of one state of a history stage, the first first: name, house, the years of the reign and what it is remembered for |
| GET | `/api/stages/{key}/flags/{id}.svg?w=120` | the flag of a country (countries key) or of a state of the past (history key) |
| POST | `/api/explore` | the seed explorer: a recipe worked out coarsely through its sea level; answers a 320 × 160 thumbnail and the count of continents, islands and inland seas, the land share and the share of upland |
| GET | `/api/preview.png?seed=…&landPct=…` | the planet of a recipe seen from space, 1200×630, for link previews. Generates the world if it has to |
| GET | `/api/export?key=…&kind=full\|recipe\|world&frames=1&notes=…` | download: the `.planet` save, the recipe, or the [`.world` file](#the-world-file) of everything generated up to the stage the key names (409 before erosion). A `.world` always has every drift frame, and is streamed |
| GET | `/api/export/heightmap?key=…&size=4096` | 16-bit PNG heightmap; size is 2048, 4096 or 8192 |
| GET | `/api/export/vector?key=…&format=svg\|geojson` | the map as a drawing or as map data |
| GET | `/api/export/atlas?key=…&style=parchment\|ink\|hex\|diplomacy\|languages\|swing&paper=a3&orient=auto&bbox=w,s,e,n&hexes=40&title=…&flags=1` | a printable page as an SVG sized in mm; see [Atlas print](#atlas-print). Every argument but the key is optional. The thematic styles answer 409 for a world that cannot have what they draw |
| GET | `/api/export/hexkey?key=…&format=csv\|json&paper=a3&orient=auto&bbox=w,s,e,n&hexes=40` | the key to the hex atlas page drawn with the same arguments: a row for every numbered hex, with its middle, terrain, country, river, road, town, sights, ruin and minority |
| GET | `/api/export/gazetteer?key=…&format=html\|md&notes=…` | the world as a book of its countries; see [Gazetteer](#gazetteer). `notes` gives the notes to print, as the recipe holds them; without it the ones the world was drawn with are printed |
| POST | `/api/import` | multipart upload of a `.planet`, a `.world` or a recipe. Of a `.world` only the `.planet` inside is read; the app sends just that part |
| GET | `/api/biomes/default` | the biome table in use |
| GET | `/api/habitability/default` | the habitability curves file in use |
| POST | `/api/regions` | work out a region: `{key, lon, lat, sizeKm, size}` with any stage key of a world run through its biomes. Answers its id, frame, corners, rivers, towns (each with its founding and its peak where the chronicle is written), roads, lanes, sights, ruins, labels, villages, tracks, bridges, biome table and stats; `history` says whether the region could read the history and the chronicle. The last four regions are kept; they are built one at a time, and 503 means the line is full |
| GET | `/api/regions/{id}` | the same answer again |
| GET | `/api/regions/{id}/layers/{layer}` | PNG of `terrain`, `biome`, `temperature`, `precipitation`, `borders` (transparent but for the borders) or `farmland` (transparent but for the fields) |
| GET | `/api/regions/{id}/atlas?style=parchment\|ink\|hex&title=…&hexKm=…` | the region as a page for print, an SVG sized in mm. `hexKm` sets how far a hex of the hex page reaches from side to side; without it a round number is picked |
| GET | `/api/regions/{id}/hexkey?format=csv\|json&hexKm=…` | the key to the region's hex page: a row for every numbered hex, with its middle, terrain, relief, fields, country, the flow of its river, road or track, bridge, settlement, sights, ruin and minority |
| GET | `/api/regions/{id}/towns/{n}/plan` | the street plan of town `n` of the region's list of towns: its outline, walls and towers, blocks by district (each marked `old` inside the town of its founding era), streets, market, river and bridges, shore and piers, when it was founded, the people whose quarter it holds, and a line that says what kind of town it is |
| GET | `/api/regions/{id}/probe?x=…&y=…` | what lies at one pixel: height, water and depth, temperatures, rain, biome, discharge, ice, country, culture, people per km² |
| GET | `/api/regions/{id}/heightmap` | 16-bit PNG heightmap of the region, −12,000 m black, +12,000 m white |

Layer responses are addressed by stage key and served `immutable`.

## How the plates move

Nothing aims the plates. Each one turns at the rate at which the forces on
its edges balance the drag of the mantle under it, worked out again every
step, so a plate changes course only when its edges do.

| Force | What it does |
| --- | --- |
| Slab pull | Sea floor sinking at a trench drags its plate after it, at about the speed the slab sinks: 2 cm a year for new floor, 8 for floor 100 Myr old or more (the two *Slab speed* settings). This is what makes ocean plates with a long trench the fast ones |
| Trench suction | The plate above a trench is drawn toward it at half the slab's speed, as the slab rolls back |
| Ridge push | Young, high floor at a spreading ridge slides off it: a small push |
| Mantle drag | Grows with the plate's area, twice as fast under continents. Plates that are mostly continent are the slow ones |
| Collision | Two continents pressed together hold each other back. They fuse into one plate only after 25 Myr of it |
| The swell | A wide continent blankets the mantle, which warms and swells under it over about 100 Myr; the rim of the continent slides off the swell, outward. The heat stays where the continent was and fades as slowly |

The world starts with the supercontinent as **one plate**, welded from
*Continental blocks*, and the ocean plates round it (one a giant, the rest
falling away in size). What happens next are events, looked for every 4 Myr:

- **A trench is born** where sea floor older than *Sea floor sinks after*
  (180 Myr) lies on a plate boundary. Off a quiet coast of its own plate the
  old floor tears loose as a new plate and starts down under the continent,
  which is how an ocean that opened begins to close again.
- **A continent rifts** where two parts of its plate would move apart if
  nothing held them: pulled by trenches on opposite sides, or sliding off the
  swell. The weld between blocks under most tension for its strength
  stretches into a rift valley, faster over a mantle plume, and parts once it
  has stretched far enough; one rift at a time per plate, the weak welds
  first. A supercontinent so comes apart over 100 Myr and more, not at the
  start. A continent of one block has no weld and never rifts.
- **A back-arc basin opens** where a trench with an old slab retreats faster
  than the plate above follows: the strip along the trench goes with it for
  25 Myr, new sea floor opens behind, and the arc then rejoins its plate.

The drift's statistics (in a `.planet` file's manifest, and printed by
`planetgen`) count them: `rifts`, `trenches`, `marginsFailed`, `backArcs`.
`planetgen -through drift -timeline 9` draws nine frames of a run side by
side, with the plate boundaries, as `drift_timeline.png`.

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
sheet (the wetter the place, the warmer that may be). The **Ice sheets** layer
shows its thickness; the ice stands high, which cools its own surface.

The **Climate zones** layer sorts the land into Köppen's classes, in the
colours of the usual maps, and the key lists the share of the land each
covers. The classes follow Köppen's rules on the twelve stored months, as
Peel and others set them out in 2007. They are worked out when the layer is
drawn and are not an input to anything.

The stage stores the two half-year means, the warmest and the coldest month,
and all twelve months of temperature and rain. A month's temperature comes
from the energy balance's own month, with the season's corrections for wind,
sea and height spread over the year so that each half-year's six months
average to its stored mean. Rain needs a third run of the moisture model, for
the equinox; a month's rain is fitted through that and the two half-years,
and each half-year's months add up to its stored total. Under an ice sheet
the months are damped so that summer stays below freezing. The months add
about 0.2 s and are only kept on the final pass. The pass that feeds erosion
runs one grid level coarser than the final one: erosion only needs to know
where the rain falls and where the ice lay.

### Planet settings

*Planet radius* (Supercontinent stage, 3,000 to 15,000 km) scales every
distance and area: country sizes, road lengths, the measure tool, the spread
of heat and the reach of the moisture model. Plates keep their speed in cm a
year, so on a small planet they cross the whole world in the same time and
pile up much more mountain; below 3,000 km that froze the world over, which is
why the range stops there.

*Day length* (Climate stage, 6 to 240 hours) sets how many wind belts each
hemisphere has. Earth's 24 hours give three (trade winds, westerlies, polar
easterlies); the count goes with `3 × (24 / day length) × (radius / 6371)`,
rounded to an odd number from 1 to 9, so a 12-hour day gives seven and a
slow one only one great cell from equator to pole. A faster spin also has more
Coriolis force and carries less heat toward the poles. More belts means more
storm tracks and more rain; a very slow day leaves the land dry.

*Sea level change* (Erosion stage, −300 to +300 m) moves the sea after
everything else is fitted, as a "what if": −120 m is roughly the last ice
age, which opens land bridges over shallow shelves. Land % then no longer
holds exactly.

*Land % at the start only* (Supercontinent stage, off by default) fits the
sea level to land % once, as the supercontinent breaks into plates, and then
holds it at that height through the drift, the surface and erosion. Mountain
building, rifting and erosion then decide how much land the finished world
has, rather than the sea rising or falling to keep land % exact; the timeline
shows the coasts move against the one sea level. The terrain legend gives
the share of land the world ended with; with the defaults it comes out a few
points above land %.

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
fitted again afterwards, so land % stays exact (unless *Land % at the start
only* holds it where it was): fjords flood and the shallowest deltas become
land. Then the *Sea level change* setting, when it is not 0, moves the sea by that much.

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

The habitability stage scores every land cell from 0 to 1 for how well people could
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

## Resources

The resources stage reads what the land holds from its rock and tectonic
history, as four fields from 0 to 1, each broken into patches by noise so
there are rich cores and empty gaps:

| Resource | Where |
| --- | --- |
| Metal ores | Along the mountain belts the drift built (more where the belt stands high and is worn open), on the old continental shields, and less on island arcs, hotspots and rifts |
| Coal | Broad, flat, wet lowlands of the continental platforms, and the forelands of collision belts |
| Salt | Closed basins in dry country and their salt lakes, hot and dry sea coasts, dry rift floors |
| Fertile soil | Floodplains of big rivers, ground near volcanoes, and temperate grassland with moderate rain; none on ice, bare desert or steep ground |

The **Resources** layer colours each place by its richest resource and the
readout gives all four. On an Earth-like world ore is drawn on about 5 to 7 %
of the land, coal 3 to 5 %, salt 1 to 3 % (less on a wet world) and good soil 10 to 15 %.
*Abundance* scales how much land holds enough to draw. The richest places of
each kind become deposits: up to 24 for ore, 14 for coal and 10 for salt, at
least 600 km apart. An ore deposit is iron, copper, gold, silver or tin, by
the setting it lies in (arcs lean to copper and gold, collision belts to tin
and iron, shields to iron and gold).

## Countries

The last stage draws a plausible political map from the finished world, with
named countries, capitals and cities, then counts the people, lays roads and
names the geography. It is one snapshot for worldbuilding,
with no history behind it. The map itself follows from the world alone; the
seed chooses the names. The same seed and settings always give the same map
and the same names.

**Cultures** come first. A culture is a people with a language of its own.
*Cultures* sets how many there are; each starts from a heartland, picked like
a capital on the best land and spread evenly, and all spread at once until
they meet. The going is harder over mountains, poor land and water, so that
is where peoples part. A people crosses up to 800 km of sea, further than a
state can hold. Land nobody can live on, such as an ice sheet, has no
culture. The **Cultures** layer shows them, with each one's share of the
world's people; several countries usually share one.

**Capitals** go to the best habitable land, one at a time. Each pick is the
place with the best score that is not yet crowded by an earlier capital.
*Capital spread* sets how far that crowding reaches: 0 puts capitals on the
very best land wherever it is, 1 spreads them evenly.

**Cities** come next, picked the same way from the land still free of
capitals and earlier cities. *Cities* sets how many. *Pull of resources*
draws them toward ore, coal and salt, makes the towns beside a deposit
larger, and gives a capital with rich land around it more strength; at 0
resources change nothing.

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
| Land of another culture than the country's own | Culture barrier |

Moving up or down a river is cheaper than open ground (*Travel along rivers*),
so a country that starts on a river holds both banks, while one that arrives
from outside stops at it. A capital with rich land around it gets a head start
(*Heartland advantage*) and also spreads faster, up to nearly twice the plain
pace, while one on meagre land spreads at down to half of it. So a few
countries come out large and many small, rather than all alike.

**Natural borders.** Where two countries met is only roughly where a border
belongs. The land within *Natural borders* km of each border is therefore
handed out again: it is flooded from both countries at once, the easiest
ground first, so the two meet on the hardest line between them. That line is
the crest of a range, a great river, the divide between two river basins, the
edge of barren land or the edge of a culture, weighed by the same barrier
settings as above. On open ground with no such line the strip is shared by
distance, which irons the small kinks out of the border. Capitals never
change hands, and coasts and the edge of the wilderness do not move. At 0 the
borders stay where the countries met.

**Wilderness.** Land scoring under *Wilderness below* belongs to no one, though
a country may reach across it. Ice sheets have no score and stay empty unless
the setting is 0. Patches of a few cells are merged into what surrounds them.

You can get fewer countries than you ask for: the land may run out of room
for capitals, and a country squeezed to almost nothing by a strong neighbour
is dissolved. An island beyond every country's reach across water stays
unclaimed unless a capital was placed on it.

**Names** come from made-up languages, one per culture, each with its own
small set of sounds and endings. A country and its capital are named in the
language of the culture the capital stands in; a city in that of its own
ground, so a country that reaches into another culture holds towns with
foreign names. No name is used twice. Each name is drawn on its own from the
seed and the place it belongs to, so moving one capital by hand renames
nothing else.

The **Countries** layer fills each country with a colour no neighbour shares,
rings each capital and puts a smaller ring on each city. The **Borders** switch
draws the same lines and markers over any other layer. Names are drawn with
them: country names always, capital names once you zoom in a little, city
names when you zoom in further; a name that would cover a more important one
is left out. The readout gives a country's name, area and average
habitability, such as "Monora · 662,669 km² · habitability 0.86", and the name
of a capital or city under the pointer.

A `.planet` file does not store countries or resources. They are worked out again when the
file is opened, like climate and biomes.

### People

*World population* is shared out over the land by its habitability score:
density goes with the score to the third power, so the best land holds
hundreds of times the people of marginal land. The **Population** layer shows
people per km² on a log scale that tops out at this world's densest land. A
country's population is the sum over its land. A city holds 7 % of the people
who live nearer to it than to any other town of its country; a capital also
3 % of its whole country. The figures are plausible, not a model of history,
and are rounded to three digits.

### Roads

Roads link the capitals and cities over land. A road keeps to low, good
ground, follows valleys, and pays a little for every river it bridges. Each
pair of neighbouring towns has one cheapest road between them; the roads are
built cheapest first, and one is left out when the roads already built get
there without too long a detour. *Road network* sets how long a detour is
acceptable: low values keep the trunk roads, 1 builds every road, 0 none.
Roads do not cross water, so an island has its own network.

### Ports and sea routes

A town is a **port** when it has a good harbour within two cells of it. A
harbour is good where the coast is sheltered (a bay, with land on most sides)
and better where a river comes down to it. A short road joins the town to its
harbour. Every road network and every town without a road also gets a port,
from the town nearest the sea, so no island is left out.

**Sea lanes** run between ports over the open sea. Each pair of nearby ports
has one shortest lane; the lanes are built shortest first, and one is left out
when the lanes and roads already built join its ends without too long a
detour. A road counts at twice its length here, since a ship is faster than a
cart. *Sea routes* sets how long a detour is acceptable, like *Road network*
does for roads: 0 builds no lanes. The **Sea routes** switch draws them as
dashed lines; port towns carry an anchor beside their name.

The measure tool asks the server for the shortest way over roads and lanes
together, and shows the road and sea legs apart.

### Deposits

The **Resources** switch pins the deposits the resources stage found on land,
named in the local language (*X Mines*, *X Coalfield*, *X Saltworks*), the
richest from far out and the rest as you zoom in. A deposit within *Natural
borders* km (at least 100) of another country's land is **disputed** between
the two; the readout and its card say so. Each country row also gives its
share of the world's ore, coal, salt and good soil.

### Hand edits

The Edit tool writes the edits into one hidden setting of the Countries
stage, `edits`, as JSON text:

```json
{"names": {"c81": "Gondor", "p-river-307350": "Long Water"},
 "capitals": [{"lon": 110.762, "lat": -33.665, "from": [109.206, -33.693]},
              {"lon": -110.293, "lat": 46.666}]}
```

Every named thing has a key in the manifest: a country `c` and the cell its
capital was generated on, a capital or city `t` and its cell, a culture `u`, a
place `p-kind-cell`, a sight `s-kind-cell`, a deposit `d` and a highest point
`k`. A rename replaces that thing's name everywhere it is quoted. A capital
with `from` moves the generated capital standing within one cell of that
point; one without adds a capital and so a country. A capital goes to the
nearest land within five cells of where it was put, and is dropped when there
is none, when that spot already holds a capital, or past 250 countries.
Moved and added capitals are never dissolved for being small. Edits that
match nothing, from another seed for instance, are ignored. The server keeps
at most 500 renames and 250 capitals, names of up to 40 characters.

### Country facts

Each country's row in the manifest also lists its neighbours over land,
whether it is landlocked, its highest point and its longest river. The
highest point takes the name of a pinned summit when it is one, and is
otherwise named in the country's language, with the range it stands in. The
longest river is the named river with the most km inside the country; the
card gives that stretch next to the river's whole length.

### Place names

The **Names** switch writes the geography on the planet, each name in the
language of the culture it lies in (at sea, of the nearest capital):

| Named | What counts as one |
| --- | --- |
| Oceans and seas | The sea is split where it narrows: two basins stay apart when the strait between them is under four fifths as wide as the smaller basin. From 100,000 km²; an ocean is over 8 million km² |
| Continents and islands | Connected land. A continent is over 5 million km²; the 60 largest islands are named |
| Mountain ranges | Connected high ground of at least 40,000 km². High is above 85 % of all land, kept between 800 and 2,500 m |
| Deserts | Connected desert biome of at least 80,000 km² (any biome with "desert" in its name) |
| Lakes | The 40 largest, from 3,000 km² |
| Rivers | The 60 largest that run at least 300 km. A river keeps its name upstream along the branch that carries the most water |

A name shows once the thing it names is large enough on screen, so zooming in
brings out the smaller ones. A river's name is written along the middle of
its course and a range's along its crest, letter by letter, turned so it
never reads upside down; when that stretch of line is too short on screen or
runs behind the globe, the name waits until you come closer.

### Sights

The **Sights** switch pins the notable natural places, each with a name in
the local language and a line about it in the readout. The greatest of each
kind shows from far out, the rest as you zoom in.

| Sight | What is pinned |
| --- | --- |
| ▲ Peaks | The highest point of the world and the highest summit of each named range, ten in all |
| ▲ Volcanoes | Summits on the mountain arcs, island arcs and hotspots the drift built: the highest three of each, ten in all |
| ▼ Deeps | The deepest points of the sea, below 6,000 m, at least 2,000 km apart |
| ◆ Falls | Where a river of some size comes down 150 m or more within one cell. A cell is about 30 km, so these are stretches of falls and rapids, not a single drop: the [regional zoom](#using-it) finds the falls themselves |
| ◆ Canyons | A large river lying 700 m or more under the ground beside it |
| ◆ Passes | The highest point of a road, where it climbs at least 400 m over high ground |
| ● Straits | The narrowest water between two named seas, up to 300 km wide |
| ● Deltas | The mouths of the six largest rivers that reach the sea |
| ● Lakes | The largest lake, the highest large lake and the largest salt lake |

## History

The History stage writes how the countries of today came to be. Switch the
timeline to **History**: its stops are eras half a century apart, from the
first states to **Now**, the map as the Countries stage drew it. Each era
shows the states of the time in their colours, with their names and a ring at
each seat, and the key counts them and names the largest and the empires.
Under the scrubber the era's events are listed: who rose, spread, conquered,
broke away, joined another or fell apart. Click a line and the view turns to
where it happened. Over a state the readout gives its name, size, seat and the
years it lasted. Entering History turns the layer to Countries unless the
Borders switch is on, in which case the era's borders are drawn over any
layer, or the layer shown follows the eras itself. The measure tool and the
edit tool need the world of today: they close in the past and ask you to move
the timeline to Now.

**The card and two more layers follow the slider.** Click a state in an era
of the past for its **card of then**: its seat and how many lived in it, who
ruled it, its share of the land states held, the tongue of its court, the
years it held land and what it is today, its largest towns at their size then
(with the towns that have since been lost), what the history tells of it
between the era before and this one, and its friends and foes of the time. A
card left open follows the slider: a country of today becomes the state it
was in the era shown, a state of the past the country it is at Now, and the
card closes, with a line saying so, where it held no land. The state on the
card is outlined. The **Diplomacy** layer in an era colours each state by how
it stood: at war (a war, a conquest or the fall of an empire told since the
era before), uneasy (one told up to a century earlier, or a state that broke
away), in a union, or at peace; with a card open the others are coloured as
seen from that state, states of its language on good terms. The
**Languages** layer in an era colours each people by the tongue it spoke
then: a language that had not yet branched off is drawn in the colour of the
one it grew out of, named *Old …* in the key with the languages that later
came from it and the number of states that spoke it. The dialects, the blocs
and the disputes are those of today and are shown at Now only.

| Setting | What it does |
| --- | --- |
| Centuries | How far back the history reaches, 0 to 50 (default 20). 0 writes no history |
| Turmoil | How often states conquer each other, break apart and gather into empires, 0 to 1 (default 0.5). At 0 they only grow |

**How it is written.** The land is cut into provinces: each town of today with
the land of its country nearest to it. The history is written backwards from
today, so it always ends on the map you see:

- **Settling.** Land is settled outward from the cradle of each culture, along
  the land and the sea routes, and is full after six-tenths of the eras.
  Stepping back in time, the land settled last falls away. Read forwards, the
  first states rise in the cradles and spread over the land.
- **Breaking and joining.** Where taking away that land cuts a state in two,
  the cut-off pieces become states of their own. Read forwards, they join it.
- **Undoing.** Each era some changes are undone, more of them the higher the
  turmoil: a far part of a state is made a state again (read forwards, it was
  conquered), a state is merged into a neighbour (read forwards, it
  broke away), or three to six neighbours are put together into an empire
  (read forwards, the empire fell apart). A state may hold at most a quarter
  of the land and an empire 22%, and a state takes part in one change an era.

**What else moves it.** The history is still written backwards, and three
more things are worked into it:

- *Towns and people.* Each era has its own towns and its own count of
  people. A province is settled before its town is founded, a town grows
  with the world, and about one province in seven once had a town that is
  gone: dwindled, sacked, struck by a disaster, or a mining town whose mine
  ran out. Lost towns are ruins of today. The timeline shows each era's
  towns and people.
- *Rulers.* Every state has a list of rulers by house, with the years of
  each reign. The events say who conquered whom and under which ruler, the
  card names the ruler of today and folds out the reign list, and
  `/api/stages/{key}/reigns` serves it.
- *Trade, deposits and disasters.* A rich state conquers more readily; two
  neighbours go to **war** over a deposit and a town changes hands; a state
  with a rich harbour founds a **colony** over the sea, which may later
  declare itself free; a **mine** is opened and, eras later, runs out; and a
  disaster may bring a conquest, a lost town, a breakaway or a collapse.

States that never reach today get names in their culture's language, unused
by any country; an empire is "the Empire of" its seat. Colours are picked so
that no two states that ever bordered each other share one, and today's
countries keep theirs where they can; while History is on, today's map uses
the history's colours, so a state keeps its colour to the end. The stage runs
in a few tens of milliseconds.

Through the API, the history stage's manifest carries `history`: the
`provinces`, every state that ever held land (`polities`, with the eras it
lasted), and `eras`, oldest first, each with its years ago, its states (id,
polity, seat, label position, area, the people living on its land today) and
its events. Each era has a layer, `era00`, `era01` and so on, drawn like the
country layer: 0 is water, 255 land no state holds, and the rest the ids of
that era's states.

## Peoples, wealth, moons and the chronicle

**Peoples and names.** Cultures are gathered into families by how near
their hearths lie, about one family to three cultures. In a family the
culture on the best land is the homeland, and every other one branched off a
culture already there, which gives each a parent and a time it split. The
Cultures layer draws the migrations as arrows from parent to child, the card
says where a language comes from, and the gazetteer lists the families. A
language has words: descriptors and nouns ("high", "river", "moon"), shifted
in sound from the parent's. Place names are put together from them, so a
name can say what it means, the card folds out *Some of its words*, and the
gazetteer prints a glossary.

**Wealth.** The trade stage reckons how well off each country is, an index
with the world's mean at 100, from what its land yields per head, a
merchant's margin on what it sells and buys, and a larger one on what only
passes through it. A town is richer than its country when it is the capital,
has a harbour, or stands on the way the goods take; the towns most goods pass
through are hubs for the good they carry most. The **Wealth** layer colours
the land by it, the readout and the card give it, hubs are ringed, and the
gazetteer lists the market towns. The night side burns by it.

**Moons, tides and the calendar.** A planet has up to three moons. Each
raises a tide by its mass and nearness (a short month is a near moon), the
star adds its own, and a faster-spinning planet has less of either. The tide
is half a metre on the open sea, more on a shelf and most at the head of a
bay, up to 16 m. Where it is 3 m or more, low shores are **tidal flats**. The
**Tides** layer shows the range, the readout gives it at a point, and the
key writes the calendar out: the day in hours, the year in days, the months
the first moon counts and the days left over. Each culture names the months
in its own language, after the season they fall in ("ice moon"; with no moon,
a "gate"), and the chronicle lists the tidal range of every harbour.

**The clock, the moons and the tides.** With **Night** on, the clock counts
days as well as hours: play runs on past midnight into the next day, and the
− and + beside *Day* step a day at a time. Each moon goes through its phases
in the days it takes to go round, and its face is drawn on the clock. A new
moon stands with the star and a full one opposite it; on the globe the moons
hang in the sky, lit by the star, and on the flat map each is marked over
the place it stands above. The readout says which moons are up over a place.
A country's card lists the **tides** at up to three of its harbours for the
clock's day: a curve of the water from midnight to midnight, the hours of
high and low water by the harbour's own clock, the day's range beside the
harbour's springs (the moons and the star pull together at new and full moon
and across each other at the quarters, so the range runs from springs to
neaps), and how the water stands now. Every harbour keeps its own lag behind
the moon.

**Warm afternoons, cold nights.** The climate knows how far a day swings
from the cold before dawn to the warm afternoon: widely in dry air far from
the sea and in thin mountain air, little in wet air, on a coast and near the
poles, and hardly at all at sea. The **Daily swing** layer draws it, the
readout gives it at a point as an afternoon and a night about the mean (and,
with Night on, the temperature at the hour of the clock), and the climate
chart shades a band from each month's nights to its afternoons: a dry month
swings more than a wet one.

**The chronicle** is the last stage. It ties the history to the world of
today and writes what the other stages leave out:

- *Lineage.* For each country of today: when it was founded and how (there
  from the dawn of the history, risen, split off, or left when an empire
  fell), what it broke from, its greatest extent and when, who else has held
  its land, and the events that name it. The card shows it under **History**.
- *Towns with a past.* For each town: when it was founded, who has held it
  and when, whether it was ever a seat, and the disasters that struck it.
  The card's town names carry it as a tooltip, and the readout says it.
- *Disasters.* Eruptions, earthquakes, floods, storms, plagues and famines
  in each era, where the nature stage says the land is dangerous. The history
  draws them and lets them count: a bad one can leave a state too weak to
  hold a town, to keep a province from breaking away, or to stand at all,
  and the chronicle says which. A bad enough disaster leaves a ruin. They
  are listed with the era's events on the timeline.
- *Diplomacy.* How each pair of countries with dealings stands today, from
  their language, faith, trade, shared past and the deposits between them:
  allies, on good terms, neutral, tense or rivals, and the borders they
  dispute. The **Diplomacy** layer
  colours the world as seen from the country on the card, which lists its
  allies and rivals with the reasons.
- *Languages and dialects.* A language does not stop at a border. The
  **Languages and dialects** layer shows where each is spoken; a country
  that shares its language speaks its own dialect of it, with a few words
  of its own, and where another people's land lies inside a country there
  is a named **minority** with its share of the country's people.
- *Ruins.* The seats of fallen empires and long-lived states, and what the
  worst disasters left. Ringed and named with the Sights switch, and found
  by Find.
- *Holy places.* Each faith's holy city is the town at its hearth, and it
  holds the nearest peak, volcano, waterfall or lake of its own lands sacred.
  **Pilgrim routes** run to the holy city from the largest town of each
  country that keeps the faith, by road and sea. All drawn on the Religion
  layer.

| Setting | What it does |
| --- | --- |
| Moons | 0 to 3 (default 1). With none only the star raises a tide, and the year is counted in twelve parts |
| Month (days) | How long the first moon takes to go round, 5 to 120 of the planet's days (default 29.5) |
| Disasters | How often disasters strike, 0 to 1 (default 0.5). 0 writes none. It belongs to the history, which the disasters change |
| Ice lowers the sea | Off by default. Takes the water of the ice sheets out of the sea: a cold world has wider shores, and land % no longer holds exactly |
| Rain month by month | Off by default. Runs the winds and the rain for each of the twelve months, so a monsoon breaks when its winds turn. The year's totals stay; the climate takes several times as long |

## Taking the world elsewhere

The Save menu has eight exports besides the `.planet` file:

| Export | What you get |
| --- | --- |
| Picture of this view | A PNG of the planet as it is drawn now, names included, at twice its size on screen |
| Heightmap | A 16-bit greyscale PNG, equirectangular, at the texture size set under Display (4096 wide at least). Height against sea level, from −12,000 m (black) to +12,000 m (white): sea level is mid-grey and one step is 0.37 m |
| Map drawing | An SVG, equirectangular, 10 units to a degree, with a group each for sea, land, countries, lakes, rivers, coast, sea routes, roads, borders, towns, ports, sights, deposits and names. River and range names follow their line on a `textPath` |
| Map data | A GeoJSON `FeatureCollection` in degrees. Every feature has a `kind`: `land`, `lake`, `country`, `coast`, `lakeshore`, `border`, `river`, `road`, `sealane`, `capital`, `city`, `port`, `place` (a named piece of geography, with its `type`), `nameline` (the line a river's or range's name follows), `sight` (with its `type` and `note`) or `deposit` (with its `type`, ore, coal or salt, and its `note`) |
| Atlas print | A page to print or hang up: a parchment, ink or hex-grid map, or one coloured by diplomacy, languages or the daily swing, on a sheet from A4 to A0, as SVG or PNG. See [Atlas print](#atlas-print) |
| Gazetteer | One HTML page, or Markdown, describing every country. See [Gazetteer](#gazetteer) |
| Everything | A `.world` file: all of the above but the picture and the atlas pages, and with them every array, table and text of every stage. See [The .world file](#the-world-file) |

In the GeoJSON, land, lakes and countries are `MultiPolygon`s, ready to fill
in a GIS: outer rings anticlockwise and holes clockwise, as RFC 7946 asks.
They are cut at the antimeridian, and a polygon around a pole runs along the
map's edge to ±90°. A country carries its name, area, population and language
as properties. The coast, lakeshores and borders are also given as lines. No
line crosses the antimeridian; one that would is cut there.

### The .world file

**Everything** in the Save menu downloads one ZIP archive with all that was
generated for the world, for taking it apart in other software. With the
usual settings it is about 170 MB, most of it the climate's twelve months.

| In it | What it is |
| --- | --- |
| `manifest.json` | The index: seed, settings, the stages with their cache keys, every array (`fields`: name, file, dtype, length, grid level), the drift frames and the documents |
| `README.txt` | The layout of the file, for whoever unzips it |
| `<stage>/<field>.bin` | Every array of every stage, raw and little-endian: `climate/tempMonth.0.bin` … `.11.bin`, `countries/country.bin`, `history/province.bin`, `nature/tide.bin`: about a hundred in all. Both passes of the climate and of the trade are there, as `climate1` and `trade1` |
| `<stage>/data.json` | Everything else a stage made: the plate table, rivers, the country table, cities, roads, sea lanes, languages and their words, every era of the history with who held which province and what happened, the rulers and their deeds, lost towns, faiths step by step, the chronicle's lineages, disasters, ruins, diplomacy and dialects, the trade's flows and market towns |
| `grid/<level>/` | Where the cells lie: `lonlat.bin` (degrees), `neighbors.bin` (six to a cell, −1 for the sixth of a pentagon) and `area.bin` (steradians), for the tectonic and the surface grid |
| `frames/NNNN.bin` | Every drift frame, as in a `.planet` with frames |
| `texts/` | The gazetteer as HTML and as Markdown, and `history.md`: what happened era by era, every state that ever was with its rulers, and the towns that are gone |
| `maps/` | The heightmap (4096 wide), the map drawing and the map data |
| `flags/` | The flag of every country, and of every state of the past, as SVG |
| `recipe.planet.json`, `preview.png` | The recipe on its own, and a small picture |

The JSON spells things as the API does, and adds what the API leaves out:
the cell a town, a sight or a deposit stands on (`cell`, an index into the
arrays of that stage's grid), a plate's axis and rate, the people of each
province in each era. Only what a solver keeps for its own use is left out
(the ocean currents' basis functions, rebuilt from the coastline whenever
they are wanted).

A world generated only part of the way gives a `.world` of that part:
through biomes, say, with no countries and no texts. It needs the terrain
(through erosion) at least.

A `.world` file opens again like a `.planet`, of which it is a superset: the
terrain and the drift frames are read from it and the rest is worked out
again from the settings. The app sends the server only that part of the
file, about 13 MB of the 170, so the upload limit is no obstacle.

### Atlas print

**Atlas print…** in the Save menu lays the map out on a sheet of paper, with a
frame, a title, a scale bar and a key, in one of six looks. Three are drawn
by terrain:

| Look | What it is |
| --- | --- |
| Parchment | Drawn by hand on old paper: ripples off the coast, washes of colour for forest, grassland, desert and ice, little mountains, hills, trees, reeds and dunes, a band of colour inside each border, a graduated frame with the degrees, a compass rose |
| Ink | The same drawing in black on white, with hatched mountain flanks. Cheap to print and good to colour in |
| Hex grid | Flat-topped hexes numbered column and row from the top left (`0101`, `0102`…), as hex wargames number them, each coloured and marked by its terrain: deep and shallow sea, lake, ice, mountains, hills, forest, pine forest, jungle, marsh, desert, grassland, tundra. Rivers and roads run over the hexes, towns stand in theirs, and borders follow the hex sides |

And three are thematic: the same coast, rivers, roads, borders, towns and
names on plain paper, with the land in flat colours and a key to them.

| Look | What colours the land |
| --- | --- |
| Diplomacy | The bloc of allies each country stands in, grey for a country in none, and yellow for the land two countries quarrel over: the Diplomacy layer with no country picked. The key names each bloc and its largest members |
| Languages | The language spoken there, each dialect a lighter or darker shade of its language's colour, as on the Languages layer. The key lists the languages, the most spoken first, with their speakers and how many dialects they have |
| Daily swing | How much warmer the afternoon is than the hour before dawn, on the year's average, in seven steps from under 4 °C to over 20 °C |

Diplomacy and Languages are drawn from the chronicle, so a world generated
short of it has the chronicle worked out first; Daily swing needs only the
climate.

The area is the whole world or what is on screen: on the globe that is the
side facing you, on the flat map the part in view (also across the
antimeridian). The paper is A4 to A0, Letter, Tabloid or a 24 × 36 inch
poster, landscape or portrait (by default whichever draws the map larger).
Names are set by importance, oceans and countries first, then capitals,
seas, ranges, deserts, towns, lakes, islands and rivers; one that would
cover another is left out, so a larger sheet carries more of them. Type and
marks grow with the paper, more slowly than it does.

A hex map has 8 to 200 hexes across. Its title line gives the size of a hex
from side to side, north to south, which is the same everywhere on the map;
east to west the hexes stand for more land toward the poles, as on any flat
map of a sphere. A hex shows sea when four of its seven sample points are
sea, mountains on two, hills on three, and otherwise the commonest land.

With the hex grid picked, the dialog's **Hex key** buttons save a table to
go with the page, as CSV for a spreadsheet or JSON for a tool: a row for
every numbered hex, with the longitude and latitude of its middle, its
terrain and country, the order of the largest river the page draws through
it, whether a road crosses it, its town, its sights, its ruin (the one that
held the most people in its day, and how many more the hex holds; for a
world with a chronicle) and its minority (the people of the hex where they
are not the people of its country). The key is laid out
like the page, so it takes the page's paper, area and number of hexes, and a
number on the page is the same hex in the table.

The page comes as an SVG whose size is the paper's in mm, so any program
prints it to scale, or as a PNG at 150 or 300 dpi, which the browser draws
(an A1 page at 300 dpi is 9,933 × 7,016 pixels and takes a few seconds). The
parchment look uses SVG filters for the grain and the hand-drawn wobble;
software that ignores filters prints it with clean lines and plain paper.
Mountains are land at least 1,700 m above the sea, or 800 m where it drops
20 m a km to a neighbour; hills are 950 m, or 300 m and 8 m a km.

With *Flags over the country names* ticked (the default) each country's flag
stands above its name, where there is room.

### Gazetteer

**Gazetteer** in the Save menu writes the world up as a book: a summary of
the world, then a section for each country, the most populous first, with its
flag, capital and people, land, language, neighbours, highest point and
longest river, the climate of its capital (Köppen zone, a chart of the twelve
months), what it exports and imports and with whom it trades most, its faith,
the natural hazards over a twentieth or more of its land, its share of
the world's resources and its history in a line. With a chronicle each
country also has a **tide line for every harbour** (how far the water moves
from low to high at springs and at neaps, the capital's harbour first) and,
folded away until it is opened or printed, its **reign list**: everyone who
ruled it, with their house, their years and what happened in their reign.
The calendar chapter says how often high water comes. At the end are the faiths
with when they began, the culture families and a glossary of each language,
the market towns, the calendar with each culture's months, the disasters, the
holy places and pilgrim routes, the ruins, the towns with a past, and your
own notes. The
HTML page is self-contained (flags and charts are drawn inline) and prints on
plain paper; **Gazetteer as text** is the same in Markdown, without the
flags.

## Shared links

The recipe is the query string of the address (`/?seed=vesper&landPct=40`),
so the server can read it. Links from before, with the recipe after a `#`,
still open. For any address the page comes with Open Graph and Twitter tags:
a title, a line about the planet, and a picture from `/api/preview.png`, which
is what Discord, Slack and other chat apps show under a pasted link.

**A link carries the view too.** Beside the seed and the settings, the
address says what the page shows, in a `view` setting that no stage reads (so
it never draws anything again): the layer, the clock's day and hour when the
night side is on, the month on the scrubber, the era the history stands on,
the card that is open (a country's, or a state's of the past) and the pinned
spot. So you can send someone "this harbour at spring tide": turn on the
night side, set the clock to the day and the hour, open the country's card
for its tides, click the harbour and press **Copy link**; the status line
says what the link will open on. The address follows what you do after a
moment, and Copy link brings it up to date at once. The layer, the clock and
the month are in place as soon as the page opens; the card, the era and the
pin wait for their world to be there, as an open region does.

`view` is a few short words joined by `_`, for example
`view=Ltides_D12_T750_C3_P12.5x-33.25`:

| Word | Says |
| --- | --- |
| `L` | the layer, by its id (`Ltides`, `Ldiplomacy`); left out for Terrain |
| `D`, `T` | the clock: the day, the first being 1, and the time of day at longitude 0 in thousandths (`T750` is three quarters through the day). With them the night side is on |
| `M` | the month, 1 to 12 |
| `E` | the era of the history, the oldest being 0 |
| `C` | the id of the country whose card is open |
| `S` | with `E`: the state of that era whose card is open, by the number of its polity |
| `P` | the pinned spot, longitude `x` latitude in degrees; a named place there gets its name back |

A word that is not understood is left out, a view longer than 120 letters is
none, and the server keeps only letters, digits, `.`, `-` and `_`. What the
link does not carry: where the camera stands (it flies to the card or the
pin), the globe or the flat map, the overlays that are switched on, and the
tools that are out.

The picture is an orthographic view centred on the middle of the land. The
server generates the world for it when it is not cached: one picture at a
time, at most eight waiting (more get a 503), and none that takes over a
minute. A finished picture is kept with the world's cache entry and served
with a one-day cache header.

Chat apps fetch the picture from their own servers, so the site must be
reachable from the internet, and the tags must carry its public address.
Behind a proxy that sets `X-Forwarded-Proto` and passes `Host` this works by
itself; otherwise start the server with `-public-url`.

## Seeing more of a world

**Climate charts.** With a final climate, the readout under the pointer or the
pin draws the twelve months there: rain as bars, temperature as a line, with
the Köppen zone. A country's card shows the chart of its capital.

**Flags.** Every country has a flag, drawn from the world's seed and the
country's key (so renaming it keeps the flag): its colours, a layout and
perhaps a charge (a star, a sun, a tree, a mountain, waves…) chosen by what
its land is like. Countries of one culture share a family of layouts. The
states of the past fly flags too, and a state that lasts to today flies its
country's. Flags are on the card, in the Countries and History keys and,
optionally, on atlas pages.

**Colours and patterns.** Under Display, *Colours* switches to a palette safe
for every kind of colour vision (Okabe–Ito for categories, blue to orange
ramps for temperature and rain), and *Patterns* lays small glyphs over the
category layers (pines on taiga, palms on rainforest, tufts on grassland, dots
on desert, snowflakes on ice, waves on wetland, hatching and the like), so a
class can be told by its shape as well as its colour. The key shows them.

**Orbit.** *Eccentricity* (0 to 0.4, default 0) and *Perihelion* (the
season of the closest approach, advanced) are Climate settings. The year is
timed by Kepler's law: the planet moves faster near the star, so the seasons
differ in length, and the light at perihelion is stronger. At 0 nothing
changes.

**Hazards and ecosystems** (the nature stage). The *Natural hazards* layer
shows volcanoes (along active arcs beside trenches, over hotspots and in
rifts), earthquakes (along converging and sliding plate edges), tropical
cyclones (spreading from warm seas between 5° and 30°, fading inland) and
floods (beside big rivers on low ground and on low coasts, more where the rain
is seasonal). A place is drawn by its greatest risk from 0.4 up; the readout
gives each risk. *Reefs, kelp and permafrost* shows coral reefs (shallow seas
whose coldest month is 19 °C or more, away from muddy river mouths), kelp
forests (shallow cool seas), mangroves (warm wet shores) and permafrost (mean
year −2 °C or colder, without ice).

**Trade** (the trade stage). Each country makes grain (from its habitable land
and soil), timber (its forests), fish (its shallow coastal seas), ore, coal
and salt (its deposits), and needs some of each for its people. Surpluses go
to needs by a gravity model over the roads between capitals and the sea lanes,
sea legs costing about a third of land ones. The *Trade* switch draws the
busiest legs, coloured by the good they carry most of and wider for more; the
card lists a country's exports, imports and main partners.

**Trade and diplomacy feed each other.** The last stage works the trade out
again as the diplomacy of today lets it run:

- *Rivals trade less.* How readily two countries deal with each other
  follows how they stand: rivals keep a fifth of what they would trade,
  tense neighbours three fifths, friends 1.15 times and allies 1.3 times
  what strangers would. The gravity model then shares every surplus out
  again, so what a country does not sell its rival it sells someone else,
  and the world trades about as much as before, differently.
- *Goods go round.* A seller's goods do not cross the land of its rivals:
  they take the cheapest way that keeps out of it, or none where there is
  none. What it still sells a rival goes straight there.
- *A disputed border closes its road.* Where one country claims land another
  holds, or both want the same deposit, nothing is carried along the road
  between their capitals. A sea lane between the two stays open.

Wealth follows: a country its rivals shut out sells less, one that the
detours now pass through earns the carrier's margin, and the market towns on
a closed road lose their traffic. With the *Trade* switch on the closed roads
are drawn broken, in red; a country's card has a **Trade barred** row with
the rivals it trades little with and the roads closed to it, and over what;
the Wealth key says how many pairs of rivals and closed roads the world has
and what share of the goods goes a longer way round; and the gazetteer says
the same for the world and for each country. On the small test world five
pairs of rivals and eleven closed roads send 6% of the goods round, and the
rivals' trade with each other falls to under a quarter.

**Faiths** (the faiths stage, after the history). *First faiths* (1 to 8,
default 3) are founded in the most populous seats of the first era, of
different peoples where it can. Each era they spread from province to
province, pulled by the faith of the state that holds a province and of its
neighbours; with turmoil, states convert and faiths split in schisms
("Reformed …", "Northern …", "… of Kel"). The *Religion* layer follows the
history timeline; faith events join the era's events; the card gives a
country's faith and its share.

**Sculpt.** The brush button beside the measure tool opens the Sculpt panel.
Drag on the planet to draw (hold Shift to turn it instead):

- *Land* and *Sea* paint a sketch of where the continents go, on a 2° grid.
  With a sketch, land is what was painted: the terrain is raised or lowered
  to match it, the drawn coast eased over a few degrees and then roughened by
  the usual detail, and the sea level fitted to the sketch's own land share
  instead of land %. *Start from this world* copies the land on screen into
  the sketch, to edit rather than draw from nothing; islands smaller than a
  few cells blur away.
- *Raise*, *Lower* and *Peaks* are strokes that lift or sink the ground along
  their path by the height set (Peaks a broken crest of mountains), before
  erosion wears them into real valleys and ridges.

Both go into the recipe (the sketch as runs of a 180 × 90 grid, the strokes
as JSON), so a sculpted world is still one link. Press Generate to grow the
world from them; *Undo stroke* and the clear buttons take them back. The
seed explorer sets the sketch aside, and picking a seed there drops it.

**Seed explorer.** The grid button beside the dice looks at eight random
seeds at a time with your other settings: the plates and drift at their own
detail, so the continents are the ones Generate makes, and the surface at the
coarsest level (about 55 km). Each comes as a small map with its land share,
continents (a landmass of 1% of the globe or more), islands, inland seas and
the share of its land 1,500 m or more above the sea before erosion. Filters
narrow them (one continent, 2–3, 4 or more; few or many islands; with or
without inland seas; gentle or rugged), and looking goes on until eight match
or 48 were tried. *Generate this one* takes the seed; its drift is already
cached.

**Clouds.** The *Clouds* switch draws clouds over the globe and the map. The
cover follows the rain of the month picked (or of the year): mostly cloud
where much rain falls, a few wisps over deserts. The clouds are fractal noise
carried along by the wind of the half-year, so they drift as you watch (held
still with reduced motion), cast shadows offset away from the star, and hide
the town lights on the night side. With Night on, the edge of the day glows
warm, on the ground and in the air at the limb.

## Tests

```sh
cd backend  && go test ./...     # add -short to skip the level-6 timing run
cd frontend && npm test
```

The golden test hashes every stage's output for three seeds and fails on any
change. After an intended change, bump that stage's `Version()` and re-record
(for the countries stage, mind that the version also seeds its names: a bump
renames every country of every seed):

```sh
cd backend && go test ./internal/stages -run Golden -update
```

Golden hashes are recorded on amd64. Go may fuse multiply-adds on arm64, so
results can differ across architectures; a full `.planet` file stores the
computed terrain and is unaffected, and a recipe import warns.

## Not built yet

From the plan's "extras" milestone: rifts that open mid-simulation. Ice
sheets lower the sea only with *Ice lowers the sea* on, since land % is a
setting. Ice sheets are placed from the
climate of bare ground and do not feed back into it: an ice sheet's own
height and brightness are stood in for by a fixed margin, not computed.

Smaller gaps: the clock of the night side turns the star, the moons and the
tides, not the weather: the daily swing is a figure of the climate, not a
simulated day, and the moons cast no eclipses; a tide follows the moons with
a lag each harbour keeps, not the shape of its sea; the swing of a region is
the planet's, not worked out anew on its fine raster; the
planet's sights are read
off its grid of about 30 km, so nothing smaller is found on the planet itself
(the regional zoom finds finer peaks, falls, gorges, lakes and islands, but
only in the square it works out, and what it finds is not fed back into the
world: its rivers, lakes and sights do not change the planet's; its villages
and tracks are the planet's and agree between overlapping regions of one
size, but regions of different sizes draw from different levels of the
lattice, and fields and bridges follow each region's own rivers); a town's
street plan is drawn from the region it is opened in, so the same town may
be laid out differently in a square of another size; plates keep their
speed in cm a year whatever the planet's size, so very small planets are not
offered; a month's rain is fitted from three states of the moisture model
unless *Rain month by month* is on; a journey's days by month are reckoned
from the climate along the way, not from a model of the weather, a ship waits
for high water but not for wind or daylight, and a way round a country keeps
out of its land, not out of its waters; a region's ruins are the chronicle's,
placed at the cell the lost town stood on, and no ruin is found that the
chronicle does not tell of; resources
are traded and fought over, and a mine can run out in the history, but
nothing is used up on the map of today, and trade does not change the
countries; diplomacy is read from the trade of open borders and the trade of
today from that diplomacy, once each, not round and round until they settle,
so a pair may be called close "because they trade much" and trade less today;
goods keep off the land of the seller's rivals but not the buyer's, and off
their land, not their waters; the history's trading towns and trade wars are
those of open borders; clouds are drawn, not simulated, and do not change the climate;
the diplomacy of an era is read from the wars, breakaways and unions the
history tells and from who spoke whose language, not from the trade and the
faiths of the time as today's is, and the languages of an era are drawn on the
land their speakers hold today;
and the history is written backwards from today's map, so its towns, wars,
colonies and disasters are fitted to borders that were already decided, and
land no country holds today was never held by a state of the past.

## License

The software is released under the [MIT License](LICENSE).

### Generated maps

Planets generated by this software, including `.planet` files, recipes,
images and generated place names, are dedicated to the public domain under
[CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/). You may use them
for anything, commercial or not, without credit.

Generation is deterministic: anyone using the same seed and settings gets the
same planet. No one, including the author of this software, can claim
exclusive rights to a generated map. Your own additions (manual edits,
writing, artwork) remain yours.
