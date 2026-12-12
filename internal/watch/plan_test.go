package watch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/btdstudio/daiku/internal/core/changed"
)

func TestRegisterTakesWhatExistsAndNeverCreates(t *testing.T) {
	root := t.TempDir()
	p := newPlan(changed.WatchPaths(root))
	yes := func(changed.WatchPath) bool { return true }

	// Only the root exists; the five recursive rooms are missing.
	if !p.register(exists, yes) {
		t.Fatal("registering is news")
	}
	if len(p.registered) != 1 || p.registered[0].Path != root || len(p.missing) != 5 {
		t.Fatalf("registered %v missing %v", p.registered, p.missing)
	}
	if p.register(exists, yes) {
		t.Fatal("nothing new")
	}

	// A room created later is registered, without creating the others.
	if err := os.Mkdir(filepath.Join(root, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !p.register(exists, yes) {
		t.Fatal("plan is news")
	}
	if last := p.registered[len(p.registered)-1]; last.Path != filepath.Join(root, "plan") || len(p.missing) != 4 {
		t.Fatalf("registered %v missing %v", p.registered, p.missing)
	}
	for _, w := range p.missing {
		if exists(w.Path) {
			t.Errorf("%s should not have been created", w.Path)
		}
	}

	// A lost room goes back to missing and can be registered again.
	lost := p.takeLost(func(s string) bool { return s == filepath.Join(root, "plan") })
	if len(lost) != 1 || len(p.missing) != 5 {
		t.Fatalf("lost %v missing %v", lost, p.missing)
	}
	if !p.register(exists, yes) || len(p.missing) != 4 {
		t.Fatalf("missing %v", p.missing)
	}
}

func TestFailedRegistrationHoldsBackNoOtherAndIsRetried(t *testing.T) {
	var ws []changed.WatchPath
	for _, n := range []string{"a", "b", "c"} {
		ws = append(ws, changed.WatchPath{Path: n, Recursive: true})
	}
	p := newPlan(ws)
	always := func(string) bool { return true }

	if !p.register(always, func(w changed.WatchPath) bool { return w.Path != "a" }) {
		t.Fatal("first failure is news")
	}
	if len(p.registered) != 2 || len(p.missing) != 1 {
		t.Fatalf("registered %v missing %v", p.registered, p.missing)
	}
	// The same failure again is not news.
	if p.register(always, func(changed.WatchPath) bool { return false }) || len(p.missing) != 1 {
		t.Fatal("repeat failure")
	}
	if !p.register(always, func(changed.WatchPath) bool { return true }) {
		t.Fatal("success is news")
	}
	if len(p.registered) != 3 || len(p.missing) != 0 || len(p.failed) != 0 {
		t.Fatalf("registered %v missing %v failed %v", p.registered, p.missing, p.failed)
	}
}

func paths(ws []changed.WatchPath) []string {
	var out []string
	for _, w := range ws {
		out = append(out, w.Path)
	}
	return out
}

func TestADRFolderFollowsTheSettings(t *testing.T) {
	root := t.TempDir()
	rooms := changed.WatchPaths(root)
	at := func(s string) string { return filepath.Join(root, s) }
	p := newPlan(rooms)
	if len(p.missing) != 6 {
		t.Fatalf("a room needs no more: %v", p.missing)
	}
	cur := adrDir("")

	if gone := p.follow(root, rooms, cur, "docs/adr"); len(gone) != 0 {
		t.Fatalf("gone %v", gone)
	}
	cur = "docs/adr"
	if got := paths(p.missing)[6:]; len(got) != 2 || got[0] != at("docs") || got[1] != at("docs/adr") {
		t.Fatalf("missing %v", p.missing)
	}
	always := func(string) bool { return true }
	yes := func(changed.WatchPath) bool { return true }
	p.register(always, yes)

	// A shared parent stays; the folder no longer named is dropped.
	gone := p.follow(root, rooms, cur, "docs/decisions")
	cur = "docs/decisions"
	if len(gone) != 1 || gone[0].Path != at("docs/adr") {
		t.Fatalf("gone %v", gone)
	}
	if !contains(paths(p.missing), at("docs/decisions")) {
		t.Fatalf("missing %v", p.missing)
	}

	// Back to the default: both folders go, the registered parent is dropped.
	gone = p.follow(root, rooms, cur, adrDir(""))
	if len(gone) != 1 || gone[0].Path != at("docs") {
		t.Fatalf("gone %v", gone)
	}
	if contains(paths(p.missing), at("docs/decisions")) {
		t.Fatalf("missing %v", p.missing)
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func TestGateEmitsNothingAfterClose(t *testing.T) {
	stop := make(chan struct{})
	g := gate{stop: stop}
	n := 0
	f := func(Event) error { n++; return nil }
	if err := g.emit(f, reloadAll()); err != nil || n != 1 {
		t.Fatal(err, n)
	}
	close(stop)
	if err := g.emit(f, reloadAll()); err != nil || n != 1 {
		t.Fatal(err, n)
	}
}
