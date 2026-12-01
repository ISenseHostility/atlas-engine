package par

import (
	"sync/atomic"
	"testing"
)

func TestForCoversEveryIndexOnce(t *testing.T) {
	for _, n := range []int{0, 1, Chunk - 1, Chunk, Chunk + 1, 10*Chunk + 17} {
		hits := make([]int32, n)
		For(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				atomic.AddInt32(&hits[i], 1)
			}
		})
		for i, h := range hits {
			if h != 1 {
				t.Fatalf("n=%d index %d hit %d times", n, i, h)
			}
		}
	}
}

func TestChunkBoundariesAreFixed(t *testing.T) {
	// Boundaries must depend only on n, never on the worker count.
	var bad atomic.Bool
	For(5*Chunk+3, func(lo, hi int) {
		if lo%Chunk != 0 || (hi != lo+Chunk && hi != 5*Chunk+3) {
			bad.Store(true)
		}
	})
	if bad.Load() {
		t.Fatal("chunk boundaries are not fixed multiples of Chunk")
	}
}

func TestDoRunsEachTask(t *testing.T) {
	out := make([]int, 37)
	Do(len(out), func(i int) { out[i] = i * i })
	for i, v := range out {
		if v != i*i {
			t.Fatalf("task %d not run", i)
		}
	}
}

// A panic in a worker must surface in the calling goroutine, where the job
// runner can recover it, instead of killing the whole server.
func TestPanicInWorkerReachesTheCaller(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("the panic was swallowed")
		}
	}()
	For(10*Chunk, func(lo, hi int) {
		if lo == 3*Chunk {
			panic("boom")
		}
	})
}
