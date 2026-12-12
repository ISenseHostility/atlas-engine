package wildlife_test

import (
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/stages/stagetest"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// The beasts people will not live beside are gone from around the towns
// and from the most crowded land, and nothing else is.
func TestBeastsAreHuntedOutNearTheTowns(t *testing.T) {
	b, in := bestiaryOf(t)
	co := in.Countries
	if len(b.Tame) != len(co.Country) {
		t.Fatalf("%d cells marked of %d", len(b.Tame), len(co.Country))
	}
	tame, land := 0, 0
	for c, id := range co.Country {
		if id == world.CountryWater {
			if b.Tame[c] {
				t.Fatalf("water cell %d is hunted out", c)
			}
			continue
		}
		land++
		if !b.Tame[c] {
			continue
		}
		tame++
		for _, sp := range b.At(int32(c)) {
			if sp.Hunted {
				t.Fatalf("the %s still lives in the cleared country of cell %d", sp.Common, c)
			}
		}
		for _, sp := range b.Gone(int32(c)) {
			if !sp.Hunted || sp.Monster || sp.Plant || sp.Danger < 1 {
				t.Fatalf("the %s is hunted out: %+v", sp.Common, *sp)
			}
		}
	}
	if tame == 0 || tame > land/2 {
		t.Fatalf("%d of %d land cells are cleared of game", tame, land)
	}
	for _, c := range co.Table {
		if c.CapitalPopulation >= 20000 && !b.Tame[c.Capital] {
			t.Errorf("%s, of %v people, has the wild at its gates", c.CapitalName, c.CapitalPopulation)
		}
	}
	hunted, shrunk, gone := 0, 0, 0
	for i := range b.Species {
		sp := &b.Species[i]
		if sp.Hunted {
			hunted++
		}
		if sp.HuntedPct > 0 {
			shrunk++
			if !sp.Hunted || sp.HuntedPct > 100 {
				t.Errorf("the %s lost %d%% of its range: %+v", sp.Common, sp.HuntedPct, *sp)
			}
		}
		for _, id := range sp.GoneFrom {
			gone++
			for _, still := range sp.Countries {
				if still == id && sp.HuntedPct < 95 {
					// Gone means nearly gone: a corner may be left.
					continue
				}
			}
			if id < 1 || id > len(co.Table) {
				t.Errorf("the %s is gone from country %d", sp.Common, id)
			}
		}
	}
	if hunted == 0 || shrunk == 0 {
		t.Fatalf("%d kinds are hunted, %d have lost ground, %d are gone from a country", hunted, shrunk, gone)
	}
}

// Every people keeps herds and sows crops; what the homeland of a family
// tamed its branches keep under the old name where their land suits it.
func TestHerdsAndCropsGoWithThePeoples(t *testing.T) {
	b, in := bestiaryOf(t)
	co := in.Countries
	if len(b.Stock) < 5 {
		t.Fatalf("%d herds and crops in the world", len(b.Stock))
	}
	names := map[string]bool{}
	for i := range b.Species {
		names[b.Species[i].Name] = true
	}
	carried := 0
	for i := range b.Stock {
		s := &b.Stock[i]
		if s.ID != len(b.Species)+i+1 || !s.Domestic || s.Name == "" || s.Common == "" || s.Use == "" || s.Habitat == "" || len(s.Kept) == 0 {
			t.Fatalf("a herd or crop is not whole: %+v", *s)
		}
		if (s.Kind != wildlife.KindHerd && s.Kind != wildlife.KindCrop) || s.Plant != (s.Kind == wildlife.KindCrop) || s.Danger != 0 || s.Monster {
			t.Errorf("%s is a %s: %+v", s.Common, s.Kind, *s)
		}
		if names[s.Name] {
			t.Errorf("the name %q is there twice", s.Name)
		}
		names[s.Name] = true
		if s.Kept[0] != s.Culture && s.Culture != 0 {
			t.Errorf("%s was tamed by culture %d and is first kept by %d", s.Common, s.Culture, s.Kept[0])
		}
		for k := 1; k < len(s.Kept); k++ {
			carried++
			// It came down from the people it branched from.
			from := co.Cultures[s.Kept[k]-1].Parent
			found := false
			for _, earlier := range s.Kept[:k] {
				found = found || earlier == from
			}
			if !found {
				t.Errorf("%s reached culture %d, whose parent %d does not keep it", s.Common, s.Kept[k], from)
			}
		}
		if line := s.StockLine(func(id int) string {
			if id >= 1 && id <= len(co.Cultures) {
				return co.Cultures[id-1].Name
			}
			return ""
		}); !strings.Contains(line, s.Common[1:]) || !strings.HasSuffix(line, ".") {
			t.Errorf("the line of %s: %q", s.Common, line)
		}
	}
	branched := 0
	for _, c := range co.Cultures {
		keeps := b.Keeps(c.ID)
		herds, crops := 0, 0
		for _, s := range keeps {
			if s.Plant {
				crops++
			} else {
				herds++
			}
		}
		if c.Speakers > 0 && herds+crops == 0 {
			t.Errorf("the %s keep nothing", c.Name)
		}
		if c.Parent != 0 {
			branched++
		}
	}
	if branched > 0 && carried == 0 {
		t.Errorf("%d cultures branched from another and none took a herd or a crop along", branched)
	}
	for _, c := range co.Table {
		if got, want := len(b.StockOf(c.ID)), len(b.Keeps(c.Culture)); got != want {
			t.Errorf("%s keeps %d and its people %d", c.Name, got, want)
		}
		// On the capital's own ground: no more than the people keep, and nothing in the sea.
		if at := b.StockAt(c.Capital, b.Habitat[c.Capital]); len(at) > len(b.Keeps(int(co.Culture[c.Capital]))) {
			t.Errorf("%d kinds of stock at %s", len(at), c.CapitalName)
		}
	}
	for c, id := range co.Country {
		if id == world.CountryWater && len(b.StockAt(int32(c), b.Habitat[c])) != 0 {
			t.Fatalf("stock kept on the water of cell %d", c)
		}
	}
	// The same world keeps the same.
	again := wildlife.Build(in)
	if len(again.Stock) != len(b.Stock) || again.Stock[0].Name != b.Stock[0].Name || again.Stock[len(again.Stock)-1].Common != b.Stock[len(b.Stock)-1].Common {
		t.Error("the same world keeps other herds the second time")
	}
}

// The ground of a region is finer than the world's: a habitat the cell is
// not has the realm's kinds for it.
func TestFinerGroundHasItsOwnKinds(t *testing.T) {
	b, in := bestiaryOf(t)
	finer := 0
	for c, id := range in.Countries.Country {
		if id == world.CountryWater || b.Tame[c] {
			continue
		}
		own := b.At(int32(c))
		for hab := uint8(1); hab < uint8(len(wildlife.Habitats)); hab++ {
			if wildlife.Habitats[hab].Sea || hab == b.Habitat[c] {
				continue
			}
			got := b.In(int32(c), hab)
			if len(got) == 0 && len(own) > 0 {
				t.Fatalf("cell %d has nothing on %s", c, wildlife.Habitats[hab].Name)
			}
			if len(got) > 0 && got[0].Habitat == wildlife.Habitats[hab].Key {
				finer++
			}
		}
		if finer > 50 {
			break
		}
	}
	if finer == 0 {
		t.Fatal("no cell has kinds of another habitat of its realm")
	}
	if wildlife.HabitatFor("Temperate forest", false, 10) != wildlife.HabForest || wildlife.HabitatKey(wildlife.HabAlpine) != "alpine" {
		t.Error("the habitat of a biome by its name")
	}
}

// The worst of the monsters have lairs, apart from one another, in their
// own country, and a tale to each; a world without monsters has none.
func TestMonstersHaveLairs(t *testing.T) {
	_, in := bestiaryOf(t)
	if plain := wildlife.Build(in); len(plain.Lairs) != 0 {
		t.Fatalf("%d lairs in a world without monsters", len(plain.Lairs))
	}
	in.Monsters = true
	p := stagetest.Small()
	in.History = stagetest.Run(t, p, "history")["history"].(*world.History)
	b := wildlife.Build(in)
	if len(b.Lairs) < 3 || len(b.Lairs) > 48 {
		t.Fatalf("%d lairs", len(b.Lairs))
	}
	g := grid.Get(b.Level)
	names := map[string]bool{}
	ruins := 0
	for i, l := range b.Lairs {
		if l.ID != i+1 || l.Name == "" || l.Tale == "" || !strings.HasPrefix(l.Title, "the ") || !strings.HasSuffix(l.Title, " of "+l.Name) {
			t.Fatalf("a lair is not whole: %+v", l)
		}
		if names[l.Name] {
			t.Errorf("two lairs are called %s", l.Name)
		}
		names[l.Name] = true
		sp := b.Species[l.Species-1]
		if !sp.Monster || sp.Danger < 2 || sp.Common != l.Monster || l.Danger != sp.Danger {
			t.Errorf("%s is the lair of %+v", l.Name, sp)
		}
		if in.Countries.Country[l.Cell] == world.CountryWater {
			t.Errorf("%s lies in the water", l.Name)
		}
		lives := false
		for _, here := range b.At(l.Cell) {
			lives = lives || here.ID == l.Species
		}
		if !lives {
			t.Errorf("the %s does not live where %s is", l.Monster, l.Name)
		}
		if !strings.Contains(l.Tale, l.Monster) {
			t.Errorf("the tale of %s does not name the %s: %q", l.Name, l.Monster, l.Tale)
		}
		if l.Ruin != "" {
			ruins++
			if !strings.Contains(l.Tale, l.Ruin) {
				t.Errorf("the tale of %s does not name the town: %q", l.Name, l.Tale)
			}
		}
		for _, o := range b.Lairs[:i] {
			if km := geo.Dist(g.Pos[l.Cell], g.Pos[o.Cell]) * in.Countries.RadiusKm; km < 250 {
				t.Errorf("%s and %s are %v km apart", l.Name, o.Name, km)
			}
		}
		if near := b.LairsNear(g.Pos[l.Cell], 0.001); len(near) == 0 || near[0].ID != l.ID {
			t.Errorf("%s is not found where it is", l.Name)
		}
	}
	if len(in.History.Lost) > 10 && ruins == 0 {
		t.Errorf("%d towns were lost and no monster lairs in one", len(in.History.Lost))
	}
	again := wildlife.Build(in)
	if len(again.Lairs) != len(b.Lairs) || again.Lairs[0] != b.Lairs[0] {
		t.Error("the same world has other lairs the second time")
	}
}
