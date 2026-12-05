package api_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"planet/internal/api"
	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
)

func newServer(t *testing.T) (*httptest.Server, *api.Server) {
	t.Helper()
	runner := pipeline.NewRunner(stages.New(), pipeline.NewCache(2<<30), 2, nil)
	s := api.New(runner, nil, nil)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, s
}

func body(p pipeline.Params, extra map[string]any) io.Reader {
	raw, _ := json.Marshal(p)
	var m map[string]any
	json.Unmarshal(raw, &m)
	for k, v := range extra {
		m[k] = v
	}
	raw, _ = json.Marshal(m)
	return bytes.NewReader(raw)
}

func getJSON(t *testing.T, resp *http.Response, err error, into any) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d: %s", resp.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, raw)
	}
}

func get(t *testing.T, url string) (*http.Response, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

type event struct {
	Type  string  `json:"type"`
	Stage string  `json:"stage"`
	Key   string  `json:"key"`
	N     int     `json:"n"`
	Myr   float64 `json:"myr"`
	Error string  `json:"error"`
}

// runJob starts a job and follows its WebSocket to the end.
func runJob(t *testing.T, ts *httptest.Server, p pipeline.Params, through string) (map[string]string, []event) {
	t.Helper()
	var started struct {
		JobID string            `json:"jobId"`
		Keys  map[string]string `json:"keys"`
	}
	resp, err := http.Post(ts.URL+"/api/jobs", "application/json", body(p, map[string]any{"through": through}))
	getJSON(t, resp, err, &started)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/api/jobs/"+started.JobID+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	var events []event
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			break
		}
		var e event
		if err := json.Unmarshal(data, &e); err != nil {
			t.Fatalf("bad event %s", data)
		}
		events = append(events, e)
		if e.Type == "finished" || e.Type == "error" || e.Type == "cancelled" {
			break
		}
	}
	return started.Keys, events
}

func TestPlanJobEventsAndLayers(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()

	var schema struct {
		Params []pipeline.ParamSpec `json:"params"`
		Stages []string             `json:"stages"`
		Final  string               `json:"final"`
	}
	resp, err := http.Get(ts.URL + "/api/schema")
	getJSON(t, resp, err, &schema)
	// The trade runs twice: with open borders before the history, and last of all under the diplomacy.
	if len(schema.Params) < 20 || schema.Final != "trade" || len(schema.Stages) != 19 || schema.Stages[14] != "trade1" || schema.Stages[18] != "trade" {
		t.Fatalf("schema: %d params, stages %v", len(schema.Params), schema.Stages)
	}

	var plan pipeline.PlanResult
	resp, err = http.Post(ts.URL+"/api/plan", "application/json", body(p, nil))
	getJSON(t, resp, err, &plan)
	if len(plan.Keys) != 19 || plan.Cached["drift"] {
		t.Fatalf("fresh plan: %+v", plan.Cached)
	}

	// The final stage, the trade under the diplomacy: every stage runs, the
	// side stage (nature) and the first pass of the trade too.
	keys, events := runJob(t, ts, p, schema.Final)
	last := events[len(events)-1]
	if last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}
	// A job runs what its last stage reads; the resources get one of their own.
	_, more := runJob(t, ts, p, "resources")
	events = append(events, more...)
	started, done, frames := map[string]bool{}, map[string]bool{}, 0
	for _, e := range events {
		switch e.Type {
		case "started":
			started[e.Stage] = true
		case "done":
			done[e.Stage] = true
			if e.Key != keys[e.Stage] {
				t.Fatalf("event key mismatch for %s", e.Stage)
			}
		case "frame":
			frames++
		}
	}
	for _, s := range schema.Stages {
		if !started[s] || !done[s] {
			t.Fatalf("stage %s: started=%v done=%v", s, started[s], done[s])
		}
	}
	if frames != 4 {
		t.Fatalf("want 4 drift frames announced, got %d", frames)
	}

	resp, err = http.Post(ts.URL+"/api/plan", "application/json", body(p, nil))
	getJSON(t, resp, err, &plan)
	for s, c := range plan.Cached {
		if !c {
			t.Fatalf("stage %s not cached after the job", s)
		}
	}

	// A downstream tweak reruns only downstream stages.
	q := p
	q.RiverThreshold = 900
	_, events = runJob(t, ts, q, "countries")
	for _, e := range events {
		if e.Type == "started" && e.Stage != "hydrology" && e.Stage != "biomes" && e.Stage != "habitability" && e.Stage != "resources" && e.Stage != "nature" && e.Stage != "countries" {
			t.Fatalf("stage %s reran after a river-threshold tweak", e.Stage)
		}
	}

	var man struct {
		Stage    string  `json:"stage"`
		RadiusKm float64 `json:"radiusKm"`
		Layers   []struct {
			Name string `json:"name"`
		} `json:"layers"`
		SeaLevel *float64 `json:"seaLevel"`
		Frames   *struct {
			Count int `json:"count"`
		} `json:"frames"`
		Plates []map[string]any `json:"plates"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["erosion"] + "/manifest")
	getJSON(t, resp, err, &man)
	if man.Stage != "erosion" || man.SeaLevel == nil || len(man.Layers) != 3 || man.RadiusKm != p.RadiusKm() {
		t.Fatalf("erosion manifest: %+v", man)
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["drift"] + "/manifest")
	getJSON(t, resp, err, &man)
	if man.Frames == nil || man.Frames.Count != 4 || len(man.Plates) == 0 || man.RadiusKm != 6371 {
		t.Fatalf("drift manifest: %+v", man)
	}

	r, png := get(t, ts.URL+"/api/stages/"+keys["erosion"]+"/layers/elevation?size=256")
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("layer: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	if !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("layers must be cacheable forever, got %q", r.Header.Get("Cache-Control"))
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["erosion"]+"/layers/biome"); r.StatusCode != 404 {
		t.Fatalf("unknown layer: %d", r.StatusCode)
	}
	for _, size := range []string{"77777", "2050", "16384", "abc"} {
		if r, _ := get(t, ts.URL+"/api/stages/"+keys["erosion"]+"/layers/elevation?size="+size); r.StatusCode != 400 {
			t.Fatalf("size %s must be refused, got %d", size, r.StatusCode)
		}
	}
	// The largest size, twice the "high quality" one.
	r, png = get(t, ts.URL+"/api/stages/"+keys["hydrology"]+"/layers/mask?size=8192")
	if r.StatusCode != 200 || len(png) < 24 || binary.BigEndian.Uint32(png[16:20]) != 8192 || binary.BigEndian.Uint32(png[20:24]) != 4096 {
		t.Fatalf("8192-wide layer: status %d, %d bytes", r.StatusCode, len(png))
	}
	if r, _ := get(t, ts.URL+"/api/stages/nope/manifest"); r.StatusCode != 404 {
		t.Fatalf("unknown key: %d", r.StatusCode)
	}
	if r, png := get(t, ts.URL+"/api/stages/"+keys["drift"]+"/frames/2?layer=plate"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("frame: %d", r.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["drift"]+"/frames/99"); r.StatusCode != 404 {
		t.Fatalf("missing frame: %d", r.StatusCode)
	}
	var rivers struct {
		Rivers []struct {
			Order  int          `json:"order"`
			Points [][3]float64 `json:"points"`
		} `json:"rivers"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["hydrology"] + "/rivers")
	getJSON(t, resp, err, &rivers)
	if len(rivers.Rivers) == 0 || len(rivers.Rivers[0].Points) < 2 {
		t.Fatal("no river polylines")
	}

	var hab struct {
		Stage  string `json:"stage"`
		Layers []struct {
			Name string `json:"name"`
		} `json:"layers"`
		Stats struct {
			MeanScore    float64            `json:"meanScore"`
			LimitedByPct map[string]float64 `json:"limitedByPct"`
		} `json:"stats"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["habitability"] + "/manifest")
	getJSON(t, resp, err, &hab)
	if hab.Stage != "habitability" || len(hab.Layers) != 2 || hab.Stats.MeanScore <= 0 || len(hab.Stats.LimitedByPct) != 4 {
		t.Fatalf("habitability manifest: %+v", hab)
	}
	for _, layer := range []string{"habitability", "limit"} {
		if r, png := get(t, ts.URL+"/api/stages/"+keys["habitability"]+"/layers/"+layer+"?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
			t.Fatalf("layer %s: %d", layer, r.StatusCode)
		}
	}
	if r, raw := get(t, ts.URL+"/api/habitability/default"); r.StatusCode != 200 || !json.Valid(raw) || !bytes.Contains(raw, []byte(`"riverDischarge"`)) {
		t.Fatalf("habitability settings: %d", r.StatusCode)
	}

	var countries struct {
		Stage  string `json:"stage"`
		Layers []struct {
			Name string `json:"name"`
		} `json:"layers"`
		Countries []struct {
			ID      int     `json:"id"`
			Lon     float64 `json:"lon"`
			Lat     float64 `json:"lat"`
			AreaKm2 float64 `json:"areaKm2"`
			Name    string  `json:"name"`
			Capital string  `json:"capital"`
			Color   *int    `json:"color"`
		} `json:"countries"`
		Cities []struct {
			Name    string  `json:"name"`
			Lon     float64 `json:"lon"`
			Country *int    `json:"country"`
		} `json:"cities"`
		Stats struct {
			Countries  int     `json:"countries"`
			ClaimedPct float64 `json:"claimedPct"`
		} `json:"stats"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/manifest")
	getJSON(t, resp, err, &countries)
	if countries.Stage != "countries" || len(countries.Layers) != 3 || countries.Layers[0].Name != "country" || countries.Layers[1].Name != "population" || countries.Layers[2].Name != "culture" {
		t.Fatalf("countries manifest: %+v", countries)
	}
	if n := len(countries.Countries); n < 2 || countries.Stats.Countries != n || countries.Stats.ClaimedPct <= 0 {
		t.Fatalf("countries manifest lists %d countries, stats %+v", n, countries.Stats)
	}
	if first := countries.Countries[0]; first.ID != 1 || first.AreaKm2 <= 0 || first.Color == nil || first.Name == "" || first.Capital == "" {
		t.Fatalf("first country: %+v", first)
	}
	if len(countries.Cities) == 0 || countries.Cities[0].Name == "" || countries.Cities[0].Country == nil {
		t.Fatalf("countries manifest lists %d cities: %+v", len(countries.Cities), countries.Cities)
	}
	if r, png := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/layers/country?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("layer country: %d", r.StatusCode)
	}

	// People, roads and place names ride along with the countries.
	var atlas struct {
		Countries []struct {
			Population        float64 `json:"population"`
			CapitalPopulation float64 `json:"capitalPopulation"`
		} `json:"countries"`
		Cities []struct {
			Population float64 `json:"population"`
		} `json:"cities"`
		Features []struct {
			Kind string  `json:"kind"`
			Name string  `json:"name"`
			Size float64 `json:"size"`
		} `json:"features"`
		Cultures []struct {
			ID       int     `json:"id"`
			Name     string  `json:"name"`
			Speakers float64 `json:"speakers"`
		} `json:"cultures"`
		Sights []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
			Note string `json:"note"`
		} `json:"sights"`
		Stats struct {
			Population float64 `json:"population"`
			RoadKm     float64 `json:"roadKm"`
			Places     int     `json:"places"`
			Cultures   int     `json:"cultures"`
			Sights     int     `json:"sights"`
		} `json:"stats"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/manifest")
	getJSON(t, resp, err, &atlas)
	if atlas.Stats.Population != 500e6 || atlas.Countries[0].Population <= 0 || atlas.Countries[0].CapitalPopulation <= 0 || atlas.Cities[0].Population <= 0 {
		t.Fatalf("population: stats %+v, first country %+v, first city %+v", atlas.Stats, atlas.Countries[0], atlas.Cities[0])
	}
	if len(atlas.Features) == 0 || atlas.Stats.Places != len(atlas.Features) || atlas.Features[0].Name == "" || atlas.Features[0].Kind == "" || atlas.Features[0].Size <= 0 {
		t.Fatalf("place names: %d listed, stats %+v", len(atlas.Features), atlas.Stats)
	}
	if len(atlas.Cultures) == 0 || atlas.Stats.Cultures != len(atlas.Cultures) || atlas.Cultures[0].ID != 1 || atlas.Cultures[0].Name == "" || atlas.Cultures[0].Speakers <= 0 {
		t.Fatalf("cultures: %+v, stats %+v", atlas.Cultures, atlas.Stats)
	}
	if len(atlas.Sights) == 0 || atlas.Stats.Sights != len(atlas.Sights) || atlas.Sights[0].Kind == "" || atlas.Sights[0].Name == "" || atlas.Sights[0].Note == "" {
		t.Fatalf("sights: %d listed, stats %+v", len(atlas.Sights), atlas.Stats)
	}
	if r, png := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/layers/culture?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("layer culture: %d", r.StatusCode)
	}
	var roads struct {
		Roads []struct {
			Points [][2]float64 `json:"points"`
		} `json:"roads"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/roads")
	getJSON(t, resp, err, &roads)
	if len(roads.Roads) == 0 || len(roads.Roads[0].Points) < 2 || atlas.Stats.RoadKm <= 0 {
		t.Fatalf("%d roads, %v km", len(roads.Roads), atlas.Stats.RoadKm)
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["erosion"]+"/roads"); r.StatusCode != 404 {
		t.Fatalf("roads from another stage: %d, want 404", r.StatusCode)
	}

	// Resources, ports and sea lanes ride along too.
	var trade struct {
		Countries []struct {
			CapitalPort bool                `json:"capitalPort"`
			Resources   *map[string]float64 `json:"resources"`
		} `json:"countries"`
		Cities []struct {
			Port bool `json:"port"`
		} `json:"cities"`
		Ports []struct {
			Site    *int     `json:"site"`
			Lon     *float64 `json:"lon"`
			Harbour *float64 `json:"harbour"`
		} `json:"ports"`
		Deposits []struct {
			Key      string  `json:"key"`
			Kind     string  `json:"kind"`
			What     string  `json:"what"`
			Name     string  `json:"name"`
			Richness float64 `json:"richness"`
			Country  *int    `json:"country"`
			Note     string  `json:"note"`
		} `json:"deposits"`
		Stats struct {
			Ports    *int     `json:"ports"`
			LaneKm   *float64 `json:"laneKm"`
			Deposits *int     `json:"deposits"`
		} `json:"stats"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/manifest")
	getJSON(t, resp, err, &trade)
	if trade.Stats.Ports == nil || trade.Stats.LaneKm == nil || trade.Stats.Deposits == nil ||
		*trade.Stats.Ports != len(trade.Ports) || *trade.Stats.Deposits != len(trade.Deposits) || len(trade.Ports) < 2 || len(trade.Deposits) == 0 {
		t.Fatalf("trade stats %+v: %d ports, %d deposits", trade.Stats, len(trade.Ports), len(trade.Deposits))
	}
	if r := trade.Countries[0].Resources; r == nil || len(*r) != 4 {
		t.Fatalf("the first country's resources: %v", r)
	}
	marked := 0
	for _, c := range trade.Countries {
		if c.CapitalPort {
			marked++
		}
	}
	for _, c := range trade.Cities {
		if c.Port {
			marked++
		}
	}
	if p := trade.Ports[0]; marked != len(trade.Ports) || p.Site == nil || p.Lon == nil || p.Harbour == nil || *p.Harbour < 0 || *p.Harbour > 1 {
		t.Fatalf("%d towns marked as ports, %d ports; the first %+v", marked, len(trade.Ports), p)
	}
	if d := trade.Deposits[0]; d.Key == "" || d.Kind == "" || d.What == "" || d.Name == "" || d.Note == "" || d.Country == nil || d.Richness <= 0 {
		t.Fatalf("the first deposit: %+v", d)
	}
	var network struct {
		Roads []struct {
			Points [][2]float64 `json:"points"`
		} `json:"roads"`
		Lanes *[]struct {
			Points [][2]float64 `json:"points"`
		} `json:"lanes"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/roads")
	getJSON(t, resp, err, &network)
	if network.Lanes == nil || len(*network.Lanes) == 0 || len((*network.Lanes)[0].Points) < 2 || *trade.Stats.LaneKm <= 0 {
		t.Fatalf("sea lanes: %v, %v km", network.Lanes, *trade.Stats.LaneKm)
	}
	// A route from the first port, by road to its harbour and on by sea, to
	// each other port until one is found that goes by sea.
	type leg struct {
		Mode   string       `json:"mode"`
		Km     float64      `json:"km"`
		Points [][2]float64 `json:"points"`
	}
	var way struct {
		Found  bool         `json:"found"`
		Km     float64      `json:"km"`
		RoadKm float64      `json:"roadKm"`
		SeaKm  float64      `json:"seaKm"`
		Points [][2]float64 `json:"points"`
		Legs   []leg        `json:"legs"`
		Via    []int        `json:"via"`
	}
	bySea := false
	for _, p := range trade.Ports[1:] {
		resp, err = http.Get(fmt.Sprintf("%s/api/stages/%s/route?from=%d&to=%d", ts.URL, keys["countries"], *trade.Ports[0].Site, *p.Site))
		getJSON(t, resp, err, &way)
		if way.Found && way.SeaKm > 0 {
			bySea = true
			break
		}
	}
	if !bySea || way.Km != way.RoadKm+way.SeaKm || len(way.Points) < 2 || len(way.Legs) == 0 || way.Via == nil {
		t.Fatalf("no route by sea between ports: %+v", way)
	}
	for k, l := range way.Legs {
		if (l.Mode != "road" && l.Mode != "sea") || (k > 0 && l.Mode == way.Legs[k-1].Mode) || len(l.Points) < 2 {
			t.Fatalf("legs %+v", way.Legs)
		}
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/route?from=0&to=99999"); r.StatusCode != 400 {
		t.Fatalf("a route to no town: %d, want 400", r.StatusCode)
	}
	if r, png := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/layers/population?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("layer population: %d", r.StatusCode)
	}

	// The climate stage lists the Köppen classes and serves them as a layer.
	var zones struct {
		Koppen []struct {
			ID   int    `json:"id"`
			Code string `json:"code"`
		} `json:"koppen"`
	}
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["climate"] + "/manifest")
	getJSON(t, resp, err, &zones)
	if len(zones.Koppen) != 30 || zones.Koppen[0].Code != "Af" || zones.Koppen[29].Code != "EF" {
		t.Fatalf("climate manifest lists %d Köppen classes", len(zones.Koppen))
	}
	for _, layer := range []string{"koppen", "ice"} {
		if r, png := get(t, ts.URL+"/api/stages/"+keys["climate"]+"/layers/"+layer+"?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
			t.Fatalf("layer %s: %d", layer, r.StatusCode)
		}
	}

	// The final climate has twelve months and a layer for each; the climate
	// before erosion has none.
	type monthly struct {
		Months int `json:"months"`
		Layers []struct {
			Name   string  `json:"name"`
			Format string  `json:"format"`
			Max    float64 `json:"max"`
			Unit   string  `json:"unit"`
		} `json:"layers"`
	}
	var year, draft monthly
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["climate"] + "/manifest")
	getJSON(t, resp, err, &year)
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["climate1"] + "/manifest")
	getJSON(t, resp, err, &draft)
	listed := map[string]bool{}
	for _, l := range year.Layers {
		listed[l.Name] = true
		if l.Name == "precipitation07" && (l.Format != "gray16" || l.Max != 2000 || l.Unit != "mm/month") {
			t.Fatalf("a month of rain is served as %+v", l)
		}
	}
	if year.Months != 12 || !listed["temperature01"] || !listed["temperature12"] || !listed["precipitation01"] || !listed["precipitation12"] || listed["temperature13"] {
		t.Fatalf("climate manifest: %d months, layers %v", year.Months, listed)
	}
	if draft.Months != 0 || len(draft.Layers) != len(year.Layers)-24 {
		t.Fatalf("the climate before erosion lists %d months and %d layers (the final one %d)", draft.Months, len(draft.Layers), len(year.Layers))
	}
	for _, layer := range []string{"temperature01", "precipitation12"} {
		if r, png := get(t, ts.URL+"/api/stages/"+keys["climate"]+"/layers/"+layer+"?size=256"); r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
			t.Fatalf("layer %s: %d", layer, r.StatusCode)
		}
		if r, _ := get(t, ts.URL+"/api/stages/"+keys["climate1"]+"/layers/"+layer+"?size=256"); r.StatusCode != 404 {
			t.Fatalf("layer %s before erosion: %d, want 404", layer, r.StatusCode)
		}
	}

	// Exports for use outside the app, asked for by any key of the world.
	r, png = get(t, ts.URL+"/api/export/heightmap?size=2048&key="+keys["biomes"])
	if r.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) || png[24] != 16 || png[25] != 0 {
		t.Fatalf("heightmap: status %d, bit depth %d, colour type %d", r.StatusCode, png[24], png[25])
	}
	if w := binary.BigEndian.Uint32(png[16:20]); w != 2048 {
		t.Fatalf("heightmap is %d wide, want 2048", w)
	}
	if cd := r.Header.Get("Content-Disposition"); !strings.Contains(cd, "terra-heightmap-2048.png") {
		t.Fatalf("heightmap file name: %q", cd)
	}
	r, raw := get(t, ts.URL+"/api/export/vector?format=geojson&key="+keys["countries"])
	var fc struct {
		Type     string `json:"type"`
		Features []struct {
			Properties map[string]any `json:"properties"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &fc); r.StatusCode != 200 || err != nil || fc.Type != "FeatureCollection" {
		t.Fatalf("geojson: status %d, %v", r.StatusCode, err)
	}
	kinds := map[string]int{}
	for _, f := range fc.Features {
		kind, _ := f.Properties["kind"].(string)
		kinds[kind]++
	}
	for _, kind := range []string{"land", "coast", "country", "border", "river", "road", "sealane", "capital", "city", "port", "place", "nameline", "sight", "deposit"} {
		if kinds[kind] == 0 {
			t.Fatalf("geojson has no %s: %v", kind, kinds)
		}
	}
	if r, svg := get(t, ts.URL+"/api/export/vector?format=svg&key="+keys["countries"]); r.StatusCode != 200 || !bytes.Contains(svg, []byte("<svg")) || !bytes.Contains(svg, []byte("<textPath")) || !bytes.Contains(svg, []byte(`id="sea-routes"`)) || !strings.Contains(r.Header.Get("Content-Disposition"), "terra-map.svg") {
		t.Fatalf("svg: status %d, %q", r.StatusCode, r.Header.Get("Content-Disposition"))
	}
	// Atlas pages: sized in mm for the paper, named after the style and paper.
	for _, c := range []struct{ query, file, size string }{
		{"", "terra-parchment-a3.svg", `width="420mm" height="297mm"`},
		{"&style=ink&paper=a1&orient=portrait", "terra-ink-a1.svg", `width="594mm" height="841mm"`},
		{"&style=hex&paper=letter&hexes=24&bbox=170,-40,-150,10&title=Isles", "terra-hex-letter.svg", `<title>Isles</title>`},
	} {
		r, svg := get(t, ts.URL+"/api/export/atlas?key="+keys["countries"]+c.query)
		if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/svg+xml" || !strings.Contains(r.Header.Get("Content-Disposition"), c.file) || !bytes.Contains(svg, []byte(c.size)) {
			t.Fatalf("atlas %q: status %d, %q, %s", c.query, r.StatusCode, r.Header.Get("Content-Disposition"), svg[:min(300, len(svg))])
		}
	}
	for url, want := range map[string]int{
		"/api/export/vector?format=pdf&key=" + keys["countries"]:    400,
		"/api/export/vector?format=svg&key=nope":                    404,
		"/api/export/heightmap?size=1000&key=" + keys["erosion"]:    400,
		"/api/export/heightmap?key=nope":                            404,
		"/api/export/atlas?style=oil&key=" + keys["countries"]:      400,
		"/api/export/atlas?paper=b5&key=" + keys["countries"]:       400,
		"/api/export/atlas?hexes=2&key=" + keys["countries"]:        400,
		"/api/export/atlas?hexes=lots&key=" + keys["countries"]:     400,
		"/api/export/atlas?bbox=1,2,3&key=" + keys["countries"]:     400,
		"/api/export/atlas?bbox=0,10,20,5&key=" + keys["countries"]: 400,
		"/api/export/atlas?key=nope":                                404,
	} {
		if r, _ := get(t, ts.URL+url); r.StatusCode != want {
			t.Fatalf("%s: status %d, want %d", url, r.StatusCode, want)
		}
	}
}

func upload(t *testing.T, url, name string, data []byte) (*http.Response, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	f, _ := mw.CreateFormFile("file", name)
	f.Write(data)
	mw.Close()
	resp, err := http.Post(url, mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

// The M8 gate: export → import → every layer is byte-identical.
func TestExportImportIsByteIdentical(t *testing.T) {
	a, _ := newServer(t)
	p := stagetest.Small()
	keys, events := runJob(t, a, p, "biomes")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	r, file := get(t, a.URL+"/api/export?kind=full&frames=1&key="+keys["biomes"])
	if r.StatusCode != 200 || !bytes.HasPrefix(file, []byte("PK")) {
		t.Fatalf("export: %d", r.StatusCode)
	}
	if !strings.Contains(r.Header.Get("Content-Disposition"), ".planet") {
		t.Fatalf("export should download as a .planet file: %q", r.Header.Get("Content-Disposition"))
	}

	b, _ := newServer(t) // a cold server: nothing cached
	resp, raw := upload(t, b.URL+"/api/import", "world.planet", file)
	if resp.StatusCode != 200 {
		t.Fatalf("import: %d %s", resp.StatusCode, raw)
	}
	var imp struct {
		Kind string              `json:"kind"`
		Plan pipeline.PlanResult `json:"plan"`
	}
	json.Unmarshal(raw, &imp)
	if imp.Kind != "full" || !imp.Plan.Cached["drift"] || !imp.Plan.Cached["surface"] || !imp.Plan.Cached["erosion"] || imp.Plan.Cached["climate"] {
		t.Fatalf("after import: %+v", imp.Plan.Cached)
	}
	// An upload must never be served to people generating the same recipe:
	// imported data lives under keys tied to the file's content.
	if imp.Plan.Params.ImportID == "" || imp.Plan.Keys["drift"] == keys["drift"] || imp.Plan.Keys["biomes"] == keys["biomes"] {
		t.Fatal("imported data shares cache keys with a generated world")
	}
	var natural pipeline.PlanResult
	nresp, nerr := http.Post(b.URL+"/api/plan", "application/json", body(p, nil))
	getJSON(t, nresp, nerr, &natural)
	if natural.Keys["drift"] != keys["drift"] || natural.Cached["drift"] || natural.Cached["erosion"] {
		t.Fatalf("the plain recipe sees imported data: %+v", natural.Cached)
	}
	bkeys := imp.Plan.Keys
	_, events = runJob(t, b, imp.Plan.Params, "biomes")
	for _, e := range events {
		if e.Type == "started" && (e.Stage == "drift" || e.Stage == "erosion" || e.Stage == "surface" || e.Stage == "supercontinent") {
			t.Fatalf("stage %s was recomputed after a full import", e.Stage)
		}
	}
	for _, stage := range []string{"drift", "surface", "erosion", "climate", "hydrology", "biomes"} {
		var man struct {
			Layers []struct {
				Name string `json:"name"`
			} `json:"layers"`
		}
		resp, err := http.Get(a.URL + "/api/stages/" + keys[stage] + "/manifest")
		getJSON(t, resp, err, &man)
		for _, l := range man.Layers {
			path := fmt.Sprintf("/api/stages/%s/layers/%s?size=256", keys[stage], l.Name)
			_, x := get(t, a.URL+path)
			rb, y := get(t, b.URL+fmt.Sprintf("/api/stages/%s/layers/%s?size=256", bkeys[stage], l.Name))
			if rb.StatusCode != 200 || !bytes.Equal(x, y) {
				t.Fatalf("%s/%s differs after export → import", stage, l.Name)
			}
		}
	}
	_, x := get(t, a.URL+"/api/stages/"+keys["hydrology"]+"/rivers")
	_, y := get(t, b.URL+"/api/stages/"+bkeys["hydrology"]+"/rivers")
	if !bytes.Equal(x, y) {
		t.Fatal("rivers differ after export → import")
	}
	_, x = get(t, a.URL+"/api/stages/"+keys["drift"]+"/frames/1")
	_, y = get(t, b.URL+"/api/stages/"+bkeys["drift"]+"/frames/1")
	if !bytes.Equal(x, y) {
		t.Fatal("drift frames differ after export → import")
	}

	// The recipe is tiny and imports as params only. Exported from the
	// imported world it is the plain recipe again, with no import id.
	r, recipe := get(t, b.URL+"/api/export?kind=recipe&key="+bkeys["biomes"])
	if r.StatusCode != 200 || len(recipe) > 4096 || strings.Contains(string(recipe), "importId") {
		t.Fatalf("recipe export: %d, %d bytes: %s", r.StatusCode, len(recipe), recipe)
	}
	resp, raw = upload(t, b.URL+"/api/import", "world.planet.json", recipe)
	json.Unmarshal(raw, &imp)
	if resp.StatusCode != 200 || imp.Kind != "recipe" || imp.Plan.Keys["drift"] != keys["drift"] {
		t.Fatalf("recipe import: %d %s", resp.StatusCode, raw)
	}
}

func TestImportRejectsBadUploads(t *testing.T) {
	ts, s := newServer(t)
	if resp, _ := upload(t, ts.URL+"/api/import", "x.planet", []byte("PK\x03\x04 not really a zip")); resp.StatusCode != 400 {
		t.Fatalf("junk zip: %d", resp.StatusCode)
	}
	if resp, _ := upload(t, ts.URL+"/api/import", "x.json", []byte(`{"format":"something else"}`)); resp.StatusCode != 400 {
		t.Fatalf("junk json: %d", resp.StatusCode)
	}
	s.MaxUpload = 1024
	if resp, _ := upload(t, ts.URL+"/api/import", "big.planet", bytes.Repeat([]byte("a"), 1<<20)); resp.StatusCode != 413 {
		t.Fatalf("oversized upload: %d", resp.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/export?kind=full&key=unknown"); r.StatusCode != 404 {
		t.Fatalf("export of an unknown key: %d", r.StatusCode)
	}
}

func TestCancelJob(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.Seed = "cancel me"
	p.DriftSteps = 500
	var started struct {
		JobID string `json:"jobId"`
	}
	resp, err := http.Post(ts.URL+"/api/jobs", "application/json", body(p, map[string]any{"through": "drift"}))
	getJSON(t, resp, err, &started)
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/jobs/"+started.JobID, nil)
	del, err := http.DefaultClient.Do(req)
	if err != nil || del.StatusCode != 204 {
		t.Fatalf("cancel: %v %v", err, del)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/api/jobs/"+started.JobID+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	lastType := ""
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			break
		}
		var e event
		json.Unmarshal(data, &e)
		lastType = e.Type
	}
	if lastType != "cancelled" {
		t.Fatalf("job ended with %q, want cancelled", lastType)
	}
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/api/jobs/does-not-exist", nil)
	if del, _ := http.DefaultClient.Do(req); del.StatusCode != 404 {
		t.Fatalf("cancel of unknown job: %d", del.StatusCode)
	}
	if resp, _ := http.Post(ts.URL+"/api/jobs", "application/json", strings.NewReader(`{"through":"nope"}`)); resp.StatusCode != 400 {
		t.Fatalf("unknown stage: %d", resp.StatusCode)
	}
	if resp, _ := http.Post(ts.URL+"/api/plan", "application/json", strings.NewReader(`{not json`)); resp.StatusCode != 400 {
		t.Fatalf("bad body: %d", resp.StatusCode)
	}
}

// Stages are evicted one at a time, so a world can lose its drift while its
// biomes stay cached. Export must then rebuild what is missing.
func TestExportRecomputesEvictedStages(t *testing.T) {
	runner := pipeline.NewRunner(stages.New(), pipeline.NewCache(1), 2, nil) // a 1-byte budget keeps only the newest entry
	ts := httptest.NewServer(api.New(runner, nil, nil).Handler())
	t.Cleanup(ts.Close)
	keys, events := runJob(t, ts, stagetest.Small(), "biomes")
	if events[len(events)-1].Type != "finished" {
		t.Fatal("generation failed")
	}
	if runner.Cache().Has(keys["drift"]) {
		t.Fatal("test setup: drift should have been evicted")
	}
	r, file := get(t, ts.URL+"/api/export?kind=full&key="+keys["biomes"])
	if r.StatusCode != 200 || !bytes.HasPrefix(file, []byte("PK")) {
		t.Fatalf("export after eviction: %d %s", r.StatusCode, file[:min(200, len(file))])
	}
}
