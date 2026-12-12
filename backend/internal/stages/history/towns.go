package history

import (
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/geo"
	"planet/internal/world"
)

// The towns and the people of the past. The political history is written
// first; this reads it. A town is founded when its land is settled or some
// time after, grows with the world and with its own age, is larger while a
// state has its seat there, and ends as large as the countries stage counts
// it today. Towns that did not last are added beside them.

const (
	// The people of the world double in this many years.
	doublingYears = 800.0
	// Towns grow faster than the land around them: their size goes with the
	// world's growth to this power.
	townGrowth = 1.3
	// A province settled just now holds this share of the people it will
	// hold once it has filled up, and fills up over about fillEras eras; a
	// town starts at townStart of its size and takes townEras.
	landStart, fillEras = 0.25, 4.0
	townStart, townEras = 0.2, 3.0
	// A town is founded at most this share of the time since its land was
	// settled after it; the smallest towns the latest.
	foundLag = 0.4
	// What a seat adds to its town: this much per doubling of the provinces
	// its state holds, more for an empire, and how fast it fades once the
	// court has gone.
	seatGain, empireGain, seatFade = 0.3, 1.25, 0.35
	// Lost towns: one to this many towns of today in a history of
	// lostFullEras eras or more, and never more than maxLost. A lost town is
	// gone at least lostGap eras before the present.
	lostShare, lostFullEras, maxLost, lostGap = 0.14, 20.0, 48, 1
	// The chance that a lost town ends when its land changes hands, if it
	// ever does.
	lostToWar = 0.6
	// The stream a lost town's name is drawn from.
	streamLost = 40
)

// growth is the people of the world in an era beside today's.
func (w *writer) growth(e int) float64 {
	last := len(w.h.Eras) - 1
	return math.Pow(2, -float64((last-e)*StepYears)/doublingYears)
}

// rounded keeps three digits of a head count, as the countries stage does.
func rounded(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v < 100 {
		return math.Max(1, math.Round(v))
	}
	unit := math.Pow(10, math.Floor(math.Log10(v))-2)
	return math.Round(v/unit) * unit
}

// seats notes, for each province in each era, how many provinces the state
// seated there held (0 for none), negative for an empire. Where each state
// sat was noted as the eras were played.
func (w *writer) seats() {
	h := w.h
	n := len(h.Provinces)
	w.court = make([][]int, len(h.Eras))
	for e := range h.Eras {
		w.court[e] = make([]int, n)
		held := w.holdingsOf(h.Eras[e].Owner)
		for _, id := range alive(held) {
			size := len(held[id])
			if h.Polities[id-1].Empire {
				size = -size
			}
			w.court[e][w.seatOf[e][id]] = size
		}
	}
}

// towns founds the towns and counts the people of every era.
func (w *writer) towns(rt *rand.Rand) {
	h, co := w.h, w.co
	last := len(h.Eras) - 1
	n := len(h.Provinces)
	// How many live in each town today, and which are capitals.
	today := make([]float64, n)
	isCapital := make([]bool, n)
	byCell := map[int32]float64{}
	capital := map[int32]bool{}
	for _, c := range co.Cities {
		byCell[c.Cell] = c.Population
	}
	for _, c := range co.Table {
		byCell[c.Capital] = c.CapitalPopulation
		capital[c.Capital] = true
	}
	for k, p := range h.Provinces {
		today[k] = math.Min(byCell[p.Town], p.People)
		if today[k] <= 0 {
			today[k] = math.Max(1, math.Round(0.05*p.People))
		}
		isCapital[k] = capital[p.Town]
	}
	// The largest towns are the oldest: each town's place among them, 0…1.
	order := make([]int, n)
	for k := range order {
		order[k] = k
	}
	sort.SliceStable(order, func(a, b int) bool { return today[order[a]] < today[order[b]] })
	rank := make([]float64, n)
	for q, k := range order {
		rank[k] = float64(q) / math.Max(1, float64(n-1))
	}
	// A town stands before a state sits in it.
	firstSeat := make([]int, n)
	for k := range firstSeat {
		firstSeat[k] = last
	}
	for e := last; e >= 0; e-- {
		for k, size := range w.court[e] {
			if size != 0 {
				firstSeat[k] = e
			}
		}
	}
	for e := range h.Eras {
		h.Eras[e].Towns = make([]float64, n)
		h.Eras[e].People = make([]float64, n)
	}
	lustre := make([]float64, last+1)
	for k := range h.Provinces {
		p := &h.Provinces[k]
		settled := min(max(p.Settled, 0), last)
		late := 1 - rank[k]
		if isCapital[k] {
			late *= 0.5
		}
		lag := int(math.Round((0.3 + 0.7*rt.Float64()) * late * foundLag * float64(last-settled)))
		p.Founded = max(settled, min(settled+lag, firstSeat[k], max(settled, last-1)))

		// What the court adds, era by era: it comes at once and fades slowly.
		cur := 1.0
		for e := 0; e <= last; e++ {
			want := 1.0
			if size := w.court[e][k]; size != 0 {
				want = 1 + seatGain*math.Log2(1+math.Abs(float64(size)))
				if size < 0 {
					want *= empireGain
				}
			}
			if want >= cur {
				cur = want
			} else {
				cur += (want - cur) * seatFade
			}
			lustre[e] = cur
		}
		fill := func(e, since int, start, eras float64) float64 {
			at := func(t int) float64 { return 1 - (1-start)*math.Exp(-float64(t)/eras) }
			return at(e-since) / at(last-since)
		}
		for e := settled; e <= last; e++ {
			g := w.growth(e)
			h.Eras[e].People[k] = rounded(p.People * g * fill(e, settled, landStart, fillEras))
			if e >= p.Founded {
				town := today[k] * math.Pow(g, townGrowth) * fill(e, p.Founded, townStart, townEras) * lustre[e] / lustre[last]
				h.Eras[e].Towns[k] = math.Min(math.Max(1, rounded(town)), math.Max(1, h.Eras[e].People[k]))
			}
		}
		// Today is the countries stage's count, to the head.
		h.Eras[last].People[k] = p.People
		h.Eras[last].Towns[k] = today[k]
	}
	for e := range h.Eras {
		for k, o := range h.Eras[e].Owner {
			if o > 0 {
				h.Eras[e].Total += h.Eras[e].People[k]
			}
		}
	}
	h.Stats.FirstPeople = h.Eras[0].Total
	w.lost(rt, today)
	w.outposts(rt)
	h.Stats.LostTowns = len(h.Lost)
}

// outposts leaves a lost town in every march a state held for a century or
// more: the outpost it kept there, empty since the land was given up.
func (w *writer) outposts(rt *rand.Rand) {
	h := w.h
	last := len(h.Eras) - 1
	for j, m := range h.Marches {
		size := rt.Float64()
		node := w.marchNode[j]
		if m.To <= m.From || m.To >= last {
			continue
		}
		// It is told with the nearest province of the state that held it.
		holder := w.hist[m.To][node]
		near, best := -1, math.Inf(1)
		for pass := 0; pass < 2 && near < 0; pass++ {
			for _, b := range w.adj[node] {
				k := int(b)
				if k >= w.n || (pass == 0 && w.hist[m.To][k] != holder) {
					continue
				}
				if d := w.km(m.Cell, w.cell[k]); d < best {
					near, best = k, d
				}
			}
		}
		if near < 0 {
			continue
		}
		h.Lost = append(h.Lost, world.LostTown{Name: m.Name, Cell: m.Cell, Lon: m.Lon, Lat: m.Lat, Province: near, From: m.From, To: m.To,
			Cause: world.LostMarch, Of: holder, Peak: rounded(150 + 450*size)})
	}
}

// spot is a cell of a province some way from its town on which no town
// stands, or -1: where a town that is gone once stood. The more crowded
// ground is the likelier.
func (w *writer) spot(k int, rt *rand.Rand, used map[int32]bool) int32 {
	town := w.h.Provinces[k].Town
	seen := map[int32]bool{town: true}
	ring := []int32{town}
	var near, far []int32
	for d := 1; d <= 6 && len(ring) > 0; d++ {
		var next []int32
		for _, i := range ring {
			for _, j := range w.g.Neighbors(int(i)) {
				if seen[j] || w.h.Province[j] != int32(k) {
					continue
				}
				seen[j] = true
				next = append(next, j)
				if used[j] {
					continue
				}
				if d >= 2 {
					far = append(far, j)
				} else {
					near = append(near, j)
				}
			}
		}
		ring = next
	}
	from := far
	if len(from) == 0 {
		from = near
	}
	if len(from) == 0 {
		return -1
	}
	sort.Slice(from, func(a, b int) bool { return from[a] < from[b] })
	weight := make([]float64, len(from))
	total := 0.0
	for i, c := range from {
		weight[i] = 1
		if len(w.co.Density) == w.g.N {
			weight[i] += float64(w.co.Density[c])
		}
		total += weight[i]
	}
	return from[pickWeighted(rt, weight, total)]
}

// lost adds the towns that did not last: founded in a settled province,
// lived in for a few eras, and left when the land changed hands or when
// their people drifted away.
func (w *writer) lost(rt *rand.Rand, today []float64) {
	h := w.h
	last := len(h.Eras) - 1
	n := len(h.Provinces)
	if last < 6 || n == 0 {
		return
	}
	count := min(maxLost, int(math.Round(lostShare*float64(n)*math.Min(1, float64(last)/lostFullEras))))
	weight := make([]float64, n)
	total := 0.0
	for k, p := range h.Provinces {
		if p.Settled <= last-5 {
			weight[k] = math.Sqrt(p.People + 1)
			total += weight[k]
		}
	}
	if total <= 0 {
		return
	}
	used := map[int32]bool{}
	for _, p := range h.Provinces {
		used[p.Town] = true
	}
	per := make([]int, n)
	deg := 180 / math.Pi
	for i := 0; i < count; i++ {
		k := pickWeighted(rt, weight, total)
		from0, how, when, size := rt.Float64(), rt.Float64(), rt.Float64(), rt.Float64()
		if per[k] >= 2 || weight[k] == 0 {
			continue
		}
		cell := w.spot(k, rt, used)
		if cell < 0 {
			continue
		}
		p := h.Provinces[k]
		settled := max(p.Settled, 0)
		from := settled + int(from0*float64(last-4-settled))
		t := world.LostTown{Cell: cell, Province: k, From: from, Cause: world.LostDwindled}
		// The eras in which the land changed hands while the town stood.
		var taken []int
		for e := from + 2; e <= last; e++ {
			if now, before := h.Eras[e].Owner[k], h.Eras[e-1].Owner[k]; now != before && now > 0 && before > 0 {
				taken = append(taken, e)
			}
		}
		if len(taken) > 0 && how < lostToWar {
			e := taken[int(when*float64(len(taken)))%len(taken)]
			t.To, t.Cause, t.By, t.Of = e-1, world.LostWar, h.Eras[e].Owner[k], h.Eras[e-1].Owner[k]
		} else {
			t.To = from + 2 + int(when*float64(last-lostGap-from-2))
		}
		t.To = min(max(t.To, from+1), last-lostGap)
		mid := (t.From + t.To) / 2
		t.Peak = math.Max(200, rounded(today[k]*(0.04+0.2*size)*math.Pow(w.growth(mid), townGrowth)))
		t.Name = w.names.Place(p.Culture, streamLost, cell)
		lon, lat := geo.LonLat(w.g.Pos[cell])
		t.Lon, t.Lat = lon*deg, lat*deg
		used[cell] = true
		per[k]++
		h.Lost = append(h.Lost, t)
	}
}
