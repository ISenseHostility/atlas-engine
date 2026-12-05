package drift

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// plateRow is one plate at one moment of a traced run.
type plateRow struct {
	id                    int
	share, contShare      float64 // of the sphere; of the plate
	speed                 float64 // cm/yr at the plate's centre
	trenchSub, trenchOver int     // front cells it sinks at, and rides over
}

// snapshot reads the plates off a running sim.
func snapshot(s *sim) []plateRow {
	g := s.g
	k := len(s.q)
	area := make([]float64, k)
	cont := make([]float64, k)
	sum := make([]geo.Vec3, k)
	for c := 0; c < g.N; c++ {
		i := s.top(c)
		if i < 0 {
			continue
		}
		pl := s.plate[i]
		a := float64(g.Area[c])
		area[pl] += a
		sum[pl] = sum[pl].Add(g.Pos[c].Scale(a))
		if s.crust[i] == world.Continental {
			cont[pl] += a
		}
	}
	sub := make([]int, k)
	over := make([]int, k)
	for c, ttl := range s.frontTTL {
		if ttl > 0 {
			sub[s.frontSub[c]]++
			over[s.frontOver[c]]++
		}
	}
	var rows []plateRow
	for i := 0; i < k; i++ {
		if !s.alive[i] || area[i] == 0 {
			continue
		}
		v := s.omega[i].Cross(sum[i].Norm()).Len()
		rows = append(rows, plateRow{i, area[i] / (4 * math.Pi), cont[i] / area[i], world.CmPerYr(v, s.radiusKm), sub[i], over[i]})
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a].share > rows[b].share })
	return rows
}

// TestTrace prints a run's plates every few Myr. It checks nothing; it is for
// tuning by eye: PLANET_TRACE=1 go test ./internal/stages/drift -run Trace -v
// (PLANET_TRACE_SEED, _STEPS, _EVERY and _LEVEL change the run).
func TestTrace(t *testing.T) {
	if os.Getenv("PLANET_TRACE") == "" {
		t.Skip("set PLANET_TRACE=1 to print a run")
	}
	p := pipeline.Defaults()
	p.TectonicLevel = 5
	if v := os.Getenv("PLANET_TRACE_SEED"); v != "" {
		p.Seed = v
	}
	if v, err := strconv.Atoi(os.Getenv("PLANET_TRACE_STEPS")); err == nil {
		p.DriftSteps = v
	}
	if v, err := strconv.Atoi(os.Getenv("PLANET_TRACE_LEVEL")); err == nil {
		p.TectonicLevel = v
	}
	every := 20.0
	if v, err := strconv.ParseFloat(os.Getenv("PLANET_TRACE_EVERY"), 64); err == nil {
		every = v
	}
	pl := upstream(t, p)
	next := 0.0
	var sb strings.Builder
	trace = func(s *sim, myr float64) {
		if myr < next-1e-9 {
			return
		}
		next += every
		s.sample()
		s.spawn()
		crust := make([]uint8, s.g.N)
		for c := range crust {
			crust[c] = s.crust[s.top(c)]
		}
		pieces, largest := landmasses(s.g, crust)
		fmt.Fprintf(&sb, "%5.0f Myr  %d landmasses, largest %.0f%%  %+v\n", myr, pieces, 100*largest, s.stats)
		for _, r := range snapshot(s) {
			fmt.Fprintf(&sb, "    plate %2d  %5.1f%% of the globe  %3.0f%% continent  %5.2f cm/yr  sinks at %3d, rides over %3d\n",
				r.id, 100*r.share, 100*r.contShare, r.speed, r.trenchSub, r.trenchOver)
		}
	}
	defer func() { trace = nil }()
	d := runDrift(t, p, pl)
	holes, specks := ragged(grid.Get(d.Level), d.Crust)
	fmt.Fprintf(&sb, "ragged crust: %d ocean cells ringed by land, %d land cells ringed by ocean; %.1f%% continental\n",
		holes, specks, d.Stats.ContinentalPct)
	t.Log("\n" + sb.String())
}

// ragged counts the cells that stand alone in the other kind of crust: ocean
// cells with at most one ocean neighbour, and land cells with at most one
// land neighbour. A few are islands and lakes; many are a torn edge.
func ragged(g *grid.Grid, crust []uint8) (holes, specks int) {
	for c := 0; c < g.N; c++ {
		same := 0
		for _, j := range g.Neighbors(c) {
			if crust[j] == crust[c] {
				same++
			}
		}
		if same > 1 {
			continue
		}
		if crust[c] == world.Oceanic {
			holes++
		} else {
			specks++
		}
	}
	return holes, specks
}
