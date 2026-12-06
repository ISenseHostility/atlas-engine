package export

import (
	"slices"
	"strings"
	"testing"
)

func TestHexTablesAreMadeOfWhatTheHexHolds(t *testing.T) {
	f := HexFacts{Hex: "0312", Terrain: "Hills", Country: "Benos", River: true, Road: true, Settlement: "Skemazau", Kind: "city",
		Ruin: "Old Velm", Minority: "Zkunic", Hazards: []string{"volcano", "flood"},
		Dispute: &HexDispute{Name: "Feney", Holder: "Feklos", Claimant: "Benos", Reason: "Its people speak Zenic."},
		Trade:   "salt", Closed: &HexClosed{Between: [2]string{"Benos", "Feklos"}, Over: "Feney"}, Market: "salt", Rivals: []string{"Feklos"}}
	enc, rum := HexTables(7, f)
	if len(enc) != 6 || len(rum) < 3 || len(rum) > 4 {
		t.Fatalf("%d encounters and %d rumours", len(enc), len(rum))
	}
	// The same hex of the same world reads the same; another hex or world does not.
	again, rumAgain := HexTables(7, f)
	if !slices.Equal(enc, again) || !slices.Equal(rum, rumAgain) {
		t.Error("the tables of a hex changed between two readings")
	}
	other := f
	other.Hex = "0313"
	if e, _ := HexTables(7, other); slices.Equal(enc, e) {
		t.Error("two hexes have the same encounters")
	}
	if e, _ := HexTables(8, f); slices.Equal(enc, e) {
		t.Error("two worlds have the same encounters")
	}
	// Two of the six are the ground's, the last four the hex's own.
	if !slices.Contains(commonplace["hills"], enc[0]) || !slices.Contains(commonplace["hills"], enc[1]) || slices.Contains(commonplace["hills"], enc[5]) {
		t.Errorf("the encounters are %q", enc)
	}
	seen := map[string]bool{}
	for _, line := range append(append([]string(nil), enc...), rum...) {
		if seen[line] || line == "" {
			t.Errorf("%q is empty or comes twice", line)
		}
		seen[line] = true
	}
	// Over many hexes with the same facts, every fact gets its turn.
	all := ""
	for k := 0; k < 60; k++ {
		g := f
		g.Hex = strings.Repeat("x", k+1)
		e, r := HexTables(7, g)
		all += strings.Join(e, "\n") + "\n" + strings.Join(r, "\n") + "\n"
	}
	for _, want := range []string{"Old Velm", "Feney", "salt", "Skemazau", "Zkunic", "sulphur", "under water", "the way to Feklos is closed over Feney", "Benos claims Feney, which Feklos holds. Its people speak Zenic.", "its rival Feklos", "deals most in salt"} {
		if !strings.Contains(all, want) {
			t.Errorf("no table speaks of %q", want)
		}
	}

	// A hex of which nothing is known has the six of its ground, and no rumours.
	enc, rum = HexTables(7, HexFacts{Hex: "0101", Terrain: "Deep sea", Water: true})
	if len(enc) != 6 || len(rum) != 0 || rum == nil {
		t.Fatalf("open water: %q, %v", enc, rum)
	}
	for _, line := range enc {
		if !slices.Contains(commonplace["sea"], line) {
			t.Errorf("open water meets %q", line)
		}
	}
	// A sea lane and a storm are the sea's own; no land's lord, no outlaws there.
	enc, _ = HexTables(7, HexFacts{Hex: "0102", Terrain: "Shallow sea", Water: true, Trade: "fish", Hazards: []string{"cyclone"}})
	if text := strings.Join(enc, "\n"); !strings.Contains(text, "fish") || strings.Contains(text, "Outlaws") {
		t.Errorf("a sea lane in the storm belt: %q", enc)
	}
	// A hazard lies over many hexes, and shows in some of them only.
	stormy := 0
	for k := 0; k < 40; k++ {
		e, _ := HexTables(7, HexFacts{Hex: strings.Repeat("s", k+1), Terrain: "Shallow sea", Water: true, Hazards: []string{"cyclone"}})
		if strings.Contains(strings.Join(e, "\n"), "great storm") {
			stormy++
		}
	}
	if stormy < 8 || stormy > 32 {
		t.Errorf("%d of 40 hexes in the storm belt meet a storm", stormy)
	}
	if enc, _ := HexTables(7, HexFacts{Hex: "0103", Terrain: "Desert"}); !strings.Contains(strings.Join(enc, "\n"), "Outlaws") {
		t.Errorf("no one's land: %q", enc)
	}
	// Every kind of ground a key can name has six lines of its own.
	for _, name := range append(terrainNames[:], "Sea", "Temperate rainforest", "Taiga", "Savanna", "Grassland, peaks", "Steppe, hills", "Mangrove") {
		kind := ground(name, strings.Contains(strings.ToLower(name), "sea") || name == "Lake")
		if len(commonplace[kind]) < 6 {
			t.Errorf("%s is %q ground, which has %d lines", name, kind, len(commonplace[kind]))
		}
	}
	if ground("Grassland, peaks", false) != "mountain" || ground("Steppe, hills", false) != "hills" || ground("Lake", true) != "lake" {
		t.Error("the relief of a hex does not show in its ground")
	}
}

func TestHexTablesBooklet(t *testing.T) {
	land := HexFacts{Hex: "0312", Terrain: "Hills", Country: "Benos", Road: true, Settlement: "Skemazau", Kind: "city", Hazards: []string{"volcano", "cyclone"}}
	sea := HexFacts{Hex: "0101", Terrain: "Deep sea", Water: true}
	lane := HexFacts{Hex: "0102", Terrain: "Shallow sea", Water: true, Trade: "fish"}
	var entries []HexEntry
	for _, f := range []HexFacts{sea, lane, land} {
		e, r := HexTables(7, f)
		entries = append(entries, HexEntry{HexFacts: f, Encounters: e, Rumours: r})
	}
	text := string(HexTablesMarkdown("Hex tables of terra", "About the map.", entries))
	for _, want := range []string{"# Hex tables of terra", "About the map.", "## 0312 · Hills · Benos", "Here: Skemazau (city); a road; danger of eruptions and great storms.", "\n6. ", "Rumours:", "## 0102 · Shallow sea\n", "## Open water", "Open water with nothing of its own, 1 of the hexes"} {
		if !strings.Contains(text, want) {
			t.Errorf("the booklet lacks %q", want)
		}
	}
	if strings.Contains(text, "## 0101") {
		t.Error("open water with nothing of its own has a heading")
	}
}
