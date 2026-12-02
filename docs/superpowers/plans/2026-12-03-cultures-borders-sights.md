# Cultures, more natural borders, and sights: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Give the world culture and language regions with their own layer, make country borders follow cultures and natural lines and vary more in size, and pin the world's notable natural places.

**Architecture:** All three live in the countries stage, each in its own file. Cultures are grown first and feed both the borders and the names. Borders keep the one-sweep growth and gain three things: a cost for leaving the home culture, a growth rate that follows a capital's strength, and a settling pass that moves each border onto the nearest natural line. Sights are found from the finished terrain, rivers, roads and seas, after the place names.

**Tech Stack:** Go 1.27 (standard library only), TypeScript, three.js, vitest.

**Spec:** none; the request was "culture/language regions layer, a better and more realistic border algorithm, automatic pins of interesting locations". The decisions are in this plan.

## Global Constraints

- Same seed and settings give the same world; ties break on the lower cell index or the earlier pick.
- The map follows from the world alone; the seed only chooses names.
- This round changes the political map and its names for every seed, on purpose. The countries stage goes to version 4 and its golden hashes are re-recorded. No other stage's hash may move.
- No new dependencies. A `.planet` file still does not store countries.

## Review Focus

- A world with no habitable land: no cultures, no countries, sights still found, no panic.
- One culture only, and more cultures than there is room for.
- `naturalBorders` 0 (settling off) and `cultureBarrier` 0 must reproduce plain growth.
- A capital or city that lies in the strip a border may move through.
- A world without volcanoes, without lakes, without roads: those kinds of sight are simply absent.

---

## Decisions

### Cultures (`culture.go`)

- Setting `cultureCount` (1 to 30, default 8).
- Hearths are picked like capitals (best land, spaced evenly), then every culture spreads from its hearth in one cost sweep over the same ground costs as countries, but further across water (800 km) and with fixed weights, so border settings do not move cultures.
- Every scored land cell a culture reaches gets its id (1…k); ice and other unscored land get none (0 on water, 255 on land without a culture).
- Each culture has one language, a name made from it ("Vethan", "Kourish"), a colour index, its area and its speakers (from the population).
- A country speaks the culture of its capital's cell; a city the culture of its own cell, so a country can hold towns of another tongue. A place is named in the culture it lies in; at sea, in that of the nearest capital.
- Served as category layer `culture`; table in the manifest as `cultures`.

### Borders

- **Culture barrier** (`cultureBarrier`, 0 to 5, default 1): a step onto land of another culture than the country's own costs `1 + 0.75 × barrier` times as much.
- **Strength sets the pace:** a capital of strength s spreads `1 + heartland × (0.5 + 1.3·s² − 1)` times as fast as plain. With heartland 0 nothing changes. The head start stays.
- **Natural borders** (`naturalBorders`, km, 0 to 500, default 120): after growth, the land within that distance of a border between two countries is handed out again by a watershed. Every cell has a barrier value (height, steepness, a big river, the divide between two large basins, poor land, a culture boundary, weighted by the existing barrier settings); the strip is flooded from both sides, lowest barrier first, so the two countries meet on the highest line between them: the crest, the river, the edge of the desert. On open ground the barrier is flat and the border becomes the midline of the strip, which straightens it. Capitals stay put. 0 switches it off.
- The order inside `assemble`: grow, claim, merge specks, settle, then the size check as before.

### Sights (`sights.go`)

`world.Sight{Kind, Name, Lon, Lat, Note, Major}`. Kinds and rules:

| Kind | Found as | How many |
| --- | --- | --- |
| `peak` | the highest cell of each named range, and the highest point of the world | 10 |
| `volcano` | summits (higher than every neighbour) on volcanic arcs and hotspots from the drift; the highest three of each kind of zone first | 10, at least 500 km apart |
| `trench` | the deepest points of the sea, below 6,000 m | 5, at least 2,000 km apart |
| `waterfall` | where a river of 300 m³/s or more comes down at least 150 m to the next cell (not into a lake); ranked by drop × √discharge | 8, at least 300 km apart |
| `canyon` | a river cell of 500 m³/s or more lying at least 700 m under the mean of its neighbours off the river | 6, at least 500 km apart |
| `strait` | the narrowest water between two named seas, no wider than 300 km | 10 |
| `pass` | the highest point of a road, at least 400 m above both of its ends and above the range line | 8 |
| `delta` | the mouth of each of the largest rivers that reach the sea | 6 |
| `lake` | the largest lake, the highest lake, the largest salt lake | 3 |

Each gets a name in the local language ("Mount X", "X Deep", "X Falls", "X Canyon", "Strait of X", "X Pass", "X Delta"; a lake keeps the name it has) and a one-line note with its figure. `Major` marks the record holders, which show from far out.

### Frontend

- Layer **Cultures** (category mode, own palette), legend with each culture's share of the people, readout row.
- Switch **Sights** (on): pins as a glyph and a name; major ones always, the rest closer in. Readout names the sight under the pointer with its note.
- Exports: SVG group `sights`, GeoJSON kind `sight`; countries carry their `language`.

---

### Task 1: Cultures

**Files:** Create `countries/culture.go`, `culture_test.go`. Modify `world.go`, `params.go`, `land.go`, `names.go`, `tidy.go`, `countries.go`, `render.go`, `api.go`.

- [x] Tests: k hearths give k cultures on flat land of about equal size; a mountain wall parts two cultures; unscored land gets none; one culture covers everything reachable; names are distinct; a country speaks its capital's culture and a city its own cell's.

### Task 2: Borders

**Files:** Create `countries/settle.go`, `settle_test.go`. Modify `grow.go`, `tidy.go`, `land.go`, `params.go`.

- [x] Tests: with a ridge two cells off the plain-growth border, settling moves the border onto the crest; on flat land a zigzag border becomes straighter (fewer border edges); a capital in the strip keeps its cell; reach 0 changes nothing; a culture boundary near the border pulls it; a stronger capital holds clearly more land at heartland 1 than a head start alone gives.

### Task 3: Sights

**Files:** Create `countries/sights.go`, `sights_test.go`. Modify `features.go` (keep which range, river, lake and sea each cell belongs to; record straits), `land.go`, `countries.go`, `world.go`, `api.go`.

- [x] Tests: the highest point is a major peak with its height in the note; a volcanic summit is pinned and a non-volcanic one is not a volcano; the deepest sea cell is a trench; a step in a river is a waterfall; a strait between two oceans is pinned at its narrowest; no volcano mask, no lakes and no roads give no such sights.

### Task 4: Wiring, golden hashes, API and exports

- [x] Version 4, `Deps` gains `drift`, three settings; manifest `cultures`, `sights`; SVG and GeoJSON; stage tests; re-record golden.

### Task 5: Frontend

- [x] Cultures layer with legend and readout; Sights switch with pins, zoom rule, readout; tests for the pure parts.

### Task 6: README and a look in the browser
