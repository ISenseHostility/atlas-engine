package api_test

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// checkSkyAndScripts asks a world generated through its countries for its
// writing and its night sky, for a page and a flag lettered in its scripts,
// for the races of its countries and for the lairs on a region of it.
func checkSkyAndScripts(t *testing.T, ts *httptest.Server, keys map[string]string) {
	t.Helper()
	base := ts.URL + "/api/stages/" + keys["countries"]
	// Its writing.
	var wr struct {
		Em      float64
		Scripts []struct {
			ID                             int
			Name, Family, Style, Direction string
			Note                           string
			Advance, Stroke                float64
			Cultures                       []int
			Glyphs                         []struct{ Latin, Path string }
		}
	}
	resp, err := http.Get(base + "/scripts")
	getJSON(t, resp, err, &wr)
	if wr.Em != 100 || len(wr.Scripts) == 0 {
		t.Fatalf("the writing: em %v, %d scripts", wr.Em, len(wr.Scripts))
	}
	for _, sc := range wr.Scripts {
		if sc.Name == "" || sc.Note == "" || len(sc.Glyphs) != 26 || len(sc.Cultures) == 0 || sc.Advance <= 0 {
			t.Fatalf("a script is not whole: %+v", sc)
		}
	}
	culture := wr.Scripts[0].Cultures[0]
	r, svg := get(t, fmt.Sprintf("%s/scripts?text=%s&culture=%d", base, url.QueryEscape("Ar Velm"), culture))
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/svg+xml" || bytes.Count(svg, []byte("<path")) != 6 || xml.Unmarshal(svg, new(any)) != nil {
		t.Fatalf("a text written: status %d, %s", r.StatusCode, svg)
	}
	for q, want := range map[string]int{"text=abc&culture=9999": 404, "text=...&culture=" + fmt.Sprint(culture): 400} {
		if r, _ := get(t, base+"/scripts?"+q); r.StatusCode != want {
			t.Errorf("scripts?%s: status %d, want %d", q, r.StatusCode, want)
		}
	}
	// A flag with its country's name across the foot, and a page lettered so.
	_, plain := get(t, base+"/flags/1.svg")
	r, lettered := get(t, base+"/flags/1.svg?script=1")
	if r.StatusCode != 200 || len(lettered) <= len(plain) || !bytes.Contains(lettered, []byte("stroke-linecap")) || xml.Unmarshal(lettered, new(any)) != nil {
		t.Errorf("a lettered flag: status %d, %d bytes beside %d", r.StatusCode, len(lettered), len(plain))
	}
	_, page := get(t, ts.URL+"/api/export/atlas?key="+keys["countries"])
	r, own := get(t, ts.URL+"/api/export/atlas?script=1&key="+keys["countries"])
	// Each name in its script has the name in plain letters under it.
	if signs, plain := bytes.Count(own, []byte(`<g class="ns">`)), bytes.Count(own, []byte(` ng"`)); signs == 0 || signs != plain {
		t.Errorf("a page in the world's scripts has %d names in signs and %d of them in plain letters", signs, plain)
	}
	if r.StatusCode != 200 || !bytes.Contains(own, []byte(`class="ns"`)) || bytes.Contains(page, []byte(`class="ns"`)) || xml.Unmarshal(own, new(any)) != nil {
		t.Errorf("a page in the world's scripts: status %d, lettered %v", r.StatusCode, bytes.Contains(own, []byte(`class="ns"`)))
	}
	if bytes.Count(own, []byte("<text")) >= bytes.Count(page, []byte("<text")) {
		t.Errorf("a lettered page has %d names in the page's letters, a plain one %d", bytes.Count(own, []byte("<text")), bytes.Count(page, []byte("<text")))
	}

	// Its sky.
	var sk struct {
		Stars []struct {
			ID           int
			RA, Dec, Mag float64
		}
		TiltDeg float64
		Lore    []struct {
			Culture int
			People  string
			Figures []struct {
				Name, Meaning string
				Stars         []int
				Lines         [][2]int
			}
			Band   string
			Bright []struct{ Name string }
		}
	}
	resp, err = http.Get(base + "/sky")
	getJSON(t, resp, err, &sk)
	if len(sk.Stars) < 500 || len(sk.Lore) == 0 || len(sk.Lore[0].Figures) < 6 || sk.Lore[0].Band == "" {
		t.Fatalf("the sky: %d stars, %d peoples", len(sk.Stars), len(sk.Lore))
	}
	who := sk.Lore[0]
	chart := fmt.Sprintf("%s/sky?chart=1&lat=35&day=40&time=0.95&culture=%d&place=%s", base, who.Culture, url.QueryEscape("Kel"))
	r, svg = get(t, chart)
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/svg+xml" || xml.Unmarshal(svg, new(any)) != nil ||
		!bytes.Contains(svg, []byte("The sky over Kel")) || !bytes.Contains(svg, []byte("as the "+who.People+" name it")) {
		t.Fatalf("a chart of the sky: status %d, %d bytes", r.StatusCode, len(svg))
	}
	var read struct {
		StarUp bool
		Up     []string
		Moons  []string
	}
	resp, err = http.Get(strings.Replace(chart, "chart=1", "chart=read", 1))
	getJSON(t, resp, err, &read)
	if read.StarUp || len(read.Up) == 0 || read.Moons == nil {
		t.Errorf("the sky in words: %+v", read)
	}
	for _, bad := range []string{"lat=95", "day=-1", "time=2", "w=5", "lat=north"} {
		if r, _ := get(t, base+"/sky?chart=1&"+bad); r.StatusCode != 400 {
			t.Errorf("sky?chart=1&%s: status %d", bad, r.StatusCode)
		}
	}
	// The sky is the world's, whatever stage it is asked by.
	if other, ok := keys["biomes"]; ok {
		_, a := get(t, base+"/sky")
		_, b := get(t, ts.URL+"/api/stages/"+other+"/sky")
		if !bytes.Equal(a, b) {
			t.Error("the sky differs by the stage it is asked of")
		}
	}

	// The races of each country's people, and the lairs on a region.
	var folk struct {
		Countries []struct {
			Country int
			Races   []struct {
				Race string
				Pct  float64
			}
		}
	}
	resp, err = http.Get(base + "/peoples")
	getJSON(t, resp, err, &folk)
	if len(folk.Countries) == 0 {
		t.Fatal("no country has its races counted")
	}
	for _, c := range folk.Countries {
		sum := 0.0
		for _, s := range c.Races {
			sum += s.Pct
		}
		if len(c.Races) == 0 || sum < 90 || sum > 100.6 || c.Races[0].Race == "" {
			t.Fatalf("country %d is %+v", c.Country, c.Races)
		}
	}
	var all struct {
		Lairs []struct {
			Name     string
			Lon, Lat float64
		}
	}
	resp, err = http.Get(base + "/wildlife")
	getJSON(t, resp, err, &all)
	if len(all.Lairs) == 0 {
		t.Fatal("the world has no lair")
	}
	l := all.Lairs[0]
	body := fmt.Sprintf(`{"key":%q,"lon":%v,"lat":%v,"sizeKm":400,"size":256}`, keys["countries"], l.Lon, l.Lat)
	post, err := http.Post(ts.URL+"/api/regions", "application/json", strings.NewReader(body))
	var reg struct {
		ID   string
		Size float64
	}
	getJSON(t, post, err, &reg)
	var on struct {
		Lairs []struct {
			Name, Title, Tale string
			X, Y              float64
		}
	}
	resp, err = http.Get(ts.URL + "/api/regions/" + reg.ID + "/lairs")
	getJSON(t, resp, err, &on)
	found := false
	for _, got := range on.Lairs {
		if got.X < 0 || got.Y < 0 || got.X > reg.Size || got.Y > reg.Size || got.Title == "" || got.Tale == "" {
			t.Errorf("a lair off the region: %+v", got)
		}
		if mid := reg.Size / 2; got.Name == l.Name && math.Abs(got.X-mid) < 0.1*reg.Size && math.Abs(got.Y-mid) < 0.1*reg.Size {
			found = true
		}
	}
	if !found {
		t.Errorf("%s is not in the middle of the region cut round it: %+v", l.Name, on.Lairs)
	}
	raw, _ := json.Marshal(on)
	if r, got := get(t, ts.URL+"/api/regions/"+reg.ID+"/lairs?monsters=0"); r.StatusCode != 200 || bytes.Contains(got, []byte(l.Name)) {
		t.Errorf("a world without monsters has lairs on its region: %s beside %s", got, raw)
	}
	if r, _ := get(t, ts.URL+"/api/regions/0123456789abcdef/lairs"); r.StatusCode != 404 {
		t.Errorf("the lairs of no region: status %d", r.StatusCode)
	}
}
