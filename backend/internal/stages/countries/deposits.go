package countries

import (
	"fmt"
	"math"
	"strings"

	"planet/internal/geo"
	"planet/internal/world"
)

const (
	// A deposit is contested when another country's land comes within this
	// many km of it, or within the natural borders setting if that is more.
	contestKm = 100.0
	// A deposit at least this rich is called rich.
	richDeposit = 0.75
)

// What each kind of deposit is called, after the made-up word, and the
// stream its name is drawn from.
var depositKinds = map[string]struct {
	stream uint64
	form   string
}{
	"ore":  {0, "%s Mines"},
	"coal": {1, "%s Coalfield"},
	"salt": {2, "%s Saltworks"},
}

// findDeposits names the richest spots of ore, coal and salt that lie on
// land, in the language spoken there, and tells which country holds each and
// whether a neighbour's land comes close enough to dispute it. Names given by
// hand replace the drawn ones. A second site on a cell already named is left
// out: a deposit goes by its cell.
func findDeposits(l *land, s settings, speech *tongues, out *world.Countries) []world.Deposit {
	g := l.g
	ids := out.Country
	reachKm := math.Max(s.settleKm, contestKm)
	const deg = 180 / math.Pi
	taken := map[int32]bool{}
	deposits := []world.Deposit{}
	for _, site := range l.sites {
		c := site.Cell
		kind, ok := depositKinds[site.Kind]
		if !ok || c < 0 || int(c) >= g.N || l.water[c] || taken[c] {
			continue
		}
		taken[c] = true
		lg := speech.at(g, c)
		lon, lat := geo.LonLat(g.Pos[c])
		word, meaning := speech.names.meaningful(speech.names.of(streamDeposit+kind.stream, c), lg, placeMeans,
			wordsFor("deposit", ground{lat: lat * deg, height: float64(l.height[c]), what: site.Kind}), lg.root)
		d := world.Deposit{Key: depositKey(c), Kind: site.Kind, What: site.What, Name: strings.Replace(kind.form, "%s", word, 1),
			Cell: c, Lon: lon * deg, Lat: lat * deg, Richness: math.Round(100*site.Richness) / 100, Meaning: meaning}
		s.renamed(d.Key, &d.Name, &d.Meaning)

		what := site.What
		if site.Kind == "ore" {
			what += " ore"
		}
		d.Note = fmt.Sprintf("%s · richness %.2f", what, d.Richness)
		if own := ids[c]; isCountry(own) {
			d.Country = int(own)
			if other := nearestOther(l, ids, c, reachKm); other > 0 {
				d.Contested = []int{d.Country, other}
				if d.Richness >= richDeposit {
					what = "rich " + what
				}
				d.Note = fmt.Sprintf("%s · disputed between %s and %s", what, out.Table[d.Country-1].Name, out.Table[other-1].Name)
			}
		}
		deposits = append(deposits, d)
	}
	return deposits
}

// nearestOther is the id of the country other than the one at cell c whose
// land lies nearest to c, within km; 0 for none. Ties go to the lower cell.
func nearestOther(l *land, ids []uint8, c int32, km float64) int {
	g := l.g
	own := ids[c]
	best, bestD := int32(-1), 0.0
	todo := []int32{c}
	seen := map[int32]bool{c: true}
	for len(todo) > 0 {
		i := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		d := geo.Dist(g.Pos[c], g.Pos[i]) * l.km
		if d > km {
			continue
		}
		if id := ids[i]; isCountry(id) && id != own && (best < 0 || d < bestD || d == bestD && i < best) {
			best, bestD = i, d
		}
		for _, j := range g.Neighbors(int(i)) {
			if !seen[j] {
				seen[j] = true
				todo = append(todo, j)
			}
		}
	}
	if best < 0 {
		return 0
	}
	return int(ids[best])
}

// shareResources gives every country its share of the world's ore, coal,
// salt and soil, each summed over land by area. Nothing on a world without
// resources.
func shareResources(l *land, out *world.Countries) {
	if l.ore == nil {
		return
	}
	n := len(out.Table)
	fields := [4][]float32{l.ore, l.coal, l.salt, l.soil}
	var total [4]float64
	held := make([][4]float64, n+1)
	for i := 0; i < l.g.N; i++ {
		if l.water[i] {
			continue
		}
		a := l.cellKm2(i)
		id := out.Country[i]
		for f, v := range fields {
			total[f] += a * float64(v[i])
			if isCountry(id) {
				held[id][f] += a * float64(v[i])
			}
		}
	}
	pct := func(id, f int) float64 {
		if !(total[f] > 0) {
			return 0
		}
		return math.Round(1000*held[id][f]/total[f]) / 10
	}
	for k := range out.Table {
		out.Table[k].Resources = &world.ResourceShare{Ore: pct(k+1, 0), Coal: pct(k+1, 1), Salt: pct(k+1, 2), Soil: pct(k+1, 3)}
	}
}
