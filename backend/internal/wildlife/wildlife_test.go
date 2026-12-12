package wildlife_test

import (
	"sort"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
	"planet/internal/wildlife"
	"planet/internal/world"
)

func bestiaryOf(t *testing.T) (*wildlife.Bestiary, wildlife.Input) {
	t.Helper()
	p := stagetest.Small()
	out := stagetest.Run(t, p, "countries")
	in := wildlife.Input{Seed: p.MasterSeed(), Biomes: out["biomes"].(*world.Biomes), Erosion: out["erosion"].(*world.Erosion),
		Climate: out["climate"].(*world.Climate), Countries: out["countries"].(*world.Countries)}
	b := wildlife.Build(in)
	if b == nil {
		t.Fatal("no bestiary of a finished world")
	}
	return b, in
}

func TestEveryRealmHasItsOwnKinds(t *testing.T) {
	b, in := bestiaryOf(t)
	land := 0
	for _, r := range b.Realms {
		if r.Name == "" || r.AreaKm2 <= 0 {
			t.Errorf("realm %d is %q with %v km²", r.ID, r.Name, r.AreaKm2)
		}
		if !r.Sea {
			land++
			if r.Species < 6 {
				t.Errorf("%s has %d kinds", r.Name, r.Species)
			}
		}
	}
	if land < 2 || len(b.Realms) != land+2 {
		t.Fatalf("%d realms, %d of them land", len(b.Realms), land)
	}
	if len(b.Species) < 60 {
		t.Fatalf("%d kinds in the world", len(b.Species))
	}
	names, commons := map[string]bool{}, map[string]bool{}
	meant, beasts, plants, fierce := 0, 0, 0, 0
	for i := range b.Species {
		s := &b.Species[i]
		if s.ID != i+1 || s.Name == "" || s.Common == "" || s.Use == "" || s.Habitat == "" || len(s.Realms) == 0 || s.AreaKm2 <= 0 {
			t.Fatalf("a kind is not whole: %+v", *s)
		}
		if names[s.Name] || commons[s.Common] {
			t.Errorf("%s (%s) is there twice", s.Name, s.Common)
		}
		names[s.Name], commons[s.Common] = true, true
		if s.Name != strings.ToLower(s.Name) || strings.ContainsAny(s.Name, " 0123456789") {
			t.Errorf("the name %q is no word", s.Name)
		}
		if s.Meaning != "" {
			meant++
		}
		if s.Plant {
			plants++
		} else {
			beasts++
		}
		if s.Danger >= 2 {
			fierce++
		}
		if !strings.Contains(s.Meet(), s.Called()) {
			t.Errorf("%s is met as %q", s.Called(), s.Meet())
		}
		if line := s.Line(b.RealmName); !strings.Contains(line, s.Common) || strings.Contains(line, "%!") {
			t.Errorf("%s reads %q", s.Name, line)
		}
	}
	if meant < len(b.Species)/2 || plants < len(b.Species)/5 || beasts < len(b.Species)/3 || fierce == 0 {
		t.Errorf("of %d kinds %d have a name that says something, %d are plants, %d beasts, %d dangerous", len(b.Species), meant, plants, beasts, fierce)
	}
	// A name is of the people who live among the kind.
	for i := range b.Species {
		s := &b.Species[i]
		if len(in.Countries.Cultures) > 0 && (s.Culture < 1 || s.Culture > len(in.Countries.Cultures) || s.People != in.Countries.Cultures[s.Culture-1].Name) {
			t.Fatalf("%s is named by people %d, %q", s.Name, s.Culture, s.People)
		}
	}
	t.Logf("%d kinds in %d realms: %d beasts, %d plants, %d dangerous, %d with a name that says something", len(b.Species), len(b.Realms), beasts, plants, fierce, meant)
}

func TestKindsLiveWhereTheyBelong(t *testing.T) {
	b, in := bestiaryOf(t)
	hab := map[string]wildlife.Habitat{}
	for _, h := range wildlife.Habitats {
		hab[h.Key] = h
	}
	landWith, land, seaWith, sea := 0, 0, 0, 0
	for c := range b.Realm {
		ocean := in.Erosion.Ocean[c] != 0
		here := b.At(int32(c))
		if ocean {
			sea++
		} else {
			land++
		}
		if len(here) == 0 {
			continue
		}
		if ocean {
			seaWith++
		} else {
			landWith++
		}
		for _, s := range here {
			if hab[s.Habitat].Sea != ocean || int(b.Habitat[c]) != hab[s.Habitat].ID {
				t.Fatalf("%s of %s lives on a cell of habitat %d (sea %v)", s.Called(), s.Habitat, b.Habitat[c], ocean)
			}
			found := false
			for _, r := range s.Realms {
				found = found || r == int(b.Realm[c])
			}
			if !found {
				t.Fatalf("%s lives in realm %d, which it does not name", s.Called(), b.Realm[c])
			}
		}
	}
	if float64(landWith) < 0.8*float64(land) || float64(seaWith) < 0.9*float64(sea) {
		t.Errorf("kinds live on %d of %d land cells and %d of %d sea cells", landWith, land, seaWith, sea)
	}
	// Every country has beasts and plants of its own land, the widest first.
	for _, c := range in.Countries.Table {
		list := b.Of(c.ID)
		if len(list) < 3 {
			t.Errorf("%s has %d kinds", c.Name, len(list))
		}
	}
	// The same world, the same bestiary.
	again := wildlife.Build(in)
	if len(again.Species) != len(b.Species) {
		t.Fatalf("%d kinds, then %d", len(b.Species), len(again.Species))
	}
	for i := range b.Species {
		if again.Species[i].Name != b.Species[i].Name || again.Species[i].Common != b.Species[i].Common || again.Species[i].AreaKm2 != b.Species[i].AreaKm2 {
			t.Fatalf("kind %d is %s, then %s", i+1, b.Species[i].Called(), again.Species[i].Called())
		}
	}
	var sample []string
	for i := range b.Species {
		if i%9 == 0 {
			sample = append(sample, b.Species[i].Title()+": "+b.Species[i].Line(b.RealmName))
		}
	}
	sort.Strings(sample)
	t.Log("\n" + strings.Join(sample, "\n"))
}

// The monsters are drawn after the beasts and the plants: a world has the
// same of those with monsters and without.
func TestMonstersLeaveTheBeastsAlone(t *testing.T) {
	plain, in := bestiaryOf(t)
	in.Monsters = true
	b := wildlife.Build(in)
	if b == nil {
		t.Fatal("no bestiary with monsters")
	}
	for i := range plain.Species {
		was, is := plain.Species[i], b.Species[i]
		if is.Monster || was.ID != is.ID || was.Name != is.Name || was.Common != is.Common || was.Habitat != is.Habitat || len(was.Realms) != len(is.Realms) {
			t.Fatalf("with monsters kind %d is %s (%s), without %s (%s)", i+1, is.Name, is.Common, was.Name, was.Common)
		}
	}
	names := map[string]bool{}
	for i := range plain.Species {
		names[plain.Species[i].Name] = true
	}
	deadly, harmless, told := 0, 0, 0
	for i := len(plain.Species); i < len(b.Species); i++ {
		s := &b.Species[i]
		if !s.Monster || s.Plant || s.Kind != wildlife.KindMonster || s.Name == "" || s.Common == "" || s.AreaKm2 <= 0 || len(s.Realms) == 0 {
			t.Fatalf("a monster is not whole: %+v", *s)
		}
		if names[s.Name] {
			t.Errorf("%s (%s) has the name of another kind", s.Name, s.Common)
		}
		names[s.Name] = true
		if !strings.Contains(s.Meet(), s.Called()) {
			t.Errorf("%s is met so: %q", s.Common, s.Meet())
		}
		switch {
		case s.Danger >= 3:
			deadly++
		case s.Danger == 0:
			harmless++
		}
		if s.Told() != "" {
			told++
		}
	}
	monsters := len(b.Species) - len(plain.Species)
	if monsters < 40 || deadly == 0 || harmless == 0 || told < monsters/2 {
		t.Errorf("%d monsters: %d deadly, %d harmless, %d talked of", monsters, deadly, harmless, told)
	}
	// Every sort of country a realm has kinds for has a monster too.
	for cell, r := range b.Realm {
		if r == 0 || len(plain.At(int32(cell))) == 0 {
			continue
		}
		some := false
		for _, s := range b.At(int32(cell)) {
			some = some || s.Monster
		}
		if !some {
			t.Fatalf("no monster in the %s of %s", wildlife.Habitats[b.Habitat[cell]].Name, b.RealmName(int(r)))
		}
	}
	t.Logf("%d monsters beside %d beasts and plants: %d deadly, %d harmless, %d talked of", monsters, len(plain.Species), deadly, harmless, told)
}

// A richer world has more kinds to every sort of country, and a world asked
// for nothing has what a richness of one gives.
func TestARicherWorldHasMoreKinds(t *testing.T) {
	plain, in := bestiaryOf(t)
	in.Monsters = true
	one := wildlife.Build(in)
	in.Richness = 1
	same := wildlife.Build(in)
	if len(same.Species) != len(one.Species) {
		t.Fatalf("%d kinds at a richness of one, %d at none", len(same.Species), len(one.Species))
	}
	for i := range one.Species {
		if same.Species[i].Name != one.Species[i].Name || same.Species[i].Common != one.Species[i].Common {
			t.Fatalf("kind %d is %s at a richness of one, %s at none", i+1, same.Species[i].Called(), one.Species[i].Called())
		}
	}
	count := func(b *wildlife.Bestiary) (beasts, plants, monsters int) {
		for i := range b.Species {
			switch s := &b.Species[i]; {
			case s.Monster:
				monsters++
			case s.Plant:
				plants++
			default:
				beasts++
			}
		}
		return
	}
	b1, p1, m1 := count(one)
	last := len(one.Species)
	for _, rich := range []float64{0.5, 2, 4} {
		in.Richness = rich
		b := wildlife.Build(in)
		if b == nil {
			t.Fatalf("no bestiary at a richness of %g", rich)
		}
		names, commons := map[string]bool{}, map[string]bool{}
		for i := range b.Species {
			s := &b.Species[i]
			if s.Name == "" || s.Common == "" || names[s.Name] || commons[s.Common] {
				t.Fatalf("at a richness of %g kind %d is %q (%q), twice or not at all", rich, i+1, s.Name, s.Common)
			}
			names[s.Name], commons[s.Common] = true, true
		}
		beasts, plants, monsters := count(b)
		t.Logf("richness %g: %d beasts, %d plants, %d monsters", rich, beasts, plants, monsters)
		switch {
		case rich < 1:
			if len(b.Species) >= len(one.Species) || beasts == 0 || plants == 0 || monsters == 0 {
				t.Errorf("a poorer world has %d kinds, the plain one %d", len(b.Species), len(one.Species))
			}
		default:
			if len(b.Species) <= last || float64(beasts) < 1.4*float64(b1) || float64(plants) < 1.4*float64(p1) || float64(monsters) < 1.4*float64(m1) {
				t.Errorf("at a richness of %g: %d beasts, %d plants and %d monsters, of %d, %d and %d at one", rich, beasts, plants, monsters, b1, p1, m1)
			}
			last = len(b.Species)
			// No place has fewer kinds for it.
			for cell := range b.Realm {
				if was, is := len(one.At(int32(cell))), len(b.At(int32(cell))); is < was {
					t.Fatalf("cell %d has %d kinds at a richness of %g, %d at one", cell, is, rich, was)
				}
			}
		}
	}
	if len(plain.Species) != b1+p1 {
		t.Errorf("%d beasts and plants without monsters, %d with", len(plain.Species), b1+p1)
	}
}
