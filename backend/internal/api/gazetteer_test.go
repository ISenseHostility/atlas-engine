package api_test

import (
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

func TestGazetteerExport(t *testing.T) {
	ts, _ := newServer(t)
	keys, events := runJob(t, ts, stagetest.Small(), "faiths")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	r, page := get(t, ts.URL+"/api/export/gazetteer?key="+keys["faiths"])
	if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("html: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	text := string(page)
	for _, want := range []string{"<section id=\"c1\">", "<svg", "Capital", "Climate at the capital", "Faith", "Exports"} {
		if !strings.Contains(text, want) {
			t.Errorf("the gazetteer lacks %q", want)
		}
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
