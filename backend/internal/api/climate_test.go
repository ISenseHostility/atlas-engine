package api_test

import (
	"math"
	"net/http"
	"strconv"
	"testing"

	"planet/internal/stages/stagetest"
)

func TestClimateChart(t *testing.T) {
	ts, _ := newServer(t)
	p := stagetest.Small()
	p.DriftSteps = 20
	keys, events := runJob(t, ts, p, "climate")
	if last := events[len(events)-1]; last.Type != "finished" {
		t.Fatalf("job ended with %+v", last)
	}
	type chart struct {
		Lon, Lat           float64
		Temp, Rain         [12]float64
		TempMean, RainYear float64
		Code, Zone         string
		Height             *float64
		Sea                bool
		Swing              *[12]float64
		SwingMean          float64
	}
	var land, sea int
	for _, spot := range [][2]float64{{0, 0}, {40, 30}, {-120, -40}, {100, 60}, {170, -10}, {-60, 10}, {20, -70}, {-10, 45}} {
		var c chart
		resp, err := http.Get(ts.URL + "/api/stages/" + keys["climate"] + "/climate?lon=" + ftoa(spot[0]) + "&lat=" + ftoa(spot[1]))
		getJSON(t, resp, err, &c)
		if math.Abs(c.Lon-spot[0]) > 5 || math.Abs(c.Lat-spot[1]) > 5 {
			t.Fatalf("asked for %v, read the cell at %v, %v", spot, c.Lon, c.Lat)
		}
		sum, mean := 0.0, 0.0
		for m := 0; m < 12; m++ {
			if c.Rain[m] < 0 || c.Temp[m] < -90 || c.Temp[m] > 60 {
				t.Fatalf("month %d at %v: %v °C, %v mm", m, spot, c.Temp[m], c.Rain[m])
			}
			sum += c.Rain[m]
			mean += c.Temp[m] / 12
		}
		if math.Abs(sum-c.RainYear) > 12 || math.Abs(mean-c.TempMean) > 0.2 {
			t.Fatalf("year at %v: %v mm against %v, %v °C against %v", spot, sum, c.RainYear, mean, c.TempMean)
		}
		// The daily swing: each month's, and their mean the year's.
		if c.Swing == nil || c.SwingMean < 0.5 || c.SwingMean > 26 {
			t.Fatalf("the swing at %v: %v, %v °C", spot, c.Swing, c.SwingMean)
		}
		swing := 0.0
		for m, v := range c.Swing {
			if v < 0.3 || v > 40 {
				t.Fatalf("month %d at %v swings %v °C", m, spot, v)
			}
			swing += v / 12
		}
		if math.Abs(swing-c.SwingMean) > 0.2 {
			t.Fatalf("the months at %v swing %v °C on average, the year %v", spot, swing, c.SwingMean)
		}
		if c.Sea && c.SwingMean > 1.5 {
			t.Fatalf("the sea at %v swings %v °C", spot, c.SwingMean)
		}
		if c.Height == nil {
			t.Fatalf("the terrain is cached, so the height should be there: %+v", c)
		}
		if c.Sea {
			sea++
			if c.Code != "" {
				t.Fatalf("the sea has no Köppen class: %+v", c)
			}
		} else {
			land++
			if c.Code == "" || c.Zone == "" {
				t.Fatalf("land has a Köppen class: %+v", c)
			}
		}
	}
	if land == 0 || sea == 0 {
		t.Fatalf("expected both land and sea among the spots: %d land, %d sea", land, sea)
	}
	for _, bad := range []string{"lon=x&lat=0", "lon=0&lat=91", "lon=0"} {
		r, _ := get(t, ts.URL+"/api/stages/"+keys["climate"]+"/climate?"+bad)
		if r.StatusCode != 400 {
			t.Fatalf("%s: status %d", bad, r.StatusCode)
		}
	}
	// The first pass has no months, and other stages no climate.
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["climate1"]+"/climate?lon=0&lat=0"); r.StatusCode != 404 {
		t.Fatalf("climate1: status %d", r.StatusCode)
	}
	if r, _ := get(t, ts.URL+"/api/stages/"+keys["erosion"]+"/climate?lon=0&lat=0"); r.StatusCode != 404 {
		t.Fatalf("erosion: status %d", r.StatusCode)
	}
}

func ftoa(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
