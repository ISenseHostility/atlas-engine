package countries

import (
	"math"

	"planet/internal/geo"
	"planet/internal/pq"
	"planet/internal/world"
)

const (
	// People settle good land far more thickly than poor land: density goes
	// with the habitability score to this power. A score of 0.9 then holds
	// about seven hundred times the people of a score of 0.1.
	densityPower = 3.0
	// A city holds this share of the people living nearer to it than to any
	// other settlement of its country; a capital also this share of the whole
	// country.
	cityShare    = 0.07
	capitalShare = 0.03
)

// round3 rounds to three significant digits: a census of a made-up world is
// not known to the last person.
func round3(v float64) float64 {
	if !(v > 0) {
		return 0
	}
	unit := math.Pow(10, math.Floor(math.Log10(v))-2)
	return math.Round(v/unit) * unit
}

// populate shares the world's people out over the scored land, then counts
// them per country and gives every capital and city its share.
func populate(l *land, s settings, out *world.Countries) {
	g := l.g
	ids := out.Country
	out.Density = make([]float32, g.N)
	weight := make([]float64, g.N) // score^power × km²
	total := 0.0
	for i := 0; i < g.N; i++ {
		if l.water[i] || !l.scored[i] || !(l.score[i] > 0) {
			continue
		}
		weight[i] = math.Pow(float64(l.score[i]), densityPower) * cellKm2(g, i)
		total += weight[i]
	}
	if !(total > 0) || !(s.people > 0) {
		return
	}
	perWeight := s.people / total
	people := make([]float64, g.N)
	country := make([]float64, len(out.Table)+1)
	for i, w := range weight {
		if w == 0 {
			continue
		}
		people[i] = w * perWeight
		out.Density[i] = float32(people[i] / cellKm2(g, i))
		out.Stats.PeakDensity = math.Max(out.Stats.PeakDensity, float64(out.Density[i]))
		if id := ids[i]; id != world.CountryWater && id != world.CountryUnclaimed {
			country[id] += people[i]
		}
	}
	out.Stats.Population = s.people
	// Who speaks what: the people living on each culture's land.
	if out.Culture != nil {
		speakers := make([]float64, len(out.Cultures)+1)
		for i, c := range out.Culture {
			if c >= 1 && int(c) <= len(out.Cultures) {
				speakers[c] += people[i]
			}
		}
		for k := range out.Cultures {
			out.Cultures[k].Speakers = round3(speakers[k+1])
		}
	}
	out.Stats.PeakDensity = round3(out.Stats.PeakDensity)
	for k := range out.Table {
		out.Table[k].Population = round3(country[k+1])
	}

	// Every settlement draws on the land nearer to it than to any other in
	// the same country, measured over that country's own ground.
	sites := make([]int32, 0, len(out.Table)+len(out.Cities))
	for _, c := range out.Table {
		sites = append(sites, c.Capital)
	}
	for _, c := range out.Cities {
		sites = append(sites, c.Cell)
	}
	nearest := make([]int32, g.N)
	dist := make([]float64, g.N)
	for i := range nearest {
		nearest[i], dist[i] = -1, math.Inf(1)
	}
	heap := pq.New(4096)
	for k, c := range sites {
		// Two settlements never share a cell; if they ever did, the first keeps it.
		if nearest[c] < 0 {
			nearest[c], dist[c] = int32(k), 0
			heap.Push(pq.Item{Key: 0, Idx: c, Tag: int32(k)})
		}
	}
	for heap.Len() > 0 {
		it := heap.Pop()
		i := it.Idx
		if it.Key != dist[i] || it.Tag != nearest[i] {
			continue
		}
		o := int(g.NbrOff[i])
		for k, j := range g.Neighbors(int(i)) {
			if l.water[j] || ids[j] != ids[i] {
				continue
			}
			d := dist[i] + float64(g.Dist[o+k])*geo.EarthRadiusKm
			if d < dist[j] || (d == dist[j] && it.Tag < nearest[j]) {
				dist[j], nearest[j] = d, it.Tag
				heap.Push(pq.Item{Key: d, Idx: j, Tag: it.Tag})
			}
		}
	}
	around := make([]float64, len(sites))
	for i, k := range nearest {
		if k >= 0 {
			around[k] += people[i]
		}
	}
	n := len(out.Table)
	for k := range out.Table {
		out.Table[k].CapitalPopulation = round3(cityShare*around[k] + capitalShare*country[k+1])
	}
	for k := range out.Cities {
		out.Cities[k].Population = round3(cityShare * around[n+k])
	}
}
