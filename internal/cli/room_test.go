package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/icm"
)

// The commit that adds a room (N-0098).

const agentsWarning = "warning: AGENTS.md already had uncommitted changes"

// committedWorkspace is a git workspace as `daiku init` leaves it, with no room
// and everything committed. The person's git config is left out.
func committedWorkspace(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	if _, err := icm.Scaffold(root, icm.Options{NoGit: true}, "git"); err != nil {
		t.Fatal(err)
	}
	gitRepo(t, root)
	commitAll(t, root)
	return root
}

func commitAll(t *testing.T, root string) {
	t.Helper()
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "base")
}

// roomTicket registers the app repo and writes ticket N-0001, committing only
// the registry, as `repo add` asks.
func roomTicket(t *testing.T, root string) {
	t.Helper()
	ticketRepo(t, root)
	commitAll(t, root)
	if code := runTickets(root, []string{"new", "task", "Fix", "--repo", "app", "--inbox"}); code != 0 {
		t.Fatalf("tickets new --inbox = %d", code)
	}
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func porcelain(t *testing.T, root string) string {
	t.Helper()
	return git(t, root, "status", "--porcelain", "--untracked-files=all")
}

func headFiles(t *testing.T, root string) string {
	t.Helper()
	return git(t, root, "show", "--name-only", "--format=", "HEAD")
}

func commits(t *testing.T, root string) int {
	t.Helper()
	return strings.Count(git(t, root, "log", "--format=%h"), "\n")
}

// roomCommands are the commands that add a room, each with its setup.
var roomCommands = []struct {
	name, room string
	setup      func(t *testing.T, root string)
	run        func(root string) int
}{
	{"change new", "plan", func(*testing.T, string) {},
		func(root string) int { return runChange(root, []string{"new", "Auth flow"}) }},
	{"build new", "build", roomTicket,
		func(root string) int { return runBuild(root, []string{"new", "N-0001"}) }},
}

// runClean runs a room command that must succeed, and returns its stderr.
func runClean(t *testing.T, root string, run func(string) int) string {
	t.Helper()
	code, stderr := captureStderr(t, func() int { return run(root) })
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	return stderr
}

// AC1, AC2: the room and the change or build are one commit, leaving nothing.
func TestRoomIsCommittedWithItsChange(t *testing.T) {
	for _, c := range roomCommands {
		t.Run(c.name, func(t *testing.T) {
			root := committedWorkspace(t)
			c.setup(t, root)
			before := commits(t, root)
			if stderr := runClean(t, root, c.run); stderr != "" {
				t.Errorf("stderr = %q", stderr)
			}
			if got := porcelain(t, root); got != "" {
				t.Errorf("left uncommitted:\n%s", got)
			}
			if after := commits(t, root); after != before+1 {
				t.Errorf("commits: %d to %d, want one more", before, after)
			}
			files := headFiles(t, root)
			for _, want := range []string{"AGENTS.md\n", ".daiku/manifest.json\n", c.room + "/", "STATE.json\n"} {
				if !strings.Contains(files, want) {
					t.Errorf("HEAD lacks %q:\n%s", want, files)
				}
			}
		})
	}
}

// AC4: the person's staged, unstaged and untracked work stays as it was.
func TestRoomCommitLeavesThePersonsWork(t *testing.T) {
	for _, c := range roomCommands {
		t.Run(c.name, func(t *testing.T) {
			root := committedWorkspace(t)
			writeFile(t, root, "staged.txt", "one\n")
			writeFile(t, root, "unstaged.txt", "one\n")
			commitAll(t, root)
			c.setup(t, root)
			writeFile(t, root, "staged.txt", "two\n")
			git(t, root, "add", "staged.txt")
			writeFile(t, root, "unstaged.txt", "two\n")
			writeFile(t, root, "untracked.txt", "mine\n")
			// plan/ with a file in it is already a room, so only build/ can hold one.
			if c.room == "build" {
				writeFile(t, root, "build/notes.md", "mine\n")
			}
			staged := git(t, root, "diff", "--cached")

			runClean(t, root, c.run)

			if got := git(t, root, "diff", "--cached"); got != staged {
				t.Errorf("staged diff changed:\n%s", got)
			}
			want := "M  staged.txt\n M unstaged.txt\n"
			if c.room == "build" {
				want += "?? build/notes.md\n"
			}
			want += "?? untracked.txt\n"
			if got := porcelain(t, root); got != want {
				t.Errorf("status =\n%swant\n%s", got, want)
			}
		})
	}
}

// AC5: an AGENTS.md with uncommitted changes is updated, left out and warned about.
func TestRoomCommitLeavesAnEditedAgentsFile(t *testing.T) {
	edit := func(t *testing.T, root string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, root, "AGENTS.md", string(data)+"\n## Mine\n\nnotes\n")
	}
	states := []struct {
		name, status string
		make         func(t *testing.T, root string)
	}{
		{"staged", "MM AGENTS.md\n", func(t *testing.T, root string) {
			edit(t, root)
			git(t, root, "add", "AGENTS.md")
		}},
		{"unstaged", " M AGENTS.md\n", edit},
		{"untracked", "?? AGENTS.md\n", func(t *testing.T, root string) {
			git(t, root, "rm", "-q", "--cached", "AGENTS.md")
			git(t, root, "commit", "-q", "-m", "untrack")
		}},
	}
	for _, c := range roomCommands {
		for _, s := range states {
			t.Run(c.name+" "+s.name, func(t *testing.T) {
				root := committedWorkspace(t)
				c.setup(t, root)
				s.make(t, root)
				stderr := runClean(t, root, c.run)
				want := agentsWarning + ", so its new " + c.room + "/ sections were not committed; commit it when you're ready\n"
				if stderr != want {
					t.Errorf("stderr = %q, want %q", stderr, want)
				}
				if got := porcelain(t, root); got != s.status {
					t.Errorf("status = %q, want %q", got, s.status)
				}
				if files := headFiles(t, root); strings.Contains(files, "AGENTS.md") || !strings.Contains(files, c.room+"/") {
					t.Errorf("HEAD:\n%s", files)
				}
				data, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
				if err != nil || !strings.Contains(strings.ToLower(string(data)), "## "+c.room+" loop") {
					t.Errorf("AGENTS.md lacks the %s sections: %v", c.room, err)
				}
			})
		}
	}
}

// AC6: under vcs: none, adding a room runs no git.
func TestAddingARoomRunsNoGitUnderVCSNone(t *testing.T) {
	root := vcsWorkspace(t, `{"vcs": "none"}`)
	ticketRepo(t, root)
	if code := runTickets(root, []string{"new", "task", "Fix", "--repo", "app", "--inbox"}); code != 0 {
		t.Fatalf("tickets new --inbox = %d", code)
	}
	marker := fakeGit(t)
	for _, c := range roomCommands {
		if stderr := runClean(t, root, c.run); stderr != "" {
			t.Errorf("%s: stderr = %q", c.name, stderr)
		}
		if !icm.HasRoom(root, c.room) {
			t.Errorf("%s added no room", c.name)
		}
	}
	if calls, err := os.ReadFile(marker); err == nil {
		t.Fatalf("ran git: %s", calls)
	}
}

// N6: in an existing room the commit holds what it always did, and an edited
// AGENTS.md isn't mentioned.
func TestExistingRoomCommitsAsBefore(t *testing.T) {
	root := committedWorkspace(t)
	runClean(t, root, roomCommands[0].run)
	writeFile(t, root, "AGENTS.md", "mine\n")
	writeFile(t, root, "plan/notes.md", "mine\n")
	stderr := runClean(t, root, func(root string) int { return runChange(root, []string{"new", "Second"}) })
	if stderr != "" {
		t.Errorf("stderr = %q", stderr)
	}
	want := "LOG.md\nSTATE.json\nplan/00_intake/2.md\nplan/specs/2-second/.gitkeep\n"
	if got := headFiles(t, root); got != want {
		t.Errorf("HEAD =\n%swant\n%s", got, want)
	}
}

// N7: outside a git repo the command warns as before, and not about AGENTS.md.
func TestAddingARoomOutsideAGitRepo(t *testing.T) {
	root := vcsWorkspace(t, "")
	writeFile(t, root, "AGENTS.md", "## Mine\n\nnotes\n")
	stderr := runClean(t, root, roomCommands[0].run)
	if !strings.Contains(stderr, localHint) || strings.Contains(stderr, agentsWarning) {
		t.Errorf("stderr = %q", stderr)
	}
}

// D4: a new file git ignores is left out, and doesn't fail the command.
func TestRoomCommitSkipsIgnoredFiles(t *testing.T) {
	for _, tc := range []struct{ name, ignore, path string }{
		{"AGENTS.md", "AGENTS.md", "AGENTS.md"},
		{".daiku", ".daiku/", ".daiku/manifest.json"},
	} {
		for _, c := range roomCommands {
			t.Run(c.name+" "+tc.name, func(t *testing.T) {
				root := committedWorkspace(t)
				c.setup(t, root)
				git(t, root, "rm", "-rq", "--cached", tc.path)
				writeFile(t, root, ".git/info/exclude", tc.ignore+"\n")
				git(t, root, "commit", "-q", "-m", "ignore")
				if stderr := runClean(t, root, c.run); stderr != "" {
					t.Errorf("stderr = %q", stderr)
				}
				if files := headFiles(t, root); strings.Contains(files, tc.path) || !strings.Contains(files, c.room+"/") {
					t.Errorf("HEAD:\n%s", files)
				}
				if got := porcelain(t, root); got != "" {
					t.Errorf("left uncommitted:\n%s", got)
				}
			})
		}
	}
}

// D4: a tracked manifest in a folder ignored later is left out too.
func TestRoomCommitSkipsATrackedManifestInAnIgnoredFolder(t *testing.T) {
	for _, c := range roomCommands {
		t.Run(c.name, func(t *testing.T) {
			root := committedWorkspace(t)
			c.setup(t, root)
			writeFile(t, root, ".git/info/exclude", ".daiku/\n")
			if stderr := runClean(t, root, c.run); stderr != "" {
				t.Errorf("stderr = %q", stderr)
			}
			if got := porcelain(t, root); got != " M .daiku/manifest.json\n" {
				t.Errorf("status = %q", got)
			}
		})
	}
}

// An ignored build/ still fails as before: the change folder can't be added.
func TestIgnoredBuildFolderStillFails(t *testing.T) {
	root := committedWorkspace(t)
	roomTicket(t, root)
	writeFile(t, root, ".git/info/exclude", "build/\n")
	code, stderr := captureStderr(t, func() int { return roomCommands[1].run(root) })
	if code != 1 || !strings.Contains(stderr, "state saved but not committed") || strings.Contains(stderr, agentsWarning) {
		t.Fatalf("build new = %d, %q", code, stderr)
	}
}

// A room that is a symlink is still refused.
func TestSymlinkedRoomIsRefused(t *testing.T) {
	root := committedWorkspace(t)
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "plan")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	code, stderr := captureStderr(t, func() int { return roomCommands[0].run(root) })
	if code != 1 || !strings.Contains(stderr, "symlink") {
		t.Fatalf("change new = %d, %q", code, stderr)
	}
}
