package api_test

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"planet/internal/stages/stagetest"
	"planet/internal/travel"
)

func TestJourneyProfile(t *testing.T) {
	ts, _ := newServer(t)
	keys, events := runJob(t, ts, stagetest.Small(), "countries")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	r, raw := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/profile?from=1&to=18")
	if r.StatusCode != 200 {
		t.Fatalf("profile answered %d: %s", r.StatusCode, raw)
	}
	var p travel.Profile
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if !p.Found || p.Km <= 0 || len(p.Samples) < 2 || len(p.Months) != 12 || len(p.Marks) < 2 {
		t.Fatalf("profile: found %v, %v km, %d samples, %d months, %d marks", p.Found, p.Km, len(p.Samples), len(p.Months), len(p.Marks))
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/profile?from=1&to=x"); r.StatusCode != 400 {
		t.Fatalf("a bad town answered %d", r.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["erosion"]+"/profile?from=1&to=2"); r.StatusCode != 404 {
		t.Fatalf("another stage's key answered %d", r.StatusCode)
	}
}

// A way may be told to keep out of countries, by id; the answer says which.
func TestJourneyAvoidsCountries(t *testing.T) {
	ts, _ := newServer(t)
	keys, events := runJob(t, ts, stagetest.Small(), "chronicle")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	base := ts.URL + "/api/stages/" + keys["countries"]
	for from := 0; from < 30; from++ {
		var p travel.Profile
		r, raw := get(t, fmt.Sprintf("%s/profile?from=%d&to=%d", base, from, from+31))
		if r.StatusCode != 200 || json.Unmarshal(raw, &p) != nil {
			t.Fatalf("profile answered %d: %s", r.StatusCode, raw)
		}
		if !p.Found || p.Borders == nil || p.Sailings == nil || !p.Nights {
			continue
		}
		last := 0
		if len(p.Borders) > 0 {
			last = p.Borders[len(p.Borders)-1].To
		}
		for _, b := range p.Borders {
			if b.To == p.Home || b.To == last {
				continue
			}
			var q travel.Profile
			r, raw := get(t, fmt.Sprintf("%s/profile?from=%d&to=%d&avoid=%d", base, from, from+31, b.To))
			if r.StatusCode != 200 || json.Unmarshal(raw, &q) != nil {
				t.Fatalf("profile round %d answered %d: %s", b.To, r.StatusCode, raw)
			}
			if len(q.Avoided) != 1 || q.Avoided[0] != b.To {
				t.Fatalf("avoided %v, asked for %d", q.Avoided, b.To)
			}
			for _, c := range q.Borders {
				if c.To == b.To {
					t.Fatalf("the way round %s crosses into it", b.ToName)
				}
			}
			var way struct {
				Found bool    `json:"found"`
				Km    float64 `json:"km"`
			}
			r, raw = get(t, fmt.Sprintf("%s/route?from=%d&to=%d&avoid=%d", base, from, from+31, b.To))
			if r.StatusCode != 200 || json.Unmarshal(raw, &way) != nil || way.Found != q.Found || (q.Found && math.Abs(way.Km-q.Km) > 0.5) {
				t.Fatalf("route round %d answered %d: %s; the profile is %v km", b.To, r.StatusCode, raw, q.Km)
			}
			if r, _ := get(t, base+"/profile?from=1&to=18&avoid=x"); r.StatusCode != 400 {
				t.Fatalf("a bad avoid answered %d", r.StatusCode)
			}
			return
		}
	}
	t.Fatal("no journey crosses a country it could go round")
}
