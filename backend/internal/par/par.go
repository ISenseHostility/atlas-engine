// Package par is a deterministic parallel-for. Work is split into fixed
// index chunks whose boundaries depend only on n; each chunk must write only
// its own indices, so results never depend on scheduling or core count.
package par

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// Chunk is the fixed chunk size in indices.
const Chunk = 2048

// For calls fn(lo, hi) for every chunk [lo, hi) of [0, n).
func For(n int, fn func(lo, hi int)) {
	if n <= 0 {
		return
	}
	chunks := (n + Chunk - 1) / Chunk
	Do(chunks, func(c int) {
		lo := c * Chunk
		hi := lo + Chunk
		if hi > n {
			hi = n
		}
		fn(lo, hi)
	})
}

// Do runs n independent tasks, fn(0) … fn(n-1), across the available cores.
func Do(n int, fn func(i int)) {
	if n <= 0 {
		return
	}
	workers := runtime.GOMAXPROCS(0)
	if workers > n {
		workers = n
	}
	if workers <= 1 {
		for i := 0; i < n; i++ {
			fn(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	var once sync.Once
	var failure any
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			// A panic here would otherwise kill the process: goroutines
			// cannot be recovered from outside. Hand it to the caller.
			defer func() {
				if r := recover(); r != nil {
					once.Do(func() { failure = r })
					next.Store(int64(n)) // let the other workers wind down
				}
			}()
			for {
				i := int(next.Add(1) - 1)
				if i >= n {
					return
				}
				fn(i)
			}
		}()
	}
	wg.Wait()
	if failure != nil {
		panic(failure)
	}
}
