package vector

import (
	"math"
	"reflect"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
)

// capClass marks the cells within radius (radians) of each centre with class
// 1, 2, …; the rest stay 0.
func capClass(g *grid.Grid, radius float64, centres ...geo.Vec3) []int32 {
	class := make([]int32, g.N)
	for i := 0; i < g.N; i++ {
		for k, c := range centres {
			if geo.Dist(g.Pos[i], c) < radius {
				class[i] = int32(k + 1)
			}
		}
	}
	return class
}

func TestOutlineOfACapIsOneClosedRing(t *testing.T) {
	g := grid.Get(5)
	centre := geo.FromLonLat(0.4, 0.3)
	rings := Outlines(g, capClass(g, 0.5, centre))
	if len(rings) != 1 || len(rings[1]) != 1 {
		t.Fatalf("want one ring for class 1, got %d classes and %d rings", len(rings), len(rings[1]))
	}
	ring := rings[1][0]
	if !Closed(ring) {
		t.Fatal("the ring does not end where it starts")
	}
	for _, p := range ring {
		if d := geo.Dist(p, centre); math.Abs(d-0.5) > 1.5*g.Spacing {
			t.Fatalf("ring point %.3f rad from the centre, want about 0.5", d)
		}
	}
	// Once round the cap: about its circumference.
	want := 2 * math.Pi * math.Sin(0.5) * geo.EarthRadiusKm
	if got := LengthKm(ring, geo.EarthRadiusKm); got < 0.9*want || got > 1.25*want {
		t.Fatalf("ring is %.0f km long, want about %.0f", got, want)
	}
}

func TestOutlinesRunWithTheClassOnTheLeft(t *testing.T) {
	g := grid.Get(5)
	centre := geo.FromLonLat(2, -0.4)
	island := capClass(g, 0.5, centre)
	hole := make([]int32, g.N)
	for i, c := range island {
		hole[i] = 1 - c
	}
	// Seen from outside, round the centre: positive is anticlockwise.
	turn := func(ring []geo.Vec3) float64 {
		sum := 0.0
		for k := 1; k < len(ring); k++ {
			sum += ring[k-1].Cross(ring[k]).Dot(centre)
		}
		return sum
	}
	if r := Outlines(g, island)[1]; len(r) != 1 || turn(r[0]) <= 0 {
		t.Fatal("the ring round an island should run anticlockwise")
	}
	if r := Outlines(g, hole)[1]; len(r) != 1 || turn(r[0]) >= 0 {
		t.Fatal("the ring round a hole should run clockwise")
	}
}

func TestOutlinesKeepClassesApart(t *testing.T) {
	g := grid.Get(5)
	a, b := geo.FromLonLat(0, 0), geo.FromLonLat(math.Pi, 0)
	// Class 1 has two separate patches, class 2 one.
	class := capClass(g, 0.3, a, geo.FromLonLat(1.5, 0.8))
	for i := 0; i < g.N; i++ {
		switch {
		case class[i] == 2:
			class[i] = 1
		case geo.Dist(g.Pos[i], b) < 0.3:
			class[i] = 2
		}
	}
	rings := Outlines(g, class)
	if len(rings[1]) != 2 || len(rings[2]) != 1 {
		t.Fatalf("want 2 rings for class 1 and 1 for class 2, got %d and %d", len(rings[1]), len(rings[2]))
	}
}

func TestOutlineAroundAPoleAndAcrossTheAntimeridian(t *testing.T) {
	g := grid.Get(5)
	for _, centre := range []geo.Vec3{{Z: 1}, geo.FromLonLat(math.Pi, 0.2)} {
		rings := Outlines(g, capClass(g, 0.4, centre))[1]
		if len(rings) != 1 || !Closed(rings[0]) {
			t.Fatalf("cap at %+v: want one closed ring, got %d", centre, len(rings))
		}
	}
}

func TestBordersRunBetweenLandClassesOnly(t *testing.T) {
	g := grid.Get(5)
	// Two classes share the northern half, split at the prime meridian plane;
	// the southern half is water.
	class := make([]int32, g.N)
	for i, p := range g.Pos {
		if p.Z > 0 {
			class[i] = 1
			if p.Y > 0 {
				class[i] = 2
			}
		}
	}
	lines := Borders(g, class)
	// One line from coast to coast, straight over the pole.
	if len(lines) != 1 {
		t.Fatalf("want one border line from coast to coast, got %d", len(lines))
	}
	total := 0.0
	for _, line := range lines {
		total += LengthKm(line, geo.EarthRadiusKm)
		for _, p := range line {
			if math.Abs(p.Y) > 1.5*g.Spacing {
				t.Fatalf("border point %+v is off the dividing plane", p)
			}
			if p.Z < -0.5*g.Spacing {
				t.Fatalf("border point %+v runs into the water", p)
			}
		}
	}
	// Pole to equator, twice.
	if want := math.Pi * geo.EarthRadiusKm; total < 0.9*want || total > 1.2*want {
		t.Fatalf("borders are %.0f km long, want about %.0f", total, want)
	}
}

func TestBordersMeetWhereThreeClassesDo(t *testing.T) {
	g := grid.Get(4)
	class := make([]int32, g.N)
	for i, p := range g.Pos {
		lon, _ := geo.LonLat(p)
		class[i] = 1 + int32(math.Floor((lon+math.Pi)/(2*math.Pi)*3))%3
	}
	lines := Borders(g, class)
	ends := map[geo.Vec3]int{}
	for _, line := range lines {
		ends[line[0]]++
		ends[line[len(line)-1]]++
	}
	junctions := 0
	for _, n := range ends {
		if n == 3 {
			junctions++
		}
	}
	// Three sectors meet at both poles.
	if junctions != 2 {
		t.Fatalf("want 2 points where three lines meet, got %d (%d lines)", junctions, len(lines))
	}
}

func TestChainCutsAtJunctionsAndClosesLoops(t *testing.T) {
	// A Y: three arms from node 0, one of them two segments long.
	y := Chain([][2]int32{{0, 1}, {0, 2}, {0, 3}, {3, 4}})
	want := [][]int32{{0, 1}, {0, 2}, {0, 3, 4}}
	if !reflect.DeepEqual(y, want) {
		t.Fatalf("Y: got %v, want %v", y, want)
	}
	loop := Chain([][2]int32{{5, 6}, {7, 5}, {6, 7}})
	if !reflect.DeepEqual(loop, [][]int32{{5, 6, 7, 5}}) {
		t.Fatalf("loop: got %v", loop)
	}
	if got := Chain(nil); len(got) != 0 {
		t.Fatalf("no segments: got %v", got)
	}
}

func TestSmoothAndSimplifyKeepEndsAndRings(t *testing.T) {
	var line []geo.Vec3
	for k := 0; k <= 20; k++ {
		wiggle := 0.004 * float64(k%2)
		line = append(line, geo.FromLonLat(0.02*float64(k), wiggle))
	}
	s := Smooth(line)
	if s[0] != line[0] || s[20] != line[20] {
		t.Fatal("smoothing moved the ends of an open line")
	}
	if math.Abs(s[10].Z) >= math.Abs(line[11].Z) {
		t.Fatal("smoothing did not flatten the zigzag")
	}
	if got := Simplify(s, 0.01); len(got) != 2 {
		t.Fatalf("a nearly straight line should keep its 2 ends, kept %d points", len(got))
	}
	g := grid.Get(4)
	ring := Outlines(g, capClass(g, 0.5, geo.FromLonLat(1, 0.2)))[1][0]
	for _, r := range [][]geo.Vec3{Smooth(ring), Simplify(ring, 0.02), Simplify(ring, 10)} {
		if !Closed(r) || len(r) < 4 {
			t.Fatalf("a ring came out open or flat: %d points", len(r))
		}
	}
}

func TestSplitAntimeridian(t *testing.T) {
	parts := SplitAntimeridian([][2]float64{{170, 0}, {178, 4}, {-178, 6}, {-170, 10}})
	if len(parts) != 2 {
		t.Fatalf("want 2 parts, got %d", len(parts))
	}
	end, start := parts[0][len(parts[0])-1], parts[1][0]
	if end != [2]float64{180, 5} || start != [2]float64{-180, 5} {
		t.Fatalf("edge points %v and %v, want (180, 5) and (-180, 5)", end, start)
	}
	for _, part := range parts {
		for i := 1; i < len(part); i++ {
			if math.Abs(part[i][0]-part[i-1][0]) > 180 {
				t.Fatalf("part still jumps: %v", part)
			}
		}
	}
	if one := SplitAntimeridian([][2]float64{{-10, 0}, {10, 0}}); len(one) != 1 || len(one[0]) != 2 {
		t.Fatalf("a line that stays on the map should come back whole: %v", one)
	}
}
