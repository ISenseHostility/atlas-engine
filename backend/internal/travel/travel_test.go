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

// A journey knows the borders it crosses, the harbours it sails from and the
// nights along the way; told to keep out of a country it goes round it, or
// says it could not.
func TestJourneysCrossBordersAndSail(t *testing.T) {
	w := worldOf(t)
	all := stagetest.Run(t, stagetest.Small(), "chronicle")
	w.Chronicle = all["chronicle"].(*world.Chronicle)
	co := w.Countries
	n := countries.Sites(co)
	borders, sailings, related, tides, rounds := 0, 0, 0, 0, 0
	for from := 0; from < min(n, 40); from++ {
		to := (from*7 + 11) % n
		p, err := travel.Between(w, from, to)
		if err != nil {
			t.Fatal(err)
		}
		if !p.Found {
			continue
		}
		if p.Home != countries.SiteCountry(co, from) {
			t.Fatalf("%d to %d: home %d, the town lies in %d", from, to, p.Home, countries.SiteCountry(co, from))
		}
		// Borders: in order, each out of the country the last one led into, and never into the same one.
		last := p.Home
		marks := 0
		for _, m := range p.Marks {
			if m.Kind == travel.MarkBorder {
				marks++
			}
		}
		if marks != len(p.Borders) {
			t.Fatalf("%d to %d: %d borders, %d marked", from, to, len(p.Borders), marks)
		}
		for i, b := range p.Borders {
			if b.From != last || b.To == b.From || b.To < 1 || b.To > len(co.Table) || b.ToName != co.Table[b.To-1].Name || b.Km < 0 || b.Km > p.Km+0.5 {
				t.Fatalf("%d to %d: border %d is %+v after %d", from, to, i, b, last)
			}
			if i > 0 && b.Km < p.Borders[i-1].Km {
				t.Fatalf("%d to %d: borders out of order", from, to)
			}
			if b.To == p.Home && b.Relation != "" {
				t.Fatalf("%d to %d: home has a relation to itself: %+v", from, to, b)
			}
			if b.Relation != "" {
				related++
			}
			last = b.To
			borders++
		}
		if dest := countries.SiteCountry(co, to); dest != 0 && last != dest && len(p.Borders) > 0 {
			// The way may end a cell short of the far country on the samples; it must at least have left home when the two differ.
			if dest != p.Home && last == p.Home {
				t.Errorf("%d to %d: ends in country %d but no border leads out of %d", from, to, dest, p.Home)
			}
		}
		// Sailings: one for every stretch of sea, each from a harbour, later ones later.
		legs := 0
		for i, s := range p.Samples {
			if s.Sea && (i == 0 || !p.Samples[i-1].Sea) {
				legs++
			}
		}
		if (len(p.Sailings) > 0) != (p.SeaKm > 0) || len(p.Sailings) > legs+1 {
			t.Fatalf("%d to %d: %d sailings for %d stretches of sea, %v km", from, to, len(p.Sailings), legs, p.SeaKm)
		}
		for i, s := range p.Sailings {
			if s.Km < 0 || s.Km > p.Km || s.SeaKm <= 0 || s.FairDays < 0 || s.FairDays > p.FairDays+0.01 || len(s.Days) != 12 || s.RangeM < 0 || s.RangeM > world.TideMax {
				t.Fatalf("%d to %d: sailing %d is %+v of a journey of %v days", from, to, i, s, p.FairDays)
			}
			if i > 0 && (s.Km <= p.Sailings[i-1].Km || s.FairDays <= p.Sailings[i-1].FairDays) {
				t.Fatalf("%d to %d: sailing %d does not follow the one before", from, to, i)
			}
			for m, d := range s.Days {
				if d < s.FairDays-0.02 || d > p.Months[m].Days+0.06 {
					t.Fatalf("%d to %d: sailing %d in month %d after %v days; fair %v, the whole way %v", from, to, i, m, d, s.FairDays, p.Months[m].Days)
				}
			}
			if s.Site >= 0 && s.Port == "" {
				t.Fatalf("%d to %d: the port of sailing %d has no name", from, to, i)
			}
			if s.RangeM > 0 {
				tides++
			}
			sailings++
		}
		// The nights: colder than the afternoons, the extremes outside the means.
		if !p.Nights {
			t.Fatalf("%d to %d: no nights", from, to)
		}
		for m, mo := range p.Months {
			if mo.NightC > mo.DayC || mo.ColdC > mo.NightC+0.06 || mo.HotC < mo.DayC-0.06 || mo.HotC > 70 || mo.ColdC < -90 {
				t.Fatalf("%d to %d: month %d: afternoons %v, nights %v, hottest %v, coldest %v", from, to, m, mo.DayC, mo.NightC, mo.HotC, mo.ColdC)
			}
		}
		// Round the first country crossed that is neither end's own.
		for _, b := range p.Borders {
			if b.To == p.Home || b.To == countries.SiteCountry(co, to) {
				continue
			}
			round := w
			round.Avoid = []int{b.To}
			q, err := travel.Between(round, from, to)
			if err != nil {
				t.Fatal(err)
			}
			if len(q.Avoided) != 1 || q.Avoided[0] != b.To {
				t.Fatalf("%d to %d: avoided %v, asked for %d", from, to, q.Avoided, b.To)
			}
			if q.Found {
				rounds++
				if q.Km < p.Km-1 {
					t.Fatalf("%d to %d: the way round %s is %v km, shorter than the straight way's %v", from, to, b.ToName, q.Km, p.Km)
				}
				for _, c := range q.Borders {
					if c.To == b.To {
						t.Fatalf("%d to %d: the way round %s still crosses into it at %v km", from, to, b.ToName, c.Km)
					}
				}
			}
			break
		}
	}
	if borders == 0 || sailings == 0 || related == 0 || tides == 0 || rounds == 0 {
		t.Fatalf("%d borders (%d with a relation), %d sailings (%d with a tide), %d ways round", borders, related, sailings, tides, rounds)
	}
	t.Logf("%d borders (%d with a relation), %d sailings (%d with a tide), %d ways round", borders, related, sailings, tides, rounds)
	// The ends' own countries are never avoided.
	p, _ := travel.Between(w, 0, 11%n)
	own := w
	own.Avoid = []int{countries.SiteCountry(co, 0), countries.SiteCountry(co, 11%n), 0, 999}
	q, err := travel.Between(own, 0, 11%n)
	if err != nil || q.Found != p.Found || q.Km != p.Km || len(q.Avoided) != 0 {
		t.Fatalf("avoiding the ends' own countries changed the way: %v km for %v, avoided %v, %v", q.Km, p.Km, q.Avoided, err)
	}
}
