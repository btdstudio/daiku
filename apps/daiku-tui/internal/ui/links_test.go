package ui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

var (
	oscOpen  = regexp.MustCompile(`\x1b\]8;id=[0-9]+;[^\x00-\x20\x7f-\xff]*\x1b\\`)
	oscClose = "\x1b]8;;\x1b\\"
)

// linkModel is next-mixed with links on, sized w by h.
func linkModel(t *testing.T, w, h int) (*Model, string) {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	m := open(t, root, w, h)
	m.WithHost(Host{Links: true})
	return m, root
}

// fileURL is the file:// target the viewer should build for abs.
func fileURL(abs string) string {
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// titleSeq is the sequence that wraps a title link at abs.
func titleSeq(abs string) string { return "\x1b]8;id=0;" + fileURL(abs) + "\x1b\\" }

// onlyValidLinks fails unless every OSC in s is a valid open or the close,
// each line is balanced and no border rune sits inside a link.
func onlyValidLinks(t *testing.T, name, s string) {
	t.Helper()
	for i, l := range strings.Split(s, "\n") {
		opens := len(oscOpen.FindAllString(l, -1))
		if closes := strings.Count(l, oscClose); opens != closes {
			t.Errorf("%s line %d: %d opens, %d closes: %q", name, i, opens, closes, l)
		}
		rest := strings.ReplaceAll(oscOpen.ReplaceAllString(l, ""), oscClose, "")
		if strings.Contains(rest, "\x1b]") || strings.Contains(rest, "\a") {
			t.Errorf("%s line %d: stray OSC: %q", name, i, l)
		}
		in := false
		for rest := l; rest != ""; {
			if loc := oscOpen.FindStringIndex(rest); loc != nil && loc[0] == 0 {
				in, rest = true, rest[loc[1]:]
			} else if strings.HasPrefix(rest, oscClose) {
				in, rest = false, rest[len(oscClose):]
			} else {
				if in && strings.HasPrefix(rest, "│") {
					t.Errorf("%s line %d: border inside a link: %q", name, i, l)
				}
				rest = rest[1:]
			}
		}
	}
}

const linkDoc = "# Links\n\nSee [the docs](https://example.com/docs) and\n" +
	"[a long link text that wraps over several lines in a narrow pane](https://example.com/long/path).\n\n" +
	"[bad](http://example.com) and [rel](other.md).\n"

// AC9: the title path links at both sites, and a reload keeps the link.
func TestTitleLinkBothSites(t *testing.T) {
	m, root := linkModel(t, 100, 30)
	m.tabs[m.tab].targets[draftFile] = target{path: "docs/a.md"}
	writeFile(t, root, "docs/a.md", "# A\n\nbody\n")
	m.tabs[m.tab].sel = draftFile
	c := enter(m)
	if l := m.top(); l.kind != lvReading || l.link != (shown.Target{}) {
		t.Fatalf("first reading line: kind %v, link %v", l.kind, l.link)
	}
	if strings.Contains(m.View().Content, "\x1b]8;") {
		t.Error("the first Reading line holds a link before the read")
	}
	_, c2 := m.Update(c())
	feed(m, c2)
	want := titleSeq(filepath.Join(root, "docs", "a.md"))
	if l := m.top(); l.kind != lvFile || !strings.Contains(m.View().Content, want+"docs/a.md"+oscClose) {
		t.Fatalf("file header: kind %v, no link %q in %q", l.kind, want, m.View().Content)
	}
	// The file vanishes: a re-read turns the level into a note. When it
	// returns, the next re-read starts as a Reading level that keeps the link.
	p := filepath.Join(root, "docs", "a.md")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	run(m, m.rereadLevels(true))
	if l := m.top(); l.kind != lvNote {
		t.Fatalf("after the file vanished: kind %v", l.kind)
	}
	writeFile(t, root, "docs/a.md", "# A\n")
	m.rereadLevels(true)
	if l := m.top(); l.kind != lvReading {
		t.Fatalf("after reload: kind %v", l.kind)
	}
	if !strings.Contains(m.View().Content, want) {
		t.Errorf("Reading line after a reload lost the link:\n%q", m.View().Content)
	}

	// On Windows only the types the opener takes get a link, also after a
	// reload. The host is pretended, so this runs on every system.
	for _, c := range []struct {
		goos, rel string
		linked    bool
	}{
		{"windows", "docs/a.md", true},
		{"windows", "docs/a.TXT", true},
		{"windows", "docs/a.bat", false},
		{"linux", "docs/a.bat", true},
	} {
		m, root := linkModel(t, 100, 30)
		m.host.GOOS = c.goos
		openMD(t, m, root, draftFile, c.rel, "x\n")
		want := titleSeq(filepath.Join(root, filepath.FromSlash(c.rel)))
		if got := strings.Contains(m.View().Content, want); got != c.linked {
			t.Errorf("%s %s: link %v", c.goos, c.rel, got)
		}
		run(m, m.rereadLevels(false))
		if got := strings.Contains(m.View().Content, want); got != c.linked {
			t.Errorf("%s %s after a reload: link %v", c.goos, c.rel, got)
		}
	}
}

// AC12: draw does not touch the file system, so a vanished file still draws.
func TestTitleLinkVanishedStillDraws(t *testing.T) {
	m, root := linkModel(t, 100, 30)
	openMD(t, m, root, draftFile, "docs/a.md", "# A\n")
	if err := os.Remove(filepath.Join(root, "docs", "a.md")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.View().Content, titleSeq(filepath.Join(root, "docs", "a.md"))) {
		t.Error("the link went when the file vanished")
	}
}

// AC11, AC21: the guards and hostile names.
func TestFileLinkGuards(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/ok.md", "x")
	writeFile(t, root, "docs/a b#c%.md", "x")
	writeFile(t, root, "docs/é\u202e.md", "x")
	writeFile(t, root, "docs/"+strings.Repeat("n", 251)+".md", "x")
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	zero := shown.Target{}
	r := absPath(root)
	for _, k := range []key{"docs/ok.md", "docs/a b#c%.md", "docs/é\u202e.md", key("docs/" + strings.Repeat("n", 251) + ".md")} {
		got := fileLink(r, k)
		if got == zero {
			t.Errorf("%q: no link", k)
			continue
		}
		if got != shown.FileTarget(filepath.Join(root, filepath.FromSlash(string(k)))) {
			t.Errorf("%q: wrong target", k)
		}
	}
	refused := []key{"../x", "/etc/passwd", "docs/../docs/ok.md", ".", "", "docs//ok.md", "dir", "docs/missing.md", "docs/a\x01b.md", "docs/a\x7fb.md", "docs/a\nb.md"}
	for _, k := range refused {
		if got := fileLink(r, k); got != zero {
			t.Errorf("%q linked", k)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	for _, name := range []string{"con.md", "a:b.md", "dot.", "space "} {
		writeFile(t, root, "docs/"+name, "x")
		if got := fileLink(r, key("docs/"+name)); got == zero || got != shown.FileTarget(filepath.Join(root, "docs", name)) {
			t.Errorf("%q: %v", name, got)
		}
	}
	writeFile(t, root, "docs/run.sh", "x")
	if err := os.Chmod(filepath.Join(root, "docs", "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "docs", "ok.md"), filepath.Join(root, "docs", "ln.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "docs"), filepath.Join(root, "dl")); err != nil {
		t.Fatal(err)
	}
	for _, k := range []key{"docs/run.sh", "docs/ln.md", "dl/ok.md"} {
		if got := fileLink(r, k); got != zero {
			t.Errorf("%q linked", k)
		}
	}
}

// The hostile target decodes back to the path (AC10 through the viewer). The
// name is Windows-legal; "?" is covered in shown.
func TestFileLinkRoundTrip(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/a b#c%.md", "x")
	got := fileLink(absPath(root), "docs/a b#c%.md")
	if got == (shown.Target{}) {
		t.Fatal("no link")
	}
	if got != shown.FileTarget(filepath.Join(root, "docs", "a b#c%.md")) {
		t.Error("target differs from FileTarget")
	}
}

// Links off: no OSC anywhere, with the same visible text as links on.
func TestLinksOffAndVisibleText(t *testing.T) {
	for _, sz := range []size{{40, 20}, {80, 24}} {
		for _, body := range []string{linkDoc, mdAll, hostileMarkdown()} {
			var frames [2]string
			for i, on := range []bool{false, true} {
				root := copyFixture(t, "next-mixed")
				m := open(t, root, sz.w, sz.h)
				m.WithHost(Host{Links: on})
				openMD(t, m, root, draftFile, "docs/a.md", body)
				raw := m.View().Content
				if !on && strings.Contains(raw, "\x1b]") {
					t.Errorf("%dx%d links off: OSC in the frame", sz.w, sz.h)
				}
				if on {
					onlyValidLinks(t, "on", raw)
				}
				frames[i] = plain(m)
			}
			if frames[0] != frames[1] {
				t.Errorf("%dx%d: visible text differs with links on", sz.w, sz.h)
			}
		}
	}
}

// AC19: a ticket reading has the same visible text with links on and off.
func TestLinksOffAndVisibleTextTicket(t *testing.T) {
	for _, sz := range []size{{40, 20}, {80, 24}, {120, 40}} {
		var frames [2]string
		for i, on := range []bool{false, true} {
			m := open(t, copyFixture(t, "next-mixed"), sz.w, sz.h)
			m.WithHost(Host{Links: on})
			openList(m, draftFile)
			if m.top() == nil || m.top().kind != lvFile {
				t.Fatalf("%dx%d: ticket not shown", sz.w, sz.h)
			}
			raw := m.View().Content
			if !on && strings.Contains(raw, "\x1b]") {
				t.Errorf("%dx%d: OSC with links off", sz.w, sz.h)
			}
			if on && !strings.Contains(raw, "\x1b]8;id=0;") {
				t.Errorf("%dx%d: no title link", sz.w, sz.h)
			}
			frames[i] = plain(m)
		}
		if frames[0] != frames[1] {
			t.Errorf("%dx%d: visible text differs with links on", sz.w, sz.h)
		}
	}
}

// AC16: a markdown link wraps over lines; each is closed, none crosses a border.
func TestMarkdownLinksPerLineAndBorders(t *testing.T) {
	for _, sz := range []size{{40, 20}, {80, 24}, {120, 40}} {
		m, root := linkModel(t, sz.w, sz.h)
		openMD(t, m, root, draftFile, "docs/a.md", linkDoc)
		raw := m.View().Content
		onlyValidLinks(t, "md", raw)
		if n := len(oscOpen.FindAllString(raw, -1)); n < 4 {
			t.Errorf("%dx%d: %d link opens", sz.w, sz.h, n)
		}
		if strings.Contains(raw, "http://example.com\x1b\\") || strings.Contains(raw, ";other.md") {
			t.Errorf("%dx%d: a refused target was linked", sz.w, sz.h)
		}
		got := plain(m)
		checkWidths(t, "links md", got, sz.w, sz.h)
	}
}

// AC22: widths hold with links on for a ticket reading, a list and a board.
func TestLinkWidths(t *testing.T) {
	for _, sz := range []size{{40, 20}, {80, 24}, {120, 40}} {
		m, _ := linkModel(t, sz.w, sz.h)
		checkWidths(t, "list", plain(m), sz.w, sz.h)
		press(m, "v")
		checkWidths(t, "board", plain(m), sz.w, sz.h)
		press(m, "v")
		openList(m, draftFile)
		raw := m.View().Content
		onlyValidLinks(t, "ticket", raw)
		checkWidths(t, "ticket", plain(m), sz.w, sz.h)
	}
}

// AC22: goldens with links on (stripped, as the others) and byte checks.
func TestLinkGoldens(t *testing.T) {
	for _, sz := range []size{{40, 20}, {80, 24}} {
		m, root := linkModel(t, sz.w, sz.h)
		openMD(t, m, root, draftFile, "docs/links.md", linkDoc)
		name := fmt.Sprintf("links-md-%dx%d", sz.w, sz.h)
		onlyValidLinks(t, name, m.View().Content)
		if !strings.Contains(m.View().Content, titleSeq(filepath.Join(root, "docs", "links.md"))) {
			t.Errorf("%s: no title link", name)
		}
		checkGolden(t, name, plain(m))

		m, root = linkModel(t, sz.w, sz.h)
		openList(m, draftFile)
		name = fmt.Sprintf("links-ticket-%dx%d", sz.w, sz.h)
		onlyValidLinks(t, name, m.View().Content)
		if !strings.Contains(m.View().Content, titleSeq(filepath.Join(root, filepath.FromSlash(string(draftFile))))) {
			t.Errorf("%s: no title link:\n%q", name, m.View().Content)
		}
		checkGolden(t, name, plain(m))
	}
}
