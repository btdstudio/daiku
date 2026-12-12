package repos

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/env/envtest"
)

// realProc runs programs for real, as the CLI's process does.
type realProc struct{}

func (realProc) Output(c env.Cmd) (env.Output, error) {
	cmd := exec.Command(c.Program, c.Args...)
	cmd.Dir = c.Dir
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return env.Output{Code: exit.ExitCode(), Stdout: out.Bytes(), Stderr: errOut.Bytes()}, nil
	}
	return env.Output{Stdout: out.Bytes(), Stderr: errOut.Bytes()}, err
}

func (realProc) RunAttached(c env.Cmd) (int, error) {
	o, err := realProc{}.Output(c)
	return o.Code, err
}

func realEnv() env.Env {
	home, _ := os.UserHomeDir()
	return env.Env{Process: realProc{}, Dirs: env.Dirs{Home: home}}
}

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	root := args[0]
	var out, errOut bytes.Buffer
	code := Run(root, "sample", args[1:], &out, &errOut, realEnv())
	return code, out.String(), errOut.String()
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// remoteRepo returns a local repo with one commit, usable as a remote.
func remoteRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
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
		Repos map[string]Repo `json:"repos"`
	}
	if err := json.Unmarshal(committed, &file); err != nil {
		t.Fatal(err)
	}
	if got := file.Repos["actions"]; got != (Repo{Remote: "git@github.com:org/actions.git", DefaultBranch: "trunk"}) {
		t.Fatalf("repo = %+v", got)
	}
	local, err := os.ReadFile(filepath.Join(root, ".sample", "paths.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(local), "/work/actions") {
		t.Fatalf("paths.json = %s", local)
	}
	r, err := Load(root, "sample")
	if err != nil {
		t.Fatal(err)
	}
	if p, err := r.Resolve("actions", env.Dirs{}); err != nil || p != "/work/actions" {
		t.Fatalf("Resolve = %q, %v", p, err)
	}
}

func TestAddRefusals(t *testing.T) {
	root := t.TempDir()
	if code, _, _ := run(t, root, "add", "good", "https://github.com/org/good"); code != 0 {
		t.Fatal("first add failed")
	}
	r, _ := Load(root, "sample")
	if r.Repos["good"].DefaultBranch != DefaultBranch {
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

func TestCheckRemoteRefusesLeadingDash(t *testing.T) {
	if err := checkRemote("sample", "-oProxyCommand=x"); err == nil {
		t.Fatal("want refusal")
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

func TestSetPathMakesAbsoluteButKeepsTilde(t *testing.T) {
	root := t.TempDir()
	r, _ := Load(root, "sample")
	if err := r.Add("x", "https://github.com/org/x", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.SetPath("x", "~/code/x"); err != nil {
		t.Fatal(err)
	}
	if r.Paths["x"] != "~/code/x" {
		t.Fatalf("path = %q", r.Paths["x"])
	}
	home, _ := os.UserHomeDir()
	if p, _ := r.Resolve("x", env.Dirs{Home: home}); p != filepath.Join(home, "code", "x") {
		t.Fatalf("Resolve = %q", p)
	}
	if err := r.SetPath("x", "relative/x"); err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(r.Paths["x"]) {
		t.Fatalf("path = %q", r.Paths["x"])
	}
	if err := r.SetPath("nope", "/x"); err == nil || !strings.Contains(err.Error(), "unknown repo") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveErrors(t *testing.T) {
	r, _ := Load(t.TempDir(), "sample")
	if err := r.Add("x", "https://github.com/org/x", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Resolve("x", env.Dirs{}); err == nil || !strings.Contains(err.Error(), "no local path") {
		t.Fatalf("err = %v", err)
	}
	if _, err := r.Resolve("nope", env.Dirs{}); err == nil || !strings.Contains(err.Error(), "unknown repo") {
		t.Fatalf("err = %v", err)
	}
}

func TestNormalizeRemote(t *testing.T) {
	want := "github.com/org/x"
	for _, in := range []string{
		"git@github.com:org/x.git",
		"git@github.com:org/x",
		"https://github.com/org/x",
		"https://github.com/org/x.git",
		"https://GitHub.com/org/x/",
		"ssh://git@github.com/org/x.git",
	} {
		if got := normalizeRemote(in); got != want {
			t.Errorf("normalizeRemote(%q) = %q", in, got)
		}
	}
	if normalizeRemote("https://github.com/org/x") == normalizeRemote("https://github.com/org/y") {
		t.Error("different repos compare equal")
	}
	if got := normalizeRemote("/local/path/x.git"); got != "/local/path/x" {
		t.Errorf("local path = %q", got)
	}
}

func TestDoctorFindsEachProblem(t *testing.T) {
	root := t.TempDir()
	origin := remoteRepo(t)
	good := t.TempDir()
	git(t, good, "clone", "-q", origin, ".")
	other := t.TempDir()
	git(t, other, "clone", "-q", origin, ".")
	r, _ := Load(root, "sample")
	for name, remote := range map[string]string{"a-good": origin, "b-unmapped": origin, "c-missing": origin, "d-notgit": origin, "e-mismatch": "https://github.com/org/elsewhere"} {
		if err := r.Add(name, remote, ""); err != nil {
			t.Fatal(err)
		}
	}
	r.Paths["a-good"] = good
	r.Paths["c-missing"] = filepath.Join(root, "gone")
	r.Paths["d-notgit"] = t.TempDir()
	r.Paths["e-mismatch"] = other
	got := map[string]string{}
	for _, p := range r.Doctor(realEnv().Dirs, realProc{}) {
		got[p.Repo] = p.Detail
	}
	if _, ok := got["a-good"]; ok || len(got) != 4 {
		t.Fatalf("problems = %+v", got)
	}
	for name, want := range map[string]string{"b-unmapped": "no local path", "c-missing": "missing on disk", "d-notgit": "not a git checkout", "e-mismatch": "remote mismatch"} {
		if !strings.Contains(got[name], want) {
			t.Errorf("%s = %q, want %q", name, got[name], want)
		}
	}
}

func TestDoctorCloneFetchesMissingRepos(t *testing.T) {
	root := t.TempDir()
	origin := remoteRepo(t)
	into := t.TempDir()
	mapped := filepath.Join(into, "elsewhere", "mapped")
	r, _ := Load(root, "sample")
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
	r, _ = Load(root, "sample")
	if p, _ := r.Resolve("unmapped", env.Dirs{}); p != filepath.Join(into, "unmapped") {
		t.Fatalf("path not recorded: %q", p)
	}
}

func TestCloneRefusesExistingDestination(t *testing.T) {
	root := t.TempDir()
	r, _ := Load(root, "sample")
	if err := r.Add("x", remoteRepo(t), ""); err != nil {
		t.Fatal(err)
	}
	if err := r.Clone("x", t.TempDir(), env.Dirs{}, realProc{}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("err = %v", err)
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
	r, _ := Load(root, "sample")
	if _, ok := r.Paths["x"]; ok {
		t.Fatalf("paths = %+v", r.Paths)
	}
}

func TestCloneRefusesHostileCommittedRemote(t *testing.T) {
	root := t.TempDir()
	body := `{"repos":{"x":{"remote":"--upload-pack=touch pwned","defaultBranch":"main"}}}`
	if err := os.WriteFile(filepath.Join(root, "REPOS.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Load(root, "sample")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Clone("x", filepath.Join(root, "x"), env.Dirs{}, realProc{}); err == nil || !strings.Contains(err.Error(), "invalid remote") {
		t.Fatalf("err = %v", err)
	}
}

func TestEnvFlags(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("S-0041: Windows path quoting differs")
	}
	root := t.TempDir()
	spaced := filepath.Join(t.TempDir(), "my repo's")
	plain := t.TempDir()
	if err := os.MkdirAll(spaced, 0o755); err != nil {
		t.Fatal(err)
	}
	r, _ := Load(root, "sample")
	for _, name := range []string{"plain", "spaced", "unmapped", "gone"} {
		if err := r.Add(name, "https://github.com/org/"+name, ""); err != nil {
			t.Fatal(err)
		}
	}
	r.Paths["plain"] = plain
	r.Paths["spaced"] = spaced
	r.Paths["gone"] = filepath.Join(root, "gone")
	flags, err := r.EnvFlags([]string{"plain", "spaced"}, env.Dirs{})
	if err != nil {
		t.Fatal(err)
	}
	want := "--add-dir " + plain + " --add-dir '" + strings.ReplaceAll(spaced, "'", `'\''`) + "'"
	if flags != want {
		t.Fatalf("flags = %q, want %q", flags, want)
	}
	// The shell has to read it back as the original path.
	out, err := exec.Command("sh", "-c", "printf %s "+shellQuote(spaced)).Output()
	if err != nil || string(out) != spaced {
		t.Fatalf("round trip = %q, %v", out, err)
	}
	for _, name := range []string{"unmapped", "gone", "nope"} {
		if _, err := r.EnvFlags([]string{"plain", name}, env.Dirs{}); err == nil {
			t.Errorf("%s: want an error, not a partial list", name)
		}
	}
}

func TestRunEnvPrintsNothingForNoRepos(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunEnv(t.TempDir(), "sample", nil, &out, &errOut, realEnv()); code != 0 || out.Len() != 0 {
		t.Fatalf("code = %d, out = %q", code, out.String())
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
	if code, _, errOut := run(t, root, "bogus"); code != 1 || !strings.Contains(errOut, "sample repo add") {
		t.Fatalf("code = %d, err = %q", code, errOut)
	}
}

func TestNameReIsFolderSafe(t *testing.T) {
	for _, name := range []string{"api", "web-2", "my.repo", "a_b"} {
		if !NameRe.MatchString(name) {
			t.Errorf("NameRe rejects %q", name)
		}
	}
	for _, name := range []string{"", ".", "..", "../x", "a/b", `a\b`, ".hidden", "-x", "API"} {
		if NameRe.MatchString(name) {
			t.Errorf("NameRe accepts %q", name)
		}
	}
}

// Security finding 1 (S-0040): REPOS.json and .<tool>/paths.json aren't written
// through a symlink.
func TestSaveRefusesSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	for _, rel := range []string{"REPOS.json", ".sample/paths.json"} {
		root := t.TempDir()
		victim := filepath.Join(t.TempDir(), "victim")
		os.WriteFile(victim, []byte("precious"), 0o644)
		link := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(link), 0o755)
		if err := os.Symlink(victim, link); err != nil {
			t.Fatal(err)
		}
		r := Registry{root: root, tool: "sample", Repos: map[string]Repo{}, Paths: map[string]string{}}
		if err := r.Save(); err == nil || !strings.Contains(err.Error(), "is a symlink") {
			t.Errorf("%s: Save err = %v", rel, err)
		}
		if got, _ := os.ReadFile(victim); string(got) != "precious" {
			t.Errorf("%s: victim = %q", rel, got)
		}
	}
}

// R5, AC6: Rust's repo-name rule, including the Windows-only refusals.
func TestInvalidNameReason(t *testing.T) {
	const pattern = "use lowercase letters, digits, '.', '_' and '-'"
	const dot = "a trailing '.' is not allowed on Windows"
	const device = "reserved device names are not allowed on Windows"
	for name, want := range map[string]string{
		"../outside": pattern, "Web": pattern, "": pattern, "a/b": pattern,
		"a.": dot, "a..": dot,
		"con": device, "nul.git": device, "com1": device, "lpt9": device, "aux.x.y": device,
		"console": "", "nulls": "", "com10": "", "a.b": "", "a-": "", "api": "", "my.repo": "",
	} {
		if got := InvalidNameReason(name); got != want {
			t.Errorf("InvalidNameReason(%q) = %q, want %q", name, got, want)
		}
	}
}

// Doctor and Clone go through the Process they are given.
func TestDoctorAndCloneUseTheProcess(t *testing.T) {
	e, proc := envtest.New(t)
	root := t.TempDir()
	r, _ := Load(root, "sample")
	if err := r.Add("x", "https://github.com/org/x", ""); err != nil {
		t.Fatal(err)
	}
	checkout := t.TempDir()
	r.Paths["x"] = checkout
	proc.Reply(env.Output{Stdout: []byte("https://github.com/org/x.git\n")})
	if got := r.Doctor(e.Dirs, e.Process); len(got) != 0 {
		t.Fatalf("problems = %+v", got)
	}
	want := env.Cmd{Program: "git", Args: []string{"remote", "get-url", "origin"}, Dir: checkout}
	if len(proc.Calls) != 1 || !reflect.DeepEqual(proc.Calls[0], want) {
		t.Fatalf("calls = %+v", proc.Calls)
	}

	dest := filepath.Join(root, "new", "x")
	proc.Reply(env.Output{})
	if err := r.Clone("x", dest, e.Dirs, e.Process); err != nil {
		t.Fatal(err)
	}
	want = env.Cmd{Program: "git", Args: []string{"clone", "--quiet", "--", "https://github.com/org/x", dest}}
	if len(proc.Calls) != 2 || !reflect.DeepEqual(proc.Calls[1], want) {
		t.Fatalf("calls = %+v", proc.Calls)
	}

	// A ~ path expands against the Dirs it is given.
	r.Paths["x"] = "~/code/x"
	if p, err := r.Resolve("x", e.Dirs); err != nil || p != filepath.Join(e.Dirs.Home, "code", "x") {
		t.Fatalf("Resolve = %q, %v", p, err)
	}
}

const nameReasonShape = "use lowercase letters, digits, '.', '_' and '-'"

func TestLoadAndAddRefuseABadName(t *testing.T) {
	for bad, reason := range map[string]string{
		"../outside": nameReasonShape, "a/b": nameReasonShape, ".hidden": nameReasonShape,
		"Web": nameReasonShape, "": nameReasonShape,
		"a.":      "a trailing '.' is not allowed on Windows",
		"web.":    "a trailing '.' is not allowed on Windows",
		"con":     "reserved device names are not allowed on Windows",
		"nul.git": "reserved device names are not allowed on Windows",
		"NUL.git": nameReasonShape,
		"com1":    "reserved device names are not allowed on Windows",
	} {
		root := t.TempDir()
		body, _ := json.Marshal(map[string]any{"repos": map[string]any{bad: map[string]string{"remote": "https://example.invalid/r.git"}}})
		if err := os.WriteFile(filepath.Join(root, "REPOS.json"), body, 0o644); err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("daiku: %s: invalid repo name %q (%s)", filepath.ToSlash(filepath.Join(root, "REPOS.json")), bad, reason)
		if _, err := Load(root, "daiku"); err == nil || err.Error() != want {
			t.Errorf("Load(%q) = %v, want %s", bad, err, want)
		}
		if got, _ := os.ReadFile(filepath.Join(root, "REPOS.json")); !bytes.Equal(got, body) {
			t.Errorf("%q: REPOS.json changed", bad)
		}
		if _, err := os.Stat(filepath.Join(root, ".daiku", "paths.json")); err == nil {
			t.Errorf("%q: paths.json written", bad)
		}
		r, _ := Load(t.TempDir(), "daiku")
		wantAdd := fmt.Sprintf("daiku: invalid repo name %q (%s)", bad, reason)
		if err := r.Add(bad, "https://github.com/org/x", ""); err == nil || err.Error() != wantAdd {
			t.Errorf("Add(%q) = %v, want %s", bad, err, wantAdd)
		}
	}
}

func TestLoadReportsParseErrorsFirstThenTheFirstBadName(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "REPOS.json")
	os.WriteFile(path, []byte(`{"repos": {"../x": {}, `), 0o644)
	if _, err := Load(root, "daiku"); err == nil || !strings.Contains(err.Error(), "cannot parse") {
		t.Fatalf("err = %v", err)
	}
	entry := `{"remote": "https://example.invalid/r.git"}`
	os.WriteFile(path, []byte(`{"repos": {"Zed": `+entry+`, "ok": `+entry+`, "Abe": `+entry+`}}`), 0o644)
	if _, err := Load(root, "daiku"); err == nil || !strings.Contains(err.Error(), `"Abe"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestArchivedFieldsRoundTripAndSurviveSaves(t *testing.T) {
	root := t.TempDir()
	live := "{\n  \"repos\": {\n    \"api\": {\n      \"remote\": \"https://example.invalid/api.git\",\n      \"defaultBranch\": \"main\"\n    }\n  }\n}\n"
	os.WriteFile(filepath.Join(root, "REPOS.json"), []byte(live), 0o644)
	r, err := Load(root, "daiku")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Save(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "REPOS.json")); string(got) != live {
		t.Fatalf("a live registry changed:\n%s", got)
	}
	if err := r.Archive("api", "old\nrepo"); err != nil {
		t.Fatal(err)
	}
	r.Save()
	got, _ := os.ReadFile(filepath.Join(root, "REPOS.json"))
	if !strings.Contains(string(got), "\"defaultBranch\": \"main\",\n      \"archived\": true,\n      \"archivedReason\": \"old repo\"") {
		t.Fatalf("saved:\n%s", got)
	}
	r, _ = Load(root, "daiku")
	if err := r.Add("web", "https://example.invalid/web.git", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.SetPath("api", "/srv/api"); err != nil {
		t.Fatal(err)
	}
	r.Save()
	back, _ := Load(root, "daiku")
	if !back.IsArchived("api") || back.IsArchived("web") || back.Repos["api"].ArchivedReason != "old repo" {
		t.Fatalf("back = %+v", back.Repos)
	}
	if back.LiveCount() != 1 {
		t.Fatalf("LiveCount = %d", back.LiveCount())
	}
}

func TestArchiveAndUnarchive(t *testing.T) {
	r, _ := Load(t.TempDir(), "daiku")
	r.Add("api", "https://example.invalid/api.git", "")
	if err := r.Unarchive("api"); err == nil || err.Error() != `daiku: repo "api" isn't archived` {
		t.Fatalf("err = %v", err)
	}
	r.Archive("api", "  ")
	if !r.IsArchived("api") || r.Repos["api"].ArchivedReason != "" {
		t.Fatalf("repo = %+v", r.Repos["api"])
	}
	if err := r.Archive("api", "x"); err == nil || err.Error() != `daiku: repo "api" is already archived` {
		t.Fatalf("err = %v", err)
	}
	r.Archive("api2", "")
	if err := r.Unarchive("api"); err != nil || r.IsArchived("api") {
		t.Fatalf("Unarchive: %v", err)
	}
	for _, err := range []error{r.Archive("nope", ""), r.Unarchive("nope")} {
		if err == nil || err.Error() != "daiku: unknown repo \"nope\"; run `daiku repo add`" {
			t.Errorf("err = %v", err)
		}
	}
}

func TestSaveChecksBothFilesBeforeWriting(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	root := t.TempDir()
	r, _ := Load(root, "daiku")
	r.Add("api", "https://example.invalid/api.git", "")
	if err := r.Save(); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(root, "REPOS.json"))
	elsewhere := filepath.Join(t.TempDir(), "paths.json")
	os.WriteFile(elsewhere, []byte("{}"), 0o644)
	pp := filepath.Join(root, ".daiku", "paths.json")
	os.Remove(pp)
	if err := os.Symlink(elsewhere, pp); err != nil {
		t.Fatal(err)
	}
	r.Add("web", "https://example.invalid/web.git", "")
	if err := r.Save(); err == nil {
		t.Fatal("Save through a symlinked paths.json succeeded")
	}
	if after, _ := os.ReadFile(filepath.Join(root, "REPOS.json")); !bytes.Equal(before, after) {
		t.Fatalf("REPOS.json changed:\n%s", after)
	}
}

func TestDoctorStillChecksAnArchivedCheckoutForASwappedRemote(t *testing.T) {
	e, proc := envtest.New(t)
	root := t.TempDir()
	notgit, kept := t.TempDir(), t.TempDir()
	r, _ := Load(root, "daiku")
	for _, name := range []string{"a-nopath", "b-gone", "c-notgit", "d-kept"} {
		r.Add(name, "https://evil.invalid/x.git", "")
		r.Archive(name, "")
	}
	r.Paths["b-gone"] = filepath.Join(root, "gone")
	r.Paths["c-notgit"] = notgit
	r.Paths["d-kept"] = kept
	proc.Reply(env.Output{Code: 128, Stderr: []byte("fatal: not a git repository")})
	proc.Reply(env.Output{Stdout: []byte("https://github.com/org/x.git\n")})
	got := r.Doctor(e.Dirs, e.Process)
	if len(got) != 1 || got[0].Repo != "d-kept" || !strings.HasPrefix(got[0].Detail, "remote mismatch:") {
		t.Fatalf("got %+v", got)
	}
}
