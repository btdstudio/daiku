package ui

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/env"
)

// The helpers here copy a stored fixture workspace the way apps/daiku-fixtures
// does. That code is in an internal package the TUI can't import, so it is
// repeated: realName (apps/daiku-fixtures/internal/fixtures/stored.go:22) and
// Expand (run.go:144-151) with copyTree (run.go:349).
// TestFixtureCopyExpandsAndRenames checks the copy.

const storedSuffix = ".fixture"

// fixturesDir is fixtures/workspaces, from this package's folder.
var fixturesDir = filepath.Join("..", "..", "..", "..", "fixtures", "workspaces")

func realName(stored string) string {
	if r, ok := strings.CutSuffix(stored, storedSuffix); ok && (r == ".gitignore" || r == ".gitattributes") {
		return r
	}
	return stored
}

// copyFixture copies fixtures/workspaces/<name>/tree to a temp folder and
// returns its root. {ROOT} and {HOME} in text files are expanded.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	// An earlier test may have abandoned a real render that still runs.
	waitIdle(t)
	return copyTree(t, filepath.Join(fixturesDir, name, "tree"))
}

func copyTree(t *testing.T, src string) string {
	t.Helper()
	base := t.TempDir()
	root, home := filepath.Join(base, "root"), filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	slash := func(p string) string { return strings.ReplaceAll(p, `\`, "/") }
	expand := func(b []byte) []byte {
		if bytes.IndexByte(b, 0) >= 0 {
			return b
		}
		s := strings.ReplaceAll(string(b), "{ROOT}", slash(root))
		return []byte(strings.ReplaceAll(s, "{HOME}", slash(home)))
	}
	for _, e := range storedTree(t, src) {
		dst := filepath.Join(root, e.rel)
		var err error
		if e.dir {
			err = os.MkdirAll(dst, 0o755)
		} else {
			err = os.WriteFile(dst, expand(e.data), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// storedEntry is one folder or file of a stored tree, under its real name.
type storedEntry struct {
	rel  string
	dir  bool
	data []byte // shared by every copy: never write to it
}

var (
	storedMu    sync.Mutex
	storedTrees = map[string][]storedEntry{}
)

// storedTree is the tree at src, parents first. It reads each tree once.
func storedTree(t *testing.T, src string) []storedEntry {
	t.Helper()
	storedMu.Lock()
	defer storedMu.Unlock()
	if es, ok := storedTrees[src]; ok {
		return es
	}
	var es []storedEntry
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		parts := strings.Split(rel, string(filepath.Separator))
		for i, s := range parts {
			parts[i] = realName(s)
		}
		e := storedEntry{rel: filepath.Join(parts...), dir: d.IsDir()}
		if !e.dir {
			e.data, err = os.ReadFile(p)
		}
		es = append(es, e)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	storedTrees[src] = es
	return es
}

// testEnv is a fixed clock and a Process that refuses.
func testEnv() env.Env {
	return env.Env{
		Now:     func() time.Time { return time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC) },
		Process: refuse{},
	}
}

type refuse struct{}

func (refuse) Output(env.Cmd) (env.Output, error) {
	return env.Output{}, errors.New("no processes in tests")
}
func (refuse) RunAttached(env.Cmd) (int, error) { return 0, errors.New("no processes in tests") }
func (refuse) Exec(env.Cmd) (int, error)        { return 0, errors.New("no processes in tests") }

// readTree maps each file's slash path to its bytes.
func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func goRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %v: %v\n%s", args, err, out)
	}
}

// TestStoredTreeMatchesRunner checks that the stored next-mixed tree is what
// the runner builds, using daiku-fixtures in a temp copy of the fixtures.
func TestStoredTreeMatchesRunner(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two binaries")
	}
	repo, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	exe := func(n string) string {
		if os.PathSeparator == '\\' {
			return n + ".exe"
		}
		return n
	}
	daiku, fix := filepath.Join(tmp, exe("daiku")), filepath.Join(tmp, exe("daiku-fixtures"))
	goRun(t, repo, "build", "-buildvcs=false", "-o", daiku, "./apps/daiku")
	goRun(t, repo, "build", "-buildvcs=false", "-o", fix, "./apps/daiku-fixtures")

	ws := filepath.Join(tmp, "workspaces")
	if err := os.CopyFS(ws, os.DirFS(filepath.Join(repo, "fixtures", "workspaces"))); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(ws, "next-mixed", "tree")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(fix, "workspaces", "--bin", daiku, "--workspaces", ws, "next-mixed")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("daiku-fixtures: %v\n%s", err, out)
	}
	want := readTree(t, filepath.Join(ws, "next-mixed", "tree"))
	got := readTree(t, filepath.Join(repo, "fixtures", "workspaces", "next-mixed", "tree"))
	if len(want) != len(got) {
		t.Fatalf("built tree has %d files, stored has %d", len(want), len(got))
	}
	for p, w := range want {
		g, ok := got[p]
		if !ok {
			t.Errorf("stored tree lacks %s", p)
		} else if g != w {
			t.Errorf("%s differs between the built and the stored tree", p)
		}
	}
}

func TestFixtureCopyExpandsAndRenames(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); err != nil {
		t.Errorf("stored .gitignore.fixture not renamed: %v", err)
	}
	for p, s := range readTree(t, root) {
		if strings.Contains(s, "{ROOT}") || strings.Contains(s, "{HOME}") {
			t.Errorf("%s keeps a token", p)
		}
	}
}
