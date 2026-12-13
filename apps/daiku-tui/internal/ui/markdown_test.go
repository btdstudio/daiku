package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

// TestMain stands in plain text for the markdown render, so the S-0050 tests
// on .md files keep their plain-text expectations. Tests of the markdown path
// call realMarkdown.
func TestMain(m *testing.M) {
	renderMarkdown = func(raw []byte, w int) ([]shown.Shown, shown.Fallback) {
		return shown.Doc(raw).Wrap(w), shown.FbNone
	}
	os.Exit(m.Run())
}

// realMarkdown puts the real render back for one test.
func realMarkdown(t *testing.T) {
	t.Helper()
	old := renderMarkdown
	renderMarkdown = shown.Markdown
	t.Cleanup(func() { renderMarkdown = old })
}

const mdHead = "# Title\n\nbody\n"

// mdWorkspace is next-mixed with one extra file per name, opened from a
// target on the Build tab.
func mdWorkspace(t *testing.T, names ...string) (*Model, string) {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	for _, n := range names {
		writeFile(t, root, n, mdHead)
	}
	return open(t, root, 100, 30), root
}

// openPath is Enter on a file: a fresh stack with a reading level. The read
// command is returned, not yet delivered.
func openPath(m *Model, rel key) tea.Cmd {
	m.stack = nil
	return m.pushFile(rel)
}

func shownText(l *level) string { return strings.Join(wrappedText(l), "\n") }

// AC13, R1, R2.
func TestMarkdownDispatch(t *testing.T) {
	realMarkdown(t)
	for _, c := range []struct {
		name string
		md   bool
	}{
		{"a.md", true}, {"A.MD", true}, {"notes.markdown", true}, {"x.Markdown", true},
		{".md", false}, {"README", false}, {"a.mdx", false}, {"a.md.bak", false},
		{"a.json", false}, {"a.txt", false}, {"dir.md/inner", false},
	} {
		if got := isMarkdown(key("docs/" + c.name)); got != c.md {
			t.Errorf("isMarkdown(%q) = %v", c.name, got)
		}
		m, _ := mdWorkspace(t, "docs/"+c.name)
		feed(m, openPath(m, key("docs/"+c.name)))
		l := m.top()
		if l.kind != lvFile {
			t.Fatalf("%s: kind %v", c.name, l.kind)
		}
		if marked := strings.Contains(shownText(l), "\u258c"); marked != c.md || l.md != c.md {
			t.Errorf("%s: heading mark %v, md %v, want %v:\n%s", c.name, marked, l.md, c.md, shownText(l))
		}
	}
}

// AC12, R17.
func TestMarkdownStaleResults(t *testing.T) {
	realMarkdown(t)
	m, _ := mdWorkspace(t, "docs/a.md", "docs/b.md")
	a := openPath(m, "docs/a.md")
	press(m, "esc")
	feed(m, a)
	if len(m.stack) != 0 {
		t.Fatal("a result after Esc was shown")
	}

	a = openPath(m, "docs/a.md")
	press(m, "esc")
	b := openPath(m, "docs/b.md")
	feed(m, a)
	feed(m, b)
	if l := m.top(); len(m.stack) != 1 || l.kind != lvFile || titleOf(l) != "docs/b.md" {
		t.Fatalf("want only b, got %d levels", len(m.stack))
	}

	// A resize while a render is pending: the old width's result is dropped.
	press(m, "esc")
	feed(m, openPath(m, "docs/a.md"))
	_, c70 := m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	_, c90 := m.Update(tea.WindowSizeMsg{Width: 90, Height: 30})
	if c70 == nil || c90 == nil {
		t.Fatal("a width change started no render")
	}
	r70 := c70().(mdRendered)
	feed(m, func() tea.Msg { return r70 })
	if m.top().wrapW == r70.w {
		t.Error("the old width's result applied")
	}
	feed(m, c90)
	if m.top().wrapW != m.detailW() || m.detailW() == r70.w {
		t.Errorf("wrapW %d, want %d", m.top().wrapW, m.detailW())
	}
}

// AC11, R18.
func TestMarkdownResize(t *testing.T) {
	realMarkdown(t)
	root := copyFixture(t, "next-mixed")
	var b strings.Builder
	for range 40 {
		b.WriteString("# H\n\n" + strings.Repeat("word ", 60) + "\n\n- item\n\n")
	}
	writeFile(t, root, "docs/long.md", b.String())
	m := open(t, root, 100, 30)
	feed(m, openPath(m, "docs/long.md"))
	l := m.top()
	press(m, "ctrl+d", "ctrl+d", "j")
	off := l.off
	if off == 0 {
		t.Fatal("did not scroll")
	}
	_, c := m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	if c == nil {
		t.Fatal("a width change returned no command")
	}
	feed(m, c)
	if len(m.stack) != 1 || l.wrapW != m.detailW() {
		t.Errorf("%d levels, wrapW %d, detailW %d", len(m.stack), l.wrapW, m.detailW())
	}
	for i, s := range l.wrapped {
		if n := shown.Width(s); n > m.detailW() {
			t.Fatalf("line %d is %d wide at %d", i, n, m.detailW())
		}
	}
	if l.off > max(len(l.wrapped)-m.fileH(), 0) {
		t.Errorf("off %d not clamped", l.off)
	}
	if _, c := m.Update(tea.WindowSizeMsg{Width: 70, Height: 20}); c != nil {
		t.Error("a same-width resize started a render")
	}
	for i := range 50 {
		for _, k := range []key{"j", "k", "ctrl+d", "g", "G", "pgdown", "pgup", "home", "end", "?", "esc"} {
			_, c := m.Update(keyMsg(k))
			if c != nil {
				if _, ok := c().(mdRendered); ok {
					t.Fatalf("key %q (round %d) started a render", k, i)
				}
			}
			if k == "?" {
				m.help = false
			}
		}
		if len(m.stack) == 0 {
			feed(m, openPath(m, "docs/long.md"))
		}
	}
}

func TestMarkdownFallbacks(t *testing.T) {
	realMarkdown(t)
	root := copyFixture(t, "next-mixed")
	writeFile(t, root, "docs/nest.md", strings.Repeat(">", 33)+" deep\n")
	m := open(t, root, 100, 30)
	feed(m, openPath(m, "docs/nest.md"))
	l := m.top()
	got := wrappedText(l)
	if len(got) < 3 || got[0] != noteNested || got[1] != "" || !strings.HasPrefix(got[2], ">>>") {
		t.Errorf("nesting view: %q", got)
	}
	if m.View().Content == "" || len(m.stack) != 1 {
		t.Error("program state lost")
	}
	// A resize rebuilds the fallback view.
	_, c := m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	feed(m, c)
	if got := wrappedText(m.top()); got[0] != noteNested || got[1] != "" {
		t.Errorf("after resize: %q", got)
	}

	// Could not render: the render is swapped for one that fails.
	renderMarkdown = func([]byte, int) ([]shown.Shown, shown.Fallback) { return nil, shown.FbFailed }
	press(m, "esc")
	writeFile(t, root, "docs/ok.md", mdHead)
	feed(m, openPath(m, "docs/ok.md"))
	got = wrappedText(m.top())
	if got[0] != noteFailed || got[1] != "" || got[2] != "# Title" {
		t.Errorf("failed view: %q", got)
	}
	// Too large.
	renderMarkdown = func([]byte, int) ([]shown.Shown, shown.Fallback) { return nil, shown.FbTooLarge }
	press(m, "esc")
	feed(m, openPath(m, "docs/ok.md"))
	if got = wrappedText(m.top()); got[0] != noteTooLarge {
		t.Errorf("too large view: %q", got)
	}
}

// AC20, R4.
func TestMarkdownEdges(t *testing.T) {
	realMarkdown(t)
	root := copyFixture(t, "next-mixed")
	writeFile(t, root, "docs/empty.md", "")
	writeFile(t, root, "docs/big.md", strings.Repeat("a", 2<<20))
	writeFile(t, root, "docs/bad.md", "ok \xff\xfe bytes\n")
	writeFile(t, root, "docs/front.md", "---\nk: v\n---\n")
	m := open(t, root, 100, 30)

	feed(m, openPath(m, "docs/empty.md"))
	if l := m.top(); l.kind != lvFile || len(l.wrapped) != 0 {
		t.Errorf("empty: kind %v, %d lines", l.kind, len(l.wrapped))
	}
	for _, p := range []key{"docs/big.md", "docs/bad.md"} {
		press(m, "esc")
		feed(m, openPath(m, p))
		if l := m.top(); l.kind != lvNote || !strings.Contains(noteText(l), "No preview") {
			t.Errorf("%s: kind %v: %s", p, m.top().kind, noteText(m.top()))
		}
	}
	press(m, "esc")
	feed(m, openPath(m, "docs/front.md"))
	got := wrappedText(m.top())
	if len(got) == 0 || !strings.HasPrefix(got[0], "\u2502 k: v") || strings.Contains(strings.Join(got[1:], ""), "k:") {
		t.Errorf("front matter only: %q", got)
	}

	press(m, "esc")
	link := filepath.Join(root, "docs", "link.md")
	if err := os.Symlink(filepath.Join(root, "README.md"), link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	feed(m, openPath(m, "docs/link.md"))
	if l := m.top(); l.kind != lvNote || !l.errFirst || !strings.Contains(noteText(l), "symlink") {
		t.Errorf("symlink: kind %v: %s", l.kind, noteText(l))
	}
}

// AC8 through the ui, with the real render and a 20000 deep quote.
func TestMarkdownDeepQuoteIsFast(t *testing.T) {
	realMarkdown(t)
	root := copyFixture(t, "next-mixed")
	writeFile(t, root, "docs/deep.md", strings.Repeat(">", 20000)+" x\n")
	m := open(t, root, 100, 30)
	feed(m, openPath(m, "docs/deep.md"))
	if got := wrappedText(m.top()); got[0] != noteNested {
		t.Errorf("first line %q", got[0])
	}
}
