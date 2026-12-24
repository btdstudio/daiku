//go:build unix

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestDaikuHelperProcess is the daiku command when re-run by daiku, so that one
// that blocks on a pipe can be killed.
func TestDaikuHelperProcess(t *testing.T) {
	if os.Getenv("GO_DAIKU_HELPER") != "1" {
		return
	}
	for i, a := range os.Args {
		if a == "--" {
			os.Exit(Run(os.Args[i+1:]))
		}
	}
	os.Exit(99)
}

// daiku runs `daiku <args>` in root as a child process with a time limit.
func daiku(t *testing.T, root string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestDaikuHelperProcess$", "--"}, args...)...)
	cmd.Dir = root
	home := t.TempDir()
	// Under -race a process sleeps a second before it exits, half the limit.
	cmd.Env = append(os.Environ(), "GO_DAIKU_HELPER=1", "HOME="+home, "XDG_CONFIG_HOME="+home, "GORACE=atexit_sleep_ms=0")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("daiku %s didn't return in 2 seconds", strings.Join(args, " "))
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

// replace puts a named pipe at rel under root, or with target a link to it.
func replace(t *testing.T, root, rel, target string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var err error
	if target == "" {
		err = syscall.Mkfifo(path, 0o644)
	} else {
		err = os.Symlink(target, path)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// A special file is refused before it's written, and a refused LOG.md leaves
// STATE.json as it was. A link keeps the link refusal.
func TestRefusesToWriteSpecialFiles(t *testing.T) {
	const notRegular = "not a regular file; replace it with an ordinary file"
	for _, c := range []struct {
		file string
		args []string
	}{
		{"LOG.md", []string{"gate", "intake", "approved", "--force"}},
		{".daiku/active", []string{"switch", "1-auth-flow"}},
	} {
		for target, want := range map[string]string{
			"":         "daiku: won't write " + c.file + ": " + notRegular,
			os.DevNull: "daiku: won't write " + c.file + ": " + c.file + " is a symlink",
		} {
			t.Run(c.file+" "+target, func(t *testing.T) {
				root := workspace(t)
				before, err := os.ReadFile(filepath.Join(root, "STATE.json"))
				if err != nil {
					t.Fatal(err)
				}
				replace(t, root, c.file, target)
				code, _, stderr := daiku(t, root, c.args...)
				if code != 1 || !strings.Contains(stderr, want) {
					t.Errorf("code %d, stderr %q, want %q", code, stderr, want)
				}
				after, err := os.ReadFile(filepath.Join(root, "STATE.json"))
				if err != nil || !bytes.Equal(before, after) {
					t.Errorf("STATE.json changed: %v\n%s", err, after)
				}
			})
		}
	}
}

// contentRoot is a workspace holding one of each file the commands below read.
func contentRoot(t *testing.T) string {
	t.Helper()
	root := rootOnly(t)
	for _, args := range [][]string{
		{"change", "new", "X"},
		{"idea", "new", "I"},
		{"estimate", "new", "E"},
		{"adr", "new", "--title", "A"},
		{"repo", "add", "r", "https://example.invalid/r", "--path", t.TempDir()},
		{"tickets", "new", "task", "T", "--inbox", "--repo", "r"},
		{"overview", "1-x"},
	} {
		if code, _, stderr := daiku(t, root, args...); code != 0 {
			t.Fatalf("daiku %v = %d: %s", args, code, stderr)
		}
	}
	putFile(t, root, "references/index.md", []byte("x\n"))
	return root
}

func copyRoot(t *testing.T, from string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	return root
}

// readCases are a workspace file and the commands that read it.
var readCases = []struct {
	file     string
	commands []string
}{
	{"STATE.json", []string{"status", "next"}},
	{"LOG.md", []string{"estimate history", "gate intake approved --force"}},
	{"REPOS.json", []string{"status", "repo list"}},
	{".daiku/active", []string{"status"}},
	{".daiku/paths.json", []string{"repo list", "repo add q https://example.invalid/q"}},
	{".daiku/settings.json", []string{"status", "settings"}},
	{"build/tickets/N-0001.md", []string{"tickets list", "next", "build new N-0001"}},
	{"ideas/1-i/summary.md", []string{"idea list", "idea show 1", "idea park 1 --reason r"}},
	{"ideas/1-i/log.md", []string{"idea park 1 --reason r"}},
	{"estimates/1-e/estimate.json", []string{"estimate list", "status"}},
	{"plan/00_intake/1.md", []string{"source list", "source show 1", "view --json"}},
	{"plan/04_architecture/adr/0001-a.md", []string{"adr list", "adr show 1", "view --json"}},
	{"references/index.md", []string{"references check"}},
	{"plan/specs/1-x/README.md", []string{"overview 1-x"}},
}

// With a pipe or a device in a file's place, a command returns at once: it
// refuses, or leaves the file out as it does an unreadable one. The device is
// /dev/null, which would read as an empty file if it were opened.
func TestCommandsRefuseSpecialFiles(t *testing.T) {
	base := contentRoot(t)
	for _, c := range readCases {
		for _, command := range c.commands {
			for _, target := range []string{"", os.DevNull} {
				name := "pipe"
				if target != "" {
					name = "device"
				}
				t.Run(name+" "+c.file+" "+command, func(t *testing.T) {
					root := copyRoot(t, base)
					replace(t, root, c.file, target)
					code, stdout, stderr := daiku(t, root, strings.Fields(command)...)
					wantRefusal(t, c.file, command, target != "", code, stdout, stderr)
				})
			}
		}
	}
}

// wantRefusal is what command says when file is special.
func wantRefusal(t *testing.T, file, command string, isLink bool, code int, stdout, stderr string) {
	t.Helper()
	wantCode, wantOut := 1, "open "+file+": not a regular file; replace it with an ordinary file"
	switch {
	case command == "gate intake approved --force" && !isLink:
		wantOut = "won't write LOG.md: not a regular file; replace it with an ordinary file"
	// A link is refused for being one, as it was before.
	case command == "gate intake approved --force":
		wantOut = "won't write LOG.md: LOG.md is a symlink"
	case file == "ideas/1-i/log.md" && !isLink:
		wantOut = "its log couldn't be updated: daiku: won't write " + file + ": not a regular file"
	case file == "ideas/1-i/log.md":
		wantOut = "its log couldn't be updated: daiku: won't write " + file + ": " + file + " is a symlink"
	case command == "estimate list":
		wantCode = 0
		if isLink {
			wantOut = file + ": it is reached through a symlink"
		}
	// The file is left out without a word.
	case command == "status" && (file == "REPOS.json" || file == "estimates/1-e/estimate.json"):
		wantCode, wantOut = 0, "* 1-x  intake draft"
	case command == "source list" || command == "adr list":
		if code != 0 || stdout+stderr != "" {
			t.Errorf("code %d, output %q, want nothing", code, stdout+stderr)
		}
		return
	case command == "view --json":
		wantCode, wantOut = 0, `"schema": 1`
		if strings.Contains(file, "/adr/") {
			wantOut = `"adrs": []`
		}
	case command == "adr show 1":
		wantOut = "daiku: adr 0001 not found"
	case command == "build new N-0001":
		wantOut = "daiku: no ticket N-0001 in"
	}
	if code != wantCode || !strings.Contains(stdout+stderr, wantOut) {
		t.Errorf("code %d, want %d\nstdout %q\nstderr %q\nwant %q", code, wantCode, stdout, stderr, wantOut)
	}
}

// --json reports a refusal as it reports any file it can't read.
func TestRefusalInJSON(t *testing.T) {
	root := workspace(t)
	replace(t, root, "STATE.json", "")
	code, stdout, _ := daiku(t, root, "status", "--json")
	var got struct {
		Error struct{ Kind, Message string }
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("%v: %q", err, stdout)
	}
	const want = "daiku: cannot read STATE.json: open STATE.json: not a regular file; replace it with an ordinary file"
	if code != 1 || got.Error.Kind == "" || got.Error.Message != want {
		t.Errorf("code %d, error %+v", code, got.Error)
	}
}

// estimate give reads the estimate's document.
func TestEstimateGiveRefusesSpecialDocument(t *testing.T) {
	base, err := filepath.Abs("../../fixtures/workspaces/estimate-ready/tree")
	if err != nil {
		t.Fatal(err)
	}
	documents, err := fs.Glob(os.DirFS(base), "estimates/1-*/v1.md")
	if err != nil || len(documents) != 1 {
		t.Fatalf("documents %v, %v", documents, err)
	}
	root := copyRoot(t, base)
	replace(t, root, documents[0], "")
	code, _, stderr := daiku(t, root, "estimate", "give", "1")
	want := "open " + documents[0] + ": not a regular file"
	if code != 1 || !strings.Contains(stderr, want) {
		t.Errorf("code %d, stderr %q, want %q", code, stderr, want)
	}
}

// pr reads the workspace's template when the repo has none.
func TestPRTemplateRefusesSpecialFile(t *testing.T) {
	root, _ := shipRoot(t)
	seedBuild(t, root, "N-0001", "api")
	const template = "build/05_ship/templates/pull-request.md"
	replace(t, root, template, "")
	code, stdout, stderr := daiku(t, root, "pr", "--template")
	if !strings.Contains(stdout+stderr, "not a regular file; replace it with an ordinary file") {
		t.Errorf("code %d\nstdout %q\nstderr %q", code, stdout, stderr)
	}
}

// status leaves out its estimate line, and prints the rest, when a file behind
// it is a pipe.
func TestStatusLeavesOutTheEstimateLine(t *testing.T) {
	base := compareRoot(t)
	const line = "estimate: 1 is ready to compare; run `daiku estimate compare 1`\n"
	code, ready, stderr := daiku(t, base, "status")
	if code != 0 || !strings.Contains(ready, line) {
		t.Fatalf("status = %d, %q, %q", code, ready, stderr)
	}
	record, err := filepath.Rel(base, filepath.Join(base, filepath.FromSlash(compareRecord)))
	if err != nil {
		t.Fatal(err)
	}
	root := copyRoot(t, base)
	replace(t, root, record, "")
	code, out, stderr := daiku(t, root, "status")
	if want := strings.Replace(ready, line, "", 1); code != 0 || out != want || stderr != "" {
		t.Errorf("status = %d, %q, %q, want %q", code, out, stderr, want)
	}
}

// A link to a regular file behaves as the file does.
func TestCommandsFollowLinksToRegularFiles(t *testing.T) {
	base := contentRoot(t)
	for _, c := range readCases {
		for _, command := range c.commands {
			switch {
			// These refuse a link, or write the file and so refuse one too.
			case c.file == "estimates/1-e/estimate.json" && command != "status",
				c.file == "ideas/1-i/log.md",
				strings.HasPrefix(command, "gate "),
				strings.HasPrefix(command, "idea park"),
				strings.HasPrefix(command, "repo add"),
				strings.HasPrefix(command, "build new"):
				continue
			}
			t.Run(c.file+" "+command, func(t *testing.T) {
				root := copyRoot(t, base)
				code, stdout, stderr := daiku(t, root, strings.Fields(command)...)
				moved := filepath.Join(root, "moved")
				if err := os.Rename(filepath.Join(root, filepath.FromSlash(c.file)), moved); err != nil {
					t.Fatal(err)
				}
				replace(t, root, c.file, moved)
				gotCode, gotOut, gotErr := daiku(t, root, strings.Fields(command)...)
				if gotCode != code || gotOut != stdout || gotErr != stderr {
					t.Errorf("through a link: %d, %q, %q\nas a file: %d, %q, %q", gotCode, gotOut, gotErr, code, stdout, stderr)
				}
			})
		}
	}
}

// pipeWith is a named pipe outside the workspace whose writer sends data, as
// <(command) does.
func pipeWith(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	go func() { written <- os.WriteFile(path, data, 0o644) }() // waits for a reader
	t.Cleanup(func() {
		// Releases the writer if nothing ever read.
		if f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
			defer f.Close()
		}
		if err := <-written; err != nil {
			t.Error(err)
		}
	})
	return path
}

// A file the person names on the command line is read as before, a pipe too.
func TestNamedFilesReadFromPipes(t *testing.T) {
	root := workspace(t)
	code, _, stderr := daiku(t, root, "adr", "new", "--title", "A", "--file", pipeWith(t, []byte("from a pipe\n")))
	if code != 0 {
		t.Fatalf("adr new = %d: %s", code, stderr)
	}
	record, err := os.ReadFile(filepath.Join(root, "plan", "04_architecture", "adr", "0001-a.md"))
	if err != nil || !strings.Contains(string(record), "from a pipe") {
		t.Errorf("adr: %v\n%s", err, record)
	}

	draft, err := os.ReadFile(writeDraft(t, `github: "#1"`, "Piped"))
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := daiku(t, root, "tickets", "pull", pipeWith(t, draft))
	if code != 0 || !strings.Contains(stdout, "pulled X-1 ") {
		t.Errorf("tickets pull = %d, %q, %q", code, stdout, stderr)
	}

	// pr reads the body before it looks for a build, so bytes that aren't
	// UTF-8 show the pipe was read.
	code, _, stderr = daiku(t, root, "pr", "--body-file", pipeWith(t, []byte("\xff")))
	if code != 1 || !strings.Contains(stderr, "not valid UTF-8") {
		t.Errorf("pr --body-file = %d, %q", code, stderr)
	}
}
