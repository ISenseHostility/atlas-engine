# Development

How to build, run and test Atlas Engine from a checkout, and where things are.

## Build and run

You need Go 1.27 or later and Node 22 or later.

**Production-style**, one program that serves the API and the web app:

```sh
cd frontend && npm ci && npm run build        # writes backend/internal/web/dist
cd ../backend && go run -tags embed ./cmd/server
# open http://localhost:8080
```

**For development**, with hot reload (Vite proxies `/api` to the Go server):

```sh
cd backend  && go run ./cmd/server            # API on :8080
cd frontend && npm run dev                    # UI on http://localhost:5173
```

**Docker** builds the same single program into an image:

```sh
docker build -t atlas-engine .
docker run --rm -p 8080:8080 atlas-engine
```

### Server flags

| Flag | Default | |
| --- | --- | --- |
| `-addr` | `:8080` | The address to listen on. `127.0.0.1:0` listens on any free port; the log line `listening on …` says which |
| `-cache-mb` | `2048` | Memory the server may keep worlds in |
| `-jobs` | `2` | Worlds that may be generated at once |
| `-static <dir>` | | Serve the web app from a folder instead of the one built in |
| `-biomes <file.json>` | | A biome table to use instead of the built-in one |
| `-habitability <file.json>` | | Habitability curves to use instead of the built-in ones |
| `-max-upload-mb` | `100` | The largest file **Open…** accepts |
| `-allow-origin <host:port,…>` | | Other origins that may call the API |
| `-public-url https://planet.example` | | The address the site is reached at, for the pictures of shared links; see [Shared links](web-app.md#shared-links) |
| `-exit-with-stdin` | off | Stop when standard input closes, for a program that starts the server and must not leave it running. The command-line tool starts it with this and `-addr 127.0.0.1:0` |

### The command-line tool

[`cli/`](../cli) is the `atlas-engine` command as it is published on npm. It
is plain JavaScript without dependencies; it starts this server, built with
the web app inside, and calls the [API](api.md).

```sh
cd cli
npm run build        # builds the server for this machine into cli/npm/<platform>/
npm test             # the tests; the end-to-end ones run the tool against that server
node bin/atlas-engine.js --seed terra
```

[cli/README.md](../cli/README.md) has the rest, and how a release is built and
published.

### The pipeline in one process

`go run ./cmd/planetgen -seed terra -out out` (in `backend/`) runs the pipeline
without a server and writes a coloured PNG of every layer, plus `preview.png`:
a tool for working on the stages. Add `-region "lon,lat,km"` (or the name of a
sight or town, with an optional `,km`) and `-region-size 768` for the regional
zoom of that square as `region_*.png`. Add `-atlas parchment,ink,hex` for
[atlas pages](exports.md#atlas-print) as `atlas_*.svg`, with `-paper a2`,
`-orient portrait`, `-bbox west,south,east,north` and `-hexes 60`.

The design the project was built from is in the
[implementation plan](../Planet%20Map%20Generator%20—%20Implementation%20Plan.md).

## Layout

```
backend/
  cmd/server        the HTTP server
  cmd/planetgen     the pipeline in one process, for development → PNGs
  internal/
    geo grid noise rng par pq   sphere maths, icosphere grids, OpenSimplex2, seeds, parallel-for, heap
    vector          cells → lines: outlines, borders, chained paths, antimeridian cuts
    koppen          Köppen climate classes from the stored climate
    pipeline        Stage interface, keys, LRU cache, single-flight job runner, the presets, recipes in a query string
    stages/         supercontinent plates drift surface sealevel climate erosion hydrology biomes habitability resources countries nature trade (twice: before the history, and last) history faiths chronicle
    travel          a journey between two towns: the heights along it, the days it takes in each month, and the log of it day by day through the weather and the tides
    wildlife        the beasts and plants of a finished world: realms, habitats and the kinds of each, named in the local language, and the monsters where the recipe has them; no stage either
    folk            the races of a world's peoples: which culture is of which, read off the land it lives on; no stage either
    weather         the weather of any day at any place, from the seed and the final climate; no stage and nothing stored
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
cli/                the atlas-engine command, as it is published on npm (atlas-engine-cli)
  bin src           the program: plain JavaScript, no dependencies. It reads the settings from the engine, runs a job, and saves what was asked for
  scripts           build.mjs builds the server for each platform into npm/<platform>/, a package each; publish.mjs publishes them and the tool
  test              the parts on their own, and the whole tool against the engine that was built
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
  relief3d.ts       the region as a relief model: its mesh, its relief, where a ray meets the ground and what a hill hides
  notes.ts          the notes pinned on the planet: read, write, add, change, find
  daytime.ts        the time of day: where the star stands at an hour, the local time, how brightly a country's lamps burn
  calendar.ts       the planet's calendar: its day, year, moons and months, and the tides in words
  moons.ts          the moons on the clock: each one's phase and place in the sky, and the tide at a harbour by the hour
  eclipses.ts       eclipses of the star and of the moons: when they fall, where a moon's shadow lies and what a place sees of it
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
  viewlink.ts       what a link says of the view: the layer, the clock, the month, the era, the open card, the pin, globe or flat map, the overlays and the camera
  tabletop.ts       the tabletop pack: grids for a region and a town, Universal VTT and Foundry scenes, the ZIP they go in
  record.ts         a video of the timeline: the format, the size, how long each stop is held, the caption
  recent.ts         the list of recent worlds kept in the browser: what is remembered, in what order, and how long ago
  units.ts          metric or miles, feet and °F: every height, distance, area, temperature and rain the page writes
  zones.ts          share of the land each climate zone covers
  capture.ts        the planet view with its names as a PNG
  atlas.ts          atlas print: paper sizes, the part of the world on screen, the page as a PNG at a dpi
  ui                top-bar wiring, pipeline list, settings panel, toolbar, timeline, legend, cursor readout, finder, country card, measure panel, edit panel, region panel and region view (flat, and region3d: the relief model in WebGL), atlas print dialog
```

## Tests

```sh
cd backend  && go test ./...     # add -short to skip the level-6 timing run
cd frontend && npm test
cd cli      && npm run build && npm test   # builds the engine, then runs the tool against it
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
