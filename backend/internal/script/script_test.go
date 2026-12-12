package script_test

import (
	"encoding/xml"
	"strings"
	"testing"

	"planet/internal/script"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func TestEveryFamilyHasAScript(t *testing.T) {
	p := stagetest.Small()
	co := stagetest.Run(t, p, "countries")["countries"].(*world.Countries)
	set := script.Build(p.MasterSeed(), co)
	if len(set.Scripts) == 0 || len(set.Scripts) != max(1, len(co.Families)) {
		t.Fatalf("%d scripts for %d families", len(set.Scripts), len(co.Families))
	}
	names := map[string]bool{}
	for _, sc := range set.Scripts {
		if sc.Name == "" || sc.Family == "" || sc.Note == "" || sc.Advance <= 0 || sc.Stroke <= 0 || len(sc.Cultures) == 0 || names[sc.Name] {
			t.Fatalf("a script is not whole: %+v", sc)
		}
		names[sc.Name] = true
		if sc.Direction != "ltr" && sc.Direction != "rtl" {
			t.Errorf("%s is written %q", sc.Name, sc.Direction)
		}
		if len(sc.Glyphs) != 26 {
			t.Fatalf("%s has %d signs", sc.Name, len(sc.Glyphs))
		}
		signs := map[string]bool{}
		for i, g := range sc.Glyphs {
			if g.Latin != string(rune('a'+i)) || !strings.HasPrefix(g.Path, "M") {
				t.Fatalf("%s: sign %d is %+v", sc.Name, i, g)
			}
			signs[g.Path] = true
		}
		if len(signs) < 25 {
			t.Errorf("%s has %d different signs", sc.Name, len(signs))
		}
	}
	for _, c := range co.Cultures {
		sc := set.Of(c.ID)
		if sc == nil {
			t.Fatalf("the %s cannot write", c.Name)
		}
		svg := sc.Write(c.Name, 10, 40, 20)
		if svg == "" || xml.Unmarshal([]byte(svg), new(any)) != nil {
			t.Fatalf("%s written: %q", c.Name, svg)
		}
		if w := sc.Width(c.Name, 20); w <= 0 || w > 20*float64(len(c.Name)) {
			t.Errorf("%s is %v wide at 20", c.Name, w)
		}
	}
	// The same world writes the same; a name with marks and gaps is written too.
	again := script.Build(p.MasterSeed(), co)
	if again.Scripts[0].Glyphs[7] != set.Scripts[0].Glyphs[7] || again.Scripts[0].Style != set.Scripts[0].Style {
		t.Error("the same world writes otherwise the second time")
	}
	sc := &set.Scripts[0]
	if sc.Width("Sán-Tö Ré", 10) != sc.Width("san to re", 10) || sc.Write("…", 0, 0, 10) != "" || sc.Width("  ", 10) != 0 {
		t.Error("marks, gaps and what is no letter")
	}
	if strings.Count(sc.Write("ab cd", 0, 0, 10), "<path") != 4 {
		t.Error("a sign to a letter")
	}
	if set.Of(0) != nil || (*script.Set)(nil).Of(1) != nil {
		t.Error("a script for no one")
	}
}
