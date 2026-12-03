# Regional zoom — plan

Pick a spot on the finished planet and regenerate the square around it at
much finer detail: about 1 km a pixel instead of the world's 28 km cells.

## What it is

A region is a square of 100 to 3,000 km on a side, on a raster of 512, 768
or 1,024 pixels, centred on a point. It is worked out from the finished world
(erosion, climate, hydrology, biomes, countries) and never feeds back into it.

## Backend: `internal/region`

1. **Projection.** Gnomonic about the centre: pixel → point on the tangent
   plane → unit vector. Forward and back are a dot product each. Over 3,000 km
   on an Earth-size planet the scale grows ~6 % toward the corners; the pixel
   distances used everywhere are the true ones.
2. **Raster graph.** The raster as a `*grid.Grid` with 8 neighbours per
   pixel (`Pos`, `NbrOff`, `Nbr`, `Dist`, `Area`), so `hydro`'s priority
   flood and receivers and `Grid.Gradient` run on it unchanged.
3. **Coarse fields.** Every pixel locates its world triangle once; elevation,
   temperatures, rain, ice and wind are interpolated with those weights;
   country, culture and density come from the corners. Elevation is blurred
   at half the world's cell spacing so the triangle facets do not show.
4. **Detail.** Warped fBm and ridged noise on the sphere (so overlapping
   regions agree), from 1.5 world cells down to 2 pixels. Amplitude follows
   the height above the sea and the coarse relief: tens of metres on plains,
   hundreds in mountains, gentle under the sea.
5. **Sea.** Below sea level and connected to the world's ocean; a hollow
   inland is land and fills into a lake.
6. **Erosion.** Implicit stream power on the raster for a few dozen
   iterations, driven by runoff from the downscaled rain plus the rivers that
   flow in across the edge (from the world's receivers). The edge is an
   outlet. Talus slides. Then the large-scale shape is put back: whatever the
   low-passed surface lost, it gets back, so the region still matches the
   world at the world's scale.
7. **Water.** Final priority flood: lakes (hollows over 1 m deep, at least a
   few pixels), receivers, discharge in m³/s, river polylines above a
   threshold that adapts to the region.
8. **Climate.** Temperature by lapse rate (6.5 °C/km) on the difference
   between fine and coarse height; rain lifted on high and windward ground.
9. **Biomes.** The biome table, run per pixel (`biomes.Classify`, exported),
   with slope read at the world's scale so its thresholds mean the same.
10. **Sights at this scale.** Peaks, falls, gorges, lakes and islands too
    small for the world's grid, named in the local language
    (`countries.LocalName`, exported).
11. **What the world already has.** Towns, roads, sea lanes, the world's
    sights and names, projected into pixel coordinates and clipped.
12. **Pictures.** Colour PNGs: terrain (hypsometric + hillshade), biomes,
    temperature, rain; a transparent borders overlay; a 16-bit heightmap.

## API

| Method | Path | |
| --- | --- | --- |
| POST | `/api/regions` | `{key, lon, lat, sizeKm, size}` → the region: id, frame, rivers, towns, roads, sights, stats |
| GET | `/api/regions/{id}/layers/{layer}` | `terrain`, `biome`, `temperature`, `precipitation`, `borders` |
| GET | `/api/regions/{id}/probe?x=&y=` | the values at a pixel |
| GET | `/api/regions/{id}/heightmap` | 16-bit PNG |

Regions are kept in a small LRU in the server (by a hash of the world's keys
and the request), built one at a time with a short queue.

## Frontend

- A **Region** tool button beside the ruler and the pencil. Out, a click
  picks the centre; the square is outlined on the planet; a panel sets the
  size and the detail and says how much finer it is. **Zoom in** builds it.
- A **region view** over the planet: the picture with pan and zoom, layer
  buttons, switches for rivers, borders, towns and roads, sights; a readout
  under the pointer; a scale bar; downloads of the heightmap and a picture;
  **Back to the planet** (or Escape).

## Tests

- Go: projection round trip; the region keeps the world's large-scale
  heights; every land pixel drains; finer than the world (more peaks/islands
  found); deterministic; API round trip.
- Frontend: the view transform and readout formatting.
