package artifacts

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/state"
)

func put(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ws(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, ".daiku/settings.json", "{\"vcs\": \"none\"}\n")
	return root
}

func seedPlan(t *testing.T, root, name string, sources ...string) {
	t.Helper()
	if _, err := state.SeedChange(root, name, false, sources); err != nil {
		t.Fatal(err)
	}
}

func seedBuild(t *testing.T, root, id, repo, source string) {
	t.Helper()
	if _, err := state.SeedBuild(root, id, repo, source); err != nil {
		t.Fatal(err)
	}
}

func listed(t *testing.T, root, name string) []string {
	t.Helper()
	l, _, err := List(root, env.Env{}, name)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range l.Artifacts {
		out = append(out, a.Phase+" "+a.Path)
	}
	return out
}

func TestPlanListsByPhaseInOrder(t *testing.T) {
	root := ws(t)
	seedPlan(t, root, "1-x", "plan/00_intake/1.md")
	for rel, body := range map[string]string{
		"plan/00_intake/1.md":                     "i",
		"plan/01_research/1-x/b.md":               "r",
		"plan/01_research/1-x/a.md":               "r",
		"plan/01_research/1-x/notes.txt":          "not markdown",
		"plan/02_explore/1-x/core.md":             "e",
		"plan/02_explore/1-x/synthesis.md":        "s",
		"plan/specs/1-x/functional-spec.md":       "f",
		"plan/specs/1-x/architecture.md":          "a",
		"plan/specs/1-x/tickets/S-0003.md":        "t",
		"plan/specs/1-x/tickets/S-0001.md":        "t",
		"plan/specs/1-x/tickets/S-0002.md":        "t",
		"plan/specs/1-x/tickets/nested/S-0009.md": "t",
		"plan/specs/1-x/README.md":                "r",
		"plan/04_architecture/adr/0001-x.md":      "adr",
	} {
		put(t, root, rel, body)
	}
	l, warns, err := List(root, env.Env{}, "1-x")
	if err != nil || len(warns) != 0 {
		t.Fatal(err, warns)
	}
	wantOther := []string{"plan/01_research/1-x/notes.txt", "plan/specs/1-x/README.md", "plan/specs/1-x/tickets/nested/S-0009.md"}
	if !reflect.DeepEqual(l.Other, wantOther) {
		t.Errorf("other = %v", l.Other)
	}
	wantPhases := []string{"intake", "research", "explore", "synthesis", "spec", "architecture", "breakdown", "publish"}
	if !reflect.DeepEqual(l.Phases, wantPhases) || l.Change.Name != "1-x" {
		t.Errorf("phases = %v", l.Phases)
	}
	want := []string{
		"intake plan/00_intake/1.md",
		"research plan/01_research/1-x/a.md",
		"research plan/01_research/1-x/b.md",
		"explore plan/02_explore/1-x/core.md",
		"synthesis plan/02_explore/1-x/synthesis.md",
		"spec plan/specs/1-x/functional-spec.md",
		"architecture plan/specs/1-x/architecture.md",
		"breakdown plan/specs/1-x/tickets/S-0001.md",
		"breakdown plan/specs/1-x/tickets/S-0002.md",
		"breakdown plan/specs/1-x/tickets/S-0003.md",
	}
	if got := listed(t, root, "1-x"); !reflect.DeepEqual(got, want) {
		t.Errorf("artifacts = %v", got)
	}
}

func TestListFillsTheStrip(t *testing.T) {
	root := ws(t)
	seedPlan(t, root, "1-x", "plan/00_intake/1.md")
	put(t, root, "plan/00_intake/1.md", "i")
	put(t, root, "plan/specs/1-x/functional-spec.md", "f")
	l, _, err := List(root, env.Env{}, "1-x")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Strip) != len(l.Phases) || l.Strip == nil {
		t.Fatalf("strip %+v for phases %v", l.Strip, l.Phases)
	}
	for i, p := range l.Strip {
		if p.Phase != l.Phases[i] || p.Files == nil {
			t.Errorf("step %d: %+v", i, p)
		}
	}
	if !reflect.DeepEqual(l.Strip[0].Files, []string{"plan/00_intake/1.md"}) || !l.Strip[0].Current {
		t.Errorf("intake %+v", l.Strip[0])
	}
	if !reflect.DeepEqual(l.Strip[4].Files, []string{"plan/specs/1-x/functional-spec.md"}) || l.Strip[4].Phase != "spec" {
		t.Errorf("spec %+v", l.Strip[4])
	}
}

func TestTwoIntakeSourcesListBytewise(t *testing.T) {
	root := ws(t)
	seedPlan(t, root, "1-x", "plan/00_intake/2.md", "plan/00_intake/10.md")
	put(t, root, "plan/00_intake/2.md", "i")
	put(t, root, "plan/00_intake/10.md", "i")
	want := []string{"intake plan/00_intake/10.md", "intake plan/00_intake/2.md"}
	if got := listed(t, root, "1-x"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestEmptyPhasesAndMissingFiles(t *testing.T) {
	root := ws(t)
	seedPlan(t, root, "1-x", "plan/00_intake/1.md")
	if got := listed(t, root, "1-x"); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	seedBuild(t, root, "S-0001", "app", "plan/specs/1-x/tickets/S-0001.md")
	l, _, err := List(root, env.Env{}, "S-0001")
	if err != nil || len(l.Artifacts) != 0 || len(l.Other) != 0 || len(l.Phases) != 9 {
		t.Errorf("%+v %v", l, err)
	}
	// A plan folder found on disk and not recorded has no sources.
	if err := os.MkdirAll(filepath.Join(root, "plan/specs/7-found"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, root, "7-found"); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestBuildListsItsTicketAndFiles(t *testing.T) {
	for _, ticket := range []string{"plan/specs/1-x/tickets/S-0001.md", "build/tickets/S-0001.md"} {
		root := ws(t)
		seedBuild(t, root, "S-0001", "app", ticket)
		d := "build/app/changes/S-0001"
		put(t, root, ticket, "t")
		for _, f := range []string{"requirements.md", "design.md", "tasks.json"} {
			put(t, root, d+"/"+f, "x")
		}
		want := []string{
			"ticket " + ticket,
			"requirements " + d + "/requirements.md",
			"design " + d + "/design.md",
			"tasks " + d + "/tasks.json",
		}
		if got := listed(t, root, "S-0001"); !reflect.DeepEqual(got, want) {
			t.Errorf("got %v", got)
		}
		for _, f := range []string{"test-results.md", "code-review.md", "security-review.md", "notes.md", "make-tile.py", "icon-preview.png", "sub/x.txt"} {
			put(t, root, d+"/"+f, "x")
		}
		l, _, err := List(root, env.Env{}, "S-0001")
		if err != nil {
			t.Fatal(err)
		}
		var other []string
		for _, f := range []string{"icon-preview.png", "make-tile.py", "notes.md", "sub/x.txt"} {
			other = append(other, d+"/"+f)
		}
		if !reflect.DeepEqual(l.Other, other) {
			t.Errorf("other = %v", l.Other)
		}
		var phases []string
		for _, a := range l.Artifacts {
			phases = append(phases, a.Phase)
		}
		if want := "ticket requirements design tasks test review security"; strings.Join(phases, " ") != want {
			t.Errorf("phases = %v", phases)
		}
	}
}

func TestUnconfinedCandidatesAreSkipped(t *testing.T) {
	root := ws(t)
	seedPlan(t, root, "1-x", "../x", "/etc/hosts", "plan/00_intake/1.md")
	put(t, root, "plan/00_intake/1.md", "i")
	if got, want := listed(t, root, "1-x"), []string{"intake plan/00_intake/1.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
}

func TestSymlinksAreSkipped(t *testing.T) {
	root := ws(t)
	seedPlan(t, root, "1-x")
	elsewhere := t.TempDir()
	put(t, elsewhere, "S-0001.md", "t")
	symlinkOrSkip(t, elsewhere, filepath.Join(root, "plan/specs/1-x/tickets"))
	put(t, root, "real.md", "x")
	symlinkOrSkip(t, filepath.Join(root, "real.md"), filepath.Join(root, "plan/specs/1-x/functional-spec.md"))
	put(t, root, "plan/specs/1-x/architecture.md", "a")
	if got, want := listed(t, root, "1-x"), []string{"architecture plan/specs/1-x/architecture.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestOtherSkipsDotEntriesAndSymlinks(t *testing.T) {
	root := ws(t)
	seedPlan(t, root, "1-x")
	elsewhere := t.TempDir()
	put(t, elsewhere, "secret.txt", "s")
	put(t, root, "plan/specs/1-x/README.md", "r")
	put(t, root, "plan/specs/1-x/.DS_Store", "d")
	put(t, root, "plan/specs/1-x/.hidden/x.md", "h")
	put(t, root, "real.txt", "x")
	symlinkOrSkip(t, filepath.Join(root, "real.txt"), filepath.Join(root, "plan/specs/1-x/alias.txt"))
	symlinkOrSkip(t, elsewhere, filepath.Join(root, "plan/specs/1-x/linked"))
	symlinkOrSkip(t, elsewhere, filepath.Join(root, "plan/01_research"))
	l, _, err := List(root, env.Env{}, "1-x")
	if err != nil || !reflect.DeepEqual(l.Other, []string{"plan/specs/1-x/README.md"}) {
		t.Errorf("%v %v", l.Other, err)
	}
}

func TestWalkStopsAtTheCapAndTheBudget(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		put(t, root, fmt.Sprintf("d/f%d.txt", i), "x")
	}
	claimed := map[string]bool{"d/f0.txt": true}
	w := &walk{cap: 10, budget: 10}
	w.dir(root, "d", claimed)
	if w.stopped || len(w.found) != 4 {
		t.Errorf("%+v", w)
	}
	w = &walk{cap: 2, budget: 10}
	w.dir(root, "d", claimed)
	if !w.stopped || !reflect.DeepEqual(w.found, []string{"d/f1.txt", "d/f2.txt"}) {
		t.Errorf("%+v", w)
	}
	for i := 0; i < 5; i++ {
		put(t, root, fmt.Sprintf("dots/.f%d", i), "x")
	}
	w = &walk{cap: 10, budget: 3}
	w.dir(root, "dots", nil)
	if !w.stopped || len(w.found) != 0 {
		t.Errorf("%+v", w)
	}
}

func TestCapWarningText(t *testing.T) {
	if got := capWarning("N-0037", 1000).Message; got != "N-0037: too many files to list; showing the first 1000 other files" {
		t.Error(got)
	}
}

func TestUnknownChangeIsRefused(t *testing.T) {
	root := ws(t)
	for _, name := range []string{"x", "", "1-nofolder"} {
		_, _, err := List(root, env.Env{}, name)
		if kindOf(err) != "UnknownChange" {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func kindOf(err error) string { k, _ := errs.KindOf(err); return k }

func TestReadTextCappedRefusesPathsOutside(t *testing.T) {
	root := ws(t)
	for _, rel := range []string{"../outside", "/abs/path", "", "a/../../b", `a\..\..\b`, "a/./b", "a/../b", "a//b", "a/", "."} {
		_, err := ReadTextCapped(root, rel, 1024)
		if kindOf(err) != "ReadOutside" {
			t.Errorf("%q: %v", rel, err)
		}
	}
	_, err := ReadTextCapped(root, "../x", 1024)
	if err.Error() != "daiku: won't read ../x: it's outside the workspace" {
		t.Error(err)
	}
	_, err = ReadTextCapped(root, `a\..\..\b`, 1024)
	if err.Error() != "daiku: won't read a/../../b: it's outside the workspace" {
		t.Error(err)
	}
}

func TestReadTextCappedRefusesSymlinks(t *testing.T) {
	root := ws(t)
	elsewhere := t.TempDir()
	put(t, elsewhere, "f.md", "secret")
	symlinkOrSkip(t, elsewhere, filepath.Join(root, "link"))
	put(t, root, "real/f.md", "x")
	symlinkOrSkip(t, filepath.Join(root, "real/f.md"), filepath.Join(root, "real/alias.md"))
	for _, rel := range []string{"link/f.md", "real/alias.md"} {
		_, err := ReadTextCapped(root, rel, 1024)
		if kindOf(err) != "ReadThroughSymlink" {
			t.Errorf("%s: %v", rel, err)
		}
	}
	_, err := ReadTextCapped(root, "real/alias.md", 1024)
	msg := err.Error()
	if !strings.HasPrefix(msg, "daiku: won't read real/alias.md: ") || !strings.HasSuffix(msg, "real/alias.md is a symlink, which could lead outside the workspace") {
		t.Error(msg)
	}
}

func TestReadTextCappedReadsBytes(t *testing.T) {
	root := ws(t)
	body := "ok \u00e9 text"
	put(t, root, "docs/x.md", body)
	for _, rel := range []string{"docs/x.md", `docs\x.md`} {
		c, err := ReadTextCapped(root, rel, 1024)
		if err != nil || string(c.Text) != body || c.TooLarge || c.NotText {
			t.Errorf("%s: %+v %v", rel, c, err)
		}
	}
	for _, rel := range []string{"docs/missing.md", "docs"} {
		_, err := ReadTextCapped(root, rel, 1024)
		if kindOf(err) != "CannotRead" {
			t.Errorf("%s: %v", rel, err)
		}
	}
}

func TestReadTextCappedKeepsCause(t *testing.T) {
	root := ws(t)
	put(t, root, "docs/x.md", "x")
	for _, rel := range []string{"docs/missing.md", "nodir/missing.md"} {
		_, err := ReadTextCapped(root, rel, 1024)
		want := "daiku: cannot read " + rel + ": "
		if kindOf(err) != "CannotRead" || !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v", rel, err)
		}
	}
	_, err := ReadTextCapped(root, "docs", 1024)
	if kindOf(err) != "CannotRead" || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("dir: %v", err)
	}
}

func TestReadTextCappedReportsNotText(t *testing.T) {
	root := ws(t)
	body := "ok \xff\xfe bad"
	put(t, root, "docs/bin.md", body)
	c, err := ReadTextCapped(root, "docs/bin.md", 1024)
	if err != nil || !c.NotText || c.Text != nil || c.TooLarge || c.Size != int64(len(body)) {
		t.Errorf("%+v %v", c, err)
	}
	// Over the cap is TooLarge, not NotText, even when the bytes are not text.
	c, err = ReadTextCapped(root, "docs/bin.md", 4)
	if err != nil || !c.TooLarge || c.NotText {
		t.Errorf("%+v %v", c, err)
	}
}

func TestReadBoundedNotText(t *testing.T) {
	c, err := readBounded(bytes.NewReader([]byte{'a', 0xff}), 2, 8)
	if err != nil || !c.NotText || c.Text != nil || c.Size != 2 {
		t.Errorf("%+v %v", c, err)
	}
}

func TestReadTextCappedAllowsARootBehindASymlink(t *testing.T) {
	real := t.TempDir()
	put(t, real, "docs/x.md", "hi")
	link := filepath.Join(t.TempDir(), "root-link")
	symlinkOrSkip(t, real, link)
	c, err := ReadTextCapped(link, "docs/x.md", 1024)
	if err != nil || string(c.Text) != "hi" {
		t.Errorf("%+v %v", c, err)
	}
}

type panics struct{}

func (panics) Read([]byte) (int, error) { panic("read past the cap") }

type repeat struct{ n *int }

func (r repeat) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = 'x'
	}
	*r.n += len(b)
	return len(b), nil
}

func TestReadBounded(t *testing.T) {
	if c, _ := readBounded(panics{}, 9, 8); !c.TooLarge || c.Size != 9 {
		t.Errorf("%+v", c)
	}
	n := 0
	c, err := readBounded(io.LimitReader(repeat{&n}, 1<<20), 0, 8)
	if err != nil || !c.TooLarge || c.Size != 9 || n > 4096 {
		t.Errorf("%+v %v %d", c, err, n)
	}
	c, _ = readBounded(bytes.NewReader(bytes.Repeat([]byte("a"), 8)), 8, 8)
	if c.TooLarge || len(c.Text) != 8 {
		t.Errorf("%+v", c)
	}
	c, _ = readBounded(bytes.NewReader(bytes.Repeat([]byte("a"), 9)), 8, 8)
	if !c.TooLarge || c.Size != 9 {
		t.Errorf("%+v", c)
	}
}

func TestReadTextCappedBoundsASparseFile(t *testing.T) {
	root := ws(t)
	put(t, root, "docs/x", "")
	f, err := os.OpenFile(filepath.Join(root, "docs/x"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(64 << 20); err != nil {
		t.Skip("sparse files unavailable:", err)
	}
	f.Close()
	c, err := ReadTextCapped(root, "docs/x", 1<<20)
	if err != nil || !c.TooLarge || c.Size != 64<<20 {
		t.Errorf("%+v %v", c, err)
	}
}

func TestReadTextCappedIgnoresAFoldersSize(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("folders cannot be opened for reading")
	}
	root := ws(t)
	put(t, root, "docs/a.md", "x")
	_, err := ReadTextCapped(root, "docs", 0)
	if kindOf(err) != "CannotRead" {
		t.Errorf("%v", err)
	}
	var e *errs.Error
	if !errors.As(err, &e) {
		t.Error("not a kinded error")
	}
}

func TestReadTextCappedRefusesDirectory(t *testing.T) {
	root := ws(t)
	put(t, root, "docs/x.md", "x")
	_, err := ReadTextCapped(root, "docs", 1024)
	if kindOf(err) != "CannotRead" || err.Error() != "daiku: cannot read docs: not a regular file" {
		t.Error(err)
	}
}
