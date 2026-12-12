package region

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strconv"

	"planet/internal/grid"
	"planet/internal/rng"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

// Most of each kind of sight the region pins.
const (
	maxPeaks   = 8
	maxFalls   = 6
	maxGorges  = 4
	maxLakes   = 5
	maxIslands = 6

	fallDrop   = 40.0  // m within fallReach
	fallReach  = 1.5   // km
	gorgeDepth = 300.0 // m under the ground a few km either side
	peakRise   = 150.0 // m a summit stands over the lowest ground around it
	peakFloor  = 300.0 // m above the sea
)

// Name streams of the region's sights, kept apart from the world's.
const (
	streamPeak = iota + 1
	streamFall
	streamGorge
	streamLake
	streamIsland
)

type pin struct {
	kind, form, note string
	stream           uint64
	at               int
	score            float64
}

// apart keeps the best pins, at most most of them, no two closer than gap pixels.
func apart(w int, cand []pin, most int, gap float64) []pin {
	sort.SliceStable(cand, func(a, b int) bool { return cand[a].score > cand[b].score })
	var out []pin
	for _, c := range cand {
		if len(out) == most {
			break
		}
		ok := true
		for _, o := range out {
			if math.Hypot(float64(c.at%w-o.at%w), float64(c.at/w-o.at/w)) < gap {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
		}
	}
	return out
}

// thousands writes a whole number with thin groups: 12,345.
func thousands(v float64) string {
	s := strconv.FormatInt(int64(math.Round(math.Abs(v))), 10)
	for k := len(s) - 3; k > 0; k -= 3 {
		s = s[:k] + "," + s[k:]
	}
	if v < -0.5 {
		s = "−" + s
	}
	return s
}

func km(v float64) string {
	if v < 10 {
		return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
	}
	return thousands(v)
}

// findSights pins the summits, falls, gorges, lakes and islands that only
// this region's raster is fine enough to find, named in the language spoken
// where they are.
func (r *Region) findSights(g *grid.Grid, w World, rec []int32, q []float64) {
	wd := r.Size
	n := wd * wd
	px := r.KmPerPixel
	var cand []pin

	// Summits: the highest ground within a couple of km, standing well
	// over the lowest ground a few km out.
	near := max(2, int(math.Round(2/px)))
	far := min(24, max(4, int(math.Round(8/px))))
	var peaks []pin
	for i := 0; i < n; i++ {
		h := float64(r.Height[i])
		x, y := i%wd, i/wd
		if r.Ocean[i] != 0 || r.Lake[i] != 0 || h < peakFloor || x < near || y < near || x >= wd-near || y >= wd-near {
			continue
		}
		top := true
		for dy := -near; dy <= near && top; dy++ {
			for dx := -near; dx <= near; dx++ {
				j := (y+dy)*wd + x + dx
				if j != i && (r.Height[j] > r.Height[i] || (r.Height[j] == r.Height[i] && j < i)) {
					top = false
					break
				}
			}
		}
		if !top {
			continue
		}
		low := h
		for dy := -far; dy <= far; dy += 2 {
			for dx := -far; dx <= far; dx += 2 {
				xx, yy := x+dx, y+dy
				if xx >= 0 && yy >= 0 && xx < wd && yy < wd {
					low = math.Min(low, float64(r.Height[yy*wd+xx]))
				}
			}
		}
		if h-low >= peakRise {
			peaks = append(peaks, pin{kind: world.SightPeak, form: "Mount %s", stream: streamPeak, at: i, score: h,
				note: thousands(h) + " m"})
		}
	}
	peaks = apart(wd, peaks, maxPeaks, float64(wd)/6)
	if len(peaks) > 0 && float64(r.Height[peaks[0].at]) >= r.Stats.Highest-1 {
		peaks[0].note += " · the highest point of this region"
	}
	cand = append(cand, peaks...)

	// Falls and gorges: on the rivers drawn.
	th := riverThreshold(q, r)
	ring := max(3, int(math.Round(4/px)))
	var falls, gorges []pin
	for i := 0; i < n; i++ {
		if q[i] < th || r.Lake[i] != 0 || r.Ocean[i] != 0 || r.Ice[i] >= iceCover {
			continue
		}
		// The drop along the river within fallReach.
		c, dist := int32(i), 0.0
		for rec[c] >= 0 && dist < fallReach {
			t := rec[c]
			step := math.Hypot(float64(int(t)%wd-int(c)%wd), float64(int(t)/wd-int(c)/wd)) * px
			if dist+step > fallReach && dist > 0 {
				break
			}
			dist += step
			c = t
			if r.Ocean[c] != 0 || r.Lake[c] != 0 {
				break
			}
		}
		if drop := float64(r.Height[i] - r.Height[c]); drop >= fallDrop && dist > 0 {
			falls = append(falls, pin{kind: world.SightWaterfall, form: "%s Falls", stream: streamFall, at: i, score: drop * math.Sqrt(q[i]),
				note: fmt.Sprintf("the river comes down %s m in %s km · %s m³/s", thousands(drop), km(dist), km(q[i]))})
		}
		if q[i] < 4*th {
			continue
		}
		x, y := i%wd, i/wd
		sum, cnt := 0.0, 0
		for k := 0; k < 8; k++ {
			a := float64(k) * math.Pi / 4
			xx, yy := x+int(math.Round(float64(ring)*math.Cos(a))), y+int(math.Round(float64(ring)*math.Sin(a)))
			if xx >= 0 && yy >= 0 && xx < wd && yy < wd {
				sum += float64(r.Height[yy*wd+xx])
				cnt++
			}
		}
		if cnt == 8 {
			if depth := sum/8 - float64(r.Height[i]); depth >= gorgeDepth {
				gorges = append(gorges, pin{kind: world.SightCanyon, form: "%s Gorge", stream: streamGorge, at: i, score: depth,
					note: fmt.Sprintf("%s m deep · a river of %s m³/s", thousands(depth), km(q[i]))})
			}
		}
	}
	cand = append(cand, apart(wd, falls, maxFalls, float64(wd)/10)...)
	cand = append(cand, apart(wd, gorges, maxGorges, float64(wd)/8)...)

	// Lakes: the largest, pinned at their deepest water.
	lakes := make([]bool, n)
	for i, v := range r.Lake {
		lakes[i] = v != 0
	}
	label, sizes := parts(lakes, wd)
	deepest := make([]int, len(sizes))
	for i := range deepest {
		deepest[i] = -1
	}
	for i, l := range label {
		if l != 0 && (deepest[l] < 0 || r.Surface[i]-r.Height[i] > r.Surface[deepest[l]]-r.Height[deepest[l]]) {
			deepest[l] = i
		}
	}
	var lk []pin
	for l := 1; l < len(sizes); l++ {
		i := deepest[l]
		area := float64(sizes[l]) * px * px
		lk = append(lk, pin{kind: world.SightLake, form: "Lake %s", stream: streamLake, at: i, score: area,
			note: fmt.Sprintf("%s km² · %s m deep", km(area), thousands(float64(r.Surface[i]-r.Height[i])))})
	}
	cand = append(cand, apart(wd, lk, maxLakes, 0)...)

	// Islands too small for the world's grid to have seen.
	isles, _ := islands(r)
	var is []pin
	for _, s := range isles {
		area := float64(s.px) * px * px
		if s.px < 3 || area > 3*r.WorldKm*r.WorldKm {
			continue
		}
		form := "%s Island"
		if area < 50 {
			form = "%s Isle"
		}
		is = append(is, pin{kind: "island", form: form, stream: streamIsland, at: s.top, score: area,
			note: fmt.Sprintf("%s km² · rising to %s m", km(area), thousands(float64(s.height)))})
	}
	cand = append(cand, apart(wd, is, maxIslands, float64(wd)/12)...)

	// Names, in the language of the ground.
	src := w.Countries
	if src == nil {
		src = &world.Countries{}
	}
	namer := countries.NewStateNamer(src, uint64(rng.Derive(w.MasterSeed, "region-names")))
	for _, f := range src.Features {
		namer.Taken(f.Name)
	}
	for _, s := range src.Sights {
		namer.Taken(s.Name)
	}
	seen := map[string]bool{}
	for _, c := range cand {
		x, y := float64(c.at%wd)+0.5, float64(c.at/wd)+0.5
		lon, lat := r.LonLat(x, y)
		name := fmt.Sprintf(c.form, namer.Place(r.cultureNear(c.at), c.stream, placeID(lon, lat)))
		major := !seen[c.kind]
		seen[c.kind] = true
		r.Sights = append(r.Sights, Sight{Kind: c.kind, Name: name, Note: c.note, X: x, Y: y, Fine: true, Major: major})
	}
	r.Stats.FineSights = len(r.Sights)
}

// placeID names a spot by where it is on the planet, to a hundredth of a
// degree, so the same lake seen from two regions draws the same name.
func placeID(lon, lat float64) int32 {
	h := fnv.New32a()
	fmt.Fprintf(h, "%.2f,%.2f", lon, lat)
	return int32(h.Sum32() & 0x7fffffff)
}

// cultureNear is the culture of a pixel's ground, or of the nearest ground
// that has one; 0 for none.
func (r *Region) cultureNear(i int) int {
	if r.Culture == nil {
		return 0
	}
	wd := r.Size
	x, y := i%wd, i/wd
	for rad := 0; rad < 24; rad++ {
		for dy := -rad; dy <= rad; dy++ {
			for dx := -rad; dx <= rad; dx++ {
				if max(abs(dx), abs(dy)) != rad {
					continue
				}
				xx, yy := x+dx, y+dy
				if xx < 0 || yy < 0 || xx >= wd || yy >= wd {
					continue
				}
				if c := r.Culture[yy*wd+xx]; c != world.CultureWater && c != world.CultureNone {
					return int(c)
				}
			}
		}
	}
	return 0
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// placeWorld lays what the world already has on the region: its towns,
// roads and sea lanes, its sights, and the names of its countries and
// geography.
func (r *Region) placeWorld(w World) {
	c := w.Countries
	if c == nil {
		return
	}
	// A town's wealth, by its site: the capitals in table order, then the cities.
	wealth := func(site int) float64 {
		if w.Trade == nil || site >= len(w.Trade.Towns) {
			return 0
		}
		return math.Round(w.Trade.Towns[site].Wealth)
	}
	// What the chronicle tells of a town, by the cell it stands on.
	province := map[int32]int{}
	if w.History != nil {
		for k, p := range w.History.Provinces {
			province[p.Town] = k
		}
	}
	past := func(t *Town, cell int32) {
		t.province = -1
		k, ok := province[cell]
		if !ok || w.Chronicle == nil || k >= len(w.Chronicle.Towns) {
			return
		}
		tp := w.Chronicle.Towns[k]
		t.province = k
		t.culture = w.History.Provinces[k].Culture
		t.FoundedYearsAgo, t.Ancient, t.Past = tp.FoundedYearsAgo, tp.Ancient, tp.Text
		if tp.PeakYearsAgo > 0 && tp.PeakPeople > tp.People {
			t.PeakPeople, t.PeakYearsAgo = math.Round(tp.PeakPeople), tp.PeakYearsAgo
		}
		for _, era := range w.History.Eras {
			if k < len(era.Towns) && era.Towns[k] > 0 {
				t.firstPeople = era.Towns[k]
				break
			}
		}
	}
	// The ground under a town is the world's, so its plan is the same in every region.
	var gr *grounds
	if w.Erosion != nil && w.Hydrology != nil {
		gr = newGrounds(w)
	}
	ground := func(t *Town, cell int32) {
		if gr != nil {
			t.ground = gr.of(cell, t.Site, t.Port)
			t.strangers, t.strangerShare = gr.strangers(cell, t.culture)
		}
	}
	nameOf := map[int]string{}
	for k, row := range c.Table {
		nameOf[row.ID] = row.Name
		if x, y, ok := r.PixelDeg(row.CapitalLon, row.CapitalLat); ok && r.Inside(x, y) {
			t := Town{Name: row.CapitalName, Country: row.Name, Capital: true, Port: row.CapitalPort,
				Population: row.CapitalPopulation, X: x, Y: y, Wealth: wealth(k), Site: k, country: row.ID}
			past(&t, row.Capital)
			ground(&t, row.Capital)
			r.Towns = append(r.Towns, t)
		}
	}
	for k, city := range c.Cities {
		if x, y, ok := r.PixelDeg(city.Lon, city.Lat); ok && r.Inside(x, y) {
			t := Town{Name: city.Name, Country: nameOf[city.Country], Port: city.Port,
				Population: city.Population, X: x, Y: y, Wealth: wealth(len(c.Table) + k), Site: len(c.Table) + k, country: city.Country}
			past(&t, city.Cell)
			ground(&t, city.Cell)
			r.Towns = append(r.Towns, t)
		}
	}
	r.placeRuins(w)
	r.Roads = r.lines(c.Roads)
	r.Lanes = r.lines(c.Lanes)
	for _, s := range c.Sights {
		if x, y, ok := r.PixelDeg(s.Lon, s.Lat); ok && r.Inside(x, y) {
			r.Sights = append(r.Sights, Sight{Kind: s.Kind, Name: s.Name, Note: s.Note, X: x, Y: y, Major: s.Major})
		}
	}
	for _, f := range c.Features {
		if x, y, ok := r.PixelDeg(f.Lon, f.Lat); ok && r.Inside(x, y) {
			r.Labels = append(r.Labels, Label{Kind: f.Kind, Name: f.Name, X: x, Y: y})
		}
	}
	if r.Country != nil {
		wd := r.Size
		d := inward(r.Country, wd)
		best := map[uint8]int{}
		count := map[uint8]int{}
		for i, id := range r.Country {
			if id == world.CountryWater || id == world.CountryUnclaimed {
				continue
			}
			count[id]++
			if b, ok := best[id]; !ok || d[i] > d[b] {
				best[id] = i
			}
		}
		ids := make([]int, 0, len(best))
		for id := range best {
			ids = append(ids, int(id))
		}
		sort.Ints(ids)
		for _, id := range ids {
			if float64(count[uint8(id)]) < 0.004*float64(wd*wd) {
				continue
			}
			i := best[uint8(id)]
			r.Labels = append(r.Labels, Label{Kind: "country", Name: nameOf[id], X: float64(i%wd) + 0.5, Y: float64(i/wd) + 0.5})
		}
	}
}

// lines lays roads or lanes on the raster: each cut into the runs that stay
// on the near side of the planet and near the raster.
func (r *Region) lines(in []world.Road) []Line {
	n := float64(r.Size)
	var out []Line
	for _, road := range in {
		var run Line
		flush := func() {
			if len(run) >= 2 {
				out = append(out, run)
			}
			run = nil
		}
		touches := false
		for _, p := range road.Points {
			x, y, ok := r.PixelDeg(float64(p[0]), float64(p[1]))
			if !ok || x < -n || y < -n || x > 2*n || y > 2*n {
				if touches {
					flush()
				} else {
					run = nil
				}
				touches = false
				continue
			}
			run = append(run, [2]float32{float32(x), float32(y)})
			touches = touches || r.Inside(x, y)
		}
		if touches {
			flush()
		}
	}
	return out
}

// placeRuins lays the ruins of the chronicle on the region: the lost towns,
// the courts of fallen states and what the disasters left. One the finer
// raster puts under water moves to the dry ground beside it, or is left out.
func (r *Region) placeRuins(w World) {
	if w.Chronicle == nil {
		return
	}
	wd := r.Size
	dry := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < wd && y < wd && r.Ocean[y*wd+x] == 0 && r.Lake[y*wd+x] == 0
	}
	for _, ru := range w.Chronicle.Ruins {
		x, y, ok := r.PixelDeg(ru.Lon, ru.Lat)
		if !ok || !r.Inside(x, y) {
			continue
		}
		if xi, yi := int(x), int(y); !dry(xi, yi) {
			best, bx, by := math.Inf(1), -1, -1
			for dy := -4; dy <= 4; dy++ {
				for dx := -4; dx <= 4; dx++ {
					if d := math.Hypot(float64(dx), float64(dy)); d < best && dry(xi+dx, yi+dy) {
						best, bx, by = d, xi+dx, yi+dy
					}
				}
			}
			if bx < 0 {
				continue
			}
			x, y = float64(bx)+0.5, float64(by)+0.5
		}
		r.Ruins = append(r.Ruins, Ruin{Kind: ru.Kind, Name: ru.Name, Note: ru.Note, YearsAgo: ru.YearsAgo, People: math.Round(ru.People), X: x, Y: y})
	}
	r.Stats.Ruins = len(r.Ruins)
}

// minorityAt is the people of a pixel when they are not the people of its
// country: the name of their culture, "" for the country's own, for water
// and for land no country holds.
func (r *Region) minorityAt(i int) string {
	c := r.countries
	if c == nil || r.Country == nil || r.Culture == nil {
		return ""
	}
	id, u := int(r.Country[i]), int(r.Culture[i])
	if id < 1 || id > len(c.Table) || u < 1 || u > len(c.Cultures) || c.Table[id-1].ID != id {
		return ""
	}
	if own := c.Table[id-1].Culture; own == 0 || own == u {
		return ""
	}
	return c.Cultures[u-1].Name
}
