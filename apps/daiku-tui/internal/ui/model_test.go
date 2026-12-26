package ui

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func isQuit(c tea.Cmd) bool {
	if c == nil {
		return false
	}
	_, ok := c().(tea.QuitMsg)
	return ok
}

func TestTabsHelpAndQuit(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)
	if m.tab != tabBuild {
		t.Fatal("start tab is not Build")
	}
	press(m, "tab")
	if m.tab != tabPlan {
		t.Error("Tab did not switch to Plan")
	}
	press(m, "tab")
	if m.tab != tabBuild {
		t.Error("Tab did not switch back")
	}
	press(m, "?")
	if !m.help {
		t.Fatal("? did not open help")
	}
	// Keys other than ?, Esc, q and Ctrl-C do nothing in help.
	sel := m.tabs[tabBuild].sel
	press(m, "tab", "j", "G", "pgdown")
	if m.tab != tabBuild || m.tabs[tabBuild].sel != sel || !m.help {
		t.Error("a key acted while help was open")
	}
	press(m, "?")
	if m.help {
		t.Error("? did not close help")
	}
	press(m, "?", "esc")
	if m.help {
		t.Error("Esc did not close help")
	}
	press(m, "esc")
	if m.help {
		t.Error("Esc opened help")
	}
	for _, k := range []key{"q", "ctrl+c"} {
		_, c := m.Update(keyMsg(k))
		if !isQuit(c) {
			t.Errorf("%q did not quit", k)
		}
	}
	press(m, "?")
	if _, c := m.Update(keyMsg("q")); !isQuit(c) {
		t.Error("q did not quit from help")
	}
}

// bigWorkspace is next-mixed plus n extra ready tickets, so lists scroll.
func bigWorkspace(t *testing.T, n int) string {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("N-%04d", 200+i)
		body := "---\nschema: 1\nid: " + id + "\ntype: task\ntitle: Extra ticket " + id + " with a long enough title\nrepo: api\nlabels: []\nstatus: ready\n---\n\nbody\n"
		if err := os.WriteFile(filepath.Join(root, "build", "tickets", id+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func selectableKeys(ts *tabState) []key {
	var out []key
	for _, l := range ts.lines {
		if l.selectable {
			out = append(out, l.key)
		}
	}
	return out
}

func TestMovesSkipHeadersAndStopAtEnds(t *testing.T) {
	m := open(t, bigWorkspace(t, 40), 120, 40)
	ts := &m.tabs[tabBuild]
	all := selectableKeys(ts)
	if ts.sel != all[0] {
		t.Fatalf("starts on %q, want the first row %q", ts.sel, all[0])
	}
	press(m, "k", "up")
	if ts.sel != all[0] {
		t.Error("moved above the first row")
	}
	var seen []key
	for i := 0; i < len(all)+5; i++ {
		if len(seen) == 0 || seen[len(seen)-1] != ts.sel {
			seen = append(seen, ts.sel)
		}
		press(m, "j")
	}
	if fmt.Sprint(seen) != fmt.Sprint(all) {
		t.Errorf("down visits %v, want %v", seen, all)
	}
	press(m, "g")
	if ts.sel != all[0] || ts.scroll != 0 {
		t.Errorf("g: sel %q scroll %d", ts.sel, ts.scroll)
	}
	press(m, "G")
	if ts.sel != all[len(all)-1] {
		t.Errorf("G: sel %q", ts.sel)
	}
	press(m, "home")
	if ts.sel != all[0] {
		t.Error("Home did not select the first row")
	}
	press(m, "end")
	if ts.sel != all[len(all)-1] {
		t.Error("End did not select the last row")
	}
	press(m, "g", "pgdown")
	if ts.sel != all[m.bodyH()] {
		t.Errorf("PgDn moved to %q, want row %d (%q)", ts.sel, m.bodyH(), all[m.bodyH()])
	}
	press(m, "pgup")
	if ts.sel != all[0] {
		t.Errorf("PgUp: %q", ts.sel)
	}
	press(m, "g", " ")
	if ts.sel != all[m.bodyH()] {
		t.Error("space did not page down")
	}
}

func TestSelectionKeptPerTab(t *testing.T) {
	m := open(t, bigWorkspace(t, 40), 120, 40)
	press(m, "j", "j", "j")
	build := m.tabs[tabBuild]
	press(m, "tab", "j")
	plan := m.tabs[tabPlan]
	press(m, "tab")
	if m.tabs[tabBuild].sel != build.sel || m.tabs[tabBuild].scroll != build.scroll {
		t.Error("Build selection or scroll lost across Tab")
	}
	press(m, "tab")
	if m.tabs[tabPlan].sel != plan.sel {
		t.Error("Plan selection lost across Tab")
	}
}

func selectedVisible(m *Model) bool {
	for _, l := range strings.Split(plain(m), "\n") {
		if strings.HasPrefix(l, "> ") {
			return true
		}
	}
	return false
}

func TestSmallWindows(t *testing.T) {
	for _, sz := range []size{{30, 10}, {39, 20}, {40, 19}} {
		m := open(t, copyFixture(t, "next-mixed"), sz.w, sz.h)
		got := plain(m)
		checkWidths(t, "small", got, sz.w, sz.h)
		if !strings.HasPrefix(got, "window too small") {
			t.Errorf("%v: %q", sz, got)
		}
		sel := m.tabs[tabBuild].sel
		press(m, "tab", "j", "?")
		if m.tab != tabBuild || m.tabs[tabBuild].sel != sel || m.help {
			t.Errorf("%v: a key acted when too small", sz)
		}
		if _, c := m.Update(keyMsg("q")); !isQuit(c) {
			t.Errorf("%v: q did not quit", sz)
		}
		if _, c := m.Update(keyMsg("ctrl+c")); !isQuit(c) {
			t.Errorf("%v: Ctrl-C did not quit", sz)
		}
	}
}

func TestEveryRowReachableAt40x20(t *testing.T) {
	m := open(t, bigWorkspace(t, 40), 40, 20)
	for _, tab := range []tabID{tabBuild, tabPlan} {
		if tab == tabPlan {
			press(m, "tab")
		}
		ts := &m.tabs[tab]
		all := selectableKeys(ts)
		press(m, "g")
		reached := map[key]bool{}
		for i := 0; i <= len(all)+1; i++ {
			reached[ts.sel] = true
			checkWidths(t, "view", plain(m), 40, 20)
			if !selectedVisible(m) {
				t.Fatalf("tab %d: selection %q not visible", tab, ts.sel)
			}
			press(m, "j")
		}
		for _, k := range all {
			if !reached[k] {
				t.Errorf("tab %d: %q not reachable", tab, k)
			}
		}
	}
}

func TestResizeKeepsSelectionVisible(t *testing.T) {
	m := open(t, bigWorkspace(t, 60), 120, 40)
	press(m, "G")
	send(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	if !selectedVisible(m) {
		t.Error("selection lost after shrinking")
	}
	checkWidths(t, "resized", plain(m), 40, 20)
	press(m, "g")
	send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if !selectedVisible(m) {
		t.Error("selection lost after growing")
	}
	press(m, "G")
	send(m, tea.WindowSizeMsg{Width: 30, Height: 10})
	send(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	if !selectedVisible(m) {
		t.Error("selection lost after too small and back")
	}
}

func TestReadErrorShown(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	if err := os.WriteFile(filepath.Join(root, "STATE.json"), []byte("{\x1b[31m broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := open(t, root, 120, 40)
	if m.err == nil {
		t.Fatal("Compute did not fail")
	}
	got := plain(m)
	if !strings.Contains(got, "Cannot read the workspace") || !strings.Contains(got, "read error") {
		t.Errorf("no error shown:\n%s", got)
	}
	if strings.Contains(m.View().Content, "\x1b[31m broken") {
		t.Error("raw ESC from the error reached the screen")
	}
	press(m, "?")
	if !m.help {
		t.Error("? does not work after an error")
	}
	press(m, "?", "tab")
	if m.tab != tabPlan {
		t.Error("Tab does not work after an error")
	}
	press(m, "tab", "v")
	if m.tabs[tabBuild].mode != modeBoard {
		t.Error("v does not toggle after an error")
	}
	got = plain(m)
	if !strings.Contains(got, "Cannot read the workspace") {
		t.Errorf("no error block on the board:\n%s", got)
	}
	if strings.Contains(m.View().Content, "\x1b[31m broken") {
		t.Error("raw ESC from the error reached the board")
	}
	press(m, "h", "l", "j", "?")
	if !m.help {
		t.Error("? does not work on an error board")
	}
	press(m, "?", "tab")
	if m.tab != tabPlan {
		t.Error("Tab does not work on an error board")
	}
	if _, c := m.Update(keyMsg("q")); !isQuit(c) {
		t.Error("q does not quit after an error")
	}
}

// TestHostileBoardBytes is TestHostileBytes for the boards (AC20).
func TestHostileBoardBytes(t *testing.T) {
	m := open(t, hostileBoardWorkspace(t), 120, 40)
	var all string
	for _, tab := range []string{"build", "plan"} {
		if tab == "plan" {
			press(m, "tab")
		}
		press(m, "v")
		for i := 0; i < 16; i++ {
			raw := m.View().Content
			rest := sgr.ReplaceAllString(raw, "")
			if strings.ContainsRune(rest, 0x1b) || strings.ContainsRune(rest, 0x202e) || !utf8.ValidString(rest) {
				t.Fatalf("%s: raw ESC, U+202E or invalid UTF-8 in %q", tab, rest)
			}
			for _, r := range rest {
				if r < 0x20 && r != '\n' {
					t.Fatalf("%s: control %U in the render", tab, r)
				}
			}
			all += plain(m)
			if i < 8 {
				press(m, "h")
			} else {
				press(m, "l")
			}
		}
	}
	for _, want := range []string{`\x1b[31mred`, `ap\x1b[2Ji`, `9-evil\x1b[2J`} {
		if !strings.Contains(all, want) {
			t.Errorf("hostile text %q not shown escaped on a board", want)
		}
	}
}

// TestHostileBytes scans the unstripped render (AC7): once the viewer's own
// SGR is removed, no ESC, no U+202E and no invalid UTF-8 remains.
func TestHostileBytes(t *testing.T) {
	m := open(t, hostileWorkspace(t), wide, 40)
	for _, tab := range []string{"build", "plan"} {
		if tab == "plan" {
			press(m, "tab")
		}
		raw := m.View().Content
		if !strings.Contains(raw, "\x1b[") {
			t.Fatal("expected the viewer's own styling in the raw render")
		}
		rest := sgr.ReplaceAllString(raw, "")
		if strings.ContainsRune(rest, 0x1b) {
			t.Errorf("%s: raw ESC in the render: %q", tab, rest)
		}
		if strings.ContainsRune(rest, 0x202e) {
			t.Errorf("%s: raw U+202E in the render", tab)
		}
		if !utf8.ValidString(rest) {
			t.Errorf("%s: invalid UTF-8 in the render", tab)
		}
		for _, r := range rest {
			if r < 0x20 && r != '\n' {
				t.Errorf("%s: control %U in the render", tab, r)
			}
		}
	}
	got := plain(m)
	press(m, "tab")
	got += plain(m)
	for _, want := range []string{`\x1b[31mred`, `\u202egnp.exe`, `ap\x1b[2Ji`, `\x1b[2J\u202eplan`, `\x1b[41m\u202ex`, `\x1b[7m\u202ex`, "N-0102\\u202e.md"} {
		if !strings.Contains(got, want) {
			t.Errorf("hostile text %q not shown escaped", want)
		}
	}
	if !strings.Contains(got, "bad ") || strings.Contains(got, "byte\ttab") {
		t.Error("tab should show as a space")
	}
}

// TestReadOnly presses every bound key, Enter included, runs every command
// each press returns, and checks no file changed, by content and modification
// time. It does so on every item kind: a ticket file, a build and a plan
// strip, a file from a strip, an idea and an ADR (AC16, AC25). Watch batches,
// full batches (what r does) and ticks run between the presses, once in each
// state the viewer reaches in a workspace (AC17).
func TestReadOnly(t *testing.T) {
	snap := func(root string) map[string]string {
		out := map[string]string{}
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, _ := os.ReadFile(p)
			info, _ := d.Info()
			rel, _ := filepath.Rel(root, p)
			out[rel] = fmt.Sprintf("%x %s", sha256.Sum256(b), info.ModTime().Format(time.RFC3339Nano))
			return nil
		})
		return out
	}
	drain := run // the package helper: runs a command and what it returns
	// run presses k and runs the command it returns, to the end.
	run := func(m *Model, k key) {
		_, c := m.Update(keyMsg(k))
		drain(m, c)
	}
	// reloads delivers the live triggers, a batch, a full batch and a tick, once
	// in each state the viewer is in.
	var seen map[string]bool
	reloads := func(m *Model) {
		s := stateOf(m)
		if seen[s] {
			return
		}
		seen[s] = true
		for _, msg := range []tea.Msg{watchBatch{}, watchBatch{all: true}, reloadTick{}} {
			_, c := m.Update(msg)
			drain(m, c)
		}
	}
	everyKey := func(m *Model) {
		for _, b := range bindings {
			if b.action == actQuit {
				continue
			}
			for _, k := range b.keys {
				run(m, k)
				reloads(m) // AC17: reloads between the key presses
			}
		}
	}
	items := 0
	for _, ws := range []string{"next-mixed", "ideas", "adrs"} {
		root := copyFixture(t, ws)
		before := snap(root)
		seen = map[string]bool{}
		var f fakeHost
		m := open(t, root, 120, 40).WithHost(f.host("", "", "", "linux"))
		everyKey(m) // the original sweep, with no item opened
		for tab := range m.tabs {
			var ks []string
			for k := range m.tabs[tab].targets {
				ks = append(ks, string(k))
			}
			sort.Strings(ks)
			for _, k := range ks {
				items++
				m = open(t, root, 120, 40).WithHost(f.host("", "", "", "linux"))
				if tab == int(tabPlan) {
					run(m, "tab")
				}
				m.tabs[tab].sel = key(k)
				run(m, "enter")
				everyKey(m)
				// A file from a strip: down to a row, Enter, then every key.
				m = open(t, root, 120, 40).WithHost(f.host("", "", "", "linux"))
				if tab == int(tabPlan) {
					run(m, "tab")
				}
				m.tabs[tab].sel = key(k)
				run(m, "enter")
				run(m, "j")
				run(m, "enter")
				everyKey(m)
			}
		}
		m.Update(keyMsg("q"))
		after := snap(root)
		if len(before) != len(after) {
			t.Fatalf("%s: file count %d -> %d", ws, len(before), len(after))
		}
		for p, v := range before {
			if after[p] != v {
				t.Errorf("%s: %s changed", ws, p)
			}
		}
	}
	if items < 10 {
		t.Errorf("only %d items opened", items)
	}
}

func TestLoadingBeforeRead(t *testing.T) {
	m := New(copyFixture(t, "next-mixed"), testEnv())
	got := shown.Plain(m.View().Content)
	if !strings.Contains(got, "Build") || !strings.Contains(got, "Loading") {
		t.Errorf("first frame:\n%s", got)
	}
}
