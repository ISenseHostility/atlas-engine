package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"planet/internal/api"
	"planet/internal/stages/stagetest"
)

func TestExploreASeed(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.Sketch = "s1:0.1" // ignored: the explorer looks at what the seed makes
	look := func() api.Explored {
		t.Helper()
		resp, err := http.Post(ts.URL+"/api/explore", "application/json", body(p, nil))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("explore: %d", resp.StatusCode)
		}
		var e api.Explored
		if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := look()
	if e.Seed != p.Seed || !strings.HasPrefix(e.Thumb, "data:image/png;base64,") {
		t.Fatalf("seed %q, thumb %.30s", e.Seed, e.Thumb)
	}
	if st := e.Stats; st.LandPct < 15 || st.LandPct > 50 || st.Continents+st.Islands == 0 {
		t.Fatalf("stats %+v", st)
	}
	// A second look is served from the cache, the same.
	if again := look(); again.Thumb != e.Thumb || again.Stats != e.Stats {
		t.Fatal("a second look differs")
	}
}
