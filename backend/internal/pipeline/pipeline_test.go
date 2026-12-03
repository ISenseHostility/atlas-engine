package pipeline

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type blob struct {
	val  float64
	size int64
}

func (b blob) SizeBytes() int64   { return b.size }
func (b blob) HashTo(w io.Writer) { w.Write([]byte{byte(b.val)}) }

type fakeStage struct {
	name string
	deps []string
	keys []string
	runs *atomic.Int32
	slow chan struct{} // when non-nil, Run blocks until closed or cancelled
}

func (s fakeStage) Name() string        { return s.name }
func (s fakeStage) Version() int        { return 1 }
func (s fakeStage) Deps() []string      { return s.deps }
func (s fakeStage) ParamKeys() []string { return s.keys }
func (s fakeStage) Run(ctx context.Context, in Inputs, p Params, rng *rand.Rand, progress func(float64, string)) (Output, error) {
	s.runs.Add(1)
	progress(0.5, "half")
	if s.slow != nil {
		select {
		case <-s.slow:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	sum := rng.Float64()
	for _, d := range s.deps {
		sum += in.Get(d).(blob).val
	}
	return blob{val: sum, size: 100}, nil
}

type fixture struct {
	pipe    *Pipeline
	a, b, c atomic.Int32
}

func newFixture(slow chan struct{}) *fixture {
	f := &fixture{}
	f.pipe = New(
		fakeStage{name: "a", keys: []string{"seed", "landPct"}, runs: &f.a, slow: slow},
		fakeStage{name: "b", deps: []string{"a"}, keys: []string{"axialTilt"}, runs: &f.b},
		fakeStage{name: "c", deps: []string{"b"}, keys: []string{"riverThreshold"}, runs: &f.c},
	)
	return f
}

func TestKeysChangeOnlyDownstreamOfAChangedParam(t *testing.T) {
	f := newFixture(nil)
	p := Defaults()
	k0 := f.pipe.Keys(p)
	q := p
	q.AxialTilt = 40
	k1 := f.pipe.Keys(q)
	if k0["a"] != k1["a"] {
		t.Fatal("upstream key changed")
	}
	if k0["b"] == k1["b"] || k0["c"] == k1["c"] {
		t.Fatal("downstream keys must change")
	}
	r := p
	r.Hotspots = 99 // not read by any fake stage
	if k2 := f.pipe.Keys(r); k2["a"] != k0["a"] || k2["c"] != k0["c"] {
		t.Fatal("an unread param changed a key")
	}
	if len(k0["a"]) != 64 {
		t.Fatalf("key should be hex SHA-256, got %q", k0["a"])
	}
}

func TestContinentalLockDecouplesLandPct(t *testing.T) {
	p := Defaults()
	if got := p.ContinentalPct(); got < 39.1 || got > 39.2 {
		t.Fatalf("29%% land should give ~39.15%% continental crust, got %v", got)
	}
	p.ContinentalLock = 45
	p.LandPct = 10
	if p.ContinentalPct() != 45 {
		t.Fatal("lock must override land % × factor")
	}
}

func waitJob(t *testing.T, j *Job) []Event {
	t.Helper()
	select {
	case <-j.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("job did not finish")
	}
	hist, _, cancel := j.Subscribe()
	cancel()
	return hist
}

func TestRunnerRerunsOnlyStaleStages(t *testing.T) {
	f := newFixture(nil)
	r := NewRunner(f.pipe, NewCache(1<<20), 2, nil)
	p := Defaults()
	j, err := r.Start(p, "c")
	if err != nil {
		t.Fatal(err)
	}
	ev := waitJob(t, j)
	if f.a.Load() != 1 || f.b.Load() != 1 || f.c.Load() != 1 {
		t.Fatalf("first run counts %d %d %d", f.a.Load(), f.b.Load(), f.c.Load())
	}
	if last := ev[len(ev)-1]; last.Type != "finished" {
		t.Fatalf("last event %+v", last)
	}
	plan := r.Plan(p)
	for _, s := range []string{"a", "b", "c"} {
		if !plan.Cached[s] {
			t.Fatalf("stage %s should be cached", s)
		}
	}

	p.RiverThreshold *= 2
	if plan := r.Plan(p); !plan.Cached["a"] || !plan.Cached["b"] || plan.Cached["c"] {
		t.Fatalf("plan after tweak: %+v", plan.Cached)
	}
	j, _ = r.Start(p, "c")
	waitJob(t, j)
	if f.a.Load() != 1 || f.b.Load() != 1 || f.c.Load() != 2 {
		t.Fatalf("after downstream tweak counts %d %d %d", f.a.Load(), f.b.Load(), f.c.Load())
	}
}

func TestSameSeedSameOutput(t *testing.T) {
	out := func() float64 {
		f := newFixture(nil)
		r := NewRunner(f.pipe, NewCache(1<<20), 1, nil)
		j, _ := r.Start(Defaults(), "c")
		waitJob(t, j)
		e, ok := r.Cache().Get(j.Keys["c"])
		if !ok {
			t.Fatal("missing output")
		}
		return e.Out.(blob).val
	}
	if out() != out() {
		t.Fatal("same seed + params must give the same world")
	}
}

func TestConcurrentJobsComputeOnce(t *testing.T) {
	slow := make(chan struct{})
	f := newFixture(slow)
	r := NewRunner(f.pipe, NewCache(1<<20), 4, nil)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		j, _ := r.Start(Defaults(), "c")
		wg.Add(1)
		go func() { defer wg.Done(); <-j.Done() }()
	}
	time.Sleep(50 * time.Millisecond)
	close(slow)
	wg.Wait()
	if f.a.Load() != 1 || f.c.Load() != 1 {
		t.Fatalf("stages ran %d / %d times", f.a.Load(), f.c.Load())
	}
}

func TestCancelStopsJob(t *testing.T) {
	slow := make(chan struct{})
	f := newFixture(slow)
	r := NewRunner(f.pipe, NewCache(1<<20), 1, nil)
	j, _ := r.Start(Defaults(), "c")
	time.Sleep(30 * time.Millisecond)
	if !r.Cancel(j.ID) {
		t.Fatal("cancel returned false")
	}
	ev := waitJob(t, j)
	if last := ev[len(ev)-1]; last.Type != "cancelled" {
		t.Fatalf("last event %+v", last)
	}
	if f.b.Load() != 0 {
		t.Fatal("downstream stage ran after cancel")
	}
	if !errors.Is(j.Err(), context.Canceled) {
		t.Fatalf("job err = %v", j.Err())
	}
}

func TestCacheEvictsLeastRecentlyUsedByBytes(t *testing.T) {
	c := NewCache(250)
	p := Defaults()
	c.Put("k1", "a", p, blob{size: 100})
	c.Put("k2", "a", p, blob{size: 100})
	c.Get("k1") // k2 is now least recently used
	c.Put("k3", "a", p, blob{size: 100})
	if c.Has("k2") || !c.Has("k1") || !c.Has("k3") {
		t.Fatalf("wrong eviction: k1=%v k2=%v k3=%v", c.Has("k1"), c.Has("k2"), c.Has("k3"))
	}
	// Rendered layers count against the budget too.
	c.PutLayer("k1", "elevation@2048", make([]byte, 120))
	if c.Has("k3") && c.Has("k1") && c.Used() > 250 {
		t.Fatalf("over budget: %d", c.Used())
	}
	if _, ok := c.Layer("k1", "elevation@2048"); !ok && c.Has("k1") {
		t.Fatal("layer lost while entry kept")
	}
}

func TestNormalizeClampsAndDefaults(t *testing.T) {
	p := Defaults()
	p.LandPct = 500
	p.TectonicLevel = 99
	p.SurfaceLevel = 1
	p.DriftSteps = -4
	p = Normalize(p)
	if p.LandPct > 95 || p.TectonicLevel != 7 || p.SurfaceLevel != 7 || p.DriftSteps < 1 {
		t.Fatalf("not clamped: %+v", p)
	}
	if p.SpeedMax < p.SpeedMin {
		t.Fatal("speed range inverted")
	}
	for _, s := range Schema() {
		if s.Key == "" || s.Stage == "" || s.Label == "" {
			t.Fatalf("incomplete spec %+v", s)
		}
	}
}

// A job that finds everything cached must still say so for every stage, not
// only the last one: the client loads a stage's data when it hears about it.
func TestJobAnnouncesEveryCachedStage(t *testing.T) {
	f := newFixture(nil)
	r := NewRunner(f.pipe, NewCache(1<<20), 1, nil)
	j, _ := r.Start(Defaults(), "c")
	waitJob(t, j)
	j, _ = r.Start(Defaults(), "c")
	ev := waitJob(t, j)
	seen := map[string]int{}
	for _, e := range ev {
		if e.Type == "cached" {
			seen[e.Stage]++
			if e.Key != j.Keys[e.Stage] {
				t.Fatalf("cached event for %s carries the wrong key", e.Stage)
			}
		}
	}
	for _, s := range []string{"a", "b", "c"} {
		if seen[s] != 1 {
			t.Fatalf("stage %s announced as cached %d times, want once (events %+v)", s, seen[s], ev)
		}
	}
	if ev[len(ev)-1].Type != "finished" {
		t.Fatalf("last event %+v", ev[len(ev)-1])
	}
	// A partly cached run announces the cached upstream stages too.
	p := Defaults()
	p.RiverThreshold *= 3
	j, _ = r.Start(p, "c")
	ev = waitJob(t, j)
	seen = map[string]int{}
	for _, e := range ev {
		if e.Type == "cached" {
			seen[e.Stage]++
		}
	}
	if seen["a"] != 1 || seen["b"] != 1 || seen["c"] != 0 {
		t.Fatalf("partly cached run announced %v", seen)
	}
}

func TestCountrySettings(t *testing.T) {
	d := Defaults()
	if d.CountryCount != 40 || d.CapitalSpread != 0.6 || d.Wilderness != 0.10 || d.MountainBarrier != 1 ||
		d.RiverBarrier != 1 || d.SeaReach != 300 || d.WastelandBarrier != 1 || d.RiverTravel != 0.5 || d.HeartlandAdvantage != 0.5 || d.CityCount != 150 || d.CityPull != 150 ||
		d.WorldPopulation != 500 || d.RoadDensity != 0.5 || d.ResourcePull != 0.5 || d.SeaRoutes != 0.5 {
		t.Fatalf("country defaults: %+v", d)
	}
	d.CountryCount, d.SeaReach, d.Wilderness = 999, -5, 2
	n := Normalize(d)
	if n.CountryCount != 250 || n.SeaReach != 0 || n.Wilderness != 1 {
		t.Fatalf("not clamped: count %d, sea reach %v, wilderness %v", n.CountryCount, n.SeaReach, n.Wilderness)
	}
	count := 0
	advanced := map[string]bool{}
	for _, s := range Schema() {
		if s.Stage != "countries" || s.Hidden {
			continue
		}
		count++
		if s.Advanced {
			advanced[s.Key] = true
		}
	}
	if count != 18 || len(advanced) != 3 || !advanced["wastelandBarrier"] || !advanced["riverTravel"] || !advanced["heartlandAdvantage"] {
		t.Fatalf("want 18 country settings with 3 advanced, got %d with %v", count, advanced)
	}
}

func TestPlanetSettings(t *testing.T) {
	want := map[string]ParamSpec{
		"planetRadius":  {Stage: "supercontinent", Kind: "number", Min: 3000, Max: 15000, Step: 50, Default: 6371.0, Label: "Planet radius (km)"},
		"dayLength":     {Stage: "climate", Kind: "number", Min: 6, Max: 240, Step: 1, Default: 24.0, Label: "Day length (hours)"},
		"seaLevelShift": {Stage: "erosion", Kind: "number", Min: -300, Max: 300, Step: 5, Default: 0.0, Label: "Sea level change (m)"},
	}
	for _, s := range Schema() {
		w, ok := want[s.Key]
		if !ok {
			continue
		}
		delete(want, s.Key)
		if s.Stage != w.Stage || s.Kind != w.Kind || s.Min != w.Min || s.Max != w.Max || s.Step != w.Step ||
			s.Default != w.Default || s.Label != w.Label || s.Hidden || s.Hint == "" {
			t.Fatalf("setting %s: %+v", s.Key, s)
		}
	}
	if len(want) != 0 {
		t.Fatalf("settings missing from the schema: %v", want)
	}
	d := Defaults()
	if d.PlanetRadius != 6371 || d.RadiusKm() != 6371 || d.DayLength != 24 || d.SeaLevelShift != 0 {
		t.Fatalf("defaults: radius %v, day %v, sea level change %v", d.PlanetRadius, d.DayLength, d.SeaLevelShift)
	}
	p := d
	p.PlanetRadius, p.DayLength, p.SeaLevelShift = 1, 1000, -1000
	p = Normalize(p)
	if p.PlanetRadius != 3000 || p.RadiusKm() != 3000 || p.DayLength != 240 || p.SeaLevelShift != -300 {
		t.Fatalf("not clamped: radius %v, day %v, sea level change %v", p.PlanetRadius, p.DayLength, p.SeaLevelShift)
	}
	// A recipe built by hand, with no radius at all, is an Earth-size planet.
	if got := (Params{}).RadiusKm(); got != 6371 {
		t.Fatalf("no radius gives %v km", got)
	}
}
