package wildlife

import (
	"strings"
	"testing"
)

// The catalogue is written by hand: every form must be whole, and no two
// kinds of the world may read alike.
func TestTheFormsAreSound(t *testing.T) {
	nouns, commons := map[string]bool{}, map[string]bool{}
	var animals, plants, tales [habCount]int
	possible, wonders := 0, 0
	check := func(list []form, plant, monster bool) {
		for _, f := range list {
			if nouns[f.noun] {
				t.Errorf("%s is there twice", f.noun)
			}
			nouns[f.noun] = true
			grows := f.kind == KindTree || f.kind == KindPlant
			known := grows || f.kind == KindBeast || f.kind == KindBird || f.kind == KindFish || f.kind == KindReptile || f.kind == KindInsect || f.kind == KindMonster
			if !known || grows != plant || (f.kind == KindMonster) != monster {
				t.Errorf("%s is a %q", f.noun, f.kind)
			}
			if f.danger < 0 || f.danger > 3 || f.clime < coolClime || f.clime > warmClime {
				t.Errorf("%s has danger %d and clime %d", f.noun, f.danger, f.clime)
			}
			if f.part == "" || f.use == "" || f.use[:1] != strings.ToLower(f.use[:1]) || strings.Contains(f.use, "%") {
				t.Errorf("%s is called after %q and used so: %q", f.noun, f.part, f.use)
			}
			if strings.Count(f.meet, "%") != 1 || strings.Count(f.meet, "%s") != 1 {
				t.Errorf("%s is met so: %q", f.noun, f.meet)
			}
			if f.told != "" && (strings.Count(f.told, "%") != 1 || strings.Count(f.told, "%s") != 1) {
				t.Errorf("%s is told of so: %q", f.noun, f.told)
			}
			seen := map[uint8]bool{}
			for _, h := range f.habs {
				if h == HabNone || h >= habCount || seen[h] {
					t.Errorf("%s lives in habitat %d", f.noun, h)
					continue
				}
				seen[h] = true
				switch {
				case monster:
					tales[h]++
				case plant:
					plants[h]++
				default:
					animals[h]++
				}
			}
			ideas, words := f.looksOf()
			if len(ideas) < 3 || len(f.habs) == 0 {
				t.Errorf("%s has %d looks and %d habitats", f.noun, len(ideas), len(f.habs))
			}
			own := map[string]bool{}
			for k, idea := range ideas {
				common := words[k] + " " + f.noun
				if words[k] == "true" {
					common = f.noun
				}
				if own[idea] || commons[common] || words[k] == "" || strings.HasPrefix(f.noun, words[k]+" ") {
					t.Errorf("the %s look of the %s reads %q", idea, f.noun, common)
				}
				own[idea], commons[common] = true, true
				if monster {
					wonders++
				} else {
					possible++
				}
			}
		}
	}
	check(fauna, false, false)
	check(flora, true, false)
	check(monsters, false, true)
	for h := uint8(1); h < habCount; h++ {
		if animals[h] < 5 || plants[h] < 1 || tales[h] < 4 {
			t.Errorf("%s has %d animals, %d plants and %d monsters to draw on", Habitats[h].Name, animals[h], plants[h], tales[h])
		}
	}
	// A monster for every sort of country, warm, mild or cold.
	for h := uint8(1); h < habCount; h++ {
		for _, heat := range []float64{warmFrom + 5, (warmFrom + coolTo) / 2, coolTo - 5} {
			if h == HabIce && heat > coolTo {
				continue // the ice is never warm
			}
			fit := 0
			for _, f := range monsters {
				for _, fh := range f.habs {
					if fh == h && !(f.clime == warmClime && heat < warmFrom) && !(f.clime == coolClime && heat > coolTo) {
						fit++
					}
				}
			}
			if fit < 3 {
				t.Errorf("%s at %.0f °C has %d monsters to draw on", Habitats[h].Name, heat, fit)
			}
		}
	}
	if len(monsters) < 200 || wonders < 600 {
		t.Errorf("%d monsters in %d possible kinds", len(monsters), wonders)
	}
	if possible < 1400 {
		t.Errorf("%d kinds are possible", possible)
	}
	t.Logf("%d animals and %d plants in %d possible kinds, and %d monsters in %d", len(fauna), len(flora), possible, len(monsters), wonders)
}
