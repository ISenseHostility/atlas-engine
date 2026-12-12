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
    folk            the races of a world's peoples: which culture is of which, read off the land it lives on, how each bears itself in the history, and the mix of races in a country; no stage either
    lore            what the past meant: the causes of every event and the sagas they make, the people it is remembered by, how each country is ruled and what it has signed, what each faith holds, how each people lives, what each country lives by, what each town is, the races of the peoples where they live, the beasts as living things and the monsters as their neighbours know them, and the arts each people knows and how they travelled; no stage either
    script          the writing of each language family: a sign for every letter in one of five styles, and a name written in it as SVG; no stage either
    sky             the night sky: the stars, the figures each language family sees in them and each culture names, and the chart of the sky over a place at an hour; no stage either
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
  testdata/golden   per-stage output hashes for three fixed seeds, and for one of them with its map drawn before its history (terra-classic)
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
  townplan.ts       a town's street plan as an SVG, and what is in the town: its named houses by kind, and the page of them
  lairs.ts          the lairs of the monsters: their marks and names on the map, in the search and the readout, and what people keep and have hunted out at a place
  script.ts         a name in the script of its language, as an SVG
  sky.ts            the sky chart's choices: the towns it can be asked for, the day and the hour in words, what a people tells of its sky
  tour.ts           the guided tour: the stops of a world's story, and which events of its history are worth one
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

The countries stage is `stages.Countries` (`stages/today.go`), which wraps
the stage in `stages/countries`: with *History makes the map* on it draws,
plays the history and draws again, and the history stage hands on what it
played. The tests in `stages/today_test.go` hold that the two agree, and the
`terra-classic` golden holds the older path, with the switch off, to what it
always gave.

Golden hashes are recorded on amd64. Go may fuse multiply-adds on arm64, so
results can differ across architectures; a full `.planet` file stores the
computed terrain and is unaffected, and a recipe import warns.

## Future work

Three things that are worth doing and are not done. None changes what a
world is; all three make the project easier to work on or to use.

### Split the largest files

Five files have grown past the point where one can be held in the head:

| File | Lines | A way to cut it |
| --- | --- | --- |
| `frontend/src/style.css` | 4,320 | One sheet to a part of the page (top bar, pipeline, toolbar, card, region view, dialogs, tour), imported from a short `style.css` that keeps the variables and the resets. Vite joins them again at build |
| `frontend/src/api/client.ts` | 1,534 | The types into files by subject (`types/countries.ts`, `types/history.ts`, `types/wildlife.ts`, `types/region.ts`), leaving the calls in `client.ts` |
| `backend/internal/export/atlas.go` | 1,508 | It is already half split (`atlas_hex.go`, `atlas_terrain.go`, `atlas_theme.go`, `atlas_glyphs.go`, `atlas_era.go`). What remains is the page layout, the labels and the key: a file each |
| `frontend/src/ui/regionview.ts` | 1,499 | One class does the flat view, the 3D view, the side lists, the exports and the tabletop pack. The exports and the pack come out first, as functions that take what the view shows |
| `backend/internal/api/api.go` | 1,234 | The routes stay; the handlers move beside their subject, as `wildlife.go`, `regions.go`, `sky.go` and `flags.go` already have |

Each is a move with no change in behaviour, so the tests that exist are the
check. Do them one at a time, each in a change of its own, and do not mix a
split with an edit.

### Make the docs readable

The docs are complete and hard to read:

- `web-app.md` is long paragraphs in which a feature is one sentence among
  twenty. It wants a heading to a tool, a short paragraph, and a list of
  what the tool's buttons do.
- There are three pictures in all. Most sections describe something on
  screen and would be shorter with a screenshot: the card, the region view,
  a street plan, the sky chart, each atlas look.
- *Not built yet* in `world.md` is a single sentence of some sixty lines.
  It wants to be a list, a gap to a line, grouped by the stage it belongs
  to, so that a gap can be found and struck off when it is closed.
- The API table in `api.md` has rows a thousand characters wide. The long
  ones want a section of their own under the table, with the fields in a
  list and an example reply.

Nothing needs to be written anew: it is the same text, cut up and given
headings. A pass per file, starting with `web-app.md`, which is read most.

### A smaller .world file

A `.world` file of the default world is about 170 MB. Nearly all of it is
arrays stored raw, one number to a cell of the surface grid (655,362 cells
at the default level), and most of those are the climate's twelve months,
which the file holds for both passes of the climate. Three things would
bring it down, in the order they are worth trying:

1. **Make the first passes optional.** `climate1` and `trade1` are the
   passes the pipeline needs on the way and the map never shows. Leaving
   them out unless asked for (`&passes=1`, and a tick in the Save menu)
   takes out close to half the climate, with no change to the format.
2. **Pack the numbers as tightly as they need.** A country id fits in a
   byte or two, a height in 16 bits at a metre's step, a temperature in 16
   bits at a hundredth of a degree. The layers the web app is served are
   already packed this way (`render`). The manifest lists every array with
   its `dtype`; it would also give the scale and the offset, so that a
   reader gets the same values to the stated step.
3. **Order the cells so that neighbours compress.** Deflate does poorly on
   icosphere order. Writing each array as the difference from the cell
   before, along an order of the grid that keeps neighbours together, makes
   the same bytes compress several times better. This is the largest gain
   and the one that asks most of whoever reads the file.

The file is read by other software, not by the app (which takes only the
`.planet` inside it), so nothing in the app breaks; but 2 and 3 change what
a reader finds, so the format version has to rise, `README.txt` in the file
has to say how to unpack an array, and the choice between a small file and
a plain one may be worth leaving to whoever saves it.
`TestWorldFileHoldsEverything` in `planetfile/worldfile_test.go` reads
every array of a saved world back and is the place to hold a packed file to
the values it was packed from.
