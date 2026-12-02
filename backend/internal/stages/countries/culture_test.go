package countries

import (
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/world"
)

func TestCulturesShareOpenLand(t *testing.T) {
	l := flatLand()
	s := defaults()
	s.cultures = 6
	hearths := growCultures(l, s)
	if len(hearths) != 6 {
		t.Fatalf("want 6 hearths, got %d", len(hearths))
	}
	cells := make([]int, 7)
	for i, c := range l.culture {
		if c < 1 || c > 6 {
			t.Fatalf("cell %d of open land has culture %d", i, c)
		}
		cells[c]++
	}
	for k, c := range hearths {
		if l.culture[c] != uint8(k+1) {
			t.Fatalf("hearth %d lies in culture %d", k+1, l.culture[c])
		}
		if cells[k+1] < l.g.N/18 || cells[k+1] > l.g.N/2 {
			t.Fatalf("culture %d holds %d of %d cells: they should share the land roughly evenly", k+1, cells[k+1], l.g.N)
		}
	}
}

func TestARangePartsTwoCultures(t *testing.T) {
	l := flatLand()
	g := l.g
	east, west := cellAt(g, 1, 0, 0), cellAt(g, -1, 0, 0)
	l.score[east], l.score[west] = 1, 1 // the two hearths
	for i := 0; i < g.N; i++ {
		if x := g.Pos[i].X; x > 0.3 && x < 0.4 {
			l.height[i] = 6000
		}
	}
	s := defaults()
	s.cultures = 2
	if hearths := growCultures(l, s); len(hearths) != 2 {
		t.Fatalf("want 2 hearths, got %d", len(hearths))
	}
	// The west reaches the foot of the range before the east has crossed it.
	short := func(p geo.Vec3) bool { return p.X > 0.1 && p.X < 0.25 }
	if got := share(g, short, func(i int) bool { return l.culture[i] == l.culture[west] }); got < 0.95 {
		t.Fatalf("the land short of the range should be the western people's, but only %.0f%% is", 100*got)
	}
	if l.culture[east] == l.culture[west] {
		t.Fatal("both hearths ended up in one culture")
	}
}

func TestOnlyLandPeopleLiveOnHasACulture(t *testing.T) {
	l := seaBelt()
	g := l.g
	for i := 0; i < g.N; i++ {
		if g.Pos[i].Z > 0.8 {
			l.scored[i], l.score[i] = false, 0 // an ice cap
		}
	}
	s := defaults()
	s.cultures = 1
	growCultures(l, s)
	for i, c := range l.culture {
		want := uint8(1)
		switch {
		case l.water[i]:
			want = world.CultureWater
		case !l.scored[i]:
			want = world.CultureNone
		}
		// One people holds all of it, the far side of a sea too wide to cross included.
		if c != want {
			t.Fatalf("cell %d (water %v, scored %v) has culture %d, want %d", i, l.water[i], l.scored[i], c, want)
		}
	}
}

func TestCountriesSpeakTheCultureOfTheirCapital(t *testing.T) {
	l := seaBelt()
	s := defaults()
	s.count, s.cities, s.cultures, s.people = 20, 60, 4, 1e8
	out := buildWith(l, s, 5, testRand(7))
	if len(out.Cultures) != 4 || out.Stats.Cultures != 4 || len(out.Culture) != l.g.N {
		t.Fatalf("%d cultures, stats %d", len(out.Cultures), out.Stats.Cultures)
	}
	names := map[string]bool{}
	for _, n := range allNames(out) {
		names[n] = true
	}
	speakers := 0.0
	for k, c := range out.Cultures {
		if c.ID != k+1 || c.Name == "" || names[c.Name] || !(c.AreaKm2 > 0) || !(c.Speakers > 0) || out.Culture[c.Hearth] != uint8(c.ID) {
			t.Fatalf("culture %+v (name taken: %v)", c, names[c.Name])
		}
		names[c.Name] = true
		speakers += c.Speakers
	}
	if math.Abs(speakers-1e8) > 0.01e8 {
		t.Fatalf("the cultures count %.0f speakers among 1e8 people", speakers)
	}
	shared := map[int]int{}
	for _, c := range out.Table {
		if c.Culture != int(out.Culture[c.Capital]) || c.Culture < 1 {
			t.Fatalf("country %s speaks culture %d, its capital stands in %d", c.Name, c.Culture, out.Culture[c.Capital])
		}
		shared[c.Culture]++
	}
	if len(shared) < 2 || len(shared) > 4 {
		t.Fatalf("20 countries should spread over the 4 cultures, got %v", shared)
	}
}

func TestNoLandToLiveOnHasNoCultures(t *testing.T) {
	l := flatLand()
	for i := range l.score {
		l.score[i], l.scored[i] = 0, false
	}
	if hearths := growCultures(l, defaults()); hearths != nil {
		t.Fatalf("%d hearths on land nobody can live on", len(hearths))
	}
	out := build(l, defaults(), 5)
	if len(out.Cultures) != 0 || out.Culture[0] != world.CultureNone {
		t.Fatalf("%d cultures; cell 0 has culture %d", len(out.Cultures), out.Culture[0])
	}
}

func TestACountryKeepsToItsOwnCulture(t *testing.T) {
	l := flatLand()
	g := l.g
	// Two capitals at opposite ends; the eastern culture reaches well past the midline.
	caps := []capital{{cellAt(g, 1, 0, 0), 1}, {cellAt(g, -1, 0, 0), 1}}
	l.culture = make([]uint8, g.N)
	for i := range l.culture {
		l.culture[i] = 2
		if g.Pos[i].X > -0.3 {
			l.culture[i] = 1
		}
	}
	past := func(p geo.Vec3) bool { return p.X > -0.1 && p.X < -0.02 }
	s := defaults()
	s.heartland, s.culture = 0, 0
	owner := grow(l, s, caps, 5000)
	if got := share(g, past, func(i int) bool { return owner[i] == 1 }); got < 0.9 {
		t.Fatalf("with no culture barrier the border is the midline, but the west holds only %.0f%% of the land just past it", 100*got)
	}
	s.culture = 2
	owner = grow(l, s, caps, 5000)
	if got := share(g, past, func(i int) bool { return owner[i] == 0 }); got < 0.9 {
		t.Fatalf("the east should hold the land of its own culture past the midline, but holds %.0f%%", 100*got)
	}
}

func TestAStrongCapitalSpreadsFaster(t *testing.T) {
	l := flatLand()
	g := l.g
	caps := []capital{{cellAt(g, 1, 0, 0), 1}, {cellAt(g, -1, 0, 0), 0}}
	s := defaults()
	s.heartland = 1
	// No spacing, so no head start: only the pace differs.
	n := [2]int{}
	for _, o := range grow(l, s, caps, 0) {
		n[o]++
	}
	if n[0] < 3*n[1] || n[1] == 0 {
		t.Fatalf("the strong capital holds %d cells and the weak one %d: it should hold several times as many", n[0], n[1])
	}
	if p := pace(settings{}, caps[1]); p != 1 {
		t.Fatalf("with no heartland advantage every capital spreads at pace 1, got %v", p)
	}
}
