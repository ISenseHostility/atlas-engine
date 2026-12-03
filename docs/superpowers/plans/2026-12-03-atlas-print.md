# Atlas style and print export: Implementation Plan

**Goal:** Print the world. A parchment (hand-drawn) atlas look, a black-and-white ink version of it, a hex-grid map for tabletop games, all laid out on a real sheet of paper from A4 to A0 (and US sizes), as a vector SVG or a PNG at 150 or 300 dpi.

**Spec:** none; the request was "Atlas style and print export: a parchment or hand-drawn look, a hex-grid version for tabletop games, poster-size output", built without questions on 2026-12-03. The decisions are in this plan.

## Global constraints

- No new dependencies, backend or frontend. No stage changes, so no golden hash moves.
- Same world and options give byte-identical output: every jitter comes from a hash of the sample's grid position, never from a clock or map order.
- The existing SVG and GeoJSON exports do not change.
- UI text follows the app's voice: plain sentences, no jargon.

## Decisions

### One endpoint, drawn on the server

`GET /api/export/atlas?key=…&style=parchment|ink|hex&paper=a4|a3|a2|a1|a0|letter|tabloid|poster&orient=auto|landscape|portrait&bbox=w,s,e,n&hexes=40&title=…`

Answers an SVG whose `width`/`height` are the paper's size in mm and whose viewBox is in mm, so any program prints it at the right size. Rebuilds evicted stages with `runner.Compute`, like the other exports. Needs erosion, hydrology, biomes and countries.

- `bbox` is optional (whole world). West may be greater than east: the window then crosses the antimeridian. At least 2° each way.
- `orient=auto` picks the orientation that draws the map larger.
- `hexes` is the number of hex columns across the map, 8 to 200 (hex style only).
- `title` defaults to the seed; at most 60 characters.

### Code layout

`backend/internal/export/atlas.go` (page, frame, layout, labels, decorations), `atlas_terrain.go` (terrain classes from biome names and relief), `atlas_glyphs.go` (hand-drawn glyphs: mountains, hills, trees, marsh, dunes), `atlas_hex.go` (the hex grid). It reuses `outline`, `fill`, `tidy` and the line helpers of the existing SVG.

Two coordinate systems: outlines and lines are written in the existing world units (10 per degree) inside one transformed group, clipped to the map frame, and repeated one turn east with `<use>` when the window crosses the antimeridian; everything placed at a point (glyphs, towns, names, hexes) is written straight in page mm. Stroke widths in the world group are mm divided by the scale.

### Terrain classes

Water, shelf, lake, ice, mountains, hills, forest, conifer forest, jungle, swamp, desert, grassland, tundra. From the biome *name* (so a custom table still works): "ice sheet" ice, "sea ice"/"ocean"/"shelf" water, "tropical rainforest" jungle, "boreal"/"taiga" conifer, "forest" forest, "wetland"/"swamp"/"marsh" swamp, "desert" desert, "tundra"/"alpine" tundra, else grassland. Mountains and hills come from height above sea and the relief to the neighbours, and override the biome on land.

### Parchment and ink

- Paper: a warm parchment fill, a noise filter for its grain, a darker rim. Ink: white paper, no colour.
- Sea: ripple lines following the coast (the coast stroked wide in ink, then a little narrower in sea colour, three times), land on top.
- Land: watercolour washes per terrain class (parchment only), with a ragged-edge filter.
- Coast, rivers and borders in ink through a slight wobble filter so they read as drawn by hand. Borders dash-dot with a faint tint band.
- Glyphs on a jittered grid in page space: mountains (shaded flank, larger with height), hills, trees (round, conifer, palm), marsh tufts, dune stipple; painted top to bottom so the lower ones overlap.
- Towns: capital a dotted circle, city a dot. Names in a serif stack, placed greedily by importance; a name that would overlap one already placed is left out.
- Decorations: graduated double frame with degree marks, graticule, compass rose, title cartouche, scale bar and representative fraction (at the map's middle latitude), a small key, a credit line.

### Hex grid

- Flat-topped hexes, columns numbered `CCRR` from the top left as in hex wargames. Hex size from `hexes`. A north–south flat-to-flat distance is exact everywhere on an equirectangular map, so the key states that in km; east–west hexes widen toward the poles, and the key says so.
- Each hex samples seven points; water wins on four, mountains on two, hills on three, otherwise the commonest land class. Lake on four.
- Flat tabletop colours with a small icon per terrain, a thin grid, the numbers, rivers and roads over them, capitals and cities with names, and country borders traced along hex sides.

### Poster sizes and PNG

- Paper sizes in mm: A4 297×210, A3 420×297, A2 594×420, A1 841×594, A0 1189×841, Letter 279.4×215.9, Tabloid 431.8×279.4, Poster (24×36 in) 914.4×609.6.
- PNG is drawn in the browser: the SVG is loaded as an image and painted onto a canvas of the paper's size at the chosen dpi, then saved. A size the browser cannot hold gives a message pointing to SVG or 150 dpi.

### Frontend

- Save menu: **Atlas print…** opens a dialog: style, area (whole world, or what is on screen now), paper, orientation, hexes across (hex only), title, format (SVG, PNG 150 dpi, PNG 300 dpi), with the pixel size shown for PNG.
- `frontend/src/atlas.ts`: paper sizes, the URL, the visible area from the view's `pick` (samples the canvas, keeps the shortest longitude span), the rasteriser. `frontend/src/ui/atlasdialog.ts`: the dialog.

## Tasks

- [x] Plan
- [x] Terrain classes and tests
- [x] Page layout, frame, labels, decorations; parchment and ink styles; tests
- [x] Hex style; tests
- [x] API handler and tests
- [x] Frontend: atlas.ts with tests, dialog, Save menu, CSS
- [x] Look at real output in a browser for all three styles; tune
- [x] README
