# How a world is made

The pipeline stage by stage: what each one works out, what its settings do, and where it stops short of the real thing.

## Pipeline

| # | Stage | Reruns when you change |
| --- | --- | --- |
| 1 | supercontinent | seed, land % (unless the crust lock is set), cratons, roughness, tectonic level, planet radius |
| 2 | plates | block and plate counts, rift wiggle, slab speeds, the age sea floor sinks at |
| 3 | drift | steps, Myr per step, subduction/collision strength, erosion, snapshots, slab speeds, the age sea floor sinks at, hotspots, island height, the moment of the supercontinent cycle |
| 4 | surface | surface level, detail noise, coastline detail, the sketch and brush strokes, how many continents, their fragmentation, archipelagos and inland seas |
| 5 | sealevel | land % (or the sketch's) |
| 6 | climate1 | axial tilt, star strength, monsoon, day length, eccentricity, perihelion |
| 7 | erosion | iterations, K, m, talus angle, sea level change |
| 8 | climate | same as stage 6 |
| 9 | hydrology | river threshold, lake evaporation |
| 10 | biomes | the biome table |
| 11 | habitability | weights, coast bonus, plate hazard, lake water, reaches, regional mix; the curves file |
| 12 | resources | abundance |
| 13 | countries | country count, capital spread, wilderness, the barriers, reach across water, city count, city pull, cultures, culture barrier, natural borders, world population, road network, pull of resources, sea routes, the hand edits; with *History makes the map* on also the history's settings, the moons and the fantasy races (and whether they are the world's own) |
| 14 | nature | day length, moons, the first moon's month (hazards, ecosystems, tides and the calendar from the terrain, climate and rivers) |
| 15 | trade1 | (nothing of its own: the countries' goods and the road and sea network) |
| 16 | history | centuries, turmoil, disasters, history makes the map |
| 17 | faiths | first faiths, turmoil |
| 18 | chronicle | (nothing of its own: it words what the stages before it worked out) |
| 19 | trade | (nothing of its own: the same goods and network as stage 15, and the chronicle's diplomacy) |

The history reads the resources, nature and trade as well as the countries:
deposits are fought over, rich harbours found colonies, and a disaster where
the land is dangerous can bring a state down. The chronicle reads the
countries, nature, trade, history and faiths; it adds to the history and
changes none of it.

**The countries stage draws twice** while *History makes the map* is on,
which it is in a new world. Its first drawing is the map as the settings ask
for it. On that ground the stage plays the history itself, to an open ending,
and then draws the map again from the states left standing: see
[History](#history). The history stage that follows hands that same history
on and works nothing out again. This is why the stage's key then holds the
history's settings, the moons (the dangers of the land) and the fantasy races
(how each people bears itself), and why changing one of them draws the
countries again.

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

### Asking for the continents you want

The drift makes what its forces make. Five settings say what is wanted
of it directly, so a world with five continents and an inland sea is not a
matter of trying seeds. All are 0 by default, which leaves the world
exactly as the drift made it.

| Setting | What it does |
| --- | --- |
| Supercontinent cycle | Which moment of the drift the world is taken at: 0 its end, 1 when the continents lay **most scattered**, 2 when they had **gathered again** after that. The drift runs its whole length, the moment is picked from its snapshots, and the timeline ends there. How gathered the continents are is one number, `gathered` in the drift's statistics: 1 with all the land in one place, 0 with it spread evenly round the globe. A cycle wants time: *Steps* × *Myr per step* of 400 Myr or more |
| Continents | How many continents the world is to have, 1 to 12. A landmass too many is **joined** to its nearest neighbour by an isthmus, or, far out at sea, **drowned** to its heights, which stay as islands; a landmass too few is made by **parting** a great one with a seaway through its lowlands, which widens into gulfs here and there. A continent is a landmass of 5 million km² or more: Australia is one, Greenland an island |
| Fragmentation | 0 to 1: how far the lowlands are broken up by sounds and straits, leaving the heights between them as peninsulas and islands |
| Archipelagos | Chains of six to eleven islands raised along an arc in the open sea, well away from the continents and from each other |
| Inland seas | Deep basins sunk into the interiors of the largest continents, as far from any coast as the land allows: each a sea of its own, like the Caspian |

The shaping is done on the tectonic grid, on the drift's terrain, before
the surface adds its detail, so the coasts of a seaway are as ragged as any
other and the climate, the rivers and the countries all see the world as
shaped. *Land %* still holds: the sea is fitted again to what was sunk or
raised. The count of continents is checked on the finished surface, at the
sea level that fits it, and where a strait fell dry or a neck of land
drowned in the detail the shaping is done again (up to four times) with a
wider margin. The surface's statistics say what was done: `continents`,
`parted`, `joined`, `drowned`, `inlandSeas`, `archipelagos` and `sunk`
(cells of lowland the fragmentation sank). A seaway needs a landmass of
12 million km² to part, so a small world or one of little land may hold
fewer continents than asked for; the statistics say how many it has.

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
| ◆ Falls | Where a river of some size comes down 150 m or more within one cell. A cell is about 30 km, so these are stretches of falls and rapids, not a single drop: the [regional zoom](web-app.md#using-it) finds the falls themselves |
| ◆ Canyons | A large river lying 700 m or more under the ground beside it |
| ◆ Passes | The highest point of a road, where it climbs at least 400 m over high ground |
| ● Straits | The narrowest water between two named seas, up to 300 km wide |
| ● Deltas | The mouths of the six largest rivers that reach the sea |
| ● Lakes | The largest lake, the highest large lake and the largest salt lake |

## History

The History stage plays out how the countries of today came to be, forward
from the first states. Switch the
timeline to **History**: its stops are eras half a century apart, from the
first states to **Now**, the map of today. Each era
shows the states of the time in their colours, with their names and a ring at
each seat, and the key counts them and names the largest and the empires.
Under the scrubber the era's events are listed: who rose, spread, conquered,
broke away, founded an empire, fell apart, pushed into the wild or left it. Click a line and the view turns to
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
| History makes the map | On by default. The countries of today are the states the history ends with, on the land it left them. Off draws today's map first and fits the history to it, as older worlds did |

**Which comes first.** With *History makes the map* on, nothing about today
is laid down before the first state rises. The states settle, conquer, break
apart and gather as the rules below have them, to the last era, and whoever
holds land then is a country of today:

- **The ending is open.** An old state may have swallowed its neighbours, an
  empire may still stand, and a country that looked sure to last may be a
  ruin. The seat a state ended in is its capital.
- **The count is aimed for, not fixed.** *Countries* says about how many
  there are. While the map holds more states than that, conquest is likelier
  and breaking away rarer; with fewer it is the other way round. The default
  world asks for 40 and ends with 30.
- **The map is drawn again.** Land no state held at the end goes to the state
  with the most land beside it. People, roads, ports, deposits and the facts
  of each country are then worked out on the new borders. The towns, the
  peoples, their languages and every name are those of the first drawing, so
  the history and the map call each place the same.
- **Borders run where borders would.** A province is the land its town
  reaches first, spreading as a capital does, so it ends on a crest, a great
  river or the edge of a people, and a border the history draws between two
  towns follows the ground.
- **The races take part.** With *Fantasy races* on, each people bears itself
  in its own way: see [Peoples](#peoples-wealth-moons-and-the-chronicle).

Two things follow that are worth knowing. **Hand edits** are made on the
first drawing: a capital you moved or a country you repainted is where the
history starts from, not where it has to end, so the map of today may differ
from your edit. Turn the switch off to keep an edit exactly. And a
`.planet`, a `.world` or a recipe saved before this switch existed opens
with it off, on the map it was saved with. A shared link or a recent world
from before carries only the settings that differed from the defaults, so
it opens with the switch on: turn it off for the old map.

With the switch off, the rest of this section is as it always was: the map
of today is drawn first, and the *Destiny* rule below brings the history to
it.

**How it is written.** The land is cut into provinces: each town of today with
the land of its country nearest to it. The history is played forward, an era
at a time, and three things move the map:

- **Settling.** Land is settled outward from the cradle of each culture, along
  the land and the sea routes, and is full after six-tenths of the eras. When
  a province opens, a state beside it spreads into it (its own people before
  strangers) or, about one time in five, a state of its own rises there.
- **Strife.** Each era, the more often the higher the turmoil, a state
  conquers a weaker neighbour whole, a far part of a state breaks away, a
  state brings two to four neighbours under it and founds an empire, and an
  empire or an overgrown state falls apart into the towns that were its
  strongest. No state grows past a quarter of the land by conquest and no
  empire is founded larger than 22%, and a state takes part in one change an
  era.
- **Destiny** (only with *History makes the map* off). Only the ending is fixed. Before the first state rises, every
  province is given the era in which it passes for good to the country that
  holds it today: its capital first, the land farther from it later, and the
  borders of today are reached somewhere between a third of the way from the
  country's rise to the present and the present itself. Until that era the
  province is anyone's. So a country may rise late, breaking away from the
  state that held its capital or coming out of the fall of an empire; it may
  hold land that is another's now, and lose its own for a while. When the era
  comes the land changes hands, and the event says how: the country took the
  town in war, conquered the state that held it, or rose there. About a third
  of the countries (fewer the higher the turmoil) stand from the day their
  land is settled; the others rise at any time since, and a country never
  ends once it has risen.

At a turmoil of 0 every province goes to its country the moment it is settled,
and the states only rise and grow.

**The marches.** States of the past also reach into what is wilderness today.
The land no country holds now, where people can live at all and within some
400 km of a country, is cut into *marches* about the size of a province. A
state with land beside a march may push into it, keep an outpost there for a
century or more and give it up again: the era's layer draws the march in the
state's colour, the events tell of the push and of the retreat (*left*), and
the outpost is a ruin of today. A march is held once and by no one at the
present.

**What else moves it.** Three more things are worked into the same eras:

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
  disaster may bring a conquest, a lost town, a breakaway or a collapse on
  the state whose town it struck.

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
that era's states, on the provinces and on the marches they hold. `marches`
lists the marches some state held (name, place, area and the eras it was
held in), each era has `marches`, the polity holding each, beside `owner`
for the provinces, and the stats count the `marches` and the countries
`risen` after the first era.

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

**Eclipses.** Each moon's round is tilted a few degrees (5°, 9° and 3°)
against the plane the planet goes round its star in, and the two places
where it crosses that plane drift backward round the sky in some years
(18.6, 11.3 and 6.7). So most new and full moons pass the line through
planet and star by, and now and then one falls on it: at a new moon the moon
covers the star and its shadow crosses the day side from west to east, at a
full moon the moon goes into the planet's shadow and turns a dull red.
Eclipses therefore come in seasons about half a year apart, some 2.4 of the
star and 1.5 of the moon a year under a moon like Earth's. How far out a
moon stands follows from how long it takes to go round, and its size from
its weight, both as for a planet like Earth; its distance swings by a
twentieth over a round, so a moon like Earth's covers the star whole when it
is near (a **total** eclipse) and leaves a ring of it when it is far (an
**annular** one), and where only the half shadow reaches the planet the
eclipse is **partial**. A moon that goes round in a few days stands so near
that it eclipses at almost every round. The key of the **Tides** layer says
how many eclipses a year the sky brings, under the calendar. With **Night** on, the ring-and-disc button
on the clock tells the next eclipse and sets the clock to its middle,
turning the view to where it is seen; it glows while one is under way. The
shadow darkens the ground it lies on, the readout says how much of the
star's width the moon covers at the pointer or how deep a moon that is up
there stands in the planet's shadow, and the darkened moon is drawn red.

**Warm afternoons, cold nights.** The climate knows how far a day swings
from the cold before dawn to the warm afternoon: widely in dry air far from
the sea and in thin mountain air, little in wet air, on a coast and near the
poles, and hardly at all at sea. The **Daily swing** layer draws it, the
readout gives it at a point as an afternoon and a night about the mean (and,
with Night on, the temperature at the hour of the clock), and the climate
chart shades a band from each month's nights to its afternoons: a dry month
swings more than a wet one.

**Beasts and plants.** A finished world has a bestiary. It is not a stage
either: it is read off the biomes, the terrain, the final climate and the
map of countries when it is first asked for. The land is parted into
*realms*: a landmass that holds three hundredths of the world's land or more
is one, a great one is parted into up to five by land distance, and small
islands belong to the realm nearest across the water; the seas north and
south of the equator are two more. Every biome is a *habitat* by its name
(so a table of your own keeps working), and the seas are warm shallows, cool
coasts, ice-bound or open by their temperature. For each habitat a realm
holds enough of, it draws four to eight animals and two to four plants (the
more, the more of the realm the habitat covers; see **Kinds per place**
below) from some three hundred forms (an antelope, a wolf, a pine, a reed) that fit the
habitat and how warm it is there, and gives each a look of its own: the
grey antelope here, the twin-horned one there. A look is never used twice,
so when a form runs out of looks one kind ranges over several realms. A
kind is named by the people with the most land in its range, in their
language and after what it looks like: *red horn*, *great wing*. The
**Beasts and plants** layer draws the realms, and the kinds turn up in the
readout, on the country cards, in the encounter tables of the hex key and
in the gazetteer.

**Monsters.** Unless the **Monsters** switch (under Countries) is off, the
bestiary also has the things out of tales and the beasts grown past all
reason: dragons, wyverns and lindworms, griffins and unicorns, trolls,
ogres and hags, the walking dead, krakens and sea serpents, spiders the
size of a cart. They come from a catalogue of their own, some two hundred
forms in about seven hundred possible kinds, and are drawn like the beasts
(by habitat, by warmth, a look to a realm, named in the local language)
but after them and from a draw of their own, so a world's beasts and
plants are the same with monsters and without. Every habitat of a realm
has two to six monsters, by how much of the realm it covers. A monster
has a rumour told of it at the inns and is met in the encounter tables,
and the gazetteer gives the monsters a chapter of their own. All of them
are folklore or made up for this.

**What people did to them.** The bestiary also reads the people, and the
history where there is one:

- *Hunted out.* A land beast, bird or reptile that is a nuisance or worse
  is gone from the most crowded country and from the ground around every
  town, the further the larger the town. The readout and the card say
  *Hunted out* there, the encounter tables no longer meet it, and the
  gazetteer says where it is gone from.
- *Herds and crops.* Every people keeps beasts and sows plants: cattle,
  sheep, horses, camels, reindeer; wheat, rice, millet, vines, dates. The
  homeland of a language family tames what suits its land. A culture that
  branched off keeps what its parent kept where its own land suits it,
  under the old name, and tames what it lacks from the ground it came to.
  So kin peoples herd the same beasts under names that are still alike, and
  the card, the readout and the gazetteer say who first kept each.
- *Finer in a region.* A regional zoom places the kinds by its own ground:
  a hex of mountain has the mountain's beasts though the world's grid shows
  the valley, and what is hunted out around a town is left out of its hexes.

**Lairs.** The monsters that are a danger to people have lairs: a wild
place in their country, named in the local language (a crag, a fen, a
barrow), or a town the history lost, which the monster moved into. Each has
a tale, and where the history knows of it the tale does too: the disaster
that emptied the town, the mine that ran out. A lair is marked ※ with the
**Sights** switch on the planet and in a region, Find finds it by the place
or by the monster, the card and the readout name the lairs near by, the hex
key and its rumours tell of them, the gazetteer has a **Lairs** chapter and
`/api/regions/{id}/lairs` lists those of a region. With **Monsters** off
there are none. With *History makes the map* off, a lair is told with the
history only once the history stage has run.

**Kinds per place.** How many kinds a habitat of a realm has is the
**Kinds per place** setting (under Countries), from 0.5 to 4. At 1 a
habitat has two to four animals, one or two plants and one to three
monsters; the setting multiplies that, and a new world has 2. More kinds to
a place means more kinds in the world, until a form runs out of looks and
its kinds range over several realms. One dangerous beast is drawn to every
four while there are others to choose. Like the **Monsters** switch it is
read by no stage and generates nothing again.

**Peoples.** Unless the **Fantasy races** switch (under Countries) is off,
not every culture is human. Besides humans there are thirteen races:
elves, dwarves, orcs, halflings, goblins, gnomes, giants, lizardfolk,
centaurs, catfolk, birdfolk, minotaurs and fauns. About half the cultures
stay human, and the rest are shared out by the land each culture lives on:
the mountains go to the dwarves, the old woods to the elves, the marshes
to the lizardfolk, the grass to the centaurs. A race has one culture
unless the world has more cultures than races to go round, and a culture
that branched from another is often of its race. A world with one culture
is human. A race changes what a people is called and what is said of it
(its build, how long it lives, what it lives in), and three more things:

- *Its part in the history.* With *History makes the map* on, each race
  bears itself in its own way. Orcs, centaurs, goblins and minotaurs go to
  war readily; halflings, gnomes, fauns and elves seldom. The land of
  dwarves, giants and elves is hard to take, so a dwarven hold keeps its
  mountain border through centuries that redraw the plains. A state takes
  the land of its own race before a stranger's, and the chronicle words a
  conquest by who made it: orcs *overran*, centaurs *rode down*, giants
  *broke*. The switch is then part of the countries stage's key, and
  turning it on or off draws the countries again.
- *Its towns.* A street plan follows the people of the town. Elves and
  fauns build no wall and leave the old trees standing among the houses;
  dwarves wall every hold in stone and cut halls into the higher ground;
  orcs and lizardfolk build palisades and keep camps and pens inside them;
  halflings and gnomes have gardens where another town has its poor
  streets; goblins and minotaurs have a warren. The keep and the temples
  are named after the people (*The Deep Hall*, *Glade*), and the plan says
  what kind of town it is. In a region, elves and fauns do not clear their
  woods for fields.
- *Mixed countries.* The land of a people does not end at a border. A
  country counts its people by the culture of the ground they live on, and
  where a second race is a tenth of them or more the card and the
  gazetteer give the shares: *Halflings 58%, catfolk 42%*.

With *History makes the map* off, the map, the history and the languages
are worked out the same for every race, and the switch generates nothing
again.

**Peoples of its own.** The thirteen races are the same in every world: an
elf is an elf. With **Peoples of its own** on (under Countries, off by
default, and needing *Fantasy races*), the cultures that are not human are
of races made for this world alone. Ten are made from the seed, one for
each kind of country a people can have arisen in: the high mountains, the
old forests, the open steppe, the hot deserts, the marshes and river
mouths, the rainforest, the cold north, the dry hills, the savanna and the
green lowlands. Each is put together part by part:

- a **stock**: furred, scaled, feathered, damp-skinned, plated or
  thick-hided. The damp-skinned arise only by water, and the cold seldom
  makes a people that cannot keep itself warm;
- a **size** from knee-high to half as tall again as a human, a build, a
  colour its country gave it, what marks its head, and sometimes limbs a
  human has not: four arms, a balancing tail, a second thumb;
- the **sense** it leans on and what it **eats**;
- two **adaptations** its country asked of the body: a deep chest for thin
  air, webbed hands, ten days without water, a month's sleep in the dark
  of winter;
- a **span of life** that grows with its size and its stock, from 25 to
  400 years, and a way of **breeding** that follows from both: spawn in
  still water, a clutch brooded by the household, a single egg never left
  alone, litters, or one child at long intervals for the long-lived;
- what it **lives in**, what the others **know it for**, and a name of two
  or three syllables that no people of the tales bears.

The made races are shared out among the cultures exactly as the others
are, by the land each culture lives on, so the people of the marshes of
one world are not those of another and both live in marshes. Everything a
race bears on holds for them: how readily they go to war follows from what
they eat and how large they are, how hard their land is to take from the
country that made them, their towns are laid out after the people of the
tales whose country is most like theirs under names of their own (*The
Deep Well*, *Still Pool*), and those of the forests leave their woods
standing. Their key carries the world's seed (`kin…-3`), so a race is
found by its key alone. Where the history makes the map the setting is
part of the countries stage's key, as *Fantasy races* is.

**What is in a town.** Every town has named houses and a few people worth
knowing: inns and taverns, shops and workshops, temples and shrines, and
its ruler, the captain of its watch, its priest, a guild master, a fence,
a scholar. They are drawn from the seed and from what the world knows of
the town (its size, its wealth, its harbour, what its market trades in
most, its faith and its people), not from the lie of its streets, so they
are the same wherever they are told: numbered on the street plan, written
into the tabletop pack as a page for each town, and listed for every
capital in the gazetteer. People are named in the language of the town.

**Writing.** Each language family has a script of its own, and the peoples
who speak its languages all write in it. A script has a sign for each
letter, drawn in one of five styles: runes of a few straight strokes, a
rounded hand, square seal signs, strokes notched across a stem, or signs
hung from a line. Some run right to left. The card shows a country's name
in its script, a flag can carry it, an atlas page can letter its countries
and towns in it, and the gazetteer has a **Writing** chapter. The signs
stand for the letters of the name as it is spelt in the Latin alphabet; a
script is a way of drawing a name, not a writing system with a grammar.

**The night sky.** The world has one sky of 720 stars, with a pale band
across it. Each language family joins the brighter stars into figures of
its own, by what stands high over its homeland, and each of its peoples
names them in its own words: *the silver mountain*, *the far ford*. The
figures the star passes through in a year are its road. A people that can
see one steers by the star nearest the pole. The sky chart draws all this
for any town, day and hour: the stars that are up, the figures and their
names, the star's road and the moons at their phases. The gazetteer has a
chapter on it. The stars are a fixed catalogue drawn from the seed, not
worked out from anything in the world.

**The weather of a day.** The clock's day has weather everywhere. It is not
a stage and nothing is stored: any day at any place is worked out when it is
asked for, from the seed, the twelve months of the final climate, the daily
swing and the winds. Fields of noise drift with the season's wind and are
made anew every few days: one says where the rain systems are, one how the
day's warmth departs from the month's, two how the wind blows about its mean,
one where fog lies. A month that is wet has many wet days and a dry one few,
and what falls on a wet day is drawn so that a year adds up to the climate's
rain; a wet day swings less than a clear one; rain falls as snow in the cold;
the wind rises in a rain system and gales follow. Great storms form over warm
seas where the nature stage marks cyclones. The **Weather of the day** layer
draws it, the readout gives the week to come, a measured journey is followed
through it day by day, and the hex key rolls a die on it for each season.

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

## Lore

The history says what happened and the chronicle what is left of it. The
lore says what it meant. It is no stage: the `lore` package reads it off the
history, the faiths, the chronicle and the trade when it is first asked
for, and the same world always has the same. The web app shows it in the
**Codex** (the book button beside the tools) and on each country's card,
the gazetteer has a chapter for each of its subjects, and the API serves it
at `/api/stages/{key}/lore`.

### Cause and effect

Every event of the past is asked what it came of. The events are those of
the history (wars, conquests, partings, collapses, unions, colonies, mines,
marches given up), its disasters and the founding and parting of the
faiths: together the *moments*. A cause is an earlier moment, no more than
eight eras back, or the way things stood:

| A moment | May have come of |
| --- | --- |
| A war or a conquest | land the other took before; a breakaway the taker never accepted; a calamity that left the other weak; a campaign begun before; a mine opened in the other's land; famine at home; a faith the two no longer shared; a state only just come out of a collapse |
| A state breaks away | land that was another's until its ruler took it; a calamity; a lost war; a ruler grown too fast; the death of a ruler; people of another language or another faith than the court |
| An empire falls apart | a calamity; a defeat; having been put together by force; conquests it could not rule; a schism; the death of its ruler |
| States unite | a neighbour that was taking land all round; a calamity; being one people |
| A state rises | land another gave up, or the wreck of an empire, near by; a new mine |
| Land is settled, a colony founded | a defeat at home; colonies that paid; a people outgrowing its land |
| A march is given up | a calamity; a defeat |
| A faith is founded | a calamity; a defeat; a young state wanting a teaching of its own |
| A faith parts | a state that won its freedom; a war; a calamity read as a judgment |
| A famine or a plague | the war before it |

A moment keeps its two weightiest causes, and each cause says why in a
sentence. What came of a moment is the same link read the other way, so the
moments are a web: `causes` and `effects` on each, in
`/api/stages/{key}/lore/data`.

A **saga** is a line through that web, each moment come of the one before:
the weightiest lines are told, at most 40, none shorter than three moments
and no two sharing more than a third. A saga has a title (*The breaking of
Zummar*, *The wars of Tel and Osk*, *How Flis won free*), its telling, and
its legacy: whether the heirs of its states are rivals or allies today, or
which country its lost court now lies in.

### Figures

The people the past is remembered by, each with a **nature** (two
traits), something they **wanted**, their **ties**, what they **did** and
what is **left** of it.

| Kind | Who | Ties and legacy |
|---|---|---|
| **Rulers** | Every ruler with a byname or two deeds to the reign, and everyone who rules a country today (the 140 weightiest, and today's rulers besides). | The ruler before of the same house is a parent where that reign was fifteen years or longer and a brother or sister where it was shorter; a child is born at least seventeen years after the parent. A spouse comes from a house ruling elsewhere at the time. The legacy is the state founded, the land still held, the realm lost, or the house that began with the reign and how many rulers it gave. |
| **Commanders** | One to a state and a generation of its wars, for the fifty hardest-fought. | Served the ruler the war's own telling names, and three in ten are that ruler's brother or sister. One whose state had lost to the same foe within 120 years fought to pay it back. |
| **Explorers** | One to each colony planted over the sea. | The town nearest the landing is what came of it, with its size today and whose it is now. |
| **Inventors** | The one the technology credits with each first step, for the forty arts most widely held. | The ruler who pensioned or ignored them; how many countries have the art today. |
| **Religious leaders** | The founder and the reformers of every faith. | The ruler who heard or banished them; the followers of the faith today. |

Ties to someone who is a figure too carry that figure's id, so the kin of
a house can be followed from one to the next.

### Politics

The history names every ruler and house of every state. The lore reads
that list, and what else the world knows of a country, for how it is ruled:

| Kind | When |
| --- | --- |
| Empire | a state that rose by bringing others under it |
| Tribal confederation | rulers who are chosen and titled Elder, or a thinly peopled country with hardly a town |
| Merchant state | rulers who are chosen, in a country its trade has made rich |
| Theocracy | a country that holds a holy place of the faith most of its people follow: its chosen ruler is picked by the keepers of the faith, its crowned one is the faith's head |
| Republic | rulers who are chosen, otherwise |
| Monarchy | the rest, called after the ruler's title: a kingdom, a principality, a duchy, a lordship |

How the rule passes is read off the list too: where a third of the rulers
were women the eldest child inherits, where some were sons go before
daughters, where none were only sons do.

The **dynasties** of a state are the runs of rulers of one house, each
with its founder, its last ruler and how it ended. Every change of house
was a **disputed succession**: an overthrow where the last ruler had
reigned six years or less, and else a house that died out, with a cousin
who fought the claim and lost. A reign of three years or less ends in a
regency, a suspected poisoning or a forced abdication one time in three,
and a chosen ruler who held office briefly leaves a fought election. Where
a province broke away in the same years, the dispute says so.

The **factions** of a country are the powers the world gives it, each as
strong as what stands behind it: the court (stronger the longer its house
has ruled), the legitimists of a house that fell within 150 years, the
harbour guilds or the caravan masters (as strong as the country is rich),
the temple (as strong as the faith's share of the people, more with a holy
place), the lords of the marches (where it has rivals, wanting war where
it claims land), a people of another language, the grain lords or the mine
owners. The four strongest are kept, each with a leader and what it wants,
and one holds the state. Who presses whom is the country's power
struggle, and how firmly it stands (*settled*, *uneasy* or *on the edge*)
comes of how lately its house changed, the disputes of the last century,
how near its strongest rival faction is, and its wealth.

### Diplomacy

The chronicle scores every pair of neighbours, from sworn enemies to the
closest of allies, and says why: shared speech and faith, trade, land one
took from the other, claims, a common foe. The lore turns the scores into
what states make of them.

| Treaty | Between | Says |
|---|---|---|
| **Vassalage** | A friendly neighbour with under a third of the other's people, which came out of it, depends on it for a good, or is of one people with it and has a rival at its door. A state has one overlord at most. | The tribute, paid in what the vassal sells most of. |
| **Alliance** | Allies. | Sealed by a marriage where both are ruled by houses; aimed at the largest rival the two share, unnamed. |
| **Defensive pact** | Friends with a rival in common. | Whom it is against. |
| **Trade agreement** | A country and its best customer, where it is among that country's three best too and they are not at odds. | Which good goes each way. |
| **Truce** | Rivals who fought within 150 years. | Its term, and that both are rearming. |

Every treaty has a name, is dated after both parties were founded and
after the last war between them, and gives the chronicle's reasons. Most
say **what may break it**: a claim the alliance is silent on, different
faiths, the same strategic good sold in the same markets, a vassal
unsteady at home, a dependence the seller uses at every renewal. Allies
who once fought are said to have an alliance younger than the grudge.

**Rivalries** list their causes: the land or mine one claims from the
other, how often they have fought and when last, a schism or rival
faiths, one having broken away from the other, and a strategic good both
sell to the same buyers. **Leagues** are the chronicle's blocs with what
holds each together: fear of a named country, one faith, kinship of
speech, or trade. Each country has a **posture**: a great power with
vassals, a vassal, aligned, at peace, wary, alone or surrounded.

### Religion and myth

The faiths stage says where each faith began and which province followed
which in every era. The lore gives each what a faith has.

- **Gods.** How many is read off the name the faith goes by: a *Way* is a
  teaching without gods and honours two powers, a *Light* has two powers,
  the light and the dark, a *Faith* or a *Rite* has four to six gods, and
  the rest have one. Which powers they are is read off the land of the
  people it began among: a sea goddess on a coast, a smith in the
  mountains, a winter crone in the cold, a walker of the trackless places
  in the desert. Each is named in that people's language, and the name
  says something: *Thaglem*, "deep mother".
- **How the world began.** A tale of that same land: the sea and a
  sleeper under it, a first furrow, a first tree, a spring in the sand,
  ice over a fire. A monster of the country may have been there first.
- **A founder**, **books** (a *true word*, and for a faith older than five
  centuries an *old law*), **rites** kept in named months of that people's
  calendar, the pilgrimage along the chronicle's pilgrim road, and one or
  two **prophecies** about what troubles it today: a holy city lost to
  another faith, a mountain of fire, the sea.
- **Holy places** are the chronicle's, each with what is told of it.

A faith that **parted** from another keeps its gods, its tale and its
books and changes what it makes of them, by its name: a *Reformed* faith
threw out the images and the tithe, a *Free* one has no priests, one *of*
a state makes the ruler its head, and one named for a direction raises
another god above the rest. It has a reformer and a book of its own.

**What happened to it** is read off the map of every era. A town that
changed its faith in the years a state of that faith took it was won by
the sword: a *conquest* for the one faith and a *persecution* for the
other. Two or more towns that changed with no change of ruler were won by
preaching, a *mission*. The first time a faith is held among another
people is an *exchange*, and it takes something from them. A faith that
held six provinces and lost a quarter of them within six eras has a
*reformation*, with the reformer named. Each country's card says what its
faith holds, and how those of other faiths fare: left alone, watched where
the temple holds the state, taxed and barred in a theocracy.

### Races

In a world with other peoples than humans, a chapter tells each race where
the world has put it. What a race is comes from the `folk` package: its
body, its span of life, what it lives in and is known for, and for a race
made for the world its senses, its food, how it breeds and what its
country made of it. The lore adds its place:

- **Its peoples** and the ground each lives on, and how much of that
  ground is country of the kind the race is at home in: a race that has
  *kept to its own ground*, one that has *spread beyond* it, and one that
  lives *far from where its kind belongs*.
- **Who carried the blood where.** A culture that branched from another of
  its race is a branch that went a named way and distance; one whose
  parent is of another race took its speech from its neighbours and kept
  its own kind.
- **Its countries**: those most of whose people are of the race, and those
  where it is a tenth or more under another.
- **Who ruled it**, where the states of another race held its towns for a
  fifth of its past or more, and **the greatest state of its making**,
  with when it stood at its height and whether it stands today.

A country most of whose people are not human, or a tenth of them, is told
so on its card.

### Cultures

A culture is a language and the land it is spoken on. The lore gives each
a way of life, read off that land and off what the world already knows of
the people.

| | Read off |
|---|---|
| **Dress** | The cloth is what their herds and fields give (wool, linen, cotton, hemp, felt, hides), the cut what the weather asks: hooded and layered in the cold, loose robes in the desert, a single wrap in the heat. |
| **Houses** | What is to hand: timber halls in the woods, mud brick in the dry lands, turf and stone in the cold, dry stone on terraces in the mountains, stilts in the wetlands; grander with each step of engineering. A people of another race keeps to its own kind of home. |
| **Table** | The staple is the grain or root they grow, under the name they give it; milk and meat come from their herds, fish from the sea, game from the hunt. The drink is one of those they have the makings of: wine, beer, mead, rice wine, fermented milk, cider, spirit. |
| **Feasts** | The turn of the year; a feast of their past (the day their country broke away, a night of lamps for their worst disaster, the day their empire fell); and one of what they live by (the drive to the summer grass, harvest home, the first catch). Each has a name in their language and a month of their calendar. |
| **Customs** | Hospitality on hard ground, blood-price among peoples whose states fought most, boat lore on the coast, the binding of bargains where trade is rich, and how a house is inherited. |
| **Rank** | How their largest country is ruled: kindreds, guilds, keepers of the faith, citizens, conquerors, or nobles and freeholders. |
| **The dead** | What the ground allows: pyres in the woods, rock tombs in the desert, cairns where it cannot be dug, the birds in the mountains, the sea on the coast. |
| **Arts** | Carving, weaving, pottery or metalwork by what they have to make it of; their instruments; and the long song of a saga they were part of. |

A people ruled for a fifth of its past or more by the states of another
has borrowed something from it, and the chapter says what.

### Economies

The trade stage says what every country sells and buys and how rich it
is. The lore turns that into what the country lives by.

- **Sectors.** Its working people are shared out over the fields, the
  herds, the sea, the mines, the forest, the workshops and trade: by its
  share of the world's good soil and deposits for each head of its people,
  the open and wooded ground it has, its coast, what it sells abroad, its
  steps in metallurgy and engineering, the size of its capital, and the
  trade that passes through it. Its **kind** is the sector it has more of
  than other countries do, so a country can be a mining country with most
  of its people still on the land.
- **Labour** is by its government and its leading sector: tenants of great
  houses, tribute of provinces, smallholders, guilds, temple estates or
  kindreds; shared boats, ruler's forests, free miners or convicts.
- **What it makes**, and of whose materials: ironwork (steel with coal and
  the art for it) of its own ore or of ore bought from a named country,
  ships of its own or bought timber, cloth of what its people keep, wine,
  salt fish.
- **Shortages.** A good its own land gives too little of for its people,
  and trade does not make up: how many parts in ten of its need it has,
  and what that means.
- **Dependencies.** A good it buys half or more of from one country, and
  the danger in it where that country is a rival or on poor terms.
- **Prosperity** is its place in the order of wealth, with what helps a
  rich country or holds a poor one back, and whether its people have grown
  or shrunk over three centuries.

The chapter opens with the **trade in each good**: who sells and who buys
it, whether one or two countries hold half the market, which sellers
undersell each other in the same country's markets (and whether they are
rivals in more than trade), and the mines, coalfields and saltworks two
countries claim. Ore, coal and salt are marked as strategic.

### Towns

The history says when every town was founded and how many lived in it in
each era, the chronicle who held it and what befell it, and trade what
passes through. The lore makes a place of each.

- **Role**: capital, holy city, trading port (a port the trade passes
  through), mining town (on a rich deposit), fortress town (on a border
  with a rival or a neighbour on poor terms), crossroads, fishing port,
  market town or farming town. **Size** is the town's place among the
  towns of its own world, from small town to great city.
- **Style** is the ground it stands on: timber in the woods, mud brick in
  the dry lands, turf and stone in the cold, stone stepped up a slope in
  the mountains, piles and boardwalks in the wetlands; dressed stone and
  paved streets in a city whose country has the engineering. A people of
  another speech that held it two centuries or more left the old quarter
  in its own manner.
- **Quarters**, each named in the town's language: the old market, the
  court quarter of a capital with its ruler, the precinct of a holy city,
  the harbour, the smelters' quarter with its deposit, the strangers'
  quarter of its country's best customer, the quarter of a minority that
  lives near, the sprawl outside the walls, or the emptied quarter of a
  town that has shrunk.
- **Landmarks**: the empty hall of a state now gone that had its seat
  there, the temple of a god of the faith the town follows, the mark its
  disaster left (a flood stone, plague pits, a leaning tower), a harbour
  light, an aqueduct, the hall of the good it trades in.
- **Defences**: by its country's engineering and its ground, with a
  harbour chain for a port, a garrison where the border is watched, and
  how often it has changed hands.
- **Founding and growth**: when, under which state, and why there (a
  landing place, diggings, a well, a mountain road, a crossing); what its
  name means; how many it held half way through its life, at its largest
  and today; and what it grew on.

The chapter tells the 120 towns with most to say for themselves, and each
country's card its three chief towns.

### Technology

Six arts are followed through the eras, state by state: agriculture,
metallurgy, navigation, medicine, engineering and warfare, each a ladder
of six or seven steps (from *the hoe and the seed plot* to *the seed
drill*, from *worked stone and native copper* to *crucible steel*).

A step is **made** somewhere first, by a state with the reason and the
means. A large state makes more; beyond that:

| Art | Made sooner | Held back |
| --- | --- | --- |
| Agriculture | after a famine; by a people that is growing | |
| Metallurgy | with ore in the ground; at a new mine | without ore (to a seventh); past steel without coal |
| Navigation | with much of the land on the coast; with colonies to reach | not at all without a coast |
| Medicine | after a plague | |
| Engineering | in the rebuilding after an earthquake, a flood, a storm or an eruption | more than a step ahead of its farming |
| Warfare | in years of war | more than a step ahead of its smiths |

A step no one in the world has made also waits for its time: at least
three centuries after the one before, so the ladder is spread over the
history. A history too short for the whole ladder begins part of the way
up it: the earlier steps were made before the histories begin. Whoever
makes a step first is named, with the state, its seat and the reason.

From there a step **travels**, one state at a time: over a border, by sea
between two states with a coast no more than 3,500 km apart (once one of
them can sail), among kin who speak one language, with a conquest (the
conqueror takes what the conquered knew), and in defeat (the beaten learn
war from the winner). A state that breaks away keeps what its parent knew,
an empire has what its members brought, and the heirs of an empire that
fell apart may lose a step of navigation, medicine or engineering. So no
two countries know the same: each has its six steps and how it came by
each, and is said to be ahead in one art or behind in another when it
stands most of a step from the mean.

### Living things

The bestiary says which kinds live where and what people call them. Its
study, `wildlife.Study`, reads them as living things, and the lore tells
it in two chapters.

**Biology.** Every kind has a body and a weight (a table for the forms
whose weight is far from the common one for a beast, a bird or a fish; a
*great* kind is heavier and a *little* one lighter), a colour (its look,
or the colour of its ground), a **guild** (grazer, browser, fruit-eater,
seed-eater, nectar-feeder, insect-eater, fish-eater, predator, omnivore,
scavenger, filter-feeder, parasite, decomposer or plant), a way of living
(herds, packs with a range, solitary hunters with a range that grows with
their weight, flocks, shoals, colonies), a way of breeding (months of
gestation and size of litter from its weight, clutches, spawn), a
lifespan that grows with its weight, senses, and one or two
**adaptations** to its habitat and to how warm its country is.

**Strange life.** The beasts of the bestiary are shapes a reader knows.
*Strange life* (Countries, off by default) adds kinds no list foresaw:
sixty forms are put together for each world from a way of making a living
(grazer, stalker, digger, glider, wader, drifter and eight more), a way of
moving, a covering and a mark that sets the form apart (a sail of skin on
the back, forward tusks, a glowing patch), with a weight, a way of
breeding and a use to people of their own. At 1 about two are settled in
each sort of country of each realm. They are drawn last and from their
own stream, so every other kind is the same with them and without, and
each is named in the local language like any other beast.

**Descent.** The kinds of one form are one **clade**: where they live in
one realm they came of one stock a few million years ago and parted as
each took to its own ground; across realms the ancestor is older the more
realms it spans, and its descendants walked, flew, swam, rafted or came
as seed by what they are. A kind that lives in several realms has a
**regional race** in each: larger and paler toward the poles, smaller and
darker toward the equator, a dwarf or a giant on an island. A kind of
four countries or more has a marginal race at the edge of its range.

**Journeys.** Fish that run up the rivers to spawn; whales, turtles and
sea birds between a feeding realm and a warmer one, with the distance;
birds of the high latitudes that winter in the warmest realm of their
own; and the herds of the tundra, savanna, mountains and steppe.

**Dyings.** One or two great dyings in deep time, with how many of
today's lines are older; a lost giant for each land realm, killed by the
first ships' animals on an island, by hunting and burning where the
history has towns (dated before the first of them), by the end of the ice
in the high latitudes or by a drying climate elsewhere; and every living
kind hunted out of countries it lived in.

**Food webs.** In each sort of country of each realm a hunter takes up to
three animals it can master (heavier ones for a pack), insect-eaters take
insects and fish-eaters fish, grazers and browsers eat the plants there,
a scavenger follows the heaviest hunter, a parasite lives on the largest
beast, kinds of one guild near in weight **compete**, and there are
**symbioses**: nectar-feeders with the plants they pollinate, fruit-eaters
with the trees they plant, a small bird on a great grazer's back. A
hunter nothing hunts is at the top of its web. The ecology chapter gives
each realm's web as chains ("the sage feeds the hare, which feeds the
…"), and each kind's entry says what it eats and what eats it.

### Monsters and folklore

With monsters on, each kind of monster is told as the people who live
beside it know it.

- **Ground and numbers.** How much country each holds, what marks its
  bounds, how it keeps them, and how many the range can hold: one, a
  handful known by name, rare, or uncommon.
- **Among the beasts.** A dangerous monster is a hunter in the food web of
  its country and takes named beasts; nothing takes most of them. A
  harmless one hunts no one.
- **Weakness.** The smoke of a plant of its own realm, the call of a bird
  of its realm, or what suits its ground: fire and salt in the cold,
  running water and noon in the dry lands, oil on the water and shallows
  at sea, cold iron and its own reflection elsewhere.
- **Taming.** A harmless one is kept, a nuisance reared to one keeper, a
  dangerous one was mastered once by a named ruler or commander of its
  country, and a deadly one never: a named figure lost a company trying.
- **The hunt.** By the people who named it, in a month of their calendar,
  by a company sworn for the one hunt and named in their language, with
  what the first blood takes.
- **In the faith.** What the faith leading in its first country makes of
  it: a creature of what unmakes, the hound of a named god, under a god's
  hand, or, where that faith's tale of the beginning names it, older than
  the gods.
- **Legends.** The tale of each of its lairs, with the worst disaster the
  chronicle has within 350 km laid to it, and what a named ruler or
  commander of the lair's country did about it.

## Not built yet

From the plan's "extras" milestone: rifts that open mid-simulation. Ice
sheets lower the sea only with *Ice lowers the sea* on, since land % is a
setting. Ice sheets are placed from the
climate of bare ground and do not feed back into it: an ice sheet's own
height and brightness are stood in for by a fixed margin, not computed.

Smaller gaps: the beasts and plants are drawn from a fixed list of forms
unless *Strange life* is on, and live wherever their habitat is in their
realm, less where people have hunted them out: what is hunted out is read
off the people of today, not followed through the eras; the descent of the
kinds, their ages and the great dyings are told to fit the realms as they
are now and are not followed through the drift of the plates, and the food
web counts no numbers: nothing starves when its prey is hunted out; the
herds and crops follow the branching of the
languages and not the trade or the conquests, and nothing a people keeps
changes how many it feeds; a lair's legend is tied to the disasters and the
rulers of its country after the fact, and no monster is slain or driven off
in the history itself; a race bears
on the wars of the history, on town plans and on who clears the woods, but
not on trade, on faith or on how many people the land feeds, the mix of
a country is read off the ground of each culture, not from who moved where,
and a race made for the world is one of ten, each for one kind of country:
no race arises from another, and none dies out;
what is in a town is drawn from the town as it is today and does not change
with the era shown, and a village has none; a script is a sign for each
letter of a name as the Latin alphabet spells it, with no words, numerals or
punctuation of its own, and only names are ever written in it; the stars are
a fixed catalogue from the seed, nothing in the sky moves but the star and
the moons, there are no planets, comets or falling stars, the chart is not
turned for where the town lies east or west beyond its own hour, and the web
app's eclipses are not drawn on it; the guided tour tells the same stops in
the same order for every world, picked by rule from the chronicle, and
skips the regional zoom; the weather of a day is drawn from the climate by drifting
noise, not by a model of the air: its fronts have no physics, and a day is
one sky from midnight to midnight at longitude 0; eclipses are reckoned by
the web app alone, for a star and a planet like the Sun and Earth, with the
star's height over the equator taken from the season shown and not from the
day of the year: no export lists them, a moon is never covered by another,
and the faint half shadow of the planet on a moon is not counted;
a tide follows the moons with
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
street plan is laid out on the world's grid of about 30 km, so that it is the
same in every region: its shore, river and roads lie the way the planet has
them, which may be a little off from the finer coast and rivers the region
draws around the town; plates keep their
speed in cm a year whatever the planet's size, so very small planets are not
offered; a month's rain is fitted from three states of the moisture model
unless *Rain month by month* is on; a journey's days by month are reckoned
from the climate along the way, and only the journey set out on the clock
meets each day's weather; a ship waits for high water and for wind but not
for daylight, a traveller by road never waits a day out, and a way round a
country keeps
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
and the history that makes the map is played on the towns and peoples of a
first drawing: no town is founded where the first drawing has none, the
peoples do not move, a hand edit is where the history starts and not where
it must end, and the number of countries is aimed for and not met exactly;
with *History makes the map* off the history ends on a map that was drawn
first, as before: when each province passes to its country of today is laid
down before the first state rises, and a country of today never falls once
it has risen; either way only the edge of the wilderness, not all of it, was
ever held by a state of the past.
