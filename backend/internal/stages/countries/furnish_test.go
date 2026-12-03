package countries

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

// ---- people -------------------------------------------------------------------

func peopleOn(l *land, out *world.Countries, in func(i int) bool) float64 {
	sum := 0.0
	for i := 0; i < l.g.N; i++ {
		if in(i) {
			sum += float64(out.Density[i]) * km2(l.g, i)
		}
	}
	return sum
}

func TestPeopleAddUpToTheSetting(t *testing.T) {
	l := flatLand()
	s := defaults()
	s.count, s.cities, s.people = 12, 30, 1e9
	out := build(l, s, 5)
	if got := peopleOn(l, out, func(int) bool { return true }); math.Abs(got-1e9) > 1e6 {
		t.Fatalf("the land holds %.0f people, want 1e9", got)
	}
	if out.Stats.Population != 1e9 {
		t.Fatalf("stats say %.0f people, want 1e9", out.Stats.Population)
	}
	// All of flatLand is claimed, so the countries hold everyone, to within rounding.
	sum := 0.0
	for _, c := range out.Table {
		if !(c.Population > 0) || !(c.CapitalPopulation > 0) || c.CapitalPopulation >= c.Population {
			t.Fatalf("country %d: %.0f people, %.0f in the capital", c.ID, c.Population, c.CapitalPopulation)
		}
		sum += c.Population
	}
	if math.Abs(sum-1e9) > 0.01e9 {
		t.Fatalf("the countries hold %.0f people, want about 1e9", sum)
	}
	for _, c := range out.Cities {
		if !(c.Population > 0) || c.Country == 0 || c.Population >= out.Table[c.Country-1].Population {
			t.Fatalf("city %+v in a country of %.0f people", c, out.Table[c.Country-1].Population)
		}
	}
}

func TestGoodLandIsSettledMoreThickly(t *testing.T) {
	l := flatLand()
	for i := 0; i < l.g.N; i++ {
		l.score[i] = 0.4
		if l.g.Pos[i].X > 0 {
			l.score[i] = 0.8
		}
	}
	out := build(l, defaults(), 5)
	good, poor := cellAt(l.g, 1, 0, 0), cellAt(l.g, -1, 0, 0)
	// Twice the score, to the third power.
	if ratio := float64(out.Density[good] / out.Density[poor]); math.Abs(ratio-8) > 0.01 {
		t.Fatalf("land scoring 0.8 is %.2f times as dense as land scoring 0.4, want 8", ratio)
	}
}

func TestACapitalOutgrowsACityOfTheSameLand(t *testing.T) {
	l := flatLand()
	s := defaults()
	s.count, s.cities = 6, 40
	out := build(l, s, 5)
	for _, c := range out.Cities {
		if c.Population >= out.Table[c.Country-1].CapitalPopulation {
			t.Fatalf("city %s (%.0f) is larger than its capital (%.0f) on even land", c.Name, c.Population, out.Table[c.Country-1].CapitalPopulation)
		}
	}
}

func TestNoHabitableLandHoldsNoPeople(t *testing.T) {
	l := flatLand()
	for i := range l.score {
		l.score[i], l.scored[i] = 0, false
	}
	out := build(l, defaults(), 5)
	if out.Stats.Population != 0 || len(out.Density) != l.g.N {
		t.Fatalf("population %.0f with %d density cells", out.Stats.Population, len(out.Density))
	}
	for i, d := range out.Density {
		if d != 0 {
			t.Fatalf("cell %d holds %v people per km² on land nobody can live on", i, d)
		}
	}
	if len(out.Roads) != 0 || out.Stats.RoadKm != 0 {
		t.Fatalf("%d roads without a single town", len(out.Roads))
	}
}

func TestRound3(t *testing.T) {
	for in, want := range map[float64]float64{0: 0, -5: 0, 7: 7, 1234: 1230, 98765: 98800, 4.5678e8: 4.57e8} {
		if got := round3(in); math.Abs(got-want) > 1e-6*math.Max(1, want) {
			t.Fatalf("round3(%v) = %v, want %v", in, got, want)
		}
	}
}

// ---- roads --------------------------------------------------------------------

// connected reports which sites can be reached from the first one over the
// given steps.
func connected(steps [][2]int32, sites []int32) []bool {
	next := map[int32][]int32{}
	for _, s := range steps {
		next[s[0]] = append(next[s[0]], s[1])
		next[s[1]] = append(next[s[1]], s[0])
	}
	seen := map[int32]bool{sites[0]: true}
	stack := []int32{sites[0]}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, j := range next[i] {
			if !seen[j] {
				seen[j] = true
				stack = append(stack, j)
			}
		}
	}
	out := make([]bool, len(sites))
	for k, c := range sites {
		out[k] = seen[c]
	}
	return out
}

func someSites(l *land, n int) []int32 {
	s := defaults()
	s.count = n
	caps, _ := pickCapitals(l, s)
	sites := make([]int32, len(caps))
	for k, c := range caps {
		sites[k] = c.cell
	}
	return sites
}

func stepsKm(g *grid.Grid, steps [][2]int32) float64 {
	sum := 0.0
	for _, s := range steps {
		sum += kmBetween(g, s[0], s[1])
	}
	return sum
}

func TestRoadsReachEveryTown(t *testing.T) {
	l := flatLand()
	sites := someSites(l, 40)
	s := defaults()
	for _, density := range []float64{0.05, 0.5, 1} {
		s.roads = density
		steps := roadSteps(l, s, sites)
		for k, ok := range connected(steps, sites) {
			if !ok {
				t.Fatalf("road setting %v: town %d is not on the network", density, k)
			}
		}
		for _, st := range steps {
			if st[0] >= st[1] {
				t.Fatalf("step %v is not listed low cell first", st)
			}
		}
	}
}

func TestRoadSettingBuildsMoreOrNone(t *testing.T) {
	l := flatLand()
	sites := someSites(l, 40)
	s := defaults()
	s.roads = 0
	if steps := roadSteps(l, s, sites); steps != nil {
		t.Fatalf("setting 0 built %d steps of road", len(steps))
	}
	s.roads = 0.05
	few := stepsKm(l.g, roadSteps(l, s, sites))
	s.roads = 1
	many := stepsKm(l.g, roadSteps(l, s, sites))
	if !(few > 0) || many < 1.3*few {
		t.Fatalf("%.0f km of road at 0.05 and %.0f km at 1: the setting should add roads", few, many)
	}
	if got := roadSteps(l, s, sites[:1]); got != nil {
		t.Fatal("one town alone needs no road")
	}
}

func TestRoadsDoNotCrossWater(t *testing.T) {
	l := seaBelt()
	sites := someSites(l, 30)
	s := defaults()
	s.roads = 1
	steps := roadSteps(l, s, sites)
	for _, st := range steps {
		if l.water[st[0]] || l.water[st[1]] {
			t.Fatalf("step %v runs over water", st)
		}
	}
	// Each side of the strait has its own network.
	reach := connected(steps, sites)
	for k, c := range sites {
		if same := l.g.Pos[c].X > 0 == (l.g.Pos[sites[0]].X > 0); reach[k] != same {
			t.Fatalf("town %d: on the first town's side = %v, reached by road = %v", k, same, reach[k])
		}
	}
}

func TestRoadTakesThePass(t *testing.T) {
	l := flatLand()
	g := l.g
	// A ring of high mountains around the +X pole with one gap in it.
	wall := func(i int) bool {
		p := g.Pos[i]
		return p.X > 0.25 && p.X < 0.4 && !(p.Z > 0 && math.Abs(p.Y) < 0.12)
	}
	for i := 0; i < g.N; i++ {
		if wall(i) {
			l.height[i] = 6000
		}
	}
	// One town inside the ring, one outside it. The straight way between them
	// crosses the wall; the way through the gap is a fifth longer.
	sites := []int32{cellAt(g, 1, 0, 0), cellAt(g, 0, 0.6, 0.8)}
	s := defaults()
	steps := roadSteps(l, s, sites)
	if ok := connected(steps, sites); !ok[1] {
		t.Fatal("the two towns are not linked")
	}
	for _, st := range steps {
		if wall(int(st[0])) || wall(int(st[1])) {
			t.Fatalf("the road climbs the wall at step %v instead of taking the pass", st)
		}
	}
}

func TestBuildLaysRoadsAsLines(t *testing.T) {
	l := flatLand()
	s := defaults()
	s.count, s.cities = 10, 30
	out := build(l, s, 5)
	if len(out.Roads) == 0 || !(out.Stats.RoadKm > 0) {
		t.Fatalf("%d roads, %.0f km", len(out.Roads), out.Stats.RoadKm)
	}
	for _, r := range out.Roads {
		if len(r.Points) < 2 {
			t.Fatalf("a road of %d points", len(r.Points))
		}
		for _, p := range r.Points {
			if p[0] < -180 || p[0] > 180 || p[1] < -90 || p[1] > 90 {
				t.Fatalf("road point %v is off the planet", p)
			}
		}
	}
}

// ---- places -------------------------------------------------------------------

// waterWorld is flatLand turned to sea, with lake and desert masks to fill in.
func waterWorld() *land {
	l := flatLand()
	l.lake, l.desert = make([]bool, l.g.N), make([]bool, l.g.N)
	for i := 0; i < l.g.N; i++ {
		l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
	}
	return l
}

func raise(l *land, i int, height float32) {
	l.water[i], l.scored[i], l.score[i], l.height[i] = false, true, 0.5, height
}

func ofKind(feats []world.Feature, kinds ...string) []world.Feature {
	var out []world.Feature
	for _, f := range feats {
		for _, k := range kinds {
			if f.Kind == k {
				out = append(out, f)
			}
		}
	}
	return out
}

// plain drops the cells of each spot.
func plain(spots []spot) []world.Feature {
	out := make([]world.Feature, len(spots))
	for i, s := range spots {
		out[i] = s.Feature
	}
	return out
}

// seas is seaFeatures without the cells and the straits.
func seas(l *land) []world.Feature {
	spots, _ := seaFeatures(l)
	return plain(spots)
}

func near(g *grid.Grid, cell int32, p geo.Vec3, within float64) bool {
	return geo.Dist(g.Pos[cell], p) < within
}

func TestAStraitPartsTwoOceans(t *testing.T) {
	l := flatLand()
	g := l.g
	a, b := geo.FromLonLat(0, 0), geo.FromLonLat(1.5, 0)
	for i := 0; i < g.N; i++ {
		lon, lat := geo.LonLat(g.Pos[i])
		strait := lon > 0 && lon < 1.5 && math.Abs(lat) < 0.06
		if geo.Dist(g.Pos[i], a) < 0.5 || geo.Dist(g.Pos[i], b) < 0.5 || strait {
			l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
		}
	}
	oceans := ofKind(seas(l), world.PlaceOcean)
	if len(oceans) != 2 {
		t.Fatalf("two round oceans joined by a narrow strait: want 2 oceans, got %d", len(oceans))
	}
	atA, atB := 0, 0
	for _, f := range oceans {
		if near(g, f.Cell, a, 0.15) {
			atA++
		}
		if near(g, f.Cell, b, 0.15) {
			atB++
		}
		// A cap of 0.5 rad is about 31 million km².
		if f.Size < 28e6 || f.Size > 40e6 {
			t.Fatalf("ocean of %.0f km², want about 31 million", f.Size)
		}
	}
	if atA != 1 || atB != 1 {
		t.Fatalf("the names should stand in the middle of each ocean: %d at the first, %d at the second", atA, atB)
	}
}

func TestOneRoundSeaIsOneOcean(t *testing.T) {
	l := flatLand()
	centre := geo.FromLonLat(0.3, 0.2)
	for i := 0; i < l.g.N; i++ {
		if geo.Dist(l.g.Pos[i], centre) < 0.9 {
			l.water[i], l.scored[i], l.score[i], l.height[i] = true, false, 0, 0
		}
	}
	seas := seas(l)
	if len(seas) != 1 || seas[0].Kind != world.PlaceOcean || !near(l.g, seas[0].Cell, centre, 0.1) {
		t.Fatalf("one round sea: want one ocean named at its middle, got %+v", seas)
	}
}

func TestAWorldWithoutLandIsOneOcean(t *testing.T) {
	l := waterWorld()
	feats := findFeatures(l).features()
	if len(feats) != 1 || feats[0].Kind != world.PlaceOcean {
		t.Fatalf("want one ocean and nothing else, got %+v", feats)
	}
	if want := 4 * math.Pi * geo.EarthRadiusKm * geo.EarthRadiusKm; math.Abs(feats[0].Size-want) > 0.01*want {
		t.Fatalf("the ocean is %.0f km², want the whole planet, %.0f", feats[0].Size, want)
	}
}

func TestContinentsAndIslandsAreToldApartBySize(t *testing.T) {
	l := waterWorld()
	g := l.g
	big, small := geo.Vec3{X: 1}, geo.Vec3{X: -1}
	for i := 0; i < g.N; i++ {
		if geo.Dist(g.Pos[i], big) < 0.5 || geo.Dist(g.Pos[i], small) < 0.08 {
			raise(l, i, 100)
		}
	}
	feats := findFeatures(l).features()
	continents, islands := ofKind(feats, world.PlaceContinent), ofKind(feats, world.PlaceIsland)
	if len(continents) != 1 || len(islands) != 1 {
		t.Fatalf("want 1 continent and 1 island, got %d and %d", len(continents), len(islands))
	}
	if !near(g, continents[0].Cell, big, 0.1) || !near(g, islands[0].Cell, small, 0.08) {
		t.Fatalf("names stand at %+v and %+v, not in the middle of their land", continents[0], islands[0])
	}
	if l.water[continents[0].Cell] || l.water[islands[0].Cell] {
		t.Fatal("a land name stands on water")
	}
	if n := len(ofKind(feats, world.PlaceOcean)); n != 1 {
		t.Fatalf("the sea around them is one ocean, got %d", n)
	}
}

func TestHighGroundIsARange(t *testing.T) {
	l := flatLand()
	g := l.g
	ridge := func(p geo.Vec3) bool { return p.X > 0.5 && math.Abs(p.Z) < 0.06 }
	for i := 0; i < g.N; i++ {
		if ridge(g.Pos[i]) {
			l.height[i] = 3000
		}
	}
	// One lone peak is not a range.
	l.height[cellAt(g, -1, 0, 0)] = 5000
	ranges := ofKind(findFeatures(l).features(), world.PlaceRange)
	if len(ranges) != 1 || !ridge(g.Pos[ranges[0].Cell]) {
		t.Fatalf("want one range, named on the ridge, got %+v", ranges)
	}
}

func TestDesertsAndLakesAreNamedWhereTheyLie(t *testing.T) {
	l := flatLand()
	g := l.g
	l.lake, l.desert = make([]bool, g.N), make([]bool, g.N)
	sand, pool := geo.Vec3{Y: 1}, geo.Vec3{Z: 1}
	for i := 0; i < g.N; i++ {
		l.desert[i] = geo.Dist(g.Pos[i], sand) < 0.3
		if geo.Dist(g.Pos[i], pool) < 0.1 {
			l.lake[i], l.water[i], l.scored[i], l.score[i], l.height[i] = true, true, false, 0, 0
		}
	}
	feats := findFeatures(l).features()
	deserts, lakes := ofKind(feats, world.PlaceDesert), ofKind(feats, world.PlaceLake)
	if len(deserts) != 1 || !near(g, deserts[0].Cell, sand, 0.1) {
		t.Fatalf("want one desert named at its middle, got %+v", deserts)
	}
	if len(lakes) != 1 || !l.lake[lakes[0].Cell] {
		t.Fatalf("want one lake named on its water, got %+v", lakes)
	}
	// A lake is not a sea, and the land around it is one continent.
	if n := len(ofKind(feats, world.PlaceOcean, world.PlaceSea)); n != 0 {
		t.Fatalf("a lake was named as %d seas", n)
	}
	if n := len(ofKind(feats, world.PlaceContinent)); n != 1 {
		t.Fatalf("want one continent, got %d", n)
	}
	// Without a desert biome there are no deserts to name.
	l.desert = nil
	if n := len(ofKind(findFeatures(l).features(), world.PlaceDesert)); n != 0 {
		t.Fatalf("%d deserts without a desert biome", n)
	}
}

// walk steps from a cell to the cell nearest the target, always to the
// neighbour closest to it.
func walk(g *grid.Grid, from int32, target geo.Vec3) []int32 {
	goal := g.Nearest(target)
	path := []int32{from}
	for cur := from; cur != goal; {
		next := cur
		for _, j := range g.Neighbors(int(cur)) {
			if geo.Dist(g.Pos[j], target) < geo.Dist(g.Pos[next], target) {
				next = j
			}
		}
		if next == cur {
			break
		}
		path = append(path, next)
		cur = next
	}
	return path
}

func TestARiverKeepsItsNameUpTheLargerBranch(t *testing.T) {
	l := flatLand()
	g := l.g
	main := walk(g, g.Nearest(geo.FromLonLat(0, 0)), geo.FromLonLat(1.2, 0))
	for k, c := range main[:len(main)-1] {
		l.receiver[c], l.discharge[c] = main[k+1], float32(2000+50*k)
	}
	// The river ends in a sea cell.
	mouth := main[len(main)-1]
	l.water[mouth], l.scored[mouth], l.score[mouth], l.height[mouth] = true, false, 0, 0
	onMain := map[int32]bool{}
	for _, c := range main {
		onMain[c] = true
	}
	// The tributary comes down from the north and ends at the first cell of
	// the main river it meets.
	side := walk(g, g.Nearest(geo.FromLonLat(0.6, 0.5)), g.Pos[main[len(main)/2]])
	for k, c := range side {
		if onMain[c] {
			side = side[:k+1]
			break
		}
	}
	join := side[len(side)-1]
	if !onMain[join] || len(side) < 6 {
		t.Fatalf("the tributary of %d cells does not reach the river", len(side))
	}
	for k, c := range side[:len(side)-1] {
		l.receiver[c], l.discharge[c] = side[k+1], float32(600+10*k)
	}
	// A short stream, however full, is not worth a name.
	brook := walk(g, g.Nearest(geo.FromLonLat(-2, 0.5)), geo.FromLonLat(-2, 0.56))
	for k, c := range brook[:len(brook)-1] {
		l.receiver[c], l.discharge[c] = brook[k+1], 9000
	}

	rivers := plain(riverFeatures(l))
	if len(rivers) != 2 {
		t.Fatalf("want the river and its tributary, got %d rivers", len(rivers))
	}
	on := func(path []int32, cell int32) bool {
		for _, c := range path {
			if c == cell {
				return true
			}
		}
		return false
	}
	if !on(main, rivers[0].Cell) {
		t.Fatalf("the first name should stand on the main river: %+v", rivers[0])
	}
	if !on(side, rivers[1].Cell) || rivers[1].Cell == join {
		t.Fatalf("the second name should stand on the tributary: %+v", rivers[1])
	}
	// The main river runs 1.2 rad; the grid's zigzag adds a little.
	if want := 1.2 * geo.EarthRadiusKm; rivers[0].Size < want || rivers[0].Size > 1.25*want {
		t.Fatalf("main river of %.0f km, want a little over %.0f", rivers[0].Size, want)
	}
	if rivers[1].Size >= rivers[0].Size {
		t.Fatalf("the tributary (%.0f km) is longer than the river (%.0f km)", rivers[1].Size, rivers[0].Size)
	}
}

func TestPlacesGetNamesOfTheirOwn(t *testing.T) {
	out := named(t, 5)
	if len(out.Features) < 3 || out.Stats.Places != len(out.Features) {
		t.Fatalf("%d places named, stats say %d", len(out.Features), out.Stats.Places)
	}
	if len(ofKind(out.Features, world.PlaceContinent)) != 2 {
		t.Fatalf("two lands either side of a strait: want 2 continents, got %+v", out.Features)
	}
	seen := map[string]bool{}
	for _, name := range allNames(out) {
		seen[name] = true
	}
	for _, f := range out.Features {
		runes := []rune(f.Name)
		if len(runes) < 3 || !unicode.IsUpper(runes[0]) {
			t.Fatalf("%s name %q: want at least 3 letters, starting with a capital", f.Kind, f.Name)
		}
		for _, r := range runes {
			if !unicode.IsLetter(r) && r != ' ' {
				t.Fatalf("name %q holds %q", f.Name, r)
			}
		}
		if seen[f.Name] {
			t.Fatalf("name %q is used twice", f.Name)
		}
		seen[f.Name] = true
		if f.Lon < -180 || f.Lon > 180 || f.Lat < -90 || f.Lat > 90 || !(f.Size > 0) {
			t.Fatalf("place %+v", f)
		}
		if f.Kind == world.PlaceOcean && !strings.HasSuffix(f.Name, " Ocean") {
			t.Fatalf("ocean named %q", f.Name)
		}
	}
	if again := named(t, 5); !reflect.DeepEqual(out.Features, again.Features) {
		t.Fatal("the same seed named the places differently")
	}
	if other := named(t, 6); reflect.DeepEqual(out.Features, other.Features) {
		t.Fatal("another seed gave the same place names")
	}
}

func TestPlaceNamesLeaveCountryNamesAlone(t *testing.T) {
	// What the stage draws for countries and cities must not depend on what
	// is named after them.
	l := seaBelt()
	s := defaults()
	s.count, s.cities = 20, 60
	caps, spacing := pickCapitals(l, s)
	cities := pickCities(l, s, caps)
	bare, _ := assemble(l, s, caps, nil, cities, growCultures(l, s), spacing, 5, testRand(1))
	if full := named(t, 1); !reflect.DeepEqual(allNames(bare), allNames(full)) {
		t.Fatal("naming the geography changed the names of countries or cities")
	}
}

func TestGeographyIsNamedWithoutCountries(t *testing.T) {
	l := seaBelt()
	for i := range l.score {
		l.score[i], l.scored[i] = 0, false
	}
	out := build(l, defaults(), 5)
	if len(out.Table) != 0 || len(out.Features) == 0 {
		t.Fatalf("%d countries, %d places", len(out.Table), len(out.Features))
	}
	for _, f := range out.Features {
		if f.Name == "" {
			t.Fatalf("a %s without a name", f.Kind)
		}
	}
}
