package api_test

import (
	"encoding/json"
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
