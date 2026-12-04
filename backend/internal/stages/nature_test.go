package stages_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"math"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/stages/nature"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func TestNatureHazardsAndEcosystems(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "nature")
	na := out["nature"].(*world.Nature)
	er := out["erosion"].(*world.Erosion)
	cl := out["climate"].(*world.Climate)
	hy := out["hydrology"].(*world.Hydrology)
	dr := out["drift"].(*world.Drift)
	g := grid.Get(er.Level)
	if na.Level != er.Level || len(na.Hazard) != g.N || len(na.Eco) != g.N {
		t.Fatalf("nature on the wrong grid")
	}
	sea := float64(er.SeaLevel)
	seen := map[uint8]int{}
	for i := range g.N {
		land := er.Ocean[i] == 0 && hy.Lake[i] == 0
		for k := world.HazardVolcano; k <= world.HazardFlood; k++ {
			v := na.Field(k)[i]
			if !(v >= 0 && v <= 1) {
				t.Fatalf("hazard %d at %d is %v", k, i, v)
			}
			if !land && k != world.HazardCyclone && v != 0 {
				t.Fatalf("hazard %d on water at %d", k, i)
			}
		}
		if h := na.Hazard[i]; h != world.HazardNone {
			if float64(na.Field(h)[i]) < world.HazardFrom {
				t.Fatalf("hazard %d drawn at %d under the threshold", h, i)
			}
			if !land && h != world.HazardCyclone {
				t.Fatalf("hazard %d drawn on water at %d", h, i)
			}
		}
		_, la := geo.LonLat(g.Pos[i])
		lat := math.Abs(la * 180 / math.Pi)
		switch na.Eco[i] {
		case world.EcoReef:
			if er.Ocean[i] == 0 || sea-float64(er.Elevation[i]) > 80 || cl.TempCold[i] < 19 || lat > 32 {
				t.Fatalf("a reef where none can grow at %d", i)
			}
		case world.EcoKelp:
			if er.Ocean[i] == 0 || cl.TempWarm[i] > 20 {
				t.Fatalf("kelp where none can grow at %d", i)
			}
		case world.EcoMangrove:
			if !land || cl.TempCold[i] < 18 {
				t.Fatalf("a mangrove where none can grow at %d", i)
			}
		case world.EcoPermafrost:
			if !land || (cl.TempA[i]+cl.TempB[i])/2 > -2 || cl.Ice[i] > 0 {
				t.Fatalf("permafrost where the ground thaws at %d", i)
			}
		}
		seen[na.Eco[i]]++
		if na.Hazard[i] == world.HazardCyclone && (lat < 1 || lat > 48) {
			t.Fatalf("a cyclone at %.1f°", lat)
		}
	}

	// Volcanoes stand on the arcs beside a converging plate edge, and over hotspots.
	gt := grid.Get(dr.Level)
	onArc, arcs := 0.0, 0
	for i := range g.N {
		c := gt.Nearest(g.Pos[i])
		o := dr.Orogeny[c]
		active := o == world.OroHotspot || (dr.Boundary[c] == world.BoundConvergent && (o == world.OroAndean || o == world.OroIslandArc))
		if er.Ocean[i] == 0 && hy.Lake[i] == 0 && active {
			onArc += float64(na.Volcano[i])
			arcs++
		}
	}
	if arcs > 0 && onArc/float64(arcs) < 0.5 {
		t.Errorf("land on volcanic arcs has a mean volcano risk of %.2f", onArc/float64(arcs))
	}
	if seen[world.EcoPermafrost] == 0 {
		t.Errorf("no permafrost on the default world: %v", na.Stats)
	}
	if na.Stats.HazardPct == nil || na.Stats.EcoPct == nil {
		t.Fatalf("no stats")
	}

	// The same inputs give the same nature.
	again, err := nature.Build(context.Background(), dr, er, cl, hy, p.RadiusKm(), nature.SkyOf(p), func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	a, b := sha256.New(), sha256.New()
	na.HashTo(a)
	again.HashTo(b)
	if !bytes.Equal(a.Sum(nil), b.Sum(nil)) {
		t.Fatal("nature is not deterministic")
	}
}
