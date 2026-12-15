package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

func TestShellMethodPrecedence(t *testing.T) {
	all := map[method]func(*Host){
		viaTmux:    func(h *Host) { h.Tmux = "t" },
		viaZellij:  func(h *Host) { h.Zellij = "z" },
		viaRex:     func(h *Host) { h.RexBlock = "b" },
		viaWezTerm: func(h *Host) { h.WezTermPane = "1" },
	}
	order := []method{viaTmux, viaZellij, viaRex, viaWezTerm}
	for i, a := range order {
		for _, b := range order[i+1:] {
			var h Host
			all[a](&h)
			all[b](&h)
			if got := shellMethod(h); got != a {
				t.Errorf("%v with %v: got %v", a, b, got)
			}
		}
		var h Host
		all[a](&h)
		if got := shellMethod(h); got != a {
			t.Errorf("only %v: got %v", a, got)
		}
	}
	if got := shellMethod(Host{Nvim: "/tmp/nvim.sock"}); got != viaSuspend {
		t.Errorf("NVIM only: %v", got)
	}
	if got := shellMethod(Host{}); got != viaSuspend {
		t.Errorf("none: %v", got)
	}
	// Empty strings are unset: the next one decides.
	if got := shellMethod(Host{Tmux: "", Zellij: "", RexBlock: "b"}); got != viaRex {
		t.Errorf("empty skipped: %v", got)
	}
}

func TestSplitArgv(t *testing.T) {
	dirs := []Dir{"/w/d", "/w/a b/d", "/w/x\x1b[2Jy"}
	for _, d := range dirs {
		h := Host{RexBlock: "blk 1"}
		dir := string(d)
		want := map[method]Argv{
			viaTmux:    {"tmux", "split-window", "-h", "-c", dir},
			viaZellij:  {"zellij", "action", "new-pane", "--direction", "right", "--cwd", dir},
			viaRex:     {"rex", "split", "--block=blk 1", "--split", "right", "-c", dir},
			viaWezTerm: {"wezterm", "cli", "split-pane", "--right", "--cwd", dir},
		}
		for m, w := range want {
			got := splitArgv(m, h, d)
			if !reflect.DeepEqual(got, w) {
				t.Errorf("%v %q: %q, want %q", m, dir, got, w)
			}
			if got[0] == "sh" || got[0] == "bash" || got[0] == "cmd" {
				t.Errorf("%v starts a shell: %q", m, got)
			}
			if toolOf(m) == "" || string(toolOf(m)) != got[0] {
				t.Errorf("%v tool %q, argv %q", m, toolOf(m), got[0])
			}
		}
	}
	if splitArgv(viaSuspend, Host{}, "/w") != nil || toolOf(viaSuspend) != "" {
		t.Error("suspend has a split")
	}
}

func TestShellArgv(t *testing.T) {
	cases := []struct {
		h    Host
		want Argv
	}{
		{Host{GOOS: "darwin", Shell: "/bin/zsh"}, Argv{"/bin/zsh"}},
		{Host{GOOS: "darwin"}, Argv{"/bin/sh"}},
		{Host{GOOS: "linux", Shell: "/usr/bin/fish", Comspec: "x"}, Argv{"/usr/bin/fish"}},
		{Host{GOOS: "linux"}, Argv{"/bin/sh"}},
		{Host{GOOS: "windows", Comspec: `C:\Windows\System32\cmd.exe`, Shell: "/bin/sh"}, Argv{`C:\Windows\System32\cmd.exe`}},
		{Host{GOOS: "windows", Shell: "/bin/sh"}, Argv{"cmd.exe"}},
	}
	for _, c := range cases {
		got := shellArgv(c.h)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.h, got, c.want)
		}
		if len(got) != 1 {
			t.Errorf("args given: %q", got)
		}
	}
}

// exitErr has the ExitCode method *exec.ExitError has.
type exitErr struct{ code int }

func (e exitErr) Error() string { return "exit status" }
func (e exitErr) ExitCode() int { return e.code }

// shellModel is a model on the next-mixed workspace with a fake host. set
// fills the host's env fields; the real environment never reaches it.
func shellModel(t *testing.T, f *fakeHost, set func(*Host)) (*Model, string) {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	h := f.host("", "", "", "linux")
	if set != nil {
		set(&h)
	}
	return open(t, root, 120, 40).WithHost(h), root
}

// editJSON rewrites a workspace JSON file through f.
func editJSON(t *testing.T, root, rel string, f func(map[string]any)) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	var v map[string]any
	b, err := os.ReadFile(p)
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if v == nil {
		v = map[string]any{}
	}
	f(v)
	b, _ = json.Marshal(v)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// addRepo registers name, with path in paths.json unless path is "".
func addRepo(t *testing.T, root, name, path string) {
	t.Helper()
	editJSON(t, root, "REPOS.json", func(v map[string]any) {
		v["repos"].(map[string]any)[name] = map[string]any{"remote": "https://example.invalid/x.git", "defaultBranch": "main"}
	})
	if path != "" {
		editJSON(t, root, ".daiku/paths.json", func(v map[string]any) { v[name] = path })
	}
}

// pick points the current tab at one of its rows and gives it target t.
func pick(m *Model, t target) {
	ts := &m.tabs[m.tab]
	var ks []string
	for k := range ts.targets {
		ks = append(ks, string(k))
	}
	sort.Strings(ks)
	ts.sel = key(ks[0])
	ts.targets[key(ks[0])] = t
}

// pressS presses s and runs the commands to the end.
func pressS(m *Model) []tea.Msg {
	_, c := m.Update(keyMsg("s"))
	return run(m, c)
}

func noteOf(m *Model) string { return text(m.note, 200) }

func TestShellTargets(t *testing.T) {
	var f fakeHost
	m, root := shellModel(t, &f, func(h *Host) { h.Tmux = "1" })
	dir := root // the api repo's registered path is the workspace folder
	want := Argv{"tmux", "split-window", "-h", "-c", dir}
	sRuns := func(name string, tg target, wantRuns int) {
		t.Helper()
		f.runs = nil
		pick(m, tg)
		pressS(m)
		if len(f.runs) != wantRuns {
			t.Errorf("%s: runs %q, note %q", name, f.runs, noteOf(m))
		}
		if wantRuns == 1 && !reflect.DeepEqual(f.runs[0], want) {
			t.Errorf("%s: %q, want %q", name, f.runs[0], want)
		}
	}
	sRuns("build row with a repo (AC2)", target{strip: true, change: "S-0002"}, 1)
	sRuns("draft ticket, repo api", target{path: "build/tickets/N-0001.md", repo: "api"}, 1)
	sRuns("plan with repos (AC4)", target{strip: true, change: "2-payments"}, 1)
	for name, tg := range map[string]target{
		"no repo build (AC3)": {path: "build/tickets/N-0001.md"},
		"plan, no repos":      {strip: true, change: "1-auth-flow"},
		"idea or ADR (AC5)":   {path: "ideas/1-x/summary.md"},
	} {
		sRuns(name, tg, 0)
		if noteOf(m) != "no repo for this item" {
			t.Errorf("%s: note %q", name, noteOf(m))
		}
	}
}

func TestShellTargetStack(t *testing.T) {
	cases := []struct {
		name  string
		stack []level
		want  shellRef
		ok    bool
	}{
		{"build strip and file (AC6)", []level{{kind: lvStrip, change: "S-0002"}, {kind: lvFile, path: "x.md"}}, shellRef{change: "S-0002"}, true},
		{"plan strip and file (AC7)", []level{{kind: lvStrip, change: "2-payments"}, {kind: lvFile, path: "x.md"}}, shellRef{change: "2-payments"}, true},
		{"root ticket file (AC8)", []level{{kind: lvFile, path: "build/tickets/N-0001.md", repo: "api"}}, shellRef{repo: "api"}, true},
		{"two deep: root wins (AC9)", []level{{kind: lvFile, path: "a.md", repo: "api"}, {kind: lvFile, path: "b.md", repo: "other"}}, shellRef{repo: "api"}, true},
		{"root idea file", []level{{kind: lvFile, path: "ideas/1-x/summary.md"}}, shellRef{}, false},
	}
	for _, c := range cases {
		m, _ := shellModel(t, &fakeHost{}, nil)
		m.stack = c.stack
		got, ok := m.shellTarget()
		if ok != c.ok || got != c.want {
			t.Errorf("%s: %+v %v", c.name, got, ok)
		}
	}
}

func TestShellTargetFromRealOpen(t *testing.T) {
	var f fakeHost
	m, _ := shellModel(t, &f, nil)
	pick(m, target{path: "build/tickets/N-0001.md", repo: "api"})
	feed(m, enter(m))
	if len(m.stack) != 1 || m.stack[0].repo != "api" {
		t.Fatalf("stack %+v", m.stack)
	}
	if ref, ok := m.shellTarget(); !ok || ref != (shellRef{repo: "api"}) {
		t.Errorf("%+v %v", ref, ok)
	}
}

func TestShellBuildRowsCarryRepo(t *testing.T) {
	m, _ := shellModel(t, &fakeHost{}, nil)
	n := 0
	for _, tg := range m.tabs[tabBuild].targets {
		if tg.path != "" && tg.repo != "" {
			n++
		}
	}
	if n == 0 {
		t.Error("no draft or ready ticket carries its repo")
	}
}

func TestShellNoPathAndFolder(t *testing.T) {
	var f fakeHost
	m, root := shellModel(t, &f, func(h *Host) { h.Tmux = "1" })
	addRepo(t, root, "nopath", "")
	gone := filepath.Join(t.TempDir(), "gone")
	addRepo(t, root, "gone", gone)
	file := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	addRepo(t, root, "isfile", file)
	for repo, want := range map[key]string{
		"nopath":  "nopath has no local path",
		"gone":    "gone folder missing",
		"isfile":  "isfile folder missing",
		"unknown": "unknown has no local path",
	} {
		pick(m, target{path: "build/tickets/N-0001.md", repo: repo})
		pressS(m)
		if noteOf(m) != want || len(f.runs)+len(f.fgs) != 0 || m.handing {
			t.Errorf("%s: note %q runs %v", repo, noteOf(m), f.runs)
		}
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("the folder was created")
	}
}

// A relative registry path is refused like no path: no stat, no process.
func TestShellRelativePathRefused(t *testing.T) {
	var f fakeHost
	m, root := shellModel(t, &f, func(h *Host) { h.Tmux = "1" })
	addRepo(t, root, "rel", "rel/dir")
	pick(m, target{path: "build/tickets/N-0001.md", repo: "rel"})
	pressS(m)
	if noteOf(m) != "rel has no local path" || len(f.runs)+len(f.fgs) != 0 || m.handing {
		t.Errorf("note %q runs %v fgs %v", noteOf(m), f.runs, f.fgs)
	}
}

func TestShellSplitsThroughModel(t *testing.T) {
	dir := "/w/d"
	cases := []struct {
		name string
		set  func(*Host)
		want Argv
	}{
		{"tmux", func(h *Host) { h.Tmux = "1" }, Argv{"tmux", "split-window", "-h", "-c", dir}},
		{"zellij", func(h *Host) { h.Zellij = "0" }, Argv{"zellij", "action", "new-pane", "--direction", "right", "--cwd", dir}},
		{"rex", func(h *Host) { h.RexBlock = "block:abc" }, Argv{"rex", "split", "--block=block:abc", "--split", "right", "-c", dir}},
		{"wezterm", func(h *Host) { h.WezTermPane = "3" }, Argv{"wezterm", "cli", "split-pane", "--right", "--cwd", dir}},
	}
	for _, c := range cases {
		var f fakeHost
		m, _ := shellModel(t, &f, c.set)
		d := t.TempDir()
		root := m.root
		addRepo(t, root, "d", d)
		c.want[len(c.want)-1] = d
		pick(m, target{path: "build/tickets/N-0001.md", repo: "d"})
		before := []any{m.tab, m.tabs[m.tab].sel, len(m.stack)}
		_, cmd := m.Update(keyMsg("s"))
		msgs := run(m, cmd)
		if len(f.runs) != 1 || !reflect.DeepEqual(f.runs[0], c.want) || len(f.fgs) != 0 {
			t.Errorf("%s: runs %q fgs %q", c.name, f.runs, f.fgs)
		}
		// AC19: no reload, state equal, handing cleared.
		for _, msg := range msgs {
			if _, ok := msg.(loaded); ok {
				t.Errorf("%s: reloaded", c.name)
			}
		}
		after := []any{m.tab, m.tabs[m.tab].sel, len(m.stack)}
		if !reflect.DeepEqual(before, after) || m.handing || noteOf(m) != "" {
			t.Errorf("%s: state %v -> %v, handing %v, note %q", c.name, before, after, m.handing, noteOf(m))
		}
		// AC27: a failed split names the tool and the cause, and nothing else runs.
		for _, e := range []error{errors.New("not found"), exitErr{1}, errors.New("rex timed out")} {
			f2 := fakeHost{runErr: e}
			m2, _ := shellModel(t, &f2, c.set)
			addRepo(t, m2.root, "d", d)
			pick(m2, target{path: "build/tickets/N-0001.md", repo: "d"})
			pressS(m2)
			got := noteOf(m2)
			if !strings.HasPrefix(got, "could not open a pane: "+c.want[0]+": ") || !strings.HasSuffix(got, e.Error()) || len(f2.fgs) != 0 || m2.handing {
				t.Errorf("%s: note %q", c.name, got)
			}
		}
	}
}

func TestShellSuspend(t *testing.T) {
	cases := []struct {
		name string
		set  func(*Host)
		want Argv
	}{
		{"SHELL (AC20)", func(h *Host) { h.Shell = "/bin/zsh" }, Argv{"/bin/zsh"}},
		{"NVIM only", func(h *Host) { h.Nvim = "/tmp/nvim.sock"; h.Shell = "/bin/zsh" }, Argv{"/bin/zsh"}},
		{"no SHELL (AC21)", func(h *Host) {}, Argv{"/bin/sh"}},
		{"windows (AC22)", func(h *Host) { h.GOOS = "windows"; h.Shell = "/bin/zsh"; h.Comspec = `C:\Windows\system32\cmd.exe` }, Argv{`C:\Windows\system32\cmd.exe`}},
		{"windows, no COMSPEC", func(h *Host) { h.GOOS = "windows"; h.Shell = "/bin/zsh" }, Argv{"cmd.exe"}},
	}
	for _, c := range cases {
		var f fakeHost
		m, _ := shellModel(t, &f, c.set)
		d := t.TempDir()
		addRepo(t, m.root, "d", d)
		pick(m, target{path: "build/tickets/N-0001.md", repo: "d"})
		_, cmd := m.Update(keyMsg("s"))
		msgs := run(m, cmd)
		if len(f.fgs) != 1 || !reflect.DeepEqual(f.fgs[0], c.want) || f.fgDirs[0] != Dir(d) || len(f.runs) != 0 {
			t.Errorf("%s: fgs %q dirs %q runs %q", c.name, f.fgs, f.fgDirs, f.runs)
		}
		// AC23: the view and open levels are read again.
		n := 0
		for _, msg := range msgs {
			if _, ok := msg.(loaded); ok {
				n++
			}
		}
		if n == 0 || m.handing || noteOf(m) != "" {
			t.Errorf("%s: loaded %d handing %v note %q", c.name, n, m.handing, noteOf(m))
		}
	}
}

func TestShellExitAndStartFailure(t *testing.T) {
	for _, c := range []struct {
		err  error
		note string
	}{
		{nil, ""},
		{exitErr{3}, ""}, // AC24
		{errors.New("no such shell"), "shell failed: no such shell"}, // AC25
	} {
		f := fakeHost{fgErr: c.err}
		m, _ := shellModel(t, &f, nil)
		addRepo(t, m.root, "d", t.TempDir())
		pick(m, target{path: "build/tickets/N-0001.md", repo: "d"})
		msgs := run(m, func() tea.Msg { _, c := m.Update(keyMsg("s")); return tea.BatchMsg{c} })
		if noteOf(m) != c.note || m.handing {
			t.Errorf("%v: note %q handing %v", c.err, noteOf(m), m.handing)
		}
		reloaded := false
		for _, msg := range msgs {
			if _, ok := msg.(loaded); ok {
				reloaded = true
			}
		}
		if !reloaded {
			t.Errorf("%v: no reload", c.err)
		}
	}
}

func TestShellNoHostAndInFlight(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)
	pick(m, target{strip: true, change: "S-0002"})
	pressS(m)
	if noteOf(m) != "no way to open a shell here" || m.handing {
		t.Errorf("note %q", noteOf(m))
	}
	// AC32: a second s, or e, while one is in flight starts nothing.
	var f fakeHost
	m, _ = shellModel(t, &f, func(h *Host) { h.Tmux = "1" })
	pick(m, target{strip: true, change: "S-0002"})
	_, c1 := m.Update(keyMsg("s"))
	if c1 == nil || !m.handing {
		t.Fatal("not in flight")
	}
	_, c2 := m.Update(keyMsg("s"))
	_, c3 := m.Update(keyMsg("e"))
	if c2 != nil || c3 != nil {
		t.Error("a second hand-off started")
	}
	run(m, c1)
	if len(f.runs) != 1 || m.handing {
		t.Errorf("runs %v handing %v", f.runs, m.handing)
	}
	// And e in flight blocks s.
	pick(m, target{path: "build/tickets/N-0001.md"})
	m.handing = true
	if _, c := m.Update(keyMsg("s")); c != nil {
		t.Error("s ran during e")
	}
}

func TestShellNoteClearsOnNextKey(t *testing.T) {
	var f fakeHost
	m, _ := shellModel(t, &f, func(h *Host) { h.Tmux = "1" })
	pick(m, target{path: "x.md"})
	pressS(m)
	if noteOf(m) == "" {
		t.Fatal("no note")
	}
	press(m, "j")
	if noteOf(m) != "" {
		t.Errorf("note stays: %q", noteOf(m))
	}
}

func TestShellNotesDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, n := range []string{noteNoRepo, noteNoPath, noteNoFolder, notePane, noteShellFail, noteNoShell, noteCannotRead} {
		if seen[n] {
			t.Errorf("duplicate note %q", n)
		}
		seen[n] = true
	}
}

// AC33: a hostile repo name shows escaped in the note, and a hostile folder
// reaches the runner unchanged.
func TestShellHostileNames(t *testing.T) {
	var f fakeHost
	m, _ := shellModel(t, &f, func(h *Host) { h.Tmux = "1" })
	pick(m, target{path: "x.md", repo: "a\u202eb\x1b[2Jc"})
	pressS(m)
	got := noteOf(m)
	if strings.ContainsAny(got, "\x1b\u202e") || !strings.Contains(got, `\x1b[2J`) || len(f.runs) != 0 {
		t.Errorf("note %q", got)
	}
	d := filepath.Join(t.TempDir(), "r\u202ex y")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	addRepo(t, m.root, "d", d)
	pick(m, target{path: "x.md", repo: "d"})
	pressS(m)
	if len(f.runs) != 1 || f.runs[0][len(f.runs[0])-1] != d {
		t.Errorf("runs %q, want folder %q", f.runs, d)
	}
}

// viewState is the selection, scroll and open stack, to compare around a key.
func viewState(m *Model) []any {
	ts := &m.tabs[m.tab]
	var stack []key
	for _, l := range m.stack {
		stack = append(stack, l.path, l.change)
	}
	return []any{m.tab, ts.sel, ts.scroll, len(m.stack), stack}
}

// AC3: a build row whose repo is the "(no repo)" sentinel, built by
// buildTargets, gives the no-repo note and starts nothing.
func TestShellSentinelRepoRow(t *testing.T) {
	var f fakeHost
	m, _ := shellModel(t, &f, func(h *Host) { h.Tmux = "1" })
	v := viewrules.View{}
	v.Build.Columns.Draft = []viewrules.Row{{Ticket: "build/tickets/N-0001.md", Repo: "(no repo)"}}
	tg := buildTargets(v)["build/tickets/N-0001.md"]
	if tg.repo != "" {
		t.Fatalf("repo %q", tg.repo)
	}
	pick(m, tg)
	pressS(m)
	if noteOf(m) != "no repo for this item" || len(f.runs)+len(f.fgs) != 0 || m.handing {
		t.Errorf("note %q runs %v fgs %v", noteOf(m), f.runs, f.fgs)
	}
}

// AC23: after a shell exits 0, selection, scroll and the open stack are as
// before s, and the view and levels are read again.
func TestShellExitKeepsViewState(t *testing.T) {
	var f fakeHost
	m, _ := shellModel(t, &f, nil)
	addRepo(t, m.root, "d", t.TempDir())
	pick(m, target{path: "build/tickets/N-0001.md", repo: "d"})
	feed(m, enter(m))
	before := viewState(m)
	if len(m.stack) == 0 {
		t.Fatal("no stack")
	}
	msgs := pressS(m)
	if len(f.fgs) != 1 {
		t.Fatalf("fgs %v", f.fgs)
	}
	if after := viewState(m); !reflect.DeepEqual(before, after) {
		t.Errorf("state %v -> %v", before, after)
	}
	n := 0
	for _, msg := range msgs {
		if _, ok := msg.(loaded); ok {
			n++
		}
	}
	if n == 0 || noteOf(m) != "" {
		t.Errorf("loaded %d note %q", n, noteOf(m))
	}
}

// AC27: a failed split leaves selection, scroll and stack alone and never
// calls Foreground.
func TestShellFailedSplitKeepsViewState(t *testing.T) {
	sets := map[string]func(*Host){
		"tmux":    func(h *Host) { h.Tmux = "1" },
		"zellij":  func(h *Host) { h.Zellij = "0" },
		"rex":     func(h *Host) { h.RexBlock = "b" },
		"wezterm": func(h *Host) { h.WezTermPane = "3" },
	}
	for name, set := range sets {
		f := fakeHost{runErr: errors.New("boom")}
		m, _ := shellModel(t, &f, set)
		addRepo(t, m.root, "d", t.TempDir())
		pick(m, target{path: "build/tickets/N-0001.md", repo: "d"})
		feed(m, enter(m))
		before := viewState(m)
		pressS(m)
		if len(f.fgs) != 0 || len(f.runs) != 1 || !strings.Contains(noteOf(m), "boom") {
			t.Errorf("%s: runs %v fgs %v note %q", name, f.runs, f.fgs, noteOf(m))
		}
		if after := viewState(m); !reflect.DeepEqual(before, after) {
			t.Errorf("%s: state %v -> %v", name, before, after)
		}
	}
}

// AC28: two failures in a row show only the latest note.
func TestShellLatestNoteOnly(t *testing.T) {
	var f fakeHost
	m, root := shellModel(t, &f, func(h *Host) { h.Tmux = "1" })
	addRepo(t, root, "nopath", "")
	addRepo(t, root, "gone", filepath.Join(t.TempDir(), "gone"))
	pick(m, target{path: "x.md", repo: "nopath"})
	pressS(m)
	pick(m, target{path: "x.md", repo: "gone"})
	pressS(m)
	if got := noteOf(m); got != "gone folder missing" {
		t.Errorf("note %q", got)
	}
}

// tmux reads formats in -c, so # is doubled there only. Rex gets the block as
// one --block= element, even when the value starts with a dash.
func TestSplitArgvHashAndDash(t *testing.T) {
	for _, d := range []Dir{"/w/a#b", "/w/#(x)"} {
		want := strings.ReplaceAll(string(d), "#", "##")
		if got := splitArgv(viaTmux, Host{}, d); got[len(got)-1] != want {
			t.Errorf("tmux %q: %q, want %q", d, got[len(got)-1], want)
		}
		for _, m := range []method{viaZellij, viaWezTerm} {
			if got := splitArgv(m, Host{}, d); got[len(got)-1] != string(d) {
				t.Errorf("%v %q: %q", m, d, got[len(got)-1])
			}
		}
		if got := splitArgv(viaRex, Host{RexBlock: "b"}, d); got[len(got)-1] != string(d) {
			t.Errorf("rex %q: %q", d, got[len(got)-1])
		}
	}
	got := splitArgv(viaRex, Host{RexBlock: "-x --evil"}, "/w/d")
	if want := (Argv{"rex", "split", "--block=-x --evil", "--split", "right", "-c", "/w/d"}); !reflect.DeepEqual(got, want) {
		t.Errorf("rex dash: %q", got)
	}
}
