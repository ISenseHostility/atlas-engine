package region_test

import (
	"strings"
	"testing"

	"planet/internal/folk"
	"planet/internal/pipeline"
	"planet/internal/region"
	"planet/internal/stages/stagetest"
)

// fullWorld is a small world generated to its end: with its trade, its
// history, its faiths and the races of its peoples.
func fullWorld(t *testing.T) region.World {
	t.Helper()
	p := stagetest.Small()
	out := stagetest.Run(t, p, "trade")
	w, err := region.Assemble(p, func(stage string) pipeline.Output { return out[stage] })
	if err != nil {
		t.Fatal(err)
	}
	if w.History == nil || w.Faiths == nil || len(w.Races) != len(w.Countries.Cultures) {
		t.Fatalf("the world is not whole: history %v, faiths %v, %d races for %d cultures", w.History != nil, w.Faiths != nil, len(w.Races), len(w.Countries.Cultures))
	}
	return w
}

// Every town has inns, shops, a temple and people worth knowing, the same
// in a book as on its plan, and each house on the plan stands inside it.
func TestTownsHaveContents(t *testing.T) {
	w := fullWorld(t)
	books := region.NewTownBooks(w)
	ruled, faithful, plans := 0, 0, 0
	for site, c := range w.Countries.Table {
		book := books.Of(site)
		if book.Name != c.CapitalName || book.Country != c.Name {
			t.Fatalf("town %d is %s of %s in the book", site, book.Name, book.Country)
		}
		kinds := map[string]int{}
		names := map[string]bool{}
		for _, v := range book.Venues {
			kinds[v.Kind]++
			if v.Name == "" || v.What == "" || v.Note == "" || names[v.Name] {
				t.Fatalf("%s: venue %+v", book.Name, v)
			}
			names[v.Name] = true
			if v.Kind == region.VenueTemple && strings.Contains(v.Name, " of ") {
				faithful++
			}
		}
		if kinds[region.VenueInn] == 0 || kinds[region.VenueShop] < 2 || kinds[region.VenueTemple] == 0 {
			t.Fatalf("%s has %v", book.Name, kinds)
		}
		if len(book.Notables) < 2 {
			t.Fatalf("%s has %d people worth knowing", book.Name, len(book.Notables))
		}
		for _, p := range book.Notables {
			if p.Name == "" || p.Role == "" || p.Note == "" {
				t.Fatalf("%s: %+v", book.Name, p)
			}
			if strings.HasPrefix(p.Role, "ruler of ") {
				ruled++
			}
		}
		if again := books.Of(site); len(again.Venues) != len(book.Venues) || again.Venues[0] != book.Venues[0] || again.Notables[0] != book.Notables[0] {
			t.Fatalf("%s has other contents the second time", book.Name)
		}
		if plans >= 4 {
			continue
		}
		// The plan has the same, each house on it.
		r := build(t, w, region.Request{Lon: c.CapitalLon, Lat: c.CapitalLat, SizeKm: 300, Size: 256})
		for n, town := range r.Towns {
			if town.Name != c.CapitalName {
				continue
			}
			plan, ok := r.Plan(n)
			if !ok {
				t.Fatalf("%s has no plan", town.Name)
			}
			plans++
			if len(plan.Venues) != len(book.Venues) || len(plan.Notables) != len(book.Notables) {
				t.Fatalf("%s: %d venues on the plan and %d in the book", town.Name, len(plan.Venues), len(book.Venues))
			}
			for k, v := range plan.Venues {
				if v.Name != book.Venues[k].Name || v.Keeper != book.Venues[k].Keeper {
					t.Fatalf("%s: %s on the plan is %s in the book", town.Name, v.Name, book.Venues[k].Name)
				}
				if v.X <= 0 || v.Y <= 0 || v.X >= plan.SizeM || v.Y >= plan.SizeM {
					t.Fatalf("%s: %s stands at %v, %v on a plan of %v m", town.Name, v.Name, v.X, v.Y, plan.SizeM)
				}
			}
		}
	}
	if ruled == 0 || faithful == 0 || plans == 0 {
		t.Fatalf("%d capitals name their ruler, %d temples their faith, %d plans were read", ruled, faithful, plans)
	}
	if _, ok := region.TownBook(w, len(w.Countries.Table)+len(w.Countries.Cities)); ok {
		t.Error("a book of a town the world has not")
	}
}

// A people builds after its kind: the towns of the races that wall
// nothing are open, those of dwarves walled in stone, and each says so.
func TestTownsAreBuiltAfterTheirPeople(t *testing.T) {
	w := fullWorld(t)
	other := 0
	for _, race := range w.Races {
		if race != "human" {
			other++
		}
	}
	if other == 0 {
		t.Skip("this world has only humans")
	}
	seen := 0
	for _, c := range w.Countries.Table {
		if c.Culture < 1 || c.Culture > len(w.Races) || w.Races[c.Culture-1] == "human" || seen >= 5 {
			continue
		}
		race := w.Races[c.Culture-1]
		r := build(t, w, region.Request{Lon: c.CapitalLon, Lat: c.CapitalLat, SizeKm: 300, Size: 256})
		for n, town := range r.Towns {
			if town.Name != c.CapitalName {
				continue
			}
			plan, ok := r.Plan(n)
			if !ok {
				t.Fatalf("%s has no plan", town.Name)
			}
			if plan.Race == "" {
				// The capital stands on another people's ground.
				continue
			}
			seen++
			if !strings.Contains(plan.Note, " town") && !strings.Contains(plan.Note, " hold") {
				t.Errorf("%s does not say whose town it is: %q", town.Name, plan.Note)
			}
			switch race {
			case "elf", "halfling", "centaur", "birdfolk", "faun":
				if plan.Walls != "" {
					t.Errorf("%s of the %s has a wall of %s", town.Name, plan.Race, plan.Walls)
				}
			case "dwarf", "giant", "minotaur":
				if plan.Walls != region.WallStone {
					t.Errorf("%s of the %s has walls %q", town.Name, plan.Race, plan.Walls)
				}
			}
		}
	}
	if seen == 0 {
		t.Skip("no capital of another race lies on its own people's ground")
	}
}

// A people made for its world builds its towns too: after the manner of
// the people of the tales whose country is most like its own, under names
// of its own, and its towns say whose they are.
func TestTownsOfMadeRacesSayWhoseTheyAre(t *testing.T) {
	p := stagetest.Small()
	p.FantasyRaces, p.MadeRaces = 1, 1
	out := stagetest.Run(t, p, "trade")
	w, err := region.Assemble(p, func(stage string) pipeline.Output { return out[stage] })
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Races) != len(w.Countries.Cultures) {
		t.Fatalf("%d races for %d cultures", len(w.Races), len(w.Countries.Cultures))
	}
	made := 0
	for _, key := range w.Races {
		rc, ok := folk.RaceOf(key)
		if !ok {
			t.Fatalf("a culture is of no race: %q", key)
		}
		if key != folk.Human {
			if !rc.Made {
				t.Errorf("the %s are a people of the tales in a world with peoples of its own", rc.Plural)
			}
			made++
		}
	}
	if made == 0 {
		t.Fatal("a world with peoples of its own has only humans")
	}
	seen := 0
	for _, c := range w.Countries.Table {
		if c.Culture < 1 || c.Culture > len(w.Races) || w.Races[c.Culture-1] == folk.Human || seen >= 3 {
			continue
		}
		rc, _ := folk.RaceOf(w.Races[c.Culture-1])
		r := build(t, w, region.Request{Lon: c.CapitalLon, Lat: c.CapitalLat, SizeKm: 300, Size: 256})
		for n, town := range r.Towns {
			if town.Name != c.CapitalName {
				continue
			}
			plan, ok := r.Plan(n)
			if !ok {
				t.Fatalf("%s has no plan", town.Name)
			}
			if plan.Race == "" {
				continue
			}
			seen++
			if plan.Race != rc.Plural || !strings.Contains(plan.Note, "town of the "+rc.Plural) {
				t.Errorf("%s of the %s says it is of %q: %q", town.Name, rc.Plural, plan.Race, plan.Note)
			}
		}
	}
	if seen == 0 {
		t.Skip("no capital of a made race lies on its own people's ground")
	}
}
