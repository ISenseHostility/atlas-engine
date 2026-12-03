// Package drift is stage 3: real plate advection.
//
// Crust is a set of particles. Each particle belongs to a plate and is stored
// in that plate's local frame; a plate is a rigid body rotating about an
// Euler pole, so particles never distort inside a plate. Crust is only
// created in gaps (ridges, rifts) and destroyed at subduction. The approach
// follows Procedural Tectonic Planets (Cortial et al., 2019), simplified.
package drift

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/noise"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/pq"
	"planet/internal/rng"
	"planet/internal/stages/sealevel"
	"planet/internal/world"
)

type Stage struct{}

func (Stage) Name() string   { return "drift" }
func (Stage) Version() int   { return 4 }
func (Stage) Deps() []string { return []string{"plates"} }
func (Stage) ParamKeys() []string {
	return []string{"planetRadius", "driftSteps", "myrPerStep", "subductionStrength", "collisionStrength",
		"driftErosion", "snapshotInterval", "slabPull", "hotspots", "islandHeight",
		"plateReorg", "speedMin", "speedMax", "riftWiggle", "heldLandPct"}
}

// Tunables. Distances are km, rates per Myr.
const (
	gapFactor     = 0.8 // r_gap in grid spacings
	overlapFactor = 0.5 // r_overlap in grid spacings

	arcDistKm      = 250.0 // Andean uplift peaks this far behind the trench
	upliftReachKm  = 700.0 // …and fades to zero here
	arcDistOceanKm = 150.0 // island arcs are narrower
	arcReachKm     = 450.0
	collisionKm    = 500.0 // radius a collision spreads its thickening over
	trenchKm       = 400.0

	upliftRate  = 200.0   // m/Myr at full convergence speed
	arcRate     = 800.0   // m/Myr for island arcs
	hotspotRate = 20000.0 // m/Myr under a plume: a shield volcano is built in well under 1 Myr
	vMaxKm      = 100.0   // convergence speed that gives full uplift, km/Myr
	trenchDepth = 2500.0  // m below the abyssal plain at the trench axis

	zMaxAndean    = 3800.0
	zMaxCollision = 6500.0
	zMaxArc       = 1500.0 // island-arc and hotspot summits at island height 1;
	zMaxHotspot   = 1000.0 // the "island height" setting scales both
	oceanFloor    = 6500.0

	erosionPerMyr = 0.008 // share of the relief above what the crust's thickness holds up that wears away per Myr
	rootKm        = 45.0  // a mountain root thicker than this wears thinner, so old belts end as uplands
	settlePerMyr  = 0.05  // share of a shortfall below that height the crust floats back up per Myr
	seamountDecay = 0.01
	isostasy      = 180.0 // m of uplift per km of added crust (Airy)
	mergeSpeedKm  = 5.0   // plates suture below this relative speed, km/Myr…
	sutureMyr     = 25.0  // …once they have been pressing together this long
	maxSpeedCmYr  = 15.0

	resampleEvery     = 16   // substeps between particle-count checks
	resampleTolerance = 0.06 // resample every plate to the grid beyond this drift
	defaultCrustRatio = 1.35 // continental crust ÷ land, for the provisional sea level
)

type pairEvent struct {
	a, b  uint16
	count int
	cell  int32
}

type sim struct {
	g         *grid.Grid
	p         pipeline.Params
	spacingKm float64
	radiusKm  float64
	rGap2     float64
	rOv2      float64

	// particles, struct-of-arrays
	local []geo.Vec3
	wpos  []geo.Vec3
	plate []uint16
	crust []uint8
	thick []float32
	elev  []float32 // continental: elevation. oceanic: uplift on top of the age–depth curve
	age   []float32
	oro   []uint8
	dead  []bool
	nDead int

	// plates
	q     []geo.Quat
	omega []geo.Vec3
	alive []bool
	cont  []bool
	cells []int

	// per grid cell
	owner     []int32
	second    []int32
	frontV    []float32 // convergence speed at an active subduction front, km/Myr
	frontTTL  []float32
	frontOver []uint16
	frontSub  []uint16

	hash     *grid.SpatialHash
	heap     *pq.MinHeap
	dist     []float64
	stamp    []int32
	doneGen  []int32
	gen      int32
	upl      []float32
	touched  []int32
	pairs    []pairEvent
	polarity map[uint32]uint16
	contact  map[uint32]float64 // Myr each pair of plates has spent colliding
	torque   []geo.Vec3
	pullN    []int
	hot      []geo.Vec3

	// plate reorganisation
	splitCells int // a plate larger than this rifts in two
	maxPlates  int
	riftNoise  noise.Noise

	stats world.DriftStats
}

func newSim(pl *world.Plates, p pipeline.Params, r *rand.Rand) *sim {
	g := grid.Get(pl.Level)
	n := g.N
	s := &sim{g: g, p: p, radiusKm: p.RadiusKm(), spacingKm: g.SpacingKm(p.RadiusKm())}
	rg, ro := gapFactor*g.Spacing, overlapFactor*g.Spacing
	s.rGap2, s.rOv2 = rg*rg, ro*ro
	s.local = append([]geo.Vec3(nil), g.Pos...)
	s.wpos = append([]geo.Vec3(nil), g.Pos...)
	s.plate = append([]uint16(nil), pl.Plate...)
	s.crust = append([]uint8(nil), pl.Crust...)
	s.thick = append([]float32(nil), pl.Thickness...)
	s.age = append([]float32(nil), pl.Age...)
	s.oro = append([]uint8(nil), pl.Orogeny...)
	s.elev = make([]float32, n)
	s.dead = make([]bool, n)
	s.upl = make([]float32, n)
	for i := 0; i < n; i++ {
		if pl.Crust[i] == world.Continental {
			s.elev[i] = pl.Elevation[i]
		}
	}
	k := len(pl.Table)
	s.q = make([]geo.Quat, k)
	s.omega = make([]geo.Vec3, k)
	s.alive = make([]bool, k)
	s.cont = make([]bool, k)
	s.cells = make([]int, k)
	s.torque = make([]geo.Vec3, k)
	s.pullN = make([]int, k)
	for i, row := range pl.Table {
		s.q[i] = geo.Identity
		s.omega[i] = row.Omega()
		s.alive[i] = true
		s.cont[i] = row.Continental
		s.cells[i] = row.Cells
	}
	s.owner = make([]int32, n)
	s.second = make([]int32, n)
	for i := range s.owner {
		s.owner[i] = int32(i)
		s.second[i] = -1
	}
	s.frontV = make([]float32, n)
	s.frontTTL = make([]float32, n)
	s.frontOver = make([]uint16, n)
	s.frontSub = make([]uint16, n)
	s.hash = grid.NewSpatialHash(rg)
	s.heap = pq.New(4096)
	s.dist = make([]float64, n)
	s.stamp = make([]int32, n)
	s.doneGen = make([]int32, n)
	s.polarity = map[uint32]uint16{}
	s.contact = map[uint32]float64{}
	s.splitCells = int(math.Max(2/float64(max(k, 1)), minSplitShare) * float64(n))
	s.maxPlates = max(2*k, k+8)
	s.riftNoise = noise.New(rng.Derive(p.MasterSeed(), "drift/rift"))
	for h := 0; h < p.Hotspots; h++ {
		z := 2*r.Float64() - 1
		a := r.Float64() * 2 * math.Pi
		s.hot = append(s.hot, geo.Vec3{X: math.Sqrt(1-z*z) * math.Cos(a), Y: math.Sqrt(1-z*z) * math.Sin(a), Z: z})
	}
	s.stats.Cells = n
	s.stats.MinParticles, s.stats.MaxParticles = n, n
	return s
}

func (s *sim) z(i int32) float64 {
	if s.crust[i] == world.Continental {
		return float64(s.elev[i])
	}
	return -world.OceanDepth(float64(s.age[i])) + float64(s.elev[i])
}

func (s *sim) count() int { return len(s.local) - s.nDead }

// compact drops dead particles, keeping order.
func (s *sim) compact() {
	if s.nDead == 0 {
		return
	}
	w := 0
	for i := range s.local {
		if s.dead[i] {
			continue
		}
		s.local[w], s.wpos[w], s.plate[w], s.crust[w] = s.local[i], s.wpos[i], s.plate[i], s.crust[i]
		s.thick[w], s.elev[w], s.age[w], s.oro[w] = s.thick[i], s.elev[i], s.age[i], s.oro[i]
		w++
	}
	s.truncate(w)
	s.nDead = 0
}

func (s *sim) truncate(n int) {
	s.local, s.wpos, s.plate, s.crust = s.local[:n], s.wpos[:n], s.plate[:n], s.crust[:n]
	s.thick, s.elev, s.age, s.oro = s.thick[:n], s.elev[:n], s.age[:n], s.oro[:n]
	s.dead = s.dead[:n]
	clear(s.dead)
	if cap(s.upl) < n {
		s.upl = make([]float32, n, n+n/4)
	}
	s.upl = s.upl[:n]
}

func (s *sim) add(pos geo.Vec3, plate uint16, crust uint8, thick, elev, age float32, oro uint8) int32 {
	s.local = append(s.local, s.q[plate].Conj().Rotate(pos))
	s.wpos = append(s.wpos, pos)
	s.plate = append(s.plate, plate)
	s.crust = append(s.crust, crust)
	s.thick = append(s.thick, thick)
	s.elev = append(s.elev, elev)
	s.age = append(s.age, age)
	s.oro = append(s.oro, oro)
	s.dead = append(s.dead, false)
	s.upl = append(s.upl, 0)
	return int32(len(s.local) - 1)
}

// move advances every plate's accumulated rotation.
func (s *sim) move(dt float64) {
	for i := range s.q {
		if !s.alive[i] {
			continue
		}
		rate := s.omega[i].Len()
		if rate == 0 {
			continue
		}
		s.q[i] = geo.AxisAngle(s.omega[i].Scale(1/rate), rate*dt).Mul(s.q[i]).Normalize()
	}
}

// sample finds, for every grid cell, the nearest particle and the nearest
// particle of another plate, and classifies the cell as owned, gap or overlap.
func (s *sim) sample() {
	par.For(len(s.local), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			s.wpos[i] = s.q[s.plate[i]].Rotate(s.local[i])
		}
	})
	s.hash.Build(s.wpos)
	items := s.hash.Items()
	par.For(s.g.N, func(lo, hi int) {
		var buf [27][2]int32
		for c := lo; c < hi; c++ {
			pc := s.g.Pos[c]
			nb := s.hash.Ranges(pc, &buf)
			n1, d1 := int32(-1), math.MaxFloat64
			for b := 0; b < nb; b++ {
				for _, i := range items[buf[b][0]:buf[b][1]] {
					dv := s.wpos[i].Sub(pc)
					if d := dv.Dot(dv); d < d1 || (d == d1 && i < n1) {
						n1, d1 = i, d
					}
				}
			}
			s.second[c] = -1
			if n1 < 0 || d1 > s.rGap2 {
				s.owner[c] = -1
				continue
			}
			s.owner[c] = n1
			if d1 > s.rOv2 {
				continue
			}
			pl := s.plate[n1]
			n2, d2 := int32(-1), s.rOv2
			for b := 0; b < nb; b++ {
				for _, i := range items[buf[b][0]:buf[b][1]] {
					if s.plate[i] == pl {
						continue
					}
					dv := s.wpos[i].Sub(pc)
					if d := dv.Dot(dv); d < d2 || (d == d2 && n2 >= 0 && i < n2) || (d == d2 && n2 < 0) {
						n2, d2 = i, d
					}
				}
			}
			s.second[c] = n2
		}
	})
	clear(s.cells)
	for _, o := range s.owner {
		if o >= 0 {
			s.cells[s.plate[o]]++
		}
	}
}

// spawn fills every gap cell with a new oceanic particle (age 0, ridge depth,
// 7 km thick), given to the plate of the nearest particle. Wide gaps fill
// inward from their edges, so a ridge splits evenly between its two plates.
func (s *sim) spawn() {
	g := s.g
	var queue []int32
	s.gen++
	for c := 0; c < g.N; c++ {
		if s.owner[c] >= 0 {
			continue
		}
		for _, j := range g.Neighbors(c) {
			if s.owner[j] >= 0 {
				queue = append(queue, int32(c))
				s.stamp[c] = s.gen
				break
			}
		}
	}
	if len(queue) == 0 {
		return
	}
	for h := 0; h < len(queue); h++ {
		c := queue[h]
		pc := g.Pos[c]
		best, bd := int32(-1), math.MaxFloat64
		for _, j := range g.Neighbors(int(c)) {
			o := s.owner[j]
			if o < 0 {
				if s.stamp[j] != s.gen {
					s.stamp[j] = s.gen
					queue = append(queue, j)
				}
				continue
			}
			dv := s.wpos[o].Sub(pc)
			if d := dv.Dot(dv); d < bd {
				best, bd = o, d
			}
		}
		pl := s.plate[best]
		s.owner[c] = s.add(pc, pl, world.Oceanic, 7, 0, 0, world.OroNone)
		s.cells[pl]++
		s.stats.Spawned++
	}
	s.stretch(queue)
}

// stretch thins the continental crust next to new ocean floor: a continent
// rifting apart leaves a margin that was stretched thin and sank, which the
// sea floods as a shelf. born are the cells that were just given ocean floor.
func (s *sim) stretch(born []int32) {
	var edge []int32
	for _, c := range born {
		for _, j := range s.g.Neighbors(int(c)) {
			if o := s.owner[j]; o >= 0 && !s.dead[o] && s.crust[o] == world.Continental {
				edge = append(edge, c)
				break
			}
		}
	}
	if len(edge) == 0 {
		return
	}
	continental := func(cell, _ int32) bool {
		o := s.owner[cell]
		return o >= 0 && !s.dead[o] && s.crust[o] == world.Continental
	}
	// Beyond twice the margin's width the cap is thicker than any crust that
	// is not a mountain root.
	reach := (2*world.MarginWidthKm + s.spacingKm) / s.radiusKm
	s.flood(edge, reach, continental, func(cell, _ int32, d float64) {
		i := s.owner[cell]
		if i < 0 || s.dead[i] || s.crust[i] != world.Continental {
			return
		}
		// d runs from the new ocean floor; the margin starts one cell in.
		most := world.MarginThickness(d*s.radiusKm - s.spacingKm)
		if t := float64(s.thick[i]); t > most+1e-3 { // a margin already stretched stays as it is
			s.elev[i] -= float32(world.CrustElevPerKm * (t - most))
			s.thick[i] = float32(most)
		}
	})
}

// flood is a multi-source Dijkstra over the grid out to maxDist radians.
// pass says whether the wave from a source may enter a cell; visit runs once
// per reached cell, nearest first.
func (s *sim) flood(sources []int32, maxDist float64, pass func(cell, src int32) bool, visit func(cell, src int32, d float64)) {
	g := s.g
	s.gen++
	gen := s.gen
	h := s.heap
	h.Reset()
	for _, c := range sources {
		s.dist[c] = 0
		s.stamp[c] = gen
		h.Push(pq.Item{Key: 0, Idx: c, Tag: c})
	}
	for h.Len() > 0 {
		it := h.Pop()
		c := it.Idx
		if s.doneGen[c] == gen {
			continue
		}
		s.doneGen[c] = gen
		visit(c, it.Tag, it.Key)
		o := int(g.NbrOff[c])
		for k, j := range g.Neighbors(int(c)) {
			if s.doneGen[j] == gen {
				continue
			}
			nd := it.Key + float64(g.Dist[o+k])
			if nd > maxDist || (s.stamp[j] == gen && nd >= s.dist[j]) || !pass(j, it.Tag) {
				continue
			}
			s.dist[j] = nd
			s.stamp[j] = gen
			h.Push(pq.Item{Key: nd, Idx: j, Tag: it.Tag})
		}
	}
}

func pairKey(a, b uint16) uint32 {
	if a > b {
		a, b = b, a
	}
	return uint32(a)<<16 | uint32(b)
}

// overlaps resolves every cell where two plates' crust meets, serially in
// cell-index order.
func (s *sim) overlaps() {
	g := s.g
	s.pairs = s.pairs[:0]
	for c := 0; c < g.N; c++ {
		b := s.second[c]
		if b < 0 {
			continue
		}
		a := s.owner[c]
		if a < 0 || s.dead[a] || s.dead[b] {
			continue
		}
		pa, pb := s.plate[a], s.plate[b]
		pos := g.Pos[c]
		vrel := s.omega[pb].Sub(s.omega[pa]).Cross(pos) // b relative to a
		speed := vrel.Len()
		if speed < 1e-7 {
			continue
		}
		// Plates sliding past each other change nothing.
		sep := s.wpos[a].Sub(s.wpos[b])
		if l := sep.Len(); l > 1e-9 && vrel.Dot(sep)/(l*speed) < 0.2 {
			continue
		}
		ca, cb := s.crust[a] == world.Continental, s.crust[b] == world.Continental
		switch {
		case ca && cb:
			s.collide(a, b, int32(c))
		case ca:
			s.subduct(b, a, int32(c), speed)
		case cb:
			s.subduct(a, b, int32(c), speed)
		default:
			// Older (denser) ocean crust subducts. The first contact fixes
			// the polarity for the plate pair so a trench does not flip.
			key := pairKey(pa, pb)
			loser, ok := s.polarity[key]
			if !ok {
				switch {
				case s.age[a] > s.age[b]:
					loser = pa
				case s.age[b] > s.age[a]:
					loser = pb
				default:
					loser = max(pa, pb)
				}
				s.polarity[key] = loser
			}
			if loser == pa {
				s.subduct(a, b, int32(c), speed)
			} else {
				s.subduct(b, a, int32(c), speed)
			}
		}
	}
}

// subduct deletes the losing particle and records an active front.
func (s *sim) subduct(loser, winner, c int32, speedRad float64) {
	s.dead[loser] = true
	s.nDead++
	s.stats.Subducted++
	v := float32(speedRad * s.radiusKm)
	over, sub := s.plate[winner], s.plate[loser]
	if s.frontTTL[c] <= 0 || v > s.frontV[c] {
		s.frontV[c] = v
	}
	s.frontOver[c], s.frontSub[c] = over, sub
	ttl := 2.5 * s.spacingKm / float64(v)
	s.frontTTL[c] = float32(math.Min(25, math.Max(2, ttl)))
	// Slab pull: the sinking edge drags its plate toward the trench.
	pos := s.g.Pos[c]
	if d := s.omega[sub].Sub(s.omega[over]).Cross(pos); d.Len() > 0 {
		s.torque[sub] = s.torque[sub].Add(pos.Cross(d.Norm()))
		s.pullN[sub]++
	}
}

// collide merges two continental particles: the one on the smaller plate is
// absorbed, and its crust thickens the belt around the suture.
func (s *sim) collide(a, b, c int32) {
	pa, pb := s.plate[a], s.plate[b]
	loser, winner := b, a
	if s.cells[pa] < s.cells[pb] || (s.cells[pa] == s.cells[pb] && pa > pb) {
		loser, winner = a, b
	}
	s.dead[loser] = true
	s.nDead++
	s.stats.Collided++
	added := float64(s.thick[loser]) * s.p.CollisionStrength

	type hit struct {
		i int32
		w float64
	}
	var hits []hit
	sum := 0.0
	radius := collisionKm / s.radiusKm
	particleAt := func(cell int32) int32 {
		if cell == c {
			return winner
		}
		return s.owner[cell]
	}
	s.flood([]int32{c}, radius,
		func(cell, _ int32) bool {
			i := s.owner[cell]
			return i >= 0 && !s.dead[i] && s.crust[i] == world.Continental
		},
		func(cell, _ int32, d float64) {
			i := particleAt(cell)
			if i < 0 || s.dead[i] || s.crust[i] != world.Continental {
				return
			}
			w := 1 - d/radius
			w *= w
			hits = append(hits, hit{i, w})
			sum += w
		})
	for _, h := range hits {
		dT := added * h.w / sum
		s.thick[h.i] += float32(dT)
		room := math.Max(0, 1-float64(s.elev[h.i])/zMaxCollision)
		s.elev[h.i] += float32(isostasy * dT * room)
		s.oro[h.i] = world.OroCollision
	}

	lo, hi := min(pa, pb), max(pa, pb)
	for k := range s.pairs {
		if s.pairs[k].a == lo && s.pairs[k].b == hi {
			s.pairs[k].count++
			s.pairs[k].cell = c
			return
		}
	}
	s.pairs = append(s.pairs, pairEvent{lo, hi, 1, c})
}

// feedback slows colliding plates toward their common motion and sutures
// them once they have pressed together for a long time and barely move
// against each other. A brief touch only slows them: two continents can
// collide for tens of Myr and stay separate plates, as India and Asia do.
func (s *sim) feedback(dt float64) {
	scale := s.spacingKm / 110
	for _, pe := range s.pairs {
		a, b := pe.a, pe.b
		if !s.alive[a] || !s.alive[b] {
			continue
		}
		key := pairKey(a, b)
		s.contact[key] += dt
		f := 1 - math.Exp(-0.01*float64(pe.count)*scale*scale)
		wa, wb := float64(s.cells[a]), float64(s.cells[b])
		if wa+wb == 0 {
			continue
		}
		mean := s.omega[a].Scale(wa).Add(s.omega[b].Scale(wb)).Scale(1 / (wa + wb))
		s.omega[a] = s.omega[a].Add(mean.Sub(s.omega[a]).Scale(f))
		s.omega[b] = s.omega[b].Add(mean.Sub(s.omega[b]).Scale(f))
		rel := s.omega[a].Sub(s.omega[b]).Cross(s.g.Pos[pe.cell]).Len() * s.radiusKm
		if rel < mergeSpeedKm && s.contact[key] >= sutureMyr {
			keep, drop := a, b
			if wb > wa {
				keep, drop = b, a
			}
			delete(s.contact, key)
			s.merge(keep, drop, mean)
		}
	}
}

func (s *sim) merge(keep, drop uint16, omega geo.Vec3) {
	inv := s.q[keep].Conj()
	rot := inv.Mul(s.q[drop])
	for i := range s.local {
		if s.plate[i] == drop {
			s.local[i] = rot.Rotate(s.local[i])
			s.plate[i] = keep
		}
	}
	s.omega[keep] = omega
	s.alive[drop] = false
	s.cells[keep] += s.cells[drop]
	s.cells[drop] = 0
	s.cont[keep] = s.cont[keep] || s.cont[drop]
	for c := range s.frontOver {
		if s.frontOver[c] == drop {
			s.frontOver[c] = keep
		}
		if s.frontSub[c] == drop {
			s.frontSub[c] = keep
		}
	}
	s.stats.PlateMerges++
}

func (s *sim) activeFronts() []int32 {
	var out []int32
	for c, t := range s.frontTTL {
		if t > 0 {
			out = append(out, int32(c))
		}
	}
	return out
}

// approach is how far a volcano at height z grows in dt when it builds at
// `rate` from the deep sea floor and slows as it nears its summit height
// `top`. It is the exact solution of that saturating growth, so a long step
// can never overshoot the summit.
func approach(z, top, rate, dt float64) float64 {
	if z >= top || rate <= 0 {
		return 0
	}
	return (top - z) * (1 - math.Exp(-rate*dt/(top+oceanFloor)))
}

// upliftProfile rises from 0 at the trench, peaks at the arc and falls back
// to 0 at the reach.
func upliftProfile(dKm, arc, reach float64) float64 {
	if dKm >= reach {
		return 0
	}
	if dKm <= arc {
		return math.Sin(math.Pi / 2 * dKm / arc)
	}
	c := math.Cos(math.Pi / 2 * (dKm - arc) / (reach - arc))
	return c * c
}

// uplift raises the overriding plate behind every active subduction front.
func (s *sim) uplift(dt float64) {
	fronts := s.activeFronts()
	if len(fronts) > 0 {
		s.touched = s.touched[:0]
		onOverriding := func(cell, src int32) bool {
			i := s.owner[cell]
			return i >= 0 && !s.dead[i] && s.plate[i] == s.frontOver[src]
		}
		s.flood(fronts, upliftReachKm/s.radiusKm, onOverriding,
			func(cell, src int32, d float64) {
				if !onOverriding(cell, src) {
					return
				}
				i := s.owner[cell]
				dKm := d * s.radiusKm
				v := math.Min(1, float64(s.frontV[src])/vMaxKm)
				z := s.z(i)
				var dz float64
				if s.crust[i] == world.Continental {
					dz = upliftRate * s.p.SubductionStrength * upliftProfile(dKm, arcDistKm, upliftReachKm) *
						v * math.Max(0, 1-z/zMaxAndean) * dt
				} else {
					dz = approach(z, zMaxArc*s.p.IslandHeight,
						arcRate*s.p.SubductionStrength*upliftProfile(dKm, arcDistOceanKm, arcReachKm)*v, dt)
				}
				if dz <= 0 {
					return
				}
				if s.upl[i] == 0 {
					s.touched = append(s.touched, i)
				}
				if float32(dz) > s.upl[i] {
					s.upl[i] = float32(dz)
				}
			})
		for _, i := range s.touched {
			s.elev[i] += s.upl[i]
			if s.crust[i] == world.Continental {
				// The range is squeezed crust: it thickens as a collision
				// does, so a third of its height outlasts the erosion.
				s.thick[i] += s.upl[i] / isostasy
			}
			s.upl[i] = 0
			if s.crust[i] == world.Continental {
				if s.oro[i] != world.OroCollision {
					s.oro[i] = world.OroAndean
				}
			} else {
				s.oro[i] = world.OroIslandArc
			}
		}
	}
	for c := range s.frontTTL {
		if s.frontTTL[c] > 0 {
			if s.frontTTL[c] -= float32(dt); s.frontTTL[c] <= 0 {
				s.frontTTL[c], s.frontV[c] = 0, 0
			}
		}
	}
}

// hotspots build volcanoes on whatever crust sits above each fixed plume.
func (s *sim) hotspots(dt float64) {
	for _, h := range s.hot {
		i := s.owner[s.g.Nearest(h)]
		if i < 0 || s.dead[i] {
			continue
		}
		z := s.z(i)
		if s.crust[i] == world.Continental {
			s.elev[i] += float32(80 * dt * math.Max(0, 1-z/3000))
			continue
		}
		s.elev[i] += float32(approach(z, zMaxHotspot*s.p.IslandHeight, hotspotRate, dt))
		if s.oro[i] == world.OroNone {
			s.oro[i] = world.OroHotspot
		}
	}
}

// ageAndErode ages the ocean floor, lets seamounts subside and wears
// continental relief down.
func (s *sim) ageAndErode(dt float64) {
	e := float32(erosionPerMyr * s.p.DriftErosion * dt)
	if e > 1 {
		e = 1
	}
	sd := float32(1 - math.Min(1, seamountDecay*dt))
	settle := float32(math.Min(1, settlePerMyr*dt))
	fdt := float32(dt)
	par.For(len(s.local), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if s.crust[i] == world.Oceanic {
				s.age[i] += fdt
				s.elev[i] *= sd
				continue
			}
			// Relief above what the crust's thickness holds up wears away; a
			// thick root wears thinner with it; and crust standing lower than
			// its thickness holds up floats back up.
			if s.thick[i] > rootKm {
				s.thick[i] -= e * (s.thick[i] - rootKm)
			}
			iso := float32(world.CrustElevation(float64(s.thick[i])))
			if s.elev[i] > iso {
				s.elev[i] -= e * (s.elev[i] - iso)
			} else {
				s.elev[i] += settle * (iso - s.elev[i])
			}
		}
	})
}

// slabPull accelerates plates toward their subducting edges.
func (s *sim) slabPull(dt float64) {
	maxRate := world.RadPerMyr(maxSpeedCmYr, s.radiusKm)
	for i := range s.torque {
		n := s.pullN[i]
		t := s.torque[i]
		s.torque[i], s.pullN[i] = geo.Vec3{}, 0
		if n == 0 || s.p.SlabPull <= 0 || !s.alive[i] || t.Len() == 0 {
			continue
		}
		gain := s.p.SlabPull * world.RadPerMyr(0.02, s.radiusKm) * dt * math.Min(1, float64(n)/8)
		w := s.omega[i].Add(t.Norm().Scale(gain))
		if l := w.Len(); l > maxRate {
			w = w.Scale(maxRate / l)
		}
		s.omega[i] = w
	}
}

// resample replaces every particle by one per grid cell, copied from the
// cell's owner. It resets the particle count exactly.
func (s *sim) resample() {
	s.compact()
	s.sample()
	s.spawn()
	n := s.g.N
	local := make([]geo.Vec3, n)
	wpos := make([]geo.Vec3, n)
	plate := make([]uint16, n)
	crust := make([]uint8, n)
	thick := make([]float32, n)
	elev := make([]float32, n)
	age := make([]float32, n)
	oro := make([]uint8, n)
	for c := 0; c < n; c++ {
		o := s.owner[c]
		pl := s.plate[o]
		wpos[c] = s.g.Pos[c]
		local[c] = s.q[pl].Conj().Rotate(s.g.Pos[c])
		plate[c], crust[c], thick[c], elev[c], age[c], oro[c] = pl, s.crust[o], s.thick[o], s.elev[o], s.age[o], s.oro[o]
		s.owner[c] = int32(c)
		s.second[c] = -1
	}
	s.local, s.wpos, s.plate, s.crust, s.thick, s.elev, s.age, s.oro = local, wpos, plate, crust, thick, elev, age, oro
	s.dead = make([]bool, n)
	s.upl = make([]float32, n)
	s.nDead = 0
	s.stats.Resamples++
}

func (s *sim) substep(dt float64) {
	s.compact()
	s.move(dt)
	s.sample()
	s.spawn()
	s.overlaps()
	s.feedback(dt)
	s.uplift(dt)
	s.hotspots(dt)
	s.ageAndErode(dt)
	s.slabPull(dt)
	s.stats.Substeps++
	n := s.count()
	s.stats.MinParticles = min(s.stats.MinParticles, n)
	s.stats.MaxParticles = max(s.stats.MaxParticles, n)
	if s.stats.Substeps%resampleEvery == 0 {
		if dev := math.Abs(float64(n)/float64(s.g.N) - 1); dev > resampleTolerance {
			s.resample()
		}
	}
}

// fields samples the particles onto the tectonic grid. Trench depth is
// recomputed here from the active fronts rather than accumulated.
func (s *sim) fields() *world.Drift {
	s.compact()
	s.sample()
	s.spawn()
	g := s.g
	n := g.N
	d := &world.Drift{Level: g.Level,
		Plate: make([]uint16, n), Crust: make([]uint8, n), Thickness: make([]float32, n),
		Elevation: make([]float32, n), Age: make([]float32, n), Orogeny: make([]uint8, n)}
	par.For(n, func(lo, hi int) {
		for c := lo; c < hi; c++ {
			i := s.owner[c]
			d.Plate[c], d.Crust[c], d.Thickness[c] = s.plate[i], s.crust[i], s.thick[i]
			d.Elevation[c], d.Orogeny[c] = float32(s.z(i)), s.oro[i]
			if s.crust[i] == world.Oceanic {
				d.Age[c] = s.age[i]
			}
		}
	})
	if fronts := s.activeFronts(); len(fronts) > 0 {
		seaward := func(cell, src int32) bool {
			return d.Crust[cell] == world.Oceanic && d.Plate[cell] != s.frontOver[src]
		}
		reach := trenchKm / s.radiusKm
		s.flood(fronts, reach, seaward, func(cell, src int32, dd float64) {
			if !seaward(cell, src) {
				return
			}
			w := 1 - dd/reach
			d.Elevation[cell] -= float32(trenchDepth * w * w * math.Min(1, float64(s.frontV[src])/50))
		})
	}
	return d
}

func frameOf(g *grid.Grid, d *world.Drift, myr float64) *world.Frame {
	f := &world.Frame{Myr: myr, Elevation: make([]int16, g.N),
		Plate: append([]uint16(nil), d.Plate...), Crust: append([]uint8(nil), d.Crust...)}
	cont := 0.0
	for i, e := range d.Elevation {
		f.Elevation[i] = int16(math.Max(-32000, math.Min(32000, math.Round(float64(e)))))
		if d.Crust[i] == world.Continental {
			cont += float64(g.Area[i])
		}
	}
	land := cont / (4 * math.Pi) / defaultCrustRatio
	f.SeaLevel, _ = world.Percentile(d.Elevation, g.Area, 1-land)
	return f
}

func (s *sim) table(d *world.Drift, base []world.PlateInfo) []world.PlateInfo {
	g := s.g
	// Plates born in a rift during the run get rows after the original ones.
	base = append([]world.PlateInfo(nil), base...)
	for i := len(base); i < len(s.q); i++ {
		base = append(base, world.PlateInfo{ID: i})
	}
	sums := make([]geo.Vec3, len(base))
	cells := make([]int, len(base))
	for c := 0; c < g.N; c++ {
		id := d.Plate[c]
		sums[id] = sums[id].Add(g.Pos[c].Scale(float64(g.Area[c])))
		cells[id]++
	}
	out := make([]world.PlateInfo, len(base))
	for i, row := range base {
		row.Alive = s.alive[i] && cells[i] > 0
		row.Cells = cells[i]
		row.Continental = s.cont[i]
		if rate := s.omega[i].Len(); rate > 0 {
			row.Axis, row.Rate = s.omega[i].Scale(1/rate), rate
		} else {
			row.Rate = 0
		}
		if sums[i].Len() > 0 {
			row.Centroid = sums[i].Norm()
		}
		row.FillDerived(s.radiusKm)
		out[i] = row
	}
	return out
}

func (st Stage) Run(ctx context.Context, in pipeline.Inputs, p pipeline.Params, r *rand.Rand,
	progress func(float64, string)) (pipeline.Output, error) {
	pl := in.Get("plates").(*world.Plates)
	g := grid.Get(pl.Level)
	s := newSim(pl, p, r)

	// With the sea level held, every frame shows the one sea level fitted to
	// land % at the start, so the timeline shows the land growing or shrinking.
	hold := p.HeldLandPct() > 0
	var held float32
	if hold {
		held = sealevel.Held(pl, p.HeldLandPct())
	}
	var frames []*world.Frame
	emit := func(d *world.Drift, myr float64) {
		f := frameOf(g, d, myr)
		if hold {
			f.SeaLevel = held
		}
		frames = append(frames, f)
		if in.Frame != nil {
			in.Frame(len(frames)-1, myr, f)
		}
	}
	cur := &world.Drift{Level: g.Level, Plate: pl.Plate, Crust: pl.Crust, Thickness: pl.Thickness,
		Elevation: pl.Elevation, Age: pl.Age, Orogeny: pl.Orogeny}
	emit(cur, 0)

	steps := p.DriftSteps
	myr := 0.0
	nextReorg := p.PlateReorg
	for step := 1; step <= steps; step++ {
		if p.PlateReorg > 0 && myr >= nextReorg-1e-9 {
			s.reorganize(r)
			nextReorg += p.PlateReorg
		}
		maxRate := 0.0
		for i, w := range s.omega {
			if s.alive[i] {
				maxRate = math.Max(maxRate, w.Len())
			}
		}
		// The fastest plate moves at most half a grid spacing per substep.
		sub := 1
		if maxRate > 0 {
			sub = int(math.Ceil(p.MyrPerStep * maxRate / (0.5 * g.Spacing)))
		}
		dt := p.MyrPerStep / float64(sub)
		for k := 0; k < sub; k++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			s.substep(dt)
		}
		myr += p.MyrPerStep
		if step%p.SnapshotInterval == 0 || step == steps {
			cur = s.fields()
			emit(cur, myr)
		}
		progress(float64(step)/float64(steps), fmt.Sprintf("step %d/%d", step, steps))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	out := cur
	if steps == 0 || out.Plate == nil {
		out = s.fields()
	}
	// Copy so the output never aliases the upstream stage's slices.
	out = &world.Drift{Level: g.Level,
		Plate: append([]uint16(nil), out.Plate...), Crust: append([]uint8(nil), out.Crust...),
		Thickness: append([]float32(nil), out.Thickness...), Elevation: append([]float32(nil), out.Elevation...),
		Age: append([]float32(nil), out.Age...), Orogeny: append([]uint8(nil), out.Orogeny...)}
	out.Table = s.table(out, pl.Table)
	omega := make([]geo.Vec3, len(out.Table))
	for i, row := range out.Table {
		omega[i] = row.Omega()
	}
	out.Boundary = world.ClassifyBoundaries(g, out.Plate, omega)
	out.Frames = frames
	out.SeaLevel = frames[len(frames)-1].SeaLevel
	cont := 0.0
	for i, c := range out.Crust {
		if c == world.Continental {
			cont += float64(g.Area[i])
		}
	}
	s.stats.Particles = s.count()
	s.stats.ContinentalPct = 100 * cont / (4 * math.Pi)
	s.stats.TotalMyr = myr
	out.Stats = s.stats
	return out, nil
}
