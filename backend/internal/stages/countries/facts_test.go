package countries

import (
	"math"
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/world"
)

func TestCountriesKnowTheirNeighbours(t *testing.T) {
	l := flatLand()
	s := defaults()
	s.count, s.cities = 12, 30
	out := build(l, s, 5)
	n := len(out.Table)
	touch := map[[2]int]bool{}
	for i, id := range out.Country {
		for _, j := range l.g.Neighbors(i) {
			if other := out.Country[j]; isCountry(id) && isCountry(other) && other != id {
				touch[[2]int{int(id), int(other)}] = true
			}
		}
	}
	listed := 0
	for _, c := range out.Table {
		if len(c.Neighbours) == 0 {
			t.Fatalf("%s has no neighbours on a world that is all land", c.Name)
		}
		// flatLand has no sea, so nobody has a coast.
		if !c.Landlocked {
			t.Fatalf("%s has a coast on a world without a sea", c.Name)
		}
		seen := map[int]bool{}
		for _, o := range c.Neighbours {
			if o < 1 || o > n || o == c.ID || seen[o] {
				t.Fatalf("%s lists neighbour %d (of %d countries): %v", c.Name, o, n, c.Neighbours)
			}
			seen[o] = true
			if !touch[[2]int{c.ID, o}] {
				t.Fatalf("%s lists %d, which it does not touch", c.Name, o)
			}
			listed++
		}
	}
	if listed != len(touch) {
		t.Fatalf("%d neighbours listed, %d borders on the map", listed, len(touch))
	}
}

func TestACountryNamesItsHighestPoint(t *testing.T) {
	l := seaBelt()
	s := defaults()
	s.count, s.cities = 10, 20
	// One summit well inside the northern land.
	summit := cellAt(l.g, 0.3, 0.9, 0.2)
	l.height[summit] = 3200
	out := buildWith(l, s, 5, testRand(3))
	coastal := 0
	names := map[string]bool{}
	for _, c := range out.Table {
		if !c.Landlocked {
			coastal++
		}
		if c.Peak == nil || c.Peak.Name == "" || names[c.Peak.Name] {
			t.Fatalf("%s: highest point %+v", c.Name, c.Peak)
		}
		names[c.Peak.Name] = true
		if out.Country[c.Peak.Cell] != uint8(c.ID) {
			t.Fatalf("%s: its highest point lies outside it", c.Name)
		}
		for i, id := range out.Country {
			if int(id) == c.ID && float64(l.height[i]) > c.Peak.Height+0.5 {
				t.Fatalf("%s: cell %d stands %v m high, over its highest point of %v m", c.Name, i, l.height[i], c.Peak.Height)
			}
		}
		if int(out.Country[summit]) == c.ID {
			if c.Peak.Cell != summit || c.Peak.Height != 3200 || !strings.HasPrefix(c.Peak.Name, "Mount ") {
				t.Fatalf("%s holds the summit, but its highest point is %+v", c.Name, c.Peak)
			}
		} else if !strings.HasSuffix(c.Peak.Name, " Hill") {
			t.Fatalf("%s: a rise of %v m is named %q", c.Name, c.Peak.Height, c.Peak.Name)
		}
	}
	if coastal == 0 {
		t.Fatal("no country has a coast on a world with a sea")
	}
	if !isCountry(out.Country[summit]) {
		t.Fatal("the summit lies in no country; the test needs it claimed")
	}
	// A summit's name is no one else's.
	for _, name := range allNames(out) {
		if names[name] {
			t.Fatalf("the summit name %q is also a country's or a town's", name)
		}
	}
	for _, f := range out.Features {
		if names[f.Name] {
			t.Fatalf("the summit name %q is also a %s", f.Name, f.Kind)
		}
	}
}

func TestACountryKnowsItsLongestRiver(t *testing.T) {
	l := flatLand()
	g := l.g
	river := walk(g, g.Nearest(geo.FromLonLat(0, 0)), geo.FromLonLat(1.2, 0))
	for k, c := range river[:len(river)-1] {
		l.receiver[c], l.discharge[c] = river[k+1], float32(2000+50*k)
	}
	mouth := river[len(river)-1]
	l.water[mouth], l.scored[mouth], l.score[mouth], l.height[mouth] = true, false, 0, 0
	s := defaults()
	s.count, s.cities = 14, 20
	out := build(l, s, 5)
	var rivers []world.Feature
	for _, f := range out.Features {
		if f.Kind == world.PlaceRiver {
			rivers = append(rivers, f)
		}
	}
	if len(rivers) != 1 {
		t.Fatalf("want one named river, got %d", len(rivers))
	}
	along := map[int]bool{}
	for _, c := range river[:len(river)-1] {
		if id := out.Country[c]; isCountry(id) {
			along[int(id)] = true
		}
	}
	sum := 0.0
	for _, c := range out.Table {
		if !along[c.ID] {
			if c.River != nil {
				t.Fatalf("%s is nowhere near the river but claims %+v", c.Name, c.River)
			}
			continue
		}
		if c.River == nil || c.River.Name != rivers[0].Name || c.River.TotalKm != rivers[0].Size || !(c.River.Km > 0) {
			t.Fatalf("%s lies on the %s: %+v", c.Name, rivers[0].Name, c.River)
		}
		sum += c.River.Km
	}
	if len(along) < 2 {
		t.Fatalf("the river runs through %d countries; the test needs it to cross a border", len(along))
	}
	// Every stretch of the river is counted for one country, and once.
	if math.Abs(sum-rivers[0].Size) > float64(len(along))+1 {
		t.Fatalf("the countries hold %.0f km of a river %.0f km long", sum, rivers[0].Size)
	}
}
