# Feature batch: charts, flags, palettes, orbit, nature, trade, faiths, sculpting, explorer, clouds, gazetteer

Built one at a time, each with tests, in this order. The gazetteer comes last
because it gathers what the others produce.

1. **Climate charts.** `GET /api/stages/{climateKey}/climate?lon=&lat=` answers
   the twelve months at the nearest cell. The readout draws a small chart
   (rain as bars, temperature as a line) under the pointer or pin; the country
   card shows the chart for its capital.
2. **Flags.** A Go package `heraldry` draws a flag as SVG from a seed, the
   country's key, its colour, its culture and its land. Countries of one
   culture share a family of layouts and tinctures. Served at
   `GET /api/stages/{key}/flags/{id}.svg` for countries and for the polities
   of the history. Shown on the card, in the history key and on atlas pages.
4. **Colour-blind palettes and patterns.** Two Display settings: *Colours*
   (standard / colour-blind safe) and *Patterns* (off / on). Patterns are
   small glyphs (trees, grass tufts, dots, waves, snowflakes, hatching…)
   drawn in the shader from a glyph atlas, chosen per category by meaning
   where there is one (biomes, climate zones, resources, limiting factor,
   hazards, ecosystems) and by cycling otherwise. The key shows the glyphs.
5. **Orbit.** *Eccentricity* and *Perihelion* (Climate stage). The year is
   timed by Kepler's law, so the hemispheres' seasons differ in length and
   strength. Eccentricity 0 (the default) gives exactly today's worlds.
6. + 7. **Nature stage** (new, after habitability, before resources it does
   not touch): volcanic, earthquake, cyclone and flood hazard 0…1, and the
   coastal and frozen ecosystems: coral reef, kelp forest, mangrove, and
   continuous and patchy permafrost. Two layers, Hazards and Ecosystems, with
   readouts and card rows. It feeds nothing that existed, so existing worlds
   stay as they were.
8. **Trade** (new stage after countries): each country's surplus and need of
   grain, timber, fish, ore, coal and salt, matched by a gravity model over
   the road and sea network. Flows, each country's exports and imports, and a
   Trade switch that draws the main routes.
9. **Faiths** (new stage after history): faiths founded in the eras of the
   history, spreading through provinces, carried by states, splitting in
   schisms. A Religion layer that follows the timeline, card rows, events.
10. + 11. **Sculpt tool.** A sketch of land and sea (a 360 × 180 bitmap,
   run-length encoded into the recipe) and terrain strokes (raise, lower,
   mountain range) applied in the surface stage, before sea level and
   erosion, so the rest of the pipeline wears them into real terrain. With a
   sketch, land % follows the sketch.
13. **Seed explorer.** A dialog that grows the land and sea of many seeds
   with your settings, draws a thumbnail of each, counts continents, islands,
   inland seas and mountains, and filters them. Picking one takes its seed;
   its first stages are already cached.
15. **Clouds and atmosphere.** A cloud shell over the globe (and a veil on the
   map) where the rain falls in the month or season shown, drifting with the
   wind, with shadows; a warmer edge to the day.
3. **Gazetteer.** `GET /api/export/gazetteer?key=&format=html|md`: one page
   per country with its flag, climate chart, facts, faith, trade, hazards and
   history, and an overview of the world.

## As built

Where the build differs from the plan above:

- **Stage order.** Nature runs after countries (stage 14), not after
  habitability, beside trade (15); faiths (17) is the new final stage. Both
  nature and trade are side stages, so the runner now runs every stage up to
  a job's target, not only the target's ancestors.
- **Sketch grid.** 180 × 90 cells of 2°, not 360 × 180: a whole-world sketch
  stays near 1–2 KB in a link, and the surface's coast detail is finer than a
  1° grid anyway. The drawn mask is blurred over about 6°, then the coast
  noise roughens it.
- **Explorer detail.** Previews run the plates and drift at the recipe's own
  tectonic level (so the continents match, and the drift is cached for the
  real run) and only the surface at level 7. About 3 s a seed. "Mountains" is
  land 1,500 m or more above the sea before erosion.
- **Clouds.** Drawn in the shared shading chunk (globe and map alike) rather
  than as a separate shell; shadows are offset away from the star. The
  "atmosphere" part is a twilight glow at the day's edge with Night on.
- **Gazetteer.** No per-country history section: the history's events name
  states that are not today's countries, and the country card already says
  enough. Hazards are listed when they cover 5% or more of a country's land.
