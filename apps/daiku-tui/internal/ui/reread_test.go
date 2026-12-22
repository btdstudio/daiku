package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

// batch delivers a plain watch batch and every result it starts.
func batch(m *Model) []tea.Msg { return run(m, m.reload(false)) }

// held runs c and returns its messages undelivered.
func held(c tea.Cmd) []tea.Msg { return flatten(c) }

func deliver(m *Model, msgs []tea.Msg) {
	for _, msg := range msgs {
		run(m, func() tea.Msg { return msg })
	}
}

func jsonArray(n int) string {
	var b strings.Builder
	b.WriteString("[")
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "%d", i)
	}
	b.WriteString("]")
	return b.String()
}

func items(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "- item %d\n", i)
	}
	return b.String()
}

// openFile opens rel from a fresh stack and delivers the read.
func openFile(m *Model, rel key) {
	m.stack = nil
	feed(m, m.pushFile(rel))
}

// AC2: a shown file re-reads, keeping its offset.
func TestRereadKeepsOffset(t *testing.T) {
	m, root := mdWorkspace(t)
	writeFile(t, root, "docs/a.txt", lines(200))
	writeFile(t, root, "docs/a.json", jsonArray(200))
	writeFile(t, root, "docs/a.md", "# T\n\n"+items(200))
	for _, rel := range []key{"docs/a.txt", "docs/a.json", "docs/a.md"} {
		openFile(m, rel)
		l := m.top()
		if l.kind != lvFile {
			t.Fatalf("%s: kind %v", rel, l.kind)
		}
		l.off = 40
		old := len(l.wrapped)
		body := lines(150)
		switch {
		case isJSON(rel):
			body = jsonArray(150)
		case isMarkdown(rel):
			body = "# T\n\n" + items(150)
		}
		writeFile(t, root, string(rel), body)
		batch(m)
		l = m.top()
		if l.kind != lvFile || l.off != 40 || len(l.wrapped) >= old || l.rtok != 0 {
			t.Errorf("%s: kind %v off %d lines %d (was %d) rtok %d", rel, l.kind, l.off, len(l.wrapped), old, l.rtok)
		}
		if isJSON(rel) && !strings.Contains(strings.Join(wrappedText(l), "\n"), "149") {
			t.Errorf("%s: new text not shown", rel)
		}
		// Shorter than the offset: clamped.
		short := "x\n"
		if isJSON(rel) {
			short = "[1,2,3]"
		}
		writeFile(t, root, string(rel), short)
		batch(m)
		l = m.top()
		if l.off != max(len(l.wrapped)+endPad-m.fileH(), 0) {
			t.Errorf("%s: off %d not clamped (lines %d)", rel, l.off, len(l.wrapped))
		}
	}
}

func TestRereadFileOverStrip(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 100, 30)
	press(m, "tab")
	openList(m, "1-auth-flow")
	press(m, "j")
	feed(m, enter(m))
	if len(m.stack) != 2 || m.top().kind != lvFile {
		t.Fatalf("stack %d", len(m.stack))
	}
	p := m.top().path
	m.top().off = 1
	writeFile(t, m.root, string(p), "# new body\n\n"+items(100))
	batch(m)
	if len(m.stack) != 2 || m.top().off != 1 || !strings.Contains(shownText(m.top()), "new body") {
		t.Errorf("file over strip not re-read: off %d", m.top().off)
	}
	// Shorter than the offset: clamped.
	writeFile(t, m.root, string(p), "# short\n")
	batch(m)
	if l := m.top(); len(m.stack) != 2 || l.off != max(len(l.wrapped)+endPad-m.fileH(), 0) || !strings.Contains(shownText(l), "short") {
		t.Errorf("file over strip not clamped: off %d lines %d", l.off, len(l.wrapped))
	}
}

// AC3: a removed file becomes a note on the same level.
func TestRereadGone(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	press(m, "tab")
	openList(m, "1-auth-flow")
	press(m, "j")
	feed(m, enter(m))
	p := m.top().path
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(string(p)))); err != nil {
		t.Fatal(err)
	}
	batch(m)
	l := m.top()
	if len(m.stack) != 2 || l.kind != lvNote || l.errFirst {
		t.Fatalf("depth %d kind %v errFirst %v", len(m.stack), l.kind, l.errFirst)
	}
	if got := noteText(l); got != string(p)+"\nNo longer exists" {
		t.Errorf("note %q", got)
	}
	// Still gone at the next batch: the same note, not the core error (R12).
	batch(m)
	if l := m.top(); l.kind != lvNote || l.errFirst || noteText(l) != string(p)+"\nNo longer exists" {
		t.Errorf("second batch: kind %v errFirst %v note %q", l.kind, l.errFirst, noteText(l))
	}
	press(m, "esc")
	if len(m.stack) != 1 || m.top().kind != lvStrip || m.top().strip.sel == "" {
		t.Error("strip below not intact")
	}

	// Hostile names. RLO and U+2028 are legal on every OS; newline and ESC
	// are not on Windows, so that case runs elsewhere only.
	gone := func(name, want string) {
		t.Helper()
		writeFile(t, root, name, "x\n")
		m.stack = nil
		feed(m, m.pushFile(key(name)))
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
		batch(m)
		got := noteText(m.top())
		if m.top().kind != lvNote || !strings.Contains(got, want) || strings.Count(got, "\n") != 1 {
			t.Errorf("hostile note %q, want %q in it", got, want)
		}
		if strings.ContainsAny(got, "\x1b\u202e\u2028") {
			t.Errorf("raw control or bidi in note %q", got)
		}
	}
	gone("docs/a\u202eb\u2028c.txt", `a\u202eb\u2028c`)
	if runtime.GOOS != "windows" {
		gone("docs/a\nb\x1bc.txt", `a\nb`)
	}
}

func TestRereadErrorsGiveNotes(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	writeFile(t, root, "docs/d.txt", "x\n")
	openFile(m, "docs/d.txt")
	abs := filepath.Join(root, "docs", "d.txt")
	os.Remove(abs)
	if err := os.Mkdir(abs, 0o755); err != nil {
		t.Fatal(err)
	}
	batch(m)
	if l := m.top(); l.kind != lvNote || !l.errFirst {
		t.Errorf("directory: kind %v errFirst %v", l.kind, l.errFirst)
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	os.Remove(abs)
	writeFile(t, root, "docs/d.txt", "x\n")
	openFile(m, "docs/d.txt")
	if err := os.Chmod(abs, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(abs, 0o644)
	batch(m)
	if l := m.top(); l.kind != lvNote || !l.errFirst {
		t.Errorf("permission: kind %v errFirst %v", l.kind, l.errFirst)
	}
}

// AC4: unchanged bytes skip the render; r forces it.
func TestRereadSameAndForce(t *testing.T) {
	m, root := mdWorkspace(t, "docs/a.md")
	calls := 0
	old := renderMarkdown
	renderMarkdown = func(raw []byte, w int, links bool) ([]shown.Shown, shown.Fallback) {
		calls++
		return old(raw, w, links)
	}
	defer func() { renderMarkdown = old }()
	openFile(m, "docs/a.md")
	calls = 0
	before := &m.top().wrapped[0]
	batch(m)
	if calls != 0 || &m.top().wrapped[0] != before || m.top().rtok != 0 {
		t.Errorf("plain batch: calls %d", calls)
	}
	run(m, m.reload(true))
	if calls != 1 || &m.top().wrapped[0] == before {
		t.Errorf("forced: calls %d", calls)
	}
	// watchBatch{all:true} is the same as r.
	calls = 0
	run(m, func() tea.Msg { return watchBatch{all: true} })
	if calls != 1 {
		t.Errorf("watchBatch all: calls %d", calls)
	}
	// r, then a plain batch before the result: still rebuilds.
	calls = 0
	msgs := held(m.reload(true))
	msgs = append(msgs, held(m.reload(false))...)
	deliver(m, msgs)
	if calls != 2 || !m.top().hasSum || m.top().force {
		t.Errorf("r then batch: calls %d force %v", calls, m.top().force)
	}
	_ = root
}

func TestRereadStripAndFileBothChanged(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	press(m, "tab")
	openList(m, "1-auth-flow")
	press(m, "j")
	sel := m.top().strip.sel
	feed(m, enter(m))
	p := m.top().path
	writeFile(t, root, string(p), "changed\n")
	press(m, "esc")
	feed(m, enter(m))
	old := &m.stack[0].strip.lines[0]
	m.stack[0].strip.scroll = 0
	run(m, m.reload(true))
	s := m.stack[0]
	if s.kind != lvStrip || s.strip.sel != sel || &s.strip.lines[0] == old || s.rtok != 0 {
		t.Errorf("strip: kind %v sel %q", s.kind, s.strip.sel)
	}
	if len(m.stack) != 2 || !strings.Contains(strings.Join(wrappedText(m.top()), "\n"), "changed") {
		t.Error("file not rebuilt")
	}
}

// AC10: a vanished change gives an error note; its return gives the strip.
func TestRereadVanishedChange(t *testing.T) {
	root := closedWorkspace(t)
	m := open(t, root, 100, 30)
	m.stack = nil
	m.seq++
	m.stack = append(m.stack, level{kind: lvReading, tok: m.seq, title: shown.Lit("S-0002"), ticket: doneBuild, change: "S-0002"})
	feed(m, m.readStrip("S-0002", m.seq))
	if m.top().kind != lvStrip {
		t.Fatalf("kind %v", m.top().kind)
	}
	press(m, "j", "j")
	sel := m.top().strip.sel
	if sel == "" {
		t.Fatal("no selection")
	}
	m.stack[0].strip.scroll = 0
	feed(m, enter(m))
	if len(m.stack) != 2 || m.top().kind != lvReading && m.top().kind != lvFile {
		t.Fatalf("no file level: %d", len(m.stack))
	}
	stateBytes, err := os.ReadFile(filepath.Join(root, "STATE.json"))
	if err != nil {
		t.Fatal(err)
	}
	editState(t, root, func(ch map[string]map[string]any) { delete(ch, "S-0002") })
	batch(m)
	if len(m.stack) != 2 || m.stack[0].kind != lvNote || !m.stack[0].errFirst {
		t.Fatalf("strip level: kind %v", m.stack[0].kind)
	}
	if m.stack[0].change != "S-0002" {
		t.Error("source lost")
	}
	if err := os.WriteFile(filepath.Join(root, "STATE.json"), stateBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	batch(m)
	if m.stack[0].kind != lvStrip || m.stack[0].strip.sel != sel {
		t.Errorf("strip back: kind %v sel %q want %q", m.stack[0].kind, m.stack[0].strip.sel, sel)
	}
}

// AC19: a note from a removed file reads again, from the top.
func TestRereadNoteBecomesFile(t *testing.T) {
	m, root := mdWorkspace(t, "docs/a.md")
	openFile(m, "docs/a.md")
	m.top().off = 1
	abs := filepath.Join(root, "docs", "a.md")
	os.Remove(abs)
	batch(m)
	if m.top().kind != lvNote {
		t.Fatal("not a note")
	}
	writeFile(t, root, "docs/a.md", "# Back\n\n"+lines(100))
	batch(m)
	l := m.top()
	if l.kind != lvFile || l.off != 0 || !l.md || !strings.Contains(strings.Join(wrappedText(l), "\n"), "Back") {
		t.Errorf("kind %v off %d md %v", l.kind, l.off, l.md)
	}
}

// AC15: stale re-reads.
func TestRereadStale(t *testing.T) {
	m, root := mdWorkspace(t)
	writeFile(t, root, "docs/a.txt", "one\n")
	writeFile(t, root, "docs/b.txt", "two\n")

	// A reading level restarts; the first result is dropped.
	m.stack = nil
	first := m.pushFile("docs/a.txt")
	tok := m.top().tok
	msgs := held(m.reload(false))
	if m.top().kind != lvReading || m.top().tok == tok {
		t.Fatal("reading level not restarted")
	}
	feed(m, first)
	if m.top().kind != lvReading {
		t.Error("the first result applied")
	}
	deliver(m, msgs)
	if m.top().kind != lvFile {
		t.Errorf("kind %v", m.top().kind)
	}

	// Esc then Enter on another file: the late re-read is dropped.
	writeFile(t, root, "docs/a.txt", "changed\n")
	late := held(m.reload(false))
	press(m, "esc")
	openFile(m, "docs/b.txt")
	deliver(m, late)
	if got := strings.Join(wrappedText(m.top()), "\n"); !strings.Contains(got, "two") || strings.Contains(got, "changed") {
		t.Errorf("late re-read touched the new level: %q", got)
	}

	// A resize between the re-read and its result applies at the new width.
	long := strings.Repeat("word ", 60) + "\n"
	writeFile(t, root, "docs/b.txt", long)
	msgs = held(m.reload(false))
	_, rc := m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	feed(m, rc)
	for _, msg := range msgs {
		if _, ok := msg.(fileRead); ok {
			_, c := m.Update(msg)
			feed(m, c)
		}
	}
	if l := m.top(); l.wrapW != m.detailW() || !strings.Contains(strings.Join(wrappedText(l), " "), "word") {
		t.Errorf("wrapW %d want %d", l.wrapW, m.detailW())
	}
}

func TestRereadMarkdownResize(t *testing.T) {
	m, root := mdWorkspace(t, "docs/a.md")
	openFile(m, "docs/a.md")
	writeFile(t, root, "docs/a.md", "# Two\n\n"+strings.Repeat("word ", 80)+"\n")
	msgs := held(m.reload(false))
	_, rc := m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	_ = rc
	for _, msg := range msgs {
		if _, ok := msg.(fileRead); ok {
			_, c := m.Update(msg)
			feed(m, c)
		}
	}
	l := m.top()
	if l.wrapW != m.detailW() || !strings.Contains(strings.Join(wrappedText(l), "\n"), "Two") {
		t.Errorf("wrapW %d want %d", l.wrapW, m.detailW())
	}
}
