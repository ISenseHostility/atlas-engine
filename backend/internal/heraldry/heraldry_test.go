package heraldry

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strings"
	"testing"
)

func TestSameStateSameFlag(t *testing.T) {
	s := Spec{Seed: 42, Key: "c1234", Culture: 3, Land: Land{Coastal: true}}
	if SVG(s, 60) != SVG(s, 60) {
		t.Fatal("a flag must be a pure function of its spec")
	}
	other := s
	other.Seed = 43
	differ := 0
	for k := 0; k < 20; k++ {
		s.Key = fmt.Sprintf("c%d", k)
		other.Key = s.Key
		if SVG(s, 60) != SVG(other, 60) {
			differ++
		}
	}
	if differ < 15 {
		t.Fatalf("another world should mostly give other flags: %d of 20 differ", differ)
	}
}

func TestFlagsAreValidSVG(t *testing.T) {
	for k := 0; k < 400; k++ {
		s := Spec{Seed: uint64(k / 40), Key: fmt.Sprintf("c%d", k), Culture: k % 7,
			Land: Land{Coastal: k%2 == 0, Island: k%5 == 0, Mountains: k%3 == 0, Desert: k%7 == 0, Forest: k%4 == 0, Empire: k%11 == 0}}
		d := Decide(s)
		svg := d.SVG(90)
		dec := xml.NewDecoder(strings.NewReader(svg))
		for {
			_, err := dec.Token()
			if err != nil {
				if err.Error() != "EOF" {
					t.Fatalf("%+v: %v\n%s", d, err, svg)
				}
				break
			}
		}
		if !strings.Contains(svg, `width="90" height="60"`) {
			t.Fatalf("a flag is 3:2: %s", svg[:120])
		}
		for _, f := range d.Fields {
			if Tinctures[f] == "" {
				t.Fatalf("unknown tincture %q in %+v", f, d)
			}
		}
		if d.Charge != "" {
			// The rule of tincture: metal on colour, colour on metal.
			if IsMetal(d.ChargeTincture) == IsMetal(d.behind()) {
				t.Fatalf("charge %s %s lies on %s: %+v", d.ChargeTincture, d.Charge, d.behind(), d)
			}
		}
	}
}

func TestCulturesShareAFamily(t *testing.T) {
	// Most flags of one culture use its three layouts; sixty cultures use many.
	top3 := func(culture func(k int) int) (share float64, kinds int) {
		seen := map[string]int{}
		for k := 0; k < 60; k++ {
			seen[Decide(Spec{Seed: 7, Key: fmt.Sprintf("c%d", k), Culture: culture(k)}).Layout]++
		}
		var counts []int
		for _, n := range seen {
			counts = append(counts, n)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(counts)))
		sum := 0
		for i := 0; i < 3 && i < len(counts); i++ {
			sum += counts[i]
		}
		return float64(sum) / 60, len(seen)
	}
	one, _ := top3(func(int) int { return 2 })
	many, kinds := top3(func(k int) int { return k + 1 })
	if one < 0.8 || many > 0.6 || kinds < 9 {
		t.Fatalf("one culture: %.2f of its flags in three layouts; sixty cultures: %.2f, %d layouts", one, many, kinds)
	}
}

func TestLandPicksTheCharge(t *testing.T) {
	count := func(land Land, charge string) int {
		n := 0
		for k := 0; k < 300; k++ {
			if Decide(Spec{Seed: 9, Key: fmt.Sprintf("c%d", k), Culture: k % 5, Land: land}).Charge == charge {
				n++
			}
		}
		return n
	}
	if m, plain := count(Land{Mountains: true}, "mountain"), count(Land{}, "mountain"); m < 80 || plain != 0 {
		t.Fatalf("mountain charges: %d on high countries, %d elsewhere", m, plain)
	}
	if c := count(Land{Empire: true}, "crown"); c < 80 {
		t.Fatalf("crowns on empires: %d", c)
	}
	if w := count(Land{Island: true}, "waves") + count(Land{Island: true}, "anchor"); w < 80 {
		t.Fatalf("waves or anchors on islands: %d", w)
	}
}
