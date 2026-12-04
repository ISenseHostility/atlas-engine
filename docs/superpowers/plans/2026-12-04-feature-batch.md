# Feature batch: peoples, wealth, moons, a chronicle, travel, notes, time of day, regions

Eighteen features, built one group at a time, each with tests. The groups are
ordered so that a later one can read what an earlier one produces.

**Rules for the whole batch**

- A stage that nothing later reads may gain output without changing any other
  stage's world. Trade and nature draw no random numbers, so a version bump
  there only changes their cache keys.
- A new setting defaults to what today's worlds do, wherever that is possible.
  The one exception is naming (group 1), where the change is the point: the
  countries stage goes to version 6 and every name is drawn again.
- Golden hashes are re-recorded once per stage that changed, with
  `go test ./internal/stages -run Golden -update`.
- Text travels in the recipe the way the hand edits do: canonical, capped,
  and "" for none.

## 1. Peoples and names (countries stage, version 6)

1. **Culture families and migrations.** Cultures are gathered into families by
   how near their hearths lie (about one family per three cultures). Inside a
   family the culture on the best land is the homeland; every other attaches
   to the nearest one already attached, which gives each a parent and the
   family a tree. `CultureInfo` gains `family`, `parent` and `splitYearsAgo`;
   `Countries.Families` lists the families. The Cultures layer draws the
   migrations as arrows from parent hearth to child hearth.
2. **Languages with words.** Each family has a proto-language (sounds and a
   vocabulary of about fifty roots: colours, sizes, water, mountain, ford,
   town…). A daughter language is the proto-language put through its own
   sound shifts, so cognates stay recognisable. Seas, lakes, rivers, ranges,
   deserts, islands, sights, peaks, deposits and about half the towns are
   named as descriptor + noun in the local language and carry a `meaning`
   ("black water"). Countries, capitals and cultures keep opaque names.
   The manifest carries each language's glossary.
3. **Towns placed by hand.** The edits gain `towns: [{lon, lat}]`, at most
   250. Each becomes a city on the nearest land, named in the local language
   (or by a rename), in the country that holds the ground. The edit tool
   offers "Add a town here" on land.

## 2. Wealth from trade (trade stage, version 2)

Trade also works out a wealth index per country (what its land yields and
what it gains from trade and from goods passing through, per head), the
traffic through every town on the road and sea network, and from both a
wealth per town. Towns with much through-traffic that are not capitals are
market towns. A Wealth layer, a row on the country card, hubs in the
gazetteer.

## 3. Climate and sea (settings, off by default)

1. **Ice that lowers the sea** (`iceSeaLevel`, erosion stage). The water
   locked in the ice sheets of the first climate pass is taken out of the
   sea: volume ÷ ocean area, applied like *Sea level change*.
2. **Rain month by month** (`monthlyRain`, climate stage). The moisture model
   runs for each of the twelve months instead of three states, so a monsoon
   can arrive late. Half-year totals still hold.

## 4. Moons and a calendar (nature stage, version 2)

`moons` (0 to 3, default 1) and `moonMonth` (days, default 29.5). The tide
goes with the moons' pull (∝ 1 / month², Kepler) and the star's; each coast's
range is that times what its shelf and bays amplify. Nature gains a tide
field and the ecosystem *tidal flat*; ports say their tidal range. The
calendar follows from the day length, the year (Earth's, in hours) and the
moons: days a year, months, weeks, leap days, and month names in each
culture's language. Shown in a Calendar panel and in the gazetteer.

## 5. Chronicle (new final stage, after faiths)

Reads countries, history, faiths, nature and trade; changes none of them.

1. **Lineage.** For each country: when it was founded and how (rose, broke
   away, came out of a fallen empire), who held its capital before, its
   greatest extent, and the events that concern it. On the card and as a
   chapter in the gazetteer. Past seats that are not capitals today become
   sights ("old capital").
2. **Towns with a past.** Every town has a founding era (its province's
   settling) and a size in each era: it grows towards today's, faster while
   it is a seat. The History timeline shows only the towns that exist, at
   their size then.
3. **Disasters.** Eruptions, earthquakes, floods and great storms, placed
   where nature's risk is high. A collapse, a break or a conquest in a
   province at risk is given one as its cause; others stand alone. Some
   destroy a town: lost towns that existed for a while and are ruins today,
   pinned as sights. One setting, *Disasters* (0 to 1).
4. **Holy places.** Each faith's founding site, at the most notable natural
   sight of its hearth province or else its town; pilgrim routes from the
   largest towns that hold the faith, over the road and sea network.

## 6. Travel (measure tool)

1. **Elevation profile.** `GET /api/stages/{countriesKey}/profile` answers
   samples along a route between two towns, or along the great circle
   between two points: height, biome, temperature and rain, with passes and
   river crossings marked. Drawn under the measure panel.
2. **Seasonal travel.** The same samples give a journey time for each month:
   slower uphill and in snow, a pass shut when its month is far below
   freezing, and sail legs with or against the month's wind. The panel shows
   the time in the month on screen and the best and worst months.

## 7. Notes and pins

A fifth tool. A note is a point, a title, a line of text and one of a few
icons. Notes travel in a setting of their own (`notes`, no stage: changing
one reruns nothing), show on the planet and in Find, and print in the
gazetteer.

## 8. Time of day

With Night on, a clock: the hour of the day at longitude 0 decides where the
sun stands, a play button turns the planet under it, and the readout gives
the local time. Lamplight goes with each country's wealth.

## 9. Regions

1. **Furnished regions.** Villages on the region's best ground, farmland
   around settlements, tracks from each village to the nearest town or road,
   and bridges where a road or track crosses a river.
2. **Atlas pages for a region.** `GET /api/regions/{id}/atlas?style=` in the
   three atlas styles, with the hex page counting hexes in km.
3. **Saved regions.** The open region is part of the link; the recipe keeps a
   list of named squares (`regions`), reopened from the region panel.

## As built

All nine groups are built. Where the building differs from the plan above:

- **A new last stage, `chronicle`** (18 stages; `stages.Final`). Lineage,
  towns with a past, disasters, ruins, holy places and pilgrim routes are
  written there, after the faiths, so the history and the faiths keep their
  output. Disasters are fitted to the history: they fall before the falls it
  already contains and bring no state down themselves. The same random draws
  are made at every setting, so a higher setting adds disasters and moves none.
- **The calendar is split.** The physical calendar (day, year, moons, months,
  the tidal range of every cell, tidal flats) is the nature stage's, now
  version 2 with `moons` and `moonMonth`. Month names and the tides of the
  ports need the countries as well and are the chronicle's: a stage's
  manifest is fixed by its key, so it cannot read another stage's output.
- **Travel is a package of its own**, `internal/travel`, behind
  `GET /api/stages/{key}/profile`. It reads the cached outputs of the stages
  the key belongs with and stores nothing.
- **Notes, the open region and the kept regions are settings of no stage**
  (`notes`, `region`, `regions`, with stage names `notes` and `regions` that
  no stage lists). They change no key. The cache holds a world with the
  notes it was first drawn with, so the gazetteer and the saved file take
  the notes on screen from the request (`notes=`).
- **Time of day is the browser's alone.** The clock sets where the star
  stands; lamplight is scaled by each country's wealth from the trade
  manifest, with the country layer saying whose lamps a pixel's are.
- **Furnishing runs with every region** of a world that has countries; there
  is no switch for it on the request. Tracks are routed on a raster of 192
  cells a side by one search outward from all towns and roads. The fields
  are a layer of their own (`farmland`), like the borders.
- **The region atlas** paints the ground of the parchment and ink pages as a
  picture inside the SVG and draws rivers, ways, marks and names as lines and
  text over it; the hex page is lines throughout. `hexKm` is picked as the
  smallest round number that puts at most 32 hexes down the page.

Settings added: `moons`, `moonMonth`, `disasters`, `iceSeaLevel`,
`monthlyRain` (the last two off by default), and the three text settings
above. Versions bumped: countries 6, trade 2, nature 2. Goldens re-recorded
for those and for the new stage.
