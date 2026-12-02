package countries

import (
	"bytes"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
	"unicode"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// flatLand is a sphere of level-5 land, 100 m high, score 0.5 everywhere, no rivers.
func flatLand() *land {
	g := grid.Get(5)
	l := &land{g: g, height: make([]float32, g.N), water: make([]bool, g.N), scored: make([]bool, g.N),
		score: make([]float32, g.N), receiver: make([]int32, g.N), discharge: make([]float32, g.N)}
	for i := 0; i < g.N; i++ {
		l.height[i], l.scored[i], l.score[i], l.receiver[i] = 100, true, 0.5, -1
	}
	return l
}

func defaults() settings { return settingsFrom(pipeline.Defaults()) }

func cellAt(g *grid.Grid, x, y, z float64) int32 {
	return g.Nearest(geo.Vec3{X: x, Y: y, Z: z}.Norm())
}

func kmBetween(g *grid.Grid, a, b int32) float64 {
	return geo.Dist(g.Pos[a], g.Pos[b]) * geo.EarthRadiusKm
}

func TestCapitalsTakeTheBestLand(t *testing.T) {
	l := flatLand()
	a, b := cellAt(l.g, 1, 0, 0), cellAt(l.g, -1, 0, 0)
	l.score[a], l.score[b] = 1, 1
	s := defaults()
	s.count = 2
	caps, spacing := pickCapitals(l, s)
	if len(caps) != 2 {
		t.Fatalf("want 2 capitals, got %d", len(caps))
	}
	if caps[0].cell != min(a, b) || caps[1].cell != max(a, b) {
		t.Fatalf("capitals at %d and %d, want the two best cells %d and %d, lower index first", caps[0].cell, caps[1].cell, min(a, b), max(a, b))
	}
	if !(caps[0].strength > 0 && caps[1].strength > 0) || math.Max(caps[0].strength, caps[1].strength) != 1 {
		t.Fatalf("strengths %v and %v: both must be above 0 and the larger exactly 1", caps[0].strength, caps[1].strength)
	}
	if want := math.Sqrt(4 * math.Pi * geo.EarthRadiusKm * geo.EarthRadiusKm / 2); math.Abs(spacing-want) > 0.01*want {
		t.Fatalf("even spacing %.0f km, want %.0f", spacing, want)
	}
}

func TestCapitalsKeepApart(t *testing.T) {
	for _, spread := range []float64{1, 0} {
		l := flatLand()
		s := defaults()
		s.count, s.spread = 30, spread
		caps, spacing := pickCapitals(l, s)
		if len(caps) != 30 {
			t.Fatalf("spread %v: want 30 capitals, got %d", spread, len(caps))
		}
		floor := math.Max(3*l.g.SpacingKm(), 0.2*spacing)
		for i := range caps {
			for j := i + 1; j < len(caps); j++ {
				if d := kmBetween(l.g, caps[i].cell, caps[j].cell); d < floor-1e-6 {
					t.Fatalf("spread %v: capitals %d and %d are %.0f km apart, under the floor of %.0f", spread, i, j, d, floor)
				}
			}
		}
	}
}

func TestCapitalsNeedHabitableLand(t *testing.T) {
	l := flatLand()
	s := defaults()
	s.wilderness = 0.6 // every cell scores 0.5
	if caps, _ := pickCapitals(l, s); len(caps) != 0 {
		t.Fatalf("land below the wilderness threshold got %d capitals", len(caps))
	}
	l = flatLand()
	for i := range l.water {
		l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
	}
	caps, spacing := pickCapitals(l, defaults())
	if len(caps) != 0 || spacing != 0 {
		t.Fatalf("an ocean world got %d capitals and a spacing of %v", len(caps), spacing)
	}
}

// ---- growth -------------------------------------------------------------------

// share is the part of the cells picked by in that pred holds for.
func share(g *grid.Grid, in func(p geo.Vec3) bool, pred func(i int) bool) float64 {
	all, yes := 0, 0
	for i := 0; i < g.N; i++ {
		if in(g.Pos[i]) {
			all++
			if pred(i) {
				yes++
			}
		}
	}
	if all == 0 {
		return math.NaN()
	}
	return float64(yes) / float64(all)
}

func TestBorderSettlesOnTheRidge(t *testing.T) {
	l := flatLand()
	g := l.g
	// A closed ring of mountains around the +X pole, well off the midline.
	for i := 0; i < g.N; i++ {
		if x := g.Pos[i].X; x > 0.25 && x < 0.35 {
			l.height[i] = 6000
		}
	}
	caps := []capital{{cellAt(g, 1, 0, 0), 1}, {cellAt(g, -1, 0, 0), 1}}
	s := defaults()
	s.heartland = 0
	between := func(p geo.Vec3) bool { return p.X > 0.1 && p.X < 0.2 }

	s.mountain = 0
	owner := grow(l, s, caps, 5000)
	if got := share(g, between, func(i int) bool { return owner[i] == 0 }); got < 0.9 {
		t.Fatalf("without a mountain barrier the border is the midline, but the near capital holds only %.0f%% of the land short of the ridge", 100*got)
	}

	s.mountain = 5
	owner = grow(l, s, caps, 5000)
	if got := share(g, between, func(i int) bool { return owner[i] == 1 }); got < 0.95 {
		t.Fatalf("with a strong mountain barrier the far capital should hold the land up to the ridge, but holds %.0f%%", 100*got)
	}
	if got := share(g, func(p geo.Vec3) bool { return p.X > 0.4 }, func(i int) bool { return owner[i] == 0 }); got != 1 {
		t.Fatalf("the land inside the ring belongs to its own capital, but only %.0f%% does", 100*got)
	}
}

func TestRiversUniteAndDivide(t *testing.T) {
	dry := flatLand()
	wet := flatLand()
	g := wet.g
	a := cellAt(g, 0, 1, 0)
	b := g.Neighbors(int(a))[0]
	var c int32 = -1
	var dbc float64
	for k, j := range g.Neighbors(int(b)) {
		if j != a {
			c, dbc = j, float64(g.Dist[int(g.NbrOff[b])+k])*geo.EarthRadiusKm
			break
		}
	}
	dab := float64(g.Dist[g.NbrOff[a]]) * geo.EarthRadiusKm
	wet.receiver[a] = b
	wet.discharge[a], wet.discharge[b] = 30000, 30000

	s := defaults() // river barrier 1, travel along rivers 0.5
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-6*math.Max(1, math.Abs(want)) }
	if got, want := stepCost(wet, s, a, b, dab), 0.6*stepCost(dry, s, a, b, dab); !near(got, want) {
		t.Fatalf("a step down a great river costs %v, want %v (40%% off)", got, want)
	}
	if got, want := stepCost(wet, s, b, a, dab), 0.6*stepCost(dry, s, b, a, dab); !near(got, want) {
		t.Fatalf("a step up a great river costs %v, want %v (40%% off)", got, want)
	}
	if got, want := stepCost(wet, s, c, b, dbc), stepCost(dry, s, c, b, dbc)+800; !near(got, want) {
		t.Fatalf("stepping into a great river from the side costs %v, want %v (800 km more)", got, want)
	}
	if got, want := stepCost(wet, s, b, c, dbc), stepCost(dry, s, b, c, dbc); !near(got, want) {
		t.Fatalf("leaving the river costs %v, want the dry cost %v", got, want)
	}
	s.river, s.riverTravel = 0, 0
	for _, step := range [][2]int32{{a, b}, {c, b}, {b, c}} {
		d := kmBetween(g, step[0], step[1])
		if got, want := stepCost(wet, s, step[0], step[1], d), stepCost(dry, s, step[0], step[1], d); !near(got, want) {
			t.Fatalf("with rivers switched off a step costs %v, want the dry cost %v", got, want)
		}
	}
}

func TestSeaReachLimitsCrossings(t *testing.T) {
	belt := func(half float64) *land {
		l := flatLand()
		for i := 0; i < l.g.N; i++ {
			if math.Abs(l.g.Pos[i].X) < half {
				l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
			}
		}
		return l
	}
	s := defaults()
	s.heartland = 0

	// A sea about 3,900 km wide between two continents.
	wide := belt(0.3)
	g := wide.g
	caps := []capital{{cellAt(g, 1, 0, 0), 1}}
	s.seaReachKm = 2000
	owner := grow(wide, s, caps, 5000)
	for i := 0; i < g.N; i++ {
		if g.Pos[i].X < -0.35 && owner[i] >= 0 {
			t.Fatalf("cell %d lies beyond a 3,900 km sea but was claimed with a reach of 2,000 km", i)
		}
		if g.Pos[i].X > 0.35 && owner[i] != 0 {
			t.Fatalf("cell %d on the capital's own continent has owner %d", i, owner[i])
		}
	}
	s.seaReachKm = 0
	owner = grow(wide, s, caps, 5000)
	for i := 0; i < g.N; i++ {
		if wide.water[i] && owner[i] >= 0 {
			t.Fatalf("water cell %d was entered with no reach across water", i)
		}
	}

	// A strait about 1,300 km wide.
	narrow := belt(0.1)
	s.seaReachKm = 2000
	owner = grow(narrow, s, caps, 5000)
	for i := 0; i < g.N; i++ {
		if !narrow.water[i] && owner[i] != 0 {
			t.Fatalf("land cell %d across a 1,300 km strait has owner %d with a reach of 2,000 km", i, owner[i])
		}
	}
}

func TestHeartlandGivesAHeadStart(t *testing.T) {
	l := flatLand()
	g := l.g
	caps := []capital{{cellAt(g, 1, 0, 0), 1}, {cellAt(g, -1, 0, 0), 0.2}}
	count := func(owner []int16) (n [2]int) {
		for _, o := range owner {
			if o >= 0 {
				n[o]++
			}
		}
		return n
	}
	s := defaults()
	s.heartland = 0
	n := count(grow(l, s, caps, 5000))
	if n[0]+n[1] != g.N || math.Abs(float64(n[0]-n[1])) > 0.05*float64(g.N) {
		t.Fatalf("with no heartland advantage two capitals on plain land share it evenly, got %d and %d cells", n[0], n[1])
	}
	s.heartland = 1
	owner := grow(l, s, caps, 5000)
	m := count(owner)
	if m[0] <= n[0] || m[0] <= m[1] {
		t.Fatalf("the stronger capital should gain land from its head start: %d cells before, %d after, the weaker one has %d", n[0], m[0], m[1])
	}
	if owner[caps[1].cell] != 1 {
		t.Fatal("a capital always keeps its own cell")
	}
}

func TestStepCostStaysPositive(t *testing.T) {
	l := flatLand()
	g := l.g
	for i := 0; i < g.N; i++ {
		l.height[i] = float32(i%10) * 1000
		l.score[i] = float32(i % 2)
		l.discharge[i] = []float32{0, 1, 1e6}[i%3]
		if i%4 == 0 {
			l.receiver[i] = g.Neighbors(i)[0]
		}
		if i%7 == 0 {
			l.water[i], l.height[i], l.scored[i], l.score[i] = true, 0, false, 0
		}
	}
	l.findBasins() // so the divide between basins is priced too
	for name, s := range map[string]settings{
		"all zero": {},
		"all max":  {count: 250, spread: 1, wilderness: 1, mountain: 5, river: 5, wasteland: 5, riverTravel: 1, heartland: 1, seaReachKm: 2000},
	} {
		for i := 0; i < g.N; i++ {
			o := int(g.NbrOff[i])
			for k, j := range g.Neighbors(i) {
				d := float64(g.Dist[o+k]) * geo.EarthRadiusKm
				if c := stepCost(l, s, int32(i), j, d); !(c > 0) || math.IsInf(c, 0) {
					t.Fatalf("%s: step %d → %d costs %v", name, i, j, c)
				}
			}
		}
	}
}

// ---- the finished output ------------------------------------------------------

// seaBelt is flatLand with a strait about 1,300 km wide around the X = 0 circle.
func seaBelt() *land {
	l := flatLand()
	for i := 0; i < l.g.N; i++ {
		if math.Abs(l.g.Pos[i].X) < 0.1 {
			l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
		}
	}
	return l
}

func km2(g *grid.Grid, i int) float64 {
	return float64(g.Area[i]) * geo.EarthRadiusKm * geo.EarthRadiusKm
}

// checkIDRules fails unless the output obeys the id and table rules.
func checkIDRules(t *testing.T, l *land, out *world.Countries) {
	t.Helper()
	g := l.g
	n := len(out.Table)
	land, claimed := 0.0, 0.0
	for i, id := range out.Country {
		if l.water[i] {
			if id != world.CountryWater {
				t.Fatalf("water cell %d has id %d", i, id)
			}
			continue
		}
		land += km2(g, i)
		if id == world.CountryWater || (int(id) > n && id != world.CountryUnclaimed) {
			t.Fatalf("land cell %d has id %d with %d countries", i, id, n)
		}
		if id != world.CountryUnclaimed {
			claimed += km2(g, i)
		}
	}
	sum, smallest, largest := 0.0, math.Inf(1), 0.0
	for i, c := range out.Table {
		if c.ID != i+1 {
			t.Fatalf("row %d has id %d: ids must run 1…N without gaps", i, c.ID)
		}
		if int(out.Country[c.Capital]) != c.ID {
			t.Fatalf("country %d does not own its capital cell %d (id there: %d)", c.ID, c.Capital, out.Country[c.Capital])
		}
		if !(c.AreaKm2 > 0) || !(c.Habitability >= 0 && c.Habitability <= 1) || c.Color < 0 {
			t.Fatalf("country %d: area %v, habitability %v, colour %d", c.ID, c.AreaKm2, c.Habitability, c.Color)
		}
		if !(math.Abs(c.CapitalLat) <= 90 && math.Abs(c.CapitalLon) <= 180) {
			t.Fatalf("country %d: capital at %v, %v", c.ID, c.CapitalLon, c.CapitalLat)
		}
		sum += c.AreaKm2
		smallest, largest = math.Min(smallest, c.AreaKm2), math.Max(largest, c.AreaKm2)
	}
	st := out.Stats
	if st.Countries != n {
		t.Fatalf("stats count %d countries, the table has %d", st.Countries, n)
	}
	for _, v := range []float64{st.ClaimedPct, st.LargestKm2, st.SmallestKm2} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			t.Fatalf("stats: %+v", st)
		}
	}
	if n == 0 {
		if st.ClaimedPct != 0 || st.LargestKm2 != 0 || st.SmallestKm2 != 0 {
			t.Fatalf("stats of an empty map: %+v", st)
		}
		return
	}
	if st.SmallestKm2 != smallest || st.LargestKm2 != largest {
		t.Fatalf("stats give %v…%v km², the table %v…%v", st.SmallestKm2, st.LargestKm2, smallest, largest)
	}
	if math.Abs(sum-claimed) > 0.001*claimed || math.Abs(st.ClaimedPct-100*claimed/land) > 0.01 {
		t.Fatalf("areas sum to %.0f km², claimed land is %.0f km² (%.2f%% of land; stats say %.2f%%)", sum, claimed, 100*claimed/land, st.ClaimedPct)
	}
}

func TestBuildObeysTheIdRules(t *testing.T) {
	l := seaBelt()
	s := defaults()
	s.count = 12
	out := build(l, s, 5)
	if out.Level != 5 || len(out.Country) != l.g.N {
		t.Fatalf("level %d, %d cells", out.Level, len(out.Country))
	}
	if n := len(out.Table); n < 2 || n > 12 {
		t.Fatalf("asked for 12 countries on two continents, got %d", n)
	}
	checkIDRules(t, l, out)
}

func TestNeighboursNeverShareAColour(t *testing.T) {
	l := seaBelt()
	s := defaults()
	s.count = 40
	out := build(l, s, 5)
	g := l.g
	borders := 0
	for i, a := range out.Country {
		if a == world.CountryWater || a == world.CountryUnclaimed {
			continue
		}
		for _, j := range g.Neighbors(i) {
			b := out.Country[j]
			if b == world.CountryWater || b == world.CountryUnclaimed || b == a {
				continue
			}
			borders++
			if out.Table[a-1].Color == out.Table[b-1].Color {
				t.Fatalf("neighbours %d and %d share colour %d", a, b, out.Table[a-1].Color)
			}
		}
	}
	if borders == 0 {
		t.Fatal("40 countries share no border at all")
	}
}

func TestWildernessLeavesPoorLandEmpty(t *testing.T) {
	l := flatLand()
	g := l.g
	for i := 0; i < g.N; i++ {
		switch z := g.Pos[i].Z; {
		case z > 0.8: // poor land
			l.score[i] = 0.05
		case z < -0.8: // land with no score, like an ice sheet
			l.scored[i], l.score[i] = false, 0
		}
	}
	s := defaults()
	s.wilderness = 0.1
	out := build(l, s, 5)
	if len(out.Table) == 0 {
		t.Fatal("no countries at all")
	}
	for i, id := range out.Country {
		if math.Abs(g.Pos[i].Z) > 0.9 && id != world.CountryUnclaimed {
			t.Fatalf("cell %d is poor or unscored land but belongs to country %d", i, id)
		}
	}
	s.wilderness = 0
	out = build(l, s, 5)
	for i, id := range out.Country {
		if id == world.CountryUnclaimed {
			t.Fatalf("with no wilderness cell %d is still unclaimed", i)
		}
	}
}

func TestSpecksAreMerged(t *testing.T) {
	l := flatLand()
	g := l.g
	for i := 0; i < g.N; i++ {
		if i%2 == 0 {
			l.score[i] = 0.05 // under the wilderness threshold, scattered everywhere
		}
	}
	s := defaults()
	s.wilderness = 0.1
	out := build(l, s, 5)
	checkIDRules(t, l, out)
	capital := make([]bool, g.N)
	for _, c := range out.Table {
		capital[c.Capital] = true
	}
	seen := make([]bool, g.N)
	for start := 0; start < g.N; start++ {
		if seen[start] {
			continue
		}
		id := out.Country[start]
		size, holdsCapital, bordersOther := 0, false, false
		stack := []int32{int32(start)}
		seen[start] = true
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			size++
			holdsCapital = holdsCapital || capital[i]
			for _, j := range g.Neighbors(int(i)) {
				if out.Country[j] != id {
					bordersOther = true
				} else if !seen[j] {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
		if size < 4 && !holdsCapital && bordersOther {
			t.Fatalf("a speck of %d cells with id %d is left around cell %d", size, id, start)
		}
	}
}

func TestWeakNeighbourIsDissolved(t *testing.T) {
	l := flatLand()
	g := l.g
	strong := cellAt(g, 1, 0, 0)
	// A capital three cells away with almost no strength: the strong one's
	// head start swallows everything around it.
	weak := strong
	for step := 0; step < 3; step++ {
		far := weak
		for _, j := range g.Neighbors(int(weak)) {
			if kmBetween(g, strong, j) > kmBetween(g, strong, far) {
				far = j
			}
		}
		weak = far
	}
	other := cellAt(g, -1, 0, 0)
	s := defaults()
	s.heartland = 1
	caps := []capital{{strong, 1}, {weak, 0.01}, {other, 1}}
	out, _ := assemble(l, s, caps, nil, 5000, 5, testRand(1))
	checkIDRules(t, l, out)
	if len(out.Table) != 2 {
		t.Fatalf("the squeezed country should be dissolved, leaving 2, got %d", len(out.Table))
	}
	if out.Table[0].Capital != strong || out.Table[1].Capital != other {
		t.Fatalf("the survivors keep their pick order: capitals %d and %d, want %d and %d", out.Table[0].Capital, out.Table[1].Capital, strong, other)
	}
	if out.Country[weak] != 1 {
		t.Fatalf("the dissolved capital's cell goes to its strong neighbour, got id %d", out.Country[weak])
	}
	for _, c := range out.Table {
		if c.AreaKm2 < minCountryKm2(g, 5000) {
			t.Fatalf("country %d is under the minimum size: %v km²", c.ID, c.AreaKm2)
		}
	}
}

func TestBuildIsRepeatable(t *testing.T) {
	make1 := func() *world.Countries {
		l := seaBelt()
		for i := 0; i < l.g.N; i++ {
			if !l.water[i] {
				l.height[i] = float32(i%13) * 400
				l.score[i] = float32(i%5) / 4
				l.discharge[i] = float32(i%11) * 900
			}
		}
		s := defaults()
		s.count = 60
		return build(l, s, 5)
	}
	a, b := make1(), make1()
	if !bytes.Equal(a.Country, b.Country) || !reflect.DeepEqual(a.Table, b.Table) || a.Stats != b.Stats {
		t.Fatal("two runs on the same world differ")
	}
	if len(a.Table) < 2 {
		t.Fatalf("only %d countries", len(a.Table))
	}
}

func TestNoHabitableLandGivesNoCountries(t *testing.T) {
	barren := flatLand()
	for i := range barren.score {
		barren.score[i] = 0
	}
	ocean := flatLand()
	for i := range ocean.water {
		ocean.water[i], ocean.scored[i], ocean.score[i], ocean.height[i] = true, false, 0, 0
	}
	for name, l := range map[string]*land{"barren": barren, "ocean": ocean} {
		out := build(l, defaults(), 5)
		if len(out.Table) != 0 {
			t.Fatalf("%s: %d countries on a world nobody can live on", name, len(out.Table))
		}
		checkIDRules(t, l, out)
		for i, id := range out.Country {
			if !l.water[i] && id != world.CountryUnclaimed {
				t.Fatalf("%s: land cell %d has id %d", name, i, id)
			}
		}
	}
}

func TestTooManyCountriesStillEnds(t *testing.T) {
	// One small continent, about a twentieth of the planet: far too little
	// room for 250 capitals.
	l := flatLand()
	for i := 0; i < l.g.N; i++ {
		if l.g.Pos[i].X <= 0.9 {
			l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
		}
	}
	s := defaults()
	s.count = 250
	out := build(l, s, 5)
	if n := len(out.Table); n < 2 || n >= 250 {
		t.Fatalf("asked for 250 countries on a small continent: want fewer, at least 2, got %d", n)
	}
	checkIDRules(t, l, out)
}

// The divide between two large river basins is a ridgeline, however low:
// crossing it costs extra, scaled by the mountain barrier.
func TestBasinDividesCostExtra(t *testing.T) {
	l := flatLand()
	g := l.g
	// Everything east of the X = 0 circle drains to the +X pole, the rest to
	// the -X pole: two basins of half a planet each.
	for i := 0; i < g.N; i++ {
		east := g.Pos[i].X > 0
		best := int32(-1)
		for _, j := range g.Neighbors(i) {
			further := g.Pos[j].X > g.Pos[i].X
			if !east {
				further = g.Pos[j].X < g.Pos[i].X
			}
			if (g.Pos[j].X > 0) == east && further && (best < 0 || math.Abs(g.Pos[j].X) > math.Abs(g.Pos[best].X)) {
				best = j
			}
		}
		l.receiver[i] = best
	}
	l.findBasins()
	var a, b int32 = -1, -1 // neighbours on either side of the divide
	for i := 0; i < g.N && a < 0; i++ {
		for _, j := range g.Neighbors(i) {
			if l.basin[i] != l.basin[j] {
				a, b = int32(i), j
				break
			}
		}
	}
	if a < 0 || l.basinBig[a] != 1 || l.basinBig[b] != 1 {
		t.Fatalf("expected two full-size basins meeting at cells %d and %d", a, b)
	}
	plain := flatLand()
	d := kmBetween(g, a, b)
	s := defaults()
	s.mountain = 2
	if got, want := stepCost(l, s, a, b, d), stepCost(plain, s, a, b, d)+2*400; math.Abs(got-want) > 1e-6*want {
		t.Fatalf("a step across the divide costs %v, want %v (400 km per barrier unit more)", got, want)
	}
	s.mountain = 0
	if got, want := stepCost(l, s, a, b, d), stepCost(plain, s, a, b, d); math.Abs(got-want) > 1e-6*want {
		t.Fatalf("with no mountain barrier the divide costs nothing extra: %v, want %v", got, want)
	}
	// Inside one basin there is no divide to cross.
	s.mountain = 2
	for i := 0; i < g.N; i++ {
		for _, j := range g.Neighbors(i) {
			if l.basin[i] == l.basin[j] && l.receiver[i] != j && l.receiver[j] != int32(i) {
				d := kmBetween(g, int32(i), j)
				if got, want := stepCost(l, s, int32(i), j, d), stepCost(plain, s, int32(i), j, d); math.Abs(got-want) > 1e-6*want {
					t.Fatalf("a step inside one basin costs %v, want %v", got, want)
				}
				return
			}
		}
	}
}

// ---- pins added after review: each fails when the behaviour it names breaks ----

func TestCapitalFloorHoldsOnClusteredLand(t *testing.T) {
	l := flatLand()
	g := l.g
	for i := 0; i < g.N; i++ {
		if g.Pos[i].X > 0.98 { // one small patch of the best land
			l.score[i] = 1
		}
	}
	s := defaults()
	s.count, s.spread = 5, 0
	caps, spacing := pickCapitals(l, s)
	if len(caps) != 5 {
		t.Fatalf("want 5 capitals, got %d", len(caps))
	}
	floor := math.Max(3*g.SpacingKm(), 0.2*spacing)
	for i := range caps {
		for j := i + 1; j < len(caps); j++ {
			if d := kmBetween(g, caps[i].cell, caps[j].cell); d < floor-1e-6 {
				t.Fatalf("capitals %d and %d crowd onto the best land: %.0f km apart, floor %.0f", i, j, d, floor)
			}
		}
	}
}

func TestCapitalSpreadPushesCapitalsApart(t *testing.T) {
	l := flatLand()
	g := l.g
	first := cellAt(g, 1, 0, 0)
	near := cellAt(g, 0.809, 0.588, 0) // about 4,000 km from the first
	far := cellAt(g, -1, 0, 0)
	l.score[first], l.score[near], l.score[far] = 1, 0.99, 0.98
	s := defaults()
	s.count = 2
	s.spread = 0
	if caps, _ := pickCapitals(l, s); len(caps) != 2 || caps[0].cell != first || caps[1].cell != near {
		t.Fatalf("with no spread the second capital takes the next best land (cell %d), got %+v", near, caps)
	}
	s.spread = 1
	if caps, _ := pickCapitals(l, s); len(caps) != 2 || caps[0].cell != first || caps[1].cell != far {
		t.Fatalf("with full spread the second capital goes far from the first (cell %d), got %+v", far, caps)
	}
}

func TestStrengthFollowsTheLandAround(t *testing.T) {
	l := flatLand()
	g := l.g
	for i := 0; i < g.N; i++ {
		if g.Pos[i].X > 0.9 {
			l.score[i] = 1
		}
	}
	s := defaults()
	s.count = 20
	caps, _ := pickCapitals(l, s)
	strongest, weakest := caps[0], caps[0]
	for _, c := range caps {
		if c.strength > strongest.strength {
			strongest = c
		}
		if c.strength < weakest.strength {
			weakest = c
		}
	}
	if strongest.strength != 1 || g.Pos[strongest.cell].X <= 0.9 {
		t.Fatalf("the strongest capital should sit in the rich land with strength 1: %+v at X = %.2f", strongest, g.Pos[strongest.cell].X)
	}
	if weakest.strength > 0.8 {
		t.Fatalf("a capital on plain land should be clearly weaker, got %v", weakest.strength)
	}
}

func TestStepCostTerms(t *testing.T) {
	g := grid.Get(5)
	a := cellAt(g, 0, 1, 0)
	b := g.Neighbors(int(a))[0]
	d := float64(g.Dist[g.NbrOff[a]]) * geo.EarthRadiusKm
	s := defaults() // every barrier 1
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-6*math.Max(1, math.Abs(want)) }

	// Poor land: a score of 0 costs 2 km more per km than a score of 1.
	good, poor := flatLand(), flatLand()
	good.score[b], poor.score[b] = 1, 0
	if got, want := stepCost(poor, s, a, b, d)-stepCost(good, s, a, b, d), 2*d; !near(got, want) {
		t.Fatalf("entering the poorest land costs %v more than the best, want %v", got, want)
	}

	// Water: three times the distance, plus 100 km for putting to sea.
	sea := flatLand()
	sea.water[b], sea.height[b] = true, 0
	if got, want := stepCost(sea, s, a, b, d), 3*d+100; !near(got, want) {
		t.Fatalf("putting to sea costs %v, want %v", got, want)
	}
	sea.water[a], sea.height[a] = true, 0
	if got, want := stepCost(sea, s, a, b, d), 3*d; !near(got, want) {
		t.Fatalf("a step over open water costs %v, want %v", got, want)
	}

	// Climbing: the same altitude reached by a steep step costs 2 km more per km.
	level, steep := flatLand(), flatLand()
	level.height[a], level.height[b] = 2500, 2500
	steep.height[a], steep.height[b] = 0, 2500 // about 10 m per km: past the full climb
	if got, want := stepCost(steep, s, a, b, d)-stepCost(level, s, a, b, d), 2*d; !near(got, want) {
		t.Fatalf("a steep climb costs %v more than a level step at the same height, want %v", got, want)
	}
}

func TestSeaReachIsPerCrossing(t *testing.T) {
	// Two straits of about 660 km each, with land between them.
	l := flatLand()
	g := l.g
	for i := 0; i < g.N; i++ {
		if x := math.Abs(g.Pos[i].X); x > 0.2 && x < 0.3 {
			l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
		}
	}
	s := defaults()
	s.seaReachKm = 800 // enough for either strait, not for both in one go
	owner := grow(l, s, []capital{{cellAt(g, 1, 0, 0), 1}}, 5000)
	for i := 0; i < g.N; i++ {
		if !l.water[i] && owner[i] != 0 {
			t.Fatalf("land cell %d (X = %.2f) was not reached: the reach must count each crossing afresh", i, g.Pos[i].X)
		}
	}
}

func TestSmallPatchesCountAsSpecks(t *testing.T) {
	l := flatLand()
	g := l.g
	centre := cellAt(g, 0, 0, 1)
	hole := func() []uint8 {
		ids := make([]uint8, g.N)
		for i := range ids {
			ids[i] = 1
		}
		ids[centre] = world.CountryUnclaimed
		for _, j := range g.Neighbors(int(centre)) {
			ids[j] = world.CountryUnclaimed
		}
		return ids
	}
	caps := []capital{{cellAt(g, 0, 0, -1), 1}}

	// A wilderness hole of seven cells is no speck by cell count alone…
	ids := hole()
	mergeSpecks(l, caps, ids, 0)
	if ids[centre] != world.CountryUnclaimed {
		t.Fatal("a seven-cell hole was merged with no area rule in force")
	}
	// …but is one when it is small next to the countries around it.
	ids = hole()
	mergeSpecks(l, caps, ids, 1e6)
	for i, id := range ids {
		if id != 1 {
			t.Fatalf("cell %d of a hole under the speck area kept id %d", i, id)
		}
	}
}

func TestTinyIslandIsNotSplit(t *testing.T) {
	// Three cells of land in an ocean, two claimed by one country and one by
	// another, neither with a capital there: no solid land to merge into.
	l := flatLand()
	g := l.g
	a := cellAt(g, 0, 0, 1)
	b, c := g.Neighbors(int(a))[0], g.Neighbors(int(a))[1]
	ids := make([]uint8, g.N)
	for i := 0; i < g.N; i++ {
		l.water[i] = true
	}
	for _, i := range []int32{a, b, c} {
		l.water[i] = false
	}
	ids[a], ids[b], ids[c] = 3, 3, 7
	mergeSpecks(l, nil, ids, 0)
	if ids[a] != 3 || ids[b] != 3 || ids[c] != 3 {
		t.Fatalf("a tiny island should end up with one owner, the one holding most of it: got %d, %d, %d", ids[a], ids[b], ids[c])
	}
}

func TestFiguresDescribeTheCountry(t *testing.T) {
	l := flatLand() // every cell scores 0.5
	s := defaults()
	s.count = 6
	out := build(l, s, 5)
	if len(out.Table) < 2 {
		t.Fatalf("only %d countries", len(out.Table))
	}
	for _, c := range out.Table {
		if c.Habitability != 0.5 {
			t.Fatalf("country %d on land that scores 0.5 everywhere reports habitability %v", c.ID, c.Habitability)
		}
	}
}

// ---- cities and names ---------------------------------------------------------

func testRand(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 99)) }

func TestCitiesKeepClearOfCapitalsAndEachOther(t *testing.T) {
	l := flatLand()
	g := l.g
	s := defaults()
	s.count, s.cities = 6, 30
	caps, _ := pickCapitals(l, s)
	cities := pickCities(l, s, caps)
	if len(caps) != 6 || len(cities) != 30 {
		t.Fatalf("want 6 capitals and 30 cities, got %d and %d", len(caps), len(cities))
	}
	// The floor for 36 settlements sharing the whole planet.
	even := math.Sqrt(4 * math.Pi * geo.EarthRadiusKm * geo.EarthRadiusKm / 36)
	floor := math.Max(2*g.SpacingKm(), 0.2*even)
	sites := append([]int32(nil), cities...)
	for _, c := range caps {
		sites = append(sites, c.cell)
	}
	for i := range sites {
		for j := i + 1; j < len(sites); j++ {
			if d := kmBetween(g, sites[i], sites[j]); d < floor-1e-6 {
				t.Fatalf("settlements at cells %d and %d are %.0f km apart, under the floor of %.0f", sites[i], sites[j], d, floor)
			}
		}
	}
	s.cities = 0
	if got := pickCities(l, s, caps); len(got) != 0 {
		t.Fatalf("asked for no cities, got %d", len(got))
	}
}

func TestCitiesTakeTheBestLandLeft(t *testing.T) {
	l := flatLand()
	g := l.g
	best := cellAt(g, 0, 1, 0)
	l.score[best] = 0.9
	s := defaults()
	s.count, s.cities = 2, 1
	caps := []capital{{cellAt(g, 1, 0, 0), 1}, {cellAt(g, -1, 0, 0), 1}}
	if cities := pickCities(l, s, caps); len(cities) != 1 || cities[0] != best {
		t.Fatalf("the one city should take the best land away from the capitals (cell %d), got %v", best, cities)
	}
}

func TestCityGivesItsCountryTheLandAround(t *testing.T) {
	l := flatLand()
	g := l.g
	caps := []capital{{cellAt(g, 1, 0, 0), 1}, {cellAt(g, -1, 0, 0), 1}}
	// A city just on the far capital's side of the midline: that capital
	// reaches it first.
	city := cellAt(g, -0.1, 0.995, 0)
	beyond := func(p geo.Vec3) bool {
		return p.X > 0.01 && p.X < 0.06 && geo.Dist(p, g.Pos[city])*geo.EarthRadiusKm < 1200
	}
	if n := share(g, beyond, func(int) bool { return true }); n != 1 {
		t.Fatal("the test picks out no cells past the midline")
	}
	s := defaults()
	s.heartland = 0

	s.cityPullKm = 0
	owner := growCities(l, s, caps, []int32{city}, 5000)
	if got := share(g, beyond, func(i int) bool { return owner[i] == 0 }); !(got >= 0.9) {
		t.Fatalf("with no city pull the land past the midline stays with the near capital, but it holds only %.0f%%", 100*got)
	}
	s.cityPullKm = 1500
	owner = growCities(l, s, caps, []int32{city}, 5000)
	if owner[city] != 1 {
		t.Fatalf("the city belongs to the capital that reached it first, got owner %d", owner[city])
	}
	if got := share(g, beyond, func(i int) bool { return owner[i] == 1 }); !(got >= 0.9) {
		t.Fatalf("the country that took the city should hold the land around it, but holds %.0f%% of the land just past the midline", 100*got)
	}
}

func named(t *testing.T, seed uint64) *world.Countries {
	t.Helper()
	l := seaBelt()
	s := defaults()
	s.count, s.cities = 20, 60
	return buildWith(l, s, 5, testRand(seed))
}

func allNames(out *world.Countries) []string {
	var names []string
	for _, c := range out.Table {
		names = append(names, c.Name, c.CapitalName)
	}
	for _, c := range out.Cities {
		names = append(names, c.Name)
	}
	return names
}

func TestNamesFollowTheSeed(t *testing.T) {
	a, b, other := named(t, 1), named(t, 1), named(t, 2)
	if !reflect.DeepEqual(allNames(a), allNames(b)) {
		t.Fatal("the same seed gave different names")
	}
	if reflect.DeepEqual(allNames(a), allNames(other)) {
		t.Fatal("another seed gave the same names")
	}
	// The seed names the map; it does not move it.
	if !bytes.Equal(a.Country, other.Country) {
		t.Fatal("another seed changed the borders")
	}
}

func TestNamesAreWellFormed(t *testing.T) {
	out := named(t, 3)
	if len(out.Table) < 10 || len(out.Cities) < 30 {
		t.Fatalf("only %d countries and %d cities to name", len(out.Table), len(out.Cities))
	}
	seen := map[string]bool{}
	for _, name := range allNames(out) {
		runes := []rune(name)
		if len(runes) < 3 || len(runes) > 16 || !unicode.IsUpper(runes[0]) {
			t.Fatalf("name %q: want 3 to 16 letters, starting with a capital", name)
		}
		for _, r := range runes {
			if !unicode.IsLetter(r) && r != ' ' {
				t.Fatalf("name %q holds %q", name, r)
			}
		}
		if seen[name] {
			t.Fatalf("name %q is used twice", name)
		}
		seen[name] = true
	}
}

func TestNeighbouringCountriesShareALanguage(t *testing.T) {
	// Two tight clusters of capitals on opposite sides of the planet.
	var pos []geo.Vec3
	for _, x := range []float64{1, -1} {
		for _, d := range [][2]float64{{0, 0}, {0.1, 0}, {0, 0.1}, {-0.1, 0.05}} {
			pos = append(pos, geo.Vec3{X: x, Y: d[0], Z: d[1]}.Norm())
		}
	}
	fam := families(pos, 2)
	for i := range pos {
		if same := fam[i] == fam[0]; same != (i < 4) {
			t.Fatalf("capital %d is in family %d; the first cluster is family %d", i, fam[i], fam[0])
		}
	}
	if got := families(pos, 1); got[0] != 0 || got[7] != 0 {
		t.Fatalf("one family holds everyone, got %v", got)
	}
}

func TestCitiesAreListedWithTheirCountry(t *testing.T) {
	out := named(t, 4)
	l := seaBelt()
	for i, c := range out.Cities {
		id := out.Country[c.Cell]
		want := int(id)
		if id == world.CountryUnclaimed {
			want = 0
		}
		if l.water[c.Cell] || c.Country != want {
			t.Fatalf("city %d %q: country %d, but its cell holds id %d", i, c.Name, c.Country, id)
		}
		if !(math.Abs(c.Lat) <= 90 && math.Abs(c.Lon) <= 180) {
			t.Fatalf("city %d at %v, %v", i, c.Lon, c.Lat)
		}
	}
	if out.Stats.Cities != len(out.Cities) {
		t.Fatalf("stats count %d cities, the list has %d", out.Stats.Cities, len(out.Cities))
	}
	for _, c := range out.Table {
		if !(math.Abs(c.LabelLat) <= 90 && math.Abs(c.LabelLon) <= 180) {
			t.Fatalf("country %d: label at %v, %v", c.ID, c.LabelLon, c.LabelLat)
		}
		// The label sits on the country's own land.
		cell := l.g.Nearest(geo.FromLonLat(c.LabelLon*math.Pi/180, c.LabelLat*math.Pi/180))
		if int(out.Country[cell]) != c.ID {
			t.Fatalf("country %d: its label sits on a cell with id %d", c.ID, out.Country[cell])
		}
	}
}

// Taking one city must not carry a country on to the next: the discount is
// paid back on the way out. With a chain of cities and a strong pull, two
// equal capitals still share plain land about evenly.
func TestCityPullDoesNotSnowball(t *testing.T) {
	l := flatLand()
	g := l.g
	caps := []capital{{cellAt(g, 1, 0, 0), 1}, {cellAt(g, -1, 0, 0), 1}}
	var cities []int32
	for i := 0; i < g.N; i += 40 { // about 250 cities, spread all over
		if int32(i) != caps[0].cell && int32(i) != caps[1].cell {
			cities = append(cities, int32(i))
		}
	}
	s := defaults()
	s.heartland = 0
	s.cityPullKm = 1000
	n := [2]int{}
	for _, o := range growCities(l, s, caps, cities, 5000) {
		if o >= 0 {
			n[o]++
		}
	}
	if n[0]+n[1] != g.N || float64(min(n[0], n[1])) < 0.35*float64(g.N) {
		t.Fatalf("two equal capitals among many cities should share the land, got %d and %d cells", n[0], n[1])
	}
}
