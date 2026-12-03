package countries

import (
	"bytes"
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
)

// halves gives the land with X above `line(p)` to country 1 and the rest to
// country 2, with their capitals at the two X poles.
func halves(l *land, line func(p geo.Vec3) float64) ([]capital, []uint8) {
	g := l.g
	ids := make([]uint8, g.N)
	for i, p := range g.Pos {
		ids[i] = 2
		if p.X > line(p) {
			ids[i] = 1
		}
	}
	return []capital{{cellAt(g, 1, 0, 0), 1}, {cellAt(g, -1, 0, 0), 1}}, ids
}

func straight(geo.Vec3) float64 { return 0 }

// borderSteps counts the pairs of neighbouring cells that lie in two countries.
func borderSteps(g *grid.Grid, ids []uint8) int {
	n := 0
	for i := 0; i < g.N; i++ {
		for _, j := range g.Neighbors(i) {
			if int(j) > i && ids[j] != ids[i] {
				n++
			}
		}
	}
	return n
}

func TestSettlingMovesABorderOntoTheCrest(t *testing.T) {
	l := flatLand()
	g := l.g
	crest := func(p geo.Vec3) bool { return p.X > 0.07 && p.X < 0.12 }
	for i := 0; i < g.N; i++ {
		if crest(g.Pos[i]) {
			l.height[i] = 3000
		}
	}
	caps, ids := halves(l, straight)
	s := defaults()
	s.settleKm = 3 * g.SpacingKm(geo.EarthRadiusKm)
	settle(l, s, caps, ids)
	// The plain between the old border and the range now belongs to the west.
	foot := func(p geo.Vec3) bool { return p.X > 0.005 && p.X < 0.06 }
	if got := share(g, foot, func(i int) bool { return ids[i] == 2 }); got < 0.95 {
		t.Fatalf("the border should have moved up to the crest, but the west holds only %.0f%% of the plain below it", 100*got)
	}
	if got := share(g, func(p geo.Vec3) bool { return p.X > 0.13 }, func(i int) bool { return ids[i] == 1 }); got != 1 {
		t.Fatalf("the east lost land beyond the crest: it holds %.0f%% there", 100*got)
	}
}

func TestSettlingIronsOutSmallKinksOnOpenGround(t *testing.T) {
	l := flatLand()
	g := l.g
	// A border with teeth: every few cells it jumps a cell and a half to the
	// other side of the midline. A long, gentle bend would stay as it is.
	teeth := func(p geo.Vec3) float64 { return math.Copysign(0.05, math.Sin(40*math.Atan2(p.Z, p.Y))) }
	caps, ids := halves(l, teeth)
	before := borderSteps(g, ids)
	s := defaults()
	s.settleKm = 4 * g.SpacingKm(geo.EarthRadiusKm)
	settle(l, s, caps, ids)
	after := borderSteps(g, ids)
	if float64(after) > 0.8*float64(before) {
		t.Fatalf("the border has %d steps after settling and had %d before: it should be clearly shorter", after, before)
	}
	n := [3]int{}
	for _, id := range ids {
		n[id]++
	}
	if math.Abs(float64(n[1]-n[2])) > 0.03*float64(g.N) {
		t.Fatalf("straightening should not hand land to one side: %d and %d cells", n[1], n[2])
	}
}

func TestSettlingFollowsTheEdgeOfACulture(t *testing.T) {
	l := flatLand()
	g := l.g
	l.culture = make([]uint8, g.N)
	for i, p := range g.Pos {
		l.culture[i] = 2
		if p.X > 0.07 {
			l.culture[i] = 1
		}
	}
	caps, ids := halves(l, straight)
	s := defaults()
	s.settleKm, s.culture = 3*g.SpacingKm(geo.EarthRadiusKm), 3
	settle(l, s, caps, ids)
	between := func(p geo.Vec3) bool { return p.X > 0.005 && p.X < 0.05 }
	if got := share(g, between, func(i int) bool { return ids[i] == 2 }); got < 0.95 {
		t.Fatalf("the border should run where the two cultures meet, but the west holds only %.0f%% of its own people's land", 100*got)
	}
}

func TestSettlingLeavesCapitalsAndCoastsAlone(t *testing.T) {
	l := seaBelt()
	g := l.g
	// The strait is the X = 0 circle, so split the eastern land in two instead.
	ids := make([]uint8, g.N)
	for i, p := range g.Pos {
		switch {
		case l.water[i]:
		case p.X < 0:
			ids[i] = 3
		case p.Y > 0:
			ids[i] = 1
		default:
			ids[i] = 2
		}
	}
	// Country 2's capital stands right on the border.
	seat := cellAt(g, 0.8, -0.01, 0.6)
	caps := []capital{{cellAt(g, 0.5, 0.8, 0), 1}, {seat, 1}, {cellAt(g, -1, 0, 0), 1}}
	if ids[seat] != 2 {
		t.Fatal("the test's capital is not in country 2")
	}
	before := append([]uint8(nil), ids...)
	s := defaults()
	s.settleKm = 3 * g.SpacingKm(geo.EarthRadiusKm)
	settle(l, s, caps, ids)
	if ids[seat] != 2 {
		t.Fatalf("the capital on the border changed hands: it is in country %d", ids[seat])
	}
	for i := range ids {
		if l.water[i] != (ids[i] == 0) {
			t.Fatalf("cell %d: water %v but id %d", i, l.water[i], ids[i])
		}
		// Country 3 has no land border: nothing of it may move.
		if (before[i] == 3) != (ids[i] == 3) {
			t.Fatalf("cell %d moved across the sea: %d became %d", i, before[i], ids[i])
		}
	}
	s.settleKm = 0
	same := append([]uint8(nil), before...)
	settle(l, s, caps, same)
	if !bytes.Equal(same, before) {
		t.Fatal("with natural borders at 0 nothing may move")
	}
}

func TestBarrierIsHighWhereBordersBelong(t *testing.T) {
	l := flatLand()
	g := l.g
	s := defaults()
	plain := cellAt(g, 0, 1, 0)
	base := barrier(l, s, plain)
	peak, river, waste := cellAt(g, 1, 0, 0), cellAt(g, 0, 0, 1), cellAt(g, 0, -1, 0)
	l.height[peak] = 4000
	l.discharge[river] = 20000
	l.score[waste] = 0
	for name, c := range map[string]int32{"a peak": peak, "a great river": river, "barren land": waste} {
		if b := barrier(l, s, c); b < base+1 {
			t.Fatalf("%s has barrier %.2f against %.2f on the plain", name, b, base)
		}
	}
}
