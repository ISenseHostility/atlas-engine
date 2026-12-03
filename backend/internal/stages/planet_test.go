package stages_test

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/sealevel"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// The planet's size reaches every stage; the length of its day only the
// climate and what follows from it; the sea level change only the erosion
// stage and what follows from that.
func TestPlanetSettingsChangeTheRightKeys(t *testing.T) {
	base := stagetest.Small()
	pipe := stages.New()
	k0 := pipe.Keys(base)
	changed := func(key string, v float64) map[string]bool {
		k1 := pipe.Keys(with(t, base, key, v))
		out := map[string]bool{}
		for stage := range k0 {
			if k0[stage] != k1[stage] {
				out[stage] = true
			}
		}
		return out
	}
	if got := changed("planetRadius", 3000); len(got) != len(k0) {
		t.Fatalf("the planet's radius must change every stage key, changed %v", got)
	}
	day := changed("dayLength", 12)
	for _, stage := range []string{"supercontinent", "plates", "drift", "surface", "sealevel"} {
		if day[stage] {
			t.Fatalf("the day length changed the key of %s", stage)
		}
	}
	for _, stage := range []string{"climate1", "erosion", "climate", "hydrology", "biomes", "habitability", "countries"} {
		if !day[stage] {
			t.Fatalf("the day length did not change the key of %s", stage)
		}
	}
	sea := changed("seaLevelShift", 50)
	if sea["climate1"] || sea["sealevel"] || !sea["erosion"] || !sea["climate"] || !sea["countries"] {
		t.Fatalf("the sea level change changed the keys of %v", sea)
	}
	if got := base.RadiusKm(); got != geo.EarthRadiusKm {
		t.Fatalf("the default planet has a radius of %v km", got)
	}
	if got := (pipeline.Params{}).RadiusKm(); got != geo.EarthRadiusKm {
		t.Fatalf("a recipe without a radius has one of %v km, want Earth's", got)
	}
}

func countryArea(co *world.Countries) float64 {
	sum := 0.0
	for _, c := range co.Table {
		sum += c.AreaKm2
	}
	return sum
}

func TestASmallPlanetHasSmallCountries(t *testing.T) {
	earth := stagetest.Run(t, stagetest.Small(), stages.Final)
	p := stagetest.Small()
	p.PlanetRadius = 3000
	small := stagetest.Run(t, p, stages.Final)

	ce, cs := checkCountries(t, earth), checkCountries(t, small)
	if ce.RadiusKm != geo.EarthRadiusKm || cs.RadiusKm != 3000 {
		t.Fatalf("the countries carry radii of %v and %v km", ce.RadiusKm, cs.RadiusKm)
	}
	if er := small["erosion"].(*world.Erosion); er.RadiusKm != 3000 {
		t.Fatalf("the terrain carries a radius of %v km", er.RadiusKm)
	}
	// The whole sphere is (3000/6371)² = 22 % of Earth's.
	ae, as := countryArea(ce), countryArea(cs)
	if !(as > 0) || as > 0.4*ae {
		t.Fatalf("countries cover %.0f km² at 3000 km against %.0f km² on an Earth-size planet", as, ae)
	}
	// No country is larger than the planet's land.
	g := grid.Get(cs.Level)
	er := small["erosion"].(*world.Erosion)
	land := 0.0
	for i, o := range er.Ocean {
		if o == 0 {
			land += float64(g.Area[i]) * 3000 * 3000
		}
	}
	if as > land*1.0001 {
		t.Fatalf("countries cover %.0f km², the land is %.0f km²", as, land)
	}
	// Plates keep their speed in cm/yr.
	for _, row := range small["plates"].(*world.Plates).Table {
		if want := world.CmPerYr(row.Rate, 3000); math.Abs(row.SpeedCmYr-want) > 1e-9 || row.SpeedCmYr > p.SpeedMax+1e-6 {
			t.Fatalf("plate %d moves at %v cm/yr (rate %v rad/Myr)", row.ID, row.SpeedCmYr, row.Rate)
		}
	}
}

func TestSeaLevelChangeMovesTheCoast(t *testing.T) {
	run := func(shift float64) *world.Erosion {
		p := stagetest.Small()
		p.SeaLevelShift = shift
		return stagetest.Run(t, p, "erosion")["erosion"].(*world.Erosion)
	}
	base, low, high := run(0), run(-100), run(100)
	if !(low.LandFrac > base.LandFrac && high.LandFrac < base.LandFrac) {
		t.Fatalf("land fraction %v at −100 m, %v at 0, %v at +100 m", low.LandFrac, base.LandFrac, high.LandFrac)
	}
	g := grid.Get(base.Level)
	for name, er := range map[string]*world.Erosion{"-100": low, "+100": high} {
		want := base.SeaLevel + 100
		if name == "-100" {
			want = base.SeaLevel - 100
		}
		if er.SeaLevel != want {
			t.Fatalf("%s m: sea level %v, want %v", name, er.SeaLevel, want)
		}
		land := 0.0
		for i, e := range er.Elevation {
			if e != base.Elevation[i] {
				t.Fatalf("%s m: the terrain itself changed at cell %d", name, i)
			}
			if msg := oceanMaskWrong(g, er.Elevation, er.SeaLevel, er.Ocean, i); msg != "" {
				t.Fatalf("%s m: cell %d at %v m, sea level %v: %s", name, i, e, er.SeaLevel, msg)
			}
			if er.Ocean[i] == 0 {
				land += float64(g.Area[i])
			}
		}
		if math.Abs(land/(4*math.Pi)-er.LandFrac) > 1e-9 {
			t.Fatalf("%s m: land fraction %v, the mask gives %v", name, er.LandFrac, land/(4*math.Pi))
		}
		// The currents follow the new coast.
		if er.Basis == nil || er.Basis == base.Basis {
			t.Fatalf("%s m: the current basis was not rebuilt", name)
		}
		gc := grid.Get(er.Basis.Level)
		landC := 0
		for _, l := range er.Basis.Label {
			if l >= 0 {
				landC++
			}
		}
		if frac := float64(landC) / float64(gc.N); math.Abs(frac-er.LandFrac) > 0.05 {
			t.Fatalf("%s m: the current basis has %.3f land, the terrain %.3f", name, frac, er.LandFrac)
		}
	}
	// Without erosion the change still applies.
	p := stagetest.Small()
	p.ErosionIterations, p.SeaLevelShift = 0, -100
	if er := stagetest.Run(t, p, "erosion")["erosion"].(*world.Erosion); !(er.LandFrac > p.LandPct/100+0.001) {
		t.Fatalf("no erosion, −100 m: land fraction %v", er.LandFrac)
	}
}

// With the sea level held, land % is met as the supercontinent breaks up and
// the sea stays at that level through the drift, the surface and erosion.
func TestHeldSeaLevelStaysFromTheStart(t *testing.T) {
	p := stagetest.Small()
	p.HoldSeaLevel = 1
	out := stagetest.Run(t, p, "erosion")
	pl := out["plates"].(*world.Plates)
	held := sealevel.Held(pl, p.LandPct)

	// At the start the land is land %.
	gt := grid.Get(pl.Level)
	_, start := sealevel.Mask(gt, pl.Elevation, held)
	if math.Abs(start-p.LandPct/100) > 0.005 {
		t.Fatalf("at the start the land is %.4f, want %.4f", start, p.LandPct/100)
	}
	dr := out["drift"].(*world.Drift)
	for i, f := range dr.Frames {
		if f.SeaLevel != held {
			t.Fatalf("frame %d (%v Myr) has the sea at %v m, want the held %v m", i, f.Myr, f.SeaLevel, held)
		}
	}
	sl := out["sealevel"].(*world.SeaLevel)
	er := out["erosion"].(*world.Erosion)
	if dr.SeaLevel != held || sl.SeaLevel != held || er.SeaLevel != held {
		t.Fatalf("sea level %v m after the drift, %v m on the surface, %v m after erosion; want %v m throughout",
			dr.SeaLevel, sl.SeaLevel, er.SeaLevel, held)
	}
	g := grid.Get(er.Level)
	land := 0.0
	for i, e := range er.Elevation {
		if msg := oceanMaskWrong(g, er.Elevation, er.SeaLevel, er.Ocean, i); msg != "" {
			t.Fatalf("cell %d at %v m, sea level %v: %s", i, e, er.SeaLevel, msg)
		}
		if er.Ocean[i] == 0 {
			land += float64(g.Area[i])
		}
	}
	if math.Abs(land/(4*math.Pi)-er.LandFrac) > 1e-9 {
		t.Fatalf("land fraction %v, the mask gives %v", er.LandFrac, land/(4*math.Pi))
	}
	if !(er.LandFrac > 0.05 && er.LandFrac < 0.95) {
		t.Fatalf("the finished world is %.3f land", er.LandFrac)
	}

	// Without the hold, land % reaches no stage before the sea level (the
	// crust lock decouples the supercontinent); with it, the drift too.
	pipe := stages.New()
	locked := stagetest.Small()
	locked.ContinentalLock = 40
	for hold, want := range map[int][]string{0: {"sealevel"}, 1: {"drift", "sealevel"}} {
		a, b := locked, locked
		a.HoldSeaLevel, b.HoldSeaLevel = hold, hold
		b.LandPct = a.LandPct + 5
		ka, kb := pipe.Keys(a), pipe.Keys(b)
		if ka["supercontinent"] != kb["supercontinent"] || ka["plates"] != kb["plates"] {
			t.Fatalf("hold %d: land %% changed the supercontinent or the plates under the crust lock", hold)
		}
		for _, stage := range want {
			if ka[stage] == kb[stage] {
				t.Fatalf("hold %d: land %% did not change the key of %s", hold, stage)
			}
		}
		if hold == 0 && ka["drift"] != kb["drift"] {
			t.Fatal("without the hold, land % changed the drift's key")
		}
	}
}

// The planet settings at the edges of their ranges must still give a whole,
// finite world.
func TestPlanetExtremesStillProduceAWorld(t *testing.T) {
	finite := func(name string, f []float32) {
		t.Helper()
		for i, v := range f {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatalf("%s is not finite at cell %d", name, i)
			}
		}
	}
	for _, radius := range []float64{3000, 15000} {
		for _, day := range []float64{6, 240} {
			t.Run(fmt.Sprintf("%.0f km, %.0f h", radius, day), func(t *testing.T) {
				p := stagetest.Small()
				p.DriftSteps = 30
				p.PlanetRadius, p.DayLength = radius, day
				if n := pipeline.Normalize(p); n.PlanetRadius != radius || n.DayLength != day {
					t.Fatalf("case is outside the allowed ranges")
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer cancel()
				r := pipeline.NewRunner(stages.New(), pipeline.NewCache(1<<30), 1, nil)
				if err := computeAll(ctx, r, p); err != nil {
					t.Fatalf("pipeline failed: %v", err)
				}
				keys := r.Pipeline().Keys(p)
				out := map[string]pipeline.Output{}
				for _, stage := range r.Pipeline().Order() {
					e, ok := r.Cache().Get(keys[stage])
					if !ok {
						t.Fatalf("stage %s missing", stage)
					}
					out[stage] = e.Out
				}
				for _, stage := range []string{"climate1", "climate"} {
					cl := out[stage].(*world.Climate)
					finite(stage+" temperature", cl.TempA)
					finite(stage+" temperature", cl.TempB)
					finite(stage+" warmest month", cl.TempWarm)
					finite(stage+" coldest month", cl.TempCold)
					finite(stage+" precipitation", cl.PrecipA)
					finite(stage+" precipitation", cl.PrecipB)
					finite(stage+" wind", cl.WindA[0])
					finite(stage+" wind", cl.WindA[1])
					finite(stage+" wind", cl.WindB[0])
					finite(stage+" wind", cl.WindB[1])
					finite(stage+" current", cl.Current[0])
					finite(stage+" current", cl.Current[1])
					finite(stage+" ice", cl.Ice)
					for m := range cl.TempMonth {
						finite(stage+" monthly temperature", cl.TempMonth[m])
						finite(stage+" monthly precipitation", cl.PrecipMonth[m])
					}
				}
				cl := out["climate"].(*world.Climate)
				if m := cl.Stats.MeanTemp; math.IsNaN(m) || m < -60 || m > 60 {
					t.Fatalf("mean temperature %v °C", m)
				}
				// Earth's star still keeps the planet from freezing over.
				if cl.Stats.MeanTemp < -5 || cl.Stats.IcePct > 90 {
					t.Fatalf("frozen solid at Earth's star strength: mean %v °C, %v %% of the land under ice", cl.Stats.MeanTemp, cl.Stats.IcePct)
				}
				finite("drift elevation", out["drift"].(*world.Drift).Elevation)
				finite("eroded elevation", out["erosion"].(*world.Erosion).Elevation)
				hy := out["hydrology"].(*world.Hydrology)
				finite("discharge", hy.Discharge)
				if hy.Stats.Undrained != 0 {
					t.Fatalf("%d undrained cells", hy.Stats.Undrained)
				}
				finite("habitability", out["habitability"].(*world.Habitability).Score)
				checkResources(t, out, p.RadiusKm())
				co := checkCountries(t, out)
				finite("population density", co.Density)
				if co.RadiusKm != radius {
					t.Fatalf("the countries carry a radius of %v km", co.RadiusKm)
				}
				for _, c := range co.Table {
					if math.IsNaN(c.AreaKm2) || math.IsNaN(c.Population) {
						t.Fatalf("country %d: %+v", c.ID, c)
					}
				}
			})
		}
	}
}
