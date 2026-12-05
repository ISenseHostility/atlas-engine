package region

import (
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/rng"
	"planet/internal/world"
)

// Villages and tracks are laid on a lattice fixed to the planet, not to a
// region's raster, so two regions that overlap agree on them: the same
// villages with the same names in the same places, joined by the same
// tracks, and a square beside another continues it.
//
// The lattice is a cube laid around the planet, each face cut into cells of
// equal angle, level after level, each cell into four. A cell of any level
// has one spot where a village may stand: the spot of one of its four
// children, down to the finest level, where it is a fixed place in the
// cell. A region reads the level whose cells are about an eleventh of its
// width. Whether a village stands on a spot follows from the world alone:
// the people, the country and the climate of the world's cell there, and a
// number drawn from the spot itself.

const (
	// The finest cells of the lattice are about this far across, km.
	latticeBaseKm = 1.5
	// A region reads cells about 1/villageCells of its width across, and a
	// village stands in villageShare of them where the land is crowded.
	villageCells, villageShare = 11.0, 0.42
	// Sites this many cells beyond the raster are worked out too: their
	// tracks may cross it, and the villages inside may lead to them.
	latticeMargin = 3
	// A village's track leads to a larger village within linkCells cells,
	// or to a town or a road within wayCells.
	linkCells, wayCells = 2.6, 6.0
)

// hashOf hashes numbers into one.
func hashOf(seed uint64, vals ...uint64) uint64 {
	h := seed
	for _, v := range vals {
		h ^= v + 0x9E3779B97F4A7C15 + (h << 6) + (h >> 2)
		h ^= h >> 30
		h *= 0xBF58476D1CE4E5B9
		h ^= h >> 27
		h *= 0x94D049BB133111EB
		h ^= h >> 31
	}
	return h
}

// unit01 turns a hash into a number in 0…1.
func unit01(h uint64) float64 { return float64(h>>11) / float64(1<<53) }

// cubeFace is the face of the cube a direction looks through, and the two
// angles across it, each −π/4…π/4.
func cubeFace(d geo.Vec3) (face int, a, b float64) {
	ax, ay, az := math.Abs(d.X), math.Abs(d.Y), math.Abs(d.Z)
	neg := func(v float64) int {
		if v < 0 {
			return 1
		}
		return 0
	}
	switch {
	case ax >= ay && ax >= az:
		return neg(d.X), math.Atan(d.Y / ax), math.Atan(d.Z / ax)
	case ay >= az:
		return 2 + neg(d.Y), math.Atan(d.Z / ay), math.Atan(d.X / ay)
	default:
		return 4 + neg(d.Z), math.Atan(d.X / az), math.Atan(d.Y / az)
	}
}

// cubeDir is the direction through a face at two angles.
func cubeDir(face int, a, b float64) geo.Vec3 {
	u, v, s := math.Tan(a), math.Tan(b), 1.0
	if face%2 == 1 {
		s = -1
	}
	switch face / 2 {
	case 0:
		return geo.Vec3{X: s, Y: u, Z: v}.Norm()
	case 1:
		return geo.Vec3{X: v, Y: s, Z: u}.Norm()
	default:
		return geo.Vec3{X: u, Y: v, Z: s}.Norm()
	}
}

// site is a village of the lattice: where it stands on the planet and on
// this region's raster, and who lives there.
type site struct {
	id       uint64 // the spot's own number: the lower, the sooner it is kept
	dir      geo.Vec3
	lon, lat float64 // degrees
	x, y     float64 // on the raster, or beyond it
	people   float64
	culture  int
	country  int
	// placed is true for a village that stands on this raster.
	placed bool
}

// before reports whether village a outranks b: the larger, then the lower number.
func (a site) before(b site) bool {
	if a.people != b.people {
		return a.people > b.people
	}
	return a.id < b.id
}

// villageSites lists the villages of the lattice on the raster and a few
// cells around it, the lowest number first, and the width of a cell in km.
// gapKm is how far apart the region wants its villages at least.
func (r *Region) villageSites(w World, gapKm float64) ([]site, float64) {
	c, cl := w.Countries, w.Climate
	if c == nil || cl == nil || len(c.Density) != len(c.Country) {
		return nil, 0
	}
	seed := uint64(rng.Derive(w.MasterSeed, "region-lattice"))
	quarter := r.RadiusKm * math.Pi / 2
	want := 2 * gapKm
	mBase := min(22, max(1, int(math.Ceil(math.Log2(quarter/latticeBaseKm)))))
	m := min(mBase, max(1, int(math.Round(math.Log2(quarter/want)))))
	cells := 1 << m
	sKm := quarter / float64(cells)
	share := villageShare * (sKm / want) * (sKm / want)
	px := r.KmPerPixel
	wd := float64(r.Size)

	// The cells the raster and its margin touch.
	type cell struct{ face, i, j int }
	seen := map[cell]bool{}
	var list []cell
	index := func(a float64) int {
		return min(cells-1, max(0, int(math.Floor((a/(math.Pi/2)+0.5)*float64(cells)))))
	}
	step := math.Max(1, sKm/px/2)
	margin := latticeMargin * sKm / px
	for y := -margin; y <= wd+margin; y += step {
		for x := -margin; x <= wd+margin; x += step {
			face, a, b := cubeFace(r.Dir(x, y))
			if k := (cell{face, index(a), index(b)}); !seen[k] {
				seen[k] = true
				list = append(list, k)
			}
		}
	}
	sort.Slice(list, func(a, b int) bool {
		if list[a].face != list[b].face {
			return list[a].face < list[b].face
		}
		if list[a].i != list[b].i {
			return list[a].i < list[b].i
		}
		return list[a].j < list[b].j
	})

	gc, gl := grid.Get(c.Level), grid.Get(cl.Level)
	// The towns of the world: no village stands in the shadow of one.
	var towns []geo.Vec3
	deg := math.Pi / 180
	for _, row := range c.Table {
		towns = append(towns, geo.FromLonLat(row.CapitalLon*deg, row.CapitalLat*deg))
	}
	for _, city := range c.Cities {
		towns = append(towns, geo.FromLonLat(city.Lon*deg, city.Lat*deg))
	}
	reach := math.Max(1.5, math.Min(6, gapKm/4))
	var sites []site
	for _, k := range list {
		// Down to the finest cell: one child at every level.
		i, j := k.i, k.j
		for l := m; l < mBase; l++ {
			h := hashOf(seed, uint64(k.face), uint64(i), uint64(j), uint64(l), 1)
			i, j = 2*i+int(h&1), 2*j+int(h>>1&1)
		}
		fine := float64(uint64(1) << mBase)
		h := hashOf(seed, uint64(k.face), uint64(i), uint64(j), 2)
		a := ((float64(i)+0.15+0.7*unit01(h))/fine - 0.5) * math.Pi / 2
		b := ((float64(j)+0.15+0.7*unit01(hashOf(h, 7)))/fine - 0.5) * math.Pi / 2
		dir := cubeDir(k.face, a, b)
		cc := gc.Nearest(dir)
		country := int(c.Country[cc])
		if c.Country[cc] == world.CountryWater || c.Country[cc] == world.CountryUnclaimed || country > len(c.Table) {
			continue
		}
		d := float64(c.Density[cc])
		if d < villageMinDensity {
			continue
		}
		ci := gl.Nearest(dir)
		if float64(cl.TempWarm[ci]) < villageMinWarm || (len(cl.Ice) > 0 && cl.Ice[ci] > 0) {
			continue
		}
		id := hashOf(seed, uint64(k.face), uint64(i), uint64(j), 3)
		if unit01(id) >= share*(0.45+0.55*math.Min(1, math.Sqrt(d/60))) {
			continue
		}
		near := false
		for _, t := range towns {
			if geo.Dist(t, dir)*r.RadiusKm < gapKm {
				near = true
				break
			}
		}
		if near {
			continue
		}
		s := site{id: id, dir: dir, country: country}
		lon, lat := geo.LonLat(dir)
		s.lon, s.lat = lon/deg, lat/deg
		if len(c.Culture) == len(c.Country) {
			if u := int(c.Culture[cc]); u >= 1 && u <= len(c.Cultures) {
				s.culture = u
			}
		}
		// Some are a hamlet and some nearly a town, on the same ground.
		people := d * math.Pi * reach * reach * 0.35 * (0.45 + 1.4*unit01(hashOf(id, 4)))
		s.people = math.Round(math.Max(120, math.Min(9000, people))/10) * 10
		x, y, ok := r.Pixel(dir)
		if !ok {
			continue
		}
		s.x, s.y = x, y
		sites = append(sites, s)
	}
	// Two that stand too close: the one with the lower number stays.
	apartKm := math.Max(10.5*px, 0.5*sKm)
	drop := make([]bool, len(sites))
	for a := range sites {
		for b := range sites {
			if a != b && sites[b].id < sites[a].id && geo.Dist(sites[a].dir, sites[b].dir)*r.RadiusKm < apartKm {
				drop[a] = true
				break
			}
		}
	}
	kept := sites[:0]
	for k, s := range sites {
		if !drop[k] {
			kept = append(kept, s)
		}
	}
	sort.Slice(kept, func(a, b int) bool { return kept[a].id < kept[b].id })
	return kept, sKm
}

// ways lays the track of every village of the lattice: to the nearest
// larger village close by, or to the nearest town or road. A track is a
// line fixed by its two ends on the planet, so every region draws it the
// same; one that would cross open water goes round by the raster instead.
func (r *Region) ways(w World, sites []site, sKm float64, slope []float32, river []bool) []Line {
	c := w.Countries
	if len(sites) == 0 || c == nil {
		return nil
	}
	R := r.RadiusKm
	deg := math.Pi / 180
	wd := r.Size
	// What lies within reach of the raster and its margin.
	span := (r.SizeKm*0.75 + (latticeMargin+wayCells)*sKm) / R
	centre := r.Dir(float64(wd)/2, float64(wd)/2)
	var towns []geo.Vec3
	add := func(lon, lat float64) {
		if p := geo.FromLonLat(lon*deg, lat*deg); geo.Dist(p, centre) <= span {
			towns = append(towns, p)
		}
	}
	for _, row := range c.Table {
		add(row.CapitalLon, row.CapitalLat)
	}
	for _, city := range c.Cities {
		add(city.Lon, city.Lat)
	}
	var roads [][2]geo.Vec3
	for _, road := range c.Roads {
		var prev geo.Vec3
		for k, p := range road.Points {
			cur := geo.FromLonLat(float64(p[0])*deg, float64(p[1])*deg)
			if k > 0 && (geo.Dist(cur, centre) <= span || geo.Dist(prev, centre) <= span) {
				roads = append(roads, [2]geo.Vec3{prev, cur})
			}
			prev = cur
		}
	}
	// Where a village stands on this raster it may have been moved off the water.
	at := func(s site) geo.Vec3 {
		if s.placed {
			return r.Dir(s.x, s.y)
		}
		return s.dir
	}
	order := make([]int, len(sites))
	for k := range order {
		order[k] = k
	}
	sort.Slice(order, func(a, b int) bool { return sites[order[a]].before(sites[order[b]]) })
	var tg *trackGrid
	var out []Line
	for _, k := range order {
		v := sites[k]
		best, to := math.Inf(1), geo.Vec3{}
		for _, t := range towns {
			if d := geo.Dist(v.dir, t) * R; d < best && d <= wayCells*sKm {
				best, to = d, t
			}
		}
		for _, seg := range roads {
			e := seg[1].Sub(seg[0])
			u := 0.0
			if l2 := e.Dot(e); l2 > 0 {
				u = math.Max(0, math.Min(1, v.dir.Sub(seg[0]).Dot(e)/l2))
			}
			p := seg[0].Add(e.Scale(u)).Norm()
			if d := geo.Dist(v.dir, p) * R; d < best && d <= wayCells*sKm {
				best, to = d, p
			}
		}
		for j, u := range sites {
			if j != k && u.before(v) {
				if d := geo.Dist(v.dir, u.dir) * R; d < best && d <= linkCells*sKm {
					best, to = d, at(u)
				}
			}
		}
		if math.IsInf(best, 1) {
			continue
		}
		from := at(v)
		ax, ay, okA := r.Pixel(from)
		bx, by, okB := r.Pixel(to)
		normal := from.Cross(to)
		if !okA || !okB || normal.Len() < 1e-12 {
			continue
		}
		normal = normal.Norm()
		length := to.Sub(from).Len()
		h1, h2 := 2*unit01(hashOf(v.id, 11))-1, 2*unit01(hashOf(v.id, 12))-1
		n := max(2, int(math.Ceil(math.Hypot(bx-ax, by-ay)/1.5)))
		var runs []Line
		var run Line
		wet := 0
		for q := 0; q <= n; q++ {
			t := float64(q) / float64(n)
			off := length * (0.10*math.Sin(math.Pi*t)*h1 + 0.05*math.Sin(2*math.Pi*t)*h2)
			x, y, ok := r.Pixel(from.Add(to.Sub(from).Scale(t)).Add(normal.Scale(off)).Norm())
			if q == 0 {
				x, y = ax, ay
			}
			if !ok || !r.Inside(x, y) {
				if len(run) >= 2 {
					runs = append(runs, run)
				}
				run = nil
				continue
			}
			if i := int(y)*wd + int(x); r.Ocean[i] != 0 || r.Lake[i] != 0 {
				wet++
			}
			run = append(run, [2]float32{float32(x), float32(y)})
		}
		if len(run) >= 2 {
			runs = append(runs, run)
		}
		if wet > 2 {
			// Round the water, where both ends lie on the raster.
			runs = nil
			if r.Inside(ax, ay) && r.Inside(bx, by) {
				if tg == nil {
					tg = r.newTrackGrid(slope, river)
				}
				if line := tg.path(ax, ay, bx, by); len(line) >= 2 {
					runs = []Line{line}
				}
			}
		}
		out = append(out, runs...)
	}
	return out
}
