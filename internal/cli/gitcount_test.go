package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/state"
)

// gitStarts runs a command and returns how often it started git. git logs each
// start itself, so this works on every OS.
func gitStarts(t *testing.T, run func() int) int {
	t.Helper()
	log := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE2_EVENT", log)
	code, stderr := captureStderr(t, run)
	os.Unsetenv("GIT_TRACE2_EVENT")
	if code != 0 || strings.Contains(stderr, "warning:") {
		t.Fatalf("command = %d: %s", code, stderr)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	starts := 0
	for _, line := range bytes.Split(data, []byte("\n")) {
		var e struct{ Event, Sid string }
		// A slash in the sid marks a git that git started.
		if json.Unmarshal(line, &e) == nil && e.Event == "start" && !strings.Contains(e.Sid, "/") {
			starts++
		}
	}
	if starts == 0 {
		t.Fatalf("no git starts logged:\n%s", data)
	}
	return starts
}

func committed(t *testing.T, root string) int {
	t.Helper()
	return len(strings.Fields(git(t, root, "show", "--name-only", "--format=", "HEAD")))
}

// N-0118: a command starts git as often to commit many paths as to commit a few.
func TestGitStartsDoNotDependOnPathCount(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// A repo where git ignores most of a new plan room commits few of its paths.
	repo := func(ignore bool) string {
		t.Helper()
		dir := newRoot(t)
		gitRepo(t, dir)
		if ignore {
			rules := "plan/*\n!plan/00_intake/\n!plan/specs/\n"
			if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(rules), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	same := func(name string, few, many int, fewRoot, manyRoot string) {
		t.Helper()
		if a, b := committed(t, fewRoot), committed(t, manyRoot); a >= b {
			t.Fatalf("%s: committed %d and %d files, want fewer then more", name, a, b)
		}
		if few != many {
			t.Errorf("%s: %d git starts for few paths, %d for many", name, few, many)
		}
	}

	few, many := repo(true), repo(false)
	change := func(dir string) int {
		return gitStarts(t, func() int { return runChange(dir, []string{"new", "Auth flow"}) })
	}
	same("change new", change(few), change(many), few, many)

	// The second gate also commits the change's research and explore folders.
	gate := func(args ...string) (int, int) {
		starts := gitStarts(t, func() int { return runGate(many, args) })
		return starts, committed(t, many)
	}
	first, firstFiles := gate("intake", "approved")
	st, err := state.LoadState(many)
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"01_research", "02_explore"} {
		folder := filepath.Join(many, "plan", phase, st.Name)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "notes.md"), []byte("notes\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	second, secondFiles := gate("research", "skipped", "--reason", "none")
	if firstFiles >= secondFiles {
		t.Fatalf("gate: committed %d and %d files, want fewer then more", firstFiles, secondFiles)
	}
	if first != second {
		t.Errorf("gate: %d git starts for few paths, %d for many", first, second)
	}

	few, many = repo(true), repo(false)
	promote := func(dir string) int {
		if code := runIdea(dir, []string{"new", "Faster imports"}); code != 0 {
			t.Fatalf("idea new = %d", code)
		}
		return gitStarts(t, func() int { return runIdea(dir, []string{"promote", "1", "--title", "Faster imports"}) })
	}
	same("idea promote", promote(few), promote(many), few, many)
}
