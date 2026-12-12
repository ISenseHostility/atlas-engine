package stages_test

import (
	"math"
	"testing"

	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// keysChanged lists the stages whose cache key a setting changes.
func keysChanged(t *testing.T, key string, v float64) map[string]bool {
	t.Helper()
	return keysChangedIn(t, stagetest.Small(), key, v)
}

// classic is the small world with its map drawn first and the history
// fitted to it.
func classic() pipeline.Params {
	p := stagetest.Small()
	p.FreeHistory = 0
	return p
}

// keysChangedIn is keysChanged for a recipe of the caller's.
func keysChangedIn(t *testing.T, base pipeline.Params, key string, v float64) map[string]bool {
	t.Helper()
	pipe := stages.New()
	k0, k1 := pipe.Keys(base), pipe.Keys(with(t, base, key, v))
	out := map[string]bool{}
	for stage := range k0 {
		if k0[stage] != k1[stage] {
			out[stage] = true
		}
	}
	return out
}

func TestIceLowersTheSea(t *testing.T) {
	run := func(on int) (*world.Erosion, *world.Climate) {
		p := stagetest.Small()
		// A cool star, so there is ice to speak of.
		p.StarStrength = 0.96
		p.IceSeaLevel = on
		out := stagetest.Run(t, p, "erosion")
		return out["erosion"].(*world.Erosion), out["climate1"].(*world.Climate)
	}
	off, cl := run(0)
	on, _ := run(1)
	ice := 0
	for _, v := range cl.Ice {
		if v > 0 {
			ice++
		}
	}
	if ice == 0 {
		t.Fatal("the test world has no ice before erosion")
	}
	if off.IceDropM != 0 {
		t.Fatalf("with the setting off the sea fell %v m", off.IceDropM)
	}
	if on.IceDropM < 1 || on.IceDropM > 300 || on.IceDropM != float32(math.Round(float64(on.IceDropM))) {
		t.Fatalf("the ice of %d cells lowered the sea by %v m", ice, on.IceDropM)
	}
	if on.SeaLevel != off.SeaLevel-on.IceDropM {
		t.Fatalf("sea level %v, want %v less than %v", on.SeaLevel, on.IceDropM, off.SeaLevel)
	}
	if on.LandFrac <= off.LandFrac {
		t.Fatalf("land fraction %v with the ice counted, %v without", on.LandFrac, off.LandFrac)
	}
	for i, e := range on.Elevation {
		if e != off.Elevation[i] {
			t.Fatalf("the terrain itself changed at cell %d", i)
		}
	}
	// It is the erosion stage's own setting: the first climate pass stays.
	if got := keysChanged(t, "iceSeaLevel", 1); got["climate1"] || got["sealevel"] || !got["erosion"] || !got["climate"] || !got["countries"] {
		t.Fatalf("the setting changed the keys of %v", got)
	}
}

func TestRainMonthByMonthKeepsTheYear(t *testing.T) {
	run := func(on int) *world.Climate {
		p := stagetest.Small()
		p.MonthlyRain = on
		return stagetest.Run(t, p, "climate")["climate"].(*world.Climate)
	}
	smooth, own := run(0), run(1)
	n := len(smooth.PrecipA)
	wet, moved := 0, 0
	for i := 0; i < n; i++ {
		if own.PrecipA[i] != smooth.PrecipA[i] || own.PrecipB[i] != smooth.PrecipB[i] ||
			own.TempA[i] != smooth.TempA[i] || own.TempB[i] != smooth.TempB[i] || own.Ice[i] != smooth.Ice[i] {
			t.Fatalf("cell %d: the half-years changed with the months modelled on their own", i)
		}
		var a, b, far float64
		for m := 0; m < 12; m++ {
			v := float64(own.PrecipMonth[m][i])
			if math.IsNaN(v) || v < 0 {
				t.Fatalf("cell %d, month %d: %v mm", i, m, v)
			}
			if inHalfA(m) {
				a += v
			} else {
				b += v
			}
			far = math.Max(far, math.Abs(v-float64(smooth.PrecipMonth[m][i])))
			if own.TempMonth[m][i] != smooth.TempMonth[m][i] {
				t.Fatalf("cell %d, month %d: the temperature changed", i, m)
			}
		}
		for _, h := range [][2]float64{{a, float64(own.PrecipA[i])}, {b, float64(own.PrecipB[i])}} {
			if math.Abs(h[0]-h[1]) > 0.5+0.002*h[1] {
				t.Fatalf("cell %d: the months add up to %v mm, the half-year has %v", i, h[0], h[1])
			}
		}
		if own.PrecipA[i]+own.PrecipB[i] >= 300 {
			wet++
			if far >= 5 {
				moved++
			}
		}
	}
	// Somewhere the rain comes in other months than the smooth curve has it.
	if wet == 0 || moved*10 < wet {
		t.Fatalf("of %d wet cells only %d have a month that differs by 5 mm", wet, moved)
	}
	// Only the final climate pass reads the setting.
	if got := keysChanged(t, "monthlyRain", 1); got["climate1"] || got["erosion"] || !got["climate"] || !got["biomes"] {
		t.Fatalf("the setting changed the keys of %v", got)
	}
}

func TestMoonsRaiseTheTides(t *testing.T) {
	run := func(moons int, month float64) *world.Nature {
		p := stagetest.Small()
		p.Moons, p.MoonMonth = moons, month
		return stagetest.Run(t, p, "nature")["nature"].(*world.Nature)
	}
	one, none, near := run(1, 29.5), run(0, 29.5), run(1, 12)
	er := stagetest.Run(t, stagetest.Small(), "erosion")["erosion"].(*world.Erosion)

	// Earth's sky gives Earth's calendar and Earth's tides.
	c := one.Calendar
	if c.DayHours != 24 || c.YearDays != 365.25 || c.Months != 12 || c.MonthDays != 29.5 || c.OddDays != 11.25 {
		t.Fatalf("the calendar of Earth's sky: %+v", c)
	}
	if len(c.Moons) != 1 || math.Abs(c.Moons[0].Tide-1) > 0.01 || math.Abs(c.Tide-1.46) > 0.01 {
		t.Fatalf("the tides of Earth's sky: %+v", c)
	}
	// Without a moon the year has twelve parts and only the star's tide.
	if n := none.Calendar; len(n.Moons) != 0 || n.Months != 12 || n.OddDays != 0 || n.Tide != 0.46 {
		t.Fatalf("the calendar without a moon: %+v", n)
	}
	// A near moon goes round often and pulls hard.
	if n := near.Calendar; n.Months != 30 || n.Tide <= 4*c.Tide {
		t.Fatalf("the calendar of a near moon: %+v", n)
	}
	if !(none.Stats.TideMeanM < one.Stats.TideMeanM && one.Stats.TideMeanM < near.Stats.TideMeanM) {
		t.Fatalf("mean tides of %v m without a moon, %v with one and %v with a near one", none.Stats.TideMeanM, one.Stats.TideMeanM, near.Stats.TideMeanM)
	}
	if one.Stats.TideMeanM < 0.5 || one.Stats.TideMeanM > 4 || one.Stats.TideMaxM > world.TideMax || one.Stats.TideMaxM < one.Stats.TideMeanM {
		t.Fatalf("under Earth's sky the tides average %v m and reach %v m", one.Stats.TideMeanM, one.Stats.TideMaxM)
	}
	// The tide is on the shores and the sea beside them, and nowhere else;
	// the hazards and the other ecosystems do not move with the moon.
	flats := map[*world.Nature]int{}
	for _, na := range []*world.Nature{one, none, near} {
		for i, v := range na.Tide {
			if v < 0 || v > world.TideMax || math.IsNaN(float64(v)) {
				t.Fatalf("a tide of %v m at cell %d", v, i)
			}
			if na.Eco[i] == world.EcoTidalFlat {
				flats[na]++
				if v < 3 {
					t.Fatalf("a tidal flat at cell %d under a tide of %v m", i, v)
				}
				if one.Eco[i] != world.EcoNone && one.Eco[i] != world.EcoTidalFlat {
					t.Fatalf("a tidal flat at cell %d took the place of ecosystem %d", i, one.Eco[i])
				}
			}
			if na.Hazard[i] != one.Hazard[i] {
				t.Fatalf("the hazard at cell %d moved with the moon", i)
			}
		}
	}
	inland := 0
	for i, v := range one.Tide {
		if v > 0 && er.Ocean[i] == 0 {
			inland++
		}
	}
	if inland == 0 {
		t.Fatal("no shore has a tide")
	}
	if flats[none] != 0 || flats[near] == 0 || flats[near] <= flats[one] {
		t.Fatalf("%d cells of tidal flat without a moon, %d with one, %d with a near one", flats[none], flats[one], flats[near])
	}
	// The moons are the nature stage's own: nothing before it is drawn again, nor the trade of open borders.
	for _, key := range []string{"moons", "moonMonth"} {
		got := keysChangedIn(t, classic(), key, 3)
		if len(got) == 0 || !got["nature"] || got["countries"] || got["climate"] || got["trade1"] {
			t.Fatalf("%s changed the keys of %v", key, got)
		}
		// The history is played among the dangers of the land, the tides
		// with them: where it makes the map, the map follows the moons.
		if got = keysChanged(t, key, 3); !got["nature"] || !got["countries"] || got["climate"] {
			t.Fatalf("with the history making the map, %s changed the keys of %v", key, got)
		}
	}
}
