package pq

import (
	"math/rand/v2"
	"testing"
)

func TestPopsInKeyThenIndexOrder(t *testing.T) {
	h := New(0)
	r := rand.New(rand.NewPCG(1, 1))
	for i := 0; i < 5000; i++ {
		h.Push(Item{Key: float64(r.IntN(50)), Idx: int32(r.IntN(1000)), Tag: int32(r.IntN(3))})
	}
	prev := h.Pop()
	for h.Len() > 0 {
		cur := h.Pop()
		if less(cur, prev) {
			t.Fatalf("out of order: %+v after %+v", cur, prev)
		}
		prev = cur
	}
}
