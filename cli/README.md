# Atlas Engine

Grows a whole planet from a seed, from the command line. A supercontinent rifts
apart under plate tectonics; climate, erosion, rivers and biomes follow, then
countries with their cultures, languages, towns, roads and flags, and a history
of how they came to be. Atlas Engine writes the result out as pictures, maps for
print, data and a book of the world.

```sh
npx atlas-engine-cli --seed terra
```

```
terra: 29.0% land, 30 countries, 156 cities, 499 million people; 19 stages through trade in 11 s
  terra/terra.planet  5.6 MB
  terra/preview.png  274 kB
  terra/map.png  1.7 MB
```

It is the engine of the [Atlas Engine web app](https://github.com/ISenseHostility/atlas-engine),
without the browser: the same program does the work, every setting of the web
app is a flag, and the same seed with the same settings gives the same world in
both. A `.planet` file written here opens in the web app, and the other way
round.

## Install

```sh
npm install -g atlas-engine-cli
atlas-engine --seed terra
```

It needs Node 22.4 or later and nothing else. The engine itself is a program
that comes with the package, for:

| | x64 | arm64 |
| --- | --- | --- |
| Linux | yes | yes |
| macOS | yes (Intel) | yes (Apple silicon) |
| Windows | yes | yes |

npm installs the one that fits your machine as an optional dependency, so do not
install with `--omit=optional`. A world at the default detail takes about ten
seconds on a recent desktop.

## Use

```sh
atlas-engine [generate] [settings] [what to write] [-o <folder>]
atlas-engine <command> [options]
```

| Command | |
| --- | --- |
| `generate` | Grow a world and write it out. It is the default, so the word may be left out. |
| `explore` | Look over several seeds quickly: land, continents, islands, a small map of each. |
| `settings` | List every setting of a world, with its range and default. |
| `presets` | List the starting points: Earth-like, water world, ice age and the rest. |
| `stages` | List the stages of the pipeline, in the order they run. |
| `serve` | Run the web app on this machine. |
| `help`, `version` | `atlas-engine help generate` lists everything that can be written. |

### Settings

Every setting is a flag named after it: `--land-pct 40`, `--country-count 60`,
`--moons 2`. A switch takes no value (`--hold-sea-level`), and `--no-` in front
turns it off. `-s` is short for `--seed`. A value out of range is refused
before anything is generated, with the range it takes. They are all
[listed below](#every-setting), and `atlas-engine settings --hints` prints them
from the engine you have.

```sh
atlas-engine --seed vesper --land-pct 40 --axial-tilt 35 --country-count 60
```

Three more ways to say what the world is, each of which the flags after it
still change:

```sh
atlas-engine --preset water --seed thalassa        # a preset: earth, water, iceage, pangaea, small
atlas-engine --open vesper.planet --atlas hex      # a saved world: .planet, .world or .planet.json
atlas-engine --link "https://…/?seed=vesper&landPct=40"   # a link the web app copied
```

A `.planet` holds its terrain, so opening one gives exactly the world that was
saved; a `.planet.json` recipe and a link hold the seed and settings, and the
world is grown again from them.

`--through <stage>` stops early: `--through biomes` gives terrain, climate and
biomes without countries, in less time. `--dry-run` prints the recipe
and the files that would be written, and stops.

### What to write

With nothing asked for, `generate` writes the `.planet` file, `preview.png` and
`map.png` into a folder named after the seed. Ask for anything and only that is
written. Lists are separated by commas.

| Option | Writes |
| --- | --- |
| `--save planet,world,recipe` | `<seed>.planet`, the world as the web app saves it; `<seed>.world`, everything that was generated (about 170 MB); `<seed>.planet.json`, the seed and settings only. `--frames` keeps the drift's frames in the `.planet`. |
| `--preview` | `preview.png`: the planet from space, 1200 × 630. |
| `--map png,svg,geojson` | `map.png`, the world flat, biomes over shaded relief; `map.svg`, a drawing with coasts, countries, rivers, roads and names; `map.geojson`, the same as map data. |
| `--layers <names>` | Pictures of layers in colours, as `layers/<stage>.<layer>.png`: `biome`, `temperatureMean`, `precipitation*`, `climate.*`, `all`. `--list-layers` lists the ones a world has. |
| `--textures <names>` | The same layers as the data the web app reads (16-bit greyscale and the like), with `textures/index.json` to decode them. |
| `--size <px>` | Width of the pictures, textures and `map.png`: 256 to 8192, default 2048. |
| `--heightmap` | `heightmap.png`, 16-bit greyscale with the sea level at mid-grey. `--heightmap-size` 2048, 4096 or 8192. |
| `--atlas <styles>` | Pages for print as `atlas-<style>.svg`, sized in mm: `parchment`, `ink`, `hex`, `diplomacy`, `languages`, `swing`. With `--paper a3`, `--orient portrait`, `--bbox w,s,e,n`, `--hexes 40`, `--title "…"`, `--no-atlas-flags`. `--atlas-era 4` draws the world as it stood in an era of its history (the oldest is 0) as `atlas-<style>-era4.svg`, and `--atlas-era all` a page of every era and one of today in `atlas-<style>-eras.zip`; for `parchment`, `ink` and `hex`. |
| `--hexkey csv,json,md` | The table to the hex page: a row for every numbered hex, with a d6 of encounters, the rumours told of it, a weather die for each season and the beasts and plants that live there, made from its hazards, ruins, quarrels, trade, climate and wildlife. `md` writes those tables as a booklet, `hex-tables.md`. |
| `--gazetteer html,md` | The world as a book of its countries. |
| `--data` | Every stage's tables as JSON under `data/`: countries, towns, names, the history, the chronicle, rivers, roads. |
| `--flags` | Every country's flag as an SVG, under `flags/`. |
| `--script` | Letters the `--atlas` pages and the `--flags` in the scripts of the world: each country and town in the writing of its own language, with the name in plain letters small under it on a page, and each flag with its country's name across its foot. |
| `--sky <town>` | The night sky over a town as `sky/<town>.svg`: the stars that are up, the figures its people see in them by their names, the star's road and the moons. `"Town,day,hour"` picks the day (0 is the spring equinox of the north) and the hour there (0 to 24; midnight when left out). May be given more than once. |
| `--site` | The world as a site under `site/`: linked pages, one for every country with a map of where it lies and its page of the atlas, and one for every faith, language and era of the history. Open `site/index.html`, or put the folder on any web server. `--no-site-maps` leaves out the atlas pages, which are most of its size. |
| `--tiles 5` | The world as map tiles under `webmap/`, for Leaflet, MapLibre and the like: `tiles/{z}/{x}/{y}.jpg` in Web Mercator from zoom 0 to the one given (0 to 6), with `index.html` to look round it, the borders, rivers and names as `map.js`, a TileJSON and a MapLibre style. `--tile-format png` for exact tiles. |
| `--zoom <place>` | A region worked out finely, under `zoom/`: `"lon,lat,km"` or `"Name,km"` (a town, sight, sea, range or country). May be given more than once. With `--zoom-atlas parchment,ink,hex`, `--zoom-hexkey csv,json,md` and `--zoom-plans` for the street plan of every town in it, each with its inns, shops, temples and the people worth knowing. A world with monsters also gets `lairs.json`, the lairs in the square. |

```sh
# A map for the wall, a hex map for the table with its key, and the book.
atlas-engine --seed terra --atlas parchment,hex --paper a2 --hexkey csv --gazetteer html

# The country around a town, 600 km across, with its own page and street plans.
atlas-engine --seed terra --zoom "Bataskas,600" --zoom-atlas parchment --zoom-plans

# Flags and a wall map lettered in the world's own scripts, and the sky over a capital at midnight in the north's summer.
atlas-engine --seed terra --atlas parchment --flags --script --sky "Klezekle,90,0"

# Terrain for a game engine: a heightmap and the biome ids, 8192 wide.
atlas-engine --seed terra --through biomes --heightmap --heightmap-size 8192 --textures biome --size 8192
```

### In scripts

Progress goes to standard error and the result to standard output, so the two
do not mix. `--json` prints the result as JSON: the seed, the settings that
differ from the defaults, the numbers of the world, and every file written with
its size. `--quiet` prints nothing but errors.

```sh
atlas-engine --seed terra --data --json | jq '.world, .files[].path'
```

The exit code is 0 when all went well, 1 when something failed, 2 for a mistake
on the command line and 130 when the run was stopped with Ctrl+C. A file is
written under a `.part` name and renamed when it is whole, so a run that was
stopped leaves no half file under a real name.

`explore` sums seeds up before you spend the time on one:

```
$ atlas-engine explore --seeds terra,vesper
SEED    LAND   CONTINENTS  ISLANDS  INLAND SEAS  LARGEST  UPLAND
terra   29.0%  3           6        2            77.1%    9.8%
vesper  29.0%  3           13       1            72.0%    9.5%
```

### The engine

Each command starts the engine on a free port of this machine, talks to it over
HTTP as the web app does, and stops it when it is done. Nothing is left running
and nothing leaves the machine.

- `--server <url>`, or the `ATLAS_ENGINE_SERVER` environment variable, uses an
  engine that already runs somewhere instead: the web app's server, or
  `atlas-engine serve` on a larger machine. It keeps worlds in memory, so a
  second run of the same seed is answered from there.
- `atlas-engine serve --port 8080` runs the web app itself on this machine.
- `--cache-mb <n>` is the memory the engine may keep worlds in (default 2048).
- `ATLAS_ENGINE_BINARY` names an engine you built yourself.

**The same world everywhere?** On x64 machines, yes. On arm64 the
processor may round a few sums differently, so a world grown from a seed there
can differ from the x64 one. A `.planet` file holds the terrain itself and
opens the same everywhere.

## Every setting

Advanced settings are the ones the web app keeps behind its "advanced" switch.

<!-- settings:start (written by scripts/readme.mjs) -->
| Flag | Setting | Stage | Takes | Default | |
| --- | --- | --- | --- | --- | --- |
| `--seed` | Seed | supercontinent | text | terra |  |
| `--planet-radius` | Planet radius (km) | supercontinent | 3000 to 15000 | 6371 | Earth is 6371 km and Mars 3390; distances and areas scale with it, and a larger planet has more wind belts. |
| `--tectonic-level` | Tectonic grid level | supercontinent | 5 to 7, whole | 6 | 6 ≈ 110 km cells; 7 costs about 4× the drift time. Advanced. |
| `--land-pct` | Land % | supercontinent | 5 to 95 | 29 |  |
| `--hold-sea-level` | Land % at the start only | supercontinent | on or off | off | Fits the sea level to land % once, as the supercontinent breaks up, and holds it there: drift, mountain building and erosion then decide how much land the finished world has. |
| `--crust-factor` | Continental crust factor | supercontinent | 1 to 2 | 1.35 | Continental crust = factor × land %. Advanced. |
| `--continental-lock` | Continental crust % lock | supercontinent | 0 to 95 | 0 | 0 = off. Set it to move sea level without rerunning the drift. Advanced. |
| `--craton-count` | Cratons | supercontinent | 1 to 12, whole | 4 |  |
| `--coast-roughness` | Coastline roughness | supercontinent | 0 to 1 | 0.5 |  |
| `--continental-plates` | Continental blocks | plates | 1 to 20, whole | 6 | The pieces the supercontinent is welded from. It starts as one plate and rifts along the welds, one at a time, where it is pulled apart; 1 = it never rifts. |
| `--oceanic-plates` | Oceanic plates | plates | 1 to 20, whole | 6 | One is a giant and the rest fall away in size, as on Earth. |
| `--rift-wiggle` | Rift wiggle | plates | 0 to 1 | 0.5 | How much the welds between the blocks, where rifts open, wander. |
| `--speed-min` | Slab speed, young floor (cm/yr) | plates | 0.5 to 10 | 2 | How fast new sea floor sinks at a trench. A plate pulled by a trench moves at about its slab's speed; plates without one creep. |
| `--speed-max` | Slab speed, old floor (cm/yr) | plates | 1 to 15 | 8 | How fast sea floor 100 Myr old or more sinks: no plate moves faster than this. |
| `--drift-steps` | Steps | drift | 1 to 500, whole | 100 |  |
| `--myr-per-step` | Myr per step | drift | 0.5 to 10 | 2 |  |
| `--subduction-strength` | Subduction strength | drift | 0 to 3 | 1 |  |
| `--collision-strength` | Collision strength | drift | 0 to 3 | 1 |  |
| `--drift-erosion` | Drift erosion rate | drift | 0 to 5 | 1 |  |
| `--snapshot-interval` | Snapshot every N steps | drift | 1 to 50, whole | 1 |  |
| `--sink-age` | Sea floor sinks after (Myr) | drift | 60 to 400 | 180 | Sea floor older than this starts down a trench of its own, also off a quiet coast: lower closes oceans sooner. Earth's oldest sea floor is about 180 Myr. |
| `--hotspots` | Hotspots | drift | 0 to 24, whole | 6 | Mantle plumes that leave island chains. Advanced. |
| `--island-height` | Island height | drift | 0 to 3 | 1.5 | How high hotspot and island-arc volcanoes build; 0 keeps them all under water. |
| `--cycle-phase` | Supercontinent cycle | drift | 0 to 2, whole | 0 | Which moment of the drift the world is taken at: 0 its end, 1 when the continents lay most scattered, 2 when they had gathered again after that. The drift runs its whole length and the timeline stops at the moment taken; give it 400 Myr or more for the continents to gather again. |
| `--surface-level` | Surface grid level | surface | 7 to 9, whole | 8 | 8 ≈ 28 km cells; 9 is 4× slower. Advanced. |
| `--detail-amplitude` | Detail noise amplitude | surface | 0 to 3 | 1 |  |
| `--detail-octaves` | Detail noise octaves | surface | 1 to 10, whole | 6 |  |
| `--coast-detail` | Coastline detail | surface | 0 to 1 | 0.6 | 0 follows the tectonic cells; higher values break their edges into bays, capes and islands. |
| `--continents` | Continents | surface | 0 to 12, whole | 0 | How many continents the world is to have: 0 leaves them as the drift made them. A great landmass is parted by a seaway through its lowlands, two that lie near are joined by an isthmus, and one too many far out at sea is drowned to its heights. A continent is a landmass of 5 million km² or more. |
| `--fragmentation` | Fragmentation | surface | 0 to 1 | 0 | How far the lowlands of the continents are broken up by sounds and straits, leaving their heights as peninsulas and islands; 0 leaves the coasts as the drift made them. Land % still holds: the sea falls to make up for what is drowned. |
| `--archipelagos` | Archipelagos | surface | 0 to 12, whole | 0 | Chains of islands raised in the open sea, well away from the continents. |
| `--inland-seas` | Inland seas | surface | 0 to 6, whole | 0 | Deep basins sunk into the interiors of the largest continents, each a sea of its own with no way out to the ocean. |
| `--sketch` | Sketch | surface | text | none | Written by the web app; `@file` reads it from a file. |
| `--brushes` | Brushes | surface | text | none | Written by the web app; `@file` reads it from a file. |
| `--erosion-iterations` | Iterations | erosion | 0 to 60, whole | 20 |  |
| `--erodibility` | Erodibility K | erosion | 0 to 5 | 1 |  |
| `--erosion-m` | Area exponent m | erosion | 0.3 to 0.7 | 0.5 |  |
| `--talus-angle` | Talus angle (°) | erosion | 1 to 20 | 4 |  |
| `--sea-level-shift` | Sea level change (m) | erosion | -300 to 300 | 0 | Raises or lowers the sea on the finished terrain; land % no longer holds exactly when it is not 0. |
| `--ice-sea-level` | Ice lowers the sea | erosion | on or off | off | Takes the water held in the ice sheets out of the sea: a cold world has a lower sea and wider shores, and land % no longer holds exactly. |
| `--axial-tilt` | Axial tilt (°) | climate | 0 to 60 | 23.5 |  |
| `--star-strength` | Star strength | climate | 0.7 to 1.3 | 1 | 1 % is worth about 1.2 °C; below about 0.9 the planet freezes over. |
| `--day-length` | Day length (hours) | climate | 6 to 240 | 24 | A faster spin gives more and narrower wind belts and colder poles; a slow one evens the heat out. |
| `--eccentricity` | Orbit eccentricity | climate | 0 to 0.4 | 0 | 0 is a circle; Earth 0.017, Mars 0.093. The planet is nearer its star for part of the year, and the season there is shorter and stronger. |
| `--perihelion` | Perihelion (°) | climate | 0 to 360 | 283 | Where in the year the planet is nearest its star, from the northern spring equinox: 90 at the northern summer solstice, 270 at the northern winter one (Earth 283). Advanced. |
| `--monthly-rain` | Rain month by month | climate | on or off | off | Works out the winds and the rain of each of the twelve months on its own, so a monsoon breaks when its winds turn and not on a smooth curve; the year's totals stay as they are. Several times slower. |
| `--monsoon` | Monsoon pull | climate | 0 to 2 | 1 | Summer winds drawn toward hot continents. Advanced. |
| `--river-threshold` | River threshold (m³/s) | hydrology | 20 to 5000 | 300 |  |
| `--lake-evaporation` | Lake evaporation factor | hydrology | 0 to 5 | 1 |  |
| `--weight-temperature` | Temperature weight | habitability | 0 to 1 | 0.3 | The four weights are shares: only their sizes relative to each other matter. |
| `--weight-water` | Water weight | habitability | 0 to 1 | 0.3 |  |
| `--weight-food` | Food weight | habitability | 0 to 1 | 0.25 |  |
| `--weight-terrain` | Terrain weight | habitability | 0 to 1 | 0.15 |  |
| `--coast-bonus` | Coast bonus | habitability | 0 to 1 | 0.25 | Extra score right at the sea, for trade, fishing and a milder climate. |
| `--hazard-penalty` | Plate boundary hazard | habitability | 0 to 1 | 0.3 | Score lost where plates collide, to earthquakes and volcanoes. |
| `--lake-water` | Lake water | habitability | 0 to 1 | 0.8 | How well a freshwater lake supplies its shore; 0 leaves lakes out. |
| `--regional-share` | Regional share | habitability | 0 to 1 | 0.3 | How much of a place's score comes from the land around it. |
| `--coast-reach` | Coast reach (km) | habitability | 5 to 500 | 30 | Distance over which the coast bonus fades to about a third. Advanced. |
| `--hazard-reach` | Hazard reach (km) | habitability | 10 to 1000 | 150 | Advanced. |
| `--river-reach` | River and lake reach (km) | habitability | 5 to 500 | 50 | Distance over which water from a river or lake fades to about a third. Advanced. |
| `--regional-radius` | Regional radius (km) | habitability | 0 to 1000 | 100 | How far around a place its region reaches. Advanced. |
| `--floodplain-bonus` | Floodplain bonus | habitability | 0 to 1 | 0.4 | Food added on flat land along a big river. Advanced. |
| `--volcanic-bonus` | Volcanic soil bonus | habitability | 0 to 1 | 0.15 | Food added near volcanic arcs and hotspots. Advanced. |
| `--volcanic-reach` | Volcanic soil reach (km) | habitability | 10 to 1000 | 100 | Advanced. |
| `--resource-abundance` | Abundance | resources | 0.2 to 3 | 1 | How much of the land holds ore, coal, salt or fertile soil worth drawing; 1 is about Earth's. |
| `--country-count` | Countries | countries | 2 to 250, whole | 40 | The map may hold fewer if the land runs out of room. |
| `--capital-spread` | Capital spread | countries | 0 to 1 | 0.6 | 0 puts capitals on the very best land wherever it is; 1 spreads them evenly. |
| `--wilderness` | Wilderness below | countries | 0 to 1 | 0.1 | Land with a lower habitability score belongs to no one; 0 leaves no wilderness. |
| `--mountain-barrier` | Mountain barrier | countries | 0 to 5 | 1 | How strongly high and steep ground stops a country growing. |
| `--river-barrier` | River barrier | countries | 0 to 5 | 1 | How strongly a big river stops a country that reaches it from outside. |
| `--sea-reach` | Reach across water (km) | countries | 0 to 2000 | 300 | The widest stretch of sea or lake a country can claim land across. |
| `--city-count` | Cities | countries | 0 to 1000, whole | 150 | Placed after the capitals, on the best land still free; the map may hold fewer. |
| `--city-pull` | City pull (km) | countries | 0 to 1000 | 150 | How much land around a city goes to the country that reaches it first; 0 switches it off. |
| `--culture-count` | Cultures | countries | 1 to 30, whole | 8 | Peoples with a language of their own; each spreads from its own heartland, and several countries may share one. |
| `--culture-barrier` | Culture barrier | countries | 0 to 5 | 1 | How strongly a country keeps to the land of its own culture. |
| `--natural-borders` | Natural borders (km) | countries | 0 to 500 | 120 | How far a border may move to run along a crest, a river or the edge of poor land; 0 leaves it where the countries met. |
| `--world-population` | World population (millions) | countries | 1 to 20000 | 500 | Shared out over the land by its habitability; Earth held about 500 million in 1500. |
| `--road-density` | Road network | countries | 0 to 1 | 0.5 | 0 draws no roads; low values keep only the trunk roads, 1 links every pair of neighbouring towns. |
| `--resource-pull` | Pull of resources | countries | 0 to 2 | 0.5 | How strongly ore, coal and salt draw cities and strengthen a capital; 0 leaves them out. |
| `--sea-routes` | Sea routes | countries | 0 to 1 | 0.5 | 0 draws no sea lanes; low values keep only the main crossings, 1 links every pair of neighbouring ports. |
| `--wasteland-barrier` | Poor land barrier | countries | 0 to 5 | 1 | How strongly land with a low habitability score stops a country growing. Advanced. |
| `--river-travel` | Travel along rivers | countries | 0 to 1 | 0.5 | How much more easily a country spreads up and down a river than over open ground. Advanced. |
| `--heartland-advantage` | Heartland advantage | countries | 0 to 1 | 0.5 | The head start a capital gets from rich land around it; 0 treats every capital alike. Advanced. |
| `--fantasy-races` | Fantasy races | countries | on or off | on | About half the peoples are something other than human: elves in the old woods, dwarves under the mountains, orcs on the steppe, each where the land suits them. Off leaves a world of humans. With History makes the map on, the races have a hand in the history, dwarves holding their mountains and orcs overrunning their neighbours, and the world is generated again from its countries; with it off the map itself does not change. |
| `--made-races` | Peoples of its own | countries | on or off | off | The peoples that are not human are not the elves and dwarves of the tales but races made for this world alone, one for each kind of country: a stock, a size, limbs, senses, a diet, a way of breeding and a span of life, with what its country asked of its body. It needs Fantasy races on. With History makes the map on they have a hand in the history as the others do. |
| `--species-richness` | Kinds per place | countries | 0.5 to 4 | 2 | How many beasts, plants and monsters each sort of country has in a realm: at 1 two to four beasts, a plant or two and one to three monsters, at 2 twice that, at 4 four times. It changes only what lives on the map, and generates nothing again. |
| `--strange-life` | Strange life | countries | 0 to 1 | 0 | Adds beasts no list foresaw, each put together part by part for this world: a way of moving, a covering, a mark that sets it apart and a way of making a living. At 1 about two to each sort of country in each realm, at 0 none. The other beasts stay as they are, and nothing is generated again. |
| `--monsters` | Monsters | countries | on or off | on | Puts dragons, trolls, krakens and the like among the beasts and plants, a few to each kind of country in each realm. Off leaves only the natural beasts, which stay as they are. |
| `--edits` | Edits | countries | text | none | Written by the web app; `@file` reads it from a file. |
| `--moons` | Moons | nature | 0 to 3, whole | 1 | Each raises tides; with none only the star does, and the year is counted in twelve parts. |
| `--moon-month` | Month (days) | nature | 5 to 120 | 29.5 | How long the first moon takes to go round, in the planet's own days. A short month means a near moon and high tides; the calendar counts its months by it. |
| `--history-centuries` | Centuries | history | 0 to 50, whole | 20 | How far back the history reaches, in half-century steps; 0 writes none. |
| `--free-history` | History makes the map | history | on or off | on | The countries of today are the states the history ends with, on the land it left them: an old state may have swallowed its neighbours, an empire may still stand. Countries then sets about how many there are, not their seats. Off draws today's map first, as the Countries settings have it, and fits the history to end on it. |
| `--disasters` | Disasters | history | 0 to 1 | 0.5 | How often eruptions, earthquakes, floods, storms, plagues and famines strike in the history. They fall where the land is dangerous, and a grave one can bring a state down or cost it land. |
| `--history-turmoil` | Turmoil | history | 0 to 1 | 0.5 | How often states conquer each other, break apart and gather into empires; 0 only lets them grow. |
| `--faith-count` | First faiths | faiths | 1 to 8, whole | 3 | The faiths preached at the dawn of the history; more begin later, and some break apart. |
| `--notes` | Notes | notes | text | none | Written by the web app; `@file` reads it from a file. |
| `--region` | Open region | regions | text | none | Written by the web app; `@file` reads it from a file. |
| `--regions` | Saved regions | regions | text | none | Written by the web app; `@file` reads it from a file. |
| `--view` | View | view | text | none | Written by the web app; `@file` reads it from a file. |
<!-- settings:end -->

## Building and releasing

The tool is plain JavaScript without dependencies; the engine is the Go server
of the repository with the web app built into it.

```sh
cd cli
npm run build        # the engine for this machine, into npm/<platform>/ (needs Go 1.27 and Node 22)
npm test             # the tests; the end-to-end ones use the engine just built
npm run build:all    # the engine for all six platforms
```

A release is seven packages of one version: `atlas-engine-cli-<platform>` for
each platform, and `atlas-engine-cli`, which names them as optional
dependencies.

```sh
npm version 0.2.0              # also moves the pins on the engines' packages
npm run build:all
npm run release -- --dry-run   # shows what would be published
npm login
npm run release                # the engines first, then the tool
```

`npm run release` passes what follows `--` on to `npm publish` (`--tag next`,
`--otp 123456`), and leaves alone a package whose version is on npm already, so
a release that broke off half way can be run again. The repository's "publish
to npm" workflow does the same from GitHub, with an `NPM_TOKEN` secret.

## License

The software is released under the MIT License. The worlds it generates, with
their files, pictures and names, are dedicated to the public domain under
[CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/): use them for
anything, commercial or not, without credit.
