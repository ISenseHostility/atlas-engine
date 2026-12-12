package history

import (
	"math/rand/v2"
	"sort"
	"strings"

	"planet/internal/geo"
	"planet/internal/world"
)

// The small things the history is written with: how a state is named in a
// sentence, lists of names, and the bookkeeping of who holds what.

func (w *writer) ref(id int) string {
	if w.h.Polities[id-1].Empire {
		return "the " + w.name(id)
	}
	return w.name(id)
}

func (w *writer) Ref(id int) string {
	s := w.ref(id)
	return strings.ToUpper(s[:1]) + s[1:]
}

func (w *writer) km(a, b int32) float64 { return geo.Dist(w.g.Pos[a], w.g.Pos[b]) * w.co.RadiusKm }

func (w *writer) name(id int) string { return w.h.Polities[id-1].Name }

func alive(held map[int][]int) []int {
	ids := make([]int, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func pickWeighted(r *rand.Rand, weight []float64, total float64) int {
	x := r.Float64() * total
	for i, wt := range weight {
		if x < wt {
			return i
		}
		x -= wt
	}
	return len(weight) - 1
}

func (w *writer) dawn() []world.Event {
	held := w.holdingsOf(w.h.Eras[0].Owner)
	ids := alive(held)
	if len(ids) == 0 {
		return nil
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = w.ref(id)
	}
	text := "The first states rose: " + listNames(names, "others") + "."
	if len(ids) == 1 {
		text = "The first state rose: " + names[0] + "."
	}
	return []world.Event{w.event(world.EventRise, text, held[ids[0]][0], ids...)}
}

func (w *writer) holdingsOf(owner []int) map[int][]int {
	held := map[int][]int{}
	for k, o := range owner {
		if o > 0 {
			held[o] = append(held[o], k)
		}
	}
	return held
}

func (w *writer) lifetimes() {
	for k := range w.h.Polities {
		w.h.Polities[k].From, w.h.Polities[k].To = -1, -1
	}
	for e, era := range w.h.Eras {
		for _, o := range era.Owner {
			if o > 0 {
				p := &w.h.Polities[o-1]
				if p.From < 0 {
					p.From = e
				}
				p.To = e
			}
		}
	}
}

func contains(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func without(names []string, drop string) []string {
	var out []string
	for _, n := range names {
		if n != drop {
			out = append(out, n)
		}
	}
	return out
}

func listNames(names []string, others string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2, 3:
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	return names[0] + ", " + names[1] + " and " + itoa(len(names)-2) + " " + others
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
