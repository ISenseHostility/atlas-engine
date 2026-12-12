package weather_test

import (
	"math"
	"testing"

	"planet/internal/grid"
	"planet/internal/stages/stagetest"
	"planet/internal/weather"
	"planet/internal/world"
)

func sourceOf(t *testing.T) weather.Source {
	t.Helper()
	p := stagetest.Small()
	all := stagetest.Run(t, p, "nature")
	src := weather.Source{Seed: p.MasterSeed(), Climate: all["climate"].(*world.Climate), Ocean: all["erosion"].(*world.Erosion).Ocean,
		Cyclone: all["nature"].(*world.Nature).Cyclone, YearDays: 365.25, DayHours: 24, RadiusKm: p.RadiusKm()}
	if !src.OK() {
		t.Fatal("the small world's climate has no months")
	}
	return src
}

// A year of days comes to the year the climate tells of: as much rain, and
// as warm.
func TestAYearOfWeatherIsTheClimate(t *testing.T) {
	src := sourceOf(t)
	c := src.Climate
	n := len(c.TempA)
	var rain, climRain, temp, climTemp float64
	cells := 0
	for cell := 7; cell < n; cell += n / 160 {
		cells++
		for d := 0; d < 365; d++ {
			w := src.At(int32(cell), d)
			rain += w.RainMM
			temp += w.MeanC() / 365
			if w.LowC > w.HighC || w.RainMM < 0 || w.Cloud < 0 || w.Cloud > 1 || w.WindMS < 0 || w.WindFrom < 0 || w.WindFrom >= 360 || w.Sky == "" {
				t.Fatalf("cell %d day %d: %+v", cell, d, w)
			}
			if (w.RainMM > 0) != (w.SkyID >= weather.SkyShowers && w.SkyID != weather.SkyGale) {
				t.Fatalf("cell %d day %d: %v mm under a sky of %s", cell, d, w.RainMM, w.Sky)
			}
		}
		for m := 0; m < 12; m++ {
			climRain += math.Max(0, float64(c.PrecipMonth[m][cell]))
			climTemp += float64(c.TempMonth[m][cell]) / 12
		}
	}
	if ratio := rain / climRain; ratio < 0.85 || ratio > 1.15 {
		t.Errorf("a year of weather brings %.0f mm where the climate has %.0f: %.2f of it", rain/float64(cells), climRain/float64(cells), ratio)
	}
	if d := (temp - climTemp) / float64(cells); math.Abs(d) > 0.6 {
		t.Errorf("a year of weather is %.2f °C off the climate's mean", d)
	}
}

// The same day is the same weather, and the next day is another.
func TestWeatherIsSteadyAndChanges(t *testing.T) {
	src := sourceOf(t)
	n := len(src.Climate.TempA)
	changed := 0
	for cell := 3; cell < n; cell += n / 50 {
		a, b := src.At(int32(cell), 40), src.At(int32(cell), 40)
		if a != b {
			t.Fatalf("cell %d: the same day twice gave %+v and %+v", cell, a, b)
		}
		if next := src.At(int32(cell), 41); next.HighC != a.HighC || next.SkyID != a.SkyID {
			changed++
		}
	}
	if changed < 40 {
		t.Errorf("only %d of 50 places had other weather the day after", changed)
	}
	other := src
	other.Seed++
	differ := 0
	for cell := 3; cell < n; cell += n / 50 {
		if src.At(int32(cell), 40).HighC != other.At(int32(cell), 40).HighC {
			differ++
		}
	}
	if differ < 45 {
		t.Errorf("another seed gave the same day at %d of 50 places", 50-differ)
	}
}

// Weather comes in spells and in systems: a wet day is likelier after a wet
// day than after a dry one, and a neighbour's sky is mostly one's own.
func TestWeatherComesInSpellsAndSystems(t *testing.T) {
	src := sourceOf(t)
	g := grid.Get(src.Climate.Level)
	n := len(src.Climate.TempA)
	var afterWet, wetAfterWet, afterDry, wetAfterDry, same, pairs int
	for cell := 11; cell < n; cell += n / 120 {
		before := src.At(int32(cell), 99).RainMM > 0
		for d := 100; d < 220; d++ {
			w := src.At(int32(cell), d)
			wet := w.RainMM > 0
			if before {
				afterWet++
				if wet {
					wetAfterWet++
				}
			} else {
				afterDry++
				if wet {
					wetAfterDry++
				}
			}
			before = wet
			if d%10 == 0 {
				nb := g.Neighbors(cell)[0]
				pairs++
				if (src.At(nb, d).RainMM > 0) == wet {
					same++
				}
			}
		}
	}
	if afterWet == 0 || afterDry == 0 {
		t.Fatal("no wet or no dry days at all")
	}
	pw, pd := float64(wetAfterWet)/float64(afterWet), float64(wetAfterDry)/float64(afterDry)
	if pw < 1.5*pd {
		t.Errorf("rain after rain on %.2f of days, after a dry day on %.2f: no spells", pw, pd)
	}
	if share := float64(same) / float64(pairs); share < 0.85 {
		t.Errorf("neighbours share wet or dry on only %.2f of days", share)
	}
}

func TestLayerAndTables(t *testing.T) {
	src := sourceOf(t)
	ids := src.Layer(12)
	if len(ids) != len(src.Climate.TempA) {
		t.Fatalf("%d ids for %d cells", len(ids), len(src.Climate.TempA))
	}
	seen := map[uint8]int{}
	for i, id := range ids {
		if id < 1 || int(id) > len(weather.SkyTable) {
			t.Fatalf("cell %d has sky %d", i, id)
		}
		seen[id]++
	}
	if len(seen) < 5 {
		t.Errorf("one day shows only %d kinds of sky over the whole planet: %v", len(seen), seen)
	}
	if ids[100] != src.At(100, 12).SkyID {
		t.Error("the layer and the day disagree")
	}
	odds := src.Year(int32(len(ids) / 3))
	for q, o := range odds {
		sum := 0.0
		for _, s := range o.Share {
			sum += s
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Errorf("quarter %d: the shares add up to %v", q, sum)
		}
		dice := o.Dice(12)
		if len(dice) != 12 {
			t.Fatalf("quarter %d: %d faces of 12", q, len(dice))
		}
		for k := 1; k < len(dice); k++ {
			if dice[k] < dice[k-1] {
				t.Errorf("quarter %d: faces out of order: %v", q, dice)
			}
		}
	}
	if weather.SeasonName(0, 40) != "spring" || weather.SeasonName(0, -40) != "autumn" || weather.SeasonName(3, -10) != "summer" {
		t.Error("seasons are named wrongly")
	}
}
