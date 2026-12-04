package countries

import (
	"math"
	"strconv"

	"planet/internal/geo"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// Hand edits: capitals put or moved by hand, and names given by hand. Both
// find what they change by keys that do not move when the map around them
// does: a country and its capital go by the cell the capital was generated
// on, a town or a place by its own cell.

// A capital put by hand stands on the nearest land within this many rings of
// cells around the point asked for.
const pinRings = 5

// seat is where a capital comes from: the cell it was generated on, or for
// one added by hand the cell it was put on; whether a hand edit put it where
// it stands; and whether a hand edit added it.
type seat struct {
	origin        int32
	pinned, added bool
}

func countryKey(origin int32) string { return "c" + strconv.Itoa(int(origin)) }
func townKey(cell int32) string      { return "t" + strconv.Itoa(int(cell)) }
func cultureKey(hearth int32) string { return "u" + strconv.Itoa(int(hearth)) }
func peakKey(cell int32) string      { return "k" + strconv.Itoa(int(cell)) }
func placeKey(kind string, cell int32) string {
	return "p-" + kind + "-" + strconv.Itoa(int(cell))
}
func sightKey(kind string, cell int32) string {
	return "s-" + kind + "-" + strconv.Itoa(int(cell))
}
func depositKey(cell int32) string { return "d" + strconv.Itoa(int(cell)) }

// rename gives a thing the name the edits give its key, if they give one. A
// name another thing has already is allowed: it was asked for.
func (s settings) rename(key string, name *string) {
	if v, ok := s.edits.Names[key]; ok {
		*name = v
	}
}

// renamed is rename for a thing whose name means something: a name given by
// hand means nothing the language knows of.
func (s settings) renamed(key string, name, meaning *string) {
	if v, ok := s.edits.Names[key]; ok {
		*name, *meaning = v, ""
	}
}

// placeTowns adds the towns put by hand to the cities: each on the nearest
// land within pinRings rings of the point asked for, in the order the edits
// were made. One is left out when there is no such land or a capital or a
// town stands there already. It returns the cities and which of them were
// put by hand.
func placeTowns(l *land, cities []int32, held map[int32]bool, edits []pipeline.TownEdit) ([]int32, map[int32]bool) {
	const rad = math.Pi / 180
	placed := map[int32]bool{}
	taken := map[int32]bool{}
	for _, c := range cities {
		taken[c] = true
	}
	for _, e := range edits {
		target, ok := landNear(l, geo.FromLonLat(e.Lon*rad, e.Lat*rad))
		if !ok || held[target] || taken[target] {
			continue
		}
		taken[target], placed[target] = true, true
		cities = append(cities, target)
	}
	return cities, placed
}

// landNear is the land cell nearest p within pinRings rings of cells around
// it, scored land before unscored; false when there is none. Ties go to the
// lower cell.
func landNear(l *land, p geo.Vec3) (int32, bool) {
	g := l.g
	start := g.Nearest(p)
	seen := map[int32]bool{start: true}
	best, bestScored, bestD := int32(-1), false, 0.0
	ring := []int32{start}
	for d := 0; len(ring) > 0; d++ {
		for _, i := range ring {
			if l.water[i] {
				continue
			}
			scored, dist := l.scored[i], geo.Dist(p, g.Pos[i])
			if best < 0 || scored && !bestScored ||
				scored == bestScored && (dist < bestD || dist == bestD && i < best) {
				best, bestScored, bestD = i, scored, dist
			}
		}
		if d == pinRings {
			break
		}
		var next []int32
		for _, i := range ring {
			for _, j := range g.Neighbors(int(i)) {
				if !seen[j] {
					seen[j] = true
					next = append(next, j)
				}
			}
		}
		ring = next
	}
	return best, best >= 0
}

// placeByHand applies the capitals put or moved by hand to the generated
// ones, in the order the edits were made, and returns the capitals with the
// seat of each, by the cell it stands on.
//
// A move takes the generated capital nearest the point it came from, if one
// stands within a cell of it, and keeps its origin, so its key and name stay.
// An addition is appended and is its own origin. The capital stands on the
// nearest land within pinRings rings of the point asked for. An edit is left
// out when there is no such land, when that cell holds a capital or is where
// one was generated, when nothing answers to a move, or when an addition
// would make more than world.MaxCountries countries.
func placeByHand(l *land, caps []capital, edits []pipeline.CapitalEdit) ([]capital, map[int32]seat) {
	g := l.g
	seats := make(map[int32]seat, len(caps))
	for _, c := range caps {
		seats[c.cell] = seat{origin: c.cell}
	}
	generated := len(caps)
	moved := make([]bool, generated)
	const rad = math.Pi / 180
	// held says whether a capital other than caps[except] stands on the cell
	// or was generated there.
	held := func(cell int32, except int) bool {
		for k, c := range caps {
			if k != except && (c.cell == cell || seats[c.cell].origin == cell) {
				return true
			}
		}
		return false
	}
	for _, e := range edits {
		target, ok := landNear(l, geo.FromLonLat(e.Lon*rad, e.Lat*rad))
		if !ok {
			continue
		}
		if e.From == nil {
			if len(caps) >= world.MaxCountries || held(target, -1) {
				continue
			}
			caps = append(caps, capital{cell: target})
			seats[target] = seat{origin: target, pinned: true, added: true}
			continue
		}
		from := geo.FromLonLat(e.From[0]*rad, e.From[1]*rad)
		k, near := -1, g.Spacing
		for j := 0; j < generated; j++ {
			if d := geo.Dist(from, g.Pos[caps[j].cell]); !moved[j] && (d < near || d == near && k < 0) {
				k, near = j, d
			}
		}
		if k < 0 || held(target, k) {
			continue
		}
		origin := seats[caps[k].cell].origin
		delete(seats, caps[k].cell)
		caps[k].cell = target
		seats[target] = seat{origin: origin, pinned: true}
		moved[k] = true
	}
	return caps, seats
}

// towns picks the capitals, applies the hand edits to them, weighs them and
// picks the cities. A city never stands where a capital stands or was
// generated: it would share that capital's key.
func towns(l *land, s settings) (caps []capital, seats map[int32]seat, cities []int32, spacingKm float64) {
	caps, seats, cities, _, spacingKm = townsPlaced(l, s)
	return caps, seats, cities, spacingKm
}

// markPlaced notes on the finished map which cities were put by hand.
func markPlaced(out *world.Countries, placed map[int32]bool) {
	for k := range out.Cities {
		out.Cities[k].Placed = placed[out.Cities[k].Cell]
	}
}

// townsPlaced is towns, and which of the cities were put by hand.
func townsPlaced(l *land, s settings) (caps []capital, seats map[int32]seat, cities []int32, placed map[int32]bool, spacingKm float64) {
	caps, spacingKm = placeCapitals(l, s)
	caps, seats = placeByHand(l, caps, s.edits.Capitals)
	weigh(l, s, caps, spacingKm)
	held := map[int32]bool{}
	for _, c := range caps {
		held[c.cell], held[seats[c.cell].origin] = true, true
	}
	for _, c := range pickCities(l, s, caps) {
		if !held[c] {
			cities = append(cities, c)
		}
	}
	cities, placed = placeTowns(l, cities, held, s.edits.Towns)
	return caps, seats, cities, placed, spacingKm
}
