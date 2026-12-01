# Countries: design

Date: 2026-12-01

## Intent

The planet generator already ends with a habitability score. This adds the next
step: a plausible political map. People cluster where the land is good, and
borders settle along natural barriers.

It is for worldbuilding. The result should read like an atlas page someone can
build stories on. It is not a simulation of history.

## Goals

- A new final pipeline stage, `countries`, that splits the land into up to 250
  countries from the finished world.
- Borders that visibly follow mountains, deserts, big rivers and seas.
- One capital per country, and two figures per country: area and average
  habitability.
- A filled **Countries** layer, and a **Borders** switch that draws the borders
  and capitals over any other layer.
- Same seed and settings give the same countries.
- Changing a country setting reruns only this stage.

## Non-goals

- Country names and text labels. Planned for a later round; leave room for a
  name in the country table, nothing more.
- History: wars, eras, borders that change over time.
- Cities other than capitals, and population numbers.
- Editing borders by hand.
- Exporting countries as vector data.

## Anti-goals

These make the feature a failure even if it runs:

- Borders that ignore the terrain, such as straight lines through a mountain
  range.
- Confetti: speckled borders or many one-cell fragments.
- Any change to the output of an existing stage. The existing golden hashes
  must stay as they are.
- Old `.planet` files, recipes or links that stop opening.

## Constraints

- Follow the pipeline's rule: a stage is a pure function of its own params, its
  upstream outputs and its seed.
- Category layers are 8-bit. Ids 1 to 250 are countries, 0 is water (ocean or
  lake) and 255 is unclaimed land. Keeping water and unclaimed land apart lets
  the border line skip coasts without reading any other layer. The person
  asking confirmed a cap of this size is fine.
- The stage should add well under a second to the default world (surface
  level 8, about 655,000 cells) and stay usable at level 9.
- `.planet` files store only the expensive stages (drift, surface, eroded
  elevation). Countries are recomputed on open, like climate and biomes, so the
  file layout does not change. New settings missing from an old file take their
  defaults, which the reader already does.

## Approaches

Three were considered.

**A. Grow outward from capitals (chosen).** Pick capitals at the best habitable
spots, kept apart. All countries then expand at once; a border forms where two
meet. Expanding costs more over hard ground. Reuses the multi-source sweep the
habitability stage already has, is fast, and gives capitals for free. Its
weakness: borders follow mountains only as strongly as the cost settings say,
so the defaults need tuning by eye.

**B. Merge natural regions.** Cut the land into river basins, then merge the
neighbours with the weakest barrier between them until the wanted number
remains. Borders sit exactly on ridgelines. But a river can never be a border,
one huge basin becomes one huge country, coasts break into slivers, and
capitals have to be worked out afterwards.

**C. Settle cities first, then group them.** Most lifelike and gives a city
layer, but about double the work and settings. Better as a later step on top
of A, whose capitals are its starting point.

The person asking picked A.

## How it works

### Where it sits

`countries` is stage 12, after `habitability`. It reads `erosion` (elevation,
sea level, ocean mask), `hydrology` (receivers, discharge, lakes) and
`habitability` (score and the scored/unscored flag). `stages.Final` becomes
`countries`.

### Step 1: capitals

Candidates are scored land cells at or above the wilderness threshold. Capitals
are picked one at a time. Each pick is the candidate with the highest
habitability score multiplied by a crowding factor that is 0 at an existing
capital and rises to 1 with great-circle distance from the nearest one. The
distance over which it rises is the capital spread setting times the spacing
the land would give if capitals were laid out evenly
(square root of claimable land area over country count). A small hard minimum
distance (a few cells) always applies. Ties go to the lower cell index.

Picking stops at the requested count or when no candidate is left.

Each capital gets a strength: the habitability-weighted land area around it,
relative to the strongest capital.

### Step 2: growth

One multi-source shortest-path sweep from all capitals at once, on the surface
grid. Each cell goes to the capital that reaches it most cheaply. A stronger
capital starts with a head start (a negative starting cost), scaled by the
heartland advantage setting, so rich heartlands grow larger countries.

The cost of a step between neighbouring cells is its length in km, raised by:

- **Mountains:** the height change over the step and the altitude of the
  higher cell. Because cost rises with altitude, two countries climbing
  opposite flanks meet near the crest. The divide between two large river
  basins counts as a low ridge and costs extra to cross, also scaled by the
  mountain barrier. (Added while tuning: without it, borders on plains came
  out as ruler-straight lines.)
- **Poor land:** low habitability at the cell entered. Unscored land (ice
  sheets) counts as zero.
- **Rivers:** a step along the flow (a cell to its receiver, or back) on a
  river is cheaper than open ground, more so the bigger the river. A step that
  enters a big river's cell from the side pays a crossing charge that grows
  with discharge. So a country that starts on a river spreads along both
  banks, and a country that arrives from outside stops at it.
- **Water:** ocean and lake cells can be crossed but are never owned. Entering
  water costs a fixed embarking charge and each km of water costs more than a
  km of open land. A claim carries at most the sea reach setting over one
  stretch of water. A simple per-path counter is enough here; it does not have
  to be exact.

### Step 3: wilderness and tidying

- Land whose habitability is below the wilderness threshold is left unclaimed
  (id 255), though claims may cross it. Unscored land is unclaimed whenever the
  threshold is above 0. At 0, all land a claim can reach is owned; land beyond
  the sea reach of every country stays unclaimed.
- Parts of a country not joined to its capital by land are allowed (islands, an
  oasis across a desert).
- Specks of only a few cells, claimed or unclaimed, are merged into whatever
  surrounds them. A speck is a fragment that does not hold its country's
  capital; tidying never removes a capital.
- A capital always owns its own cell, whatever a stronger neighbour's head
  start would reach.
- A country that ends up smaller than a minimum size is dissolved: its capital
  is dropped and the growth is run again without it, until every remaining
  country is large enough. The result is then exactly what growth gives for
  the surviving capitals.
- Countries are numbered 1 to N with no gaps, keeping the order in which the
  surviving capitals were picked. Every country in the table owns land and its
  capital cell.

The stage can therefore return fewer countries than asked for two reasons: the
land ran out of capital candidates, or a country was squeezed out. The stats
report the number made.

### Step 4: figures and colours

Per country: capital position, area in km², area-weighted mean habitability of
its scored land, and a colour index. Colour indices come from a greedy
colouring of the land-adjacency graph, so no two neighbours share one. The
frontend owns the actual palette.

Stage stats: number of countries, share of land claimed, largest and smallest
area.

### Settings

All belong to the `countries` stage and travel in the link and the recipe like
any other. Names are final; defaults are starting points to be tuned by eye.

| Key | Label | Range | Default | Advanced |
| --- | --- | --- | --- | --- |
| `countryCount` | Countries | 2 to 250 | 40 | |
| `capitalSpread` | Capital spread | 0 to 1 | 0.6 | |
| `wilderness` | Wilderness below | 0 to 1 | 0.10 | |
| `mountainBarrier` | Mountain barrier | 0 to 5 | 1 | |
| `riverBarrier` | River barrier | 0 to 5 | 1 | |
| `seaReach` | Reach across water (km) | 0 to 2000 | 300 | |
| `wastelandBarrier` | Poor land barrier | 0 to 5 | 1 | yes |
| `riverTravel` | Travel along rivers | 0 to 1 | 0.5 | yes |
| `heartlandAdvantage` | Heartland advantage | 0 to 1 | 0.5 | yes |

A barrier setting of 0 switches that effect off. Capital spread 0 puts
capitals on the very best land wherever it is; 1 spreads them evenly.

### Output

A new `world.Countries`: grid level, one `uint8` country id per cell, the
country table and the stats. Its hash covers the id array and the capital
cells.

The stage's manifest carries the table and stats. It renders one category
layer, `country`.

### What the person sees

- **Pipeline list:** a 12th step, "Countries", with a one-line summary such as
  "40 countries · wilderness below 0.10".
- **Countries layer** in the layer menu: each country filled with its colour in
  the style of the existing category layers, a line along every border between
  two countries, a lighter line where a country meets wilderness, and no line
  along water. Unclaimed land shows as muted terrain. A dot marks each capital.
  The legend is a short summary (count and share of land claimed), not a row
  per country.
- **Borders switch** next to Rivers and Grid: draws the same border lines and
  capital dots over whatever layer is showing, so borders can be read against
  terrain, biomes or habitability. It behaves like the Rivers and Grid
  switches: it starts off, lives only in the page's view state, and is not
  stored in the link. The link format does not change.
- **Readout under the pointer:** a "Country" row, for example
  "17 · 1,240,000 km² · habitability 0.52", or "unclaimed" on land with no
  country. Nothing over water.
- Before generation reaches the stage, and while scrubbing the drift timeline,
  the layer shows the same kind of "appears once generation has finished" line
  as habitability does.

## Decisions and who made them

Decided by the person asking:

- Purpose is worldbuilding.
- A cap of about 255 countries is fine.
- Each country carries borders, a capital and figures (area, average
  habitability). Names come later.
- Approach A.

Proposed by the designer and not objected to:

- One snapshot, no history.
- The number of countries is a setting.
- Wilderness is a slider; at zero all reachable land is claimed.
- Seas separate but not absolutely: nearby islands join a neighbour.
- Rivers both unite and divide.

The designer's own calls, not yet seen by the person asking:

- The Borders switch in addition to the Countries layer.
- The cap is 250, with id 0 for water and 255 for unclaimed land.
- Nine settings as listed, three of them under Advanced.
- No randomness in the stage: the result follows from the world alone.
- Neighbour-safe colours computed on the server, palette on the frontend.
- Lakes are treated like sea: crossable, never owned.
- The legend is a summary instead of one row per country.
- The Borders switch starts off and is not stored in the link, matching the
  existing switches.
- A country squeezed below a minimum size is dissolved and the rest are
  renumbered, so the map never shows a one-cell country.

## Left to the builder

- The exact cost curves and constants, and the final defaults. Tune them by
  rendering the three golden seeds with `planetgen` and looking at the result
  against the terrain; the anti-goals are the test.
- The speck size for tidying, the minimum country size and the hard minimum
  capital distance.
- How the border line and capital dots are drawn (the shader already has a
  line routine for a highlighted category; capitals can follow the existing
  overlay pattern).
- The palette, and how `planetgen` colours the new layer.
- Whether the shared sweep moves out of the habitability package for reuse.
  Moving it must not change habitability's output.

## Testing

- Unit tests for the stage: every country in the table owns its capital cell;
  water cells are id 0 and no land cell is; count never exceeds the request; the same inputs give
  the same output; neighbours never share a colour index; with wilderness 0
  every land cell within reach is claimed.
- A synthetic case: two capitals on either side of a ridge end up with their
  border on the ridge, and raising the mountain barrier does not move it off.
- Golden hashes recorded for the new stage. The existing stages' hashes are
  unchanged.
- A `.planet` file and a recipe saved before this change still open.
- A case where a weak capital sits next to a strong one: the weak country is
  dissolved, ids stay gap-free, and the count in the stats matches the table.
- A frontend test for the new summary line.
- The README's pipeline table, usage text and "Not built yet" are updated, and
  a short Countries section is added.
