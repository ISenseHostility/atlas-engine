# Exports

What a world can be saved as, and what is in each file.

## Taking the world elsewhere

The Save menu has eight exports besides the `.planet` file:

| Export | What you get |
| --- | --- |
| Picture of this view | A PNG of the planet as it is drawn now, names included, at twice its size on screen |
| Video of the timeline | The drift or the history, whichever the timeline is on, replayed into a video. See [Video of the timeline](#video-of-the-timeline) |
| Heightmap | A 16-bit greyscale PNG, equirectangular, at the texture size set under Display (4096 wide at least). Height against sea level, from −12,000 m (black) to +12,000 m (white): sea level is mid-grey and one step is 0.37 m |
| Map drawing | An SVG, equirectangular, 10 units to a degree, with a group each for sea, land, countries, lakes, rivers, coast, sea routes, roads, borders, towns, ports, sights, deposits and names. River and range names follow their line on a `textPath` |
| Map data | A GeoJSON `FeatureCollection` in degrees. Every feature has a `kind`: `land`, `lake`, `country`, `coast`, `lakeshore`, `border`, `river`, `road`, `sealane`, `capital`, `city`, `port`, `place` (a named piece of geography, with its `type`), `nameline` (the line a river's or range's name follows), `sight` (with its `type` and `note`) or `deposit` (with its `type`, ore, coal or salt, and its `note`) |
| Atlas print | A page to print or hang up: a parchment, ink or hex-grid map, or one coloured by diplomacy, languages or the daily swing, on a sheet from A4 to A0, as SVG or PNG; of today, of any era of the history, or of every era in one ZIP. See [Atlas print](#atlas-print) |
| Gazetteer | One HTML page, or Markdown, describing every country. See [Gazetteer](#gazetteer) |
| World site | A ZIP of linked pages: one for every country with its maps, and for every faith, language and era. See [World site](#world-site) |
| Map tiles | A ZIP of web map tiles for Leaflet, MapLibre and the like, with a page that shows them. See [Map tiles](#map-tiles) |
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

### Video of the timeline

**Video of the timeline** films the replay the timeline is turned to, the
drift or the history, from its first stop to the finished world or the
present, in the view as it stands: globe or flat map, the layer, the
overlays and the camera are the ones on screen, and turning the planet while
it records turns it in the video. Each stop is loaded before it is filmed,
so the video never waits for a texture; stops go by at the timeline's
**Speed**, the first held a moment and the last two and a half seconds.
Written into the lower left corner of every frame are the seed, when the
frame is (`1,400 years ago · 37 states`, `120 Myr`) and, for the history,
the first three things that happened then. The names on the map are in the
picture as they are in **Picture of this view**.

The browser does the recording, so the file is what it can write: MP4
(H.264) where it records that, as current Chrome, Edge and Safari do, and
WebM otherwise, as in Firefox. The picture is the canvas, its longer side at
most 1,920 pixels, at 30 frames a second. The tab has to stay in front
while it records; **Esc**, or **Stop recording** in the Save menu, ends it
early and saves what there is.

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

Every row also carries **tables for play**: the hazards that threaten the
hex (volcano, earthquake, cyclone, flood), the quarrel over it if two
countries claim it, the goods of the trade route through it, a d6 of
**encounters**, up to four **rumours** and a **weather** die for each
season (a d6 whose faces are shared out by how often each kind of day comes
there, with the usual afternoon and night). The **wildlife** column lists
the beasts and plants of the hex by the names its people give them, and one
or two of them are met among the encounters; what has been hunted out of
the hex is left out, and the herds and crops kept there follow in the same
column. With **Monsters** on, the
monsters of the hex are in the column too, one of them is met among the
encounters, and one time in two a rumour is told of it; a **lair** in the
hex is among its sights, and one within 120 km is told of in a rumour. The first encounters are what
the ground brings anywhere like it (forest, marsh, open sea…); the last are
the hex's own, made from its town, river, road, ruin, minority people,
hazards, the border quarrel, a road closed between two rivals and the goods
that pass. The same hex of the same world always reads the same.
**Encounter tables** in the dialog (`format=md`) saves them as a Markdown
booklet, a heading a hex; open water with nothing of its own shares one
table at the end. The tables use what the world has worked out: hazards,
quarrels and trade are empty for a world generated short of them.

### Tabletop pack

An open [region](web-app.md) has **Tabletop pack** in its bar: a ZIP with
everything a virtual tabletop wants of it.

| In it | What it is |
| --- | --- |
| `region.png` | The region as drawn, names included, up to 3,072 pixels a side: a whole number of grid squares, each as wide as a hex of the region's hex map |
| `region.dd2vtt` | The same as a Universal VTT scene: the picture inside it and the grid set. Fantasy Grounds reads it, and Foundry with an importer module |
| `region.foundry.json` | The same as a Foundry VTT scene (version 10 and later) for **Import Data**: size, grid, and km to a square. The picture is uploaded beside it |
| `hex-map.svg`, `hexkey.csv`, `hex-tables.md` | The region's hex page, its key, and the encounters and rumours of every hex |
| `towns/` | The street plan of each of the 16 largest towns as a scene of its own, as `.png`, `.dd2vtt` and `.foundry.json`, with the drawing as `.svg`. A square is a round number of metres (5 m for a small town, 100 m for a great city), at most 60 to a side. Beside each, a `.md` page of what is in the town: its inns, shops and temples by the numbers they have on the plan, each with its keeper and a line to read out, and the people worth knowing |
| `README.txt` | What each file is, the grid of each scene, and how to bring it into Foundry, Fantasy Grounds, Roll20 or Owlbear Rodeo |

The pack is put together in the browser from what the region view shows:
the layer and the overlays that are on are the ones in the picture.

The page comes as an SVG whose size is the paper's in mm, so any program
prints it to scale, or as a PNG at 150 or 300 dpi, which the browser draws
(an A1 page at 300 dpi is 9,933 × 7,016 pixels and takes a few seconds). The
parchment look uses SVG filters for the grain and the hand-drawn wobble;
software that ignores filters prints it with clean lines and plain paper.
Mountains are land at least 1,700 m above the sea, or 800 m where it drops
20 m a km to a neighbour; hills are 950 m, or 300 m and 8 m a km.

With *Flags over the country names* ticked (the default) each country's flag
stands above its name, where there is room.

With *Countries and towns in their own scripts* ticked (`script=1`) the name
of each country, capital and city is drawn in the script of its language,
with the name in plain letters small under it so the page can still be
read. Seas, ranges, rivers and sights keep plain letters. The flags on the
page then carry their country's name in its script as well.

**A page of the past.** For a world with a history, **When** picks the time
the page shows: today, any era of the history, or *Every era, and today*.
A page of an era is the same sheet in the same look (parchment, ink or hex)
with the states of then where the countries are: their borders, their names
and flags, each one's seat marked as its capital, and the towns that stood,
the ones that are gone today among them. The line under the title says how
long ago it was. The ground, the rivers and the names of the seas and ranges
are today's, since the history tells of people and not of the land; the roads
and sea routes of the past are not known, so the page draws none and its key
leaves them out. The dialog opens on the era the History timeline stands on.
*Every era, and today* downloads a ZIP with one SVG page for each era, the
oldest first (`01-1800-years-ago.svg`…), and the map of today last: a
historical atlas of the world, to leaf through or to print. The thematic
looks are of today only, and so is the hex key.

### World site

**World site** in the Save menu writes the world up as a small website and
downloads it as `<seed>-site.zip`. Unpack it and open `index.html`: the
pages are plain HTML with one stylesheet and no scripts, so the folder opens
straight from a disk and can be put on any web server as it is.

| Pages | What is on them |
|---|---|
| `index.html` | The world in a few lines, the parchment map of all of it, and the way to every other page |
| `countries/` | A page a country: its flag, everything the gazetteer says of it with the names of its neighbours, trading partners, language and faith leading to their pages, a map of the world with the country lit and ringed, the climate chart of its capital, the page of the atlas cut to it, its towns, the tides at its harbours and all its rulers |
| `faiths/` | A page a faith: when and where it began and what it broke away from, a map of where it is held today, the countries that hold it, the faiths that broke away from it, and what the history tells of it |
| `languages/` | A page a language: its family and what it branched from, a map of where it is spoken, its words, the names of its months, and how it is spoken from country to country |
| `history/` | A page for every era before the present: a map of the states of then, each in its colour with the names of the largest, what happened, and every state with its flag, seat, ruler, land and people. A state that is a country today leads to its page |
| `more/` | The other chapters of the gazetteer: market towns, the calendar, disasters, holy places, ruins, diplomacy, beasts and plants, ruling houses, your notes |
| `maps/`, `flags/` | The pictures the pages show: the atlas pages as SVG, the plain maps as PNG, the flag of every state there ever was |

A world that stopped before its faiths or its history has a site without
those pages. For the usual 40 countries the ZIP is about 30 MB, nearly all of
it the atlas page of each country; `maps=0` on the endpoint, or
`--no-site-maps` on the command line, leaves those out and the rest is about
1 MB. The command-line tool writes the site unpacked, under `site/`.

### Map tiles

**Map tiles** saves the world as the pyramid of square pictures web maps
are made of, so it drops into Leaflet, MapLibre GL, OpenLayers or QGIS like
any other tile set. The ZIP unpacks into a folder:

| In it | What it is |
| --- | --- |
| `tiles/{z}/{x}/{y}.jpg` | The tiles: 256 pixels a side, Web Mercator (EPSG:3857), zoom 0 (the whole world on one tile) to 5 (1,024 tiles), `y` counted from the north (XYZ, not TMS). The picture is the flat map in biome colours with its hillshade, sea by depth |
| `index.html` | A page that shows the tiles with Leaflet and draws the borders, rivers, roads and names over them, more of them the nearer the map is; a switch for each. It fetches Leaflet from unpkg.com |
| `map.js` | What the page draws over the tiles, as `window.ATLAS_MAP`: `lines` is GeoJSON (borders, rivers with their order, roads), `names` a list of countries, capitals, towns and named geography with their place and size |
| `tiles.json`, `style.json` | The tiles described as TileJSON 3.0.0, and a MapLibre GL style that draws them |
| `README.txt` | The scheme, and the lines to paste into Leaflet or MapLibre |

Longitude and latitude are the world's own. The tiles end at 85.05° north
and south, as every web map does. Map software measures as on Earth; on a
planet of another radius its distances are off by the ratio of the two,
which the README gives. The endpoint takes `zoom` (0 to 6; each step is four
times the tiles) and `format=png` for exact tiles instead of JPEG; zoom 5 as
JPEG is about 8 MB. Deeper than the tiles go, a web map stretches them
(`maxNativeZoom` in Leaflet): the world's cells are about as fine as zoom 4.

### Gazetteer

**Gazetteer** in the Save menu writes the world up as a book: a summary of
the world, then a section for each country, the most populous first, with its
flag, capital and people, land, language, neighbours, highest point and
longest river, the climate of its capital (Köppen zone, a chart of the twelve
months), what it exports and imports and with whom it trades most, its faith,
the natural hazards over a twentieth or more of its land, its share of
the world's resources, the **beasts and plants** that range widest in it and
its history in a line. With a chronicle each
country also has a **tide line for every harbour** (how far the water moves
from low to high at springs and at neaps, the capital's harbour first) and,
folded away until it is opened or printed, its **reign list**: everyone who
ruled it, with their house, their years and what happened in their reign.
The calendar chapter says how often high water comes. At the end are the faiths
with when they began, the culture families and a glossary of each language,
the market towns, the calendar with each culture's months, the disasters, the
holy places and pilgrim routes, the ruins, the towns with a past, the
**beasts and plants** of the world realm by realm (each kind with the name
its people give it, what the name says, where it lives and what people have
of it), and your own notes. Each country lists its **herds and crops**, and a
**Herds and crops** chapter says who first kept each and who keeps it now;
a kind that has been hunted out says where it is gone from. Each country
also lists what is in its capital: the **inns**, the **shops**, the
**temples** and the **people** worth knowing. A **Writing** chapter names
the script of each language family and who writes in it, and **The night
sky** tells what each people sees in the stars, by its own names. With
**Monsters** on, each country also lists
the monsters that range widest in it and the book has a **Monsters**
chapter, each with what is said of it, and a **Lairs** chapter with the tale
of each lair; with **Fantasy races** on, each
country says what race its people are, with the share of each where it holds
more than one, and a **Peoples** chapter tells of
every race the world has and which cultures are of it. The
HTML page is self-contained (flags and charts are drawn inline) and prints on
plain paper; **Gazetteer as text** is the same in Markdown, without the
flags.
