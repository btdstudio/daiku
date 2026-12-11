package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// allowedPrefixes are the only non-standard import paths the runner may depend on
// (ADR-0019): itself, and the TOML reader.
var allowedPrefixes = []string{
	"github.com/btdstudio/daiku/apps/daiku-fixtures",
	"github.com/BurntSushi/toml",
}

// disallowed returns the import paths in deps outside the allowlist.
func disallowed(deps []string) []string {
	var bad []string
	for _, d := range deps {
		ok := false
		for _, p := range allowedPrefixes {
			if d == p || strings.HasPrefix(d, p+"/") {
				ok = true
			}
		}
		if !ok {
			bad = append(bad, d)
		}
	}
	return bad
}

func TestRunnerImportsOnlyTheAllowlist(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	cmd := exec.Command("go", "list", "-deps", "-test", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./...")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var deps []string
	for _, line := range strings.Split(string(out), "\n") {
		// Test variants print as "path [path.test]", and test mains as "path.test".
		path, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		if path = strings.TrimSuffix(path, ".test"); path != "" {
			deps = append(deps, path)
		}
	}
	if len(deps) == 0 {
		t.Fatal("go list printed nothing")
	}
	if bad := disallowed(deps); len(bad) > 0 {
		t.Errorf("imports outside the allowlist: %v", bad)
	}
}

func TestAllowlistRefusesOtherModules(t *testing.T) {
	fake := []string{
		"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/fixtures",
		"github.com/BurntSushi/toml",
		"golang.org/x/sys/unix",
	}
	bad := disallowed(fake)
	if len(bad) != 1 || bad[0] != "golang.org/x/sys/unix" {
		t.Fatalf("bad = %v", bad)
	}
}
