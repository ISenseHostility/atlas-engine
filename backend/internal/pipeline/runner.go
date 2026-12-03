package pipeline

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"planet/internal/rng"
)

// Event is one line of a job's progress stream.
type Event struct {
	Type  string  `json:"type"` // queued, started, cached, progress, frame, done, error, cancelled, finished
	Stage string  `json:"stage,omitempty"`
	Key   string  `json:"key,omitempty"`
	Frac  float64 `json:"frac"`
	Msg   string  `json:"msg,omitempty"`
	N     int     `json:"n"`
	Myr   float64 `json:"myr"`
	// SeaLevel is a frame's sea level, for a frame that knows its own.
	SeaLevel *float32 `json:"seaLevel,omitempty"`
	Error    string   `json:"error,omitempty"`
}

// SeaFrame is a live frame that carries its sea level.
type SeaFrame interface {
	Sea() float32
}

// Job is one pipeline run.
type Job struct {
	ID      string
	Through string
	Params  Params
	Keys    map[string]string

	mu     sync.Mutex
	events []Event
	subs   map[int]chan Event
	nextID int
	closed bool
	err    error

	cancel context.CancelFunc
	done   chan struct{}
}

// Done is closed when the job has finished, failed or been cancelled.
func (j *Job) Done() <-chan struct{} { return j.done }

// Err is the job's final error (nil on success).
func (j *Job) Err() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.err
}

// Subscribe returns every event so far plus a channel of later ones. The
// channel is closed when the job ends.
func (j *Job) Subscribe() (history []Event, ch <-chan Event, cancel func()) {
	j.mu.Lock()
	defer j.mu.Unlock()
	history = append([]Event(nil), j.events...)
	c := make(chan Event, 512)
	if j.closed {
		close(c)
		return history, c, func() {}
	}
	id := j.nextID
	j.nextID++
	j.subs[id] = c
	return history, c, func() {
		j.mu.Lock()
		defer j.mu.Unlock()
		if s, ok := j.subs[id]; ok {
			delete(j.subs, id)
			close(s)
		}
	}
}

func (j *Job) emit(e Event) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return
	}
	// Keep only the latest progress line per stage in the replay history.
	if n := len(j.events); e.Type == "progress" && n > 0 && j.events[n-1].Type == "progress" && j.events[n-1].Stage == e.Stage {
		j.events[n-1] = e
	} else {
		j.events = append(j.events, e)
	}
	for _, s := range j.subs {
		select {
		case s <- e:
		default: // a stalled subscriber loses events rather than blocking the run
		}
	}
}

func (j *Job) finish(err error) {
	j.mu.Lock()
	j.err = err
	j.closed = true
	for id, s := range j.subs {
		close(s)
		delete(j.subs, id)
	}
	j.mu.Unlock()
	close(j.done)
}

// PlanResult says which stage keys a recipe maps to and which are cached.
type PlanResult struct {
	Params Params            `json:"params"`
	Order  []string          `json:"order"`
	Keys   map[string]string `json:"keys"`
	Cached map[string]bool   `json:"cached"`
}

// Runner executes jobs against the cache.
type Runner struct {
	pipe  *Pipeline
	cache *Cache
	sf    singleflight.Group
	sem   chan struct{}
	log   *log.Logger

	mu   sync.Mutex
	jobs map[string]*Job
	ids  []string
	live map[string][]any // snapshots of stages that are still running
}

// NewRunner allows maxJobs pipelines at once; the rest queue.
func NewRunner(pipe *Pipeline, cache *Cache, maxJobs int, logger *log.Logger) *Runner {
	if maxJobs < 1 {
		maxJobs = 1
	}
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return &Runner{pipe: pipe, cache: cache, sem: make(chan struct{}, maxJobs), log: logger,
		jobs: map[string]*Job{}, live: map[string][]any{}}
}

func (r *Runner) Cache() *Cache       { return r.cache }
func (r *Runner) Pipeline() *Pipeline { return r.pipe }

// Plan computes stage keys without running anything.
func (r *Runner) Plan(p Params) PlanResult {
	keys := r.pipe.Keys(p)
	cached := make(map[string]bool, len(keys))
	for name, k := range keys {
		cached[name] = r.cache.Has(k)
	}
	return PlanResult{Params: p, Order: r.pipe.Order(), Keys: keys, Cached: cached}
}

// Start queues a job that computes every stage needed for `through`.
func (r *Runner) Start(p Params, through string) (*Job, error) {
	if _, ok := r.pipe.Stage(through); !ok {
		return nil, fmt.Errorf("unknown stage %q", through)
	}
	var idb [8]byte
	if _, err := rand.Read(idb[:]); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &Job{ID: hex.EncodeToString(idb[:]), Through: through, Params: p, Keys: r.pipe.Keys(p),
		subs: map[int]chan Event{}, cancel: cancel, done: make(chan struct{})}

	r.mu.Lock()
	r.jobs[j.ID] = j
	r.ids = append(r.ids, j.ID)
	for len(r.ids) > 64 { // forget the oldest finished jobs
		old := r.jobs[r.ids[0]]
		select {
		case <-old.done:
			delete(r.jobs, old.ID)
			r.ids = r.ids[1:]
			continue
		default:
		}
		break
	}
	r.mu.Unlock()

	go r.run(ctx, j)
	return j, nil
}

// Job looks a job up by id.
func (r *Runner) Job(id string) (*Job, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j, ok := r.jobs[id]
	return j, ok
}

// Cancel stops a job; work ends at the next substep boundary.
func (r *Runner) Cancel(id string) bool {
	j, ok := r.Job(id)
	if !ok {
		return false
	}
	j.cancel()
	return true
}

// LiveFrame returns snapshot n of a stage that is still running.
func (r *Runner) LiveFrame(key string, n int) (any, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fr := r.live[key]
	if n < 0 || n >= len(fr) {
		return nil, false
	}
	return fr[n], true
}

func (r *Runner) run(ctx context.Context, j *Job) {
	defer j.cancel()
	var err error
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("internal error: %v", rec)
			r.log.Printf("job %s panic: %v", j.ID, rec)
		}
		switch {
		case err == nil:
			j.emit(Event{Type: "finished"})
		case errors.Is(err, context.Canceled):
			j.emit(Event{Type: "cancelled"})
		default:
			j.emit(Event{Type: "error", Error: err.Error()})
		}
		j.finish(err)
	}()

	select {
	case r.sem <- struct{}{}:
	default:
		j.emit(Event{Type: "queued"})
		select {
		case r.sem <- struct{}{}:
		case <-ctx.Done():
			err = ctx.Err()
			return
		}
	}
	defer func() { <-r.sem }()

	start := time.Now()
	memo := map[string]Output{}
	_, err = r.ensure(ctx, j, j.Through, memo)
	// Side stages (hazards, trade) feed nothing the target reads, so it does
	// not pull them in: run them too, every one that comes before it. The
	// target's own ancestors are left alone: ensure skipped those because a
	// later stage was cached.
	ancestors := r.pipe.Ancestors(j.Through)
	for _, name := range r.pipe.Order() {
		if err != nil || name == j.Through {
			break
		}
		if ancestors[name] {
			continue
		}
		if _, seen := memo[name]; !seen {
			if _, ok := r.cache.Get(j.Keys[name]); !ok {
				_, err = r.ensure(ctx, j, name, memo)
			}
		}
	}
	if err == nil {
		// ensure stops at the first cached stage, so stages upstream of it
		// were never visited. Announce the ones that are cached: the client
		// loads a stage's data when it hears about it. Reading them also
		// marks them recently used, so a world's stages age together.
		for _, name := range r.pipe.Order() {
			if _, seen := memo[name]; !seen {
				if _, ok := r.cache.Get(j.Keys[name]); ok {
					j.emit(Event{Type: "cached", Stage: name, Key: j.Keys[name]})
				}
			}
			if name == j.Through {
				break
			}
		}
	}
	if err == nil {
		r.log.Printf("job %s through %s finished in %s", j.ID, j.Through, time.Since(start).Round(time.Millisecond))
	}
}

// ensure returns a stage's output, computing it (and whatever upstream it
// needs) only when it is not cached.
func (r *Runner) ensure(ctx context.Context, j *Job, name string, memo map[string]Output) (Output, error) {
	if out, ok := memo[name]; ok {
		return out, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := j.Keys[name]
	if e, ok := r.cache.Get(key); ok {
		r.log.Printf("stage %-14s HIT  %s", name, key[:12])
		j.emit(Event{Type: "cached", Stage: name, Key: key})
		memo[name] = e.Out
		return e.Out, nil
	}
	st, _ := r.pipe.Stage(name)
	deps := map[string]Output{}
	for _, d := range st.Deps() {
		out, err := r.ensure(ctx, j, d, memo)
		if err != nil {
			return nil, err
		}
		deps[d] = out
	}

	for {
		ran := false
		v, err, _ := r.sf.Do(key, func() (any, error) {
			if e, ok := r.cache.Get(key); ok {
				return e.Out, nil
			}
			ran = true
			r.log.Printf("stage %-14s RUN  %s", name, key[:12])
			j.emit(Event{Type: "started", Stage: name, Key: key})
			in := NewInputs(deps)
			in.Frame = func(n int, myr float64, frame any) {
				r.mu.Lock()
				r.live[key] = append(r.live[key], frame)
				r.mu.Unlock()
				ev := Event{Type: "frame", Stage: name, Key: key, N: n, Myr: myr}
				if f, ok := frame.(SeaFrame); ok {
					sea := f.Sea()
					ev.SeaLevel = &sea
				}
				j.emit(ev)
			}
			defer func() {
				r.mu.Lock()
				delete(r.live, key)
				r.mu.Unlock()
			}()
			t0 := time.Now()
			out, err := st.Run(ctx, in, j.Params, rng.ForStage(j.Params.MasterSeed(), name, st.Version()),
				func(frac float64, msg string) {
					j.emit(Event{Type: "progress", Stage: name, Key: key, Frac: frac, Msg: msg})
				})
			if err != nil {
				return nil, err
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			r.cache.Put(key, name, j.Params, out)
			r.log.Printf("stage %-14s DONE %s in %s", name, key[:12], time.Since(t0).Round(time.Millisecond))
			return out, nil
		})
		if err != nil {
			// Another job computing the same key was cancelled; try again ourselves.
			if !ran && errors.Is(err, context.Canceled) && ctx.Err() == nil {
				continue
			}
			return nil, err
		}
		j.emit(Event{Type: "done", Stage: name, Key: key})
		out := v.(Output)
		memo[name] = out
		return out, nil
	}
}

// Compute runs a recipe synchronously through a stage, without a job. Tests
// and import use it.
func (r *Runner) Compute(ctx context.Context, p Params, through string) (Output, error) {
	if _, ok := r.pipe.Stage(through); !ok {
		return nil, fmt.Errorf("unknown stage %q", through)
	}
	j := &Job{Through: through, Params: p, Keys: r.pipe.Keys(p), subs: map[int]chan Event{}, done: make(chan struct{})}
	return r.ensure(ctx, j, through, map[string]Output{})
}
