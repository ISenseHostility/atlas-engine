package travel_test

import (
	"math"
	"os"
	"testing"

	"planet/internal/stages/countries"
	"planet/internal/stages/stagetest"
	"planet/internal/travel"
	"planet/internal/world"
)

func worldOf(t *testing.T) travel.World {
	t.Helper()
	out := stagetest.Run(t, stagetest.Small(), "nature")
	stagetest.Run(t, stagetest.Small(), "countries")
	all := stagetest.Run(t, stagetest.Small(), "countries")
	return travel.World{Countries: all["countries"].(*world.Countries), Erosion: all["erosion"].(*world.Erosion),
		Climate: all["climate"].(*world.Climate), Biomes: all["biomes"].(*world.Biomes), Hydrology: all["hydrology"].(*world.Hydrology),
		Nature: out["nature"].(*world.Nature), RiverM3s: stagetest.Small().RiverThreshold}
}

func TestJourneysBetweenTowns(t *testing.T) {
	w := worldOf(t)
	co := w.Countries
	n := countries.Sites(co)
	if n < 10 {
		t.Fatalf("only %d towns", n)
	}
	found, seasons, sea, crossings, tops := 0, 0, 0, 0, 0
	for from := 0; from < min(n, 24); from++ {
		to := (from*7 + 11) % n
		p, err := travel.Between(w, from, to)
		if err != nil {
			t.Fatal(err)
		}
		route, _ := countries.FindRoute(co, from, to)
		if p.Found != (route.Found && route.Km > 0) {
			t.Fatalf("%d to %d: profile found %v, route found %v", from, to, p.Found, route.Found)
		}
		if !p.Found {
			continue
		}
		found++
		if math.Abs(p.Km-route.Km) > 0.5 || len(p.Samples) < 2 || len(p.Samples) > 2000 {
			t.Fatalf("%d to %d: %v km against the route's %v, %d samples", from, to, p.Km, route.Km, len(p.Samples))
		}
		last := p.Samples[len(p.Samples)-1]
		if p.Samples[0].Km != 0 || math.Abs(last.Km-route.Km) > 0.5 {
			t.Fatalf("%d to %d: samples run from %v to %v km of %v", from, to, p.Samples[0].Km, last.Km, route.Km)
		}
		climb, wet := 0.0, false
		for i, s := range p.Samples {
			if i > 0 && s.Km < p.Samples[i-1].Km {
				t.Fatalf("%d to %d: sample %d goes back", from, to, i)
			}
			if s.HeightM < 0 || s.HeightM > p.HighestM || (s.Sea && s.HeightM != 0) {
				t.Fatalf("%d to %d: sample %+v, highest %v", from, to, s, p.HighestM)
			}
			if i > 0 && s.HeightM > p.Samples[i-1].HeightM {
				climb += s.HeightM - p.Samples[i-1].HeightM
			}
			wet = wet || s.Sea
		}
		if math.Abs(climb-p.ClimbM) > 1 || wet != (route.SeaKm > 0) {
			t.Fatalf("%d to %d: climbs %v m, said %v; at sea %v, route %v km by sea", from, to, climb, p.ClimbM, wet, route.SeaKm)
		}
		if wet {
			sea++
		}
		// The marks: both ends, in order.
		if len(p.Marks) < 2 || p.Marks[0].Kind != travel.MarkTown || p.Marks[0].Km != 0 || p.Marks[len(p.Marks)-1].Kind != travel.MarkTown {
			t.Fatalf("%d to %d: marks %+v", from, to, p.Marks)
		}
		for i, m := range p.Marks {
			if i > 0 && m.Km < p.Marks[i-1].Km {
				t.Fatalf("%d to %d: marks out of order: %+v", from, to, p.Marks)
			}
			switch m.Kind {
			case travel.MarkRiver:
				crossings++
			case travel.MarkTop:
				tops++
				if m.HeightM != p.HighestM {
					t.Fatalf("%d to %d: the top is at %v m, the highest sample at %v", from, to, m.HeightM, p.HighestM)
				}
			}
		}
		// No weather beats fair weather, and the hills only slow a road.
		least := p.RoadKm/travel.RoadKmPerDay + p.SeaKm/travel.SeaKmPerDay
		if p.FairDays < 0.98*least-0.1 || len(p.Months) != 12 {
			t.Fatalf("%d to %d: %v days in fair weather, %v on the level, %d months", from, to, p.FairDays, least, len(p.Months))
		}
		for m, mo := range p.Months {
			if mo.Days < p.FairDays-0.11 || mo.Days < p.Months[p.Best].Days || mo.Days > p.Months[p.Worst].Days {
				t.Fatalf("%d to %d: month %d takes %v days; fair %v, best %v, worst %v", from, to, m, mo.Days, p.FairDays, p.Months[p.Best].Days, p.Months[p.Worst].Days)
			}
			if mo.Closed && mo.Note == "" {
				t.Fatalf("%d to %d: month %d is closed for no reason", from, to, m)
			}
		}
		if p.Months[p.Worst].Days > 1.1*p.Months[p.Best].Days {
			seasons++
		}
		if os.Getenv("TRAVEL_DUMP") != "" && from < 6 {
			t.Logf("%d to %d: %.0f km (%.0f sea), up %v m, top %v m, fair %v days, months %+v, marks %+v", from, to, p.Km, p.SeaKm, p.ClimbM, p.HighestM, p.FairDays, p.Months, p.Marks)
		}
	}
	if found < 8 || seasons == 0 || sea == 0 || crossings == 0 {
		t.Fatalf("%d journeys: %d turn with the seasons, %d go by sea, %d river crossings, %d tops", found, seasons, sea, crossings, tops)
	}
	// A town to itself is no journey, and a town that is not there is an error.
	if p, err := travel.Between(w, 3, 3); err != nil || p.Found {
		t.Fatalf("a town to itself: %+v, %v", p, err)
	}
	if _, err := travel.Between(w, 0, n+5); err == nil {
		t.Fatal("a journey to a town that is not there")
	}
	// Without a climate there are no months, but still a journey.
	bare := w
	bare.Climate, bare.Nature, bare.Hydrology, bare.Biomes = nil, nil, nil, nil
	if p, err := travel.Between(bare, 0, 11%n); err != nil || (p.Found && (p.Months != nil || p.FairDays <= 0)) {
		t.Fatalf("a journey without a climate: %+v, %v", p, err)
	}
}
