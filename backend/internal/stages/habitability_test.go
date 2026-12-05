package stages_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/habitability"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func TestHabitabilityScoresLandOnly(t *testing.T) {
	out := stagetest.Run(t, stagetest.Small(), "habitability")
	hb := out["habitability"].(*world.Habitability)
	er := out["erosion"].(*world.Erosion)
	hy := out["hydrology"].(*world.Hydrology)
	bi := out["biomes"].(*world.Biomes)
	ice := -1
	for _, b := range bi.Table {
		if b.Name == "Ice sheet" {
			ice = b.ID
		}
	}
	if ice < 0 {
		t.Fatal("the built-in biome table has no ice sheet")
	}
	limits := map[uint8]int{}
	unscored := 0
	lowest, highest := float32(1), float32(0)
	for i, score := range hb.Score {
		limit := hb.Limit[i]
		want := uint8(255)
		switch {
		case er.Ocean[i] != 0 || hy.Lake[i] != 0:
			want = world.LimitNone
		case int(bi.Biome[i]) == ice:
			want = world.LimitUnscored
			unscored++
		}
		if want != 255 {
			if limit != want || score != 0 {
				t.Fatalf("cell %d has no score to give, but score %v, limit %d (want %d)", i, score, limit, want)
			}
			continue
		}
		if limit < world.LimitTemperature || limit > world.LimitFood {
			t.Fatalf("land cell %d has limit %d", i, limit)
		}
		if !(score >= 0 && score <= 1) {
			t.Fatalf("land cell %d has score %v", i, score)
		}
		if hb.Filled[i] != score {
			t.Fatalf("cell %d: the drawn score %v differs from the score %v", i, hb.Filled[i], score)
		}
		limits[limit]++
		lowest, highest = min(lowest, score), max(highest, score)
	}
	if unscored == 0 {
		t.Fatal("a default world has ice sheets, which get no score")
	}
	if len(limits) < 3 {
		t.Fatalf("a default world should be held back by several things, got %v", limits)
	}
	if lowest > 0.05 || highest < 0.8 {
		t.Fatalf("scores should span poor to good land, got %v…%v", lowest, highest)
	}
	s := hb.Stats
	sum := 0.0
	for _, v := range s.LimitedByPct {
		sum += v
	}
	if math.Abs(sum-100) > 0.1 || s.ScoredPct <= 0 || s.ScoredPct > 100*er.LandFrac+0.01 || s.MeanScore <= 0 || s.MeanScore >= 1 {
		t.Fatalf("stats: %+v (land %.2f%%)", s, 100*er.LandFrac)
	}
}

func TestHabitabilitySettingsChangeOnlyItsKey(t *testing.T) {
	base := stagetest.Small()
	pipe := stages.New()
	k0 := pipe.Keys(base)
	// Countries sits downstream of habitability, so its key follows.
	onlyHabitability := func(what string, k1 map[string]string) {
		t.Helper()
		for stage := range k0 {
			if changed := k0[stage] != k1[stage]; changed != (stage == "habitability" || stage == "countries" || stage == "trade1" || stage == "trade" || stage == "history" || stage == "faiths" || stage == "chronicle") {
				t.Fatalf("stage %s: key changed = %v after %s", stage, changed, what)
			}
		}
	}

	// A new settings file on the server.
	raw := string(habitability.DefaultConfig())
	const rain = `[[150, 0], [600, 1]`
	if !strings.Contains(raw, rain) {
		t.Fatalf("built-in settings no longer contain %q", rain)
	}
	t.Cleanup(func() { habitability.SetDefaultConfig(nil) })
	if err := habitability.SetDefaultConfig([]byte(strings.Replace(raw, rain, `[[100, 0], [600, 1]`, 1))); err != nil {
		t.Fatal(err)
	}
	onlyHabitability("a new settings file", pipe.Keys(base))
	if err := habitability.SetDefaultConfig(nil); err != nil {
		t.Fatal(err)
	}

	// Every one of the stage's own settings.
	for _, spec := range pipeline.Schema() {
		if spec.Stage != "habitability" {
			continue
		}
		var q pipeline.Params
		rawParams, _ := json.Marshal(base)
		var m map[string]any
		json.Unmarshal(rawParams, &m)
		m[spec.Key] = spec.Max
		rawParams, _ = json.Marshal(m)
		if err := json.Unmarshal(rawParams, &q); err != nil {
			t.Fatal(err)
		}
		onlyHabitability(spec.Key, pipe.Keys(q))
	}

	// Temperature alone decides, with no coast bonus, hazard or regional mix.
	p := base
	p.WeightTemperature, p.WeightWater, p.WeightFood, p.WeightTerrain = 1, 0, 0, 0
	p.CoastBonus, p.HazardPenalty, p.RegionalShare = 0, 0, 0
	onlyHabitability("new weights", pipe.Keys(p))

	out := stagetest.Run(t, p, "habitability")
	hb := out["habitability"].(*world.Habitability)
	cl := out["climate"].(*world.Climate)
	mild, frozen := 0, 0
	for i, limit := range hb.Limit {
		if !world.Scored(limit) {
			continue
		}
		lo, hi := min(cl.TempA[i], cl.TempB[i]), max(cl.TempA[i], cl.TempB[i])
		switch mean := 0.5 * (lo + hi); {
		case mean >= 10 && mean <= 24 && lo >= -15 && hi <= 35:
			mild++
			if hb.Score[i] != 1 {
				t.Fatalf("cell %d is mild (%v…%v °C) but scores %v", i, lo, hi, hb.Score[i])
			}
		case mean <= -5:
			frozen++
			if hb.Score[i] != 0 {
				t.Fatalf("cell %d is frozen (mean %v °C) but scores %v", i, mean, hb.Score[i])
			}
		}
	}
	if mild == 0 || frozen == 0 {
		t.Fatalf("expected both mild and frozen land, got %d and %d cells", mild, frozen)
	}
}

func TestLakesSupplyTheirShores(t *testing.T) {
	// Water alone decides, so a score is the water factor.
	p := stagetest.Small()
	p.WeightTemperature, p.WeightWater, p.WeightFood, p.WeightTerrain = 0, 1, 0, 0
	p.CoastBonus, p.HazardPenalty, p.RegionalShare = 0, 0, 0
	p.LakeWater = 1
	with := stagetest.Run(t, p, "habitability")
	q := p
	q.LakeWater = 0
	without := stagetest.Run(t, q, "habitability")["habitability"].(*world.Habitability)
	hb := with["habitability"].(*world.Habitability)
	hy := with["hydrology"].(*world.Hydrology)
	g := grid.Get(hb.Level)

	// A lake is fresh unless it holds a cell that drains nowhere.
	salt := make([]bool, g.N)
	for i := 0; i < g.N; i++ {
		if hy.Lake[i] != 0 && hy.Receiver[i] < 0 {
			salt[i] = true
		}
	}
	for grew := true; grew; {
		grew = false
		for i := 0; i < g.N; i++ {
			if hy.Lake[i] == 0 || salt[i] {
				continue
			}
			for _, j := range g.Neighbors(i) {
				if salt[j] {
					salt[i], grew = true, true
					break
				}
			}
		}
	}

	shores, raised := 0, 0
	for i, limit := range hb.Limit {
		if hb.Score[i] < without.Score[i] {
			t.Fatalf("cell %d: lake water lowered the score from %v to %v", i, without.Score[i], hb.Score[i])
		}
		if !world.Scored(limit) {
			continue
		}
		fresh := false
		o := int(g.NbrOff[i])
		near := math.Inf(1)
		for k, j := range g.Neighbors(i) {
			if hy.Lake[j] != 0 && !salt[j] {
				fresh = true
				near = math.Min(near, 0.5*float64(g.Dist[o+k])*geo.EarthRadiusKm)
			}
		}
		if !fresh {
			continue
		}
		shores++
		if want := math.Exp(-near / p.RiverReach); float64(hb.Score[i]) < want-1e-4 {
			t.Fatalf("cell %d is %.0f km from a freshwater lake but its water scores %v, want at least %v", i, near, hb.Score[i], want)
		}
		if hb.Score[i] > without.Score[i] {
			raised++
		}
	}
	if shores == 0 {
		t.Skip("this small world has no freshwater lake shore to test")
	}
	if raised == 0 {
		t.Fatalf("lake water changed none of the %d shore cells", shores)
	}
}
