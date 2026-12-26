package cli

import (
	"os"
	"path/filepath"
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

func TestEnvFlagsForNoRepos(t *testing.T) {
	if f, err := views.EnvFlagsFor(t.TempDir(), Env, nil); err != nil || f.Flags != "" {
		t.Fatalf("flags = %q, err = %v", f.Flags, err)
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
