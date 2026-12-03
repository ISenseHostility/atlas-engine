package api_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"planet/internal/api"
	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
)

func TestSchemaListsPresets(t *testing.T) {
	ts, _ := newServer(t)
	var schema struct {
		Presets []struct {
			ID     string         `json:"id"`
			Name   string         `json:"name"`
			About  string         `json:"about"`
			Params map[string]any `json:"params"`
		} `json:"presets"`
	}
	resp, err := http.Get(ts.URL + "/api/schema")
	getJSON(t, resp, err, &schema)
	if len(schema.Presets) < 5 {
		t.Fatalf("%d presets", len(schema.Presets))
	}
	for _, p := range schema.Presets {
		if p.ID == "" || p.Name == "" || p.About == "" || p.Params == nil {
			t.Fatalf("preset %+v", p)
		}
	}
}

func TestCountryFactsAndRoutes(t *testing.T) {
	ts, _ := newServer(t)
	keys, events := runJob(t, ts, stagetest.Small(), "countries")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}
	var man struct {
		Countries []struct {
			ID         int   `json:"id"`
			Neighbours []int `json:"neighbours"`
			Landlocked *bool `json:"landlocked"`
			Peak       *struct {
				Name   string  `json:"name"`
				Height float64 `json:"height"`
			} `json:"peak"`
			River *struct {
				Name string  `json:"name"`
				Km   float64 `json:"km"`
			} `json:"river"`
		} `json:"countries"`
		Cities []struct {
			Name string `json:"name"`
		} `json:"cities"`
	}
	resp, err := http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/manifest")
	getJSON(t, resp, err, &man)
	rivers := 0
	for _, c := range man.Countries {
		if c.Neighbours == nil || c.Landlocked == nil || c.Peak == nil || c.Peak.Name == "" || !(c.Peak.Height > 0) {
			t.Fatalf("country %d: neighbours %v, peak %+v", c.ID, c.Neighbours, c.Peak)
		}
		if c.River != nil {
			rivers++
			if c.River.Name == "" || !(c.River.Km > 0) {
				t.Fatalf("country %d: river %+v", c.ID, c.River)
			}
		}
	}
	if rivers == 0 {
		t.Fatal("no country has a named river")
	}

	towns := len(man.Countries) + len(man.Cities)
	base := ts.URL + "/api/stages/" + keys["countries"] + "/route"
	type route struct {
		Found  bool         `json:"found"`
		Km     float64      `json:"km"`
		Points [][2]float64 `json:"points"`
		Via    []int        `json:"via"`
	}
	// Some pair of towns shares a landmass; the first town has a road to at least one other.
	linked := 0
	for to := 1; to < towns; to++ {
		var r route
		resp, err := http.Get(fmt.Sprintf("%s?from=0&to=%d", base, to))
		getJSON(t, resp, err, &r)
		if r.Points == nil || r.Via == nil {
			t.Fatalf("town 0 to %d: lists must not be null: %+v", to, r)
		}
		if !r.Found {
			if r.Km != 0 || len(r.Points) != 0 {
				t.Fatalf("town 0 to %d: no road, yet %+v", to, r)
			}
			continue
		}
		linked++
		if !(r.Km > 0) || len(r.Points) < 2 {
			t.Fatalf("town 0 to %d: %+v", to, r)
		}
	}
	if linked == 0 {
		t.Fatalf("town 0 has a road to none of the %d others", towns-1)
	}
	if r, _ := get(t, base+"?from=0&to=1"); !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("a route never changes for a stage key, got %q", r.Header.Get("Cache-Control"))
	}
	for _, bad := range []string{"?from=0", "?from=a&to=1", fmt.Sprintf("?from=0&to=%d", towns), "?from=-1&to=0"} {
		if r, _ := get(t, base+bad); r.StatusCode != 400 {
			t.Fatalf("route%s: status %d, want 400", bad, r.StatusCode)
		}
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["hydrology"]+"/route?from=0&to=1"); r.StatusCode != 404 {
		t.Fatalf("a route from the hydrology stage: %d", r.StatusCode)
	}
}

func TestALinkShowsItsPlanet(t *testing.T) {
	runner := pipeline.NewRunner(stages.New(), pipeline.NewCache(2<<30), 2, nil)
	static := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html>\n<html><head>\n<title>Planet generator</title>\n</head><body><div id=\"app\"></div></body></html>\n")},
		"assets/app.js": {Data: []byte("console.log('planet')")},
	}
	s := api.New(runner, static, nil)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	// A small world, and a seed that must not get into the page as markup.
	recipe := "seed=%22%3E%3Cscript%3Ex&tectonicLevel=5&landPct=40&driftSteps=30&surfaceLevel=7"
	r, page := get(t, ts.URL+"/?"+recipe+"&utm_source=chat")
	text := string(page)
	if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("page: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	if strings.Contains(text, "<script>x") || !strings.Contains(text, "&#34;&gt;&lt;script&gt;x · Planet generator") {
		t.Fatalf("the seed is not escaped:\n%s", text)
	}
	picture := ts.URL + "/api/preview.png?" + recipe
	for _, want := range []string{
		`<meta property="og:image" content="` + strings.ReplaceAll(picture, "&", "&amp;") + `">`,
		`<meta property="og:url" content="` + ts.URL + "/?" + strings.ReplaceAll(recipe, "&", "&amp;") + `">`,
		`<meta property="og:image:width" content="1200">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		"40% land",
		`<div id="app"></div>`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the page lacks %s:\n%s", want, text)
		}
	}
	if strings.Contains(text, "utm_source") {
		t.Fatal("a query key that is not a setting got into the link tags")
	}
	if at, head := strings.Index(text, "og:image"), strings.Index(text, "</head>"); at < 0 || at > head {
		t.Fatal("the link tags must stand inside the head")
	}

	// The picture: a PNG of the size the tags promise, the same on a second call.
	r, png := get(t, picture)
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" || len(png) < 24 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("picture: %d %s, %d bytes: %s", r.StatusCode, r.Header.Get("Content-Type"), len(png), png[:min(len(png), 200)])
	}
	if w, h := binary.BigEndian.Uint32(png[16:20]), binary.BigEndian.Uint32(png[20:24]); w != 1200 || h != 630 {
		t.Fatalf("picture is %d × %d", w, h)
	}
	if _, again := get(t, picture); !bytes.Equal(png, again) {
		t.Fatal("the same link gave another picture")
	}
	// Drawing it left the world cached up to its biomes, for whoever follows the link.
	values := strings.NewReplacer("%22", `"`, "%3E", ">", "%3C", "<").Replace("\">" + "<script>x")
	p := pipeline.Defaults()
	p.Seed, p.TectonicLevel, p.LandPct, p.DriftSteps, p.SurfaceLevel = values, 5, 40, 30, 7
	plan := runner.Plan(pipeline.Normalize(p))
	if !plan.Cached["biomes"] || !plan.Cached["drift"] {
		t.Fatalf("after the picture: cached %+v", plan.Cached)
	}

	// Other files are served as they are, and a bare address shows the default planet.
	if r, js := get(t, ts.URL+"/assets/app.js"); r.StatusCode != 200 || string(js) != "console.log('planet')" {
		t.Fatalf("asset: %d %q", r.StatusCode, js)
	}
	// Behind a proxy that ends TLS the tags say https; a set address wins over both.
	req, _ := http.NewRequest("GET", ts.URL+"/index.html", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	buf.ReadFrom(resp.Body)
	resp.Body.Close()
	secure := "https" + strings.TrimPrefix(ts.URL, "http")
	if !strings.Contains(buf.String(), `content="`+secure+`/api/preview.png">`) || !strings.Contains(buf.String(), "terra · Planet generator") {
		t.Fatalf("the bare page behind a proxy:\n%s", buf.String())
	}
	s.PublicURL = "https://planet.example.org/"
	if _, page := get(t, ts.URL+"/?seed=vesper"); !strings.Contains(string(page), `content="https://planet.example.org/api/preview.png?seed=vesper">`) {
		t.Fatalf("with a public address set:\n%s", page)
	}
}
