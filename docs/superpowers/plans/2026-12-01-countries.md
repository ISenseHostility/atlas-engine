# Countries Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a 12th pipeline stage that splits the land into countries with capitals, and show it as a Countries layer and a Borders switch.

**Architecture:** A new Go package `stages/countries` picks capitals from the habitability score, grows all countries at once with one terrain-aware shortest-path sweep, then tidies the result into a `world.Countries` output. The server renders it as one 8-bit category layer, `country`. The frontend fills it through the existing category mode, draws border lines in the shared shader from a second category texture, and marks capitals with a line overlay.

**Tech Stack:** Go 1.27 (stdlib only), TypeScript, three.js, GLSL, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-01-countries-design.md`. Read it first; this plan argues from it.

## Global Constraints

- The existing stages' outputs must not change. No edits inside `stages/habitability` or any earlier stage. The existing entries in `backend/testdata/golden/*.json` stay byte-identical.
- Country ids in the layer: `0` water (ocean or lake), `1` to `250` countries, `255` unclaimed land.
- The stage is a pure function of its params and upstream outputs. It uses no randomness: ignore the `*rand.Rand` argument. Never iterate a Go map where order can reach the output.
- The nine setting keys, labels, ranges and defaults are exactly those in the spec's Settings table.
- The `.planet` file layout and the link format do not change. `planetfile.FormatVersion` and `EngineVersion` stay as they are.
- `go` is not on PATH. In Bash, start Go commands with `export PATH="/c/Users/saxja/sdk/go1.27.4/bin:$PATH"`. Run Go commands from `backend/`, npm commands from `frontend/`.
- Commit steps run only if the person has approved committing for this work (the repo has no commits yet and everything is untracked on `master`). If not approved, skip them.

## Review Focus

Conditions the spec implies that are most likely to bite, each pinned by a test in the task named:

1. **No habitable land** (a frozen or nearly ocean-covered world): the stage returns zero countries, an empty table and finite stats. No panic, no division by zero. → Task 4, `TestNoHabitableLandGivesNoCountries`.
2. **More countries asked for than fit** (250 on a small world): fewer are returned, ids are gap-free, and the dissolve loop ends. → Task 4, `TestTooManyCountriesStillEnds`.
3. **Settings at their extremes** (every barrier 0; every setting at its maximum; sea reach 0): every step cost is finite and above zero, and the output still obeys the id rules. → Task 3, `TestStepCostStaysPositive`; Task 5, `TestCountriesAtSettingExtremes`.
4. **Borders switched on before countries exist** (mid-generation, after a cancel, while scrubbing the drift timeline): nothing is fetched and no line is drawn. → Task 6, `bordersVisible` test.
5. **A capital at a pole or on the antimeridian:** its marker has finite coordinates. → Task 6, `capitalRing` test.

## File Structure

| File | Responsibility |
| --- | --- |
| `backend/internal/pipeline/params.go` (modify) | the nine settings |
| `backend/internal/world/world.go` (modify) | `Countries`, `CountryInfo`, `CountryStats`, id constants |
| `backend/internal/stages/countries/land.go` (create) | the stage's view of its inputs, and its settings |
| `backend/internal/stages/countries/capitals.go` (create) | picking capitals and their strength |
| `backend/internal/stages/countries/grow.go` (create) | step cost and the growth sweep |
| `backend/internal/stages/countries/tidy.go` (create) | wilderness, specks, dissolving, numbering, colours, figures, `build` |
| `backend/internal/stages/countries/countries.go` (create) | the `Stage` type: reads upstream outputs, calls `build` |
| `backend/internal/stages/countries/countries_test.go` (create) | unit tests on synthetic worlds |
| `backend/internal/stages/countries_test.go` (create) | tests through the real pipeline |
| `backend/internal/stages/stages.go`, `render/render.go`, `api/api.go`, `api/api_test.go`, `cmd/planetgen/main.go` (modify) | wiring |
| `frontend/src/countries.ts` + `countries.test.ts` (create) | pure helpers: colours, readout text, legend text, visibility, marker shape |
| `frontend/src/api/client.ts`, `ui/stages.ts`, `ui/format.test.ts`, `ui/toolbar.ts`, `ui/legend.ts`, `shading.ts`, `shaders/shading.glsl`, `overlays/rivers.ts`, `main.ts` (modify) | layer, switch, lines, capitals, readout |
| `README.md` (modify) | pipeline table, usage, Countries section |

---

### Task 1: Settings and output type

**Files:**
- Modify: `backend/internal/pipeline/params.go`, `backend/internal/world/world.go`
- Test: `backend/internal/pipeline/pipeline_test.go`, `backend/internal/planetfile/planetfile_test.go`

**Interfaces:**
- Produces, in `pipeline.Params` (JSON key in brackets): `CountryCount int` (`countryCount`), `CapitalSpread` (`capitalSpread`), `Wilderness` (`wilderness`), `MountainBarrier` (`mountainBarrier`), `RiverBarrier` (`riverBarrier`), `SeaReach` (`seaReach`), `WastelandBarrier` (`wastelandBarrier`), `RiverTravel` (`riverTravel`), `HeartlandAdvantage` (`heartlandAdvantage`); all `float64` but the first.
- Produces, in `world`:

```go
const (
	CountryWater     uint8 = 0   // ocean or lake
	CountryUnclaimed uint8 = 255 // land without a country
	MaxCountries           = 250
)

type CountryInfo struct {
	ID           int     `json:"id"` // 1…N, the value in Countries.Country
	Capital      int32   `json:"-"`  // surface cell
	CapitalLon   float64 `json:"lon"` // degrees
	CapitalLat   float64 `json:"lat"`
	AreaKm2      float64 `json:"areaKm2"`
	Habitability float64 `json:"habitability"` // area-weighted mean over its scored land
	Color        int     `json:"color"`        // colour index; land neighbours never share one
}

type CountryStats struct {
	Countries   int     `json:"countries"`
	ClaimedPct  float64 `json:"claimedPct"` // share of land (lakes excluded) that has a country
	LargestKm2  float64 `json:"largestKm2"`
	SmallestKm2 float64 `json:"smallestKm2"`
}

type Countries struct {
	Level   int
	Country []uint8
	Table   []CountryInfo
	Stats   CountryStats
}
```

- [ ] **Step 1: Write the failing test** `TestCountrySettings` in `pipeline_test.go`:

```go
d := Defaults()
// spec table, in order
if d.CountryCount != 40 || d.CapitalSpread != 0.6 || d.Wilderness != 0.10 || d.MountainBarrier != 1 ||
	d.RiverBarrier != 1 || d.SeaReach != 300 || d.WastelandBarrier != 1 || d.RiverTravel != 0.5 || d.HeartlandAdvantage != 0.5 { t.Fatalf(...) }
d.CountryCount, d.SeaReach, d.Wilderness = 999, -5, 2
n := Normalize(d)
if n.CountryCount != 250 || n.SeaReach != 0 || n.Wilderness != 1 { t.Fatalf(...) }
count := 0 // specs with Stage == "countries"
// want 9, of which exactly wastelandBarrier, riverTravel, heartlandAdvantage are Advanced
```

  And `TestRecipeWithoutCountrySettings` in `planetfile_test.go`: a recipe written before this change still opens with the defaults.

```go
raw := []byte(`{"format":"planet-recipe","formatVersion":1,"engine":"1.0.0","arch":"amd64","params":{"seed":"old"}}`)
p, _, err := ReadRecipe(raw)
// err == nil, p.Seed == "old", p.CountryCount == 40, p.SeaReach == 300
```

- [ ] **Step 2: Run it.** `go test ./internal/pipeline ./internal/planetfile -run "TestCountrySettings|TestRecipeWithoutCountrySettings"` → FAIL (unknown fields).
- [ ] **Step 3: Add the fields and specs** to `params.go` after the habitability block, `Stage: "countries"`. Ranges and steps: `countryCount` int 2–250 step 1; `capitalSpread` 0–1 step 0.05; `wilderness` 0–1 step 0.01; the three barriers 0–5 step 0.1; `seaReach` 0–2000 step 50; `riverTravel` and `heartlandAdvantage` 0–1 step 0.05. Labels from the spec table. Hints, one line each, in the plain style of the neighbouring hints (for example `countryCount`: "the map may hold fewer if the land runs out of room").
- [ ] **Step 4: Add the types to `world.go`**, plus `SizeBytes()` (`len(Country) + 64*len(Table)`) and `HashTo` (the `Country` bytes, then each row's `Capital` as little-endian int32).
- [ ] **Step 5: Run** `go test ./internal/pipeline ./internal/world ./internal/planetfile` → PASS. `go build ./...` → clean.
- [ ] **Step 6: Commit** `feat: country settings and output type`.

---

### Task 2: Picking capitals

**Files:**
- Create: `backend/internal/stages/countries/land.go`, `capitals.go`, `countries_test.go`

**Interfaces:**
- Produces:

```go
// land is everything the stage reads, one entry per surface cell.
type land struct {
	g         *grid.Grid
	height    []float32 // m above sea level; 0 on water
	water     []bool    // ocean or lake
	scored    []bool    // has a habitability score
	score     []float32 // 0…1; 0 where not scored
	receiver  []int32   // downstream cell, -1 for none
	discharge []float32 // m³/s
}

type settings struct {
	count                                  int
	spread, wilderness                     float64
	mountain, river, wasteland             float64
	riverTravel, heartland, seaReachKm     float64
}

func settingsFrom(p pipeline.Params) settings

type capital struct {
	cell     int32
	strength float64 // 0…1, relative to the strongest
}

// pickCapitals returns up to s.count capitals in pick order, and the spacing
// in km the claimable land would give if they were laid out evenly.
func pickCapitals(l *land, s settings) (caps []capital, spacingKm float64)
```

- Test helper, in `countries_test.go`, used by Tasks 2 to 4:

```go
// flatLand is a sphere of level-5 land, 100 m high, score 0.5 everywhere, no rivers.
func flatLand() *land
func defaults() settings // settingsFrom(pipeline.Defaults())
func cellAt(g *grid.Grid, x, y, z float64) int32 // g.Nearest of the normalised vector
```

- [ ] **Step 1: Write the failing tests.**
  - `TestCapitalsTakeTheBestLand`: on `flatLand`, set `score = 1` at `cellAt(1,0,0)` and `cellAt(-1,0,0)`; `count = 2`. Want exactly those two cells, the lower cell index first, both `strength > 0`, the larger equal to 1.
  - `TestCapitalsKeepApart`: `count = 30`, `spread = 1`. Want 30 capitals, no two closer than `0.2 * spacingKm` (great-circle). With `spread = 0`, still no two closer than `max(3*g.SpacingKm(), 0.2*spacingKm)`.
  - `TestCapitalsNeedHabitableLand`: `wilderness = 0.6` on `flatLand` (score 0.5) → no capitals. All cells `water` → no capitals, `spacingKm == 0`.
- [ ] **Step 2: Run** `go test ./internal/stages/countries` → FAIL (undefined).
- [ ] **Step 3: Implement `pickCapitals`.**

```
candidates: land, scored, score > 0 and score >= wilderness
A  = area of candidates in km²        (g.Area is in steradians; × EarthRadiusKm²)
L  = sqrt(A / count)                  → spacingKm
R  = spread × L
Dmin = max(3 × g.SpacingKm(), 0.2 × L)
crowd(d) = 0            if d < Dmin
         = 1            if R <= 0
         = 1 − exp(−(d/R)²) otherwise      d = great-circle km to the nearest capital so far (+Inf before the first)
pick     = the candidate with the highest score × crowd(d), which must be > 0; ties → lower cell index
strength = Σ area × score over scored land within 0.5 × L of the capital, divided by the largest such sum
```

Keep one `nearest []float64` array and lower it after each pick (`par.For`). The pick itself is a plain sequential scan.

- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: pick country capitals`.

---

### Task 3: Growth

**Files:**
- Create: `backend/internal/stages/countries/grow.go`
- Test: `backend/internal/stages/countries/countries_test.go`

**Interfaces:**
- Consumes: `land`, `settings`, `capital`, `flatLand`, `defaults`, `cellAt` (Task 2).
- Produces:

```go
// stepCost is the effort, in km, of carrying a claim from cell i to its
// neighbour j, d km away. Always finite and above zero.
func stepCost(l *land, s settings, i, j int32, d float64) float64

// grow gives each cell the index in caps of the capital that reaches it most
// cheaply, or -1 where none does. Water cells carry an owner too: claims pass
// through them.
func grow(l *land, s settings, caps []capital, spacingKm float64) []int16
```

- [ ] **Step 1: Write the failing tests.**
  - `TestBorderSettlesOnTheRidge`: on `flatLand`, raise `height` to 6000 where `0.25 < Pos.X < 0.35` (a closed ring of mountains around the +X pole). Capitals by hand: `{cellAt(1,0,0), 1}` and `{cellAt(-1,0,0), 1}`, `heartland = 0`, `spacingKm = 5000`. With `mountain = 0`: at least 90% of the cells with `0.1 < Pos.X < 0.2` belong to capital 0 (the border is the midline). With `mountain = 5`: at least 95% of those cells belong to capital 1, and every cell with `Pos.X > 0.4` to capital 0 (the border is the ridge). Shares, not "every cell", because paths that hop between cell centres run up to about 15% long depending on direction.
  - `TestRiversUniteAndDivide`: `stepCost` on `flatLand` with a river of 30,000 m³/s on cells `a → b` (`receiver[a] = b`), `c` a third neighbour of `b` off the river. Want `stepCost(a→b) < stepCost(c→x)` for an equally long dry step, `stepCost(c→b) − d×(1+waste) ≈ river × 400` (the crossing charge at this discharge), and `stepCost(b→c)` free of that charge. With `river = 0` and `riverTravel = 0` all three equal the dry cost.
  - `TestSeaReachLimitsCrossings`: `flatLand` with `water = true` where `|Pos.X| < 0.3` (a sea belt about 3,900 km wide between two continents). One capital at `cellAt(1,0,0)`. With `seaReachKm = 2000` no cell with `Pos.X < -0.35` has an owner; with `seaReachKm = 0` no water cell has one either. Shrink the belt to `|Pos.X| < 0.1` (about 1,300 km) and `seaReachKm = 2000`: every land cell has owner 0.
  - `TestHeartlandGivesAHeadStart`: two capitals at ±X on plain `flatLand`, strengths 1 and 0.2, `spacingKm = 5000`. `heartland = 0` → the two own equal cell counts within 2%. `heartland = 1` → capital 0 owns more, and capital 1 still owns its own cell.
  - `TestStepCostStaysPositive` (Review Focus 3): for settings all zero, and all at their maxima (`mountain = river = wasteland = 5`, `riverTravel = 1`), over every neighbour pair of a `flatLand` given heights up to 9000, scores 0 and 1, and discharges 0, 1 and 1e6: `stepCost` is finite and `> 0`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement `stepCost`** with these terms (constants are package-level and named; Task 5 tunes them):

```
big(q)  = clamp01(log10(q / 300) / 2)            // 0 at 300 m³/s, 1 at 30,000; 0 for q <= 0
j is water:
    cost = 3 × d,  plus 100 km when i is land (embarking)
j is land:
    alt      = clamp01(max(height[i], height[j]) / 4000)
    climb    = clamp01(|height[j] − height[i]| / d / 30)        // m per km
    mountain = s.mountain × (4 × alt² + 2 × climb)
    waste    = s.wasteland × 2 × (1 − score[j])
    cost     = d × (1 + mountain + waste)
    along    = receiver[i] == j || receiver[j] == i
    if along: cost ×= 1 − 0.8 × s.riverTravel × big(min(discharge[i], discharge[j]))
    else:     cost += s.river × 400 × big(discharge[j])
```

- [ ] **Step 4: Implement `grow`.** One Dijkstra over the whole sphere using `planet/internal/pq`, with an `owner []int16` and a `leg []float32` (km of water crossed since the last land) beside the cost.
  - Capital `k` starts at cost `−s.heartland × strength × 0.5 × spacingKm`, owner `k`. A capital's cell is never relaxed, so it always keeps its own owner.
  - A step into water is refused when `leg[i] + d > s.seaReachKm`; on land `leg` resets to 0. The counter follows the path that won the cell; it need not be exact.
  - On equal cost the lower capital index wins, so the result does not depend on heap order.
- [ ] **Step 5: Run** `go test ./internal/stages/countries` → PASS.
- [ ] **Step 6: Commit** `feat: grow countries from their capitals`.

---

### Task 4: Tidying and the finished output

**Files:**
- Create: `backend/internal/stages/countries/tidy.go`
- Test: `backend/internal/stages/countries/countries_test.go`

**Interfaces:**
- Consumes: `pickCapitals`, `grow` (Tasks 2, 3); `world.Countries` and constants (Task 1).
- Produces:

```go
// build runs the whole stage on prepared inputs.
func build(l *land, s settings, level int) *world.Countries
```

- [ ] **Step 1: Write the failing tests.**
  - `TestBuildObeysTheIdRules`: `flatLand` with a sea belt (`|Pos.X| < 0.1`), `count = 12`. Want: water cells are 0 and no land cell is; land is `1…len(Table)` or 255; `Table[i].ID == i+1`; `Country[Table[i].Capital] == ID`; `AreaKm2 > 0`; `0 <= Habitability <= 1`; `CapitalLat` in ±90 and `CapitalLon` in ±180; `Stats.Countries == len(Table)`; `Stats.SmallestKm2 <= Stats.LargestKm2`; the areas sum to `ClaimedPct` of the land area within 0.1%.
  - `TestNeighboursNeverShareAColour`: same world, `count = 40`. For every pair of land neighbours with different country ids, their rows' `Color` differ; `Color >= 0`.
  - `TestWildernessLeavesPoorLandEmpty`: `flatLand` with a poor northern cap (`score = 0.05` where `Pos.Z > 0.8`) and an unscored southern cap (`scored = false`, `score = 0` where `Pos.Z < -0.8`). `wilderness = 0.1` → every cell with `|Pos.Z| > 0.9` is 255 (the margin keeps clear of specks merged at the rim). `wilderness = 0` → no land cell is 255.
  - `TestSpecksAreMerged`: after `build` on a world with noisy scores around the wilderness threshold (score alternating 0.05 / 0.5 by cell index parity, `wilderness = 0.1`), every connected same-id group of land cells (255 included) that does not hold a capital has at least 4 cells, unless it has no land neighbour of another id.
  - `TestWeakNeighbourIsDissolved`: `flatLand` with `score = 1` on a wide patch around +X and a single `score = 0.9` cell four cells from its centre; `count = 2`, `spread = 0`, `heartland = 1`. Whatever the picker does, the result has gap-free ids, `Stats.Countries == len(Table)`, and no country smaller than the minimum size.
  - `TestBuildIsRepeatable`: two `build` calls on equal inputs give byte-equal `Country` and equal tables.
  - `TestNoHabitableLandGivesNoCountries` (Review Focus 1): all scores 0 → empty table, every land cell 255, `Stats` all zero and no NaN. All cells water → the same, with every cell 0.
  - `TestTooManyCountriesStillEnds` (Review Focus 2): `count = 250` on `flatLand` returns within the test timeout with `2 <= len(Table) <= 250` and gap-free ids.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement `build`** in this order:
  1. `pickCapitals`. No capitals → return the empty result (water 0, land 255).
  2. `grow`.
  3. Claim: a land cell gets its owner's number when it has an owner and (`wilderness == 0`, or it is scored with `score >= wilderness`). Other land is 255, water 0. A capital's cell always gets its own number.
  4. Specks: label connected groups of land cells with the same id (255 counts as an id). A group under `speckCells = 4` cells that holds no capital takes the id most common among the land cells bordering it (ties → lower id). A group with no such neighbour stays. One pass.
  5. Dissolve: a country whose area is below `max(4 cells' area, 0.02 × spacingKm²)` loses its capital. If any were dropped, go back to step 2 with the survivors; strengths and `spacingKm` stay as first computed. Each round drops at least one capital, so it ends.
  6. Number the survivors 1…N in pick order.
  7. Colours: for countries in id order, the lowest index no already-coloured land neighbour uses. Collect neighbours into sorted slices, not maps.
  8. Figures and stats, rounded as the habitability stats are (`AreaKm2` to whole km², `Habitability` to 3 decimals, `ClaimedPct` to 2). Capital position from `geo.LonLat(g.Pos[cell])` in degrees.
- [ ] **Step 4: Run** `go test ./internal/stages/countries` → PASS.
- [ ] **Step 5: Commit** `feat: tidy countries into the finished output`.

---

### Task 5: The stage in the pipeline, tuned

**Files:**
- Create: `backend/internal/stages/countries/countries.go`, `backend/internal/stages/countries_test.go`
- Modify: `backend/internal/stages/stages.go`, `backend/internal/render/render.go`, `backend/internal/api/api.go`, `backend/internal/api/api_test.go`, `backend/cmd/planetgen/main.go`, `backend/testdata/golden/*.json`

**Interfaces:**
- Consumes: `build`, `settingsFrom`, `land` (Tasks 2 to 4).
- Produces: stage name `countries`; layer name `country` (gray8, categorical); manifest fields `level`, `countries` (the table) and `stats`; `stages.Final == "countries"`.

- [ ] **Step 1: Write the failing tests** in `backend/internal/stages/countries_test.go` (package `stages_test`, world from `stagetest.Run(t, stagetest.Small(), "countries")`):
  - `TestCountriesFollowTheWorld`: a cell is 0 exactly when `er.Ocean[i] != 0 || hy.Lake[i] != 0`; the id rules of `TestBuildObeysTheIdRules`; `2 <= len(Table) <= 40`; `0 < Stats.ClaimedPct <= 100`; no unscored cell (`!world.Scored(hb.Limit[i])`) has a country at the default wilderness.
  - `TestCountrySettingsChangeOnlyItsKey`: modelled on `TestHabitabilitySettingsChangeOnlyItsKey`. For each of the 9 specs with `Stage == "countries"`, setting it to its `Max` and to its `Min` changes the `countries` key and no other. Fail if the count of such specs is not 9.
  - `TestCountriesAtSettingExtremes` (Review Focus 3): run through `countries` with every country setting at `Min`, then every one at `Max`. No error; id rules hold; stats finite.
  - In `api_test.go`: schema `Final == "countries"` and 12 stages; plan has 12 keys; jobs run through `"countries"`; the river-threshold rerun set gains `countries`; add a check of `GET …/manifest` for `keys["countries"]`: `stage == "countries"`, one layer named `country`, `len(countries) >= 2`, `stats.countries == len(countries)`, and the layer PNG is served.
- [ ] **Step 2: Run** `go test ./internal/stages ./internal/api -short` → FAIL.
- [ ] **Step 3: Implement the `Stage`** in `countries.go`: `Name() "countries"`, `Version() 1`, `Deps() {"erosion", "hydrology", "habitability"}`, `ParamKeys()` the nine keys. `Run` builds a `land` (`height = max(0, elevation − seaLevel)` on land, `water = ocean or lake`, `scored = world.Scored(limit)`, `score = hb.Score`), reports progress at 0.2 / 0.7 / 1 with short messages, checks `ctx.Err()` between phases, and calls `build`.
- [ ] **Step 4: Wire it.** `stages.go`: append `countries.Stage{}`, `Final = "countries"`. `render.go` `sources`: `case *world.Countries: return []source{category("country", o.Level, o.Country)}`. `api.go` manifest: `m["level"], m["countries"], m["stats"] = o.Level, o.Table, o.Stats`. `planetgen`: print the stats line like the other stages.
- [ ] **Step 5: Check nothing upstream moved.** `go test ./internal/stages -run Golden` → the only failures are `stage countries changed` (three seeds). Any other stage failing means an upstream output changed: stop and fix.
- [ ] **Step 6: Tune by eye.** For `terra`, `aurora`, `vesper`: `go run ./cmd/planetgen -seed <seed> -out <scratch>/<seed>` at the default levels. Compare `countries_country.png` with `erosion_elevation.png` and `hydrology_discharge.png` (same size and projection; a throwaway blend script outside the repo is fine). Adjust the constants in `grow.go` / `tidy.go` / `capitals.go` and the defaults in `params.go` until, on all three: borders run along the main ranges and the widest rivers, deserts and ice are empty at the default wilderness, there is no confetti, and country sizes vary. Record the changed values in the commit message. If a default changes, update `TestCountrySettings` and the spec's Settings table to match.
- [ ] **Step 7: Check the time.** The `planetgen` log (or a temporary timer) shows the `countries` stage under 1 s at surface level 8.
- [ ] **Step 8: Record golden hashes.** `go test ./internal/stages -run Golden -update`, then `go test ./...` → PASS. Confirm the golden files differ from before only by the added `countries` line.
- [ ] **Step 9: Commit** `feat: countries stage in the pipeline`.

---

### Task 6: Frontend helpers and lists

**Files:**
- Create: `frontend/src/countries.ts`, `frontend/src/countries.test.ts`
- Modify: `frontend/src/api/client.ts`, `frontend/src/ui/stages.ts`, `frontend/src/ui/format.test.ts`, `frontend/src/main.ts` (one line: `borders: false` in the initial `view`, so the build stays clean)

**Interfaces:**
- Produces in `client.ts`: `interface CountryRow { id: number; lon: number; lat: number; areaKm2: number; habitability: number; color: number }` and `Manifest.countries?: CountryRow[]`.
- Produces in `ui/stages.ts`: `ViewState.borders: boolean`; `LAYERS` entry `['countries', 'Countries']` after `'limit'`; a `GROUPS` entry `{ id: 'countries', title: 'Countries', stages: ['countries'], about: … }`; a `summarize` case.
- Produces in `countries.ts`:

```ts
export const COUNTRY_WATER = 0;
export const COUNTRY_UNCLAIMED = 255;
/** Colour for a server colour index: ten fixed atlas tints, then generated ones. */
export function countryColor(index: number): [number, number, number];
/** The readout line for a country id, or null where there is nothing to say (water). */
export function countryReadout(id: number, rows: CountryRow[]): string | null;
/** The legend's lines. */
export function countriesLegend(stats: { countries?: number; claimedPct?: number }): string[];
/** Whether border lines and capitals are drawn right now. */
export function bordersVisible(on: boolean, layer: string, hasCountries: boolean, scrubbing: boolean): boolean;
/** A closed ring around a capital, as [lon, lat] in radians. */
export function capitalRing(lonDeg: number, latDeg: number, radiusDeg?: number, points?: number): [number, number][];
```

- [ ] **Step 1: Write the failing tests** in `countries.test.ts`:

```ts
const rows = [{ id: 17, lon: 0, lat: 0, areaKm2: 1240000.4, habitability: 0.5234, color: 3 }];
expect(countryReadout(17, rows)).toBe('17 · 1,240,000 km² · habitability 0.52');
expect(countryReadout(COUNTRY_UNCLAIMED, rows)).toBe('unclaimed');
expect(countryReadout(COUNTRY_WATER, rows)).toBeNull();
expect(countryReadout(9, rows)).toBeNull();               // an id the table does not hold
expect(countriesLegend({ countries: 40, claimedPct: 71.34 })).toEqual(['40 countries', '71.3% of land claimed']);
expect(countriesLegend({ countries: 1, claimedPct: 5 })).toEqual(['1 country', '5.0% of land claimed']);
expect(countriesLegend({})).toEqual(['0 countries', '0.0% of land claimed']);
// colours: the first ten differ pairwise; any index gives three whole numbers 0…255
expect(new Set(Array.from({ length: 10 }, (_, i) => countryColor(i).join())).size).toBe(10);
for (const i of [0, 9, 10, 57]) for (const c of countryColor(i)) expect(Number.isInteger(c) && c >= 0 && c <= 255).toBe(true);
// Review Focus 4
expect(bordersVisible(true, 'terrain', false, false)).toBe(false);
expect(bordersVisible(true, 'terrain', true, true)).toBe(false);
expect(bordersVisible(false, 'countries', true, false)).toBe(true);
expect(bordersVisible(false, 'terrain', true, false)).toBe(false);
expect(bordersVisible(true, 'biomes', true, false)).toBe(true);
// Review Focus 5
for (const [lon, lat] of [[0, 90], [0, -90], [180, 0], [-180, 45]])
  for (const p of capitalRing(lon, lat)) expect(p.every(Number.isFinite) && Math.abs(p[1]) <= Math.PI / 2).toBe(true);
expect(capitalRing(10, 20)).toHaveLength(13);              // 12 points, closed
```

  And in `format.test.ts`, inside "sums a stage up from its settings":
  `expect(summarize('countries', { ...params, countryCount: 40, wilderness: 0.1 }, false)).toBe('40 countries · wilderness below 0.10');`

- [ ] **Step 2: Run** `npm test` → FAIL.
- [ ] **Step 3: Implement.** `capitalRing` default radius 0.5°, 12 points; widen the longitude step by `1 / max(cos(lat), 0.05)` and clamp latitude to ±90°. `countryReadout` uses `formatWhole` from `./ui/probe`. The group's `about`: "Divides the land into countries: each grows from the best land around its capital until it meets a neighbour, a mountain range, a great river or the sea."
- [ ] **Step 4: Run** `npm test` → PASS. `npm run build` → no type errors. The Countries step and its settings already appear in the pipeline list, since both are driven by `GROUPS` and the server's schema.
- [ ] **Step 5: Commit** `feat: country helpers and lists in the frontend`.

---

### Task 7: Drawing countries

**Files:**
- Modify: `frontend/src/shaders/shading.glsl`, `frontend/src/shading.ts`, `frontend/src/ui/legend.ts`, `frontend/src/ui/toolbar.ts`, `frontend/src/overlays/rivers.ts`, `frontend/src/main.ts`

**Interfaces:**
- Consumes: everything from Task 6; the server's `country` layer and manifest (Task 5).
- Produces: uniforms `uBorder` (sampler2D, the `country` layer, unfiltered like `uCat`) and `uBorders` (float, 0 or 1); `Legend.summary(title: string, lines: string[]): void`; `class CapitalOverlay { group; build(rows: CountryRow[], proj: Projector, resolution: THREE.Vector2): void; clear(): void; setResolution(resolution): void }` in `overlays/rivers.ts`.

- [ ] **Step 1: Shader.** Add the two uniforms and `vec2 borderLine(vec2 uv)`, built like `highlightLine` (eight taps on a ring two pixels out, antimeridian fix included) but comparing each tap's id with the centre's id from `categoryAt(uBorder, …)`:
  - a tap counts toward `x` (full line) when both ids are in 1…250 and differ;
  - toward `y` (lighter line) when exactly one of them is 255 and the other is in 1…250;
  - not at all when either id is 0.

  In `shade()`, after the hillshade and before the graticule, when `uBorders > 0.5`: darken by the `y` share at about a third strength and by the `x` share at about three quarters, with a dark neutral that reads on both pale and dark layers. Add both uniforms to `createUniforms()`.
- [ ] **Step 2: The layer.** In `main.ts` `updateDisplay`, add `case 'countries'`: when `manifest('countries')?.countries` is missing or scrubbing, set `missing` to `frameOnly` or "Countries appear once generation has finished."; otherwise `mode = Mode.category`, `catURL = layerURL('countries', 'country')`, `palette` = each row's id → `countryColor(row.color)` opaque (ids 0 and 255 stay out of the palette, so they draw as muted terrain), and `drawLegend = () => legend.summary('Countries', countriesLegend(stats))`. Add `Legend.summary`: heading plus one `<p>` per line, no hover ids.
- [ ] **Step 3: Borders.** In `updateDisplay`, when `bordersVisible(view.borders, view.layer, !!manifest('countries'), scrubbing)`, load `layerURL('countries', 'country')` in the same `Promise.all` and set `uBorder` and `uBorders = 1`; otherwise `uBorders = 0`. Add `'borders'` to the keys in `viewChanged` that call `queueDisplay()`. Toolbar: `toggle('Borders', …)` right after Rivers.
- [ ] **Step 4: Capitals.** `CapitalOverlay` in `overlays/rivers.ts`, using the file's `fatLines` and `clear`: for each row, the `capitalRing` points placed with `proj.place(lon, lat, 0.012, …)`, skipping segments where `proj.jump` is true; one dark wider pass under one light narrower pass. In `main.ts`: construct it, add its group in `rebuildOverlays`, build it when `bordersVisible(…)` and `frameIndex === null`, else clear; include it in `resize()`.
- [ ] **Step 5: Readout.** `ProbeData` gains `country: Layer | null`; request it with `want('country', 'countries', 'country', { min: 0, max: 255 })` when `manifest('countries')` exists. In `readProbe`, on land (`height >= 0`), add `['Country', text]` when `countryReadout(sampleCategory(…), rows)` is not null. Add `countries: 'Drawing countries'` to `STAGE_TEXT`.
- [ ] **Step 6: Verify.** `npm test` → PASS. `npm run build` → no type errors.
- [ ] **Step 7: Look at it.** Start `go run ./cmd/server` (from `backend/`) and `npm run dev` (from `frontend/`), open `http://localhost:5173`, press Generate, and check with screenshots, on the globe and on the map:
  - the pipeline list shows a 12th step, "Countries", with its nine settings (three under Advanced) and the summary line;
  - the Countries layer: filled countries, lines between them, lighter lines at wilderness, none along coasts or lakes, capital rings, the summary legend;
  - Borders over Terrain, Biomes and Habitability: lines and capitals readable on each; off by default;
  - the readout: a Country row on claimed land, "unclaimed" on wilderness, none over water;
  - changing "Countries" to 80 reruns only the Countries step;
  - scrubbing the drift timeline with Borders on draws no lines and logs no failed requests.
- [ ] **Step 8: Commit** `feat: countries layer, borders switch and capitals`.

---

### Task 8: README and the full check

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Update the README.** Opening paragraph and "Using it" (the Borders switch, the Country readout row); the Layout line for `stages/`; the pipeline table gains row 12, `countries`, "country count, capital spread, wilderness, the barriers, reach across water"; the API table's `through` default; a short "Countries" section after "Habitability" covering how capitals are picked, what raises the cost of expanding, wilderness, why fewer countries than asked can appear, and that names are not built yet. Add "country names and labels" to "Not built yet". Follow the README's existing plain style.
- [ ] **Step 2: Full run.** `go vet ./...` and `go test ./...` in `backend/`; `npm test` and `npm run build` in `frontend/`. All pass.
- [ ] **Step 3: Old files still open.** `go test ./internal/planetfile ./internal/api` passes, including the existing import tests and `TestRecipeWithoutCountrySettings`; in the running app, open a link with no country keys in it and confirm it generates with the defaults.
- [ ] **Step 4: Commit** `docs: countries in the README`.
