package travel_test

import (
	"encoding/json"
	"math"
	"testing"

	"planet/internal/stages/countries"
	"planet/internal/stages/stagetest"
	"planet/internal/travel"
	"planet/internal/weather"
	"planet/internal/world"
)

func weatherOf(w travel.World) weather.Source {
	p := stagetest.Small()
	return weather.Source{Seed: p.MasterSeed(), Climate: w.Climate, Ocean: w.Erosion.Ocean, Cyclone: w.Nature.Cyclone,
		YearDays: w.Nature.Calendar.YearDays, DayHours: w.Nature.Calendar.DayHours, RadiusKm: p.RadiusKm()}
}

func TestJourneysDayByDay(t *testing.T) {
	w := worldOf(t)
	src := weatherOf(w)
	n := countries.Sites(w.Countries)
	followed, sailed, waited, noted := 0, 0, 0, 0
	for from := 0; from < min(n, 30); from++ {
		to := (from*7 + 11) % n
		p, err := travel.Between(w, from, to)
		if err != nil {
			t.Fatal(err)
		}
		if !p.Found {
			continue
		}
		start := 40.3 + float64(from)*9
		log := w.SetOut(p, src, start)
		followed++
		if p.FairDays > 300 {
			continue // too long a way to follow to its end here
		}
		if !log.Done || log.Start != start || log.Arrive <= start || math.Abs(log.Days-(log.Arrive-start)) > 0.011 {
			t.Fatalf("%d to %d: %+v", from, to, log)
		}
		// Never much quicker than fair weather allows (a fair wind helps a little), and not endless.
		if log.Days < 0.8*p.FairDays-0.2 || log.Days > 12*p.FairDays+60 {
			t.Fatalf("%d to %d: %v days against %v in fair weather", from, to, log.Days, p.FairDays)
		}
		if len(log.Sailings) != len(p.Sailings) {
			t.Fatalf("%d to %d: %d sailings logged of %d", from, to, len(log.Sailings), len(p.Sailings))
		}
		for k, s := range log.Sailings {
			sailed++
			if s.Sail < s.Reach || s.Port != p.Sailings[k].Port || s.HeldDays < 0 || (s.HeldDays > 0) != (s.Held != "") {
				t.Fatalf("%d to %d: sailing %+v", from, to, s)
			}
			if s.Sail > s.Reach {
				waited++
			}
			if tidal := p.Sailings[k].RangeM >= travel.TideWorthWaiting; tidal != (s.HighM != nil) {
				t.Fatalf("%d to %d: a range of %v m and a high water of %v", from, to, p.Sailings[k].RangeM, s.HighM)
			}
		}
		if len(log.Entries) == 0 || log.Entries[0].Day != int(math.Floor(start)) || log.Entries[0].FromKm != 0 {
			t.Fatalf("%d to %d: the log begins %+v", from, to, log.Entries)
		}
		for k, e := range log.Entries {
			if e.ToKm < e.FromKm || e.Weather.Sky == "" || e.Weather.Day != e.Day {
				t.Fatalf("%d to %d: day %+v", from, to, e)
			}
			if k > 0 && (e.Day != log.Entries[k-1].Day+1 || math.Abs(e.FromKm-log.Entries[k-1].ToKm) > 0.11) {
				t.Fatalf("%d to %d: day %d follows day %d, from %v after %v", from, to, e.Day, log.Entries[k-1].Day, e.FromKm, log.Entries[k-1].ToKm)
			}
			if e.Note != "" {
				noted++
			}
		}
		if last := log.Entries[len(log.Entries)-1]; math.Abs(last.ToKm-p.Km) > 0.6 || last.Day != int(math.Floor(log.Arrive-1e-9)) {
			t.Fatalf("%d to %d: the log ends at %v km on day %d; the way is %v km and ends at %v", from, to, last.ToKm, last.Day, p.Km, log.Arrive)
		}
		// The same journey twice is the same log.
		one, _ := json.Marshal(log)
		if two, _ := json.Marshal(w.SetOut(p, src, start)); string(one) != string(two) {
			t.Fatalf("%d to %d: two logs of one journey differ", from, to)
		}
	}
	if followed < 10 || noted == 0 {
		t.Fatalf("%d journeys followed, %d days with a note", followed, noted)
	}
	t.Logf("%d journeys, %d sailings of which %d waited, %d days with a note", followed, sailed, waited, noted)
}

// The tide as the web app reckons it (moons.test.ts holds the same figures).
func TestTideAgreesWithThePage(t *testing.T) {
	cal := world.Calendar{Moons: []world.Moon{{Days: 29.5, Tide: 1}, {Days: 76.7, Tide: 0.044}}}
	for _, c := range []struct {
		site       int
		lon, rng   float64
		time, want float64
	}{
		{3, 12.5, 4.2, 10.25, 3.4036},
		{17, -140, 2, 311.9, 0.5949},
		{-1, 0, 6, 0, 4.1244},
	} {
		if got := travel.TideHeight(cal, c.site, c.lon, c.rng, c.time); math.Abs(got-c.want) > 0.0006 {
			t.Errorf("site %d at %v: %.4f m, want %.4f", c.site, c.time, got, c.want)
		}
	}
	at, m, ok := travel.NextHighWater(cal, 3, 12.5, 4.2, 10.25)
	if !ok || math.Abs(at-10.6919) > 0.002 || math.Abs(m-4.1315) > 0.002 {
		t.Errorf("next high water at %.4f, %.4f m, %v", at, m, ok)
	}
	if _, _, ok := travel.NextHighWater(cal, 3, 12.5, 0, 10.25); ok {
		t.Error("a harbour without a tide has a high water")
	}
}
