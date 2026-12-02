package countries

import (
	"math"
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/world"
)

func sightsOf(out *world.Countries, kind string) []world.Sight {
	var found []world.Sight
	for _, s := range out.Sights {
		if s.Kind == kind {
			found = append(found, s)
		}
	}
	return found
}

func TestTheHighestPointAndTheTopOfARangeArePinned(t *testing.T) {
	l := flatLand()
	g := l.g
	ridge := func(p geo.Vec3) bool { return p.X > 0.5 && math.Abs(p.Z) < 0.06 }
	for i := 0; i < g.N; i++ {
		if ridge(g.Pos[i]) {
			l.height[i] = 3000
		}
	}
	crown, lone := cellAt(g, 1, 0, 0), cellAt(g, -1, 0, 0)
	l.height[crown], l.height[lone] = 5120, 6000
	out := build(l, defaults(), 5)
	peaks := sightsOf(out, world.SightPeak)
	if len(peaks) != 2 {
		t.Fatalf("want the top of the world and the top of the range, got %+v", peaks)
	}
	if p := peaks[0]; p.Cell != lone || !p.Major || !strings.HasPrefix(p.Name, "Mount ") || p.Note != "6,000 m · the highest point of the world" {
		t.Fatalf("the top of the world: %+v", p)
	}
	ranges := ofKind(out.Features, world.PlaceRange)
	if p := peaks[1]; p.Cell != crown || p.Major || len(ranges) != 1 || p.Note != "5,120 m · the highest summit of the "+ranges[0].Name {
		t.Fatalf("the top of the range: %+v (ranges %+v)", p, ranges)
	}
	if out.Stats.Sights != len(out.Sights) {
		t.Fatalf("stats count %d sights, the list has %d", out.Stats.Sights, len(out.Sights))
	}
}

func TestVolcanoesStandWhereTheDriftBuiltThem(t *testing.T) {
	l := flatLand()
	g := l.g
	l.volcano = make([]uint8, g.N)
	fire, plain := cellAt(g, 0, 1, 0), cellAt(g, 0, -1, 0)
	l.height[fire], l.height[plain] = 2500, 2400
	// The top of the world is pinned as a peak, whatever built it.
	l.height[cellAt(g, 1, 0, 0)] = 4000
	l.volcano[fire] = world.OroHotspot
	for _, j := range g.Neighbors(int(fire)) {
		l.volcano[j] = world.OroHotspot // the slopes are no summits
	}
	out := build(l, defaults(), 5)
	v := sightsOf(out, world.SightVolcano)
	if len(v) != 1 || v[0].Cell != fire || !v[0].Major || v[0].Note != "2,500 m · a volcano over a hotspot" {
		t.Fatalf("want one volcano, on the hotspot summit, got %+v", v)
	}
	// Without the drift's word for it, no summit is a volcano.
	l.volcano = nil
	if v := sightsOf(build(l, defaults(), 5), world.SightVolcano); len(v) != 0 {
		t.Fatalf("%d volcanoes without a volcanic zone", len(v))
	}
}

func TestTheDeepestWaterIsATrench(t *testing.T) {
	l := seaBelt()
	g := l.g
	l.rel = make([]float32, g.N)
	for i := 0; i < g.N; i++ {
		l.rel[i] = 100
		if l.water[i] {
			l.rel[i] = -3000
		}
	}
	deep, deeper := cellAt(g, 0, 1, 0), cellAt(g, 0, -1, 0)
	l.rel[deep], l.rel[deeper] = -7000, -9500
	// Right beside the deepest point is not a second trench.
	for _, j := range g.Neighbors(int(deeper)) {
		l.rel[j] = -9000
	}
	tr := sightsOf(build(l, defaults(), 5), world.SightTrench)
	if len(tr) != 2 || tr[0].Cell != deeper || tr[1].Cell != deep {
		t.Fatalf("want the two deeps, deepest first, got %+v", tr)
	}
	if !tr[0].Major || tr[0].Note != "9,500 m deep · the deepest point of the sea" || !strings.HasSuffix(tr[0].Name, " Deep") {
		t.Fatalf("the deepest: %+v", tr[0])
	}
	if tr[1].Major || !strings.HasPrefix(tr[1].Note, "7,000 m deep · in the ") {
		t.Fatalf("the other: %+v", tr[1])
	}
}

func TestRiversGiveFallsAndADelta(t *testing.T) {
	l := flatLand()
	g := l.g
	l.lake = make([]bool, g.N)
	main := walk(g, g.Nearest(geo.FromLonLat(0, 0)), geo.FromLonLat(1.2, 0))
	step := len(main) / 2
	for k, c := range main[:len(main)-1] {
		l.receiver[c], l.discharge[c] = main[k+1], float32(2000+50*k)
		if k < step {
			l.height[c] = 600 // a plateau the river falls off
		}
	}
	mouth := main[len(main)-1]
	l.water[mouth], l.scored[mouth], l.score[mouth], l.height[mouth] = true, false, 0, 0
	out := build(l, defaults(), 5)
	rivers := ofKind(out.Features, world.PlaceRiver)
	if len(rivers) != 1 {
		t.Fatalf("want one named river, got %d", len(rivers))
	}
	falls := sightsOf(out, world.SightWaterfall)
	if len(falls) != 1 || falls[0].Cell != main[step-1] || !strings.HasPrefix(falls[0].Note, "the "+rivers[0].Name+" comes down 500 m in ") || !strings.HasSuffix(falls[0].Name, " Falls") {
		t.Fatalf("want one waterfall at the edge of the plateau, got %+v", falls)
	}
	deltas := sightsOf(out, world.SightDelta)
	if len(deltas) != 1 || deltas[0].Cell != main[len(main)-2] || deltas[0].Name != rivers[0].Name+" Delta" {
		t.Fatalf("want the river's delta at its mouth, got %+v", deltas)
	}
}

func TestANarrowChannelBetweenTwoOceansIsAStrait(t *testing.T) {
	l := flatLand()
	g := l.g
	a, b := geo.FromLonLat(0, 0), geo.FromLonLat(1.5, 0)
	for i := 0; i < g.N; i++ {
		lon, lat := geo.LonLat(g.Pos[i])
		channel := lon > 0 && lon < 1.5 && math.Abs(lat) < 0.03
		if geo.Dist(g.Pos[i], a) < 0.5 || geo.Dist(g.Pos[i], b) < 0.5 || channel {
			l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
		}
	}
	out := build(l, defaults(), 5)
	straits := sightsOf(out, world.SightStrait)
	if len(straits) == 0 {
		t.Fatalf("no strait pinned; seas: %+v", ofKind(out.Features, world.PlaceOcean, world.PlaceSea))
	}
	for _, s := range straits {
		if !l.water[s.Cell] || s.Lon < 20 || s.Lon > 66 || math.Abs(s.Lat) > 6 {
			t.Fatalf("strait %+v is not in the channel", s)
		}
		if !strings.HasPrefix(s.Name, "Strait of ") || !strings.Contains(s.Note, "km wide · between the ") {
			t.Fatalf("strait %+v", s)
		}
	}
}

func TestSightsThatAWorldLacksAreSimplyAbsent(t *testing.T) {
	l := flatLand() // no sea, no lakes, no volcanoes, no high ground
	s := defaults()
	s.roads = 0
	out := build(l, s, 5)
	for _, kind := range []string{world.SightVolcano, world.SightTrench, world.SightStrait, world.SightPass, world.SightLake, world.SightDelta, world.SightWaterfall, world.SightCanyon} {
		if n := len(sightsOf(out, kind)); n != 0 {
			t.Fatalf("%d sights of kind %s on a featureless plain", n, kind)
		}
	}
	names := map[string]bool{}
	for _, n := range allNames(out) {
		names[n] = true
	}
	for _, f := range out.Features {
		names[f.Name] = true
	}
	for _, s := range out.Sights {
		if s.Name == "" || s.Note == "" || names[s.Name] {
			t.Fatalf("sight %+v (name taken: %v)", s, names[s.Name])
		}
		names[s.Name] = true
	}
	if whole(1234567.4) != "1,234,567" || whole(999) != "999" || whole(-1500) != "-1,500" || whole(0) != "0" {
		t.Fatal("whole() writes figures wrong")
	}
}
