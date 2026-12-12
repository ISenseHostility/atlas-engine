package stages_test

import (
	"testing"

	"planet/internal/stages"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

// With the history making the map, the countries of today are the states
// the history ends with: each on the land it held at the last, seated where
// it sat, under its name.
func TestHistoryMakesTheMap(t *testing.T) {
	p := stagetest.Small()
	out := stagetest.Run(t, p, "history")
	co := checkCountries(t, out)
	h := out["history"].(*world.History)
	if !h.Free || co.Told != h {
		t.Fatalf("the history was not the one the map was made of: free %v", h.Free)
	}
	n := len(co.Table)
	if n < p.CountryCount/3 || n > 3*p.CountryCount {
		t.Fatalf("%d countries where about %d were asked for", n, p.CountryCount)
	}
	standing := 0
	for _, pol := range h.Polities {
		if pol.Country == 0 {
			continue
		}
		standing++
		if pol.Country != pol.ID || pol.ID > n || pol.Name != co.Table[pol.ID-1].Name || pol.To != len(h.Eras)-1 {
			t.Fatalf("state %+v is country %+v", pol, co.Table[pol.ID-1])
		}
	}
	if standing != n {
		t.Fatalf("%d states stand at the end and %d countries are on the map", standing, n)
	}
	last := h.Eras[len(h.Eras)-1]
	if len(last.States) != n {
		t.Fatalf("%d states in the last era, %d countries", len(last.States), n)
	}
	for _, st := range last.States {
		if c := co.Table[st.Polity-1]; c.Capital != h.Provinces[st.Capital].Town {
			t.Errorf("%s sits at %s in the history and at %s on the map", c.Name, h.Provinces[st.Capital].Name, c.CapitalName)
		}
	}
	// Every town lies in the country that holds it at the last, but for a
	// speck too small to stand on a map, which goes to a neighbour.
	moved := 0
	towns := 0
	for k, prov := range h.Provinces {
		towns++
		owner := last.Owner[k]
		if prov.Country != owner {
			t.Fatalf("%s is counted to country %d and held by %d", prov.Name, prov.Country, owner)
		}
		on := 0
		if id := co.Country[prov.Town]; id != world.CountryUnclaimed {
			on = int(id)
		}
		if on != owner {
			moved++
		}
	}
	if moved > towns/10 {
		t.Fatalf("%d of %d towns lie in another country than the history left them in", moved, towns)
	}
	// The towns end as large as the map counts them.
	size := map[int32]float64{}
	for _, c := range co.Table {
		size[c.Capital] = c.CapitalPopulation
	}
	for _, c := range co.Cities {
		if _, ok := size[c.Cell]; !ok {
			size[c.Cell] = c.Population
		}
	}
	for k, prov := range h.Provinces {
		if want := min(size[prov.Town], prov.People); want > 0 && last.Towns[k] != want {
			t.Fatalf("%s ends on %v people and has %v on the map", prov.Name, last.Towns[k], want)
		}
	}
}

// What the history is played with is the map's own setting where the
// history makes the map, and none of its business where it does not.
func TestTheMapFollowsItsHistory(t *testing.T) {
	for _, key := range []string{"historyCenturies", "historyTurmoil", "fantasyRaces", "freeHistory"} {
		v := 0.0
		if key == "historyCenturies" {
			v = 8
		}
		if key == "historyTurmoil" {
			v = 0.9
		}
		if got := keysChanged(t, key, v); !got["countries"] || !got["trade1"] || !got["history"] || got["resources"] {
			t.Errorf("with the history making the map, %s changed the keys of %v", key, got)
		}
		if key == "freeHistory" {
			continue
		}
		if got := keysChangedIn(t, classic(), key, v); got["countries"] || got["trade1"] {
			t.Errorf("with the map drawn first, %s changed the keys of %v", key, got)
		}
	}
	// A history of no centuries makes no map: the switch is nothing then.
	still := stagetest.Small()
	still.HistoryCenturies = 0
	if got := keysChangedIn(t, still, "freeHistory", 0); len(got) != 0 {
		t.Errorf("without a history, the switch changed the keys of %v", got)
	}
	if stages.Free(still) || !stages.Free(stagetest.Small()) || stages.Free(classic()) {
		t.Error("which recipes have a history that makes the map")
	}
}

// The map drawn first is the map of a world whose history is fitted to it.
func TestTheMapDrawnFirstStands(t *testing.T) {
	p := classic()
	out := stagetest.Run(t, p, "history")
	co := checkCountries(t, out)
	h := out["history"].(*world.History)
	if h.Free || co.Told != nil || len(co.Table) != p.CountryCount {
		t.Fatalf("free %v, %d countries of %d", h.Free, len(co.Table), p.CountryCount)
	}
	if n := len(co.Cities); n > p.CityCount {
		t.Fatalf("%d cities of %d", n, p.CityCount)
	}
}
