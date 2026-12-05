package export

import (
	"reflect"
	"strings"
	"testing"
)

// The key to the hex map names the hexes the page numbers, and what stands in them.
func TestHexKeyMatchesTheHexMap(t *testing.T) {
	aw := atlasWorld()
	for _, o := range []AtlasOptions{{Paper: "a2"}, {Paper: "a3", Hexes: 40}, {Paper: "a4", Hexes: 24, BBox: &[4]float64{150, -10, -150, 40}}} {
		rows, err := HexKey(aw, o)
		if err != nil {
			t.Fatal(err)
		}
		o.Style = StyleHex
		svg, err := Atlas(aw, o)
		if err != nil {
			t.Fatal(err)
		}
		_, texts := wellFormed(t, svg)
		numbered := map[string]bool{}
		for _, s := range texts {
			if len(s) >= 4 && strings.Trim(s, "0123456789") == "" {
				numbered[s] = true
			}
		}
		// The scale bar and the graticule may add a number or two of their own.
		if len(rows) == 0 || len(numbered) < len(rows) || len(numbered) > len(rows)+3 {
			t.Fatalf("%+v: %d hexes in the key, %d numbers on the page", o, len(rows), len(numbered))
		}
		seen := map[string]bool{}
		terrains := map[string]int{}
		var seats, ports, sights, lands int
		for _, h := range rows {
			if seen[h.Hex] || !numbered[h.Hex] || h.Terrain == "" || h.Sights == nil {
				t.Fatalf("%+v: hex %+v", o, h)
			}
			seen[h.Hex] = true
			terrains[h.Terrain]++
			if h.Lon < -180 || h.Lon > 180 || h.Lat < -90 || h.Lat > 90 {
				t.Fatalf("hex %s lies at %g, %g", h.Hex, h.Lon, h.Lat)
			}
			water := strings.HasSuffix(h.Terrain, "sea") || h.Terrain == "Lake"
			if water && h.Country != "" {
				t.Errorf("water hex %+v belongs to a country", h)
			}
			if strings.HasPrefix(h.Country, "Land") {
				lands++
			}
			if (h.Settlement == "") != (h.Kind == "") {
				t.Errorf("settlement of hex %+v", h)
			}
			if h.Kind == "capital" && strings.HasPrefix(h.Settlement, "Seat") {
				seats++
			}
			if h.Settlement == "Port" && h.Kind == "city" && h.People == 5000 {
				ports++
			}
			for _, s := range h.Sights {
				if s == "Mount Ash" {
					sights++
				}
			}
		}
		// The four seats stand on one spot, so one hex holds them; Port is its neighbour or shares it.
		if seats != 1 || ports > 1 || sights != 1 || lands == 0 || terrains["Deep sea"] == 0 {
			t.Fatalf("%+v: %d seats, %d ports, %d sights, %d hexes of the lands, terrains %v", o, seats, ports, sights, lands, terrains)
		}
		again, _ := HexKey(aw, o)
		if !reflect.DeepEqual(again, rows) {
			t.Fatal("the key differs the second time")
		}
	}
	if _, err := HexKey(aw, AtlasOptions{Hexes: 2}); err == nil {
		t.Error("a key of two hexes was made")
	}
	if _, err := HexKey(nil, AtlasOptions{}); err != ErrNoWorld {
		t.Errorf("no world: %v", err)
	}
}
