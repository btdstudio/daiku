package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/watch"
)

// Tests that close the gaps QA found in the S-0051 AC map.

const changeDir = "build/api/changes/S-0002/"

// stripOver opens the strip of build S-0002 on a workspace whose change folder
// holds the given files, and returns the model and root.
func stripOver(t *testing.T, names ...string) (*Model, string) {
	t.Helper()
	root := closedWorkspace(t)
	for _, n := range names {
		writeFile(t, root, changeDir+n, "# "+n+"\n")
	}
	m := open(t, root, 100, 30)
	m.stack = nil
	m.seq++
	m.stack = append(m.stack, level{kind: lvReading, tok: m.seq, title: shown.Lit("S-0002"), ticket: doneBuild, change: "S-0002"})
	feed(m, m.readStrip("S-0002", m.seq))
	if m.top().kind != lvStrip {
		t.Fatalf("kind %v", m.top().kind)
	}
	return m, root
}

func lineKeys(ls []line) []key {
	var out []key
	for _, i := range selectable(ls) {
		out = append(out, ls[i].key)
	}
	return out
}

// AC4: r keeps the strip's selection and scroll.
func TestReloadKeyKeepsStripSelectionAndScroll(t *testing.T) {
	var names []string
	for i := 10; i < 40; i++ {
		names = append(names, "f"+strconv.Itoa(i)+".md")
	}
	m, _ := stripOver(t, names...)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	s := &m.top().strip
	keys := lineKeys(s.lines)
	if len(keys) < 25 {
		t.Fatalf("only %d rows", len(keys))
	}
	s.sel = keys[20]
	s.scroll = 0
	s.reveal(m.bodyH())
	sel, scroll := s.sel, s.scroll
	if scroll == 0 {
		t.Fatal("fixture: strip did not scroll")
	}
	_, c := m.Update(keyMsg("r"))
	run(m, c)
	s = &m.top().strip
	if m.top().kind != lvStrip || s.sel != sel || s.scroll != scroll {
		t.Errorf("kind %v sel %q scroll %d, want %q %d", m.top().kind, s.sel, s.scroll, sel, scroll)
	}
}

// AC8: a board keeps its place across a reload, and flip passes the selection.
func TestReloadBoardFocusFollowsAndModesKept(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	ts := &m.tabs[tabBuild]
	ts.sel = draftPath
	press(m, "v")
	if ts.mode != modeBoard || ts.brd.cols[ts.bd.focus].name != "draft" || ts.bd.cols[ts.bd.focus].sel != draftPath {
		t.Fatalf("board: mode %v focus %d", ts.mode, ts.bd.focus)
	}
	makeReady(t, root)
	batch(m)
	ts = &m.tabs[tabBuild]
	f := ts.bd.focus
	if ts.mode != modeBoard || ts.brd.cols[f].name != "ready" || ts.bd.cols[f].sel != draftPath {
		t.Errorf("focus did not follow: mode %v col %q sel %q", ts.mode, ts.brd.cols[f].name, ts.bd.cols[f].sel)
	}
	if m.tabs[tabPlan].mode != modeList {
		t.Error("the Plan tab left list mode")
	}
	press(m, "v")
	if ts.mode != modeList || ts.sel != draftPath {
		t.Errorf("flip back: mode %v sel %q", ts.mode, ts.sel)
	}
	// Plan in board mode, Build in list mode: each keeps its own.
	press(m, "tab", "v")
	batch(m)
	if m.tabs[tabPlan].mode != modeBoard || m.tabs[tabBuild].mode != modeList {
		t.Errorf("modes after reload: plan %v build %v", m.tabs[tabPlan].mode, m.tabs[tabBuild].mode)
	}
}

// AC8: an unseen board after a reload takes its first focus as a fresh one does.
func TestReloadUnseenBoardFirstV(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	m.tabs[tabBuild].sel = draftPath
	makeReady(t, root)
	batch(m)
	if m.tabs[tabBuild].bd.seen {
		t.Fatal("the reload marked the board seen")
	}
	press(m, "v")
	fresh := open(t, root, 120, 40)
	fresh.tabs[tabBuild].sel = draftPath
	press(fresh, "v")
	a, b := m.tabs[tabBuild].bd, fresh.tabs[tabBuild].bd
	if a.focus != b.focus || a.first != b.first || !a.seen || len(a.cols) != len(b.cols) {
		t.Fatalf("after reload %+v, fresh %+v", a, b)
	}
	for i := range a.cols {
		if a.cols[i] != b.cols[i] {
			t.Errorf("col %d: %+v vs %+v", i, a.cols[i], b.cols[i])
		}
	}
}

// AC10: with a file open over a strip, a vanished change notes the strip and
// the file re-reads on its own; the return and a gone selection.
func TestRereadVanishedChangeWithFileOpen(t *testing.T) {
	m, root := stripOver(t, "requirements.md", "design.md", "tasks.md")
	keys := lineKeys(m.top().strip.lines)
	var designAt int = -1
	for i, k := range keys {
		if strings.HasSuffix(string(k), "design.md") {
			designAt = i
		}
	}
	if designAt < 0 {
		t.Fatalf("no design.md row in %v", keys)
	}
	m.top().strip.sel = keys[designAt]
	feed(m, enter(m))
	if len(m.stack) != 2 || m.top().kind != lvFile {
		t.Fatalf("depth %d kind %v", len(m.stack), m.top().kind)
	}
	sel := m.stack[0].strip.sel
	st, _ := os.ReadFile(filepath.Join(root, "STATE.json"))
	editState(t, root, func(ch map[string]map[string]any) { delete(ch, "S-0002") })
	writeFile(t, root, string(m.top().path), "# changed MARK\n")
	batch(m)
	if len(m.stack) != 2 || m.stack[0].kind != lvNote || !m.stack[0].errFirst {
		t.Fatalf("strip level: depth %d kind %v errFirst %v", len(m.stack), m.stack[0].kind, m.stack[0].errFirst)
	}
	if l := m.top(); l.kind != lvFile || !strings.Contains(shownText(l), "changed MARK") {
		t.Errorf("file level: kind %v text %q", l.kind, shownText(l))
	}
	// The change returns: the strip is back, selection by path.
	if err := os.WriteFile(filepath.Join(root, "STATE.json"), st, 0o644); err != nil {
		t.Fatal(err)
	}
	batch(m)
	if m.stack[0].kind != lvStrip || m.stack[0].strip.sel != sel || m.top().kind != lvFile {
		t.Errorf("back: kind %v sel %q want %q", m.stack[0].kind, m.stack[0].strip.sel, sel)
	}

	// The selected file is gone when the change returns: the nearest row.
	editState(t, root, func(ch map[string]map[string]any) { delete(ch, "S-0002") })
	batch(m)
	if m.stack[0].kind != lvNote {
		t.Fatal("strip is not a note")
	}
	old := lineKeys(m.stack[0].strip.lines)
	at := -1
	for i, k := range old {
		if k == sel {
			at = i
		}
	}
	if at < 0 {
		t.Fatal("selection not in the old strip")
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(string(sel)))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "STATE.json"), st, 0o644); err != nil {
		t.Fatal(err)
	}
	batch(m)
	now := lineKeys(m.stack[0].strip.lines)
	want := now[min(at, len(now)-1)]
	if m.stack[0].kind != lvStrip || m.stack[0].strip.sel != want || want == sel {
		t.Errorf("kind %v sel %q, want %q (old row %d of %d)", m.stack[0].kind, m.stack[0].strip.sel, want, at, len(now))
	}
}

// AC12: after watchEnded only the status line differs.
func TestWatchEndedChangesOnlyStatus(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	body := func(s string) string { return s[:strings.LastIndex(strings.TrimRight(s, "\n"), "\n")] }
	check := func(what string) {
		t.Helper()
		before, tab, sels, depth := plain(m), m.tab, [2]key{m.tabs[0].sel, m.tabs[1].sel}, len(m.stack)
		m.Update(watchEnded{})
		after := plain(m)
		if body(after) != body(before) {
			t.Errorf("%s: the frame body changed", what)
		}
		if !strings.Contains(after, "live updates off") || strings.Contains(before, "live updates off") {
			t.Errorf("%s: status line: %q", what, after[strings.LastIndex(strings.TrimRight(after, "\n"), "\n"):])
		}
		if m.tab != tab || sels != [2]key{m.tabs[0].sel, m.tabs[1].sel} || len(m.stack) != depth {
			t.Errorf("%s: tab, selection or stack changed", what)
		}
		m.liveOff = false
	}
	check("list")
	openList(m, draftPath)
	if len(m.stack) == 0 {
		t.Fatal("nothing opened")
	}
	check("detail")
}

// AC13: ten triggers during a view read, one of them r: the open file is
// forced to read again and exactly one more view read starts.
func TestTriggersDuringReadForceOpenFile(t *testing.T) {
	m, _ := mdWorkspace(t, "docs/a.md")
	calls := 0
	old := renderMarkdown
	renderMarkdown = func(raw []byte, w int, links bool) ([]shown.Shown, shown.Fallback) {
		calls++
		return old(raw, w, links)
	}
	defer func() { renderMarkdown = old }()
	openFile(m, "docs/a.md")
	before := &m.top().wrapped[0]
	var msgs []tea.Msg
	for i := 0; i < 10; i++ {
		var c tea.Cmd
		if i == 3 {
			_, c = m.Update(keyMsg("r"))
		} else {
			_, c = m.Update(watchBatch{})
		}
		msgs = append(msgs, flatten(c)...)
	}
	if loadedCount(msgs) != 1 {
		t.Fatalf("%d view reads started by the triggers, want 1", loadedCount(msgs))
	}
	more := 0
	for _, msg := range msgs {
		_, c := m.Update(msg)
		more += loadedCount(run(m, c))
	}
	if more != 1 {
		t.Errorf("%d more view reads, want 1", more)
	}
	if m.viewBusy || m.viewAgain {
		t.Errorf("viewBusy %v viewAgain %v", m.viewBusy, m.viewAgain)
	}
	l := m.top()
	if calls == 0 || &l.wrapped[0] == before || l.force || l.rtok != 0 || !l.hasSum {
		t.Errorf("file not forced: renders %d, force %v rtok %d", calls, l.force, l.rtok)
	}
}

// AC14: the first line from the watcher is a reload, and it shows a change
// made after Init's read.
func TestFirstLineShowsChangeAfterInit(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := New(root, testEnv())
	reads := 0
	for _, msg := range flatten(m.Init()) {
		if l, ok := msg.(loaded); ok {
			reads++
			m.Update(l)
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if reads != 1 || inColumn(m, "ready") {
		t.Fatalf("reads %d, ready %v", reads, inColumn(m, "ready"))
	}
	swapWatch(t, fakeWatch(func(emit func(watch.Event) error) {
		makeReady(t, root)
		_ = emit(watch.Event{ReloadAll: true})
	}))
	ch := make(chan tea.Msg, 4)
	stop := StartLive(func(msg tea.Msg) { ch <- msg }, root)
	defer stop()
	b, ok := recvMsg(t, ch).(watchBatch)
	if !ok || !b.all {
		t.Fatalf("first message %#v", b)
	}
	_, c := m.Update(b)
	reads += loadedCount(run(m, c))
	if reads != 2 {
		t.Errorf("Compute ran %d times, want 2", reads)
	}
	if !inColumn(m, "ready") {
		t.Error("the change does not show after the first line")
	}
}

// AC22: Enter on the last ticket opens it, as without the block; j stays.
func TestWarningsBlockEnterOnLastTicket(t *testing.T) {
	opened := func(ws []outcome.Warning) (key, key, int) {
		m := open(t, copyFixture(t, "next-mixed"), 100, 30)
		if ws != nil {
			m.Update(loaded{view: m.view, warns: ws})
			if !strings.Contains(plain(m), "Warnings") {
				t.Fatal("no Warnings block")
			}
		}
		ts := &m.tabs[tabBuild]
		keys := lineKeys(ts.lines)
		ts.sel = keys[len(keys)-1]
		last := ts.sel
		press(m, "j", "j")
		if ts.sel != last {
			t.Errorf("j moved to %q", ts.sel)
		}
		c := enter(m)
		if c == nil || len(m.stack) != 1 {
			t.Fatalf("Enter on %q opened %d levels", last, len(m.stack))
		}
		l := m.top()
		return last, l.path + l.change, len(flatten(c))
	}
	k0, t0, n0 := opened(nil)
	k1, t1, n1 := opened([]outcome.Warning{{Message: "adr folder unreadable"}})
	if k0 != k1 || t0 != t1 || n0 != n1 || t1 == "" {
		t.Errorf("without block %q -> %q (%d), with block %q -> %q (%d)", k0, t0, n0, k1, t1, n1)
	}
}
