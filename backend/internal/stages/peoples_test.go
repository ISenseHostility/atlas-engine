package stages_test

import (
	"fmt"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// Every culture belongs to a family with a tree, every language has words,
// and a good share of the names say something.
func TestPeoplesHaveFamiliesAndWords(t *testing.T) {
	co := stagetest.Run(t, stagetest.Small(), "countries")["countries"].(*world.Countries)
	if len(co.Cultures) == 0 || len(co.Families) == 0 {
		t.Fatalf("%d cultures in %d families", len(co.Cultures), len(co.Families))
	}
	if len(co.Families) >= len(co.Cultures) && len(co.Cultures) > 2 {
		t.Errorf("%d families for %d cultures: nothing is related", len(co.Families), len(co.Cultures))
	}
	listed := 0
	for _, f := range co.Families {
		if f.Name == "" || len(f.Cultures) == 0 || f.Cultures[0] != f.Homeland {
			t.Errorf("family %+v", f)
		}
		listed += len(f.Cultures)
	}
	if listed != len(co.Cultures) {
		t.Errorf("families list %d cultures of %d", listed, len(co.Cultures))
	}
	for _, c := range co.Cultures {
		if c.Family < 1 || c.Family > len(co.Families) {
			t.Fatalf("culture %s in family %d", c.Name, c.Family)
		}
		if c.Parent == c.ID || c.Parent < 0 || c.Parent > len(co.Cultures) {
			t.Errorf("culture %s branched from %d", c.Name, c.Parent)
		}
	}
	if len(co.Languages) != len(co.Cultures) {
		t.Fatalf("%d languages for %d cultures", len(co.Languages), len(co.Cultures))
	}
	for k, lg := range co.Languages {
		if len(lg.Words) < 40 {
			t.Errorf("language %d has %d words", k, len(lg.Words))
		}
	}
	// Two languages of one family share most of their roots or differ by a sound.
	for _, f := range co.Families {
		if len(f.Cultures) < 2 {
			continue
		}
		a, b := co.Languages[f.Cultures[0]-1].Words, co.Languages[f.Cultures[1]-1].Words
		alike := 0
		for i := range a {
			if a[i].Root == b[i].Root || len(a[i].Root) == len(b[i].Root) || strings.HasPrefix(b[i].Root, a[i].Root[:1]) {
				alike++
			}
		}
		if alike < len(a)/2 {
			t.Errorf("family %s: only %d of %d words are alike", f.Name, alike, len(a))
		}
	}
	meant, total := 0, 0
	for _, f := range co.Features {
		total++
		if f.Meaning != "" {
			meant++
			if len(strings.Fields(f.Meaning)) != 2 {
				t.Errorf("%s means %q", f.Name, f.Meaning)
			}
		}
	}
	if total > 10 && meant*3 < total {
		t.Errorf("only %d of %d places have a name that means something", meant, total)
	}
	towns := 0
	for _, c := range co.Cities {
		if c.Meaning != "" {
			towns++
		}
	}
	if len(co.Cities) > 20 && towns == 0 {
		t.Error("no town has a name that means something")
	}
}

// A town put by hand is a city on that ground, and changes no other town.
func TestATownPutByHandJoinsTheCities(t *testing.T) {
	// On the map drawn first: a history that makes the map is played again
	// with the town in it, and may end otherwise.
	p := classic()
	before := stagetest.Run(t, p, "countries")["countries"].(*world.Countries)
	// Beside an existing city, but not on it: a fifth of the way to the next one.
	a, b := before.Cities[0], before.Cities[1]
	lon, lat := a.Lon+(b.Lon-a.Lon)*0.2, a.Lat+(b.Lat-a.Lat)*0.2
	p.Edits = fmt.Sprintf(`{"towns":[{"lon":%.3f,"lat":%.3f},{"lon":%.3f,"lat":%.3f}]}`, lon, lat, lon, lat)
	after := stagetest.Run(t, p, "countries")["countries"].(*world.Countries)
	placed := 0
	for _, c := range after.Cities {
		if c.Placed {
			placed++
			if c.Name == "" || c.Key == "" {
				t.Errorf("placed town %+v", c)
			}
		}
	}
	if placed > 1 {
		t.Errorf("the same spot twice made %d towns", placed)
	}
	if placed == 1 && len(after.Cities) != len(before.Cities)+1 {
		t.Errorf("%d cities became %d", len(before.Cities), len(after.Cities))
	}
	if placed == 0 && len(after.Cities) != len(before.Cities) {
		t.Errorf("no town placed, yet %d cities became %d", len(before.Cities), len(after.Cities))
	}
	if placed == 0 {
		t.Skip("the spot fell on a town or in the water")
	}
	names := map[string]string{}
	for _, c := range before.Cities {
		names[c.Key] = c.Name
	}
	for _, c := range after.Cities {
		if want, ok := names[c.Key]; ok && want != c.Name {
			t.Errorf("town %s was renamed %s", want, c.Name)
		}
	}
}
