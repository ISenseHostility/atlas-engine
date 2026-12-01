package rng

import "testing"

func TestSeedFromTextIsStable(t *testing.T) {
	if SeedFromText("earth") != SeedFromText("earth") {
		t.Fatal("not deterministic")
	}
	if SeedFromText("earth") == SeedFromText("Earth") {
		t.Fatal("different text must give a different seed")
	}
}

func TestStageStreamsAreIndependent(t *testing.T) {
	a := ForStage(42, "drift", 1)
	b := ForStage(42, "drift", 1)
	c := ForStage(42, "plates", 1)
	d := ForStage(42, "drift", 2)
	x := a.Uint64()
	if x != b.Uint64() {
		t.Fatal("same stage must replay the same stream")
	}
	if x == c.Uint64() || x == d.Uint64() {
		t.Fatal("stage name and version must both change the stream")
	}
	if Derive(42, "a") == Derive(42, "b") || Derive(42, "a") == Derive(43, "a") {
		t.Fatal("derive must depend on seed and label")
	}
}
