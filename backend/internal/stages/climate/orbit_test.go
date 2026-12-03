package climate

import (
	"math"
	"testing"
)

func TestCircularOrbitIsTheOldYear(t *testing.T) {
	for _, y := range []float64{0, 0.1, 0.37, 0.5, 0.99} {
		lon, light := Orbit{Perihelion: 1.3}.At(y)
		if lon != 2*math.Pi*y || light != 1 {
			t.Fatalf("a circle at %v: lon %v light %v", y, lon, light)
		}
	}
}

func TestEccentricOrbitFollowsKepler(t *testing.T) {
	o := Orbit{E: 0.1, Perihelion: 283 * math.Pi / 180}
	if lon, _ := o.At(0); math.Abs(lon) > 1e-9 && math.Abs(lon-2*math.Pi) > 1e-9 {
		t.Fatalf("the year does not start at the equinox: %v", lon)
	}
	// The light, averaged over time, is (1-e²)^-½ of the mean distance's.
	const n = 20000
	sum, summer := 0.0, 0
	prev := -1.0
	for k := range n {
		lon, light := o.At((float64(k) + 0.5) / n)
		sum += light
		if lon < math.Pi {
			summer++
		}
		if k > 0 && lon < prev && prev-lon < math.Pi {
			t.Fatalf("the planet ran backwards at %d", k)
		}
		prev = lon
	}
	want := 1 / math.Sqrt(1-0.01)
	if got := sum / n; math.Abs(got-want) > 1e-4 {
		t.Fatalf("mean light %v, want %v", got, want)
	}
	// Perihelion in the northern winter: the northern summer half is the longer.
	if f := float64(summer) / n; f < 0.53 || f > 0.58 {
		t.Fatalf("the northern summer takes %.3f of the year", f)
	}
	// Nearest the star at perihelion: brightest there.
	best, bestLon := 0.0, 0.0
	for k := range 3600 {
		lon, light := o.At(float64(k) / 3600)
		if light > best {
			best, bestLon = light, lon
		}
	}
	if math.Abs(bestLon-o.Perihelion) > 0.01 || math.Abs(best-1/0.81) > 1e-3 {
		t.Fatalf("brightest at %v (%v), want perihelion %v (%v)", bestLon, best, o.Perihelion, 1/0.81)
	}
}

func TestEccentricitySharpensTheSeasonAtPerihelion(t *testing.T) {
	north := func(t *sunTable, m int) float64 { return t.q[latSteps*3/4][m] } // 45° N
	circle := newSunTable(23.5, 1, Orbit{})
	summer := newSunTable(23.5, 1, Orbit{E: 0.1, Perihelion: math.Pi / 2})
	winter := newSunTable(23.5, 1, Orbit{E: 0.1, Perihelion: 3 * math.Pi / 2})
	peak := func(t *sunTable) float64 {
		v := 0.0
		for m := range months {
			v = max(v, north(t, m))
		}
		return v
	}
	if !(peak(summer) > peak(circle) && peak(circle) > peak(winter)) {
		t.Fatalf("45° N summer peak: perihelion in summer %v, circle %v, in winter %v", peak(summer), peak(circle), peak(winter))
	}
}
