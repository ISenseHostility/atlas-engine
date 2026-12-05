package region_test

import (
	"strings"
	"testing"

	"planet/internal/pipeline"
	"planet/internal/region"
	"planet/internal/stages/stagetest"
)

// storiedWorld is the small test world with its history and chronicle.
func storiedWorld(t *testing.T) region.World {
	t.Helper()
	p := stagetest.Small()
	out := stagetest.Run(t, p, "chronicle")
	w, err := region.Assemble(p, func(stage string) pipeline.Output { return out[stage] })
	if err != nil {
		t.Fatal(err)
	}
	if w.History == nil || w.Chronicle == nil {
		t.Fatal("the world has no history to read")
	}
	if len(w.Chronicle.Ruins) == 0 {
		t.Fatal("the chronicle left no ruin to look for")
	}
	return w
}

// A region of a world with a history knows it: the ruins of the chronicle
// lie on its raster, in its hex key and on its atlas page, and its towns
// know when they were founded.
func TestRegionKnowsTheHistory(t *testing.T) {
	w := storiedWorld(t)
	// The ruin with the most people in its day: a lost town.
	best := w.Chronicle.Ruins[0]
	for _, ru := range w.Chronicle.Ruins {
		if ru.People > best.People {
			best = ru
		}
	}
	r := build(t, w, region.Request{Lon: best.Lon, Lat: best.Lat, SizeKm: 600, Size: 512})
	if !r.HasHistory() {
		t.Fatal("the region does not know it has a history")
	}
	if len(r.Ruins) == 0 || r.Stats.Ruins != len(r.Ruins) {
		t.Fatalf("%d ruins on the raster, %d in the figures", len(r.Ruins), r.Stats.Ruins)
	}
	found := false
	for _, ru := range r.Ruins {
		if !r.Inside(ru.X, ru.Y) || ru.Name == "" || ru.Note == "" || ru.Kind == "" {
			t.Fatalf("ruin %+v", ru)
		}
		if i := int(ru.Y)*r.Size + int(ru.X); r.Ocean[i] != 0 || r.Lake[i] != 0 {
			t.Errorf("%s lies under water", ru.Name)
		}
		found = found || ru.Name == best.Name
	}
	if !found {
		t.Errorf("%s, in the middle of the square, is not among its ruins", best.Name)
	}
	// The hex key names it, and the atlas page draws it.
	inKey := false
	for _, h := range r.HexKey(0) {
		inKey = inKey || h.Ruin == best.Name
		if h.Minority != "" && (h.Country == "" || h.Terrain == "Sea" || h.Terrain == "Lake") {
			t.Errorf("hex %s has a minority %q but no land of a country", h.Hex, h.Minority)
		}
	}
	if !inKey {
		t.Errorf("no hex of the key holds %s", best.Name)
	}
	page, err := r.Atlas(region.AtlasOptions{Style: region.AtlasInk})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), ">Ruin<") {
		t.Error("the atlas page has no ruin in its key")
	}
	// Towns know their past.
	if len(r.Towns) == 0 {
		t.Skip("no town in this square")
	}
	known := 0
	for _, town := range r.Towns {
		if town.Past != "" {
			known++
		}
		if town.Site < 0 || town.Site >= len(w.Countries.Table)+len(w.Countries.Cities) {
			t.Errorf("%s has site %d", town.Name, town.Site)
		}
	}
	if known == 0 {
		t.Error("no town of the region has a past")
	}
}

// Town plans read the chronicle: a town that has grown has an old core
// around its market, and one beside another people's land, or large enough
// to draw them, gives them a quarter. A world without a history draws the
// same plans as before.
func TestTownPlansShowTheirPast(t *testing.T) {
	w := storiedWorld(t)
	bare := w
	bare.History, bare.Chronicle = nil, nil
	plans, cores, quarters := 0, 0, 0
	for k, c := range w.Countries.Table {
		if k >= 14 {
			break
		}
		req := region.Request{Lon: c.CapitalLon, Lat: c.CapitalLat, SizeKm: 400, Size: 512}
		r := build(t, w, req)
		var plain *region.Region
		for n, town := range r.Towns {
			p, ok := r.Plan(n)
			if !ok {
				continue
			}
			plans++
			old := 0
			for _, b := range p.Blocks {
				if b.Old {
					old++
					if b.District == region.DistrictSuburb {
						t.Errorf("%s: a house outside the walls is part of the old town", town.Name)
					}
				}
			}
			if old != p.OldBlocks || (old > 0) != (p.OldM > 0) || old >= len(p.Blocks) {
				t.Errorf("%s: %d old blocks of %d, the plan says %d within %g m", town.Name, old, len(p.Blocks), p.OldBlocks, p.OldM)
			}
			if old > 0 {
				cores++
				if !p.Ancient && p.FoundedYearsAgo <= 0 {
					t.Errorf("%s has an old town but no founding", town.Name)
				}
			}
			if (p.Quarter != "") != (p.Districts[region.DistrictQuarter] > 0) {
				t.Errorf("%s: quarter %q, %d blocks", town.Name, p.Quarter, p.Districts[region.DistrictQuarter])
			}
			if p.Quarter != "" {
				quarters++
				named := false
				for _, pl := range p.Places {
					named = named || (pl.Kind == "quarter" && pl.Name == p.Quarter+" Quarter")
				}
				if !named || !strings.Contains(p.Note, p.Quarter) {
					t.Errorf("%s: the %s quarter is not named on the plan or in its note", town.Name, p.Quarter)
				}
			}
			// The same town without a history: the same streets and blocks, none old, no quarter.
			if k < 3 {
				if plain == nil {
					plain = build(t, bare, req)
				}
				q, ok := plain.Plan(n)
				if !ok || len(q.Blocks) != len(p.Blocks) || len(q.Streets) != len(p.Streets) || q.OldBlocks != 0 || q.Quarter != "" || q.Walls != p.Walls {
					t.Errorf("%s: without a history the plan differs: %d blocks for %d, quarter %q", town.Name, len(q.Blocks), len(p.Blocks), q.Quarter)
				}
			}
		}
	}
	if plans == 0 {
		t.Fatal("no plans drawn")
	}
	if cores == 0 {
		t.Errorf("none of %d towns has an old core", plans)
	}
	if quarters == 0 {
		t.Errorf("none of %d towns has a quarter of another people", plans)
	}
	t.Logf("%d plans: %d with an old core, %d with a quarter", plans, cores, quarters)
}
