package api_test

import (
	"net/url"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

func TestGazetteerExport(t *testing.T) {
	ts, _ := newServer(t)
	recipe := stagetest.Small()
	recipe.Notes = `[{"lon":10,"lat":20,"title":"Dragon's lair","text":"Do not go."}]`
	keys, events := runJob(t, ts, recipe, "faiths")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	r, page := get(t, ts.URL+"/api/export/gazetteer?key="+keys["faiths"])
	if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("html: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	text := string(page)
	for _, want := range []string{"<section id=\"c1\">", "<svg", "Capital", "Climate at the capital", "Faith", "Exports",
		"Wealth", "<h2>Market towns</h2>", "<h2>Languages</h2>", " family",
		"History", "<h2>Calendar</h2>", " moon)", "<h2>Disasters</h2>", "<h2>Holy places</h2>", "Pilgrims of ", "<h2>Ruins</h2>", "<h2>Towns with a past</h2>",
		"<h2>Notes</h2>", "Dragon&#39;s lair", "Do not go."} {
		if !strings.Contains(text, want) {
			t.Errorf("the gazetteer lacks %q", want)
		}
	}
	// Notes written after the world was drawn come with the request.
	_, later := get(t, ts.URL+"/api/export/gazetteer?key="+keys["faiths"]+"&notes="+url.QueryEscape(`[{"lon":1,"lat":2,"title":"A later pin"}]`))
	if !strings.Contains(string(later), "A later pin") || strings.Contains(string(later), "Do not go.") {
		t.Error("the gazetteer does not print the notes it was asked with")
	}
	if _, none := get(t, ts.URL+"/api/export/gazetteer?key="+keys["faiths"]+"&notes="); strings.Contains(string(none), "<h2>Notes</h2>") {
		t.Error("the gazetteer prints notes that were taken away")
	}
	if !strings.Contains(r.Header.Get("Content-Disposition"), "gazetteer.html") {
		t.Fatalf("download name %q", r.Header.Get("Content-Disposition"))
	}
	r, md := get(t, ts.URL+"/api/export/gazetteer?format=md&key="+keys["countries"])
	if r.StatusCode != 200 || !strings.Contains(string(md), "## ") {
		t.Fatalf("markdown: %d", r.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/export/gazetteer?format=pdf&key="+keys["faiths"]); r.StatusCode != 400 {
		t.Fatalf("a bad format answered %d", r.StatusCode)
	}
}
