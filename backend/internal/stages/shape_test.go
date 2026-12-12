package stages_test

import (
	"math"
	"testing"

	"planet/internal/grid"
	"planet/internal/stages/stagetest"
	"planet/internal/stages/surface"
	"planet/internal/world"
)

// landAndSea counts what a sea level leaves: the continents, the smaller
// pieces of land, and the seas that are not part of the largest.
func landAndSea(sl *world.SeaLevel, radiusKm float64) (continents, islands, seas int) {
	g := grid.Get(sl.Level)
	seen := make([]bool, g.N)
	largest := 0.0
	var waters []float64
	for c := 0; c < g.N; c++ {
		if seen[c] {
			continue
		}
		kind := sl.Ocean[c]
		cells := []int32{int32(c)}
		seen[c] = true
		km2 := 0.0
		for k := 0; k < len(cells); k++ {
			km2 += float64(g.Area[cells[k]]) * radiusKm * radiusKm
			for _, nb := range g.Neighbors(int(cells[k])) {
				if !seen[nb] && sl.Ocean[nb] == kind {
					seen[nb] = true
					cells = append(cells, nb)
				}
			}
		}
		switch {
		case kind != 0:
			waters = append(waters, km2)
			largest = math.Max(largest, km2)
		case km2 >= surface.ContinentKm2:
			continents++
		default:
			islands++
		}
	}
	for _, w := range waters {
		if w < largest {
			seas++
		}
	}
	return continents, islands, seas
}

// A world whose settings ask for no shaping is drawn from the drift as it is.
func TestTheContinentsAreLeftAloneByDefault(t *testing.T) {
	out := stagetest.Run(t, stagetest.Small(), "surface")
	if sh := out["surface"].(*world.Surface).Shape; sh != nil {
		t.Fatalf("the default world is shaped: %+v", *sh)
	}
}

// The Continents setting is met: more than the drift left by seaways, fewer
// by isthmuses, and the land % still holds.
func TestTheContinentCountIsMet(t *testing.T) {
	for _, seed := range []string{"terra", "vesper"} {
		for _, want := range []int{2, 5} {
			p := stagetest.Small()
			p.Seed, p.Continents = seed, want
			out := stagetest.Run(t, p, "sealevel")
			sl := out["sealevel"].(*world.SeaLevel)
			got, _, _ := landAndSea(sl, p.RadiusKm())
			sh := out["surface"].(*world.Surface).Shape
			if sh == nil {
				t.Fatalf("%s: no shaping with %d continents asked for", seed, want)
			}
			if got != want || sh.Continents != want {
				t.Errorf("%s: %d continents asked for, %d on the map, %d counted by the shaping (%+v)", seed, want, got, sh.Continents, *sh)
			}
			if sh.Parted+sh.Joined+sh.Drowned > 12 {
				t.Errorf("%s: %d continents took %+v", seed, want, *sh)
			}
			if math.Abs(100*sl.LandFrac-p.LandPct) > 1 {
				t.Errorf("%s: %d continents left %.1f%% land of %.0f%%", seed, want, 100*sl.LandFrac, p.LandPct)
			}
		}
	}
}

// Inland seas, island chains and broken-up lowlands each show on the map.
func TestSeasIslandsAndFragments(t *testing.T) {
	p := stagetest.Small()
	plain := stagetest.Run(t, p, "sealevel")["sealevel"].(*world.SeaLevel)
	_, islands, seas := landAndSea(plain, p.RadiusKm())

	q := p
	q.InlandSeas = 2
	out := stagetest.Run(t, q, "sealevel")
	_, _, got := landAndSea(out["sealevel"].(*world.SeaLevel), p.RadiusKm())
	if sh := out["surface"].(*world.Surface).Shape; sh == nil || sh.InlandSeas != 2 || got < seas+1 {
		t.Errorf("two inland seas asked for: %+v, %d seas beside the ocean where there were %d", sh, got, seas)
	}

	q = p
	q.Archipelagos = 4
	out = stagetest.Run(t, q, "sealevel")
	_, got, _ = landAndSea(out["sealevel"].(*world.SeaLevel), p.RadiusKm())
	if sh := out["surface"].(*world.Surface).Shape; sh == nil || sh.Archipelagos < 3 || got < islands+8 {
		t.Errorf("four archipelagos asked for: %+v, %d islands where there were %d", sh, got, islands)
	}

	q = p
	q.Fragmentation = 0.8
	out = stagetest.Run(t, q, "sealevel")
	sl := out["sealevel"].(*world.SeaLevel)
	_, got, _ = landAndSea(sl, p.RadiusKm())
	if sh := out["surface"].(*world.Surface).Shape; sh == nil || sh.Sunk == 0 || got <= islands {
		t.Errorf("fragmentation: %+v, %d islands where there were %d", sh, got, islands)
	}
	if math.Abs(100*sl.LandFrac-p.LandPct) > 1 {
		t.Errorf("fragmentation left %.1f%% land of %.0f%%", 100*sl.LandFrac, p.LandPct)
	}
}

// The supercontinent cycle takes the world at the moment asked for: when
// the continents lay most scattered, or gathered again after that, and the
// timeline ends there.
func TestTheCycleTakesItsMoment(t *testing.T) {
	p := stagetest.Small()
	p.DriftSteps, p.SnapshotInterval = 250, 10
	var at [3]*world.Drift
	for phase := range at {
		q := p
		q.CyclePhase = phase
		at[phase] = stagetest.Run(t, q, "drift")["drift"].(*world.Drift)
		d := at[phase]
		if last := d.Frames[len(d.Frames)-1]; last.Myr != d.Stats.TotalMyr {
			t.Errorf("phase %d: the timeline ends at %.0f Myr, the world at %.0f", phase, last.Myr, d.Stats.TotalMyr)
		}
	}
	end, apart, again := at[0].Stats, at[1].Stats, at[2].Stats
	if end.TotalMyr != 500 {
		t.Fatalf("the drift ran %.0f Myr", end.TotalMyr)
	}
	if apart.Gathered > end.Gathered || apart.Gathered > again.Gathered || apart.TotalMyr >= end.TotalMyr {
		t.Errorf("most scattered at %.0f Myr (%.3f); the end %.3f, gathered again %.3f", apart.TotalMyr, apart.Gathered, end.Gathered, again.Gathered)
	}
	if again.TotalMyr <= apart.TotalMyr || len(at[1].Frames) >= len(at[0].Frames) {
		t.Errorf("gathered again at %.0f Myr, scattered at %.0f; %d frames of %d", again.TotalMyr, apart.TotalMyr, len(at[1].Frames), len(at[0].Frames))
	}
}
