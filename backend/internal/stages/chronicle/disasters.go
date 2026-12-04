package chronicle

import (
	"fmt"
	"math"
	"sort"

	"planet/internal/geo"
	"planet/internal/world"
)

// How often each kind of disaster strikes somewhere in the world in one
// era, with the setting at 1.
var disasterChance = map[string]float64{
	world.DisasterEruption: 0.30, world.DisasterEarthquake: 0.45, world.DisasterFlood: 0.45,
	world.DisasterStorm: 0.40, world.DisasterPlague: 0.35, world.DisasterFamine: 0.35,
}

const (
	// A hazard below this at a town never becomes a disaster there.
	hazardFloor = 0.25
	// A town whose state the history brings down within two eras draws a
	// disaster this many times as readily: calamity and collapse go together.
	fallBias = 2.5
	// Only a disaster at least this severe is told as the cause of a fall.
	fallSeverity = 0.5
	// A disaster at least this severe may leave the town a ruin and move it.
	ruinSeverity = 0.8
	ruinChance   = 0.6
	// A plague or a famine reaches towns within this far, km, at its worst.
	spreadKm = 2500.0
)

// hazardAt is the greatest risk on a town's ground and around it.
func (w *writer) hazardAt(risk []float32, town int32) float64 {
	if int(town) >= len(risk) {
		return 0
	}
	v := float64(risk[town])
	for _, j := range w.g.Neighbors(int(town)) {
		v = math.Max(v, float64(risk[j]))
		for _, k := range w.g.Neighbors(int(j)) {
			v = math.Max(v, float64(risk[k]))
		}
	}
	return v
}

// fall finds the event of era t or the one after that brings a state down
// or breaks it: it is conquered, a part of it breaks away, or it falls apart.
func (w *writer) fall(t, id int, used map[[2]int]bool) (era, index int, ok bool) {
	for e := t; e <= min(t+1, w.last); e++ {
		for k, ev := range w.h.Eras[e].Events {
			if used[[2]int{e, k}] || len(ev.Polities) < 2 {
				continue
			}
			switch {
			case ev.Kind == world.EventConquest && ev.Polities[1] == id,
				ev.Kind == world.EventSplit && ev.Polities[1] == id,
				ev.Kind == world.EventCollapse && ev.Polities[0] == id:
				return e, k, true
			}
		}
	}
	return 0, 0, false
}

// disasters lays calamities through the history. amount, 0…1, is how often.
func (w *writer) disasters(amount float64) {
	h := w.h
	if w.last == 0 || len(h.Provinces) == 0 {
		return
	}
	n := len(h.Provinces)
	// What makes each town open to each kind.
	risk := map[string][]float64{}
	for _, kind := range world.DisasterKinds {
		risk[kind] = make([]float64, n)
	}
	port := map[int]bool{}
	for _, p := range w.co.Ports {
		port[p.Site] = true
	}
	for k, p := range h.Provinces {
		floor := func(v float64) float64 {
			if v < hazardFloor {
				return 0
			}
			return v
		}
		risk[world.DisasterEruption][k] = floor(w.hazardAt(w.na.Volcano, p.Town))
		risk[world.DisasterEarthquake][k] = floor(w.hazardAt(w.na.Earthquake, p.Town))
		risk[world.DisasterFlood][k] = floor(w.hazardAt(w.na.Flood, p.Town))
		if port[w.site[k]] {
			risk[world.DisasterStorm][k] = floor(w.hazardAt(w.na.Cyclone, p.Town))
		}
		// A plague comes with the traders, a famine to the poor.
		traffic, wealth := 0.0, 100.0
		if s := w.site[k]; s >= 0 && s < len(w.tr.Towns) {
			traffic, wealth = w.tr.Towns[s].Traffic, math.Max(w.tr.Towns[s].Wealth, 15)
		}
		crowd := math.Sqrt(p.People + 1)
		risk[world.DisasterPlague][k] = crowd * (1 + traffic)
		if port[w.site[k]] {
			risk[world.DisasterPlague][k] *= 2
		}
		risk[world.DisasterFamine][k] = crowd * 100 / wealth
	}
	top := map[string]float64{}
	for kind, list := range risk {
		for _, v := range list {
			top[kind] = math.Max(top[kind], v)
		}
	}
	used := map[[2]int]bool{}
	moved := map[int]bool{}
	weight := make([]float64, n)
	for t := 1; t <= w.last; t++ {
		before := h.Eras[t-1].Owner
		span := max(2, w.yearsAgo(t-1)-w.yearsAgo(t))
		for _, kind := range world.DisasterKinds {
			// The same draws whatever the setting, so turning it up adds
			// disasters and moves none.
			strike, where, how, when, left := w.r.Float64(), w.r.Float64(), w.r.Float64(), w.r.IntN(span-1), w.r.Float64()
			if strike >= amount*disasterChance[kind] || top[kind] <= 0 {
				continue
			}
			total := 0.0
			for k := range weight {
				weight[k] = 0
				if before[k] == 0 || risk[kind][k] <= 0 {
					continue
				}
				v := risk[kind][k] / top[kind]
				weight[k] = v * v
				if _, _, ok := w.fall(t, before[k], nil); ok {
					weight[k] *= fallBias
				}
				total += weight[k]
			}
			if total <= 0 {
				continue
			}
			k, at := 0, where*total
			for k = 0; k < n-1; k++ {
				if at -= weight[k]; at < 0 {
					break
				}
			}
			for k > 0 && weight[k] == 0 {
				k--
			}
			p := h.Provinces[k]
			d := world.Disaster{Kind: kind, Era: t, YearsAgo: w.yearsAgo(t) + 1 + when, Province: k, Town: p.Name, Lon: p.Lon, Lat: p.Lat,
				Polity: before[k], Ruin: -1}
			switch kind {
			case world.DisasterPlague, world.DisasterFamine:
				d.Severity = 0.4 + 0.6*how
				d.Reached = w.reached(k, before, d.Severity)
			default:
				d.Severity = math.Min(1, risk[kind][k]*(0.6+0.5*how))
			}
			d.Severity = math.Round(d.Severity*100) / 100
			d.Text = w.tell(d)
			if e, i, ok := w.fall(t, d.Polity, used); ok && d.Severity >= fallSeverity {
				used[[2]int{e, i}] = true
				d.Text += " " + w.aftermath(d, h.Eras[e].Events[i])
			}
			natural := kind == world.DisasterEruption || kind == world.DisasterEarthquake || kind == world.DisasterFlood
			if natural && d.Severity >= ruinSeverity && left < ruinChance && !moved[k] {
				if cell := w.beside(p.Town); cell >= 0 {
					moved[k] = true
					d.Ruin = w.ruin(world.RuinDisaster, "Old "+p.Name, cell, k, d.YearsAgo,
						fmt.Sprintf("The first %s, left after the %s of %s.", p.Name, kind, ago(d.YearsAgo)))
					d.Text += " The old town was left to the weeds, and its walls still stand beside the new one."
				}
			}
			w.out.Towns[k].Disasters = append(w.out.Towns[k].Disasters, len(w.out.Disasters))
			w.out.Disasters = append(w.out.Disasters, d)
		}
	}
}

// reached are the towns a plague or a famine spread to from province k: the
// nearest that some state held, the more and the farther the worse it was.
func (w *writer) reached(k int, held []int, severity float64) []int {
	h := w.h
	type near struct {
		k  int
		km float64
	}
	var all []near
	from := w.g.Pos[h.Provinces[k].Town]
	for j, p := range h.Provinces {
		if j == k || held[j] == 0 {
			continue
		}
		if km := geo.Dist(from, w.g.Pos[p.Town]) * w.co.RadiusKm; km <= spreadKm*severity {
			all = append(all, near{j, km})
		}
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].km < all[b].km })
	out := []int{}
	for _, v := range all[:min(len(all), 1+int(severity*5))] {
		out = append(out, v.k)
	}
	return out
}

// tell words a disaster.
func (w *writer) tell(d world.Disaster) string {
	when := ago(d.YearsAgo)
	holder := w.ref(d.Polity)
	var far []string
	for _, k := range d.Reached {
		far = append(far, w.h.Provinces[k].Name)
	}
	grave := d.Severity >= 0.75
	switch d.Kind {
	case world.DisasterEruption:
		if grave {
			return fmt.Sprintf("The mountain above %s broke open %s and buried the fields of %s under ash.", d.Town, when, holder)
		}
		return fmt.Sprintf("The mountain above %s woke %s, and ash fell on the fields of %s.", d.Town, when, holder)
	case world.DisasterEarthquake:
		if grave {
			return fmt.Sprintf("A great earthquake threw down %s %s; few of its houses were left standing.", d.Town, when)
		}
		return fmt.Sprintf("An earthquake shook %s %s and brought down its walls.", d.Town, when)
	case world.DisasterFlood:
		if grave {
			return fmt.Sprintf("The waters rose over %s %s and carried the low town away.", d.Town, when)
		}
		return fmt.Sprintf("A flood stood in the streets of %s %s.", d.Town, when)
	case world.DisasterStorm:
		if grave {
			return fmt.Sprintf("A great storm broke on %s %s and sank the fleet of %s at anchor.", d.Town, when, holder)
		}
		return fmt.Sprintf("A storm wrecked the harbour of %s %s.", d.Town, when)
	case world.DisasterPlague:
		if len(far) > 0 {
			return fmt.Sprintf("A plague came to %s with the traders %s and spread to %s.", d.Town, when, list(far, 4))
		}
		return fmt.Sprintf("A plague came to %s with the traders %s.", d.Town, when)
	default:
		if len(far) > 0 {
			return fmt.Sprintf("The harvests failed around %s %s, and the hunger reached %s.", d.Town, when, list(far, 4))
		}
		return fmt.Sprintf("The harvests failed around %s %s.", d.Town, when)
	}
}

// aftermath ties a disaster to the event of the history that follows it.
func (w *writer) aftermath(d world.Disaster, ev world.Event) string {
	holder := upper(w.ref(d.Polity))
	switch ev.Kind {
	case world.EventConquest:
		return fmt.Sprintf("%s never recovered, and fell to %s within a generation.", holder, w.ref(ev.Polities[0]))
	case world.EventSplit:
		return fmt.Sprintf("In the years of want that followed, %s broke away from %s.", w.ref(ev.Polities[0]), w.ref(d.Polity))
	default:
		return fmt.Sprintf("%s did not outlast it: the realm fell apart soon after.", holder)
	}
}
