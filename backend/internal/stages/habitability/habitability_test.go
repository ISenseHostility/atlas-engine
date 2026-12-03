package habitability

import (
	"math"
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

func TestBuiltInSettingsParse(t *testing.T) {
	c, err := ParseConfig(builtin)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := c.food[biomeKey("  TEMPERATE Forest ")]; !ok || v != 1 {
		t.Fatalf("biome names match whatever their case: %v %v", v, ok)
	}
	if !c.noData["ice sheet"] {
		t.Fatal("the ice sheet must be a no-data biome")
	}
}

func TestWeightsAreShares(t *testing.T) {
	p := pipeline.Defaults()
	a, b, c, d := weights(p)
	if math.Abs(a+b+c+d-1) > 1e-12 || math.Abs(a-0.30) > 1e-12 || math.Abs(d-0.15) > 1e-12 {
		t.Fatalf("default weights: %v %v %v %v", a, b, c, d)
	}
	p.WeightTemperature, p.WeightWater, p.WeightFood, p.WeightTerrain = 1, 1, 0, 0
	if a, b, c, d = weights(p); a != 0.5 || b != 0.5 || c != 0 || d != 0 {
		t.Fatalf("only the ratio of the weights matters: %v %v %v %v", a, b, c, d)
	}
	p.WeightTemperature, p.WeightWater = 0, 0
	if a, b, c, d = weights(p); a != 0.25 || b != 0.25 || c != 0.25 || d != 0.25 {
		t.Fatalf("all weights at 0 count the factors equally: %v %v %v %v", a, b, c, d)
	}
}

func TestCurve(t *testing.T) {
	c := Curve{{-5, 0}, {10, 1}, {24, 1}, {32, 0}}
	for _, tc := range []struct{ x, want float64 }{
		{-40, 0}, {-5, 0}, {2.5, 0.5}, {10, 1}, {17, 1}, {24, 1}, {28, 0.5}, {32, 0}, {90, 0},
	} {
		if got := c.At(tc.x); math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("At(%v) = %v, want %v", tc.x, got, tc.want)
		}
	}
	// A discharge curve is read on a logarithmic axis: half way between 300
	// and 3000 m³/s is their geometric mean.
	l := Curve{{300, 0}, {3000, 1}}.log10()
	if got := l.At(math.Log10(math.Sqrt(300 * 3000))); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("log curve midpoint = %v, want 0.5", got)
	}
	if got := l.At(math.Log10(0)); got != 0 {
		t.Errorf("no discharge at all reads the low end, got %v", got)
	}
}

func TestBadSettingsAreRefused(t *testing.T) {
	edit := func(old, new string) []byte {
		s := string(builtin)
		if !strings.Contains(s, old) {
			t.Fatalf("built-in settings no longer contain %q", old)
		}
		return []byte(strings.Replace(s, old, new, 1))
	}
	cases := map[string][]byte{
		"unknown field":      edit(`"temperature"`, `"temprature"`),
		"moved to the app":   edit(`"water": {`, `"weights": {"food": 1}, "water": {`),
		"version":            edit(`"version": 1`, `"version": 2`),
		"decreasing curve":   edit(`[[150, 0], [600, 1]`, `[[600, 0], [150, 1]`),
		"score above 1":      edit(`[[-40, 0], [-15, 1]]`, `[[-40, 0], [-15, 1.5]]`),
		"zero discharge":     edit(`[[30, 0], [300, 0.4]`, `[[0, 0], [300, 0.4]`),
		"biome score":        edit(`"Savanna": 0.8`, `"Savanna": 8`),
		"default food":       edit(`"default": 0.4`, `"default": -0.4`),
		"not JSON":           []byte(`{`),
		"empty curve":        edit(`"elevation": [[1500, 1], [4500, 0]]`, `"elevation": []`),
		"curve of non-pairs": edit(`"slope": [[3, 1], [25, 0]]`, `"slope": [3, 25]`),
	}
	for name, raw := range cases {
		if _, err := ParseConfig(raw); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := SetDefaultConfig(cases["version"]); err == nil {
		t.Error("SetDefaultConfig must refuse settings that do not parse")
	}
}

func TestSpreadMeasuresDistance(t *testing.T) {
	g := grid.Get(4)
	const limit = 3000.0
	cost := infinite(g.N)
	cost[0] = 0
	spread(g, geo.EarthRadiusKm, cost, nil, limit)
	reached := 0
	for i := 1; i < g.N; i++ {
		direct := geo.Dist(g.Pos[0], g.Pos[i]) * geo.EarthRadiusKm
		if math.IsInf(cost[i], 1) {
			// Paths that hop between cell centres run long, by up to about a
			// quarter in the worst direction, so only cells well inside the
			// limit are sure to be reached.
			if direct < limit/1.3 {
				t.Fatalf("cell %d is %.0f km away but was not reached", i, direct)
			}
			continue
		}
		reached++
		if cost[i] > limit || cost[i] < direct-1e-6 || cost[i] > 1.3*direct {
			t.Fatalf("cell %d: path %.0f km, straight line %.0f km", i, cost[i], direct)
		}
	}
	if reached == 0 || reached == g.N-1 {
		t.Fatalf("the limit must stop the sweep part-way: %d of %d cells reached", reached, g.N)
	}

	// A closed cell is never entered, and a source's head start carries over.
	open := make([]bool, g.N)
	for i := range open {
		open[i] = true
	}
	blocked := int(g.Neighbors(0)[0])
	open[blocked] = false
	cost = infinite(g.N)
	cost[0] = 100
	spread(g, geo.EarthRadiusKm, cost, open, limit)
	if !math.IsInf(cost[blocked], 1) {
		t.Fatal("a closed cell was entered")
	}
	next := int(g.Neighbors(0)[1])
	if want := 100 + float64(g.Dist[int(g.NbrOff[0])+1])*geo.EarthRadiusKm; math.Abs(cost[next]-want) > 1e-9 {
		t.Fatalf("neighbour cost %v, want %v", cost[next], want)
	}
}

func TestFillCarriesScoresThreeRingsOut(t *testing.T) {
	g := grid.Get(4)
	score := make([]float32, g.N)
	limit := make([]uint8, g.N)
	score[0], limit[0] = 0.8, world.LimitWater
	filled := fill(g, score, limit)

	// Ring number of every cell around cell 0.
	ring := make([]int, g.N)
	for i := range ring {
		ring[i] = -1
	}
	ring[0] = 0
	queue := []int32{0}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for _, j := range g.Neighbors(int(i)) {
			if ring[j] < 0 {
				ring[j] = ring[i] + 1
				queue = append(queue, j)
			}
		}
	}
	for i, r := range ring {
		want := float32(0)
		if r <= fillRings {
			want = 0.8
		}
		if math.Abs(float64(filled[i]-want)) > 1e-6 {
			t.Fatalf("cell %d in ring %d: filled %v, want %v", i, r, filled[i], want)
		}
	}
	if score[int(g.Neighbors(0)[0])] != 0 {
		t.Fatal("fill must not write into the score itself")
	}
}
