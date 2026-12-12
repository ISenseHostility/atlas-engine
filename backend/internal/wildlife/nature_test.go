package wildlife_test

import (
	"strings"
	"testing"

	"planet/internal/wildlife"
)

// Kinds made for the world come after all the others, which stay as they
// were; each is of a shape no list has, and has a biology of its own.
func TestStrangeKindsAreAddedLast(t *testing.T) {
	plain, in := bestiaryOf(t)
	in.Strange = 1
	b := wildlife.Build(in)
	if len(b.Species) <= len(plain.Species) {
		t.Fatalf("%d kinds with strange life, %d without", len(b.Species), len(plain.Species))
	}
	for i := range plain.Species {
		if b.Species[i].Common != plain.Species[i].Common || b.Species[i].Name != plain.Species[i].Name || b.Species[i].Strange {
			t.Fatalf("kind %d changed: %s (%s) was %s (%s)", i+1, b.Species[i].Common, b.Species[i].Name, plain.Species[i].Common, plain.Species[i].Name)
		}
	}
	forms, bodies := map[string]bool{}, map[string]bool{}
	for i := len(plain.Species); i < len(b.Species); i++ {
		sp := &b.Species[i]
		if !sp.Strange || sp.Form == "" || sp.Name == "" || len(sp.Realms) == 0 {
			t.Errorf("a made kind is not whole: %+v", sp)
		}
		bio := b.Biology(sp)
		if !strings.Contains(bio.Body, "What marks it") || bio.MassKg <= 0 || bio.Diet == "" || bio.Breeding == "" || bio.LifespanYears <= 0 {
			t.Errorf("the %s has no biology of its own: %+v", sp.Common, bio)
		}
		forms[sp.Form], bodies[bio.Body] = true, true
	}
	if len(forms) < 8 || len(bodies) < 8 {
		t.Errorf("%d made forms, %d bodies", len(forms), len(bodies))
	}
	sp := &b.Species[len(b.Species)-1]
	bio := b.Biology(sp)
	t.Logf("%d made kinds of %d forms; the %s (%s): %s %s %s %s %s %.0f kg, %.0f years, %v", len(b.Species)-len(plain.Species), len(forms), sp.Common, sp.Name, bio.Body, bio.Colour, bio.Diet, bio.Behaviour, bio.Breeding, bio.MassKg, bio.LifespanYears, bio.Adaptations)
}

// Every kind has a biology that is whole; the heavy outlive the light of
// their sort; hunters weigh in a world's food web as hunters.
func TestEveryKindIsALivingThing(t *testing.T) {
	b, in := bestiaryOf(t)
	n := wildlife.Study(b, in.Seed, in.History)
	if len(n.Bio) != len(b.Species)+len(b.Stock) {
		t.Fatalf("%d biologies for %d kinds", len(n.Bio), len(b.Species)+len(b.Stock))
	}
	guilds := map[string]int{}
	for i := range b.Species {
		sp := &b.Species[i]
		bio := n.BioOf(sp.ID)
		guilds[bio.Guild]++
		if bio.Body == "" || bio.Colour == "" || bio.Diet == "" || bio.Behaviour == "" || bio.Breeding == "" || bio.Senses == "" || bio.MassKg <= 0 || bio.LifespanYears <= 0 || len(bio.Adaptations) == 0 {
			t.Errorf("the %s is not whole: %+v", sp.Common, bio)
		}
		if sp.Plant != (bio.Guild == wildlife.GuildPlant) {
			t.Errorf("the %s is a %s", sp.Common, bio.Guild)
		}
	}
	if len(guilds) < 8 {
		t.Errorf("too few ways of making a living: %v", guilds)
	}

	// Descent: every wild kind that is no monster is in one clade.
	in1 := map[int]int{}
	multi := 0
	for _, c := range n.Clades {
		if c.AgeMyr <= 0 || c.Text == "" || len(c.Members) == 0 {
			t.Errorf("a clade is not whole: %+v", c)
		}
		if len(c.Realms) > 1 {
			multi++
		}
		for _, id := range c.Members {
			in1[id]++
			if n.Species(id).FormOf() != c.Form {
				t.Errorf("the %s is among the %s", n.Species(id).Common, c.Form)
			}
		}
	}
	for i := range b.Species {
		if sp := &b.Species[i]; !sp.Monster && in1[sp.ID] != 1 {
			t.Errorf("the %s is in %d clades", sp.Common, in1[sp.ID])
		}
	}

	// The web: a hunter eats animals, a grazer plants, and nothing eats itself.
	kinds := map[string]int{}
	for _, l := range n.Links {
		kinds[l.Kind]++
		a, c := n.Species(l.A), n.Species(l.B)
		if a == nil || c == nil || l.A == l.B {
			t.Fatalf("a tie to nothing: %+v", l)
		}
		switch l.Kind {
		case wildlife.LinkPredation:
			if c.Plant || a.Plant {
				t.Errorf("the %s hunts the %s", a.Common, c.Common)
			}
		case wildlife.LinkGrazing:
			if !c.Plant || a.Plant {
				t.Errorf("the %s grazes the %s", a.Common, c.Common)
			}
		}
		shared := false
		for _, ra := range a.Realms {
			for _, rc := range c.Realms {
				shared = shared || ra == rc
			}
		}
		if !shared {
			t.Errorf("the %s and the %s are tied and share no realm", a.Common, c.Common)
		}
	}
	for _, id := range n.Apex {
		for _, l := range n.LinksOf(id) {
			if l.Kind == wildlife.LinkPredation && l.B == id {
				t.Errorf("the %s is at the top and is hunted", n.Species(id).Common)
			}
		}
	}
	if kinds[wildlife.LinkPredation] == 0 || kinds[wildlife.LinkGrazing] == 0 || kinds[wildlife.LinkCompetition] == 0 || kinds[wildlife.LinkSymbiosis] == 0 || len(n.Apex) == 0 {
		t.Errorf("the web is thin: %v, %d at the top", kinds, len(n.Apex))
	}
	if len(n.Subspecies) == 0 || len(n.Migrations) == 0 || len(n.Extinctions) < 2 {
		t.Errorf("%d races, %d journeys, %d dyings", len(n.Subspecies), len(n.Migrations), len(n.Extinctions))
	}
	t.Logf("guilds %v", guilds)
	t.Logf("%d clades (%d across realms), %d races, %d journeys, %d dyings, links %v, %d at the top", len(n.Clades), multi, len(n.Subspecies), len(n.Migrations), len(n.Extinctions), kinds, len(n.Apex))
	for _, c := range n.Clades {
		if len(c.Realms) > 1 {
			t.Log(c.Text)
			break
		}
	}
	t.Log(n.Subspecies[0].Name, ": ", n.Subspecies[0].Differs)
	t.Log(n.Migrations[0].Text)
	for _, e := range n.Extinctions[:min(4, len(n.Extinctions))] {
		t.Log(e.Text)
	}
	sp := n.Species(n.Apex[0])
	bio := n.BioOf(sp.ID)
	t.Logf("the %s: %s %s %s %s %s %s %v", sp.Common, bio.Body, bio.Colour, bio.Diet, bio.Behaviour, bio.Breeding, bio.Senses, bio.Adaptations)
}

// What lives in the water senses the world as a thing of the water does.
func TestFishDoNotHuntBySnow(t *testing.T) {
	plain, in := bestiaryOf(t)
	in.Strange = 1
	b := wildlife.Build(in)
	if len(b.Species) <= len(plain.Species) {
		t.Fatal("no strange life to look at")
	}
	n := wildlife.Study(b, in.Seed, in.History)
	fish := 0
	for i := range b.Species {
		sp := &b.Species[i]
		if sp.Kind != wildlife.KindFish {
			continue
		}
		fish++
		if s := n.BioOf(sp.ID).Senses; strings.Contains(s, "snow") || strings.Contains(s, "leap") || strings.Contains(s, "whiskers") {
			t.Errorf("the %s, a thing of the water: %q", sp.Common, s)
		}
	}
	if fish == 0 {
		t.Fatal("the world has no fish")
	}
}
