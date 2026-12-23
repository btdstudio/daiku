package state

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/workspace"
)

var machine = Machine{Tool: "sample", Phases: []Phase{
	{Name: "intake", Kind: Gated},
	{Name: "explore", Kind: Gated, Skippable: true},
	{Name: "build", Kind: Run},
	{Name: "review", Kind: Gated},
	{Name: "ship", Kind: Run},
}}

func store() Store {
	return Store{
		Tool:  "sample",
		Loops: map[string]Loop{planLoop: {Machine: machine, Dir: "specs"}},
		Now:   func() time.Time { return time.Date(2026, 11, 7, 1, 2, 3, 4_000_000, time.UTC) },
		Warn:  &bytes.Buffer{},
	}
}

func TestCheckGateOrder(t *testing.T) {
	cases := []struct {
		name          string
		gates         map[string]string
		phase, status string
		want          string // substring of the violation; "" = allowed
	}{
		{"first phase", nil, "intake", Draft, ""},
		{"gated must be approved", map[string]string{"intake": AwaitApproval}, "explore", Draft, "requires intake to be approved"},
		{"skipped satisfies", map[string]string{"intake": Approved, "explore": Skipped}, "build", InProgress, ""},
		{"not started blocks", map[string]string{"intake": Approved}, "build", InProgress, "requires explore"},
		{"run in progress blocks", map[string]string{"intake": Approved, "explore": Skipped, "build": InProgress}, "review", Approved, "requires build to be complete"},
		{"run complete allows", map[string]string{"intake": Approved, "explore": Approved, "build": Complete}, "review", Approved, ""},
		{"clearing always allowed", nil, "ship", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := machine.CheckGate(Change{Gates: c.gates}, c.phase, c.status)
			if c.want == "" {
				if err != nil {
					t.Fatalf("want allowed, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want %q, got %v", c.want, err)
			}
		})
	}
}

func TestSetGateValidation(t *testing.T) {
	cases := []struct {
		name                  string
		phase, status, reason string
		want                  string
	}{
		{"unknown phase", "bogus", Draft, "", "unknown phase"},
		{"unknown status", "intake", "nope", "", "unknown gate status"},
		{"run status on gated", "intake", InProgress, "", "unknown gate status"},
		{"gated status on run", "build", Approved, "", "unknown gate status"},
		{"skip not skippable", "intake", Skipped, "r", "can't be skipped"},
		{"skip run phase", "build", Skipped, "r", "unknown gate status"},
		{"skip without reason", "explore", Skipped, "", "requires a reason"},
		{"skip with reason", "explore", Skipped, "r", ""},
		{"run status on run", "build", InProgress, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ch := NewChange("1-x")
			err := machine.SetGate(&ch, c.phase, c.status, c.reason)
			if c.want == "" {
				if err != nil || ch.Phase != c.phase || ch.Status != c.status || ch.Gates[c.phase] != c.status {
					t.Fatalf("err = %v, change = %+v", err, ch)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want %q, got %v", c.want, err)
			}
		})
	}
}

func TestChangeCopyDoesNotShareGateUpdates(t *testing.T) {
	orig := NewChange("1-x")
	probe := orig
	if err := machine.SetGate(&probe, "intake", Approved, ""); err != nil {
		t.Fatal(err)
	}
	if len(orig.Gates) != 0 {
		t.Fatalf("SetGate on a copy changed the original: %+v", orig.Gates)
	}
	probe = orig
	orig.Gates = map[string]string{"intake": Draft}
	probe = orig
	if err := machine.Reopen(&probe, "intake", "r"); err != nil {
		t.Fatal(err)
	}
	probe.Gates["intake"] = "changed"
	if orig.Gates["intake"] != Draft {
		t.Fatalf("Reopen on a copy shares gates: %+v", orig.Gates)
	}
}

func TestReopenClearsLaterApprovalsButNotSkips(t *testing.T) {
	ch := Change{Name: "1-x", Gates: map[string]string{
		"intake": Approved, "explore": Skipped, "build": Complete, "review": Approved, "ship": InProgress,
	}}
	if err := machine.Reopen(&ch, "intake", "requirements changed"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"intake": Draft, "explore": Skipped}
	if !reflect.DeepEqual(ch.Gates, want) || ch.Phase != "intake" || ch.Status != Draft {
		t.Fatalf("change = %+v", ch)
	}
}

func TestReopenRunPhaseReturnsToInProgress(t *testing.T) {
	ch := Change{Name: "1-x", Gates: map[string]string{"intake": Approved, "explore": Approved, "build": Complete, "review": AwaitApproval}}
	if err := machine.Reopen(&ch, "build", "review found a bug"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"intake": Approved, "explore": Approved, "build": InProgress}
	if !reflect.DeepEqual(ch.Gates, want) || ch.Status != InProgress {
		t.Fatalf("change = %+v", ch)
	}
}

func TestReopenUnskipsAPhase(t *testing.T) {
	ch := Change{Name: "1-x", Gates: map[string]string{"intake": Approved, "explore": Skipped}}
	if err := machine.Reopen(&ch, "explore", "there is a repo after all"); err != nil {
		t.Fatal(err)
	}
	if ch.Gates["explore"] != Draft {
		t.Fatalf("gates = %+v", ch.Gates)
	}
}

func TestReopenRefusals(t *testing.T) {
	ch := Change{Name: "1-x", Gates: map[string]string{"intake": Approved}}
	for name, c := range map[string]struct{ phase, reason, want string }{
		"no reason":   {"intake", "", "requires a reason"},
		"not started": {"review", "r", "hasn't started"},
		"unknown":     {"bogus", "r", "unknown phase"},
	} {
		if err := machine.Reopen(&ch, c.phase, c.reason); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got %v", name, c.want, err)
		}
	}
}

func TestCloseRefusesFurtherTransitions(t *testing.T) {
	ch := Change{Name: "1-x", Status: Draft, Gates: map[string]string{"intake": Approved}}
	if err := machine.Close(&ch, ""); err == nil || !strings.Contains(err.Error(), "requires a reason") {
		t.Fatalf("err = %v", err)
	}
	if err := machine.Close(&ch, "abandoned"); err != nil {
		t.Fatal(err)
	}
	if !ch.IsClosed() || ch.Gates["intake"] != Approved {
		t.Fatalf("change = %+v", ch)
	}
	if err := machine.SetGate(&ch, "explore", Draft, ""); err == nil || !strings.Contains(err.Error(), "is closed") {
		t.Fatalf("SetGate err = %v", err)
	}
	if err := machine.Reopen(&ch, "intake", "r"); err == nil || !strings.Contains(err.Error(), "is closed") {
		t.Fatalf("Reopen err = %v", err)
	}
	if err := machine.Close(&ch, "again"); err == nil || !strings.Contains(err.Error(), "already closed") {
		t.Fatalf("Close err = %v", err)
	}
}

func TestSeedRecordsSkipsAndLogs(t *testing.T) {
	root, s := t.TempDir(), store()
	c, err := s.Seed(root, "1-x", planLoop, SeedOptions{Sources: []string{"00_intake/1.md"}, Skip: map[string]string{"explore": "no repo"}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Phase != "intake" || c.Status != Draft || c.Gates["explore"] != Skipped {
		t.Fatalf("change = %+v", c)
	}
	if _, err := os.Stat(filepath.Join(root, "specs", "1-x", ".gitkeep")); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(s.LogPath(root))
	for _, want := range []string{"1-x: created", "1-x: explore → skipped (no repo)"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("log missing %q:\n%s", want, log)
		}
	}
	loaded, err := s.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != "1-x" || !reflect.DeepEqual(loaded.Sources, []string{"00_intake/1.md"}) {
		t.Fatalf("loaded = %+v", loaded)
	}
}

func TestSeedRecordsRepos(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{Repos: []string{"a", "b"}}); err != nil {
		t.Fatal(err)
	}
	c, err := s.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Repos, []string{"a", "b"}) {
		t.Fatalf("repos = %v", c.Repos)
	}
	raw, _ := os.ReadFile(s.StatePath(root))
	if _, err := s.Seed(root, "2-y", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(s.StatePath(root))
	if strings.Count(string(after), `"repos"`) != strings.Count(string(raw), `"repos"`) {
		t.Fatalf("a change without repos wrote the key:\n%s", after)
	}
}

func TestSeedRefusesBadNameAndUnskippablePhase(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Seed(root, "../evil", planLoop, SeedOptions{}); err == nil || !strings.Contains(err.Error(), "invalid change name") {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{Skip: map[string]string{"review": "r"}}); err == nil {
		t.Fatal("skipping an unskippable phase should fail")
	}
	if _, err := os.Stat(filepath.Join(root, "specs")); err == nil {
		t.Fatal("refused seed wrote files")
	}
}

func TestStateFileShape(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.StatePath(root))
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	if string(top["schema"]) != "1" || len(top) != 2 || top["changes"] == nil {
		t.Fatalf("shape: %s", raw)
	}
	var sf stateFile
	if err := json.Unmarshal(raw, &sf); err != nil {
		t.Fatal(err)
	}
	if got := sf.Changes["1-x"].UpdatedAt; got != "2026-11-07T01:02:03.004Z" {
		t.Fatalf("updatedAt = %q", got)
	}
}

func TestReadRefusesNewerSchemaAndCorruptFile(t *testing.T) {
	root, s := t.TempDir(), store()
	if err := os.WriteFile(s.StatePath(root), []byte(`{"schema":99,"changes":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadChanges(root); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("err = %v", err)
	}
	corrupt := []byte(`{"changes":{`)
	if err := os.WriteFile(s.StatePath(root), corrupt, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err == nil {
		t.Fatal("seed must fail on corrupt state")
	}
	if got, _ := os.ReadFile(s.StatePath(root)); !bytes.Equal(got, corrupt) {
		t.Fatalf("corrupt file overwritten: %s", got)
	}
}

func TestPreflightRefuses(t *testing.T) {
	s := store()
	s.Preflight = func(string) error { return os.ErrPermission }
	if _, err := s.Load(t.TempDir()); err != os.ErrPermission {
		t.Fatalf("err = %v", err)
	}
}

func TestSwitch(t *testing.T) {
	root, s := t.TempDir(), store()
	for _, name := range []string{"nope", "", "1-../x", "1-Weird_Name"} {
		if _, err := s.Switch(root, name); err == nil || !strings.Contains(err.Error(), "unknown change") {
			t.Errorf("switch(%q) err = %v", name, err)
		}
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Seed(root, "2-y", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(s.StatePath(root))
	c, err := s.Switch(root, "1-x")
	if err != nil || c.Name != "1-x" {
		t.Fatalf("c = %+v, err = %v", c, err)
	}
	if after, _ := os.ReadFile(s.StatePath(root)); !bytes.Equal(after, before) {
		t.Fatal("switching to a recorded change rewrote STATE.json")
	}
}

func TestKnownSortsByIDAndCarriesProgress(t *testing.T) {
	root, s := t.TempDir(), store()
	for _, dir := range []string{"10-later", "2-earlier"} {
		if err := os.MkdirAll(filepath.Join(root, "specs", dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "specs", "README.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Switch(root, "10-later"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err != nil {
		t.Fatal(err)
	}
	known, err := s.Known(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(known) != 2 || known[0].Name != "2-earlier" || known[1].Name != "10-later" || known[1].Status != Approved {
		t.Fatalf("known = %+v", known)
	}
}

func TestAdvanceAndReopenRequireActiveFolder(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Advance(root, "intake", Approved, ""); err == nil || !strings.Contains(err.Error(), "no active change") {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(changeDir(root, "1-x")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err == nil || !strings.Contains(err.Error(), "no folder") {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Reopen(root, "intake", "r"); err == nil || !strings.Contains(err.Error(), "no folder") {
		t.Fatalf("err = %v", err)
	}
}

func TestAdvanceLogsNotes(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "review", Approved, "", "override: forced"); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(s.LogPath(root))
	for _, want := range []string{"1-x: review → approved", "1-x: override: forced"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("log missing %q:\n%s", want, log)
		}
	}
}

func TestCloseChangeClearsActivePointerOnlyForActive(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Seed(root, "2-y", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseChange(root, "1-x", "dropped"); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Load(root); c.Name != "2-y" {
		t.Fatalf("closing another change moved the pointer: %+v", c)
	}
	if _, err := s.CloseChange(root, "2-y", "done"); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Load(root); c.Name != "" {
		t.Fatalf("active = %+v", c)
	}
	changes, _ := s.ReadChanges(root)
	if !changes["1-x"].IsClosed() || !changes["2-y"].IsClosed() {
		t.Fatalf("changes = %+v", changes)
	}
	if _, err := s.CloseChange(root, "9-missing", "r"); err == nil || !strings.Contains(err.Error(), "unknown change") {
		t.Fatalf("err = %v", err)
	}
}

// gitRepo returns a repo with one commit, and a Store that commits.
func gitRepo(t *testing.T) (string, Store) {
	t.Helper()
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	root := t.TempDir()
	run(t, root, "init", "-q")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "add", "README.md")
	run(t, root, "commit", "-q", "-m", "init")
	s := store()
	s.Commit = true
	return root, s
}

func run(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

func TestTransitionsCommitStateAndLog(t *testing.T) {
	root, s := gitRepo(t)
	if err := os.MkdirAll(filepath.Join(root, "00_intake"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "00_intake", "1.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{Paths: []string{"00_intake/1.md"}}); err != nil {
		t.Fatal(err)
	}
	seeded := run(t, root, "show", "--name-only", "--format=%s", "HEAD")
	for _, want := range []string{"sample: 1-x: created", "STATE.json", "LOG.md", "specs/1-x/.gitkeep", "00_intake/1.md"} {
		if !strings.Contains(seeded, want) {
			t.Errorf("seed commit missing %q:\n%s", want, seeded)
		}
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, root, "log", "-1", "--format=%s")); got != "sample: 1-x: intake → approved" {
		t.Fatalf("subject = %q", got)
	}
	if _, err := s.Reopen(root, "intake", "changed"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, root, "log", "-1", "--format=%s")); got != "sample: 1-x: reopened intake (changed)" {
		t.Fatalf("subject = %q", got)
	}
	if _, err := s.CloseChange(root, "1-x", "done"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, root, "log", "-1", "--format=%s")); got != "sample: 1-x: closed (done)" {
		t.Fatalf("subject = %q", got)
	}
	if status := run(t, root, "status", "--porcelain"); status != "" {
		t.Fatalf("tree not clean:\n%s", status)
	}
}

func TestGateCommitsTheChangesFolder(t *testing.T) {
	root, s := gitRepo(t)
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(root, "specs", "1-x", "requirements.md")
	if err := os.WriteFile(spec, []byte("reqs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "notes.md")
	if err := os.WriteFile(outside, []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err != nil {
		t.Fatal(err)
	}
	files := run(t, root, "show", "--name-only", "--format=", "HEAD")
	if !strings.Contains(files, "specs/1-x/requirements.md") || strings.Contains(files, "notes.md") {
		t.Fatalf("commit has:\n%s", files)
	}
	if status := run(t, root, "status", "--porcelain"); !strings.Contains(status, "?? notes.md") {
		t.Fatalf("status = %q", status)
	}
	// A deleted document is part of the record too.
	if err := os.Remove(spec); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "explore", Draft, ""); err != nil {
		t.Fatal(err)
	}
	if files := run(t, root, "show", "--name-only", "--format=", "HEAD"); !strings.Contains(files, "specs/1-x/requirements.md") {
		t.Fatalf("deletion not committed:\n%s", files)
	}
}

func TestGateCommitsChangeDirsWhenPresent(t *testing.T) {
	root, s := gitRepo(t)
	s = withLoop(t, s, func(l *Loop) { l.ChangeDirs = []string{"research", "explore"} })
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "research", "1-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "research", "1-x", "notes.md"), []byte("n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err != nil {
		t.Fatal(err)
	}
	if files := run(t, root, "show", "--name-only", "--format=", "HEAD"); !strings.Contains(files, "research/1-x/notes.md") {
		t.Fatalf("commit has:\n%s", files)
	}
}

func TestRecordCommitsExtraPaths(t *testing.T) {
	root, s := gitRepo(t)
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ticket.md"), []byte("t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(root, []string{"first", "second"}, "ticket.md"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, root, "log", "-1", "--format=%s")); got != "sample: first" {
		t.Fatalf("subject = %q", got)
	}
	files := run(t, root, "show", "--name-only", "--format=", "HEAD")
	if !strings.Contains(files, "ticket.md") || !strings.Contains(files, "LOG.md") {
		t.Fatalf("commit has:\n%s", files)
	}
}

func TestGateOnEmptyUntrackedFolderStillCommitsState(t *testing.T) {
	root, s := gitRepo(t)
	if err := os.MkdirAll(filepath.Join(root, "specs", "1-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Switch(root, "1-x"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err != nil {
		t.Fatalf("empty folder broke the commit: %v", err)
	}
	if got := strings.TrimSpace(run(t, root, "log", "-1", "--format=%s")); got != "sample: 1-x: intake → approved" {
		t.Fatalf("subject = %q", got)
	}
}

func TestCommitLeavesOtherStagedWorkAlone(t *testing.T) {
	root, s := gitRepo(t)
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "other.md")
	if err := os.WriteFile(other, []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "add", "other.md")
	if _, err := s.Advance(root, "intake", Approved, ""); err != nil {
		t.Fatal(err)
	}
	if files := run(t, root, "show", "--name-only", "--format=", "HEAD"); strings.Contains(files, "other.md") {
		t.Fatalf("commit took staged work:\n%s", files)
	}
	if status := run(t, root, "status", "--porcelain"); !strings.Contains(status, "A  other.md") {
		t.Fatalf("staged work lost:\n%s", status)
	}
}

func TestNoCommitWhenDisabled(t *testing.T) {
	root, s := gitRepo(t)
	s.Commit = false
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, root, "log", "-1", "--format=%s")); got != "init" {
		t.Fatalf("unexpected commit: %q", got)
	}
}

func TestOutsideGitWarnsAndStillApplies(t *testing.T) {
	root, s := t.TempDir(), store()
	s.Commit = true
	warnings := &bytes.Buffer{}
	s.Warn = warnings
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), "not committed") {
		t.Fatalf("warnings = %q", warnings)
	}
	if c, err := s.Load(root); err != nil || c.Name != "1-x" {
		t.Fatalf("c = %+v, err = %v", c, err)
	}
}

func TestFailedCommitIsAnErrorButStateStands(t *testing.T) {
	root, s := gitRepo(t)
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err == nil || !strings.Contains(err.Error(), "state saved but not committed") {
		t.Fatalf("err = %v", err)
	}
	c, err := s.Load(root)
	if err != nil || c.Gates["intake"] != Approved {
		t.Fatalf("c = %+v, err = %v", c, err)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Auth Flow!": "auth-flow", "  ": "", "Refactor DB layer": "refactor-db-layer",
		// The 40-character cut lands just after a "-".
		"Bump kiso to v0.9.0 and release tomo v0.11.0": "bump-kiso-to-v0-9-0-and-release-tomo-v0"} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Slugify(strings.Repeat("x", 100)); len(got) != 40 {
		t.Errorf("slug length = %d", len(got))
	}
}

func TestOutsideGitWarningHintsAtVCSNone(t *testing.T) {
	root, s := t.TempDir(), store()
	s.Commit = true
	s.VCS = "git"
	warnings := &bytes.Buffer{}
	s.Warn = warnings
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	want := `this state change was not committed; set "vcs": "none" if this workspace is meant to be local` + "\n"
	if !strings.HasSuffix(warnings.String(), want) {
		t.Fatalf("warnings = %q", warnings)
	}
}

func TestVCSNoneInsideRepoCommitsAndStagesNothing(t *testing.T) {
	root, s := gitRepo(t)
	s.VCS = "none"
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", AwaitApproval, ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, root, "log", "-1", "--format=%s")); got != "init" {
		t.Fatalf("unexpected commit: %q", got)
	}
	if staged := strings.TrimSpace(run(t, root, "diff", "--cached", "--name-only")); staged != "" {
		t.Fatalf("staged: %q", staged)
	}
}

func TestVCSNoneSeedSkipsGitkeep(t *testing.T) {
	root, s := t.TempDir(), store()
	s.VCS = "none"
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(root, "specs", "1-x")); err != nil || !info.IsDir() {
		t.Fatalf("change folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "specs", "1-x", ".gitkeep")); !os.IsNotExist(err) {
		t.Fatalf(".gitkeep exists or err = %v", err)
	}
}

func TestInvalidVCSIsAnError(t *testing.T) {
	root, s := t.TempDir(), store()
	s.VCS = "svn"
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err == nil || !strings.Contains(err.Error(), `invalid vcs "svn"`) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "specs", "1-x")); !os.IsNotExist(err) {
		t.Fatalf("change folder created despite invalid vcs: %v", err)
	}
}

// fakeGit puts a `git` that records each call into a marker file alone on PATH,
// and returns the marker's path. The marker exists only if git was run.
func fakeGit(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake git needs /bin/sh")
	}
	bin := t.TempDir()
	marker := filepath.Join(t.TempDir(), "git-calls")
	script := "#!/bin/sh\necho \"$@\" >> '" + marker + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return marker
}

func TestVCSNoneRunsNoGitAndWarnsNothing(t *testing.T) {
	marker := fakeGit(t)
	root, s := t.TempDir(), store()
	s.Commit = true
	s.VCS = "none"
	warnings := &bytes.Buffer{}
	s.Warn = warnings
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reopen(root, "intake", "redo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseChange(root, "1-x", "done"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		calls, _ := os.ReadFile(marker)
		t.Fatalf("git was run: %q", calls)
	}
	if warnings.Len() != 0 {
		t.Fatalf("warnings = %q", warnings)
	}
	log, err := os.ReadFile(s.LogPath(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1-x: created", "intake → approved", "reopened intake (redo)", "1-x: closed (done)"} {
		if !strings.Contains(string(log), want) {
			t.Fatalf("LOG.md missing %q:\n%s", want, log)
		}
	}
	if _, err := os.Stat(s.StatePath(root)); err != nil {
		t.Fatalf("STATE.json: %v", err)
	}
}

func TestFakeGitDetectsCommits(t *testing.T) {
	marker := fakeGit(t)
	root, s := t.TempDir(), store()
	s.Commit = true
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("fake git was not called under the default vcs: %v", err)
	}
}

// AC5: every transition kind inside a repo, with extra paths, commits and stages
// nothing under vcs none.
func TestVCSNoneInsideRepoAllTransitionsLeaveGitUntouched(t *testing.T) {
	root, s := gitRepo(t)
	s.VCS = "none"
	s = withLoop(t, s, func(l *Loop) { l.ChangeDirs = []string{"00_intake"} })
	if err := os.MkdirAll(filepath.Join(root, "00_intake", "1-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "00_intake", "1-x", "n.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{Paths: []string{"00_intake/1-x/n.md"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Advance(root, "intake", Approved, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reopen(root, "intake", "redo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseChange(root, "1-x", "done"); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(root, []string{"1-x: note"}, "00_intake/1-x/n.md"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, root, "rev-list", "--count", "HEAD")); got != "1" {
		t.Fatalf("commits = %s, want 1", got)
	}
	if staged := strings.TrimSpace(run(t, root, "diff", "--cached", "--name-only")); staged != "" {
		t.Fatalf("staged: %q", staged)
	}
}

// R4/AC6 hold for an unset vcs too, since unset means git.
func TestOutsideGitWarningHintsWhenVCSUnset(t *testing.T) {
	root, s := t.TempDir(), store()
	s.Commit = true
	warnings := &bytes.Buffer{}
	s.Warn = warnings
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), `set "vcs": "none" if this workspace is meant to be local`) {
		t.Fatalf("warnings = %q", warnings)
	}
}

func TestReadRefusesAChangeWithoutALoop(t *testing.T) {
	root, s := t.TempDir(), store()
	raw := `{"schema":1,"changes":{"1-x":{"phase":"intake","status":"draft","gates":{"intake":"draft"},"sources":[]}}}`
	if err := os.WriteFile(s.StatePath(root), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(root); err == nil || !strings.Contains(err.Error(), `change "1-x" records no loop`) {
		t.Fatalf("err = %v", err)
	}
}

func TestUnknownLoop(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Seed(root, "1-x", "build", SeedOptions{}); err == nil || !strings.Contains(err.Error(), `unknown loop "build"`) {
		t.Fatalf("Seed err = %v", err)
	}
	if _, err := os.Stat(s.StatePath(root)); !os.IsNotExist(err) {
		t.Fatal("a refused seed wrote STATE.json")
	}
	if err := os.MkdirAll(changeDir(root, "1-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"schema":1,"changes":{"1-x":{"loop":"gone","phase":"intake","status":"draft","gates":{"intake":"draft"},"sources":[]}}}`
	if err := os.WriteFile(s.StatePath(root), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := workspace.WriteActive(root, "sample", "1-x"); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"Load":    func() error { _, err := s.Load(root); return err },
		"Known":   func() error { _, err := s.Known(root); return err },
		"Advance": func() error { _, err := s.Advance(root, "intake", Approved, ""); return err },
	} {
		if err := call(); err == nil || !strings.Contains(err.Error(), `change "1-x" records unknown loop "gone"`) {
			t.Errorf("%s err = %v", name, err)
		}
	}
	if got, _ := os.ReadFile(s.StatePath(root)); string(got) != raw {
		t.Fatal("a refused file was rewritten")
	}
	// A change built in memory with an unknown loop is still refused.
	if _, err := s.ChangeDir(root, Change{Name: "1-x", Loop: "gone"}); err == nil || !strings.Contains(err.Error(), `unknown loop "gone" for change "1-x"`) {
		t.Errorf("ChangeDir err = %v", err)
	}
	if _, err := s.NextID(root, "gone"); err == nil {
		t.Fatal("NextID accepted an unknown loop")
	}
}

func TestLoadRefusesLegacyWorkspaces(t *testing.T) {
	for _, tool := range []string{"zumen", "tomo"} {
		t.Run(tool, func(t *testing.T) {
			root, s := t.TempDir(), store()
			if err := os.Mkdir(filepath.Join(root, "."+tool), 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Load(root); err == nil || !strings.Contains(err.Error(), "a "+tool+" workspace") {
				t.Fatalf("Load err = %v", err)
			}
			if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err == nil {
				t.Fatal("Seed ran in a legacy workspace")
			}
			if _, err := os.Stat(s.StatePath(root)); !os.IsNotExist(err) {
				t.Fatal("STATE.json written in a legacy workspace")
			}
		})
	}
}

func TestPreflightRunsAfterTheLegacyCheck(t *testing.T) {
	root, s := t.TempDir(), store()
	calls := 0
	s.Preflight = func(string) error { calls++; return nil }
	if _, err := s.Load(root); err != nil || calls != 1 {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
	if err := os.Mkdir(filepath.Join(root, ".tomo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(root); err == nil || calls != 1 {
		t.Fatalf("calls = %d, err = %v; the legacy check must refuse before Preflight", calls, err)
	}
}

// A loop without a Dir has no folders to find, so an unrecorded name can't be
// switched to: there'd be no loop to record it in.
func TestSwitchNeedsARecordOutsideADir(t *testing.T) {
	root, s := t.TempDir(), store()
	s.Loops["flat"] = Loop{Machine: machine, Name: regexp.MustCompile(`^[A-Z]-\d{4}$`), Folder: func(c Change) (string, error) {
		return filepath.Join("flat", c.Name), nil
	}}
	if err := os.MkdirAll(filepath.Join(root, "flat", "S-0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Switch(root, "S-0001"); err == nil || !strings.Contains(err.Error(), "unknown change") {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Seed(root, "S-0002", "flat", SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Switch(root, "S-0002"); err != nil {
		t.Fatalf("switching to a recorded change: %v", err)
	}
	if _, err := s.NextID(root, "flat"); err == nil || !strings.Contains(err.Error(), "no numbered changes") {
		t.Fatalf("NextID err = %v", err)
	}
}

func TestSeedRecordsTheLoop(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.StatePath(root))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"loop": "plan"`) {
		t.Fatalf("STATE.json:\n%s", raw)
	}
}

func TestFolderMustStayInsideTheWorkspace(t *testing.T) {
	root, s := t.TempDir(), store()
	s.Loops["bad"] = Loop{Machine: machine, Name: regexp.MustCompile(`^x$`), Folder: func(Change) (string, error) {
		return "../escape", nil
	}}
	if _, err := s.Seed(root, "x", "bad", SeedOptions{}); err == nil || !strings.Contains(err.Error(), "outside the workspace") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "escape")); !os.IsNotExist(err) {
		t.Fatal("a folder was created outside the workspace")
	}
}

// R3, AC4: one Log call adds one LOG.md line, even when the text has line breaks.
func TestLogFoldsLineBreaks(t *testing.T) {
	root, s := t.TempDir(), store()
	if err := s.Log(root, "a\nb\r\nc"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(s.LogPath(root))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) != 1 || !strings.HasSuffix(lines[0], "a b c") {
		t.Fatalf("log = %q", lines)
	}
}

// R3, AC4: a multiline first line gives a one-line commit subject.
func TestRecordFoldsCommitSubject(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root, s := gitRepo(t)
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(root, []string{"1-x: note a\nb", "second"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(run(t, root, "log", "-1", "--format=%s")); got != "sample: 1-x: note a b" {
		t.Fatalf("subject = %q", got)
	}
	files := run(t, root, "show", "--name-only", "--format=", "HEAD")
	// STATE.json is unchanged by Record, so only LOG.md has something to commit.
	if !strings.Contains(files, "LOG.md") {
		t.Errorf("commit missing LOG.md:\n%s", files)
	}
}

func TestSeedLogsNotes(t *testing.T) {
	root, s := t.TempDir(), store()
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{Notes: []string{"override: a", "override: b"}}); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(s.LogPath(root))
	created := strings.Index(string(log), "1-x: created")
	a, b := strings.Index(string(log), "1-x: override: a"), strings.Index(string(log), "1-x: override: b")
	if created < 0 || a < created || b < a {
		t.Fatalf("log:\n%s", log)
	}
}

// Extra goes in the seed commit, except what git ignores.
func TestSeedCommitsExtraUnlessIgnored(t *testing.T) {
	root, s := gitRepo(t)
	for rel, body := range map[string]string{".gitignore": "skip.md\n", "keep.md": "k", "skip.md": "s", "mine.md": "m"} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{Extra: []string{"keep.md", "skip.md"}}); err != nil {
		t.Fatal(err)
	}
	files := run(t, root, "show", "--name-only", "--format=", "HEAD")
	if !strings.Contains(files, "keep.md\n") || strings.Contains(files, "skip.md") || strings.Contains(files, "mine.md") {
		t.Fatalf("seed commit:\n%s", files)
	}
}

// `git add` fails on a tracked file in an ignored folder, so it is left out too.
// A tracked file an ignore rule names is added as usual.
func TestSeedExtraWithTrackedIgnoredFiles(t *testing.T) {
	root, s := gitRepo(t)
	write := func(body string) {
		t.Helper()
		for _, rel := range []string{"top.md", "dir/in.md"} {
			if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("one")
	run(t, root, "add", "top.md", "dir")
	run(t, root, "commit", "-q", "-m", "tracked")
	write("two")
	if err := os.WriteFile(filepath.Join(root, ".git", "info", "exclude"), []byte("top.md\ndir/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{Extra: []string{"top.md", "dir/in.md", "dir"}}); err != nil {
		t.Fatal(err)
	}
	files := run(t, root, "show", "--name-only", "--format=", "HEAD")
	if !strings.Contains(files, "top.md\n") || strings.Contains(files, "dir/in.md") {
		t.Fatalf("seed commit:\n%s", files)
	}
}

// What git prints on stderr, such as a warning, isn't a change. GIT_TRACE makes
// every git command print there, on every platform. A failure still reports it.
func TestUncommittedReadsOnlyStdout(t *testing.T) {
	root, s := gitRepo(t)
	t.Setenv("GIT_TRACE", "1")
	if got, err := s.Uncommitted(root, "README.md"); got || err != nil {
		t.Errorf("a clean file = %v, %v; want false", got, err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Uncommitted(root, "README.md"); !got || err != nil {
		t.Errorf("a changed file = %v, %v; want true", got, err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Uncommitted(root, "README.md"); err == nil || !strings.Contains(err.Error(), "index file") {
		t.Errorf("err = %v, want git's stderr", err)
	}
}

func TestUncommitted(t *testing.T) {
	root, s := gitRepo(t)
	write := func(rel, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step, rel string, want bool) {
		t.Helper()
		got, err := s.Uncommitted(root, rel)
		if err != nil || got != want {
			t.Errorf("%s: Uncommitted(%q) = %v, %v; want %v", step, rel, got, err, want)
		}
	}
	check("clean", "README.md", false)
	check("missing", "new.md", false)
	write("new.md", "n")
	check("untracked", "new.md", true)
	run(t, root, "config", "status.showUntrackedFiles", "no")
	check("untracked, hidden from status", "new.md", true)
	write("README.md", "changed\n")
	check("unstaged", "README.md", true)
	run(t, root, "add", "README.md")
	check("staged", "README.md", true)
	run(t, root, "rm", "-qf", "README.md")
	check("deleted", "README.md", true)
	write(".gitignore", "ignored.md\n")
	write("ignored.md", "i")
	check("ignored", "ignored.md", false)

	off := s
	off.Commit = false
	if got, err := off.Uncommitted(root, "new.md"); got || err != nil {
		t.Errorf("a store that doesn't commit = %v, %v", got, err)
	}
	if got, err := s.Uncommitted(t.TempDir(), "new.md"); got || err != nil {
		t.Errorf("outside a git repo = %v, %v", got, err)
	}
	// A git failure inside a repo is an error.
	write(".git/index", "not an index")
	if _, err := s.Uncommitted(root, "new.md"); err == nil {
		t.Error("a corrupt index gave no error")
	}
}

// Saved runs once the change is saved, and what it writes is in the seed commit.
func TestSeedRunsSavedBeforeTheCommit(t *testing.T) {
	root, s := gitRepo(t)
	saved := func() {
		if changes, err := s.ReadChanges(root); err != nil || changes["1-x"].Name != "1-x" {
			t.Errorf("the change wasn't saved yet: %v, %v", changes, err)
		}
		if err := os.WriteFile(filepath.Join(root, "late.md"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{Extra: []string{"late.md"}, Saved: saved}); err != nil {
		t.Fatal(err)
	}
	if files := run(t, root, "show", "--name-only", "--format=", "HEAD"); !strings.Contains(files, "late.md\n") {
		t.Fatalf("seed commit:\n%s", files)
	}
}
