// Package pq is a small typed binary min-heap. Ties break on Idx and then
// Tag, so every algorithm built on it (Dijkstra, priority-flood) is
// deterministic.
package pq

type Item struct {
	Key float64
	Idx int32
	Tag int32
}

func less(a, b Item) bool {
	if a.Key != b.Key {
		return a.Key < b.Key
	}
	if a.Idx != b.Idx {
		return a.Idx < b.Idx
	}
	return a.Tag < b.Tag
}

type MinHeap struct{ a []Item }

func New(capacity int) *MinHeap { return &MinHeap{a: make([]Item, 0, capacity)} }

func (h *MinHeap) Len() int { return len(h.a) }

func (h *MinHeap) Reset() { h.a = h.a[:0] }

func (h *MinHeap) Push(it Item) {
	h.a = append(h.a, it)
	i := len(h.a) - 1
	for i > 0 {
		p := (i - 1) / 2
		if !less(h.a[i], h.a[p]) {
			break
		}
		h.a[i], h.a[p] = h.a[p], h.a[i]
		i = p
	}
}

func (h *MinHeap) Pop() Item {
	top := h.a[0]
	n := len(h.a) - 1
	h.a[0] = h.a[n]
	h.a = h.a[:n]
	i := 0
	for {
		l, r, m := 2*i+1, 2*i+2, i
		if l < n && less(h.a[l], h.a[m]) {
			m = l
		}
		if r < n && less(h.a[r], h.a[m]) {
			m = r
		}
		if m == i {
			break
		}
		h.a[i], h.a[m] = h.a[m], h.a[i]
		i = m
	}
	return top
}
