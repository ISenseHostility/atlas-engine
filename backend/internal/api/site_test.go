package api_test

import (
	"archive/zip"
	"bytes"
	"io"
	"path"
	"regexp"
	"strings"
	"testing"

	"planet/internal/stages/stagetest"
)

var siteLink = regexp.MustCompile(`(?:href|src)="([^"#]+)(?:#[^"]*)?"`)

// The world as a site: a ZIP of pages that link to each other and to the
// pictures packed with them, with nothing left out and nothing broken.
func TestSiteExport(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.HistoryCenturies = 5
	keys, events := runJob(t, ts, p, "chronicle")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	r, data := get(t, ts.URL+"/api/export/site?key="+keys["chronicle"])
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "application/zip" || !strings.Contains(r.Header.Get("Content-Disposition"), "terra-site.zip") {
		t.Fatalf("site: %d %s %s", r.StatusCode, r.Header.Get("Content-Type"), r.Header.Get("Content-Disposition"))
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	count := map[string]int{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(rc)
		rc.Close()
		if len(body) == 0 {
			t.Errorf("%s is empty", f.Name)
		}
		files[f.Name] = string(body)
		count[path.Dir(f.Name)+"/*"+path.Ext(f.Name)]++
	}
	// A page for every country, with its two maps; one for each of the ten eras, with its map.
	countries := count["countries/*.html"]
	if countries < 2 || count["maps/*.svg"] != countries+1 || count["history/*.html"] != 10 || count["faiths/*.html"] == 0 || count["languages/*.html"] == 0 || count["more/*.html"] == 0 || count["flags/*.svg"] == 0 {
		t.Fatalf("the site holds %v", count)
	}
	if want := countries + count["faiths/*.html"] + count["languages/*.html"] + 10; count["maps/*.png"] != want {
		t.Errorf("%d plain maps for %d pages that show one", count["maps/*.png"], want)
	}
	for name, body := range files {
		switch path.Ext(name) {
		case ".html":
			if !strings.HasPrefix(body, "<!DOCTYPE html>") {
				t.Errorf("%s is not a page", name)
			}
			for _, m := range siteLink.FindAllStringSubmatch(body, -1) {
				if target := path.Join(path.Dir(name), m[1]); files[target] == "" {
					t.Errorf("%s links to %s, which is not in the site", name, m[1])
				}
			}
		case ".png":
			if !strings.HasPrefix(body, "\x89PNG") {
				t.Errorf("%s is not a PNG", name)
			}
		case ".svg":
			if !strings.Contains(body[:min(len(body), 400)], "<svg") {
				t.Errorf("%s is not an SVG", name)
			}
		}
	}
	front := files["index.html"]
	for _, want := range []string{`id="countries"`, `id="faiths"`, `id="languages"`, `id="history"`, `id="more"`, `src="maps/world.svg"`, "500 years ago", `href="more/calendar.html"`} {
		if !strings.Contains(front, want) {
			t.Errorf("the front page lacks %q", want)
		}
	}
	if strings.Contains(front, `href="more/languages.html"`) {
		t.Error("the languages have a chapter as well as their pages")
	}
	era := files["history/500-years-ago.html"]
	if !strings.Contains(era, `src="../maps/era-00.png"`) || !strings.Contains(era, "<h2>The states</h2>") || !strings.Contains(era, `src="../flags/state-`) {
		t.Errorf("the oldest era's page: %.600s", era)
	}

	// Without the pages of the atlas the site is the same but for them.
	r, light := get(t, ts.URL+"/api/export/site?maps=0&key="+keys["chronicle"])
	lr, err := zip.NewReader(bytes.NewReader(light), int64(len(light)))
	if r.StatusCode != 200 || err != nil {
		t.Fatalf("site without maps: %d, %v", r.StatusCode, err)
	}
	if len(lr.File) != len(zr.File)-countries || len(light) >= len(data) {
		t.Errorf("without its atlas pages the site has %d files of %d, %d bytes of %d", len(lr.File), len(zr.File), len(light), len(data))
	}
	for _, f := range lr.File {
		if strings.HasPrefix(f.Name, "countries/") {
			rc, _ := f.Open()
			body, _ := io.ReadAll(rc)
			rc.Close()
			if strings.Contains(string(body), "<h2>Map</h2>") {
				t.Errorf("%s shows a map that was left out", f.Name)
			}
		}
	}

	// A world that stops at its countries has a site too: no faiths, no history.
	short, _ := runJob(t, ts, stagetest.Small(), "countries")
	r, data = get(t, ts.URL+"/api/export/site?maps=0&key="+short["countries"])
	if r.StatusCode != 200 {
		t.Fatalf("the site of a world through its countries: %d", r.StatusCode)
	}
	for url, want := range map[string]int{"/api/export/site?maps=some&key=" + keys["chronicle"]: 400, "/api/export/site?key=nope": 404} {
		if r, _ := get(t, ts.URL+url); r.StatusCode != want {
			t.Errorf("%s: status %d, want %d", url, r.StatusCode, want)
		}
	}
}
