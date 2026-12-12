package stages_test

import (
	"testing"

	"planet/internal/stages"
	"planet/internal/stages/stagetest"
)

// Peoples made for the world have a hand in a history that makes the map,
// as those of the tales do, so the map is keyed by which the world has;
// a map drawn first is the same whoever lives on it, and a world of humans
// is one whatever its other peoples would have been.
func TestMadeRacesKeyAHistoryThatMakesTheMap(t *testing.T) {
	p := stagetest.Small()
	p.FreeHistory, p.FantasyRaces, p.MadeRaces = 1, 1, 0
	if !stages.Free(p) {
		t.Skip("the small world's history does not make its map")
	}
	tales := stages.Countries{}.KeyExtra(p)
	p.MadeRaces = 1
	own := stages.Countries{}.KeyExtra(p)
	if tales == "" || tales == own {
		t.Errorf("the map of a history is keyed %q with the peoples of the tales and %q with its own", tales, own)
	}
	if p.Races() != 2 {
		t.Errorf("a world with peoples of its own has races %d", p.Races())
	}
	p.FantasyRaces = 0
	humans := stages.Countries{}.KeyExtra(p)
	p.MadeRaces = 0
	if got := (stages.Countries{}).KeyExtra(p); got != humans || p.Races() != 0 {
		t.Errorf("a world of humans is keyed %q, and %q when its other peoples would have been its own", got, humans)
	}
	p.FreeHistory, p.FantasyRaces, p.MadeRaces = 0, 1, 1
	if got := (stages.Countries{}).KeyExtra(p); got != "" {
		t.Errorf("a map drawn first is keyed by %q", got)
	}
}
