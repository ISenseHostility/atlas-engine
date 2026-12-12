package folk_test

import (
	"strings"
	"testing"

	"planet/internal/folk"
	"planet/internal/stages/stagetest"
	"planet/internal/wildlife"
	"planet/internal/world"
)

func TestTheRacesAreWhole(t *testing.T) {
	all := folk.Races()
	if len(all) < 8 || all[0].Key != folk.Human {
		t.Fatalf("%d races, the first %q", len(all), all[0].Key)
	}
	keys := map[string]bool{}
	for _, r := range all {
		if r.Key == "" || keys[r.Key] || r.Name == "" || r.Plural == "" || r.Adjective == "" || r.Years <= 0 || r.Stature == "" || r.Homes == "" || r.Known == "" {
			t.Errorf("a race is not whole: %+v", r)
		}
		keys[r.Key] = true
		if got, ok := folk.RaceOf(r.Key); !ok || got.Name != r.Name {
			t.Errorf("%s is not found by its key", r.Key)
		}
		if line := r.Line(); !strings.HasSuffix(line, ".") || strings.Contains(line, "..") || r.Title()[:1] != strings.ToUpper(r.Plural[:1]) {
			t.Errorf("%s reads %q under %q", r.Key, line, r.Title())
		}
	}
	if _, ok := folk.RaceOf("nobody"); ok {
		t.Error("a race of no name is found")
	}
}

// A world's cultures are about half human, the others of several races,
// each in country that suits it, and the same every time.
func TestCulturesGetTheirRaces(t *testing.T) {
	p := stagetest.Small()
	p.CultureCount = 10
	out := stagetest.Run(t, p, "countries")
	co := out["countries"].(*world.Countries)
	b := wildlife.Build(wildlife.Input{Seed: p.MasterSeed(), Biomes: out["biomes"].(*world.Biomes), Erosion: out["erosion"].(*world.Erosion),
		Climate: out["climate"].(*world.Climate), Countries: co})
	if b == nil {
		t.Fatal("no bestiary of a finished world")
	}
	in := folk.Input{Seed: p.MasterSeed(), Countries: co, Habitat: b.Habitat}
	kin := folk.Assign(in)
	if len(kin) != len(co.Cultures) || len(kin) < 4 {
		t.Fatalf("%d peoples of %d cultures", len(kin), len(co.Cultures))
	}
	count := map[string]int{}
	for i, f := range kin {
		if f.Culture != co.Cultures[i].ID || f.Name != co.Cultures[i].Name {
			t.Errorf("people %d is %+v, the culture %s", i, f, co.Cultures[i].Name)
		}
		if _, ok := folk.RaceOf(f.Race); !ok {
			t.Errorf("%s are of no race: %q", f.Name, f.Race)
		}
		count[f.Race]++
	}
	humans := count[folk.Human]
	if humans == 0 || humans == len(kin) || len(count) < 3 {
		t.Errorf("%d of %d peoples are human, in %d races: %v", humans, len(kin), len(count), count)
	}
	if others := len(kin) - humans; others < len(kin)/3 || others > 2*len(kin)/3+1 {
		t.Errorf("%d of %d peoples are not human", others, len(kin))
	}
	again := folk.Assign(in)
	for i := range kin {
		if again[i] != kin[i] {
			t.Fatalf("%s are %s, then %s", kin[i].Name, kin[i].Race, again[i].Race)
		}
	}
	// Another seed, another sharing out.
	in.Seed++
	differs := false
	for i, f := range folk.Assign(in) {
		differs = differs || f.Race != kin[i].Race
	}
	if !differs {
		t.Error("the races do not turn on the seed")
	}
	for _, f := range folk.Humans(co) {
		if f.Race != folk.Human {
			t.Errorf("%s are %s in a world of humans", f.Name, f.Race)
		}
	}
	// Without the habitats there is nothing to go by.
	for _, f := range folk.Assign(folk.Input{Seed: p.MasterSeed(), Countries: co}) {
		if f.Race != folk.Human {
			t.Errorf("%s are %s with no land to read", f.Name, f.Race)
		}
	}
	t.Logf("%d peoples: %v", len(kin), count)
	for _, f := range kin {
		t.Logf("  %s: %s", f.Name, f.Race)
	}
}
