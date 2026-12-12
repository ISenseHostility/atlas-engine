package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// loreChapters are the chapters the lore of a finished world has.
var loreChapters = []string{"sagas", "figures", "politics", "diplomacy", "religion", "peoples", "cultures", "economy", "towns", "technology", "species", "ecology", "monsters"}

// checkLore asks a world generated through its chronicle for its lore: the
// list of chapters, each chapter, what it says of a country, and the whole
// of it as data; and looks for the chapters in the gazetteer's page.
func checkLore(t *testing.T, ts *httptest.Server, keys map[string]string, gazetteer string) {
	t.Helper()
	base := ts.URL + "/api/stages/" + keys["chronicle"] + "/lore"
	var index struct {
		Chapters []struct {
			Key, Title, Intro string
			Entries           int
		}
		Stats struct{ Moments, Linked, Sagas int }
	}
	resp, err := http.Get(base)
	if resp != nil && !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("the lore is sent with Cache-Control %q", resp.Header.Get("Cache-Control"))
	}
	getJSON(t, resp, err, &index)
	if index.Stats.Moments == 0 || index.Stats.Linked == 0 {
		t.Errorf("the lore's stats: %+v", index.Stats)
	}
	have := map[string]string{}
	for _, c := range index.Chapters {
		have[c.Key] = c.Title
		if c.Title == "" || c.Intro == "" || c.Entries == 0 {
			t.Errorf("chapter %q is listed as %+v", c.Key, c)
		}
	}
	for _, key := range loreChapters {
		title, ok := have[key]
		if !ok {
			t.Errorf("the lore has no chapter %q; it has %v", key, have)
			continue
		}
		var c struct {
			Key, Title string
			Entries    []struct {
				Title, Sub string
				Lines      []string
				Facts      [][2]string
			}
		}
		resp, err := http.Get(base + "/" + key)
		getJSON(t, resp, err, &c)
		if c.Key != key || len(c.Entries) == 0 || c.Entries[0].Title == "" || len(c.Entries[0].Lines)+len(c.Entries[0].Facts) == 0 {
			t.Errorf("chapter %q: %d entries", key, len(c.Entries))
		}
		if !strings.Contains(gazetteer, "<h2>"+title+"</h2>") {
			t.Errorf("the gazetteer has no chapter %q", title)
		}
	}
	if r, _ := get(t, base+"/nonesuch"); r.StatusCode != 404 {
		t.Errorf("a chapter there is none of answered %d", r.StatusCode)
	}
	// What it says of a country.
	var of struct {
		Country  int
		Name     string
		Sections []struct {
			Key, Title string
			Lines      []string
			Facts      [][2]string
		}
	}
	resp, err = http.Get(base + "?country=1")
	getJSON(t, resp, err, &of)
	if of.Country != 1 || of.Name == "" || len(of.Sections) == 0 {
		t.Errorf("the lore of country 1: %+v", of)
	}
	for _, bad := range []string{"0", "x", "9999"} {
		if r, _ := get(t, base+"?country="+bad); r.StatusCode != 400 {
			t.Errorf("the lore of country %q answered %d", bad, r.StatusCode)
		}
	}
	// The whole of it.
	var data struct {
		Moments []struct {
			ID     int
			Kind   string
			Causes []struct {
				Moment int
				Why    string
			}
		}
		Sagas []struct {
			Title   string
			Moments []int
		}
	}
	resp, err = http.Get(base + "/data")
	getJSON(t, resp, err, &data)
	if len(data.Moments) != index.Stats.Moments || len(data.Sagas) != index.Stats.Sagas {
		t.Errorf("the lore's data: %d moments and %d sagas, the index says %+v", len(data.Moments), len(data.Sagas), index.Stats)
	}
	// The lore is the world's, whichever of its stages is asked by.
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/lore"); r.StatusCode != 200 {
		t.Errorf("the lore by the key of another stage of the same world answered %d", r.StatusCode)
	}
}
