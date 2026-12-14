package ship

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/core/ticket"
)

const plannedTicket = `---
schema: 1
id: S-0014
type: story
title: Add release workflow
repo: app
change: 3-release
spec: plan/specs/3-release/functional-spec.md
adrs: [ADR-0004]
labels: []
status: ready
---

## Acceptance criteria
- [ ] AC1: Given a tag, When it's pushed, Then a release is built.
`

func published(t *testing.T) *ticket.Ticket {
	t.Helper()
	tk, err := ticket.Parse([]byte(plannedTicket))
	if err != nil {
		t.Fatal(err)
	}
	if err := tk.MarkPublished("github", "org/app#7"); err != nil {
		t.Fatal(err)
	}
	return tk
}

// Ported from tomo TestPublishedTicketImportsFrozenAndPRLinksIt (its PR part):
// the import is gone, since daiku reads the ticket in place.
func TestPRBodyAndCommandLinkTheTicket(t *testing.T) {
	tk := published(t)
	body := PRBody(tk, "plan/specs/3-release")
	for _, want := range []string{"Implements S-0014: Add release workflow", "**github:** org/app#7", "**Plan:** `plan/specs/3-release/`", "**Spec:** `plan/specs/3-release/functional-spec.md`", "ADR-0004"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q:\n%s", want, body)
		}
	}
	p := branchProc("s-0014-add-release-workflow")
	root, dir := t.TempDir(), t.TempDir()
	cmd, warnings, err := PRCommand(p, root, dir, tk, "plan/specs/3-release", PROptions{})
	joined := strings.Join(cmd.Args, " ")
	if err != nil || len(warnings) != 0 || cmd.Program != "gh" || cmd.Dir != dir || !strings.Contains(joined, "--title [S-0014] Add release workflow") || !strings.Contains(joined, "--body") {
		t.Fatalf("cmd = %+v, warnings %v, err %v", cmd, warnings, err)
	}
	cmd, _, _ = PRCommand(p, root, dir, tk, "", PROptions{Title: "My title"})
	if !strings.Contains(strings.Join(cmd.Args, " "), "--title My title") {
		t.Fatalf("args = %v", cmd.Args)
	}
	// No ticket: no body unless a body file is given, and then it is used as is.
	cmd, _, _ = PRCommand(p, root, dir, nil, "", PROptions{})
	if strings.Join(cmd.Args, " ") != "pr create" {
		t.Fatalf("args without a ticket = %v", cmd.Args)
	}
	empty := ""
	cmd, _, _ = PRCommand(p, root, dir, nil, "", PROptions{Title: "T", Body: &empty})
	if got := strings.Join(cmd.Args, "|"); got != "pr|create|--body||--title|T" {
		t.Fatalf("args with an empty body file = %q", got)
	}
}

// A finished body gets the links when it lacks them, and a stale block is
// refreshed.
func TestPRCommandWithABodyAddsOrRefreshesTheLinks(t *testing.T) {
	tk := published(t)
	run := func(body string) string {
		cmd, _, err := PRCommand(branchProc("s-0014"), t.TempDir(), t.TempDir(), tk, "", PROptions{Body: &body})
		if err != nil {
			t.Fatal(err)
		}
		return cmd.Args[3]
	}
	got := run("My summary\n")
	if !strings.HasPrefix(got, "My summary\n\n<!-- daiku:links -->\nImplements S-0014: ") {
		t.Fatalf("got %q", got)
	}
	got = run("x\n<!-- daiku:links -->\nstale\n<!-- /daiku:links -->\ny\n")
	if strings.Contains(got, "stale") || strings.Count(got, LinksOpen) != 1 || !strings.HasSuffix(got, "<!-- /daiku:links -->\ny\n") {
		t.Fatalf("got %q", got)
	}
}

// A template linked outside the repo is not in the command, and says so once.
func TestPRCommandWarnsAboutATemplateLinkedOutsideTheRepo(t *testing.T) {
	root, repo, outside := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, outside, "secret.txt", "TOP SECRET\n")
	if err := os.MkdirAll(filepath.Join(repo, ".github"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(repo, ".github", "pull_request_template.md")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	write(t, root, WorkspaceTemplate, "workspace\n\n{{links}}\n")
	cmd, warnings, err := PRCommand(branchProc("s-0014"), root, repo, published(t), "", PROptions{})
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "points outside the repo; ignored") {
		t.Fatalf("warnings %v, err %v", warnings, err)
	}
	if strings.Contains(strings.Join(cmd.Args, " "), "SECRET") {
		t.Fatalf("args = %v", cmd.Args)
	}
}

// fakeProc answers every probe with one branch name.
type fakeProc struct{ branch string }

func branchProc(branch string) fakeProc { return fakeProc{branch} }

func (f fakeProc) Output(env.Cmd) (env.Output, error) {
	return env.Output{Stdout: []byte(f.branch + "\n")}, nil
}

func (fakeProc) RunAttached(env.Cmd) (int, error) { return 0, nil }

func (fakeProc) Exec(env.Cmd) (int, error) { return 0, nil }

// realProc runs git for real, as the CLI's process does.
type realProc struct{}

func (realProc) Output(c env.Cmd) (env.Output, error) {
	cmd := exec.Command(c.Program, c.Args...)
	cmd.Dir = c.Dir
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return env.Output{Code: exit.ExitCode(), Stdout: out.Bytes()}, nil
	}
	return env.Output{Stdout: out.Bytes()}, err
}

func (realProc) RunAttached(env.Cmd) (int, error) { return 0, nil }

func (realProc) Exec(env.Cmd) (int, error) { return 0, nil }

func TestPRBodyWithoutAPlan(t *testing.T) {
	tk, err := ticket.New(ticket.Ticket{ID: "N-0001", Type: ticket.Task, Title: "Fix login", Repo: "api"})
	if err != nil {
		t.Fatal(err)
	}
	if body := PRBody(tk, ""); body != "Implements N-0001: Fix login\n" {
		t.Fatalf("body = %q", body)
	}
}

func TestBranchName(t *testing.T) {
	for id, want := range map[string]string{"S-0036": "s-0036-add-release-workflow", "X-PROJ-12": "x-proj-12-add-release-workflow"} {
		tk, err := ticket.New(ticket.Ticket{ID: id, Type: ticket.Story, Title: "Add release workflow!", Repo: "app"})
		if err != nil {
			t.Fatal(err)
		}
		if got := BranchName(tk); got != want {
			t.Errorf("BranchName(%s) = %q, want %q", id, got, want)
		}
	}
}

func TestPRCommandWarnsAboutABranchWithoutTheID(t *testing.T) {
	_, warnings, err := PRCommand(branchProc("main"), t.TempDir(), t.TempDir(), published(t), "", PROptions{})
	want := "branch main doesn't include S-0014; `daiku status` shows the suggested name"
	if err != nil || len(warnings) != 1 || warnings[0] != want {
		t.Fatalf("warnings = %q, err %v", warnings, err)
	}
}

// registered makes a workspace with repo app at path, which may not exist.
func registered(t *testing.T, path string) string {
	t.Helper()
	root := t.TempDir()
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Add("app", "https://github.com/org/app", ""); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetPath("app", path); err != nil {
		t.Fatal(err)
	}
	if err := reg.Save(); err != nil {
		t.Fatal(err)
	}
	return root
}

// D8 / N4: commit and pr only run in a registered git checkout.
func realEnv() env.Env {
	home, _ := os.UserHomeDir()
	return env.Env{Process: realProc{}, Dirs: env.Dirs{Home: home}}
}

func TestRepoDir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	checkout := t.TempDir()
	if out, err := exec.Command("git", "-C", checkout, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if dir, err := RepoDir(registered(t, checkout), "app", realEnv()); err != nil || dir != checkout {
		t.Fatalf("RepoDir = %q, %v", dir, err)
	}
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o644)
	for name, c := range map[string]struct{ path, kind string }{
		"missing":   {filepath.Join(t.TempDir(), "gone"), "NoUsablePath"},
		"a file":    {file, "NoUsablePath"},
		"not a git": {t.TempDir(), "NotACheckout"},
	} {
		_, err := RepoDir(registered(t, c.path), "app", realEnv())
		if err == nil || !strings.Contains(err.Error(), "daiku repo path app") {
			t.Errorf("%s: err = %v", name, err)
		}
		if kind, _ := errs.KindOf(err); kind != c.kind {
			t.Errorf("%s: kind = %q, want %q", name, kind, c.kind)
		}
	}
	if _, err := RepoDir(registered(t, checkout), "web", realEnv()); err == nil || !strings.Contains(err.Error(), "unknown repo") {
		t.Errorf("unregistered: err = %v", err)
	}
}
