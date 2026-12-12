package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env/envtest"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/core/views"
)

// run is `daiku repo <args>` in root, with what it printed.
func run(t *testing.T, root string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	code, stderr = captureStderr(t, func() int {
		var c int
		c, stdout = captureStdout(t, func() int {
			c := runRepo(root, args)
			Flush()
			return c
		})
		return c
	})
	return code, stdout, stderr
}

// remoteRepo returns a local repo with one commit, usable as a remote.
func remoteRepo(t *testing.T) string {
	t.Helper()
	realGit(t)
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func TestAddSplitsCommittedAndLocal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("S-0041: Windows path quoting differs")
	}
	root := t.TempDir()
	code, _, errOut := run(t, root, "add", "actions", "git@github.com:org/actions.git", "--path", "/work/actions", "--branch", "trunk")
	if code != 0 {
		t.Fatalf("code = %d: %s", code, errOut)
	}
	committed, err := os.ReadFile(filepath.Join(root, "REPOS.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(committed), "/work/actions") {
		t.Fatalf("REPOS.json holds a local path:\n%s", committed)
	}
	var file struct {
		Repos map[string]repos.Repo `json:"repos"`
	}
	if err := json.Unmarshal(committed, &file); err != nil {
		t.Fatal(err)
	}
	if got := file.Repos["actions"]; got != (repos.Repo{Remote: "git@github.com:org/actions.git", DefaultBranch: "trunk"}) {
		t.Fatalf("repo = %+v", got)
	}
	local, err := os.ReadFile(filepath.Join(root, ".daiku", "paths.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(local), "/work/actions") {
		t.Fatalf("paths.json = %s", local)
	}
	r, err := repos.Load(root, "daiku")
	if err != nil {
		t.Fatal(err)
	}
	if p, err := r.Resolve("actions", Env.Dirs); err != nil || p != "/work/actions" {
		t.Fatalf("Resolve = %q, %v", p, err)
	}
}

func TestAddRefusals(t *testing.T) {
	root := t.TempDir()
	if code, _, _ := run(t, root, "add", "good", "https://github.com/org/good"); code != 0 {
		t.Fatal("first add failed")
	}
	r, _ := repos.Load(root, "daiku")
	if r.Repos["good"].DefaultBranch != repos.DefaultBranch {
		t.Fatalf("branch = %q", r.Repos["good"].DefaultBranch)
	}
	for name, c := range map[string]struct{ repo, remote, want string }{
		"duplicate":  {"good", "https://github.com/org/x", "already registered"},
		"traversal":  {"../x", "https://github.com/org/x", "invalid repo name"},
		"separator":  {"a/b", "https://github.com/org/x", "invalid repo name"},
		"helper":     {"ext", "ext::sh -c x", "remote helpers"},
		"token":      {"tok", "https://x-access-token:secret@github.com/org/x", "credentials"},
		"bare token": {"tok", "https://secret@github.com/org/x", "credentials"},
	} {
		code, _, errOut := run(t, root, "add", c.repo, c.remote)
		if code != 1 || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: code = %d, err = %q", name, code, errOut)
		}
	}
}

func TestLoadRefusesCorruptFilesAndLeavesThem(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "REPOS.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := run(t, root, "add", "x", "https://github.com/org/x")
	if code != 1 || !strings.Contains(errOut, "cannot parse") {
		t.Fatalf("code = %d, err = %q", code, errOut)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "REPOS.json")); string(got) != "{" {
		t.Fatalf("overwritten: %s", got)
	}
}

func TestDoctorCloneFetchesMissingRepos(t *testing.T) {
	root := t.TempDir()
	origin := remoteRepo(t)
	into := t.TempDir()
	mapped := filepath.Join(into, "elsewhere", "mapped")
	r, _ := repos.Load(root, "daiku")
	for _, name := range []string{"mapped", "unmapped"} {
		if err := r.Add(name, origin, ""); err != nil {
			t.Fatal(err)
		}
	}
	r.Paths["mapped"] = mapped
	if err := r.Save(); err != nil {
		t.Fatal(err)
	}

	// Without --into the unmapped repo stays a problem, and the mapped one clones.
	code, _, errOut := run(t, root, "doctor", "--clone")
	if code != 1 || !strings.Contains(errOut, "pass --into") {
		t.Fatalf("code = %d, err = %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(mapped, "README.md")); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := run(t, root, "doctor", "--clone", "--into", into)
	if code != 0 || !strings.Contains(out, "2 repos ok") {
		t.Fatalf("code = %d, out = %q, err = %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(into, "unmapped", "README.md")); err != nil {
		t.Fatal(err)
	}
	r, _ = repos.Load(root, "daiku")
	if p, _ := r.Resolve("unmapped", Env.Dirs); p != filepath.Join(into, "unmapped") {
		t.Fatalf("path not recorded: %q", p)
	}
}

// A refused clone must not leave doctor believing the repo has a path.
func TestFailedCloneRecordsNoPath(t *testing.T) {
	root := t.TempDir()
	origin := remoteRepo(t)
	into := t.TempDir()
	if err := os.MkdirAll(filepath.Join(into, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, filepath.Join(into, "x"), "clone", "-q", origin, ".")
	if code, _, _ := run(t, root, "add", "x", origin); code != 0 {
		t.Fatal("add failed")
	}
	code, out, errOut := run(t, root, "doctor", "--clone", "--into", into)
	if code != 1 || !strings.Contains(errOut, "already exists") || !strings.Contains(out, "x: no local path") {
		t.Fatalf("code = %d, out = %q, err = %q", code, out, errOut)
	}
	r, _ := repos.Load(root, "daiku")
	if _, ok := r.Paths["x"]; ok {
		t.Fatalf("paths = %+v", r.Paths)
	}
}

func TestEnvFlagsForNoRepos(t *testing.T) {
	if f, err := views.EnvFlagsFor(t.TempDir(), Env, nil); err != nil || f.Flags != "" {
		t.Fatalf("flags = %q, err = %v", f.Flags, err)
	}
}

func TestListAndUsage(t *testing.T) {
	root := t.TempDir()
	if code, _, _ := run(t, root, "add", "x", "https://github.com/org/x"); code != 0 {
		t.Fatal("add failed")
	}
	_, out, _ := run(t, root, "list")
	if !strings.Contains(out, "x  https://github.com/org/x  main  (no local path)") {
		t.Fatalf("list = %q", out)
	}
	if code, _, errOut := run(t, root, "bogus"); code != 1 || !strings.Contains(errOut, "daiku repo add") {
		t.Fatalf("code = %d, err = %q", code, errOut)
	}
}

func TestRepoListFieldsMaskingAndArchivedSuffix(t *testing.T) {
	root := t.TempDir()
	body := `{"repos":{"a":{"remote":"https://tok@h/x","defaultBranch":"ma\nin"},` +
		`"b":{"remote":"ssh://u:p@h/y","defaultBranch":"main","archived":true},` +
		`"c":{"remote":"git@h:o/z.git","defaultBranch":"main","archived":true,"archivedReason":"old\u0001"}}}`
	if err := os.WriteFile(filepath.Join(root, "REPOS.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, root, "list")
	want := "a  https://***@h/x  ma\\nin  (no local path)\n" +
		"b  ssh://***@h/y  main  (no local path)  (archived)\n" +
		"c  git@h:o/z.git  main  (no local path)  (archived: old\\x01)\n"
	if code != 0 || out != want {
		t.Fatalf("code = %d, out:\n%q\nwant:\n%q", code, out, want)
	}
}

func TestRepoArchiveAndUnarchiveVerbs(t *testing.T) {
	root := t.TempDir()
	if code, _, _ := run(t, root, "add", "api", "https://github.com/org/api"); code != 0 {
		t.Fatal("add")
	}
	code, out, _ := run(t, root, "archive", "api", "--reason", "old\nrepo")
	if code != 0 || out != "api: archived\n" {
		t.Fatalf("archive = %d %q", code, out)
	}
	if _, out, _ := run(t, root, "list"); !strings.Contains(out, "  (archived: old repo)") {
		t.Fatalf("list = %q", out)
	}
	if code, _, errOut := run(t, root, "archive", "api"); code != 1 || errOut != "daiku: repo \"api\" is already archived\n" {
		t.Fatalf("again = %d %q", code, errOut)
	}
	// The archived repo is not counted by doctor.
	if code, out, _ := run(t, root, "doctor"); code != 0 || out != "0 repos ok\n" {
		t.Fatalf("doctor = %d %q", code, out)
	}
	for _, args := range [][]string{{"archive"}, {"archive", "a", "b"}, {"archive", "--bogus"}, {"unarchive"}, {"unarchive", "--x"}, {"unarchive", "a", "b"}} {
		if code, _, errOut := run(t, root, args...); code != 1 || !strings.HasPrefix(errOut, "usage:\n") {
			t.Errorf("%v = %d %q", args, code, errOut)
		}
	}
	code, out, _ = run(t, root, "unarchive", "api")
	if code != 0 || out != "api: unarchived\n" {
		t.Fatalf("unarchive = %d %q", code, out)
	}
	if code, _, errOut := run(t, root, "unarchive", "api"); code != 1 || errOut != "daiku: repo \"api\" isn't archived\n" {
		t.Fatalf("again = %d %q", code, errOut)
	}
}

func TestRepoDoctorCloneSkipsArchived(t *testing.T) {
	root := t.TempDir()
	e, proc := envtest.New(t)
	swapEnv(t, e)
	run(t, root, "add", "old", "https://github.com/org/old", "--path", filepath.Join(t.TempDir(), "old"))
	run(t, root, "archive", "old")
	if code, out, _ := run(t, root, "doctor", "--clone"); code != 0 || out != "0 repos ok\n" {
		t.Fatalf("doctor = %d %q", code, out)
	}
	if len(proc.Calls) != 0 {
		t.Fatalf("ran %+v", proc.Calls)
	}
}

const archivedApi = "daiku: repo \"api\" is archived; run `daiku repo unarchive api` to work on it\n"

// build new refuses an archived repo before it creates anything.
func TestBuildNewRefusesAnArchivedRepo(t *testing.T) {
	root := inboxRoot(t)
	if code, _, _ := run(t, root, "archive", "api"); code != 0 {
		t.Fatal("archive")
	}
	code, stderr := captureStderr(t, func() int { return runBuild(root, []string{"new", "1"}) })
	if code != 1 || stderr != archivedApi {
		t.Fatalf("build new = %d %q", code, stderr)
	}
	if isDir(filepath.Join(root, "build", "api")) || isDir(filepath.Join(root, "build", "01_design")) {
		t.Error("build new created the room or change")
	}
}

// change new --repo and idea promote --repo (shared newChange) refuse it too.
func TestChangeNewRefusesAnArchivedRepo(t *testing.T) {
	root := buildRoot(t)
	run(t, root, "archive", "api")
	for _, args := range [][]string{{"api"}, {"web", "api"}} {
		var flags []string
		for _, a := range args {
			flags = append(flags, "--repo", a)
		}
		code, stderr := captureStderr(t, func() int { return runChange(root, append([]string{"new", "Work"}, flags...)) })
		if code != 1 || stderr != archivedApi {
			t.Errorf("change new %v = %d %q", args, code, stderr)
		}
	}
	if isDir(filepath.Join(root, "plan")) {
		t.Error("change new created plan/")
	}
	if code, _ := captureStderr(t, func() int { return runChange(root, []string{"new", "Work", "--repo", "web"}) }); code != 0 {
		t.Fatalf("live repo refused: %d", code)
	}
}

// Status, switch and change close keep working on a build whose repo was archived.
func TestExistingBuildSurvivesArchivingItsRepo(t *testing.T) {
	root := buildRoot(t)
	seedBuild(t, root, "N-0001", "api")
	run(t, root, "archive", "api", "--reason", "retired")
	if code, _ := captureStdout(t, func() int { return runStatus(root, nil) }); code != 0 {
		t.Fatalf("status = %d", code)
	}
	if code, _ := captureStdout(t, func() int { return runSwitch(root, []string{"N-0001"}) }); code != 0 {
		t.Fatalf("switch = %d", code)
	}
	if code, stderr := captureStderr(t, func() int {
		c, _ := captureStdout(t, func() int { return runChangeClose(root, []string{"N-0001", "--reason", "done"}) })
		return c
	}); code != 0 {
		t.Fatalf("change close = %d: %s", code, stderr)
	}
}
