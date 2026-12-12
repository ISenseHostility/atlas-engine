package stages_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/stagetest"
)

var update = flag.Bool("update", false, "rewrite the golden hashes in testdata/golden")

// Golden hashes: every stage's output for three fixed seeds. Any change to a
// stage's numbers fails this test; an intended change comes with a bump of
// that stage's Version() and `go test ./internal/stages -run Golden -update`.
func TestGoldenHashes(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("golden hashes are recorded on amd64; other architectures may fuse multiply-adds differently")
	}
	dir := filepath.Join("..", "..", "testdata", "golden")
	// The last is a world whose map is drawn first and its history fitted to
	// it, as every world was before the history made the map.
	for _, seed := range []string{"terra", "aurora", "vesper", "terra-classic"} {
		t.Run(seed, func(t *testing.T) {
			p := stagetest.Small()
			p.Seed = seed
			if name, classic := strings.CutSuffix(seed, "-classic"); classic {
				p.Seed, p.FreeHistory = name, 0
			}
			p.DriftSteps = 40
			pipe := stages.New()
			r := pipeline.NewRunner(pipe, pipeline.NewCache(2<<30), 1, nil)
			if err := computeAll(context.Background(), r, p); err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			keys := pipe.Keys(p)
			for _, name := range pipe.Order() {
				e, ok := r.Cache().Get(keys[name])
				if !ok {
					t.Fatalf("stage %s missing", name)
				}
				h := sha256.New()
				e.Out.HashTo(h)
				got[name] = hex.EncodeToString(h.Sum(nil))
			}
			path := filepath.Join(dir, seed+".json")
			if *update {
				raw, _ := json.MarshalIndent(got, "", "  ")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("no golden file (run with -update to record): %v", err)
			}
			var want map[string]string
			if err := json.Unmarshal(raw, &want); err != nil {
				t.Fatal(err)
			}
			for _, name := range pipe.Order() {
				if got[name] != want[name] {
					t.Errorf("stage %s changed: got %s, golden %s (bump its Version() and re-record if intended)", name, got[name][:16], want[name][:min(16, len(want[name]))])
				}
			}
		})
	}
}
