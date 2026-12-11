package icm

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// goldenPath is Rust's golden file: one copy, so the two languages can't drift.
var goldenPath = filepath.Join("..", "..", "crates", "daiku-core", "tests", "data", "golden-manifest.json")

// goldenFiles is the files map of Rust's golden manifest.
func goldenFiles(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m.Files
}

var update = flag.Bool("update", false, "update golden fixtures")

// TestGoldenManifest pins the scaffold's byte-identity: any edit to scaffold/
// changes a file hash and fails this test until the golden is regenerated. It
// covers the root tree and both rooms.
func TestGoldenManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, PlanRoom), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, BuildRoom, "01_design"), 0o755); err != nil {
		t.Fatal(err)
	}
	m, err := BuildManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.Version = "dev" // normalize (release builds stamp a real version)
	golden := goldenPath
	if *update {
		data, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, '\n')
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden: %v (run `go test ./internal/icm -run GoldenManifest -update`; it writes %s)", err, goldenPath)
	}
	got, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if string(got) != string(want) {
		t.Fatalf("golden mismatch; run `go test ./internal/icm -run GoldenManifest -update` to rewrite %s", goldenPath)
	}
}
