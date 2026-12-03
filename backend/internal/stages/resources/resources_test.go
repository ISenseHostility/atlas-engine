package resources

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

func deg(lon, lat float64) geo.Vec3 {
	return geo.FromLonLat(lon*math.Pi/180, lat*math.Pi/180)
}

// A hot, dry, flat planet of young platform, all land but a southern sea,
// with two lakes: one at the bottom of a closed basin, and one that drains
// on. A collision belt runs along part of the equator.
type flatWorld struct {
	in             *inputs
	g              *grid.Grid
	closed, open   int // the two lake cells
	belt, platform []int
}

func newFlatWorld() *flatWorld {
	gt, g := grid.Get(4), grid.Get(5)
	dr := &world.Drift{Level: 4, Crust: make([]uint8, gt.N), Thickness: make([]float32, gt.N),
		Age: make([]float32, gt.N), Orogeny: make([]uint8, gt.N)}
	inBelt := func(p geo.Vec3) bool {
		lon, lat := geo.LonLat(p)
		return math.Abs(lat) < 0.12 && lon < -1.6 && lon > -2.8
	}
	for c, p := range gt.Pos {
		dr.Crust[c], dr.Thickness[c] = world.Continental, 35
		if inBelt(p) {
			dr.Orogeny[c] = world.OroCollision
		}
	}
	n := g.N
	f := func(v float32) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = v
		}
		return out
	}
	er := &world.Erosion{Level: 5, Elevation: f(500), Ocean: make([]uint8, n), RadiusKm: geo.EarthRadiusKm}
	hy := &world.Hydrology{Level: 5, Ocean: er.Ocean, Receiver: make([]int32, n), Discharge: f(0), Lake: make([]uint8, n)}
	w := &flatWorld{g: g, closed: int(g.Nearest(deg(0, 30))), open: int(g.Nearest(deg(90, 30)))}
	for i, p := range g.Pos {
		hy.Receiver[i] = -1
		switch {
		case p.Z < -0.8:
			er.Ocean[i], er.Elevation[i] = 1, -3000
		case inBelt(p):
			er.Elevation[i] = 3000
			w.belt = append(w.belt, i)
		case math.Abs(p.Z) < 0.3:
			w.platform = append(w.platform, i)
		}
	}
	// The closed basin: its ring drains into the lake, which drains nowhere.
	hy.Lake[w.closed], er.Elevation[w.closed] = 1, 490
	for _, j := range g.Neighbors(w.closed) {
		hy.Receiver[j], er.Elevation[j] = int32(w.closed), 510
	}
	// The other lake spills into a neighbour.
	hy.Lake[w.open] = 1
	hy.Receiver[w.open] = g.Neighbors(w.open)[0]
	cl := &world.Climate{Level: 5, TempA: f(27), TempB: f(23), TempWarm: f(28), TempCold: f(22),
		PrecipA: f(40), PrecipB: f(40), Ice: f(0)}
	bi := &world.Biomes{Level: 5, Biome: make([]uint8, n), Table: []world.BiomeDef{{ID: 0, Name: "Hot desert", Color: "#e3c888"}}}
	w.in = &inputs{dr: dr, er: er, cl: cl, hy: hy, bi: bi, radiusKm: geo.EarthRadiusKm, abundance: 1, seed: 7}
	return w
}

func (w *flatWorld) build(t *testing.T) *world.Resources {
	t.Helper()
	out, err := build(context.Background(), w.in, rand.New(rand.NewPCG(1, 2)), func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSaltGathersInAClosedBasin(t *testing.T) {
	w := newFlatWorld()
	rs := w.build(t)
	if rs.Salt[w.closed] != 0 || rs.Kind[w.closed] != world.ResourceNone {
		t.Fatalf("the salt lake itself is water, but holds salt %v, kind %d", rs.Salt[w.closed], rs.Kind[w.closed])
	}
	for _, j := range w.g.Neighbors(w.closed) {
		if rs.Salt[j] < RichFrom || rs.Kind[j] != world.ResourceSalt {
			t.Fatalf("shore cell %d of a salt lake in a desert: salt %v, kind %d", j, rs.Salt[j], rs.Kind[j])
		}
	}
	// The lake that drains on is fresh, and far from the sea and the salt lake.
	if rs.Salt[w.open] != 0 {
		t.Fatalf("a freshwater lake holds salt %v", rs.Salt[w.open])
	}
	for _, j := range w.g.Neighbors(w.open) {
		if rs.Salt[j] != 0 {
			t.Fatalf("shore cell %d of a freshwater lake holds salt %v", j, rs.Salt[j])
		}
	}
	salt := 0
	for _, s := range rs.Sites {
		if s.Kind != "salt" {
			continue
		}
		salt++
		if d := geo.Dist(w.g.Pos[s.Cell], w.g.Pos[w.closed]) * geo.EarthRadiusKm; d > 800 {
			t.Fatalf("a salt site %.0f km from the only salt lake", d)
		}
	}
	if salt == 0 {
		t.Fatal("the closed basin has no salt site")
	}
	// Bare desert without a river grows nothing.
	for i, v := range rs.Soil {
		if v != 0 {
			t.Fatalf("cell %d of a riverless desert has soil %v", i, v)
		}
	}
}

func TestOreAndWaterOnAFlatWorld(t *testing.T) {
	w := newFlatWorld()
	rs := w.build(t)
	mean := func(cells []int) float64 {
		sum := 0.0
		for _, i := range cells {
			sum += float64(rs.Ore[i])
		}
		return sum / float64(len(cells))
	}
	if belt, plain := mean(w.belt), mean(w.platform); len(w.belt) < 20 || belt < 0.2 || belt < 10*plain {
		t.Fatalf("mean ore %v on %d belt cells and %v on the platform", belt, len(w.belt), plain)
	}
	for i, o := range w.in.er.Ocean {
		if o != 0 && (rs.Ore[i] != 0 || rs.Coal[i] != 0 || rs.Salt[i] != 0 || rs.Soil[i] != 0 || rs.Kind[i] != 0) {
			t.Fatalf("sea cell %d holds a resource", i)
		}
	}
	// Under an ice sheet there is no soil, and less of the rest.
	iced := newFlatWorld()
	for i := range iced.in.cl.Ice {
		iced.in.cl.Ice[i] = 1000
	}
	under := iced.build(t)
	for i := range under.Ore {
		if under.Soil[i] != 0 || under.Ore[i] > rs.Ore[i] || under.Ore[i] > underIce+1e-6 {
			t.Fatalf("cell %d under ice: soil %v, ore %v (%v without ice)", i, under.Soil[i], under.Ore[i], rs.Ore[i])
		}
	}
}

func TestKindIsTheRichestOfOreCoalSaltThenSoil(t *testing.T) {
	for _, c := range []struct {
		ore, coal, salt, soil float32
		want                  uint8
	}{
		{0, 0, 0, 0, world.ResourceNone},
		{0.49, 0.49, 0.49, 0.59, world.ResourceNone},
		{0.5, 0, 0, 1, world.ResourceOre},
		{0.5, 0.7, 0.6, 1, world.ResourceCoal},
		{0.6, 0.7, 0.9, 1, world.ResourceSalt},
		{0.7, 0.7, 0.7, 1, world.ResourceOre}, // a tie goes to the earlier one
		{0.49, 0.2, 0.1, 0.6, world.ResourceSoil},
	} {
		if got := kindOf(c.ore, c.coal, c.salt, c.soil); got != c.want {
			t.Fatalf("ore %v, coal %v, salt %v, soil %v: kind %d, want %d", c.ore, c.coal, c.salt, c.soil, got, c.want)
		}
	}
}

func TestSitesKeepTheirDistance(t *testing.T) {
	g := grid.Get(5)
	land := make([]bool, g.N)
	for i := range land {
		land[i] = true
	}
	// Two rich cells two steps apart and a poorer one far away.
	a := int(g.Nearest(deg(10, 10)))
	b := -1
	for _, j := range g.Neighbors(a) {
		for _, k := range g.Neighbors(int(j)) {
			apart := int(k) != a
			for _, m := range g.Neighbors(a) {
				apart = apart && k != m
			}
			if apart && b < 0 {
				b = int(k)
			}
		}
	}
	c := int(g.Nearest(deg(-120, -40)))
	if d := geo.Dist(g.Pos[a], g.Pos[b]) * geo.EarthRadiusKm; d < 300 || d > 600 {
		t.Fatalf("the two close cells are %.0f km apart", d)
	}
	f := make([]float32, g.N)
	f[a], f[b], f[c] = 1, 0.9, 0.7
	f[g.Nearest(deg(60, 60))] = 0.4 // too poor to be a site

	cells := func(m []maximum) []int {
		var out []int
		for _, s := range m {
			out = append(out, int(s.cell))
		}
		return out
	}
	equal := func(got []int, want ...int) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	if got := cells(spacedMaxima(g, geo.EarthRadiusKm, land, f, 600, 10)); !equal(got, a, c) {
		t.Fatalf("600 km apart: sites %v, want %v", got, []int{a, c})
	}
	if got := cells(spacedMaxima(g, geo.EarthRadiusKm, land, f, 300, 10)); !equal(got, a, b, c) {
		t.Fatalf("300 km apart: sites %v, want %v", got, []int{a, b, c})
	}
	if got := cells(spacedMaxima(g, geo.EarthRadiusKm, land, f, 300, 2)); !equal(got, a, b) {
		t.Fatalf("at most two: sites %v, want %v", got, []int{a, b})
	}
	// On a planet half the size the same cells are half as far apart.
	if got := cells(spacedMaxima(g, geo.EarthRadiusKm/2, land, f, 300, 10)); !equal(got, a, c) {
		t.Fatalf("half the radius: sites %v, want %v", got, []int{a, c})
	}
	for _, s := range spacedMaxima(g, geo.EarthRadiusKm, land, f, 300, 10) {
		if !(s.richness > 0 && s.richness <= 1) {
			t.Fatalf("site at cell %d has richness %v", s.cell, s.richness)
		}
	}
}

func TestEverySettingYieldsAMetal(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for set, odds := range metalOdds {
		sum := 0.0
		for _, v := range odds {
			sum += v
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Fatalf("setting %d: the odds sum to %v", set, sum)
		}
		seen := map[string]bool{}
		for range 400 {
			seen[metalOf(uint8(set), r)] = true
		}
		if len(seen) != len(metals) {
			t.Fatalf("setting %d only ever yields %v", set, seen)
		}
	}
}

func TestWorldsWithoutLandOrWithoutSea(t *testing.T) {
	// All sea: nothing anywhere, and stats that still name every resource.
	w := newFlatWorld()
	for i := range w.in.er.Ocean {
		w.in.er.Ocean[i], w.in.er.Elevation[i], w.in.hy.Lake[i] = 1, -3000, 0
	}
	rs := w.build(t)
	for i, k := range rs.Kind {
		if k != 0 || rs.Ore[i] != 0 || rs.Coal[i] != 0 || rs.Salt[i] != 0 || rs.Soil[i] != 0 {
			t.Fatalf("cell %d of a world without land holds a resource", i)
		}
	}
	if len(rs.Sites) != 0 || len(rs.Stats.SharePct) != 4 || rs.Stats.SharePct["ore"] != 0 {
		t.Fatalf("a world without land has %d sites, stats %+v", len(rs.Sites), rs.Stats)
	}
	// All land: the belt still carries ore, and every value is a number.
	w = newFlatWorld()
	for i := range w.in.er.Ocean {
		if w.in.er.Ocean[i] != 0 {
			w.in.er.Ocean[i], w.in.er.Elevation[i] = 0, 500
		}
	}
	rs = w.build(t)
	ore := 0
	for i := range rs.Kind {
		for _, v := range [...]float32{rs.Ore[i], rs.Coal[i], rs.Salt[i], rs.Soil[i]} {
			if !(v >= 0 && v <= 1) {
				t.Fatalf("cell %d of a world without sea holds %v", i, v)
			}
		}
		if rs.Kind[i] == world.ResourceOre {
			ore++
		}
	}
	if ore == 0 || rs.Stats.SharePct["ore"] <= 0 {
		t.Fatalf("a world without sea draws ore on %d cells, stats %+v", ore, rs.Stats)
	}
	// A recipe built by hand, with no abundance at all, gets the default.
	w = newFlatWorld()
	plain := w.build(t)
	w.in.abundance = 0
	if bare := w.build(t); !equalF32(bare.Ore, plain.Ore) || !equalF32(bare.Salt, plain.Salt) {
		t.Fatal("abundance 0 is not read as the default")
	}
}

func equalF32(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
