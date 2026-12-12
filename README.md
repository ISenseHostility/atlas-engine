# Atlas Engine

**Grow a whole planet from a seed.** A supercontinent rifts apart under plate
tectonics. Climate, erosion, rivers and biomes follow. Then come countries with
their cultures, languages, towns, roads and flags, and a history of how they
came to be. Atlas Engine works all of it out and gives you the world as a
globe to explore, maps to print, and data to build on.

[![License: MIT](https://img.shields.io/badge/code-MIT-blue.svg)](LICENSE)
[![Maps: CC0](https://img.shields.io/badge/generated%20worlds-CC0-lightgrey.svg)](#license)

**[Try it in the browser](https://planet.jarno.cc)** · [Command line](#from-the-command-line) · [Run it yourself](#run-it-yourself) · [Documentation](#documentation)

![The web app: the world of the seed "terra" on the globe, with its countries, towns, rivers and roads](docs/images/app.png)

## What it makes

- **Terrain from tectonics.** Plates carry the continents for 200 million
  years: rifts open, sea floor sinks at trenches, ranges rise where plates
  meet, hotspots leave island chains. Erosion then cuts valleys and lays
  plains. Or say what you want: how many continents, how broken up, with
  how many archipelagos and inland seas, at which moment of the
  supercontinent cycle.
- **A climate that follows the land.** Winds, ocean currents, rain shadows,
  monsoons and ice, month by month, from the planet's tilt, day and star.
  Rivers and lakes follow the rain, and biomes follow both.
- **Peoples and countries.** Where people can live, what lies in the ground,
  countries with borders on rivers and ranges, cultures with their own
  languages and place names, capitals, towns, roads, ports and sea routes.
- **A past that makes the map.** Centuries of states that rose, fought, split
  and joined, their rulers and houses, faiths, lost towns, and a chronicle
  that tells it. The borders of today are what that history left: an empire
  may still stand, and a country that looked sure to last may be a ruin.
- **Peoples who differ.** Elves, dwarves, orcs and ten more races beside the
  humans, each where the land suits it. Dwarves hold their mountains through
  centuries of war, elves leave their woods standing, every race builds its
  towns its own way, and a country may hold several. Or give the world
  peoples of its own: races put together for the country each arose in,
  with a body, senses, a way of breeding and a span of life no other world
  has.
- **Beasts, herds and monsters.** A bestiary for every realm, named in the
  local languages: what people hunted out around their cities, the herds and
  crops each people carried with it, and the lairs of the monsters, each
  with its tale. Every kind has a biology, a line of descent and a place in
  its realm's food web, and a world can be given strange life of its own:
  beasts put together part by part that no list foresaw.
- **Writing and stars.** A script for every language family, to letter flags
  and maps in, and a night sky whose figures each people names in its own
  words, charted over any town at any hour.
- **The rest of a world.** Trade and diplomacy, moons with tides and a
  calendar, flags, natural sights, and journeys between towns with the days
  they take in each month.
- **Close up.** Any square of the world worked out again at a fraction of a
  kilometre a pixel, with villages, fields, tracks, bridges and a street plan
  for every town, flat or as a block of relief in 3D. Every town has its
  inns, shops and temples by name, and a few people worth knowing.

New to it? **Tour**, the compass in the top bar, flies through the story of the world on
screen in two minutes: its drift, its climate, its countries and their
history.

Same seed and same settings give the same world, every time. There are no
accounts and no database: a world is a link, or a `.planet` file you keep.
A link carries the view too, down to the camera, and the browser keeps a
list of the worlds you made last. Readouts are metric, or miles, feet and °F.

<table>
  <tr>
    <td width="50%"><img src="docs/images/atlas-parchment.jpg" alt="A parchment atlas page of part of the world"></td>
    <td width="50%"><img src="docs/images/atlas-hex.png" alt="The same lands as a numbered hex map"></td>
  </tr>
  <tr>
    <td align="center">An atlas page for print, in the parchment style</td>
    <td align="center">The same lands as a numbered hex map, for the table</td>
  </tr>
</table>

Everything can be taken elsewhere: a 16-bit heightmap, the map as SVG or
GeoJSON, atlas pages from A4 to A0 of today or of any era of the past, a hex
map with a key to every hex and tables of encounters and rumours for each, a
tabletop pack of a region and its towns as scenes for a virtual tabletop, web
map tiles for Leaflet or MapLibre, a video of the drift or the history
replaying, a gazetteer of every country as HTML or Markdown or as a site of
linked pages, and the `.world` file with every array and table that was
generated. See [Exports](docs/exports.md).

## From the command line

`atlas-engine` is the same engine without the browser. It needs Node 22.4 or
later and nothing else:

```sh
npx atlas-engine-cli --seed terra
```

```
terra: 29.0% land, 30 countries, 156 cities, 499 million people; 19 stages through trade in 11 s
  terra/terra.planet  5.6 MB
  terra/preview.png  274 kB
  terra/map.png  1.7 MB
```

Every setting of the web app is a flag, and everything the web app saves can
be written from a script:

```sh
npm install -g atlas-engine-cli
atlas-engine --seed vesper --land-pct 40 --country-count 60 --atlas parchment,hex --gazetteer html
atlas-engine --preset water --seed thalassa --heightmap --map svg,geojson --data
atlas-engine settings          # every setting, with its range and default
atlas-engine serve             # the web app, on this machine
```

The package is [`atlas-engine-cli`](https://www.npmjs.com/package/atlas-engine-cli)
on npm, for Linux, macOS and Windows on x64 and arm64.
[cli/README.md](cli/README.md) has every option.

## Run it yourself

**With Docker**, one container serves the web app and its API:

```sh
docker build -t atlas-engine .
docker run --rm -p 8080:8080 atlas-engine
# open http://localhost:8080
```

**From source**, with Go 1.27 or later and Node 22 or later:

```sh
cd frontend && npm ci && npm run build
cd ../backend && go run -tags embed ./cmd/server
# open http://localhost:8080
```

A world at the default detail takes about ten seconds on a desktop and the
server keeps up to 2 GB of worlds in memory. [Development](docs/development.md)
has the server's flags and the hot-reload setup.

## How it works

A world is grown by a pipeline of 19 stages, each reading the ones before it:

```
supercontinent → plates → drift → surface → sea level → climate → erosion → climate → rivers → biomes
  → habitability → resources → countries → nature → trade → history → faiths → chronicle → trade
```

A Go server does all the computation and keeps each stage's result under a
hash of the settings it depends on, so changing a setting reruns only the
stages from there down: tilt the axis and the continents stay where they are.
The web app only draws what the server sends, on a 3D globe and a flat map,
with WebGL. The command-line tool calls the same server over the same API.

## Documentation

| | |
| --- | --- |
| [The web app](docs/web-app.md) | Generating a world, the layers and tools, the regional zoom, notes and hand edits, shared links |
| [Exports](docs/exports.md) | The `.planet` and `.world` files, heightmap, SVG and GeoJSON, atlas pages, the gazetteer |
| [How a world is made](docs/world.md) | Each stage of the pipeline: what it works out, what its settings do, and what is not built yet |
| [The command line](cli/README.md) | The `atlas-engine` command: every option and every setting |
| [The HTTP API](docs/api.md) | Every endpoint, for building on the engine |
| [Development](docs/development.md) | Building from source, the server's flags, the layout of the code, the tests, and what is planned next |

## Contributing

Issues and pull requests are welcome. Before you send a change, run the tests:

```sh
cd backend  && go test ./...
cd frontend && npm test
cd cli      && npm run build && npm test
```

A change to what a stage computes changes every world of every seed, so the
tests compare each stage's output with recorded hashes.
[Development](docs/development.md#tests) says how to record them again after
a change that is meant.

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
