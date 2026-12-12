# The web app

How to use Atlas Engine in the browser: generating, the layers and tools, the regional zoom, and links.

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
empires (see [History](world.md#history)); **Save → Video of the timeline**
films either replay as an MP4 or WebM (see
[Exports](exports.md#video-of-the-timeline)). The seed and settings live in the URL, so a link is
a recipe; the link button copies it.

**Tour** in the top bar (the compass; on a narrow window it has no word
beside it) tells the story of the world on screen, and is the quickest way
to learn the page. It flies from the first continent through
the drift, the climate and the biomes, to the first states of the history,
three of its turning points where they happened, the countries of today
with the card of the most populous, and the lair of the worst monster.
Each stop sets the layer, the timeline and the view, and says in a few
lines what you are looking at. The tour runs by itself, about two minutes
in all; **Next** and **Back** (or the arrow keys) step through it, the
pause button holds it, and **End tour** or Escape puts the layer and the
switches back as they were and the timeline at today. Where the system asks for
reduced motion it does not run by itself. On a world that is not grown yet
it says to press Generate; one grown only part of the way gets the stops it
has. The button is ringed until the tour has been seen once, and the first
finished world says so in the status line.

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
view. On a planet with a moon the clock also carries the moons' faces and a
ring-and-disc button for the **next eclipse**: its tooltip says what kind it
is and when, a press sets the clock to its middle and turns the view to
where it is seen, and the button glows while an eclipse is under way. A
moon's shadow darkens the day side where it falls, and a moon in the
planet's shadow turns red; the readout's *Eclipse* line says what the place
under the pointer sees of it. With the night side on, the readout gives the local time under the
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

Where the climate has its months, the journey is also **followed day by
day through the weather** from the clock's moment. *Setting out now* then
counts the days as they fall: rain and mud, snow, heat and fog slow the road;
at sea a fair wind helps, a headwind, a calm or a storm costs days; and a
ship **stays in harbour** while a gale blows, the sea is frozen or there is
no wind, and then leaves on the next high water. The row says when the
traveller arrives by the clock of the place, *Weather on the way* what was
met, each sailing what it waited for, and **Day by day** unfolds the log: a
line a day with its sky, its night and afternoon, the way made and what held
it up. Step the clock a day and the same journey meets other weather.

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
hide the rivers, borders, towns, sights and names. **3D** beside the layers turns the square into a
**relief model**: a block of the ground with the layer's picture, the fields,
borders, rivers, roads and tracks laid over it and the names standing on it.
Drag to turn and tilt it, drag with the right button (or two fingers) to move
over it, scroll or pinch to come closer, double-click a spot to look at it;
the arrow keys turn it, + and − zoom and 0 shows the whole block again. A
name behind a range is hidden until the range is out of the way. The
**Relief** slider sets how many times higher than true the ground is drawn,
from true to scale to 40 times: a region opens at the step that lifts its
highest ground to about a twelfth of its width. The sea lies flat and a lake
at the level of its water. Pointing at the ground reads it as on the flat
map, a click on a town opens its street plan, and Find turns the model to
what it found. **Flat** goes back to the map. **Picture** saves what is
on screen at twice the raster's size (of the model, the view as it stands,
names included), and **Heightmap** the ground as a 16-bit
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
coast, the slope and the roads the world has at the town and sized by its
people and its wealth. A town has one plan: it is the same in whatever
square, of whatever size, the town is opened. The plan saves as an SVG.
Under the plan is **what is in the town**: its inns and taverns, shops and
workshops, temples and shrines, each with its keeper and a line about it
and numbered where it stands on the plan, and a few people worth knowing.
**Save what is in town** writes them as a Markdown page. A town of another
race than human is built its own way, and the plan says how (see
[Peoples](world.md#peoples-wealth-moons-and-the-chronicle)). With
**Monsters** on, the **lairs** in the square are marked ※ with the Sights
switch, listed beside the map and found by Find. On the planet a lair is a
red ring with the same switch, and its name shows from as close in as a
town's does. A region of a world whose history and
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
people of another language than the country's own that lives there, with a
d6 of encounters and the rumours told of it; **Hex tables** saves those as a
booklet. **Tabletop pack** saves the region for a virtual tabletop: a ZIP
with the map and the street plan of each town as scenes with the grid set,
for Foundry and as Universal VTT, a page of what is in each town, the hex
map, its key and its tables (see
[Exports](exports.md#tabletop-pack)). The open region is part of the link, so a shared link opens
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
[The .world file](exports.md#the-world-file)) or the recipe (`.planet.json`, about
1 KB). **Open…** reads all three. The same menu exports the world for use elsewhere: see
[Taking the world elsewhere](exports.md#taking-the-world-elsewhere).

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

**Units.** Under Display, *Units* switches the page between metric and
miles, feet and °F (with rain in inches and areas in square miles). It
changes what is written, at once and everywhere on the page: the readout
under the cursor, the map keys, the climate charts, the cards, the finder,
the ruler and its journeys, the scale bar and the facts of a region. The
choice is kept in this browser (`localStorage`, under `atlas-engine:units`),
not in the link: a link opens in the units of whoever opens it. The
generator's settings stay metric, and so does everything saved: atlas pages,
the gazetteer, the hex key, the tabletop pack and the data files.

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

**Beasts and plants.** The **Beasts and plants** layer colours the
*realms*: every landmass is one, a great landmass is several, and each has
its own kinds of beast and plant for every sort of country it holds, so the
antelope of one continent's steppe is not that of another's. The key lists
the realms with how many kinds live in each. On this layer and on Biomes the
readout names the **beasts** and the **plants** at the pointer, the
dangerous first, each by the name the people who live among it give it with
what it is in brackets. A country's card lists the kinds that range widest
in it under *Beasts and plants*; point at a name for what it says in the
people's language and what they have of the creature. The same kinds are met
in the encounter tables of the hex key and are written up in the gazetteer.
The card also lists the country's **herds** and **crops**, what has been
**hunted out** of it, and the **lairs** in it; the readout says what is
kept and what is hunted out at the pointer and names a lair near by (see
[what people did to them](world.md#peoples-wealth-moons-and-the-chronicle)).

**Monsters and fantasy races.** Two switches under **Countries**, both on
in a new world. **Monsters** adds dragons, trolls, krakens and the like to
the bestiary: the readout has a **Monsters** row under the beasts and the
plants, a country's card a *Monsters* line, the key of the layer counts
them, and the hex key and the gazetteer tell of them. **Fantasy races**
makes about half the cultures something other than human (elves in the old
woods, dwarves in the mountains, lizardfolk in the marshes and so on): the
key of the **Cultures** layer and the readout's *Culture* row say what each
people is, and a country's card has a **Race** row; point at it for how
they are built, how long they live and what they live in. **Peoples of
its own**, off in a new world, makes those other peoples races of this
world alone in place of the elves and dwarves: each is put together for
the country it arose in, and the same row and the Codex's *Races of the
peoples* chapter say what it is. **Kinds per
place**, beside them, sets how many beasts, plants and monsters each sort
of country has in a realm: 1 is two to four beasts, a plant or two and one
to three monsters, a new world has 2 (twice that), and 4 is the most.
**Monsters** and **Kinds per place** generate nothing again: the map stays
as it is and only what is said of it changes, at once. So does **Fantasy
races** while *History makes the map* (under History) is off. With it on,
which it is in a new world, the races take part in the history that makes
the borders, so the switch marks the countries stage *Changed* and the new
races show after the next Generate. A country that holds a second race in
numbers has a **Races** row with the share of each. **Strange life**, off
in a new world, adds beasts no list foresaw, put together part by part for
this world; like *Kinds per place* it generates nothing again.

**Writing.** A country's card has a **Writing** section: its name in the
script of its language, and the name of the script. Point at it for how
the script is written. **Write it on the flag** puts the name across the
foot of the flag, on this card and every other; the choice is kept in the
browser. The atlas dialog has **Countries and towns in their own scripts**
for a printed page.

**Codex.** The book button beside the tools opens the lore of the world, a
chapter to a subject: pick a chapter, type to find entries in it, keep to
one country, and **Show on the planet** turns the globe to where an entry
lies. A country's card ends with what each chapter says of that country,
the long tellings folded away under their first sentence; *Codex* beside a
heading opens that chapter at the country. The Codex needs the world
generated through its history, and grows as the faiths, the chronicle and
the trade are added. Its chapters are the sagas of cause and effect, the
figures of the past, the governments, the treaties and rivalries, the
faiths and their myths, the races of the peoples (where there are others
than humans), the cultures, the economies, the towns, the arts each
country has reached, the living things one by one, their descent and food
webs, and the monsters with their folklore.

**Night sky.** The star button beside the tools, or *night sky* after the
capital on a card, opens a chart of the sky over a town: the stars that are
up, the figures its people see in them with their names, the road the star
takes through the year, and the moons at their phases. Pick any town of the
world, whose names to use, the day of the year and the hour there. Under
the chart is what that people tells of its sky. **Tonight on the clock**
sets the day and hour of the page's clock, and **Save as SVG** saves the
chart.

**Weather.** The **Weather of the day** layer draws the sky of the clock's
day over the whole planet: overcast, fog, showers, rain, heavy rain,
thunderstorms, sleet, snow, blizzards, gales, storms and great storms, with
clear and fair days left as the terrain. The clock's day counter comes out
with the layer (− and + step a day; with Night on, play runs the days by),
and the readout gives the day at the pointer in a line, with the temperature
at the hour of the clock when Night is on, and under it **the week to come**:
a chip for each day's sky, a bar from its night to its afternoon and the rain
that falls. The weather is made from the climate, so a year of days adds up
to the month's rain and warmth on the climate chart, wet spells and dry ones
last a few days and move with the wind, and the same day of the same world
always has the same weather. Great storms come where the Hazards layer shows
cyclones, in the warm months.

**Clouds.** The *Clouds* switch draws clouds over the globe and the map. The
cover follows the rain of the month picked (or of the year): mostly cloud
where much rain falls, a few wisps over deserts. The clouds are fractal noise
carried along by the wind of the half-year, so they drift as you watch (held
still with reduced motion), cast shadows offset away from the star, and hide
the town lights on the night side. With Night on, the edge of the day glows
warm, on the ground and in the air at the limb.

## Recent worlds

**Recent** in the top bar lists the last twelve worlds generated in this
browser, newest first, each with its seed, how many countries it has and how
long ago it was. Picking one opens its link: the recipe, and the view as it
was left (the layer, globe or flat map, the overlays, the camera, the open
card), so closing the tab does not lose your place. A world the server still
holds is drawn at once; otherwise press Generate and it grows again, the same
world from the same recipe.

The list is kept in the browser's own storage (`localStorage`, under
`atlas-engine:recent-worlds`) and nowhere else: there are no accounts, and
the server never sees it. It holds links and nothing more, so a world
sculpted by hand whose link runs past 16,000 letters is left out; save that
one as a file. **Forget these** empties the list. In a private window, or
with storage switched off, there is no list and everything else works as
before.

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
the card that is open (a country's, or a state's of the past), the pinned
spot, whether the world is shown as a globe or as a flat map and in which
projection, the overlays that are switched on, and where the camera stands.
So you can send someone "this harbour at spring tide": turn on the
night side, set the clock to the day and the hour, open the country's card
for its tides, click the harbour and press **Copy link**; the status line
says what the link will open on. The address follows what you do after a
moment, and Copy link brings it up to date at once. The layer, the clock,
the month, the flat map, the overlays and the camera are in place as soon as
the page opens; the card, the era and the pin wait for their world to be
there, as an open region does. A link that says where the camera stood opens
its card and pin without flying to them: the view is the one that was sent.

`view` is a few short words joined by `_`, for example
`view=Ltides_D12_T750_C3_P12.5x-33.25_Fm_Obnrs_V12.5x-33.2x240`:

| Word | Says |
| --- | --- |
| `L` | the layer, by its id (`Ltides`, `Ldiplomacy`); left out for Terrain |
| `D`, `T` | the clock: the day, the first being 1, and the time of day at longitude 0 in thousandths (`T750` is three quarters through the day). With them the night side is on. The day is also the one the Weather layer shows |
| `M` | the month, 1 to 12 |
| `E` | the era of the history, the oldest being 0 |
| `C` | the id of the country whose card is open |
| `S` | with `E`: the state of that era whose card is open, by the number of its polity |
| `P` | the pinned spot, longitude `x` latitude in degrees; a named place there gets its name back |
| `F` | the flat map, and its projection: `Fe` equirectangular, `Fm` Mollweide, `Fr` Robinson. Left out for the globe |
| `O` | the overlays that are on, a letter each, in this order: `b` borders, `c` clouds, `d` roads, `g` grid, `k` night side, `l` sea routes, `m` resources, `n` names, `r` rivers, `s` sights, `t` trade, `u` currents, `w` wind. Left out while they are as a page opens with them (`nrs`); `O` alone is all of them off |
| `V` | the camera: the longitude `x` latitude in the middle of the view, in degrees, `x` how near it is in hundredths. On the globe that is the camera's distance against the one the whole planet fits at (`100` the whole planet, `50` half as far out); on the flat map the zoom (`100` the whole world, `400` four times as large). Left out while the camera is where a page opens with it |

A word that is not understood is left out, a view longer than 200 letters is
none, and the server keeps only letters, digits, `.`, `-` and `_`. What the
link does not carry: the tools that are out, the relief and shading set
under Display, and the texture size.

The picture is an orthographic view centred on the middle of the land. The
server generates the world for it when it is not cached: one picture at a
time, at most eight waiting (more get a 503), and none that takes over a
minute. A finished picture is kept with the world's cache entry and served
with a one-day cache header.

Chat apps fetch the picture from their own servers, so the site must be
reachable from the internet, and the tags must carry its public address.
Behind a proxy that sets `X-Forwarded-Proto` and passes `Host` this works by
itself; otherwise start the server with `-public-url`.
