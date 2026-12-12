package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/env/envtest"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/state"
)

// realGit skips unless git is on PATH, and isolates it from the developer's
// global and system config (ported from tomo).
func realGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
}

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// shipRoot is a local workspace with repo api registered at a real git checkout,
// which it returns too.
func shipRoot(t *testing.T) (root, checkout string) {
	t.Helper()
	realGit(t)
	root = rootOnly(t)
	checkout = t.TempDir()
	gitCmd(t, checkout, "init", "-q")
	if code := repoCmd(root, "add", "api", "https://github.com/org/api", "--path", checkout); code != 0 {
		t.Fatal("repo add")
	}
	return root, checkout
}

// Ported from tomo TestCommitOnlyTakesWhatIsStaged: the repo is the active
// build's, not a workspace target.
func TestCommitOnlyTakesWhatIsStaged(t *testing.T) {
	root, checkout := shipRoot(t)
	if code, stderr := captureStderr(t, func() int { return runCommit(root, []string{"-m", "x"}) }); code != 1 || !strings.Contains(stderr, "need an active build") {
		t.Fatalf("no build = %d: %s", code, stderr)
	}
	seedBuild(t, root, "N-0001", "api")
	for _, f := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(checkout, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code := runCommit(root, []string{"-m", "feat: a"}); code != 1 {
		t.Fatalf("nothing staged = %d, want 1", code)
	}
	gitCmd(t, checkout, "add", "a.txt")
	if code := runCommit(root, []string{"-m", "feat: a"}); code != 0 {
		t.Fatalf("commit = %d", code)
	}
	if files := gitCmd(t, checkout, "show", "--name-only", "--format=", "HEAD"); strings.TrimSpace(files) != "a.txt" {
		t.Fatalf("commit took = %q", files)
	}
	if status := gitCmd(t, checkout, "status", "--porcelain"); !strings.Contains(status, "?? b.txt") {
		t.Fatalf("status = %q", status)
	}
}

// call is one recorded command.
type call struct {
	dir, name string
	args      []string
}

// recorder is an env.Process that answers the probes RepoDir and PRArgs make
// (rev-parse, the current branch) with branch, and records attached runs.
type recorder struct {
	branch string
	calls  *[]call
}

func (r recorder) Output(c env.Cmd) (env.Output, error) {
	if len(c.Args) > 0 && c.Args[0] == "rev-parse" {
		return env.Output{Stdout: []byte("true\n")}, nil
	}
	return env.Output{Stdout: []byte(r.branch + "\n")}, nil
}

func (r recorder) RunAttached(c env.Cmd) (int, error) {
	*r.calls = append(*r.calls, call{c.Dir, c.Program, c.Args})
	return 0, nil
}

// attachedRecorder keeps the real probes and records attached runs.
type attachedRecorder struct {
	env.Process
	calls *[]call
}

func (r attachedRecorder) RunAttached(c env.Cmd) (int, error) {
	*r.calls = append(*r.calls, call{c.Dir, c.Program, c.Args})
	return 0, nil
}

// swapEnv puts e in cli.Env for the test.
func swapEnv(t *testing.T, e env.Env) {
	t.Helper()
	old := Env
	Env = e
	t.Cleanup(func() { Env = old })
}

// record swaps in a recorder for the test and returns what it ran attached.
func record(t *testing.T, branch string) *[]call {
	t.Helper()
	e := Env
	var calls []call
	e.Process = recorder{branch, &calls}
	swapEnv(t, e)
	return &calls
}

// AC8 / spec R31: pr runs gh in the build's repo, titled and linked to the ticket.
func TestPROpensFromTheBuildsRepo(t *testing.T) {
	root, checkout := shipRoot(t)
	tk, err := ticket.Parse([]byte("---\nschema: 1\nid: X-1234\ntype: task\ntitle: Fix login\nrepo: api\nlabels: []\nstatus: draft\nexternal:\n  github: org/api#1234\n---\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "build", "tickets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "build", "tickets", "X-1234.md"), tk.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runBuild(root, []string{"new", "X-1234"}); code != 0 {
		t.Fatal("build new")
	}
	if _, out := captureStdout(t, func() int { return runStatus(root, nil) }); !strings.Contains(out, "branch:   x-1234-fix-login") {
		t.Fatalf("status doesn't suggest the branch:\n%s", out)
	}
	e, proc := envtest.New(t)
	swapEnv(t, e)
	proc.Reply(env.Output{Stdout: []byte("true\n")})             // git rev-parse
	proc.Reply(env.Output{Stdout: []byte("x-1234-fix-login\n")}) // git branch --show-current
	proc.Reply(env.Output{})                                     // gh pr create
	if code := runPR(root, nil); code != 0 {
		t.Fatalf("pr = %d", code)
	}
	if len(proc.Calls) != 3 || !reflect.DeepEqual(proc.Attached, []int{2}) {
		t.Fatalf("calls = %+v, attached = %v", proc.Calls, proc.Attached)
	}
	wantProbes := []env.Cmd{
		{Program: "git", Args: []string{"rev-parse", "--is-inside-work-tree"}, Dir: checkout},
		{Program: "git", Args: []string{"branch", "--show-current"}, Dir: checkout},
	}
	if !reflect.DeepEqual(proc.Calls[:2], wantProbes) {
		t.Fatalf("probes = %+v", proc.Calls[:2])
	}
	c := proc.Calls[2]
	joined := strings.Join(c.Args, " ")
	if c.Dir != checkout || c.Program != "gh" || !strings.HasPrefix(joined, "pr create") || !strings.Contains(joined, "--title [X-1234] Fix login") {
		t.Fatalf("call = %+v", c)
	}
	if !strings.Contains(joined, "Implements X-1234: Fix login") || !strings.Contains(joined, "**github:** org/api#1234") {
		t.Fatalf("body doesn't link the ticket and its external item: %s", joined)
	}
}

// AC5: commit records every git call in order, the probes captured and the
// commit attached, all in the build's repo.
func TestCommitRunsGitThroughTheEnv(t *testing.T) {
	root, checkout := shipRoot(t)
	seedBuild(t, root, "N-0001", "api")
	revParse := env.Cmd{Program: "git", Args: []string{"rev-parse", "--is-inside-work-tree"}, Dir: checkout}
	staged := env.Cmd{Program: "git", Args: []string{"diff", "--cached", "--quiet"}, Dir: checkout}

	e, proc := envtest.New(t)
	swapEnv(t, e)
	proc.Reply(env.Output{Stdout: []byte("true\n")})
	proc.Reply(env.Output{Code: 1}) // something is staged
	proc.Reply(env.Output{})
	if code := runCommit(root, []string{"-m", "feat: a"}); code != 0 {
		t.Fatalf("commit = %d", code)
	}
	want := []env.Cmd{revParse, staged, {Program: "git", Args: []string{"commit", "-m", "feat: a"}, Dir: checkout}}
	if !reflect.DeepEqual(proc.Calls, want) || !reflect.DeepEqual(proc.Attached, []int{2}) {
		t.Fatalf("calls = %+v, attached = %v", proc.Calls, proc.Attached)
	}

	e, proc = envtest.New(t)
	swapEnv(t, e)
	proc.Reply(env.Output{Stdout: []byte("true\n")})
	proc.Reply(env.Output{Code: 0}) // nothing staged
	code, stderr := captureStderr(t, func() int { return runCommit(root, []string{"-m", "x"}) })
	if code != 1 || !strings.Contains(stderr, "nothing staged") {
		t.Fatalf("commit = %d: %s", code, stderr)
	}
	if !reflect.DeepEqual(proc.Calls, []env.Cmd{revParse, staged}) || len(proc.Attached) != 0 {
		t.Fatalf("calls = %+v, attached = %v", proc.Calls, proc.Attached)
	}
}

// A planned ticket's PR links its plan change folder.
func TestPRLinksThePlanFolder(t *testing.T) {
	if got := planFolder(state.State{Sources: []string{"plan/specs/7-gateway/tickets/S-0036.md"}}); got != "plan/specs/7-gateway" {
		t.Fatalf("planFolder = %q", got)
	}
	if got := planFolder(state.State{Sources: []string{"build/tickets/N-0001.md"}}); got != "" {
		t.Fatalf("planFolder for an inbox ticket = %q", got)
	}
}

// AC13: with a plan change active, commit and pr refuse and run nothing.
func TestCommitAndPRNeedABuild(t *testing.T) {
	root := workspace(t)
	calls := record(t, "main")
	for name, run := range map[string]func() int{
		"commit": func() int { return runCommit(root, []string{"-m", "x"}) },
		"pr":     func() int { return runPR(root, nil) },
	} {
		if code, stderr := captureStderr(t, run); code != 1 || !strings.Contains(stderr, "commit and pr need an active build") {
			t.Errorf("%s = %d: %s", name, code, stderr)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("ran %+v", *calls)
	}
}

// D8: a build whose repo path isn't a git checkout runs nothing.
func TestPRRefusesARepoPathThatIsNotACheckout(t *testing.T) {
	realGit(t)
	root := rootOnly(t)
	if code := repoCmd(root, "add", "api", "https://github.com/org/api", "--path", t.TempDir()); code != 0 {
		t.Fatal("repo add")
	}
	seedBuild(t, root, "N-0001", "api")
	var calls []call
	e := Env
	e.Process = attachedRecorder{e.Process, &calls}
	swapEnv(t, e)
	if code, stderr := captureStderr(t, func() int { return runPR(root, nil) }); code != 1 || !strings.Contains(stderr, "isn't a git checkout") {
		t.Fatalf("pr = %d: %s", code, stderr)
	}
	if len(calls) != 0 {
		t.Fatal("gh ran outside a checkout")
	}
}

// repo doctor and doctor --clone run git through Env.Process.
func TestRepoDoctorRunsGitThroughTheEnv(t *testing.T) {
	root := rootOnly(t)
	checkout := t.TempDir()
	if code := repoCmd(root, "add", "api", "https://github.com/org/api", "--path", checkout); code != 0 {
		t.Fatal("repo add")
	}
	e, proc := envtest.New(t)
	swapEnv(t, e)
	proc.Reply(env.Output{Stdout: []byte("https://github.com/org/api.git\n")})
	if code := repoCmd(root, "doctor"); code != 0 {
		t.Fatalf("doctor = %d", code)
	}
	want := env.Cmd{Program: "git", Args: []string{"remote", "get-url", "origin"}, Dir: checkout}
	if len(proc.Calls) != 1 || !reflect.DeepEqual(proc.Calls[0], want) {
		t.Fatalf("calls = %+v", proc.Calls)
	}

	dest := filepath.Join(t.TempDir(), "web")
	if code := repoCmd(root, "add", "web", "https://github.com/org/web", "--path", dest); code != 0 {
		t.Fatal("repo add web")
	}
	proc.Reply(env.Output{})                                                   // git clone
	proc.Reply(env.Output{Stdout: []byte("https://github.com/org/api.git\n")}) // doctor, api
	proc.Reply(env.Output{Stdout: []byte("https://github.com/org/web.git\n")}) // doctor, web
	repoCmd(root, "doctor", "--clone")
	clone := env.Cmd{Program: "git", Args: []string{"clone", "--quiet", "--", "https://github.com/org/web", dest}}
	if len(proc.Calls) < 2 || !reflect.DeepEqual(proc.Calls[1], clone) {
		t.Fatalf("calls = %+v", proc.Calls)
	}
}
