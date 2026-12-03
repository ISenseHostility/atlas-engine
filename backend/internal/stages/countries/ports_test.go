package countries

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// ---- resources feed towns -----------------------------------------------------

// withResources gives l empty resource fields to fill in.
func withResources(l *land) {
	n := l.g.N
	l.ore, l.coal, l.salt, l.soil = make([]float32, n), make([]float32, n), make([]float32, n), make([]float32, n)
}

func TestAWealthyCellDrawsACity(t *testing.T) {
	l := flatLand()
	withResources(l)
	g := l.g
	mine := cellAt(g, 0, 0.3, 1)
	l.score[mine], l.ore[mine] = 0.3, 1
	s := defaults()
	s.count, s.cities = 4, 10
	caps, _ := pickCapitals(l, s)
	has := func(cities []int32) bool {
		for _, c := range cities {
			if c == mine {
				return true
			}
		}
		return false
	}
	s.pull = 0
	if has(pickCities(l, s, caps)) {
		t.Fatal("plain scoring placed a city on the poor cell; the test needs it not to")
	}
	s.pull = 2
	if !has(pickCities(l, s, caps)) {
		t.Fatal("the rich ore draws no city")
	}
}

func TestNoPullIsNoResources(t *testing.T) {
	plainLand := func() *land {
		l := seaBelt()
		for i := 0; i < l.g.N; i++ {
			if !l.water[i] {
				l.score[i] = 0.2 + 0.6*float32(i%17)/17
			}
		}
		return l
	}
	rich := plainLand()
	withResources(rich)
	for i := 0; i < rich.g.N; i++ {
		rich.ore[i], rich.coal[i], rich.salt[i], rich.soil[i] = float32(i%7)/7, float32(i%5)/5, float32(i%3)/3, float32(i%11)/11
	}
	s := defaults()
	s.count, s.cities, s.pull = 12, 40, 0
	capsA, _, citiesA, _ := towns(plainLand(), s)
	capsB, _, citiesB, _ := towns(rich, s)
	if !reflect.DeepEqual(capsA, capsB) || !reflect.DeepEqual(citiesA, citiesB) {
		t.Fatal("with no pull, resources still moved a town or a capital's strength")
	}
	if a, b := build(plainLand(), s, 5), build(rich, s, 5); !bytes.Equal(a.Country, b.Country) {
		t.Fatal("with no pull, resources still moved a border")
	}
	s.pull = 1
	capsC, _, citiesC, _ := towns(rich, s)
	if reflect.DeepEqual(capsA, capsC) && reflect.DeepEqual(citiesA, citiesC) {
		t.Fatal("a pull of 1 changed nothing")
	}
}

// ---- ports, lanes and routes --------------------------------------------------

// islandWorld is a continent around +X and an island well off its coast, as
// sea everywhere else. The island's middle cell is poor land, and the rest
// of it too poor to claim; a capital is pinned on the middle by hand.
func islandWorld(sea float64) (l *land, s settings, middle int32) {
	l = waterWorld()
	g := l.g
	mainland := geo.Vec3{X: 1}
	island := geo.FromLonLat(1.3, 0)
	for i := 0; i < g.N; i++ {
		switch p := g.Pos[i]; {
		case geo.Dist(p, mainland) < 0.8:
			raise(l, i, 200)
		case geo.Dist(p, island) < 0.12:
			raise(l, i, 200)
			l.score[i] = 0.05
		}
	}
	middle = g.Nearest(island)
	l.score[middle] = 0.12
	s = defaults()
	s.count, s.cities, s.sea = 4, 12, sea
	s.edits = pipeline.ParseEdits(fmt.Sprintf(`{"capitals":[{"lon":%.3f,"lat":0}]}`, 1.3*180/math.Pi))
	return l, s, middle
}

// siteOf is the site of the town on cell c, or -1.
func siteOf(out *world.Countries, c int32) int {
	for site := 0; site < Sites(out); site++ {
		if siteCell(out, site) == c {
			return site
		}
	}
	return -1
}

func TestAnIslandTownGetsAPortAndALane(t *testing.T) {
	l, s, middle := islandWorld(0.5)
	out := buildWith(l, s, 5, testRand(3))
	site := siteOf(out, middle)
	if site < 0 {
		t.Fatal("the island has no town")
	}
	var port *world.Port
	for k := range out.Ports {
		if out.Ports[k].Site == site {
			port = &out.Ports[k]
		}
	}
	if port == nil || port.Cell == middle || !l.onSea(port.Cell) || port.Harbour < 0 || port.Harbour > 1 {
		t.Fatalf("the island town, a few cells inland, has no proper port: %+v", port)
	}
	if out.Stats.Ports != len(out.Ports) || len(out.Ports) < 2 {
		t.Fatalf("%d ports, stats %d", len(out.Ports), out.Stats.Ports)
	}
	// Marked in the table, and linked to the harbour by a spur of road.
	if site >= len(out.Table) || !out.Table[site].CapitalPort {
		t.Fatal("the island capital is not marked as a port")
	}
	spur := false
	for _, path := range out.RoadPaths {
		in := map[int32]bool{}
		for _, c := range path {
			in[c] = true
		}
		spur = spur || in[middle] && in[port.Cell]
	}
	if !spur {
		t.Fatal("no road runs from the island town to its harbour")
	}
	// A lane from its harbour to the mainland, over the sea.
	mainland := false
	for _, path := range out.LanePaths {
		ends := [2]int32{path[0], path[len(path)-1]}
		for _, c := range path[1 : len(path)-1] {
			if !l.isSea(c) {
				t.Fatalf("a lane crosses land at cell %d", c)
			}
		}
		if ends[0] == port.Cell || ends[1] == port.Cell {
			other := ends[0] + ends[1] - port.Cell
			mainland = mainland || geo.Dist(l.g.Pos[other], geo.Vec3{X: 1}) < 0.85
		}
	}
	if !mainland || len(out.Lanes) != len(out.LanePaths) || out.Stats.LaneKm <= 0 {
		t.Fatalf("no lane to the mainland: %d lanes, %.0f km", len(out.Lanes), out.Stats.LaneKm)
	}

	// The way to a mainland town goes by road to the harbour, then by sea.
	to := -1
	for k := range Sites(out) {
		if c := siteCell(out, k); geo.Dist(l.g.Pos[c], geo.Vec3{X: 1}) < 0.5 {
			to = k
			break
		}
	}
	r, err := FindRoute(out, site, to)
	if err != nil || !r.Found {
		t.Fatalf("no way from the island to town %d: %+v, %v", to, r, err)
	}
	if r.Km != r.RoadKm+r.SeaKm || r.SeaKm <= 0 || r.RoadKm <= 0 {
		t.Fatalf("%.0f km = %.0f by road + %.0f by sea?", r.Km, r.RoadKm, r.SeaKm)
	}
	if len(r.Legs) < 2 || r.Legs[0].Mode != ModeRoad {
		t.Fatalf("legs %+v", r.Legs)
	}
	seaKm := 0.0
	for k, leg := range r.Legs {
		if k > 0 && leg.Mode == r.Legs[k-1].Mode {
			t.Fatalf("two %s legs in a row", leg.Mode)
		}
		if len(leg.Points) < 2 || leg.Km <= 0 {
			t.Fatalf("leg %d: %+v", k, leg)
		}
		if leg.Mode == ModeSea {
			seaKm += leg.Km
		}
	}
	if math.Abs(seaKm-r.SeaKm) > float64(len(r.Legs)) {
		t.Fatalf("the sea legs add up to %.0f km, the route says %.0f", seaKm, r.SeaKm)
	}
	back, _ := FindRoute(out, to, site)
	if back.Km != r.Km {
		t.Fatalf("%.0f km there, %.0f km back", r.Km, back.Km)
	}
}

func TestNoSeaRoutesBuildsNoLanes(t *testing.T) {
	l, s, middle := islandWorld(0)
	out := buildWith(l, s, 5, testRand(3))
	if len(out.Ports) < 2 || len(out.Lanes) != 0 || len(out.LanePaths) != 0 || out.Stats.LaneKm != 0 {
		t.Fatalf("sea routes 0: %d ports, %d lanes, %.0f km", len(out.Ports), len(out.Lanes), out.Stats.LaneKm)
	}
	if r, err := FindRoute(out, siteOf(out, middle), 0); err != nil || r.Found {
		t.Fatalf("a way off the island with no lanes: %+v, %v", r, err)
	}
}

func TestMoreSeaRoutesBuildMoreLanes(t *testing.T) {
	l := seaBelt()
	s := defaults()
	s.count, s.cities = 10, 40
	count := func(sea float64) int {
		s.sea = sea
		return len(build(l, s, 5).Lanes)
	}
	low, high := count(0.05), count(1)
	if low == 0 || high < low {
		t.Fatalf("%d lanes at 0.05, %d at 1", low, high)
	}
}

func TestNoSeaNoPortsAndNoLandNothing(t *testing.T) {
	s := defaults()
	s.count, s.cities = 6, 20
	dry := build(flatLand(), s, 5)
	if len(dry.Ports) != 0 || len(dry.Lanes) != 0 || dry.Stats.Ports != 0 {
		t.Fatalf("a world without sea has %d ports and %d lanes", len(dry.Ports), len(dry.Lanes))
	}
	l := waterWorld()
	withResources(l)
	l.sites = []world.ResourceSite{{Kind: "ore", What: "iron", Cell: 5, Richness: 0.9}}
	wet := build(l, s, 5)
	if len(wet.Ports) != 0 || len(wet.Lanes) != 0 || len(wet.Deposits) != 0 {
		t.Fatalf("a world without land has %d ports, %d lanes and %d deposits", len(wet.Ports), len(wet.Lanes), len(wet.Deposits))
	}
}

// ---- deposits -----------------------------------------------------------------

func TestADepositBesideABorderIsContested(t *testing.T) {
	l, s := seaBelt(), defaults()
	// Cells are some 220 km apart here: a neighbour must count as close.
	s.count, s.cities, s.settleKm = 8, 20, 300
	base := build(l, s, 5)
	g := l.g
	// A cell on a border, and the cell deepest inside any country.
	border, inner := int32(-1), int32(-1)
	depth := func(i int32) float64 {
		d := math.Inf(1)
		for j := 0; j < g.N; j++ {
			if base.Country[j] != base.Country[i] {
				d = math.Min(d, geo.Dist(g.Pos[i], g.Pos[j])*l.km)
			}
		}
		return d
	}
	for i := int32(0); i < int32(g.N) && border < 0; i++ {
		if !isCountry(base.Country[i]) {
			continue
		}
		for _, j := range g.Neighbors(int(i)) {
			if isCountry(base.Country[j]) && base.Country[j] != base.Country[i] {
				border = i
			}
		}
	}
	for _, c := range base.Table {
		if inner < 0 || depth(c.Capital) > depth(inner) {
			inner = c.Capital
		}
	}
	if border < 0 || depth(inner) < 400 {
		t.Fatal("the test needs a border and a capital far from any")
	}
	withResources(l)
	l.sites = []world.ResourceSite{{Kind: "coal", What: "coal", Cell: border, Richness: 0.9},
		{Kind: "ore", What: "copper", Cell: inner, Richness: 0.5},
		{Kind: "salt", What: "salt", Cell: inner, Richness: 0.4}} // a second site on a cell is left out
	out := buildWith(l, s, 5, testRand(4))
	if !bytes.Equal(out.Country, base.Country) {
		t.Fatal("deposits moved a border")
	}
	if len(out.Deposits) != 2 || out.Stats.Deposits != 2 {
		t.Fatalf("%d deposits: %+v", len(out.Deposits), out.Deposits)
	}
	disputed, held := out.Deposits[0], out.Deposits[1]
	if disputed.Country != int(out.Country[border]) || len(disputed.Contested) != 2 || disputed.Contested[0] != disputed.Country ||
		disputed.Contested[1] == disputed.Country || !strings.Contains(disputed.Note, "disputed between") ||
		!strings.HasSuffix(disputed.Name, " Coalfield") || disputed.Key != depositKey(border) {
		t.Fatalf("the deposit on the border: %+v", disputed)
	}
	if held.Contested != nil || held.Country == 0 || !strings.HasSuffix(held.Name, " Mines") || !strings.HasPrefix(held.Note, "copper ore") {
		t.Fatalf("the deposit deep inside a country: %+v", held)
	}
	for _, c := range out.Table {
		if c.Resources == nil {
			t.Fatalf("%s lists no resources", c.Name)
		}
	}

	// Renamed by key, and nothing else changes.
	renamed := buildWith(l, settingsWith(s, fmt.Sprintf(`{"names":{%q:"Old Pit"}}`, held.Key)), 5, testRand(4))
	if renamed.Deposits[1].Name != "Old Pit" || renamed.Deposits[0].Name != disputed.Name {
		t.Fatalf("after a rename: %q and %q", renamed.Deposits[0].Name, renamed.Deposits[1].Name)
	}
	checkKeysUnique(t, out)
}

func settingsWith(s settings, edits string) settings {
	s.edits = pipeline.ParseEdits(edits)
	return s
}
