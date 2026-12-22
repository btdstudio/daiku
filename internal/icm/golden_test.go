package icm

import (
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// goldenPath is the golden manifest of the scaffold files.
var goldenPath = filepath.Join("testdata", "golden-manifest.json")

// goldenFiles is the files map of the golden manifest.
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
// covers the root tree and every room.
func TestGoldenManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, PlanRoom), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, BuildRoom, "01_design"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, EstimatesRoom), 0o755); err != nil {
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
	// Compare decoded maps, not bytes: git may check the golden file out with
	// CRLF on Windows.
	if !maps.Equal(m.Files, goldenFiles(t)) {
		t.Fatalf("golden mismatch; run `go test ./internal/icm -run GoldenManifest -update` to rewrite %s", goldenPath)
	}
}
