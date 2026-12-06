# The HTTP API

The web app and the command-line tool do everything through this API, and so
can anything else. There are no accounts and no keys. A world is a *recipe*
(the seed and settings); each stage of the pipeline has a *key*, a hash of the
settings it depends on, and the server keeps what it computed under that key
for as long as its memory allows.

The usual order: read `/api/schema`, post a recipe to `/api/jobs`, follow the
job on its WebSocket until `finished`, then ask for layers, tables and exports
by stage key. An export works out the stages it needs that are not cached.

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/schema` | every setting with its range and default, and the presets |
| POST | `/api/plan` | stage keys for a recipe, and which are cached |
| POST | `/api/jobs` | start a run (`through` defaults to `trade`, the last stage) |
| WS | `/api/jobs/{id}/events` | started, progress, frame, done, error, cancelled, finished |
| DELETE | `/api/jobs/{id}` | cancel |
| GET | `/api/stages/{key}/manifest` | layers, decode ranges, sea level, planet radius, plate table, country and culture tables, place names, sights, ports, deposits, the resource table, Köppen classes, the number of months, the history (provinces, states that ever held land, and each era's states and events), stats |
| GET | `/api/stages/{key}/layers/{layer}?size=2048` | PNG texture; size is 256, 512, 1024, 2048, 4096 or 8192. The texture is data for the app's shaders (16-bit grey, class ids, vectors); `&picture=1` answers the layer in colours instead, for a client that has no shaders |
| GET | `/api/stages/{key}/frames/{n}?layer=elevation` | drift frame PNG |
| GET | `/api/stages/{key}/rivers` | river polylines |
| GET | `/api/stages/{key}/roads` | road and sea lane polylines: `{roads, lanes}` |
| GET | `/api/stages/{key}/route?from=3&to=57&avoid=4,9` | the shortest way by road and sea between two towns of a countries stage: `found`, `km`, `roadKm`, `seaKm`, the line, its `legs` (each `road` or `sea`, with its km and line) and the towns passed. A town's number is its place among the capitals (in table order) followed by the cities. `avoid` lists countries, by id, the way keeps out of; the two towns' own countries are never avoided |
| GET | `/api/stages/{key}/profile?from=3&to=57` | the journey between two towns of a countries stage, numbered as for `route`: samples along the way (km, height, biome, sea or land), the marks on it (towns, the highest point, river crossings), the climb and the descent, and for each month the days it takes, what slows it, whether it is closed, and the afternoons and nights along the way (`dayC`, `nightC`, `hotC`, `coldC`); the `borders` crossed, each with the relation of the home country to the one entered and whether the border is disputed (from the chronicle, when it is cached); and the `sailings`, one for each sea leg, with the port, its harbour, its tide at springs and the days to the quay in fair weather and in each month. `avoid` works as for `route`. The other stages it reads must be cached |
| GET | `/api/stages/{key}/climate?lon=…&lat=…` | a climate chart: the twelve months' temperature and rain at the cell nearest a point of a final climate, each month's daily swing (`swing`, with `swingMean` for the year), its Köppen class, and its height when the terrain is cached |
| GET | `/api/stages/{key}/reigns?polity=7` | the rulers of one state of a history stage, the first first: name, house, the years of the reign and what it is remembered for |
| GET | `/api/stages/{key}/flags/{id}.svg?w=120` | the flag of a country (countries key) or of a state of the past (history key) |
| POST | `/api/explore` | the seed explorer: a recipe worked out coarsely through its sea level; answers a 320 × 160 thumbnail and the count of continents, islands and inland seas, the land share and the share of upland |
| GET | `/api/preview.png?seed=…&landPct=…` | the planet of a recipe seen from space, 1200×630, for link previews. Generates the world if it has to. `?key=…` with a stage key draws the world of that key instead, which may be an opened `.planet` (404 when it has left the cache) |
| GET | `/api/export/picture?key=…&size=2048` | the world flat, as a PNG: biomes over shaded relief with rivers and ice; size as for a layer |
| GET | `/api/export?key=…&kind=full\|recipe\|world&frames=1&notes=…` | download: the `.planet` save, the recipe, or the [`.world` file](exports.md#the-world-file) of everything generated up to the stage the key names (409 before erosion). A `.world` always has every drift frame, and is streamed |
| GET | `/api/export/heightmap?key=…&size=4096` | 16-bit PNG heightmap; size is 2048, 4096 or 8192 |
| GET | `/api/export/vector?key=…&format=svg\|geojson` | the map as a drawing or as map data |
| GET | `/api/export/atlas?key=…&style=parchment\|ink\|hex\|diplomacy\|languages\|swing&paper=a3&orient=auto&bbox=w,s,e,n&hexes=40&title=…&flags=1&era=…` | a printable page as an SVG sized in mm; see [Atlas print](exports.md#atlas-print). Every argument but the key is optional. The thematic styles answer 409 for a world that cannot have what they draw. `era=4` draws the world as it stood in that era of its history, the oldest being 0, and `era=all` answers a ZIP with a page of every era, the oldest first, and one of today; both are for `parchment`, `ink` and `hex`, and work the history out if the world stopped short of it |
| GET | `/api/export/hexkey?key=…&format=csv\|json\|md&paper=a3&orient=auto&bbox=w,s,e,n&hexes=40` | the key to the hex atlas page drawn with the same arguments: a row for every numbered hex, with its middle, terrain, country, river, road, town, sights, ruin and minority, and for play its hazards, the quarrel over it, the trade through it, six encounters and its rumours. `format=md` is those tables as a booklet, `<seed>-hex-tables.md` |
| GET | `/api/export/gazetteer?key=…&format=html\|md&notes=…` | the world as a book of its countries; see [Gazetteer](exports.md#gazetteer). `notes` gives the notes to print, as the recipe holds them; without it the ones the world was drawn with are printed |
| GET | `/api/export/site?key=…&maps=1\|0&notes=…` | the world as a ZIP of linked pages, one for every country, faith, language and era, with their maps; see [World site](exports.md#world-site). `maps=0` leaves out the atlas page of each country, which is most of the download |
| GET | `/api/export/tiles?key=…&zoom=5&format=jpg\|png` | the world as web map tiles, a ZIP (`<seed>-tiles.zip`): `tiles/{z}/{x}/{y}` in Web Mercator from zoom 0 to `zoom` (0 to 6, 5 when left out), `index.html` that shows them with Leaflet, `map.js` with the borders, rivers, roads and names, `tiles.json` (TileJSON) and `style.json` (MapLibre GL) |
| POST | `/api/import` | multipart upload of a `.planet`, a `.world` or a recipe. Of a `.world` only the `.planet` inside is read; the app sends just that part |
| GET | `/api/biomes/default` | the biome table in use |
| GET | `/api/habitability/default` | the habitability curves file in use |
| POST | `/api/regions` | work out a region: `{key, lon, lat, sizeKm, size}` with any stage key of a world run through its biomes. Answers its id, frame, corners, rivers, towns (each with its founding and its peak where the chronicle is written), roads, lanes, sights, ruins, labels, villages, tracks, bridges, biome table and stats; `history` says whether the region could read the history and the chronicle. The last four regions are kept; they are built one at a time, and 503 means the line is full |
| GET | `/api/regions/{id}` | the same answer again |
| GET | `/api/regions/{id}/layers/{layer}` | PNG of `terrain`, `biome`, `temperature`, `precipitation`, `borders` (transparent but for the borders) or `farmland` (transparent but for the fields) |
| GET | `/api/regions/{id}/atlas?style=parchment\|ink\|hex&title=…&hexKm=…` | the region as a page for print, an SVG sized in mm. `hexKm` sets how far a hex of the hex page reaches from side to side; without it a round number is picked |
| GET | `/api/regions/{id}/hexkey?format=csv\|json\|md&hexKm=…` | the key to the region's hex page: a row for every numbered hex, with its middle, terrain, relief, fields, country, the flow of its river, road or track, bridge, settlement, sights, ruin and minority, and the same hazards, quarrel, trade, encounters and rumours as the world's key; `format=md` is the booklet of those |
| GET | `/api/regions/{id}/towns/{n}/plan` | the street plan of town `n` of the region's list of towns: its outline, walls and towers, blocks by district (each marked `old` inside the town of its founding era), streets, market, river and bridges, shore and piers, when it was founded, the people whose quarter it holds, and a line that says what kind of town it is |
| GET | `/api/regions/{id}/probe?x=…&y=…` | what lies at one pixel: height, water and depth, temperatures, rain, biome, discharge, ice, country, culture, people per km² |
| GET | `/api/regions/{id}/heightmap` | 16-bit PNG heightmap of the region, −12,000 m black, +12,000 m white |
| GET | `/api/regions/{id}/surface` | the region as the sky sees it, a 16-bit PNG scaled like the heightmap: the ground on land, a lake at the level of its water and the sea flat at 0 m. The app shapes the region's 3D view from it |

Layer responses are addressed by stage key and served `immutable`.
