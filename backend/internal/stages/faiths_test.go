package stages_test

import (
	"testing"

	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func TestFaithsRiseAndSpread(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "faiths")
	fa := out["faiths"].(*world.Faiths)
	h := out["history"].(*world.History)
	co := out["countries"].(*world.Countries)
	if len(fa.Steps) != len(h.Eras) {
		t.Fatalf("%d faith steps for %d eras", len(fa.Steps), len(h.Eras))
	}
	if fa.Stats.Founded < 1 || len(fa.Faiths) == 0 {
		t.Fatalf("no faith was founded: %+v", fa.Stats)
	}
	for k, f := range fa.Faiths {
		if f.ID != k+1 || f.Name == "" {
			t.Fatalf("faith %d: %+v", k, f)
		}
		if f.Parent >= f.ID || (f.Parent == 0) != (f.Root == f.ID) {
			t.Fatalf("faith %s has parent %d and root %d", f.Name, f.Parent, f.Root)
		}
		// It holds its hearth in the step it begins.
		if got := fa.Steps[f.Step].Faith[f.Hearth]; f.Parent == 0 && int(got) != f.ID && f.Step > 0 {
			t.Errorf("%s does not hold its hearth when it begins", f.Name)
		}
	}
	held := 0
	last := fa.Steps[len(fa.Steps)-1].Faith
	for _, v := range last {
		if int(v) > len(fa.Faiths) {
			t.Fatalf("an unknown faith %d", v)
		}
		if v != 0 {
			held++
		}
	}
	if held < len(last)/2 {
		t.Errorf("faiths hold only %d of %d provinces today", held, len(last))
	}
	if len(fa.Countries) != len(co.Table) {
		t.Fatalf("%d country faiths for %d countries", len(fa.Countries), len(co.Table))
	}
	for _, c := range fa.Countries {
		if c.Faith < 0 || c.Faith > len(fa.Faiths) || c.Pct < 0 || c.Pct > 100 {
			t.Fatalf("country faith %+v", c)
		}
	}
	// The layer of a step reads the provinces.
	ids := fa.StepIDs(len(fa.Steps) - 1)
	for i, prov := range h.Province {
		if prov >= 0 && last[prov] != 0 && ids[i] != last[prov] {
			t.Fatalf("cell %d of province %d shows faith %d, not %d", i, prov, ids[i], last[prov])
		}
		if prov == world.ProvinceWater && ids[i] != 0 {
			t.Fatalf("a faith on water")
		}
	}
}
