package ui

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

func TestNvimExpr(t *testing.T) {
	got, ok := nvimExpr("/w/a'b c|%.md")
	if !ok {
		t.Fatal("not ok")
	}
	want := vimExpr(`execute((winnr('#') == 0 ? 'belowright split' : 'wincmd p | drop') .. ' ' .. fnameescape('/w/a''b c|%.md'))`)
	if got != want {
		t.Errorf("got %s", got)
	}
	if !strings.Contains(string(got), "fnameescape(") {
		t.Error("no fnameescape")
	}
	for _, p := range []absPath{"/a\nb", "/a\x1bb", "/a\x7fb", "/a\x00b"} {
		if _, ok := nvimExpr(p); ok {
			t.Errorf("%q: ok", p)
		}
	}
}

func TestNvimArgv(t *testing.T) {
	got := nvimArgv("/tmp/s", "1 + 1")
	want := Argv{"nvim", "--server", "/tmp/s", "--remote-expr", "1 + 1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestWords(t *testing.T) {
	cases := []struct {
		in   envValue
		want Argv
		ok   bool
	}{
		{"vi -u NONE", Argv{"vi", "-u", "NONE"}, true},
		{`"C:\Program Files\ed.exe" -w`, Argv{`C:\Program Files\ed.exe`, "-w"}, true},
		{`a"b c"d`, Argv{"ab cd"}, true},
		{`'a "b" c' x`, Argv{`a "b" c`, "x"}, true},
		{"a\t\tb  c", Argv{"a", "b", "c"}, true},
		{`a\ b`, Argv{`a\`, "b"}, true},
		{`$HOME ~`, Argv{"$HOME", "~"}, true},
		{`""`, Argv{""}, true},
		{"", Argv{}, true},
		{" \t ", Argv{}, true},
		{`vi "a`, nil, false},
		{`vi 'a`, nil, false},
	}
	for _, c := range cases {
		got, ok := words(c.in)
		if ok != c.ok || (ok && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("%q: got %q %v, want %q %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestOpenerArgv(t *testing.T) {
	cases := []struct {
		goos osName
		abs  absPath
		want Argv
	}{
		{"darwin", "/w/a b.md", Argv{"open", "-t", "/w/a b.md"}},
		{"linux", "/w/a b.md", Argv{"xdg-open", "/w/a b.md"}},
		{"freebsd", "/w/x", Argv{"xdg-open", "/w/x"}},
		{"openbsd", "/w/x", Argv{"xdg-open", "/w/x"}},
		{"netbsd", "/w/x", Argv{"xdg-open", "/w/x"}},
		{"windows", `C:\w\a b.md`, Argv{`C:\w\a b.md`}},
	}
	for _, c := range cases {
		got, why := openerArgv(c.goos, c.abs, false)
		if why != refuseNone || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q %q", c.goos, got, why)
		}
	}
	for _, goos := range []osName{"plan9", "js", ""} {
		if got, why := openerArgv(goos, "/x", false); got != nil || why == refuseNone {
			t.Errorf("%s: got %q %q", goos, got, why)
		}
	}
}

func TestOpenerWindowsRefusals(t *testing.T) {
	for _, c := range []string{"%", "^", "&", "|", "<", ">", ",", ";", "=", "\n", "\x1b", "\x7f"} {
		got, why := openerArgv("windows", absPath(`C:\w\a`+c+`b.md`), false)
		if got != nil || why != refuseChars {
			t.Errorf("%q: got %q %q", c, got, why)
		}
	}
	// The type is checked first.
	if got, why := openerArgv("windows", `C:\w\a&b.py`, false); got != nil || why != refuseType {
		t.Errorf("refused type with &: got %q %q", got, why)
	}
	// Other systems pass the same names through as one element.
	got, why := openerArgv("linux", "/w/a&b|c%d,e;f=g", false)
	if why != refuseNone || got[len(got)-1] != "/w/a&b|c%d,e;f=g" {
		t.Errorf("got %q %q", got, why)
	}
}

// AC23: no argv starts a shell, cmd included.
func TestNoShell(t *testing.T) {
	paths := []absPath{"/w/a b.md", `C:\w\a b.md`, "/w/'x'.md"}
	for _, goos := range []osName{"darwin", "linux", "freebsd", "openbsd", "netbsd", "windows"} {
		for _, p := range paths {
			argv, _ := openerArgv(goos, p, false)
			if argv == nil {
				continue
			}
			switch argv[0] {
			case "sh", "bash", "zsh", "cmd":
				t.Errorf("%s: shell %q", goos, argv)
			}
			if argv[len(argv)-1] != string(p) {
				t.Errorf("%s: path not last element: %q", goos, argv)
			}
		}
	}
	expr, _ := nvimExpr("/w/a")
	if a := nvimArgv("s", expr); a[0] != "nvim" {
		t.Errorf("nvim argv %q", a)
	}
}

// nvimEval runs expr in the Neovim at sock and returns its output.
func nvimEval(t *testing.T, sock, expr string) string {
	t.Helper()
	out, err := exec.Command("nvim", "--server", sock, "--remote-expr", expr).CombinedOutput()
	if err != nil {
		t.Fatalf("remote-expr %s: %v: %s", expr, err, out)
	}
	return strings.TrimSpace(string(out))
}

// AC12: a headless nvim opens exactly the named file and keeps the terminal.
func TestNvimHeadless(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file names with | are not legal on Windows")
	}
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("nvim not on PATH")
	}
	sockDir, err := os.MkdirTemp("", "nv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "s")
	cmd := exec.Command("nvim", "--clean", "--headless", "--listen", sock, "-c", "terminal")
	cmd.Env = append(os.Environ(), "HOME="+sockDir, "XDG_CONFIG_HOME="+sockDir, "XDG_DATA_HOME="+sockDir, "XDG_STATE_HOME="+sockDir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("nvim socket never appeared")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// The socket can exist a moment before nvim serves it.
	for {
		if out, err := exec.Command("nvim", "--server", sock, "--remote-expr", "1").CombinedOutput(); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("nvim not serving: %v: %s", err, out)
		}
		time.Sleep(20 * time.Millisecond)
	}

	dir := t.TempDir()
	first := filepath.Join(dir, `a'b c|%.md`)
	second := filepath.Join(dir, "other.md")
	for _, f := range []string{first, second} {
		if err := os.WriteFile(f, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	open := func(f string) {
		t.Helper()
		expr, ok := nvimExpr(absPath(f))
		if !ok {
			t.Fatal("expr refused")
		}
		nvimEval(t, sock, string(expr))
	}
	// Window buffer names, one per window, as a Vim list literal.
	names := `join(map(range(1, winnr('$')), 'fnamemodify(bufname(winbufnr(v:val)), ":p")'), "\n")`
	terms := `len(filter(map(range(1, winnr('$')), 'bufname(winbufnr(v:val))'), 'v:val =~# "^term://"'))`

	open(first)
	if got := nvimEval(t, sock, `fnamemodify(bufname('%'), ':p')`); got != first {
		t.Fatalf("current buffer %q, want %q", got, first)
	}
	if got := nvimEval(t, sock, `winnr('$')`); got != "2" {
		t.Fatalf("windows %s, want 2", got)
	}
	if got := nvimEval(t, sock, terms); got != "1" {
		t.Fatalf("terminal windows %s, want 1\n%s", got, nvimEval(t, sock, names))
	}

	// Back to the terminal window, then a second file lands in the other one.
	nvimEval(t, sock, `execute('wincmd p')`)
	if got := nvimEval(t, sock, `bufname('%') =~# '^term://'`); got != "1" {
		t.Fatalf("not in the terminal window")
	}
	open(second)
	if got := nvimEval(t, sock, `fnamemodify(bufname('%'), ':p')`); got != second {
		t.Fatalf("current buffer %q, want %q", got, second)
	}
	if got := nvimEval(t, sock, `winnr('$')`); got != "2" {
		t.Fatalf("windows %s, want 2", got)
	}
	if got := nvimEval(t, sock, terms); got != "1" {
		t.Fatalf("terminal windows %s, want 1", got)
	}
}

// fakeHost records the argv of each method and returns scripted errors. No
// process starts.
type fakeHost struct {
	runs, starts, fgs, opens         []Argv
	fgDirs                           []Dir
	runErr, startErr, fgErr, openErr error
}

func (f *fakeHost) host(nvim, visual, editor, goos string) Host {
	return Host{
		Nvim: nvim, Visual: visual, Editor: editor, GOOS: goos,
		Run:   func(a Argv) error { f.runs = append(f.runs, a); return f.runErr },
		Start: func(a Argv) error { f.starts = append(f.starts, a); return f.startErr },
		Open:  func(a Argv) error { f.opens = append(f.opens, a); return f.openErr },
		Foreground: func(a Argv, d Dir, cb func(error) tea.Msg) tea.Cmd {
			f.fgs = append(f.fgs, a)
			f.fgDirs = append(f.fgDirs, d)
			return func() tea.Msg { return cb(f.fgErr) }
		},
	}
}

// handModel is a model on the next-mixed workspace with the fake host, on the
// Build tab with k selected.
func handModel(t *testing.T, f *fakeHost, nvim, visual, editor, goos string, k key) (*Model, string) {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40).WithHost(f.host(nvim, visual, editor, goos))
	m.tabs[m.tab].sel = k
	return m, root
}

// settle runs c and feeds each hand-off message back until no command is left.
// It returns the reload command an editor's exit gave, if any.
func settle(m *Model, c tea.Cmd) (last tea.Cmd) {
	for c != nil {
		msg := c()
		switch msg.(type) {
		case handoffChecked, editorDone, openerFailed, openerStarted:
			_, c = m.Update(msg)
			if _, ok := msg.(editorDone); ok {
				return c
			}
		default:
			return last
		}
	}
	return last
}

// pressE presses e and settles the hand-off.
func pressE(m *Model) tea.Cmd {
	_, c := m.Update(keyMsg("e"))
	return settle(m, c)
}

func noteIs(m *Model) string { return text(m.note, 200) }

func abs(root string, k key) string { return filepath.Join(root, filepath.FromSlash(string(k))) }

func TestEKeyInTable(t *testing.T) {
	n := 0
	for _, b := range bindings {
		for _, k := range b.keys {
			if k == "e" {
				n++
				if b.action != actEdit || text(b.help, 80) != "open in the editor" {
					t.Errorf("row %v", b)
				}
			}
		}
	}
	if n != 1 {
		t.Errorf("e appears %d times", n)
	}
	var all string
	for _, l := range helpLines() {
		all += text(l, 80) + "\n"
	}
	if !strings.Contains(all, "open in the editor") {
		t.Error("help lacks e")
	}
}

func TestEFileInViewerWins(t *testing.T) { // AC3
	f := &fakeHost{}
	m, root := handModel(t, f, "", "", "", "linux", readyFile)
	openList(m, readyFile)
	m.tabs[m.tab].sel = draftFile
	pressE(m)
	if len(f.starts) != 1 || f.starts[0][1] != abs(root, readyFile) {
		t.Errorf("starts %v", f.starts)
	}
}

func TestEListTargets(t *testing.T) { // AC4
	f := &fakeHost{}
	m, root := handModel(t, f, "", "", "", "linux", draftFile)
	pressE(m)
	if len(f.starts) != 1 || f.starts[0][1] != abs(root, draftFile) {
		t.Fatalf("draft: %v", f.starts)
	}
	// A build row hands off its ticket file.
	m.tabs[m.tab].sel = doneBuild
	if tg := m.tabs[m.tab].targets[doneBuild]; !tg.strip || tg.ticket == "" {
		t.Fatalf("target %+v", tg)
	}
	pressE(m)
	if len(f.starts) != 2 || f.starts[1][1] != abs(root, doneBuild) {
		t.Errorf("build row: %v", f.starts)
	}
	// An idea and an ADR on the Plan tab.
	m.tab = tabPlan
	pk := firstKey(m.tabs[tabPlan].lines)
	m.tabs[tabPlan].targets[pk] = target{path: readyFile}
	m.tabs[tabPlan].sel = pk
	pressE(m)
	if len(f.starts) < 3 || f.starts[len(f.starts)-1][1] != abs(root, readyFile) {
		t.Errorf("plan file: %v", f.starts)
	}
}

func TestEStripFile(t *testing.T) { // AC5
	f := &fakeHost{}
	m, root := stripOver(t, "a.md", "b.md")
	m.host = f.host("", "", "", "linux")
	s := &m.top().strip
	want := s.sel
	pressE(m)
	if len(f.starts) != 1 || f.starts[0][1] != abs(root, want) {
		t.Errorf("starts %v, want %s", f.starts, want)
	}
	if len(m.stack) != 1 {
		t.Error("stack changed")
	}
}

func TestENoPreviewFile(t *testing.T) { // AC6
	f := &fakeHost{}
	m, root := handModel(t, f, "", "", "", "linux", readyFile)
	writeFile(t, root, "docs/bin.dat", "ab\xff\xfecd")
	m.tabs[m.tab].targets[readyFile] = target{path: "docs/bin.dat"}
	openList(m, readyFile)
	if m.top().kind != lvNote {
		t.Fatalf("kind %v", m.top().kind)
	}
	pressE(m)
	if len(f.starts) != 1 {
		t.Errorf("starts %v", f.starts)
	}
}

func TestEFolderAndMissing(t *testing.T) { // AC7, AC8
	f := &fakeHost{}
	m, root := handModel(t, f, "n.sock", "vi", "", "linux", readyFile)
	writeFile(t, root, "docs/x.md", "x")
	m.tabs[m.tab].targets[readyFile] = target{path: "docs"}
	pressE(m)
	if got := noteIs(m); got != "docs is a folder" {
		t.Errorf("note %q", got)
	}
	m.tabs[m.tab].targets[readyFile] = target{path: "docs/gone.md"}
	pressE(m)
	if got := noteIs(m); got != "docs/gone.md is missing" {
		t.Errorf("note %q", got)
	}
	if len(f.runs)+len(f.starts)+len(f.fgs) != 0 {
		t.Errorf("a process started: %v %v %v", f.runs, f.starts, f.fgs)
	}
}

func TestENothingToOpen(t *testing.T) { // AC9
	f := &fakeHost{}
	m, _ := handModel(t, f, "", "", "", "linux", "no-such-row")
	pressE(m)
	if got := noteIs(m); got != "nothing to open" {
		t.Errorf("note %q", got)
	}
	// A plan row has a strip, no file.
	m.tab = tabPlan
	for k, tg := range m.tabs[tabPlan].targets {
		if tg.strip && tg.ticket == "" {
			m.tabs[tabPlan].sel = k
			m.note = shown.Lit("")
			pressE(m)
			if got := noteIs(m); got != "nothing to open" {
				t.Errorf("plan row: %q", got)
			}
			break
		}
	}
	if len(f.runs)+len(f.starts)+len(f.fgs) != 0 {
		t.Error("a process started")
	}
}

func TestENoHost(t *testing.T) {
	m, _ := handModel(t, &fakeHost{}, "", "", "", "linux", readyFile)
	m.host = Host{}
	pressE(m)
	if got := noteIs(m); got != "no way to open files here" {
		t.Errorf("note %q", got)
	}
	// Part of a host: no panic, a note.
	m.host = Host{Visual: "vi"}
	pressE(m)
	if got := noteIs(m); got != "no way to open files here" {
		t.Errorf("note %q", got)
	}
}

func TestENvimArgv(t *testing.T) { // AC10
	f := &fakeHost{}
	m, root := handModel(t, f, "/tmp/n.sock", "vi", "", "linux", readyFile)
	c := pressE(m)
	if len(f.runs) != 1 || len(f.starts)+len(f.fgs) != 0 {
		t.Fatalf("runs %v starts %v fgs %v", f.runs, f.starts, f.fgs)
	}
	a := f.runs[0]
	if len(a) != 5 || a[0] != "nvim" || a[1] != "--server" || a[2] != "/tmp/n.sock" || a[3] != "--remote-expr" {
		t.Fatalf("argv %q", a)
	}
	if !strings.Contains(a[4], "wincmd p | drop") || !strings.Contains(a[4], "fnameescape('"+abs(root, readyFile)+"')") {
		t.Errorf("expr %s", a[4])
	}
	if c != nil || noteIs(m) != "" {
		t.Errorf("follow-up %v note %q", c != nil, noteIs(m))
	}
}

func TestENvimFailsThenEditor(t *testing.T) { // AC13, AC21
	f := &fakeHost{runErr: errors.New("exit status 2"), fgErr: errors.New("exit status 1")}
	m, root := handModel(t, f, "/tmp/n.sock", "", "vi", "linux", readyFile)
	_, c := m.Update(keyMsg("e"))
	_, c = m.Update(c())
	if got := noteIs(m); got != "Neovim hand-off failed: exit status 2" {
		t.Errorf("note %q", got)
	}
	m.Update(c()) // the editor exits
	if len(f.fgs) != 1 || !reflect.DeepEqual(f.fgs[0], Argv{"vi", abs(root, readyFile)}) {
		t.Errorf("fgs %v", f.fgs)
	}
	if len(f.fgDirs) != 1 || f.fgDirs[0] != "" {
		t.Errorf("e passed a folder: %q", f.fgDirs)
	}
	// The editor then fails: only the latest note shows (AC21).
	pressE(m)
	if got := noteIs(m); got != "editor failed: exit status 1" {
		t.Errorf("note %q", got)
	}
	if strings.Contains(plain(m), "Neovim hand-off") {
		t.Error("the first note is still shown")
	}
}

func TestENvimControlCharFallsThrough(t *testing.T) { // D3
	f := &fakeHost{}
	m, root := handModel(t, f, "/tmp/n.sock", "", "vi", "linux", readyFile)
	m.tabs[m.tab].targets[readyFile] = target{path: "docs/a.md"}
	writeFile(t, root, "docs/a.md", "x")
	hostile := "docs/a\x01.md"
	if os.PathSeparator == '/' {
		writeFile(t, root, hostile, "x")
		m.tabs[m.tab].targets[readyFile] = target{path: key(hostile)}
		pressE(m)
		if len(f.runs) != 0 || len(f.fgs) != 1 {
			t.Errorf("runs %v fgs %v", f.runs, f.fgs)
		}
		if got := noteIs(m); !strings.HasPrefix(got, "Neovim hand-off failed: path has a control character") {
			t.Errorf("note %q", got)
		}
	}
}

func TestEEditorWords(t *testing.T) { // AC14, AC15
	f := &fakeHost{}
	m, root := handModel(t, f, "", "", `vi -u NONE`, "linux", readyFile)
	pressE(m)
	if len(f.fgs) != 1 || !reflect.DeepEqual(f.fgs[0], Argv{"vi", "-u", "NONE", abs(root, readyFile)}) {
		t.Errorf("fgs %v", f.fgs)
	}
	if len(f.runs)+len(f.starts) != 0 {
		t.Error("another method ran")
	}
	f2 := &fakeHost{}
	m, _ = handModel(t, f2, "", "a", "b", "linux", readyFile)
	pressE(m)
	if len(f2.fgs) != 1 || f2.fgs[0][0] != "a" {
		t.Errorf("fgs %v", f2.fgs)
	}
}

func TestEEditorUnreadable(t *testing.T) {
	f := &fakeHost{}
	m, _ := handModel(t, f, "", `"vi`, "", "linux", readyFile)
	pressE(m)
	if got := noteIs(m); got != "can't read $VISUAL" {
		t.Errorf("note %q", got)
	}
	m, _ = handModel(t, f, "", "", `'vi`, "linux", readyFile)
	pressE(m)
	if got := noteIs(m); got != "can't read $EDITOR" {
		t.Errorf("note %q", got)
	}
	if len(f.fgs)+len(f.starts)+len(f.runs) != 0 {
		t.Error("a process started")
	}
}

func TestEConfiguredEditorOverridesEnv(t *testing.T) { // AC2
	f := &fakeHost{}
	m, root := handModel(t, f, "/tmp/n.sock", "vis", "ed", "linux", readyFile)
	m.editor = envValue(`zed --wait`)
	pressE(m)
	if len(f.fgs) != 1 || !reflect.DeepEqual(f.fgs[0], Argv{"zed", "--wait", abs(root, readyFile)}) {
		t.Fatalf("fgs %v", f.fgs)
	}
	if len(f.runs)+len(f.starts) != 0 {
		t.Fatalf("runs %v starts %v", f.runs, f.starts)
	}
}

func TestEConfiguredEditorFailureReloads(t *testing.T) { // AC5
	f := &fakeHost{fgErr: errors.New("exit status 1")}
	m, _ := handModel(t, f, "", "", "vi", "linux", readyFile)
	openList(m, readyFile)
	sel, tab, depth, off := m.tabs[m.tab].sel, m.tab, len(m.stack), m.top().off
	m.editor = envValue("zed --wait")
	c := pressE(m)
	if got := noteIs(m); got != "editor failed: exit status 1" {
		t.Fatalf("note %q", got)
	}
	if c == nil || !m.viewBusy {
		t.Fatal("no reload after configured editor failure")
	}
	if m.tabs[m.tab].sel != sel || m.tab != tab || len(m.stack) != depth || m.top().off != off || m.top().path != readyFile {
		t.Error("selection moved")
	}
}

func TestEEditorExitReloads(t *testing.T) { // AC16, AC17
	f := &fakeHost{}
	m, _ := handModel(t, f, "", "", "vi", "linux", readyFile)
	openList(m, readyFile)
	sel, tab, depth, off := m.tabs[m.tab].sel, m.tab, len(m.stack), m.top().off
	c := pressE(m)
	if c == nil || !m.viewBusy {
		t.Error("no reload after the editor")
	}
	if m.tabs[m.tab].sel != sel || m.tab != tab || len(m.stack) != depth || m.top().off != off || m.top().path != readyFile {
		t.Error("state changed")
	}
	if noteIs(m) != "" {
		t.Errorf("note %q after a clean exit", noteIs(m))
	}
	f.fgErr = errors.New("exit status 7")
	m.viewBusy = false
	pressE(m)
	if got := noteIs(m); got != "editor failed: exit status 7" {
		t.Errorf("note %q", got)
	}
	if !strings.Contains(plain(m), "editor failed: exit status 7") {
		t.Error("status line lacks the note")
	}
}

func TestEOpenerPerOS(t *testing.T) { // AC18, AC19
	for goos, want := range map[string][]string{
		"darwin":  {"open", "-t"},
		"linux":   {"xdg-open"},
		"windows": {},
	} {
		f := &fakeHost{}
		m, root := handModel(t, f, "", "", "", goos, readyFile)
		c := pressE(m)
		if c != nil {
			t.Errorf("%s: a command came back (suspend or reload)", goos)
		}
		w := append(append(Argv{}, want...), abs(root, readyFile))
		got, other := f.starts, f.opens
		if goos == "windows" {
			got, other = f.opens, f.starts
		}
		if len(got) != 1 || !reflect.DeepEqual(got[0], w) {
			t.Errorf("%s: opened %v, want %v", goos, got, w)
		}
		if len(f.fgs)+len(f.runs)+len(other) != 0 {
			t.Errorf("%s: another method ran", goos)
		}
	}
	f := &fakeHost{startErr: errors.New("not found")}
	m, _ := handModel(t, f, "", "", "", "linux", readyFile)
	pressE(m)
	if got := noteIs(m); got != "could not start xdg-open: not found" {
		t.Errorf("note %q", got)
	}
	m, _ = handModel(t, f, "", "", "", "plan9", readyFile)
	pressE(m)
	if got := noteIs(m); got != "no opener for this system" {
		t.Errorf("note %q", got)
	}
	// On Windows a failed open names the path, and a host with no Open says so.
	f = &fakeHost{openErr: errors.New("no association")}
	m, root := handModel(t, f, "", "", "", "windows", readyFile)
	pressE(m)
	want := text(noteJoin(shown.Lit("could not start "), shown.Show(abs(root, readyFile)), shown.Lit(": no association")), 1000)
	if got := text(m.note, 1000); got != want || m.handing {
		t.Errorf("failed open: note %q, want %q", got, want)
	}
	m.host.Open = nil
	pressE(m)
	if got := noteIs(m); got != "no way to open files here" || len(f.starts) != 0 {
		t.Errorf("no Open: note %q starts %v", got, f.starts)
	}
	f = &fakeHost{}
	m, _ = handModel(t, f, "", "", "", "windows", readyFile)
	m.tabs[m.tab].targets[readyFile] = target{path: "docs/a%b.md"}
	writeFile(t, m.root, "docs/a%b.md", "x")
	pressE(m)
	if len(f.opens) != 0 || !strings.Contains(noteIs(m), "characters") {
		t.Errorf("windows refusal: opens %d note %q", len(f.opens), noteIs(m))
	}
}

func TestENoteClearsOnAnyKey(t *testing.T) { // AC20
	f := &fakeHost{}
	m, _ := handModel(t, f, "", "", "", "linux", "no-such-row")
	pressE(m)
	if noteIs(m) == "" {
		t.Fatal("no note")
	}
	if !strings.Contains(plain(m), "nothing to open") {
		t.Error("the note is not on the status line")
	}
	m.tabs[m.tab].sel = firstKey(m.tabs[m.tab].lines)
	before := m.tabs[m.tab].sel
	press(m, "j")
	if noteIs(m) != "" || strings.Contains(plain(m), "nothing to open") {
		t.Error("the note survived a key")
	}
	if m.tabs[m.tab].sel == before {
		t.Error("the key did not act")
	}
}

func TestEHostileNames(t *testing.T) { // AC24
	f := &fakeHost{runErr: errors.New("bad \x1b[31m end")}
	name := "docs/a\u202eb.md"
	m, root := handModel(t, f, "/tmp/n.sock", "", "", "linux", readyFile)
	writeFile(t, root, name, "x")
	m.tabs[m.tab].targets[readyFile] = target{path: key(name)}
	pressE(m)
	got := m.note
	if strings.ContainsAny(text(got, 200), "\x1b\u202e") {
		t.Errorf("raw escape in note %q", text(got, 200))
	}
	if !strings.Contains(text(got, 200), "Neovim hand-off failed: bad ") {
		t.Errorf("note %q", text(got, 200))
	}
	if len(f.runs) != 1 || !strings.Contains(f.runs[0][4], "fnameescape('"+abs(root, key(name))+"')") {
		t.Errorf("path changed in argv: %v", f.runs)
	}
	m.tabs[m.tab].targets[readyFile] = target{path: "docs/gone\x1b[2Jx.md"}
	pressE(m)
	// Windows refuses the name itself (invalid syntax), so the stat fails
	// with "cannot check" rather than "is missing". Either way it's escaped.
	want := "is missing"
	if runtime.GOOS == "windows" {
		want = "cannot check"
	}
	if strings.ContainsAny(text(m.note, 200), "\x1b") || !strings.Contains(text(m.note, 200), want) {
		t.Errorf("missing note %q", text(m.note, 200))
	}
}

// snapshot maps each file under root to its bytes and mtime.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		out[p] = string(b) + "\x00" + fi.ModTime().String()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEChangesNoFile(t *testing.T) { // AC22
	for _, c := range []struct{ name, nvim, visual string }{
		{"nvim", "n.sock", ""},
		{"editor", "", "vi"},
		{"opener", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeHost{}
			m, root := handModel(t, f, c.nvim, c.visual, "", "linux", readyFile)
			before := snapshot(t, root)
			pressE(m)
			if len(f.runs)+len(f.starts)+len(f.fgs) == 0 {
				t.Fatal("host not called")
			}
			after := snapshot(t, root)
			if !reflect.DeepEqual(before, after) {
				t.Error("a file changed")
			}
		})
	}
}

func TestESecondPressWhileInFlight(t *testing.T) {
	f := &fakeHost{}
	m, _ := handModel(t, f, "", "", "", "linux", draftFile)
	_, c1 := m.Update(keyMsg("e"))
	if c1 == nil || !m.handing {
		t.Fatal("no check command")
	}
	_, c2 := m.Update(keyMsg("e"))
	if c2 != nil || noteIs(m) != "" {
		t.Errorf("second e: cmd %v note %q", c2 != nil, noteIs(m))
	}
	settle(m, c1)
	if m.handing || len(f.starts) != 1 {
		t.Errorf("handing %v starts %v", m.handing, f.starts)
	}
	pressE(m)
	if len(f.starts) != 2 {
		t.Errorf("e after the opener: starts %v", f.starts)
	}
}

func TestEClearsAfterEveryEnd(t *testing.T) {
	// A failed opener, a note (missing file), an editor exit.
	f := &fakeHost{startErr: errors.New("boom")}
	m, _ := handModel(t, f, "", "", "", "linux", draftFile)
	pressE(m)
	if m.handing {
		t.Error("stuck after a failed opener")
	}
	m.tabs[m.tab].targets[draftFile] = target{path: "docs/gone.md"}
	pressE(m)
	if m.handing {
		t.Error("stuck after a note")
	}
	m.host = f.host("", "vi", "", "linux")
	m.tabs[m.tab].targets[draftFile] = target{path: draftFile}
	pressE(m)
	if m.handing || len(f.fgs) != 1 {
		t.Errorf("stuck after editor: %v %v", m.handing, f.fgs)
	}
	pressE(m)
	if len(f.fgs) != 2 {
		t.Errorf("e did not work again: %v", f.fgs)
	}
}

func TestOpenerProgramRefusals(t *testing.T) { // D13
	// Windows takes only the listed types, read from the last element.
	for _, n := range []string{`C:\w\a.md`, `C:\w\a.MARKDOWN`, `C:\w\a.Txt`, `C:\w\.json`, `C:\w\a.YAML`, `C:/w/a.yml`, `C:\w\a.toml. .`} {
		if got, why := openerArgv("windows", absPath(n), false); got == nil || why != refuseNone {
			t.Errorf("%s: got %q %q", n, got, why)
		}
	}
	for _, n := range []string{`C:\w\a.py`, `C:\w\a.png`, `C:\w\.gitignore`, `C:\w.md\a`, `C:\w\bat`, `C:\w\x.bat.`, `C:\w\README.BAT`, `C:\w\x.Lnk`, `C:\w\a.exe`} {
		if got, why := openerArgv("windows", absPath(n), false); got != nil || why != refuseType {
			t.Errorf("%s: got %q %q", n, got, why)
		}
	}
	for _, goos := range []osName{"linux", "freebsd"} {
		for _, n := range []absPath{"/w/a.desktop", "/w/a.DESKTOP"} {
			if got, why := openerArgv(goos, n, false); got != nil || why != refuseProgram {
				t.Errorf("%s %s: got %q %q", goos, n, got, why)
			}
		}
		if got, why := openerArgv(goos, "/w/a", true); got != nil || why != refuseProgram {
			t.Errorf("%s exec: got %q %q", goos, got, why)
		}
		if got, why := openerArgv(goos, "/w/a.md", false); got == nil || why != refuseNone {
			t.Errorf("%s plain: got %q %q", goos, got, why)
		}
	}
	// macOS and Windows ignore the execute bit.
	for _, goos := range []osName{"darwin", "windows"} {
		if got, why := openerArgv(goos, "/w/a.md", true); got == nil || why != refuseNone {
			t.Errorf("%s exec bit: got %q %q", goos, got, why)
		}
	}
	// The opener's refusal is a note and starts nothing; an editor is not affected.
	f := &fakeHost{}
	m, root := handModel(t, f, "", "", "", "windows", readyFile)
	writeFile(t, root, "docs/README.BAT", "x")
	m.tabs[m.tab].targets[readyFile] = target{path: "docs/README.BAT"}
	pressE(m)
	if got := noteIs(m); got != "won't open this file type; set $EDITOR" || len(f.opens) != 0 {
		t.Errorf("note %q opens %v", got, f.opens)
	}
	f = &fakeHost{}
	m, root = handModel(t, f, "", "", "vi", "windows", readyFile)
	writeFile(t, root, "docs/README.BAT", "x")
	m.tabs[m.tab].targets[readyFile] = target{path: "docs/README.BAT"}
	pressE(m)
	if len(f.fgs) != 1 {
		t.Errorf("editor did not take a .BAT: %v", f.fgs)
	}
	if runtime.GOOS != "windows" {
		f = &fakeHost{}
		m, root = handModel(t, f, "", "", "", "linux", readyFile)
		writeFile(t, root, "docs/run.md", "x")
		if err := os.Chmod(filepath.Join(root, "docs/run.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		m.tabs[m.tab].targets[readyFile] = target{path: "docs/run.md"}
		pressE(m)
		if got := noteIs(m); got != "won't open a program; set $EDITOR" || len(f.starts) != 0 {
			t.Errorf("exec file: note %q starts %v", got, f.starts)
		}
		if err := os.Chmod(filepath.Join(root, "docs/run.md"), 0o644); err != nil {
			t.Fatal(err)
		}
		pressE(m)
		if len(f.starts) != 1 {
			t.Errorf("plain file: starts %v note %q", f.starts, noteIs(m))
		}
	}
}

func TestHandoffGuards(t *testing.T) { // D12
	f := &fakeHost{}
	m, root := handModel(t, f, "", "vi", "", "linux", readyFile)
	writeFile(t, root, "docs/real/f.md", "x")
	writeFile(t, root, "docs/a/b", "x")
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	links := true
	if err := os.Symlink(outside, filepath.Join(root, "docs/link.md")); err != nil {
		links = false
	} else if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "docs/linkdir")); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path, note string
		needLinks  bool
	}{
		{"../x", "../x is outside the workspace", false},
		{"/etc/passwd", "/etc/passwd is outside the workspace", false},
		{"docs/a/./b", "docs/a/./b is outside the workspace", false},
		{"docs//a/b", "docs//a/b is outside the workspace", false},
		{".", ". is outside the workspace", false},
		{`docs\..\..\x`, `docs\..\..\x is outside the workspace`, false},
		{"docs/link.md", "docs/link.md goes through a symlink", true},
		{"docs/linkdir/secret.md", "docs/linkdir/secret.md goes through a symlink", true},
	}
	for _, c := range cases {
		if c.needLinks && !links {
			continue
		}
		m.tabs[m.tab].targets[readyFile] = target{path: key(c.path)}
		pressE(m)
		if got := noteIs(m); got != c.note {
			t.Errorf("%s: note %q, want %q", c.path, got, c.note)
		}
	}
	if len(f.runs)+len(f.starts)+len(f.fgs) != 0 {
		t.Errorf("a process started: %v %v %v", f.runs, f.starts, f.fgs)
	}
	// A regular file passes (Lstat), with backslashes read as slashes.
	m.tabs[m.tab].targets[readyFile] = target{path: `docs\real\f.md`}
	pressE(m)
	if len(f.fgs) != 1 || f.fgs[0][len(f.fgs[0])-1] != abs(root, "docs/real/f.md") {
		t.Errorf("regular file: fgs %v note %q", f.fgs, noteIs(m))
	}
}
