package chronicle

import (
	"fmt"

	"planet/internal/world"
)

const (
	// A disaster at least this severe may leave the town a ruin and move it.
	ruinSeverity = 0.8
	ruinChance   = 0.6
)

// disasters words the calamities of the history: where and when each
// struck is the history's, and so is what it brought on the state. Here
// they are told, tied to their towns, and the worst leave a ruin.
func (w *writer) disasters() {
	h := w.h
	moved := map[int]bool{}
	for _, d := range h.Disasters {
		left := w.r.Float64()
		if d.Province < 0 || d.Province >= len(h.Provinces) {
			continue
		}
		k := d.Province
		p := h.Provinces[k]
		d.Ruin = -1
		d.Text = w.tell(d)
		if s := w.aftermath(d); s != "" {
			d.Text += " " + s
		}
		natural := d.Kind == world.DisasterEruption || d.Kind == world.DisasterEarthquake || d.Kind == world.DisasterFlood
		if natural && d.Severity >= ruinSeverity && left < ruinChance && !moved[k] {
			if cell := w.beside(p.Town); cell >= 0 {
				moved[k] = true
				d.Ruin = w.ruin(world.RuinDisaster, "Old "+p.Name, cell, k, d.YearsAgo,
					fmt.Sprintf("The first %s, left after the %s of %s.", p.Name, d.Kind, ago(d.YearsAgo)))
				d.Text += " The old town was left to the weeds, and its walls still stand beside the new one."
			}
		}
		w.out.Towns[k].Disasters = append(w.out.Towns[k].Disasters, len(w.out.Disasters))
		w.out.Disasters = append(w.out.Disasters, d)
	}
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

// aftermath tells what a disaster brought on the state it struck, "" for
// nothing.
func (w *writer) aftermath(d world.Disaster) string {
	holder := upper(w.ref(d.Polity))
	switch d.Outcome {
	case world.EventConquest:
		return fmt.Sprintf("%s never recovered, and fell to %s within a generation.", holder, w.ref(d.Other))
	case world.EventWar:
		return fmt.Sprintf("%s was too weak to hold the town, and lost it to %s.", holder, w.ref(d.Other))
	case world.EventSplit:
		return fmt.Sprintf("In the years of want that followed, %s broke away from %s.", w.ref(d.Other), w.ref(d.Polity))
	case world.EventCollapse:
		return fmt.Sprintf("%s did not outlast it: the realm fell apart soon after.", holder)
	}
	return ""
}
