# Deepen the world, zoom further, sky and time

Eleven features, built in this order, each with tests.

**Rules for the whole batch**

- The history is still written backwards from today's map, so it always ends
  on it. What is new either reads the finished eras (towns, rulers) or is one
  more change undone on the way back (wars over deposits, colonies, what a
  disaster brings down).
- The history now reads the resources, nature and trade as well as the
  countries, so those three are no longer side stages. The `disasters`
  setting moves from the chronicle to the history.
- The countries stage keeps its version: a bump would rename every country
  of every seed. Minorities and dialects are therefore worked out later, in
  the chronicle, from what the countries stage already stores.
- Versions bumped: history 2, faiths 2 (its input changed), chronicle 2.
  Goldens re-recorded once, at the end.

## Deepen the world

1. **Towns that change** (history). Every town has a founding era, at or
   after its province's settling and never after it first seats a state.
   Each era stores the people in every town and on every province's land:
   the world grows (doubling every 800 years), a province fills up after it
   is settled, and a seat is larger while it is one and fades slowly after.
   Lost towns stood for a while and are gone; the chronicle turns them into
   ruins. The timeline draws the towns of the era, at their size then.
2. **Diplomacy today** (chronicle). A score for every pair of countries that
   touch or trade: shared faith, language family and trade pull together;
   wars, a lost province and a disputed deposit push apart. From it allies,
   rivals and blocs. A province is disputed when another country of today
   held it for a long time and not long ago. A Diplomacy layer and a card
   section.
3. **Rulers and dynasties** (history). Every polity gets reigns for as long
   as it lasts: a name in its language, a number, a title, a house, an
   epithet from what happened in the reign. Events name the rulers. The
   reign lists are served by their own endpoint, not in the manifest.
4. **Minorities and dialects** (chronicle). Per country the languages spoken
   on its land with their share, minority regions as named places, and a
   dialect for every (language, country) pair with enough speakers: a name
   and a few words shifted from the standard. A Languages layer.
5. **Trade that shapes history** (history). Wars are fought over deposits
   (a province with a deposit changes hands, and the richer state wins more
   often); rich harbour towns found colonies over the sea, which are later
   lost; mines of the past open, make their town boom and give out, leaving
   a ruin.
6. **Disasters with consequences** (history). The disasters are drawn in the
   history. A grave one makes a change of its own: the struck state falls to
   a neighbour, a part of it breaks away, it loses a province, or an empire
   comes apart. Struck towns shrink and recover. The chronicle words them
   and leaves the ruins.

## Zoom further

7. **Town plans** (region). `GET /api/regions/{id}/towns/{n}/plan`: wards cut
   by a Voronoi diagram, a wall around the inner ones with gates where the
   roads leave, a market, a citadel, temples, a harbour with piers, the
   river with its bridges, fields outside; size from the people, walls and
   stone from the wealth. Drawn as an SVG and shown in the region view.
8. **Regions that agree** (region). Villages come from a lattice fixed to
   the planet, each site decided by the world's own data and a hash of its
   place, so two squares that overlap hold the same villages with the same
   names. Tracks join the same pairs of places.
9. **Hex key** (export). The hexes of the hex atlas page and of a region's
   hex page as a table: terrain, river, road, settlement, sight, country.
   CSV or JSON.

## Sky and time

10. **Tides and moons on the clock.** The clock counts days as well as
    hours. From them the phase of each moon, where each stands over the
    planet, and at any port the height of the water now and the next high
    and low water. The moons are drawn in the sky of the globe and marked
    on the flat map.
11. **Warm afternoons, cold nights.** A daily swing of temperature from how
    dry and how far from the sea a place is, how high, and how long the day
    lasts. A `swing` layer of the climate, the day's high and low in the
    climate chart and in the readout, and the temperature at the hour of
    the clock.

## As built

All eleven are built, in the order above. Where the building left the plan:

1. **Towns and people.** As planned. About one province in seven loses its
   town (48 at most); a lost town has a cause (dwindled, war, disaster, mine)
   and is a ruin of today.
2. **Diplomacy.** As planned. Blocs are merged greedily, and a merge is
   refused when it would put a tense or rival pair in one bloc.
3. **Rulers.** As planned: a pass after the history names the rulers and
   rewords the events. `GET /api/stages/{key}/reigns?polity=ID`.
4. **Minorities and dialects.** Written by the chronicle, not the countries
   stage: that stage's version seeds its names, so it was left alone.
5. **Trade.** The history now reads resources, nature and trade. New events:
   `war` (over a deposit), `colony` (and its later breaking free, as a
   split) and `mine` (opened, then run out, leaving a lost town).
6. **Disasters.** The setting moved from the chronicle to the history, which
   draws them and may let one end in a conquest, a lost town, a split or a
   collapse. The chronicle only words them. History is version 2.
7. **Town plans.** `GET /api/regions/{id}/towns/{n}/plan` answers the plan
   as JSON; the page draws the SVG. A plan belongs to the region it is
   opened in.
8. **Regions that agree.** Villages and tracks come from a cube lattice
   fixed to the planet (`region/lattice.go`). Regions of the same size
   agree; regions of different sizes read different levels of the lattice
   and do not. Fields and bridges still follow each region's own rivers.
9. **Hex key.** `GET /api/export/hexkey` for the world's hex page and
   `GET /api/regions/{id}/hexkey` for a region's, each as CSV or JSON. Both
   read the same hex layout as the page they go with.
10. **Tides and moons.** All in the page (`frontend/src/moons.ts`): the
    clock counts days, the moons have phases and places in the sky, and a
    country's card lists the tides at up to three of its harbours for the
    clock's day, with the water now while Night is on. The chronicle lists
    the tidal range of every harbour, not twelve. A harbour's lag behind
    the moon is a fixed figure of its own, not worked out from its bay.
11. **Daily swing.** `Climate.Swing`, the layer `temperatureSwing`, and
    `swing` and `swingMean` in the climate chart. The climate stage kept
    its version: the version seeds the stage's random stream, the swing
    draws on no chance, and a bump would have changed every world.

The golden hashes were re-recorded once, at the end.
