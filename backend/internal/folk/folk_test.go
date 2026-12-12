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

// A world can have peoples of its own: one to each kind of country, each a
// whole race with a body, senses, a diet, a way of breeding and what its
// country asked of it, the same every time and found by its key, and no two
// worlds have the same.
func TestMadeRacesAreOfTheirWorld(t *testing.T) {
	a, again, other := folk.Made(7), folk.Made(7), folk.Made(8)
	if len(a) < 8 || len(a) != len(again) {
		t.Fatalf("%d peoples made, then %d", len(a), len(again))
	}
	names, cradles, bodies := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, r := range a {
		if r.Key == "" || r.Name == "" || r.Plural == "" || r.Adjective == "" || r.Years < 25 || r.Years > 400 || r.Stature == "" || r.Homes == "" || r.Known == "" ||
			!r.Made || r.Cradle == "" || r.Senses == "" || r.Diet == "" || r.Breeding == "" || len(r.Adaptations) != 2 {
			t.Errorf("a made race is not whole: %+v", r)
		}
		if again[i].Line() != r.Line() || again[i].Key != r.Key {
			t.Errorf("%s is not the same twice", r.Name)
		}
		if names[r.Name] || cradles[r.Cradle] {
			t.Errorf("%s of %s is there twice", r.Name, r.Cradle)
		}
		names[r.Name], cradles[r.Cradle] = true, true
		bodies[strings.SplitN(r.Stature, ",", 2)[0]] = true
		if got, ok := folk.RaceOf(r.Key); !ok || got.Line() != r.Line() {
			t.Errorf("%s is not found by its key %q", r.Name, r.Key)
		}
		if _, ok := folk.RaceOf(r.Name); ok {
			t.Errorf("%s shares its name with a race of the tales", r.Name)
		}
		if line := r.Line(); !strings.HasSuffix(line, ".") || strings.Contains(line, "..") || strings.Contains(line, "  ") {
			t.Errorf("%s reads %q", r.Name, line)
		}
		if like, keep, temple := r.Town(); like == "" || keep == "" || temple == "" {
			t.Errorf("%s have no manner of town", r.Name)
		}
	}
	if len(bodies) < 4 {
		t.Errorf("the made races are built alike: %v", bodies)
	}
	same := 0
	for i := range a {
		if a[i].Line() == other[i].Line() {
			same++
		}
	}
	if same > 0 {
		t.Errorf("%d peoples are the same in two worlds", same)
	}
	for _, key := range []string{"kin", "kin7", "kin7-0", "kin7-99", "kin!-1"} {
		if _, ok := folk.RaceOf(key); ok {
			t.Errorf("%q is found as a race", key)
		}
	}
	for _, r := range a[:3] {
		t.Logf("%s: %s", r.Title(), r.Line())
	}
}

// With peoples of its own a world shares its cultures out as before, about
// half of them human, each of the others in the country its race arose in,
// and none of them is of the tales.
func TestCulturesGetMadeRaces(t *testing.T) {
	p := stagetest.Small()
	p.CultureCount = 10
	out := stagetest.Run(t, p, "countries")
	co := out["countries"].(*world.Countries)
	b := wildlife.Build(wildlife.Input{Seed: p.MasterSeed(), Biomes: out["biomes"].(*world.Biomes), Erosion: out["erosion"].(*world.Erosion),
		Climate: out["climate"].(*world.Climate), Countries: co})
	in := folk.Input{Seed: p.MasterSeed(), Countries: co, Habitat: b.Habitat, Made: true}
	kin := folk.Assign(in)
	humans, made := 0, map[string]bool{}
	for _, f := range kin {
		rc, ok := folk.RaceOf(f.Race)
		switch {
		case !ok:
			t.Errorf("%s are of no race: %q", f.Name, f.Race)
		case f.Race == folk.Human:
			humans++
		case !rc.Made:
			t.Errorf("%s are %s, a people of the tales", f.Name, rc.Plural)
		default:
			made[f.Race] = true
		}
	}
	if humans == 0 || humans == len(kin) || len(made) < 2 {
		t.Fatalf("%d of %d peoples are human, and the others of %d races", humans, len(kin), len(made))
	}
	among := folk.Among(kin)
	if len(among) != len(made)+1 || among[0].Key != folk.Human {
		t.Errorf("%d races among the peoples, the first %q, want the humans and %d more", len(among), among[0].Key, len(made))
	}
	bear := folk.Bearings(kin)
	for _, f := range kin {
		if b := bear[f.Culture]; b.Race != f.Race || b.War < 0.4 || b.War > 1.7 || b.Hold < 0.7 || b.Hold > 2.2 {
			t.Errorf("%s bear themselves %+v", f.Name, b)
		}
	}
	for _, m := range folk.Mix(co, kin) {
		for _, s := range m.Races {
			if _, ok := folk.RaceOf(s.Race); !ok {
				t.Errorf("country %d has people of no race: %q", m.Country, s.Race)
			}
		}
	}
	for _, f := range kin {
		if rc, _ := folk.RaceOf(f.Race); rc.Made {
			t.Logf("%s: %s, of %s", f.Name, rc.Plural, rc.Cradle)
		}
	}
}

// The peoples of many worlds can be asked for without the first being
// lost or changed: those kept are few, and a world's are made again the
// same when they have been let go.
func TestMadeRacesAreMadeAgainTheSame(t *testing.T) {
	first := folk.Made(1)
	for seed := uint64(2); seed < 400; seed++ {
		if len(folk.Made(seed)) != len(first) {
			t.Fatalf("world %d has other peoples than the first has", seed)
		}
	}
	again := folk.Made(1)
	for i := range first {
		if first[i].Key != again[i].Key || first[i].Line() != again[i].Line() {
			t.Errorf("%s came back as %s", first[i].Name, again[i].Name)
		}
		if got, ok := folk.RaceOf(first[i].Key); !ok || got.Line() != first[i].Line() {
			t.Errorf("%s is not found by its key after many worlds", first[i].Name)
		}
	}
}
