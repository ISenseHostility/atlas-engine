package countries

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/geo"
	"planet/internal/world"
)

// What counts as a sight, and how many of each kind are pinned.
const (
	maxPeaks = 10

	maxVolcanoes   = 10
	volcanoesEach  = 3 // of every kind of volcanic zone, before the highest of any kind
	volcanoApartKm = 500.0
	volcanoClearKm = 150.0 // from a pinned peak: one summit is not pinned twice

	maxTrenches   = 5
	trenchDepth   = 6000.0 // m below the sea
	trenchApartKm = 2000.0

	maxFalls     = 8
	fallsDrop    = 150.0 // m down to the next cell of the river
	fallsApartKm = 300.0

	maxCanyons    = 6
	canyonRiver   = 500.0 // m³/s
	canyonDepth   = 700.0 // m under the ground beside the river
	canyonApartKm = 500.0

	maxStraits    = 10
	straitWidthKm = 300.0

	maxPasses    = 8
	passRise     = 400.0 // m above both ends of the road
	passApartKm  = 300.0
	maxDeltas    = 6
	highLake     = 1000.0 // m: a lake above this may be "the highest lake"
	sightClearKm = 60.0   // two pins of any kind stand at least this far apart
)

// whole writes a figure with thousands separators: 12345.6 → "12,346".
func whole(v float64) string {
	s := fmt.Sprintf("%.0f", math.Abs(v))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if v < 0 && s != "0" {
		s = "-" + s
	}
	return s
}

// pin is a sight being made: found first, named afterwards.
type pin struct {
	kind  string
	cell  int32
	score float64 // what its kind is ranked by
	note  string
	name  string // set already when the sight is a place that has a name
	form  string // otherwise how its name is built, with %s for the made-up word
}

// apart keeps the best-scored candidates that stand at least km from each
// other and from every cell in clear, at most n of them. Ties go to the lower cell.
func apart(l *land, cand []pin, n int, km float64, clear []int32, clearKm float64) []pin {
	g := l.g
	sort.Slice(cand, func(a, b int) bool {
		if cand[a].score != cand[b].score {
			return cand[a].score > cand[b].score
		}
		return cand[a].cell < cand[b].cell
	})
	var kept []pin
	for _, c := range cand {
		if len(kept) == n {
			break
		}
		ok := true
		for _, k := range kept {
			if geo.Dist(g.Pos[c.cell], g.Pos[k.cell])*l.km < km {
				ok = false
				break
			}
		}
		for _, o := range clear {
			if ok && geo.Dist(g.Pos[c.cell], g.Pos[o])*l.km < clearKm {
				ok = false
			}
		}
		if ok {
			kept = append(kept, c)
		}
	}
	return kept
}

// findSights pins the notable natural places of the finished world: the
// highest summits, volcanoes, the deepest trenches, waterfalls, canyons,
// straits, mountain passes, the mouths of the great rivers and the lakes that
// hold a record. Each kind is ranked by its own figure and thinned out so the
// pins do not crowd. roads are the stretches of road as paths of cells.
func findSights(l *land, speech *tongues, gy *geography, roads [][]int32) []world.Sight {
	g := l.g
	name := func(k int32) string { return gy.spots[k].Name }
	var pins []pin
	major := map[int32]bool{} // the record holder of each kind, by cell
	add := func(found []pin) {
		for k, p := range found {
			if k == 0 {
				major[p.cell] = true
			}
			pins = append(pins, p)
		}
	}

	// Summits: the highest cell of every named range, and the top of the world.
	var peaks []pin
	top := int32(-1)
	for i := int32(0); i < int32(g.N); i++ {
		if !l.water[i] && (top < 0 || l.height[i] > l.height[top]) {
			top = i
		}
	}
	seen := map[int32]bool{}
	for k, s := range gy.spots {
		if s.Kind != world.PlaceRange {
			continue
		}
		best := s.cells[0]
		for _, c := range s.cells {
			if l.height[c] > l.height[best] || (l.height[c] == l.height[best] && c < best) {
				best = c
			}
		}
		seen[best] = true
		peaks = append(peaks, pin{kind: world.SightPeak, cell: best, score: float64(l.height[best]), form: "Mount %s",
			note: fmt.Sprintf("%s m · the highest summit of the %s", whole(float64(l.height[best])), name(int32(k)))})
	}
	if top >= 0 && l.height[top] > 0 && !seen[top] {
		peaks = append(peaks, pin{kind: world.SightPeak, cell: top, score: float64(l.height[top]), form: "Mount %s",
			note: whole(float64(l.height[top])) + " m"})
	}
	peaks = apart(l, peaks, maxPeaks, sightClearKm, nil, 0)
	if len(peaks) > 0 {
		peaks[0].note = whole(peaks[0].score) + " m · the highest point of the world"
	}
	add(peaks)
	var summits []int32
	for _, p := range peaks {
		summits = append(summits, p.cell)
	}

	// Volcanoes: summits where the drift built an arc or a hotspot.
	if l.volcano != nil {
		var cand []pin
		for i := int32(0); i < int32(g.N); i++ {
			// A cone that barely clears the waves is no sight.
			if l.water[i] || l.volcano[i] == 0 || !(l.height[i] >= 100) {
				continue
			}
			summit := true
			for _, j := range g.Neighbors(int(i)) {
				if l.height[j] > l.height[i] || (l.height[j] == l.height[i] && j < i) {
					summit = false
					break
				}
			}
			if !summit {
				continue
			}
			where := "on a mountain arc"
			switch l.volcano[i] {
			case world.OroIslandArc:
				where = "on an island arc"
			case world.OroHotspot:
				where = "over a hotspot"
			}
			cand = append(cand, pin{kind: world.SightVolcano, cell: i, score: float64(l.height[i]), form: "Mount %s",
				note: fmt.Sprintf("%s m · a volcano %s", whole(float64(l.height[i])), where)})
		}
		// The highest few of every kind of zone first, so that island arcs and
		// hotspots are not crowded out by the great mountain arcs; then the
		// highest of what is left.
		var found []pin
		taken := append([]int32(nil), summits...)
		for _, zone := range []uint8{world.OroHotspot, world.OroIslandArc, world.OroAndean, 0} {
			var of []pin
			for _, c := range cand {
				if zone == 0 || l.volcano[c.cell] == zone {
					of = append(of, c)
				}
			}
			n := min(volcanoesEach, maxVolcanoes-len(found))
			if zone == 0 {
				n = maxVolcanoes - len(found)
			}
			// Clear of the peaks by a little, of the volcanoes already pinned by more.
			for _, p := range apart(l, of, n, volcanoApartKm, taken, volcanoClearKm) {
				near := false
				for _, f := range found {
					near = near || geo.Dist(g.Pos[p.cell], g.Pos[f.cell])*l.km < volcanoApartKm
				}
				if !near {
					found = append(found, p)
					taken = append(taken, p.cell)
				}
			}
		}
		sort.SliceStable(found, func(a, b int) bool { return found[a].score > found[b].score })
		add(found)
	}

	// Trenches: the deepest water.
	if l.rel != nil {
		var cand []pin
		for i := int32(0); i < int32(g.N); i++ {
			if !l.isSea(i) || float64(-l.rel[i]) < trenchDepth {
				continue
			}
			note := whole(float64(-l.rel[i])) + " m deep"
			if k := gy.seaOf[i]; k >= 0 {
				note += " · in the " + name(k)
			}
			cand = append(cand, pin{kind: world.SightTrench, cell: i, score: float64(-l.rel[i]), form: "%s Deep", note: note})
		}
		found := apart(l, cand, maxTrenches, trenchApartKm, nil, 0)
		if len(found) > 0 {
			found[0].note = whole(found[0].score) + " m deep · the deepest point of the sea"
		}
		add(found)
	}

	// Waterfalls and canyons, read off the rivers.
	var falls, canyons []pin
	for i := int32(0); i < int32(g.N); i++ {
		q := float64(l.discharge[i])
		if l.water[i] || q < riverSmall {
			continue
		}
		river := "a river"
		if k := gy.riverOf[i]; k >= 0 {
			river = "the " + name(k)
		}
		// A lake's surface is not known here, so a river that ends in one is left out.
		if r := l.receiver[i]; r >= 0 && !l.isLake(r) {
			if drop := float64(l.height[i] - l.height[r]); drop >= fallsDrop {
				km := geo.Dist(g.Pos[i], g.Pos[r]) * l.km
				falls = append(falls, pin{kind: world.SightWaterfall, cell: i, score: drop * math.Sqrt(q), form: "%s Falls",
					note: fmt.Sprintf("%s comes down %s m in %s km here", river, whole(drop), whole(km))})
			}
		}
		if q < canyonRiver {
			continue
		}
		// The ground beside the river: neighbours that are not part of it.
		sum, n := 0.0, 0
		for _, j := range g.Neighbors(int(i)) {
			if !l.water[j] && float64(l.discharge[j]) < 0.2*q {
				sum += float64(l.height[j])
				n++
			}
		}
		if n >= 3 {
			if depth := sum/float64(n) - float64(l.height[i]); depth >= canyonDepth {
				canyons = append(canyons, pin{kind: world.SightCanyon, cell: i, score: depth, form: "%s Canyon",
					note: fmt.Sprintf("%s m deep · cut by %s", whole(depth), river)})
			}
		}
	}
	add(apart(l, falls, maxFalls, fallsApartKm, nil, 0))
	add(apart(l, canyons, maxCanyons, canyonApartKm, nil, 0))

	// Straits: the narrow water between two named seas, the larger seas first.
	var straits []pin
	for _, n := range gy.straits {
		if n.widthKm > straitWidthKm {
			continue
		}
		a, b := gy.spots[n.a], gy.spots[n.b]
		straits = append(straits, pin{kind: world.SightStrait, cell: n.cell, score: math.Min(a.Size, b.Size), form: "Strait of %s",
			note: fmt.Sprintf("about %s km wide · between the %s and the %s", whole(math.Max(n.widthKm, g.SpacingKm(l.km))), a.Name, b.Name)})
	}
	add(apart(l, straits, maxStraits, sightClearKm, nil, 0))

	// Passes: where a road climbs highest, well above both of its ends.
	var passes []pin
	for _, road := range roads {
		if len(road) < 3 {
			continue
		}
		best := road[1]
		for _, c := range road[1 : len(road)-1] {
			if l.height[c] > l.height[best] {
				best = c
			}
		}
		h := float64(l.height[best])
		ends := math.Max(float64(l.height[road[0]]), float64(l.height[road[len(road)-1]]))
		if h < gy.rangeLine || gy.rangeLine == 0 || h-ends < passRise {
			continue
		}
		note := whole(h) + " m · the highest point of the road"
		if k := gy.rangeOf[best]; k >= 0 {
			note = fmt.Sprintf("%s m · where the road crosses the %s", whole(h), name(k))
		}
		passes = append(passes, pin{kind: world.SightPass, cell: best, score: h, form: "%s Pass", note: note})
	}
	add(apart(l, passes, maxPasses, passApartKm, summits, sightClearKm))

	// Deltas: where the largest rivers reach the sea. Rivers come largest first.
	var deltas []pin
	for _, s := range gy.spots {
		if s.Kind != world.PlaceRiver || len(deltas) == maxDeltas {
			continue
		}
		mouth := s.cells[0]
		if r := l.receiver[mouth]; r < 0 || !l.isSea(r) {
			continue
		}
		deltas = append(deltas, pin{kind: world.SightDelta, cell: mouth, score: float64(l.discharge[mouth]), name: s.Name + " Delta",
			note: fmt.Sprintf("where the %s meets the sea · %s m³/s", s.Name, whole(float64(l.discharge[mouth])))})
	}
	add(apart(l, deltas, maxDeltas, sightClearKm, nil, 0))

	// Lakes that hold a record. Lakes come largest first.
	largest, highest, salt := -1, -1, -1
	up := func(k int) float64 { // a lake's surface, m above the sea
		if l.rel == nil {
			return 0
		}
		top := float64(l.rel[gy.spots[k].cells[0]])
		for _, c := range gy.spots[k].cells {
			top = math.Max(top, float64(l.rel[c]))
		}
		return top
	}
	for k, s := range gy.spots {
		if s.Kind != world.PlaceLake {
			continue
		}
		if largest < 0 {
			largest = k
		}
		if h := up(k); h >= highLake && (highest < 0 || h > up(highest)) {
			highest = k
		}
		if salt < 0 {
			for _, c := range s.cells {
				if l.receiver[c] < 0 {
					salt = k // water only leaves it by evaporating
					break
				}
			}
		}
	}
	lake := func(k int, note string) {
		if k >= 0 {
			pins = append(pins, pin{kind: world.SightLake, cell: gy.spots[k].Cell, name: gy.spots[k].Name, note: note})
			major[gy.spots[k].Cell] = true
		}
	}
	if largest >= 0 {
		lake(largest, fmt.Sprintf("the largest lake of the world · %s km²", whole(gy.spots[largest].Size)))
	}
	if highest >= 0 && highest != largest {
		lake(highest, fmt.Sprintf("the highest great lake · %s m up", whole(up(highest))))
	}
	if salt >= 0 && salt != largest && salt != highest {
		lake(salt, fmt.Sprintf("the largest salt lake · %s km², and no river leaves it", whole(gy.spots[salt].Size)))
	}

	// Name what has no name yet, in the language spoken there, and write them out.
	const deg = 180 / math.Pi
	out := make([]world.Sight, 0, len(pins))
	for _, p := range pins {
		lon, lat := geo.LonLat(g.Pos[p.cell])
		meaning := ""
		if p.name == "" {
			lg := speech.at(g, p.cell)
			at := ground{lat: lat * deg}
			if !l.water[p.cell] {
				at.height = float64(l.height[p.cell])
			}
			var word string
			word, meaning = speech.names.meaningful(speech.names.of(streamSight+sightStreams[p.kind], p.cell), lg, placeMeans, wordsFor(p.kind, at), lg.root)
			p.name = strings.Replace(p.form, "%s", word, 1)
		}
		out = append(out, world.Sight{Kind: p.kind, Key: sightKey(p.kind, p.cell), Name: p.name, Cell: p.cell,
			Lon: lon * deg, Lat: lat * deg, Note: p.note, Major: major[p.cell], Meaning: meaning})
	}
	return out
}
