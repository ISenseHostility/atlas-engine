# Planet Map Generator — Implementation Plan

Dec 1, 2026 · @Jarno van der Meer

## Overview

The tool grows a planet from a seed. A supercontinent rifts apart under real plate advection, then climate, erosion, rivers and biomes follow. A Go backend does all the computation. The web frontend only renders textures, on a 3D globe and a 2D map.

Scope for v1:

- No accounts, no database, no server-side saving. The server keeps a temporary in-memory cache only.
- Saving means downloading a `.planet` file. Importing it restores the world, and you can keep tweaking from there.
- Same seed + same parameters = same world.

| Decision | Choice | Why |
| --- | --- | --- |
| Simulation grid | Icosphere (geodesic) grid; every stage runs on the sphere | No seams or pole distortion; each cell's neighbours come free from how the grid is built |
| Tectonics | Persistent crust particles stored in plate-local frames, plates rotating rigidly about Euler poles | Real advection with no numerical smearing; crust is only created in gaps and destroyed at subduction |
| Pipeline | Stages with cached outputs, keyed by a hash of their own params + upstream keys | Tweaking climate never reruns the drift |
| Transport | Equirectangular PNG textures + river polylines; WebSocket for progress and drift frames | One data source feeds both views |
| Frontend | Vite + TypeScript + Three.js + Tweakpane | Rendering-first and light; Tweakpane is built for generator parameter panels. The UI is one panel and a canvas, so Angular adds little here |
| Save file | `.planet` = ZIP with `manifest.json` + raw binary arrays; plus a tiny recipe JSON | One world as JSON text would run to tens of MB and parse slowly |

## Architecture

&#91;embedded content: system architecture · browser + Go server\]

The cache is the hub. Stages write keyed outputs into it; Render and planetfile read from it. Nothing is written to disk, and the browser never computes simulation data: it requests textures by stage key and shades them.

## Data model

All data lives on two icosphere grids. Textures are produced only at the end, for display.

| Grid | Used by | Default level | Cells | Spacing on an Earth-size planet |
| --- | --- | --- | --- | --- |
| Tectonic | supercontinent, plates, drift | 6 (range 5–7) | 40,962 | \~110 km |
| Surface | detail, sea level, climate, erosion, rivers, biomes | 8 (range 7–9) | 655,362 | \~28 km |

Cells at level L = 10 × 4^L + 2. Each icosphere level nests inside the next one. That makes upsampling and multigrid solvers simple.

Grid struct (built once per level, kept in memory):

```go
type Grid struct {
    Level  int
    Pos    []Vec3     // unit vector per cell
    NbrOff []int32    // CSR: neighbours of i = Nbr[NbrOff[i]:NbrOff[i+1]]
    Nbr    []int32    // 5 or 6 per cell
    Area   []float32  // Voronoi cell area, steradians
    Tris   [][3]int32 // for barycentric sampling
    Hash   SpatialHash // 3D uniform buckets over [-1,1]^3
}
```

Fields are stored struct-of-arrays: one `[]float32` (or `[]uint8`/`[]uint16`) per field, indexed by cell.

| Field | Grid | Type | Unit |
| --- | --- | --- | --- |
| plate | tectonic | uint16 | plate id |
| crust | tectonic | uint8 | continental / oceanic |
| thickness | tectonic | float32 | km |
| elevation | both | float32 | m, against a fixed datum (not sea level) |
| crustAge | tectonic | float32 | Myr |
| orogeny | tectonic | uint8 | none / andean / collision / island arc / rift |
| boundary | tectonic | uint8 | convergent / divergent / transform (debug) |
| temperature A, B | surface | float32 | °C per half-year season |
| precipitation A, B | surface | float32 | mm per half-year |
| wind A, B | surface | 2 × float32 | east / north components |
| current | surface | 2 × float32 | east / north, relative |
| discharge | surface | float32 | runoff-weighted drainage |
| biome | surface | uint8 | biome id |

Precomputed per grid level:

- **Spatial hash** for nearest-particle and radius queries.
- **Tectonic → surface upsampling:** for each surface cell, its enclosing tectonic triangle + barycentric weights.
- **Pixel lookup** per texture size: for each equirectangular pixel, its enclosing surface triangle + barycentric weights. Rendering a layer then costs one weighted sum per pixel.

## Pipeline stages

Eleven stages run in a fixed order. Climate runs twice: a first pass to drive erosion, and a final pass on the eroded terrain.

&#91;embedded content: generation pipeline · 11 stages\]

| # | Stage | Reads | Own parameters | Writes |
| --- | --- | --- | --- | --- |
| 1 | supercontinent | tectonic grid | seed, land %, continental crust factor (default 1.35 × land %), craton count, coastline roughness | crust type, thickness, elevation, craton mask |
| 2 | plates | 1 | continental plate count (default 6), oceanic plate count (default 6), rift wiggle, speed range in cm/yr | plate id per cell, Euler pole + angular speed per plate, ocean crust ages |
| 3 | drift | 2 | steps, Myr per step, subduction and collision strength, drift erosion rate, snapshot interval | final tectonic fields, boundary types, snapshots |
| 4 | surface | 3 | surface level, detail noise amplitude and octaves | surface elevation |
| 5 | sea level | 4 | land % | sea level, ocean mask |
| 6 | climate (pass 1) | 5 | axial tilt, star strength | temperature, wind, currents, precipitation, for 2 seasons |
| 7 | erosion | 6 | iterations, erodibility K, exponent m, talus angle | eroded elevation, re-fitted sea level |
| 8 | climate (final) | 7 | same as stage 6 | final climate fields |
| 9 | hydrology | 8 | river threshold, lake evaporation factor | flow directions, discharge, rivers (polylines), lakes |
| 10 | biomes | 9 | threshold table (advanced) | biome id |
| 11 | render | any stage | texture size, layer | PNG layers + manifest, cached per (stage key, layer, size) |

What a change reruns:

- Seed or supercontinent params: everything.
- Land %: stage 1 (it sizes the continental crust) and everything after. Use the advanced "continental crust factor" lock if you only want to move sea level.
- Axial tilt or star strength: stages 6–10 only.
- River threshold: stages 9–10 only.

Go stage interface:

```go
type Stage interface {
    Name() string
    Version() int          // bump when the code changes
    Deps() []string
    ParamKeys() []string   // only these go into the cache key
    Run(ctx context.Context, in Inputs, p Params, rng *rand.Rand,
        progress func(frac float64, msg string)) (Output, error)
}
```

## Tectonics

Crust is a set of particles. Each particle belongs to a plate and is stored in that plate's local frame. A plate is a rigid body rotating about an Euler pole. Because rotation is rigid, particles never distort inside a plate. Crust is only created in gaps (ridges, rifts) and destroyed at subduction. The approach follows the idea in *Procedural Tectonic Planets* (Cortial et al., 2019), simplified.

### 1. Supercontinent

1. Place C craton centres (default 4) inside one spherical cap, Poisson-disc spaced with the stage RNG.
2. Continentalness per cell: s(p) = max over cratons of a smooth cap falloff, plus domain-warped fBm × roughness.
3. Choose the threshold by percentile, so exactly the target continental fraction is continental crust. Keep the main connected component; drop stray specks.
4. Initial crust: continental 35 km thick (cratons 40+ km), elevation +300 to +800 m plus noise. Oceanic 7 km. Ocean ages come in stage 2.

The default continental fraction is 1.35 × land %, because continental shelves sit underwater. Earth's 29 % land gives about 39 %.

### 2. Rifting into plates

1. Seed plates: Kc seeds inside the supercontinent, Ko seeds in the ocean, Poisson-disc spaced.
2. Grow plates with a multi-source Dijkstra over the tectonic grid. Edge cost = geodesic length × (1 + w\_craton · cratonMask) × (1 + w\_noise · fBm). Cratons are expensive to cross, so rift lines route around old cores and wiggle naturally.
3. Continental plates move away from the supercontinent centroid C. For a plate with centroid c, take the tangent direction d pointing away from C, then the pole ω = normalize(c × d). Add seeded jitter to the pole angle, and pick a speed from the configured range.
4. Oceanic plates move toward the supercontinent. That closes the world ocean and gives a subduction ring around the landmass.
5. Thin the continental crust within \~100 km of boundaries inside the supercontinent (rift valleys). These flood first.
6. Ocean crust age = distance to the nearest oceanic–oceanic boundary ÷ half the spreading rate.

### 3. Advection loop

Each plate p keeps an accumulated rotation quaternion q\_p. A particle's world position = q\_p · local position, so error never accumulates. Speed conversion: 1 cm/yr = 10 km/Myr, and angular speed = v / R.

Per substep:

1. **Move:** q\_p ← rot(ω\_p, speed\_p · Δt) · q\_p for every plate.
2. **Hash:** rebuild a 3D spatial hash of all particles' world positions (cell size = query radius).
3. **Sample:** for every tectonic grid cell, find the nearest particle per plate within r\_gap (default 1.0 × grid spacing).
4. **Classify each cell:**
   - No particle within r\_gap → **gap**. Spawn a new oceanic particle there: age 0, ridge depth, 7 km thick. Give it to the plate of the nearest particle.
   - Particles from 2+ plates within r\_overlap (default 0.5 × spacing) → **overlap**. Resolve it with the rules below.
   - Otherwise → owned by the nearest particle's plate.
5. **Resolve overlaps** serially, in cell-index order (keeps it deterministic).
6. **Apply uplift, ocean aging and drift erosion.**
7. Every snapshot interval: write the grid fields to a snapshot.

Substep size: Δt\_sub is chosen so the fastest plate moves at most 0.5 × grid spacing per substep. The user-facing "steps" stay in Myr.

### 4. Boundary interactions

| Meeting crust | Who yields | Effect |
| --- | --- | --- |
| Oceanic + continental | Oceanic subducts (particle deleted) | Trench on the ocean side; Andean uplift and volcanism on the continent |
| Oceanic + oceanic | Older (denser) crust subducts | Trench; island-arc uplift on the overriding plate |
| Continental + continental | Neither subducts | Particles merge: thickness adds, elevation rises by Airy isostasy (≈ 0.18 × added thickness, from (ρm − ρc) / ρm with 3300 and 2700 kg/m³). The colliding particle transfers to the larger plate (suture) |
| Diverging | — | Gaps fill with new ocean crust (ridge) |
| Sliding past | — | Nothing changes; marked as transform in the boundary layer |

**Subduction uplift.** Every subduction event adds its cell to a front list, together with the relative speed there. A multi-source Dijkstra from the front gives each overriding particle its distance d to the front, out to a maximum D. Uplift per substep:

```latex
\Delta z = U \cdot f(d) \cdot \frac{v_{rel}}{v_{max}} \cdot \left(1 - \frac{z}{z_{max}}\right) \cdot \Delta t
```

Here f(d) rises from 0 at the trench, peaks at the arc distance (default \~250 km), and falls to 0 at D (default \~1000 km). The last term saturates mountain height. Trench depth comes from distance to active fronts on the ocean side, and is recomputed at every snapshot rather than accumulated.

**Collision uplift** spreads the thickening over a radius (default \~500 km) with a falloff. That produces broad plateaus behind the collision line.

**Plate feedback.** Continental collision cuts both plates' speeds in proportion to the colliding boundary length. Once their relative speed drops below a threshold, merge the two plates. The new angular velocity is the area-weighted mean of the two.

### 5. Ocean aging and drift erosion

- Ocean depth follows the plate cooling model: depth ≈ 2500 + 350 · √age metres, clamped near 6500 m. Ridges come out shallow and old basins deep, without any extra rules.
- Continental relief decays slowly: z ← z − e · z · Δt for z > 0. Old mountain belts wear down while young ones stay sharp.

### 6. Parallelism and cost

Move, hash and sample run in parallel over fixed index chunks. Each chunk writes only its own indices. Overlap resolution, plate transfers and merges run serially in index order. A substep is O(N), with N ≈ 41k at the default level.

### 7. Snapshots

Every k steps, store elevation (int16, metres), plate id (uint16) and crust type (uint8) on the tectonic grid: about 0.2 MB per frame. The backend renders each frame to a 1024 × 512 texture and announces it over the WebSocket, so the frontend's timeline scrubber can play the drift.

Later additions: slab pull (plates accelerate toward their subducting edges), new rifts opening mid-simulation, and hotspot island chains.

## Climate

Climate is computed for two half-year seasons: A (northern summer) and B (northern winter). Each step feeds the next: insolation → temperature → winds → currents → sea-surface temperature anomalies → moisture and precipitation. Two seasons are enough to get seasonal range, monsoon-like dry seasons and Mediterranean dry summers. Switch to 12 months later if biomes need it.

### Insolation

Daily-mean top-of-atmosphere insolation at latitude φ and solar declination δ:

```latex
Q = \frac{S_0}{\pi}\left(h_0 \sin\varphi \sin\delta + \cos\varphi \cos\delta \sin h_0\right), \quad \cos h_0 = -\tan\varphi \tan\delta
```

Clamp cos h0 to \[−1, 1\] to cover polar day and polar night. Declination δ = tilt · sin(2πt). Season A averages t over the half-year centred on the June solstice; season B, the December one. Annual mean = average of 24 samples. S0 = 1361 W/m² × star strength. Orbital eccentricity is ignored in v1.

### Temperature

1. Base: T = a + b · Q. Calibrate a and b so star strength 1.0 gives Earth-like annual means (equator about 27 °C, poles about −25 °C).
2. Lapse rate: −6.5 °C per km above sea level.
3. Continentality: scale each cell's seasonal swing (A vs B) by its upwind distance to ocean, from \~0.3 at the coast to 1.0 deep inland.
4. Ocean currents: add the coastal SST anomaly (below), carried inland by onshore wind with a falloff over a few hundred km.
5. Heat transport: a few Laplacian smoothing iterations.

### Winds

1. Thermal equator (ITCZ) = 0° shifted toward the summer hemisphere by k · δ. Use a larger k over land.
2. Three cells per hemisphere, measured from the ITCZ: 0–30° trade winds (easterly, toward the equator), 30–60° westerlies (poleward), 60–90° polar easterlies. Speeds blend smoothly across the band edges.
3. Vertical motion flag: rising air at the ITCZ and near 60°, sinking air near 30° and at the poles. Precipitation reads this, which puts deserts under the subtropical highs.
4. Terrain: where the wind runs into a steep slope above \~2 km, rotate part of it along the contour. Moisture is still lifted (see orographic rain).
5. Later: monsoon pull from summer thermal lows over large landmasses (a pressure anomaly from the land–sea temperature contrast).

Planet radius and rotation rate are fixed to Earth's values and not exposed, so three cells per hemisphere always holds.

### Ocean currents

Solve the Stommel model for a streamfunction ψ over the ocean, using the annual-mean wind stress τ:

```latex
r\,\nabla^2\psi + \beta\,\frac{\partial \psi}{\partial x} = \hat{z} \cdot (\nabla \times \boldsymbol{\tau}), \quad \beta = \frac{2\Omega\cos\varphi}{R}
```

- **One constant per landmass.** ψ is constant along each coast, but every separate landmass gets its own constant. Pin the largest landmass at ψ = 0. The difference in ψ between two landmasses equals the total water transport flowing between them, so islands get flow around them.
- **Island rule fixes each constant.** Integrate the momentum equation along a landmass's coast. The pressure term integrates to zero around a closed loop, and the Coriolis term vanishes because no water crosses the coast. What is left: friction balances wind, r · ∮ u · dl = ∮ τ · dl, one equation per landmass.
- **Solve by superposition.** Solve ψ₀ with the wind forcing and ψ = 0 on every coast. For each landmass k, solve ψ\_k with no forcing, ψ = 1 on coast k and 0 on all others. Then ψ = ψ₀ + Σ c\_k ψ\_k, and the island rule gives a small K × K linear system for the c\_k.
- **Cost.** K + 1 SOR solves on the level-6 grid, then upsample. The ψ\_k depend only on the land mask, so cache them alongside sea level. A climate tweak reruns only ψ₀ and the small system.
- **Small islands.** Drop landmasses below a size threshold (default 4 cells) from the current solve's land mask, so water flows through them. That keeps K in the tens.
- **Circumpolar currents** come out of this for free. A polar continent is just another landmass, and its ψ difference from the rest is the circumpolar transport. Linear friction overestimates that transport, so raise r in latitude bands with no land barrier (tunable).
- **Poles.** The icosphere has no pole singularity. β = 0 at the poles, so the eastward-derivative term vanishes exactly where "east" is undefined. Compute the east vector with a fallback within one cell of a pole.
- Currents = the rotated gradient of ψ. The β term creates gyres with strong, narrow western boundary currents (Gulf Stream–like) for free.
- SST: start from the latitude baseline, advect it along the currents semi-Lagrangian style with relaxation back toward the baseline. Anomaly = SST − baseline. Warm currents run poleward on western ocean edges, cold ones equatorward on eastern edges.

### Moisture and precipitation

Run per season, with semi-Lagrangian advection of humidity q along the wind until it is steady (about 50–200 iterations):

1. **Evaporation over ocean:** E = e0 · exp(0.07 · SST). That is roughly 7 % more per °C (Clausius–Clapeyron).
2. **Advect** q upstream along the wind.
3. **Precipitation:** P = q · (k\_base + k\_rise · rising + k\_oro · max(0, w · ∇h)) + max(0, q − q\_sat(T)). Subtract P from q.
4. **Land recycling:** return a fraction of land precipitation to q (default 0.3), so moisture reaches continental interiors.

Rain shadows come out of step 3 on their own: air loses its moisture on the windward slope. Calibrate the constants so the global mean lands near Earth's roughly 1000 mm/yr.

To keep the iteration fast, run precipitation on level 7 and upsample to the surface grid.

## Hydrology, erosion and biomes

Erosion runs on the surface grid, driven by the first-pass rainfall. Rivers and lakes are then traced on the final terrain with the final climate. Biomes classify last.

### Erosion (stage 7)

Land cells only; ocean cells stay fixed.

1. **Remove pits:** priority-flood with an epsilon gradient (Barnes, Lehman & Mulla, 2014), so every cell drains to the sea.
2. **Receivers:** each cell's steepest-descent neighbour.
3. **Stack order:** order cells from outlets upstream (Braun & Willett, 2013).
4. **Drainage:** runoff = max(0, P − ET(T)), accumulated downstream into a weighted area A.
5. **Stream power, implicit (FastScape style):** walk the stack from the outlets and set h\_i ← (h\_i + F · h\_r) / (1 + F), with F = K · A^m · Δt / L. Defaults m = 0.5, n = 1. This is O(N) per iteration and stable for any Δt.
6. **Thermal erosion:** where a slope exceeds the talus angle, move material downhill.
7. Repeat for the configured iterations, then re-fit sea level so land % stays exact.

Sediment deposition (deltas, alluvial plains) is left for later.

### Hydrology (stage 9)

1. Priority-flood again, this time to find depressions.
2. **Lakes:** a depression becomes a lake, filled to its spill height, when inflow covers evaporation over its surface (E\_lake = e1 · max(0, T)). Otherwise it becomes a dry basin or salt flat (endorheic).
3. **Discharge:** runoff accumulated along the flow directions.
4. **Rivers:** cells above the discharge threshold. Trace them from sources down to the ocean or a lake, simplify them into polylines, and give each vertex its discharge and Strahler order (used for line width). Coordinates are lon/lat.

### Biomes (stage 10)

Rules run top to bottom; the first match wins. Desert and steppe use the Köppen dryness threshold P\_th (mm/yr), which scales with temperature, so hot regions need more rain to count as wet:

- P\_th = 20 · T\_mean + 280 when most rain falls in the warm season
- P\_th = 20 · T\_mean + 140 when rain is even across the year
- P\_th = 20 · T\_mean when most rain falls in the cold season

| Biome | Rule (first match wins; thresholds are starting values) |
| --- | --- |
| Ocean / shelf | below sea level; shelf when depth < 200 m |
| Sea ice (seasonal / perennial) | ocean with season SST < −1.8 °C in one / both seasons |
| Ice sheet | warm-season T < 0 °C |
| Tundra / alpine | warm-season T 0–10 °C; called alpine when elevation is the cause (> 2000 m) |
| Hot / cold desert | P < 0.5 · P\_th; hot when T\_mean ≥ 18 °C |
| Steppe | P < P\_th |
| Wetland | flat, high discharge, P > ET |
| Tropical rainforest | cold-season T ≥ 18 °C, no dry season |
| Tropical seasonal forest | cold-season T ≥ 18 °C, dry season, P ≥ 1500 mm |
| Savanna | cold-season T ≥ 18 °C, dry season, P < 1500 mm |
| Boreal forest (taiga) | cold-season T < −3 °C |
| Mediterranean shrubland | warm-season P < ⅓ of cold-season P |
| Temperate rainforest | P > 1500 mm, cold-season T > 0 °C |
| Temperate forest / grassland | remainder; forest when P ≥ 750 mm |

Keep the table in a JSON file that the backend loads, so you can tune biomes without touching code. The table's hash goes into stage 10's cache key.

## Determinism and caching

Every stage is a pure function of (its own params, its upstream outputs, its seed). That one rule gives you reproducibility and the cache at the same time.

### Determinism rules

- **Seeds:** the UI accepts any text and hashes it to a uint64 master seed. Each stage gets its own generator: `rand.New(rand.NewPCG(seed, hash(stageName, version)))` from `math/rand/v2`. Adding random calls to one stage never shifts another.
- **Noise:** OpenSimplex2, 3D, sampled at unit-sphere positions (no seams), with permutations from derived seeds.
- **Parallel loops:** split cells into fixed index chunks; each chunk writes only its own indices. Do reductions (sums, percentiles) serially or in fixed chunk order.
- **No map iteration in computation.** Go randomises map order. Sorts break ties by cell index.
- **Floating point:** Go may fuse `x*y + z` into one FMA instruction on arm64, but not on amd64. Results are identical on the same architecture, but can differ across architectures, and the drift amplifies small differences. Mitigation: the full `.planet` export stores the computed data, so importing never depends on recomputing. A recipe import warns when the engine version or architecture differs.
- **Golden tests:** CI hashes every stage's output for 3 fixed seeds and fails on any change. Intended changes come with a version bump.

### Cache

- **Key:** key\_s = SHA-256(stage name, stage version, canonical JSON of the stage's own params, upstream keys). Only params the stage actually reads go in, so changing river threshold leaves the drift key untouched.
- **Store:** in-memory LRU with a byte budget (default 2 GB). Each entry holds the stage output, plus its rendered layers keyed by (layer, size).
- **Single-flight:** concurrent requests for the same key compute once (`golang.org/x/sync/singleflight`).
- **Job limit:** a semaphore lets 1–2 pipelines run at once; the rest queue. Jobs carry a `context.Context`, so cancelling stops work between substeps.
- **Invalidation:** bump a stage's `Version()` when its code changes. Its key changes, and every downstream key with it.
- **Restart:** the cache starts cold. Nothing is lost, because users hold their own `.planet` files.

## API

The API is stateless apart from the cache. Every URL that returns data is addressed by a stage key, so responses can be cached forever (`Cache-Control: immutable`). Built on Go 1.22+ `net/http` routing patterns, with `github.com/coder/websocket` for the WebSocket.

| Method | Path | Purpose |
| --- | --- | --- |
| POST | `/api/plan` | Body: seed + params. Returns every stage key, plus whether it is cached. The UI uses this to mark stages fresh or stale without running anything |
| POST | `/api/jobs` | Body: seed + params + `through` (e.g. `"biomes"`). Returns jobId + stage keys |
| WS | `/api/jobs/{id}/events` | Stage started, progress, done; drift frame ready; errors |
| DELETE | `/api/jobs/{id}` | Cancel a job |
| GET | `/api/stages/{key}/manifest` | Layers available, decode ranges, sea level, plate table, stats |
| GET | `/api/stages/{key}/layers/{layer}?size=2048` | PNG texture |
| GET | `/api/stages/{key}/frames/{n}?layer=elevation` | Drift frame PNG |
| GET | `/api/stages/{key}/rivers` | River polylines JSON |
| GET | `/api/export?key={key}&kind=full` | Download a `.planet` file (`kind=recipe` for the JSON recipe) |
| POST | `/api/import` | Multipart upload. Returns params + stage keys |

Event example:

```json
{"type":"progress","stage":"drift","key":"9f3c…","frac":0.42,"msg":"step 84/200"}
{"type":"frame","stage":"drift","key":"9f3c…","n":84,"myr":168}
{"type":"done","stage":"biomes","key":"c71a…"}
```

### Layer encodings

Textures are equirectangular: 2048 × 1024 by default, 4096 × 2048 for high quality. Values are interpolated barycentrically from the surface grid. Decode ranges come in the manifest.

| Layer | PNG format | Encoding |
| --- | --- | --- |
| elevation | 16-bit gray | (m + 12000) / 24000 · 65535 (\~0.37 m steps) |
| temperature A / B / mean | 16-bit gray | (°C + 80) / 160 |
| precipitation A / B / annual | 16-bit gray | linear 0–8000 mm, clamped |
| normals | RGB8 | world-space normal of the terrain on the sphere |
| plate, crust, boundary, orogeny, biome | 8-bit gray | category id; sample with nearest filtering |
| wind A / B, current | RGBA8 | R, G = east / north scaled to ±1; B = speed |
| ocean / lake mask | 8-bit gray | 0 land, 1 ocean, 2 lake |

The standard library's `image/png` writes 16-bit gray (`image.Gray16`), so no external image library is needed.

## Export and import

There are two downloads. The full `.planet` file is the real save; the recipe is a tiny way to share a seed and settings.

| Download | File | Size | Import behaviour |
| --- | --- | --- | --- |
| Full world | `.planet` (ZIP) | \~6 MB raw without drift frames, \~18 MB with 100 frames, smaller after DEFLATE | Restores the expensive stages directly and recomputes the cheap ones in seconds |
| Recipe | `.planet.json` | \~1 KB | Reruns the whole pipeline. Identical on the same architecture and engine version |

Sizes are for the default grid levels (6 and 8).

Full file layout:

```
world.planet (ZIP)
├─ manifest.json          format + engine version, seed, params, stage keys,
│                         grid levels, field index (name, dtype, length, file)
├─ drift/plate.bin        uint16 per tectonic cell
├─ drift/crust.bin        uint8
├─ drift/thickness.bin    float32, little-endian
├─ drift/elevation.bin    float32
├─ drift/age.bin          float32
├─ drift/orogeny.bin      uint8
├─ surface/elevation.bin  float32 per surface cell (before erosion)
├─ erosion/elevation.bin  float32 (after erosion) + sea level in the manifest
├─ frames/0000.bin …      optional drift snapshots (int16 elevation, uint16 plate, uint8 crust)
└─ preview.png            512 × 256 thumbnail
```

Why ZIP with binary arrays rather than JSON: float32 takes 4 bytes against \~10 characters of JSON text, DEFLATE shrinks it further, and reading it back is a straight copy into a slice. The manifest stays JSON, so the file is still easy to inspect.

Import flow:

1. Check the format version and refuse unknown versions.
2. Validate every array: its length must equal the cell count for the stated grid level, and its dtype must match the field index.
3. Recompute stage keys from the stored params. Insert the stored drift, surface and erosion outputs into the cache under those keys.
4. Run climate (final), hydrology and biomes, which take seconds. After that the world behaves exactly like a freshly generated one: tweak climate and only climate onward reruns.

Upload safety: cap uploads (e.g. 100 MB), cap the total decompressed size (zip-bomb guard), and reject paths outside the expected names.

## Frontend

Both views share one GLSL colouring module. The globe and the map only differ in how a screen pixel finds its longitude and latitude.

### Shared shading

A `ShaderMaterial` takes the layer textures plus the manifest's decode ranges. It handles:

- colour ramps: hypsometric elevation, ocean depth, temperature, precipitation, plus a biome palette
- hillshade from the normal map
- a sea-level uniform
- a season uniform (A / B / annual)

All of this lives in one GLSL chunk, `shading.glsl`, that both views include.

### 3D globe

- Geometry: `IcosahedronGeometry` with high detail. The vertex shader computes lon/lat from the vertex direction, samples elevation, and displaces it. An exaggeration slider is on by default (real relief is invisible at globe scale).
- The fragment shader recomputes lon/lat from the interpolated direction, so UVs never cross the antimeridian.
- Sample with `textureGrad`, using derivatives from the direction vector (or with LOD 0). That avoids the one-pixel seam where atan2 wraps.
- `OrbitControls`; optional atmosphere rim and a sun direction tied to the season.

### 2D map

- A full-screen quad. The fragment shader inverse-projects screen → lon/lat, then calls the same shading chunk. Pan and zoom are uniforms.
- Equirectangular in v1. Mollweide and Robinson are just other inverse-projection functions, added later.

### Overlays

- **Rivers:** `Line2` fat lines, width from Strahler order. On the globe they sit slightly above the surface; on the map they are projected and split at the antimeridian.
- **Wind and currents:** an arrow-glyph grid in v1. Animated GPU particles advected through the velocity texture later.
- **Plate debug:** plate colours, boundary types, velocity arrows at plate centroids.

### Panels (Tweakpane)

- Seed field + randomise button.
- One folder per stage. Each shows a status chip (cached / stale / running / error), driven by `/api/plan` and the WebSocket.
- Generate button (runs through biomes), Cancel button.
- Layer picker, season toggle, view toggle (globe / map).
- Drift timeline: scrubber + play, through the snapshot frames.
- Export (full / recipe) and Import buttons.

Keep the current seed + params in the URL hash. A shared link is then a recipe, still without accounts.

## Repo structure

One repo and one Docker image. The Go binary embeds the built frontend with `go:embed`, so a single container serves both. That fits the existing registry → Portainer webhook deploy flow behind Nginx Proxy Manager.

```
planet/
├─ backend/
│  ├─ cmd/server/main.go
│  ├─ internal/
│  │  ├─ geo/          Vec3, quaternions, geodesic distance
│  │  ├─ grid/         icosphere build, CSR neighbours, spatial hash, pixel lookup
│  │  ├─ noise/        OpenSimplex2 3D, fBm, domain warp
│  │  ├─ rng/          seed derivation
│  │  ├─ par/          deterministic chunked parallel-for
│  │  ├─ pipeline/     Stage interface, keys, LRU cache, singleflight, job runner
│  │  ├─ stages/
│  │  │  ├─ supercontinent/
│  │  │  ├─ plates/
│  │  │  ├─ drift/     particles, sampling, boundaries, uplift, snapshots
│  │  │  ├─ surface/
│  │  │  ├─ sealevel/
│  │  │  ├─ climate/   insolation, temperature, wind, currents, precip
│  │  │  ├─ erosion/
│  │  │  ├─ hydrology/
│  │  │  └─ biomes/    rules engine + biomes.json
│  │  ├─ render/       rasterise fields → PNG, normals, frames
│  │  ├─ planetfile/   .planet ZIP read/write, validation
│  │  └─ api/          HTTP handlers, WebSocket hub
│  └─ testdata/golden/  per-stage output hashes for fixed seeds
├─ frontend/
│  ├─ src/
│  │  ├─ api/          REST + WS client, types
│  │  ├─ shaders/      shading.glsl, globe.vert/frag, map.frag, projections.glsl
│  │  ├─ globe/        three.js scene, controls
│  │  ├─ map2d/        quad renderer, pan/zoom
│  │  ├─ overlays/     rivers, wind glyphs, plate debug
│  │  └─ ui/           tweakpane panels, timeline, status chips
│  └─ vite.config.ts
├─ Dockerfile        multi-stage: node build → go build → distroless
└─ .github/workflows/deploy.yml
```

Go dependencies stay minimal: `github.com/coder/websocket` and `golang.org/x/sync`. Everything else comes from the standard library.

## Milestones

Build serially. Each milestone ends at a gate that must pass before the next starts. Expect M3 (drift) to take the most time, so build its debug views first.

1. **M0 — Skeleton.** Go server, icosphere grid, one noise field rendered to a texture; frontend globe + 2D map showing it.
   - Gate: the same texture shows on both views, with no seam at the antimeridian and no pinching at the poles.
2. **M1 — Pipeline and cache.** Stage interface, keys, LRU, singleflight, job runner, WebSocket progress, `/api/plan`, stage status chips.
   - Gate: changing a downstream param reruns only downstream stages (checked in the logs); golden-hash test in CI.
3. **M2 — Supercontinent and plates.** Cratons, percentile threshold, Dijkstra rift partition, Euler poles, ocean ages. Layers: crust, plate, velocity arrows.
   - Gate: exact continental fraction; rifts visibly avoid cratons; same seed gives the same hash.
4. **M3 — Drift (real advection).** Particles in plate frames, spatial hash, gap fill, subduction, collision and suturing, uplift, ocean aging, plate merging, snapshots + timeline scrubber.
   - Gate: a 200 Myr run at level 6 finishes in under a minute on the server; collision belts, Andean margins, trenches and ridges appear where the boundary types say; particle count stays within ±10 % of the cell count.
5. **M4 — Surface and sea level.** Upsampling, detail noise, percentile sea level.
   - Gate: land % within 0.1 % of the target.
6. **M5 — Climate.** Insolation, temperature, winds, Stommel currents, SST anomalies, moisture advection.
   - Gate (visual): subtropical deserts on western continental coasts, rain shadows behind ranges, warm western boundary currents, wet ITCZ belt.
7. **M6 — Erosion and hydrology.** Priority-flood, FastScape erosion, final climate pass, lakes, river polylines.
   - Gate: every river ends in the ocean or a lake; no undrained pits remain; eroded terrain shows dendritic valleys.
8. **M7 — Biomes and final rendering.** Rules engine + JSON table, palette, hillshade, rivers in both views.
9. **M8 — Export and import.** `.planet` + recipe, validation, upload limits.
   - Gate: export → import → every layer is byte-identical.
10. **M9 — Extras.** Mollweide/Robinson, wind and current particles, slab pull, mid-simulation rifts, hotspots, monsoons, 12-month climate.

The under-a-minute drift target is a goal to measure against, not an estimate.

## Risks and open questions

Risks:

- **Drift tuning is the hard part.** The r\_gap and r\_overlap radii, the uplift profile and the collision rules interact. Ship the boundary-type and velocity debug layers in M2, before writing M3.
- **Particle density drift.** Repeated spawning in gaps and merging in collisions can thin or crowd regions. If the ±10 % gate fails, add a periodic full resample of every plate to the grid (e.g. every 50 steps).
- **Cross-architecture float differences.** These only matter for recipe imports; full `.planet` files are unaffected.
- **Circumpolar transport tuning.** With linear friction, circumpolar currents come out too strong unless r is raised in open latitude bands. This needs visual tuning in M5.
- **Land % reruns the drift,** because it sizes the continental crust in stage 1. The advanced crust-factor lock covers sea-level-only tweaks.

Open questions:

- [ ] Is the default tectonic level 6 (110 km) detailed enough, or should the default be level 7 at roughly 4× the drift cost?
- [ ] Should biomes move to 12-month climate in v1, if two-season Köppen-lite looks too coarse?
- [ ] Should exported worlds embed the drift frames by default, or only on request?
