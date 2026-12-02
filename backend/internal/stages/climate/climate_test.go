package climate_test

import (
	"context"
	"math"
	"sync"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages/climate"
	"planet/internal/world"
)

const level = 6

const deg = math.Pi / 180

// A synthetic planet: one strip continent across lon -20°…20°, lat -70°…70°,
// with a north–south mountain range in the northern westerlies.
func terrain() climate.Terrain {
	g := grid.Get(level)
	t := climate.Terrain{Level: level, Elevation: make([]float32, g.N), Ocean: make([]uint8, g.N)}
	for i, p := range g.Pos {
		lon, lat := geo.LonLat(p)
		lon, lat = lon/deg, lat/deg
		switch {
		case math.Abs(lon) < 20 && math.Abs(lat) < 70:
			t.Elevation[i] = 300
			if math.Abs(lon) < 4 && lat > 35 && lat < 60 {
				t.Elevation[i] = 3500
			}
		default:
			t.Elevation[i] = -4000
			t.Ocean[i] = 1
		}
	}
	t.Basis = climate.BuildBasis(level, t.Ocean)
	return t
}

var (
	once sync.Once
	ter  climate.Terrain
	clim *world.Climate
)

func run(t *testing.T) (climate.Terrain, *world.Climate) {
	once.Do(func() {
		ter = terrain()
		c, err := climate.Compute(context.Background(), ter, pipeline.Defaults(), func(float64, string) {})
		if err != nil {
			panic(err)
		}
		clim = c
	})
	return ter, clim
}

// mean averages f over the cells selected by sel(lon°, lat°, cell).
func mean(f func(i int) float64, sel func(lon, lat float64, i int) bool) float64 {
	g := grid.Get(level)
	s, w := 0.0, 0.0
	for i, p := range g.Pos {
		lon, lat := geo.LonLat(p)
		if sel(lon/deg, lat/deg, i) {
			s += f(i) * float64(g.Area[i])
			w += float64(g.Area[i])
		}
	}
	if w == 0 {
		return math.NaN()
	}
	return s / w
}

func TestInsolation(t *testing.T) {
	const s0 = 1361.0
	if q := climate.Insolation(0, 0, s0); math.Abs(q-s0/math.Pi) > 1 {
		t.Fatalf("equator at equinox = %v, want S0/π", q)
	}
	tilt := 23.44 * deg
	if q := climate.Insolation(-80*deg, tilt, s0); q != 0 {
		t.Fatalf("polar night must be dark, got %v", q)
	}
	if climate.Insolation(90*deg, tilt, s0) <= climate.Insolation(0, tilt, s0) {
		t.Fatal("polar day at the solstice should out-shine the equator")
	}
}

func TestBasisLabelsAndUnitSolutions(t *testing.T) {
	ter, _ := run(t)
	b := ter.Basis
	if b.K != 1 {
		t.Fatalf("one continent expected, got %d landmasses", b.K)
	}
	g := grid.Get(b.Level)
	// Add an island big enough to keep: it must get its own constant.
	ocean := append([]uint8(nil), ter.Ocean...)
	for i, p := range g.Pos {
		if geo.Dist(p, geo.FromLonLat(150*deg, 10*deg)) < 0.12 {
			ocean[i] = 0
		}
	}
	b2 := climate.BuildBasis(level, ocean)
	if b2.K != 2 || len(b2.Psi) != 2 || b2.Psi[1] == nil {
		t.Fatalf("island not labelled: K=%d", b2.K)
	}
	for i, l := range b2.Label {
		v := b2.Psi[1][i]
		if v < -1e-3 || v > 1+1e-3 {
			t.Fatalf("unit solution out of [0,1]: %v", v)
		}
		if l == 1 && v != 1 || l == 0 && v != 0 {
			t.Fatalf("boundary value wrong on landmass %d: %v", l, v)
		}
	}
}

func TestTemperatureCalibrationAndSeasons(t *testing.T) {
	_, c := run(t)
	ann := func(i int) float64 { return 0.5 * float64(c.TempA[i]+c.TempB[i]) }
	oceanBand := func(lo, hi float64) func(float64, float64, int) bool {
		return func(lon, lat float64, i int) bool {
			return math.Abs(lat) >= lo && math.Abs(lat) < hi && math.Abs(lon) > 60
		}
	}
	if eq := mean(ann, oceanBand(0, 5)); eq < 24 || eq > 30 {
		t.Fatalf("equatorial ocean annual mean %v °C, want about 27", eq)
	}
	if pole := mean(ann, oceanBand(85, 90)); pole < -24 || pole > -10 {
		t.Fatalf("polar annual mean %v °C, want about -17", pole)
	}
	swing := func(i int) float64 { return float64(c.TempA[i] - c.TempB[i]) }
	north := func(lon, lat float64, i int) bool { return lat > 40 && lat < 60 && math.Abs(lon) < 15 }
	south := func(lon, lat float64, i int) bool { return lat < -40 && lat > -60 && math.Abs(lon) < 15 }
	if mean(swing, north) < 8 || mean(swing, south) > -8 {
		t.Fatalf("seasons wrong: north land A-B %v, south %v", mean(swing, north), mean(swing, south))
	}
	sea := func(lon, lat float64, i int) bool { return lat > 40 && lat < 60 && math.Abs(lon) > 90 }
	if mean(swing, north) < 2*mean(swing, sea) {
		t.Fatalf("continental swing %v should far exceed the ocean's %v", mean(swing, north), mean(swing, sea))
	}
	// Lapse rate: the range is much colder than the plain beside it.
	peak := func(lon, lat float64, i int) bool { return math.Abs(lon) < 2 && lat > 40 && lat < 55 }
	plain := func(lon, lat float64, i int) bool { return lon > 10 && lon < 16 && lat > 40 && lat < 55 }
	if d := mean(ann, plain) - mean(ann, peak); d < 12 {
		t.Fatalf("3.2 km of relief only cools by %v °C", d)
	}
}

func TestStarAndTiltRespond(t *testing.T) {
	ter, base := run(t)
	p := pipeline.Defaults()
	p.StarStrength = 1.1
	p.AxialTilt = 0
	c, err := climate.Compute(context.Background(), ter, p, func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats.MeanTemp < base.Stats.MeanTemp+2 {
		t.Fatalf("a 10%% brighter star warmed the planet from %v to %v", base.Stats.MeanTemp, c.Stats.MeanTemp)
	}
	diff := 0.0
	for i := range c.TempA {
		diff = math.Max(diff, math.Abs(float64(c.TempA[i]-c.TempB[i])))
	}
	if diff > 0.5 {
		t.Fatalf("zero tilt must have no seasons, max A-B = %v", diff)
	}
}

func TestWindBelts(t *testing.T) {
	_, c := run(t)
	east := func(i int) float64 { return 0.5 * float64(c.WindA[0][i]+c.WindB[0][i]) }
	band := func(lo, hi float64) func(float64, float64, int) bool {
		return func(lon, lat float64, i int) bool { return lat >= lo && lat < hi && math.Abs(lon) > 60 }
	}
	if v := mean(east, band(8, 22)); v > -2 {
		t.Fatalf("trades should blow from the east, mean east wind %v", v)
	}
	if v := mean(east, band(40, 52)); v < 2 {
		t.Fatalf("westerlies missing, mean east wind %v", v)
	}
	if v := mean(east, band(70, 82)); v > -0.5 {
		t.Fatalf("polar easterlies missing, mean east wind %v", v)
	}
	north := func(i int) float64 { return 0.5 * float64(c.WindA[1][i]+c.WindB[1][i]) }
	if v := mean(north, band(8, 22)); v > -0.5 {
		t.Fatalf("northern trades must blow toward the equator, north wind %v", v)
	}
}

func TestWesternBoundaryCurrents(t *testing.T) {
	_, c := run(t)
	speed := func(i int) float64 { return math.Hypot(float64(c.Current[0][i]), float64(c.Current[1][i])) }
	north := func(i int) float64 { return float64(c.Current[1][i]) }
	// The ocean's western edge is the continent's east coast (lon 20…35°).
	west := func(lon, lat float64, i int) bool { return lon > 21 && lon < 34 && lat > 22 && lat < 38 }
	eastEdge := func(lon, lat float64, i int) bool { return lon < -21 && lon > -34 && lat > 22 && lat < 38 }
	if w, e := mean(speed, west), mean(speed, eastEdge); w < 1.8*e {
		t.Fatalf("no western intensification: west edge %v, east edge %v", w, e)
	}
	if v := mean(north, west); v <= 0.05 {
		t.Fatalf("the western boundary current should run poleward, north component %v", v)
	}
	// Land carries no current.
	if s := mean(speed, func(lon, lat float64, i int) bool { return math.Abs(lon) < 15 && math.Abs(lat) < 60 }); s != 0 {
		t.Fatalf("current on land: %v", s)
	}
}

func TestPrecipitationPatterns(t *testing.T) {
	ter, c := run(t)
	ann := func(i int) float64 { return float64(c.PrecipA[i] + c.PrecipB[i]) }
	all := func(float64, float64, int) bool { return true }
	if m := mean(ann, all); m < 650 || m > 1500 {
		t.Fatalf("global mean precipitation %v mm/yr, want about 1000", m)
	}
	ocean := func(lo, hi float64) func(float64, float64, int) bool {
		return func(lon, lat float64, i int) bool {
			return math.Abs(lat) >= lo && math.Abs(lat) < hi && ter.Ocean[i] == 1
		}
	}
	itcz, sub := mean(ann, ocean(0, 8)), mean(ann, ocean(22, 32))
	if itcz < 1.8*sub {
		t.Fatalf("no wet ITCZ belt: equator %v vs subtropics %v", itcz, sub)
	}
	// Subtropical desert on the western coast, wetter on the eastern one.
	westCoast := func(lon, lat float64, i int) bool {
		return lon > -19 && lon < -11 && math.Abs(lat) > 20 && math.Abs(lat) < 30
	}
	eastCoast := func(lon, lat float64, i int) bool {
		return lon < 19 && lon > 11 && math.Abs(lat) > 20 && math.Abs(lat) < 30
	}
	w, e := mean(ann, westCoast), mean(ann, eastCoast)
	if w > 450 || w > 0.75*e {
		t.Fatalf("west-coast subtropics get %v mm/yr (east coast %v): no desert", w, e)
	}
	// Rain shadow behind the range in the westerlies.
	windward := func(lon, lat float64, i int) bool { return lon > -12 && lon < -5 && lat > 42 && lat < 55 }
	lee := func(lon, lat float64, i int) bool { return lon > 6 && lon < 13 && lat > 42 && lat < 55 }
	if ww, l := mean(ann, windward), mean(ann, lee); ww < 1.5*l {
		t.Fatalf("no rain shadow: windward %v, lee %v", ww, l)
	}
	for i := range c.PrecipA {
		if c.PrecipA[i] < 0 || c.PrecipB[i] < 0 || math.IsNaN(float64(c.PrecipA[i]+c.TempA[i])) {
			t.Fatalf("bad value at %d", i)
		}
	}
}

func TestOceansLagAndContinentsSwing(t *testing.T) {
	ter, c := run(t)
	swing := func(i int) float64 { return math.Abs(float64(c.TempA[i] - c.TempB[i])) }
	inland := func(lon, lat float64, i int) bool { return math.Abs(lon) < 8 && lat < -45 && lat > -60 }
	openSea := func(lon, lat float64, i int) bool {
		return math.Abs(lon) > 90 && lat < -45 && lat > -60 && ter.Ocean[i] == 1
	}
	if l, o := mean(swing, inland), mean(swing, openSea); l < 2*o || l < 15 {
		t.Fatalf("land at 45–60° should swing far more than the sea there: land %v °C, sea %v °C", l, o)
	}
	// The tropics barely have seasons, on land or at sea.
	tropics := func(lon, lat float64, i int) bool { return math.Abs(lat) < 6 }
	if s := mean(swing, tropics); s > 4 {
		t.Fatalf("equatorial seasons of %v °C", s)
	}
}

func TestEasternOceanEdgesAreCold(t *testing.T) {
	ter, c := run(t)
	ann := func(i int) float64 { return 0.5 * float64(c.TempA[i]+c.TempB[i]) }
	sub := func(lo, hi float64) func(float64, float64, int) bool {
		return func(lon, lat float64, i int) bool {
			return lon > lo && lon < hi && math.Abs(lat) > 15 && math.Abs(lat) < 32 && ter.Ocean[i] == 1
		}
	}
	// The ocean's eastern edge lies off the continent's west coast: a
	// current from the pole and water welling up. Its western edge has a
	// current from the equator.
	eastEdge, westEdge := mean(ann, sub(-30, -20)), mean(ann, sub(20, 30))
	if westEdge-eastEdge < 1 {
		t.Fatalf("subtropical sea off the west coast %v °C, off the east coast %v °C: no cold current", eastEdge, westEdge)
	}
}

func TestIceSheetsSitOnColdLand(t *testing.T) {
	ter, c := run(t)
	g := grid.Get(level)
	if len(c.Ice) != g.N {
		t.Fatalf("ice has %d cells, want %d", len(c.Ice), g.N)
	}
	for i, h := range c.Ice {
		if h == 0 {
			continue
		}
		_, lat := geo.LonLat(g.Pos[i])
		switch {
		case ter.Ocean[i] == 1:
			t.Fatalf("ice sheet on the sea at %d", i)
		case h < 0 || h > 4000:
			t.Fatalf("ice %v m thick at %d", h, i)
		case c.TempA[i] > 0 || c.TempB[i] > 0:
			t.Fatalf("ice at %d under %v / %v °C", i, c.TempA[i], c.TempB[i])
		case math.Abs(lat) < 30*deg:
			t.Fatalf("ice sheet at latitude %v°", lat/deg)
		}
	}
	ice := func(i int) float64 { return float64(c.Ice[i]) }
	// The 3500 m range at 50–60°N never thaws; the lowland beside it does.
	if h := mean(ice, func(lon, lat float64, i int) bool { return math.Abs(lon) < 2.5 && lat > 50 && lat < 58 }); h <= 0 {
		t.Fatal("no ice on a 3500 m range at 50–60°N")
	}
	if h := mean(ice, func(lon, lat float64, i int) bool { return lon > 10 && lon < 17 && lat > 40 && lat < 50 }); h != 0 {
		t.Fatalf("%v m of ice on temperate lowland", h)
	}
	if c.Stats.IcePct <= 0 || c.Stats.IcePct > 60 {
		t.Fatalf("ice on %v %% of the land", c.Stats.IcePct)
	}
}

func TestAColdStarFreezesThePlanet(t *testing.T) {
	ter, base := run(t)
	p := pipeline.Defaults()
	p.StarStrength = 0.8
	c, err := climate.Compute(context.Background(), ter, p, func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	if c.Stats.MeanTemp > -20 || c.Stats.IcePct < 99 {
		t.Fatalf("a star at 80 %% should freeze the planet over: mean %v °C, ice on %v %% of the land (default %v °C)",
			c.Stats.MeanTemp, c.Stats.IcePct, base.Stats.MeanTemp)
	}
}

func TestPolesGetSnowAndMountainsNoDeluge(t *testing.T) {
	ter, c := run(t)
	ann := func(i int) float64 { return float64(c.PrecipA[i] + c.PrecipB[i]) }
	band := func(lo, hi float64) func(float64, float64, int) bool {
		return func(lon, lat float64, i int) bool { return math.Abs(lat) >= lo && math.Abs(lat) < hi }
	}
	// Earth gets roughly 550 mm/yr at 60–70°, 300 at 70–80° and 180 beyond.
	// The model stays under that, most of all over a frozen polar sea, but
	// the poles must not be the rainless blank they are without the storms'
	// poleward drift.
	sub, high, pole := mean(ann, band(60, 70)), mean(ann, band(70, 80)), mean(ann, band(80, 90))
	if sub < 270 || high < 55 || pole < 50 {
		t.Fatalf("high latitudes too dry: %v mm/yr at 60–70°, %v at 70–80°, %v at 80–90°", sub, high, pole)
	}
	if pole > sub || pole > 500 {
		t.Fatalf("the pole gets %v mm/yr, more than a cold desert should (60–70°: %v)", pole, sub)
	}
	// The wettest slope: on Earth a region this size seldom tops 5 m a year.
	wettest := 0.0
	for i := range c.PrecipA {
		if ter.Ocean[i] == 0 {
			wettest = math.Max(wettest, ann(i))
		}
	}
	if wettest > 6000 {
		t.Fatalf("wettest land cell gets %v mm/yr", wettest)
	}
}
