package api_test

import (
	"bytes"
	"image/png"
	"net/http"
	"strconv"
	"testing"

	"planet/internal/stages/stagetest"
	"planet/internal/weather"
)

func TestWeatherForecastLayerAndJourney(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.DriftSteps = 20
	// Short of the final climate there is no weather.
	early, _ := runJob(t, ts, p, "climate1")
	if r, _ := get(t, ts.URL+"/api/stages/"+early["climate1"]+"/weather?lon=0&lat=0"); r.StatusCode != 404 {
		t.Fatalf("weather before the final climate: status %d", r.StatusCode)
	}
	// Nor, short of its countries, has it beasts and plants.
	if r, _ := get(t, ts.URL+"/api/stages/"+early["climate1"]+"/wildlife"); r.StatusCode != 404 {
		t.Fatalf("the bestiary before the countries: status %d", r.StatusCode)
	}
	keys, events := runJob(t, ts, p, "countries")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}
	type forecast struct {
		Lon, Lat, YearDays float64
		Sea                bool
		Days               []weather.Day
	}
	var f forecast
	url := ts.URL + "/api/stages/" + keys["climate"] + "/weather?lon=40&lat=30&day=100&days=10"
	resp, err := http.Get(url)
	getJSON(t, resp, err, &f)
	if len(f.Days) != 10 || f.YearDays != 365.25 {
		t.Fatalf("forecast: %+v", f)
	}
	for k, d := range f.Days {
		if d.Day != 100+k || d.Sky == "" || d.LowC > d.HighC || d.Month != 3 {
			t.Fatalf("day %d: %+v", k, d)
		}
	}
	// Asked again, and by another stage's key of the same world, it is the same weather.
	var again forecast
	resp, err = http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/weather?lon=40&lat=30&day=104&days=3")
	getJSON(t, resp, err, &again)
	if len(again.Days) != 3 || again.Days[0] != f.Days[4] || again.Days[2] != f.Days[6] {
		t.Fatalf("day 104 asked twice: %+v and %+v", again.Days[0], f.Days[4])
	}
	for _, bad := range []string{"lon=x&lat=0", "lon=0&lat=95", "lon=0&lat=0&day=-1", "lon=0&lat=0&days=0", "lon=0&lat=0&days=5000", "lon=0&lat=0&day=1.5"} {
		if r, _ := get(t, ts.URL+"/api/stages/"+keys["climate"]+"/weather?"+bad); r.StatusCode != 400 {
			t.Fatalf("%s: status %d", bad, r.StatusCode)
		}
	}

	// The layer: one sky to a pixel.
	r, data := get(t, ts.URL+"/api/stages/"+keys["climate"]+"/weather/layer?day=100&size=256")
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("layer: status %d, %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 128 {
		t.Fatalf("layer: %v, %v", err, img.Bounds())
	}
	seen := map[uint32]bool{}
	for y := 0; y < 128; y += 3 {
		for x := 0; x < 256; x += 3 {
			g, _, _, _ := img.At(x, y).RGBA()
			id := g >> 8
			if id < 1 || int(id) > len(weather.SkyTable) {
				t.Fatalf("pixel %d,%d has sky %d", x, y, id)
			}
			seen[id] = true
		}
	}
	if len(seen) < 4 {
		t.Fatalf("the layer shows only %d kinds of sky", len(seen))
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["climate"]+"/weather/layer?day=100&size=300"); r.StatusCode != 400 {
		t.Fatalf("layer of a size not offered: status %d", r.StatusCode)
	}

	// A journey day by day, between the first two towns that have a way.
	type log struct {
		Start, Arrive, Days float64
		Done                bool
		Entries             []struct {
			Day          int
			FromKm, ToKm float64
			Weather      weather.Day
		}
	}
	followed := false
	for to := 1; to < 12 && !followed; to++ {
		var l log
		resp, err := http.Get(ts.URL + "/api/stages/" + keys["countries"] + "/journey?from=0&to=" + strconv.Itoa(to) + "&start=12.375")
		getJSON(t, resp, err, &l)
		if len(l.Entries) == 0 {
			continue
		}
		followed = true
		if l.Start != 12.375 || l.Arrive <= l.Start || l.Entries[0].Day != 12 || l.Entries[0].Weather.Sky == "" {
			t.Fatalf("journey to %d: %+v", to, l)
		}
	}
	if !followed {
		t.Fatal("no journey from the first town to any of the next eleven")
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["countries"]+"/journey?from=0&to=1&start=-3"); r.StatusCode != 400 {
		t.Fatalf("a journey begun before day 0: status %d", r.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["climate"]+"/journey?from=0&to=1"); r.StatusCode != 404 {
		t.Fatalf("a journey by the climate's key: status %d", r.StatusCode)
	}
	// The same world has its beasts and plants.
	checkWildlife(t, ts, keys)
	// And its writing, its night sky and the lairs on a region of it.
	checkSkyAndScripts(t, ts, keys)
}
