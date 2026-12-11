package fixtures_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/fixtures"
	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/testbin"
)

// stubBin is the built stub binary, set by TestMain.
var stubBin string

func TestMain(m *testing.M) {
	code := func() int {
		defer testbin.Cleanup()
		var err error
		stubBin, err = testbin.Build("github.com/btdstudio/daiku/apps/daiku-fixtures/internal/stub", "daiku-fixtures-stub")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return m.Run()
	}()
	os.Exit(code)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix only")
	}
}

// quote writes a TOML list of strings.
func quote(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		e := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`, "\u0007", `\u0007`).Replace(s)
		q[i] = `"` + e + `"`
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// script is args = [...] for stub steps separated by ";".
func script(steps ...[]string) string {
	var args []string
	for i, step := range steps {
		if i > 0 {
			args = append(args, ";")
		}
		args = append(args, step...)
	}
	return "args = " + quote(args) + "\n"
}

func step(words ...string) []string { return words }

func lines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func mustRun(t *testing.T, c fixtures.Case) fixtures.Observation {
	t.Helper()
	obs, err := fixtures.RunCase(stubBin, c)
	if err != nil {
		t.Fatal(err)
	}
	return obs
}

// runOK runs c and expects exit 0.
func runOK(t *testing.T, c fixtures.Case) fixtures.Observation {
	t.Helper()
	obs := mustRun(t, c)
	if obs.Exit != 0 {
		t.Fatalf("exit %d: %s", obs.Exit, obs.StderrText())
	}
	return obs
}

// snapshotDir is every file under dir, by slash-separated relative path.
func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func wantStrings(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func isWindows() bool { return runtime.GOOS == "windows" }
