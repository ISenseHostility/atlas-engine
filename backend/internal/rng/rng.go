// Package rng derives every random stream from the master seed. Each stage
// owns its own generator, so adding random calls to one stage never shifts
// another.
package rng

import (
	"crypto/sha256"
	"encoding/binary"
	"math/rand/v2"
	"strconv"
)

func hash64(parts ...string) uint64 {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return binary.LittleEndian.Uint64(h.Sum(nil))
}

// SeedFromText hashes any user text to the uint64 master seed.
func SeedFromText(s string) uint64 { return hash64("seed", s) }

// ForStage returns the stage's private generator.
func ForStage(seed uint64, stage string, version int) *rand.Rand {
	return rand.New(rand.NewPCG(seed, hash64("stage", stage, strconv.Itoa(version))))
}

// Derive returns a labelled sub-seed, used for noise permutations.
func Derive(seed uint64, label string) int64 {
	return int64(hash64("derive", strconv.FormatUint(seed, 16), label))
}
