package ui

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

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
	if l.off > max(len(l.wrapped)+endPad-m.fileH(), 0) {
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
	old := renderMarkdown
	t.Cleanup(func() { renderMarkdown = old })
	renderMarkdown = func([]byte, int, bool) ([]shown.Shown, shown.Fallback) { return nil, shown.FbFailed }
	press(m, "esc")
	writeFile(t, root, "docs/ok.md", mdHead)
	feed(m, openPath(m, "docs/ok.md"))
	got = wrappedText(m.top())
	if got[0] != noteFailed || got[1] != "" || got[2] != "# Title" {
		t.Errorf("failed view: %q", got)
	}
	// Too large.
	renderMarkdown = func([]byte, int, bool) ([]shown.Shown, shown.Fallback) { return nil, shown.FbTooLarge }
	press(m, "esc")
	feed(m, openPath(m, "docs/ok.md"))
	if got = wrappedText(m.top()); got[0] != noteTooLarge {
		t.Errorf("too large view: %q", got)
	}
}

// AC20, R4.
func TestMarkdownEdges(t *testing.T) {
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
	root := copyFixture(t, "next-mixed")
	writeFile(t, root, "docs/deep.md", strings.Repeat(">", 20000)+" x\n")
	m := open(t, root, 100, 30)
	feed(m, openPath(m, "docs/deep.md"))
	if got := wrappedText(m.top()); got[0] != noteNested {
		t.Errorf("first line %q", got[0])
	}
}

// openMD makes k open the markdown file rel holding body, and opens it (the
// read and the render are both delivered).
func openMD(t *testing.T, m *Model, root string, k key, rel, body string) {
	t.Helper()
	writeFile(t, root, rel, body)
	m.tabs[m.tab].targets[k] = target{path: key(rel)}
	m.tabs[m.tab].sel = k
	c := enter(m)
	if c == nil {
		t.Fatal("Enter returned no command")
	}
	_, c2 := m.Update(c())
	feed(m, c2)
}

var chromaTags = []string{"rust", "rs", "typescript", "ts", "json", "toml", "yaml", "sh", "bash", "zsh", "shell"}

const mdFences = "```rust\nfn main() { let x = \"s\"; } // c\n```\n\n" +
	"```rs\nfn f() { return 1; }\n```\n\n" +
	"```typescript\nconst x: number = 1; // c\n```\n\n" +
	"```ts\nlet y = \"s\";\n```\n\n" +
	"```json\n{\"k\": [true, null, 1]}\n```\n\n" +
	"```toml\n[t]\nk = \"v\"\n```\n\n" +
	"```yaml\nk: true\nl: \"s\"\n```\n\n" +
	"```sh\nif true; then echo \"x\"; fi # c\n```\n\n" +
	"```bash\nfor i in 1; do echo $i; done\n```\n\n" +
	"```zsh\nif true; then echo x; fi\n```\n\n" +
	"```shell\nif true; then echo x; fi\n```\n\n" +
	"```\nplain fence\n```\n"

const mdAll = "# One\n\n## Two\n\n### Three\n\n#### Four\n\n##### Five\n\n###### Six\n\n" +
	"A paragraph with *emphasis*, **strong**, `code span` and [a link](https://example.com/page).\n\n" +
	"1. first\n2. second\n   - nested a\n   - nested b\n\n" +
	"- bullet\n- [x] done\n- [ ] todo\n\n" +
	"| Name | Value |\n| ---- | ----- |\n| a | 1 |\n| b | 2 |\n\n" +
	"> quoted text\n\n---\n\n" + mdFences

const mdFront = "---\ntitle: Front\nlist: [a, b]\n---\n\n# Body\n\ntext\n"

const mdWide = "| Column one | Column two | Column three | Column four |\n| --- | --- | --- | --- |\n" +
	"| a very long cell with many words in it | another long cell value here | third long cell | x |\n" +
	"| 1 | 2 | 3 | 4 |\n"

// mdCases are the markdown golden files: <ws>-md-<case>-<WxH>.
var mdCases = []struct{ name, body string }{
	{"all", mdAll},
	{"front", mdFront},
	{"nest", strings.Repeat(">", 33) + " deep\n\nafter\n"},
	{"wide", mdWide},
}

// TestMarkdownGoldens covers AC1, AC2, AC14 and AC21 at the three sizes.
func TestMarkdownGoldens(t *testing.T) {
	cases := append(mdCases, struct{ name, body string }{"hostile", hostileMarkdown()})
	for _, c := range cases {
		for _, sz := range detailSizes {
			name := fmt.Sprintf("next-mixed-md-%s-%dx%d", c.name, sz.w, sz.h)
			t.Run(name, func(t *testing.T) {
				root := copyFixture(t, "next-mixed")
				m := open(t, root, sz.w, sz.h)
				openMD(t, m, root, draftFile, "docs/"+c.name+".md", c.body)
				if l := m.top(); l.kind != lvFile || !l.md {
					t.Fatalf("not a markdown file level: %v", l.kind)
				}
				checkClean(t, name, m.View().Content)
				got := plain(m)
				checkWidths(t, name, got, sz.w, sz.h)
				checkGolden(t, name, got)
			})
		}
	}
}

// raw is a line as the terminal would get it, escapes and all.
func raw(s shown.Shown) string {
	var b bytes.Buffer
	_ = shown.Fprintln(&b, s)
	return strings.TrimSuffix(b.String(), "\n")
}

// AC15: with the styling stripped, the structure still reads.
func TestMarkdownStrippedStructure(t *testing.T) {
	for _, w := range []int{40, 100} {
		root := copyFixture(t, "next-mixed")
		m := open(t, root, w, 40)
		openMD(t, m, root, draftFile, "docs/all.md", mdAll)
		var all []string
		for _, l := range m.top().wrapped {
			all = append(all, shown.Plain(raw(l)))
		}
		got := strings.Join(all, "\n")
		flat := strings.Join(strings.Fields(got), " ") // wrapping may break a phrase
		for _, want := range []string{
			"\u258c", "\u2022", "[x] done", "[ ] todo", "\u2502", "\u2500\u2500\u2500\u2500",
			"`code span`", "\u253c", "a link https://example.com/page",
		} {
			if !strings.Contains(got, want) && !strings.Contains(flat, want) {
				t.Errorf("%d wide: %q missing:\n%s", w, want, got)
			}
		}
		// A heading, a list item, a quote and a rule each differ from a paragraph.
		for _, mark := range []string{"\u258c One", "\u2022 bullet", "\u2502quoted text"} {
			if !strings.Contains(got, mark) {
				t.Errorf("%d wide: %q missing", w, mark)
			}
		}
	}
}

// wideMarkdown is AC14's file: each kind of wide content once.
func wideMarkdown() string {
	var b strings.Builder
	b.WriteString(strings.Repeat("w", 200) + "\n\n")
	b.WriteString(mdWide + "\n")
	for i := range 30 {
		b.WriteString(strings.Repeat("  ", i) + "- level\n")
	}
	b.WriteString("\n[" + strings.Repeat("l", 60) + "](https://example.com/" + strings.Repeat("p", 120) + ")\n\n")
	b.WriteString(strings.Repeat("\u4e16", 39) + "x" + strings.Repeat("\u754c", 30) + "\n\n")
	b.WriteString("```\n" + strings.Repeat("0123456789", 12) + "\n```\n")
	return b.String()
}

// AC14, R23: no line is wider than its pane, and none is cut inside a wide rune.
func TestMarkdownWideContent(t *testing.T) {
	for _, sz := range []size{{40, 20}, {80, 24}} {
		root := copyFixture(t, "next-mixed")
		m := open(t, root, sz.w, sz.h)
		openMD(t, m, root, draftFile, "docs/wide.md", wideMarkdown())
		l := m.top()
		if len(l.wrapped) < 20 {
			t.Fatalf("%dx%d: %d lines", sz.w, sz.h, len(l.wrapped))
		}
		for i, s := range l.wrapped {
			if n := shown.Width(s); n > m.detailW() {
				t.Errorf("%dx%d line %d: %d wide, pane %d", sz.w, sz.h, i, n, m.detailW())
			}
			if strings.ContainsRune(text(s, 400), '\ufffd') {
				t.Errorf("line %d holds U+FFFD", i)
			}
		}
		for _, k := range []key{"j", "pgdown", "G", "g"} {
			press(m, k)
			checkWidths(t, fmt.Sprintf("%dx%d after %s", sz.w, sz.h, k), plain(m), sz.w, sz.h)
		}
	}
}

// AC6, R24: an image and a link to a local port open no connection.
func TestMarkdownNoNetwork(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback:", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if c, err := ln.Accept(); err == nil {
			c.Close()
			t.Error("the viewer opened a connection")
		}
	}()
	t.Cleanup(func() { ln.Close(); <-done })
	url := "http://" + ln.Addr().String() + "/x.png"
	body := "![a picture](" + url + ")\n\n![](" + url + ")\n\n[the image](" + url + ")\n\nan inline <b>bold</b> tag\n\n```mermaid\ngraph TD; A-->B\n```\n"
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 80, 24)
	openMD(t, m, root, draftFile, "docs/net.md", body)
	for _, k := range []key{"j", "pgdown", "G", "g"} {
		press(m, k)
	}
	resize(m, 50, 20)
	resize(m, 100, 30)
	got := strings.Join(wrappedText(m.top()), "\n")
	for _, want := range []string{"a picture", "the image " + url, "an inline bold tag", "graph TD; A-->B"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<b>") {
		t.Error("an HTML tag was shown")
	}
}

// AC19: every markdown file of a workspace, opened, scrolled and resized,
// leaves the tree as it was.
func TestReadOnlyMarkdown(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	writeFile(t, root, "docs/all.md", mdAll)
	writeFile(t, root, "docs/front.md", mdFront)
	writeFile(t, root, "docs/wide.md", wideMarkdown())
	writeFile(t, root, "docs/nest.md", strings.Repeat(">", 40)+" x\n")
	before := readTree(t, root)
	opened := 0
	var mds []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && isMarkdown(key(p)) {
			rel, _ := filepath.Rel(root, p)
			mds = append(mds, filepath.ToSlash(rel))
		}
		return nil
	})
	m := open(t, root, 100, 30)
	for _, rel := range mds {
		m.stack = nil
		feed(m, m.pushFile(key(rel)))
		if m.top() == nil || m.top().kind == lvReading {
			continue
		}
		opened++
		for _, k := range []key{"j", "pgdown", "G", "g", "?", "?"} {
			press(m, k)
		}
		resize(m, 50, 20)
		resize(m, 100, 30)
	}
	press(m, "q")
	if opened < 4 {
		t.Errorf("only %d files opened", opened)
	}
	after := readTree(t, root)
	if len(before) != len(after) {
		t.Fatalf("file count %d -> %d", len(before), len(after))
	}
	for p, v := range before {
		if after[p] != v {
			t.Errorf("%s changed", p)
		}
	}
}
