# Exports

What a world can be saved as, and what is in each file.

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
