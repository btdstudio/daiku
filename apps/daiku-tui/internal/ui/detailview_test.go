package ui

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

const paneSep = "│"

// bodyRows is the frame's lines between the tab bar and the status line.
func bodyRows(m *Model) []string {
	ls := strings.Split(plain(m), "\n")
	return ls[1 : len(ls)-1]
}

// checkPanes checks every body row of the frame: each fits its pane, and the
// left pane is exactly its width, so the separator column is the same.
func checkPanes(t *testing.T, name string, m *Model) {
	t.Helper()
	if m.help {
		return
	}
	lw, rw, split := m.panes(m.w)
	for i, l := range bodyRows(m) {
		if !split {
			if n := shown.Width(shown.Show(l)); n > m.w {
				t.Errorf("%s row %d: width %d > %d: %q", name, i, n, m.w, l)
			}
			continue
		}
		at := strings.Index(l, paneSep)
		if at < 0 {
			t.Errorf("%s row %d has no separator: %q", name, i, l)
			continue
		}
		left, right := l[:at], l[at+len(paneSep):]
		if n := shown.Width(shown.Show(left)); n != lw {
			t.Errorf("%s row %d: left %d, want %d: %q", name, i, n, lw, l)
		}
		if n := shown.Width(shown.Show(right)); n > rw {
			t.Errorf("%s row %d: right %d > %d: %q", name, i, n, rw, l)
		}
	}
}

// detailWorkspace has a 200 character skip reason in plan 1-auth-flow.
func detailWorkspace(t *testing.T) string {
	root := copyFixture(t, "next-mixed")
	editState(t, root, func(ch map[string]map[string]any) {
		ch["1-auth-flow"]["reasons"].(map[string]any)["research"] = strings.Repeat("x", 200)
	})
	return root
}

// longText is wide, hostile and long.
var longText = strings.Repeat("word ", 60) + "\n\x1b[31mred\u202e \x00\n" + lines(80)

// openLong writes longText over the draft ticket (after the workspace was
// read) and opens it from the Build list. It returns the file's path.
func openLong(t *testing.T, m *Model, root string) key {
	t.Helper()
	if m.tab != tabBuild {
		press(m, "tab")
	}
	writeFile(t, root, draftFile, longText)
	openList(m, draftFile)
	return draftFile
}

// visitDetail walks T4-style sequences and calls f on every frame.
func visitDetail(t *testing.T, w, h int, f func(name string, m *Model)) {
	t.Helper()
	root := detailWorkspace(t)
	m := open(t, root, w, h)
	at := func(name string) { f(name+" "+strconv.Itoa(w)+"x"+strconv.Itoa(h), m) }

	// A file from the list, scrolled.
	writeFile(t, root, draftFile, longText)
	m.tabs[tabBuild].sel = draftFile
	c := enter(m)
	at("reading")
	feed(m, c)
	at("file")
	for _, k := range []key{"j", "pgdown", "G", "pgup", "g"} {
		press(m, k)
		at("file " + string(k))
	}
	press(m, "esc")
	at("list")

	// No preview, a size, and a read error.
	writeFile(t, root, draftFile, "ab\xff\xfecd")
	openList(m, draftFile)
	at("note")
	press(m, "esc")
	writeFile(t, root, doneBuild, strings.Repeat("a", 2<<20))
	openList(m, doneBuild)
	at("note big")
	press(m, "esc")
	m.tabs[tabBuild].sel = draftFile
	m.tabs[tabBuild].targets[draftFile] = target{path: "no/such/file.md"}
	openList(m, draftFile)
	at("error")
	press(m, "esc")

	// A plan strip, a file from it, and back.
	press(m, "tab")
	m.tabs[tabPlan].sel = "1-auth-flow"
	c = enter(m)
	at("reading strip")
	feed(m, c)
	at("strip")
	for _, k := range []key{"j", "j", "G", "pgup", "k", "g"} {
		press(m, k)
		at("strip " + string(k))
	}
	press(m, "j")
	feed(m, enter(m))
	at("strip file")
	press(m, "G")
	at("strip file G")
	press(m, "esc")
	at("strip again")
	press(m, "esc")
	at("plan list")
}

// R9, R20, R22, R23, R24, R27, R28, R32: every detail frame fits its pane.
func TestDetailFramesFit(t *testing.T) {
	for _, s := range []size{{40, 20}, {80, 24}, {100, 30}, {60, 24}} {
		visitDetail(t, s.w, s.h, func(name string, m *Model) {
			checkWidths(t, name, plain(m), s.w, s.h)
			checkPanes(t, name, m)
		})
	}
}

// AC9: the split widths, and one full-width pane below 80.
func TestDetailPaneWidths(t *testing.T) {
	for _, c := range []struct{ w, h, left int }{{100, 30, 40}, {80, 24, 32}} {
		root := detailWorkspace(t)
		m := open(t, root, c.w, c.h)
		p := openLong(t, m, root)
		rows := bodyRows(m)
		for i, l := range rows {
			if at := shown.Width(shown.Show(l[:strings.Index(l, paneSep)])); at != c.left {
				t.Errorf("%dx%d row %d: separator at %d, want %d", c.w, c.h, i, at, c.left)
			}
		}
		if !strings.HasSuffix(strings.TrimRight(rows[0], " "), string(p)) {
			t.Errorf("%dx%d: path row %q", c.w, c.h, rows[0])
		}
	}
	root := detailWorkspace(t)
	m := open(t, root, 60, 24)
	m.tabs[tabBuild].sel = draftFile // what Enter will open
	before := plain(m)
	p := openLong(t, m, root)
	rows := bodyRows(m)
	if strings.Contains(strings.Join(rows, "\n"), paneSep) {
		t.Error("60 wide shows a separator")
	}
	if strings.TrimRight(rows[0], " ") != "  "+string(p) || !strings.HasPrefix(rows[1], "  word word") {
		t.Errorf("60 wide: %q, %q", rows[0], rows[1])
	}
	press(m, "esc")
	if plain(m) != before {
		t.Error("Esc did not bring the list back")
	}
}

// R27: the placeholder shows beside the list until something is open.
func TestPlaceholderUntilOpen(t *testing.T) {
	root := detailWorkspace(t)
	m := open(t, root, 100, 30)
	want := strings.TrimSpace(placeholder)
	if !strings.Contains(plain(m), want) {
		t.Error("no placeholder")
	}
	openLong(t, m, root)
	if strings.Contains(plain(m), want) {
		t.Error("placeholder with a file open")
	}
	press(m, "esc")
	if !strings.Contains(plain(m), want) {
		t.Error("no placeholder after Esc")
	}
}

// The left pane keeps its selection while the detail has focus.
func TestLeftKeepsSelection(t *testing.T) {
	root := detailWorkspace(t)
	m := open(t, root, 100, 30)
	openLong(t, m, root)
	for _, l := range bodyRows(m) {
		if at := strings.Index(l, paneSep); at >= 0 && strings.Contains(l[:at], "> ") && strings.Contains(l[:at], "N-0001") {
			return
		}
	}
	t.Errorf("selection not drawn in the left pane:\n%s", plain(m))
}

// AC18: a 200 character reason is one line, cut with an ellipsis.
func TestLongReasonOneLine(t *testing.T) {
	for _, s := range []size{{40, 20}, {80, 24}} {
		m := open(t, detailWorkspace(t), s.w, s.h)
		press(m, "tab")
		openList(m, "1-auth-flow")
		n := 0
		for _, l := range bodyRows(m) {
			if strings.Contains(l, "xxx") {
				n++
				if !strings.Contains(l, "…") {
					t.Errorf("%dx%d: no ellipsis: %q", s.w, s.h, l)
				}
			}
		}
		if n != 1 {
			t.Errorf("%dx%d: reason on %d lines", s.w, s.h, n)
		}
		checkPanes(t, "reason", m)
	}
}

func anyHas(seen map[string]bool, want string) bool {
	want = strings.TrimRight(want, " ")
	for l := range seen {
		if strings.HasSuffix(l, want) {
			return true
		}
	}
	return false
}

// AC21: every strip row and every file line is reachable by keys.
func TestStripAndFileReachable(t *testing.T) {
	for _, s := range []size{{40, 20}, {80, 24}} {
		root := detailWorkspace(t)
		m := open(t, root, s.w, s.h)
		press(m, "tab")
		openList(m, "1-auth-flow")
		st := m.top()
		seen := map[string]bool{}
		note := func() {
			for _, l := range bodyRows(m) {
				seen[strings.TrimRight(l, " ")] = true
			}
		}
		note()
		for i := 0; i < len(st.strip.lines); i++ {
			press(m, "j")
			note()
		}
		_, w, _ := m.panes(m.w) // a strip uses the whole pane
		for _, l := range st.strip.lines {
			a, b := text(fit(l, w, false), w), text(fit(l, w, true), w)
			if !anyHas(seen, a) && !anyHas(seen, b) {
				t.Errorf("%dx%d: strip line %q never shown", s.w, s.h, a)
			}
		}
		press(m, "esc")

		openLong(t, m, root)
		fl := m.top()
		seen = map[string]bool{}
		note()
		for i := 0; i < len(fl.wrapped); i++ {
			press(m, "j")
			note()
		}
		for _, w := range wrappedText(fl) {
			if !anyHas(seen, w) {
				t.Errorf("%dx%d: file line %q never shown", s.w, s.h, w)
			}
		}
	}
}

// The file shows its path row and fileH text rows; pages meet with no gap.
func TestFilePageMatchesDrawing(t *testing.T) {
	root := detailWorkspace(t)
	m := open(t, root, 60, 24)
	openPlain(t, m, root, draftFile, longText)
	l := m.top()
	rows := bodyRows(m)
	if len(rows) != m.bodyH() || m.fileH() != m.bodyH()-1 {
		t.Fatalf("%d rows, bodyH %d, fileH %d", len(rows), m.bodyH(), m.fileH())
	}
	wt := wrappedText(l)
	if last := unpad(rows[len(rows)-1]); last != wt[m.fileH()-1] {
		t.Errorf("last row %q, want line %d %q", last, m.fileH()-1, wt[m.fileH()-1])
	}
	press(m, "pgdown")
	if l.off != m.fileH() {
		t.Fatalf("a page moved %d, want %d", l.off, m.fileH())
	}
	if got := unpad(bodyRows(m)[1]); got != wt[l.off] {
		t.Errorf("first text row %q, want line %d", got, l.off)
	}
	press(m, "G")
	rows = bodyRows(m)
	if got := unpad(rows[len(rows)-1-endPad]); got != wt[len(wt)-1] || unpad(rows[len(rows)-1]) != "" {
		t.Errorf("G: last text row %q, last row %q", got, unpad(rows[len(rows)-1]))
	}
}

var sgrParams = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// AC23: with colour stripped the strip still tells a skipped phase, the gate
// words and the selected row apart; with colour on, every code is ANSI 0 to
// 15 or default, and file text carries none.
func TestDetailColour(t *testing.T) {
	for _, w := range []int{40, 100} {
		m := open(t, detailWorkspace(t), w, 30)
		press(m, "tab")
		openList(m, "1-auth-flow")
		rows := strings.Join(bodyRows(m), "\n")
		for _, want := range []string{"skipped", "approved", "> "} {
			if !strings.Contains(rows, want) {
				t.Errorf("%d wide: no %q in\n%s", w, want, rows)
			}
		}
		found := false
		for _, g := range sgrParams.FindAllStringSubmatch(m.View().Content, -1) {
			found = true
			for _, p := range strings.Split(g[1], ";") {
				if n, _ := strconv.Atoi(p); n == 38 || n == 48 {
					t.Errorf("%d wide: extended colour %q", w, g[0])
				}
			}
		}
		if !found {
			t.Errorf("%d wide: no colour at all", w)
		}
	}
	root := detailWorkspace(t)
	m := open(t, root, 60, 24)
	openLong(t, m, root)
	for i, l := range strings.Split(m.View().Content, "\n")[2:] {
		if i < m.fileH()-1 && strings.Contains(l, "\x1b") {
			t.Errorf("file text row %d carries an escape: %q", i, l)
		}
	}
}

// R9: a strip current phase is marked by text (D13). The fixture plans are
// done, so build the strip lines directly.
func TestStripCurrentMarked(t *testing.T) {
	m := open(t, detailWorkspace(t), 80, 24)
	press(m, "tab")
	openList(m, "2-payments")
	if got := strings.Join(bodyRows(m), "\n"); !strings.Contains(got, "(current)") {
		t.Errorf("no (current) in\n%s", got)
	}
}

// AC23: with colour stripped, a strip shows every gate status as its own word,
// marks the current phase and the selected row, and colour sits on the icon,
// gate text and header of a phase line only.
func TestStripGateWordsAndColour(t *testing.T) {
	root := copyFixture(t, "build-implement")
	editState(t, root, func(ch map[string]map[string]any) {
		c := ch["S-0002"]
		c["phase"] = "design"
		c["gates"] = map[string]any{
			"ticket": "approved", "requirements": "draft", "design": "await-approval",
			"tasks": "skipped", "implement": "complete", "ship": "in-progress",
		}
		c["reasons"] = map[string]any{"tasks": "too small to split"}
	})
	writeFile(t, root, "build/api/changes/S-0002/requirements.md", "# req\n")
	m := open(t, root, 120, 40)
	openList(m, keyWith(t, m, tabBuild, "plan/specs/1-auth-flow/tickets/S-0002"))
	l := m.top()
	if l == nil || l.kind != lvStrip {
		t.Fatalf("kind %v, want strip", l.kind)
	}
	want := map[string]string{
		"ticket": "approved", "requirements": "draft", "design": "await-approval", "tasks": "skipped",
		"implement": "complete", "test": "not started", "review": "not started", "security": "not started",
		"ship": "in-progress",
	}
	rows := detailLines(l, m.detailW(), 60, 0)
	header := map[string]bool{}
	var sawFile, sawReason, sawSel bool
	seen := map[string]bool{}
	for _, s := range rows {
		raw := shown.Frame([]shown.Shown{s}, m.detailW(), 1)
		pl := strings.TrimSpace(shown.Plain(raw))
		fields := strings.Fields(pl)
		var phase string
		if len(fields) >= 2 {
			phase = fields[1]
		}
		if gate, ok := want[phase]; ok && !strings.HasPrefix(pl, ">") && !strings.Contains(pl, "/") {
			header[phase] = true
			if !strings.HasSuffix(pl, gate) {
				t.Errorf("%s: want gate %q at the end: %q", phase, gate, pl)
			}
			if (phase == "design") != strings.Contains(pl, "(current)") {
				t.Errorf("%s: (current) wrong: %q", phase, pl)
			}
			if !strings.Contains(raw, "\x1b[") {
				t.Errorf("%s: header has no colour: %q", phase, raw)
			}
			seen[gate] = true
			continue
		}
		switch {
		case strings.Contains(pl, "too small to split"):
			sawReason = true
			for _, g := range sgrParams.FindAllStringSubmatch(raw, -1) {
				if g[1] != "2" && g[1] != "" && g[1] != "0" {
					t.Errorf("reason line SGR %q: %q", g[0], raw)
				}
			}
		case strings.Contains(pl, "S-0002.md") || strings.Contains(pl, "requirements.md"):
			if strings.HasPrefix(pl, ">") {
				// The selected row is reverse video, and nothing else.
				sawSel = true
				for _, g := range sgrParams.FindAllStringSubmatch(raw, -1) {
					if g[1] != "7" && g[1] != "" {
						t.Errorf("selected file row SGR %q: %q", g[0], raw)
					}
				}
			} else {
				sawFile = true
				if strings.Contains(raw, "\x1b") {
					t.Errorf("file row has colour: %q", raw)
				}
			}
		}
	}
	for p := range want {
		if !header[p] {
			t.Errorf("no header line for %s", p)
		}
	}
	if len(seen) != len(want)-2 {
		t.Errorf("distinct gate words %d: %v", len(seen), seen)
	}
	if !sawFile || !sawReason || !sawSel {
		t.Errorf("file %v reason %v selected %v\n%s", sawFile, sawReason, sawSel, plain(m))
	}
	if !strings.Contains(plain(m), "skipped") {
		t.Error("no skipped in frame")
	}
}

// unpad is a file row without the pane's padding.
func unpad(row string) string {
	return strings.TrimRight(strings.TrimPrefix(row, "  "), " ")
}

// A file is at most maxWidth wide and centred in its pane, and shrinks with it.
func TestFileMaxWidth(t *testing.T) {
	for _, c := range []struct{ w, maxW, pad, in int }{
		{200, 100, 50, 100}, {201, 100, 50, 100}, {105, 100, 2, 100},
		{104, 100, 2, 100}, {103, 100, 2, 99}, {80, 100, 2, 76},
		{39, 100, 0, 39}, {39, 20, 9, 20}, {200, 0, 2, 196},
	} {
		if p, in := filePad(c.w, c.maxW), fileInner(c.w, c.maxW); p != c.pad || in != c.in {
			t.Errorf("w %d, max %d: pad %d, inner %d, want %d, %d", c.w, c.maxW, p, in, c.pad, c.in)
		}
	}

	long := strings.Repeat("word ", 100)
	l := &level{kind: lvFile, title: shown.Lit("a.txt"), text: shown.Doc([]byte(long))}
	l.rewrap(fileInner(200, 100), 10)
	for i, s := range detailLines(l, 200, 5, 100) {
		p := shown.Plain(shown.Frame([]shown.Shown{s}, 200, 1))
		if !strings.HasPrefix(p, strings.Repeat(" ", 50)) || strings.HasPrefix(p, strings.Repeat(" ", 51)) || shown.Width(s) > 150 {
			t.Errorf("line %d is not centred: %q", i, p)
		}
	}
}

// Scrolled to its end, a file has one blank line under it.
func TestFileEndPadding(t *testing.T) {
	const h = 10 // the title and 9 lines
	for _, n := range []int{8, 9, 30} {
		l := &level{kind: lvFile, title: shown.Lit("a.txt"), text: shown.Doc([]byte(strings.Repeat("x\n", n)))}
		l.rewrap(40, h-1)
		l.off = len(l.wrapped)
		l.clamp(h - 1)
		rows := detailLines(l, 80, h, 0)
		if shown.Width(rows[h-1]) != 0 || shown.Width(rows[h-2]) == 0 {
			t.Errorf("%d lines: want the last line, then one blank", n)
		}
	}
}
