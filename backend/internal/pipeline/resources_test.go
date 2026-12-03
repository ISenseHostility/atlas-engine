package pipeline

import "testing"

func TestResourceSettings(t *testing.T) {
	var found []ParamSpec
	for _, s := range Schema() {
		if s.Stage == "resources" {
			found = append(found, s)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one resources setting, got %+v", found)
	}
	s := found[0]
	if s.Key != "resourceAbundance" || s.Label != "Abundance" || s.Kind != "number" || s.Min != 0.2 || s.Max != 3 ||
		s.Step != 0.1 || s.Default != 1.0 || s.Hidden || s.Advanced || s.Hint == "" {
		t.Fatalf("setting: %+v", s)
	}
	d := Defaults()
	if d.ResourceAbundance != 1 {
		t.Fatalf("default abundance %v", d.ResourceAbundance)
	}
	d.ResourceAbundance = 0
	if n := Normalize(d); n.ResourceAbundance != 0.2 {
		t.Fatalf("abundance 0 is clamped to %v", n.ResourceAbundance)
	}
	d.ResourceAbundance = 50
	if n := Normalize(d); n.ResourceAbundance != 3 {
		t.Fatalf("abundance 50 is clamped to %v", n.ResourceAbundance)
	}
	// It reaches the stage keys.
	q := Defaults()
	q.ResourceAbundance = 2
	if k := q.keyMap(); k["resourceAbundance"] != 2.0 {
		t.Fatalf("stage keys see abundance %v", k["resourceAbundance"])
	}
}
