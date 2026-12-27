package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/views"
)

const (
	readyFile = "plan/specs/1-auth-flow/tickets/E-0001.md" // Ready, no build
	draftFile = "build/tickets/N-0001.md"                  // Draft, no build
	doneBuild = "plan/specs/1-auth-flow/tickets/S-0002.md" // Done, has a build
)

// feed delivers a command's message to the model.
func feed(m *Model, c tea.Cmd) {
	if c != nil {
		m.Update(c())
	}
}

// enter presses Enter and returns the read command, not yet delivered.
func enter(m *Model) tea.Cmd {
	_, c := m.Update(keyMsg("enter"))
	return c
}

// openList selects k in the current tab's list and presses Enter, delivering
// the read.
func openList(m *Model, k key) {
	m.tabs[m.tab].sel = k
	feed(m, enter(m))
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// openPlain makes k open a plain text file (not markdown) holding body, and
// opens it, so the tests of scrolling keep plain-text lines.
func openPlain(t *testing.T, m *Model, root string, k key, body string) {
	t.Helper()
	p := "docs/" + filepath.Base(string(k)) + ".txt"
	writeFile(t, root, p, body)
	m.tabs[m.tab].targets[k] = target{path: key(p)}
	openList(m, k)
}

func lines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// wrappedText is a file level's wrapped lines as plain text.
func wrappedText(l *level) []string {
	var out []string
	for _, s := range l.wrapped {
		out = append(out, text(s, 400))
	}
	return out
}

func noteText(l *level) string {
	var out []string
	for _, s := range l.msg.Wrap(200) {
		out = append(out, text(s, 200))
	}
	return strings.Join(out, "\n")
}

func titleOf(l *level) string { return text(l.title, 200) }

// keyWith is the first key of the tab's targets that starts with prefix.
func keyWith(t *testing.T, m *Model, tab tabID, prefix string) key {
	t.Helper()
	var ks []string
	for k := range m.tabs[tab].targets {
		if strings.HasPrefix(string(k), prefix) {
			ks = append(ks, string(k))
		}
	}
	sort.Strings(ks)
	if len(ks) == 0 {
		t.Fatalf("no target starts with %q", prefix)
	}
	return key(ks[0])
}

func TestReadCapPinned(t *testing.T) {
	if readCap != 1<<20 {
		t.Errorf("readCap = %d, want 1 MiB", readCap)
	}
}

// AC2, AC4: files for an idea, an ADR and tickets with no build; strips for a
// plan and a ticket with a build; on a list and on a board.
func TestEnterOpensFilesAndStrips(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)
	for _, k := range []key{readyFile, draftFile} {
		openList(m, key(k))
		l := m.top()
		if len(m.stack) != 1 || l.kind != lvFile || titleOf(l) != string(k) || len(l.wrapped) == 0 {
			t.Fatalf("%s: stack %d, kind %v", k, len(m.stack), l.kind)
		}
		press(m, "esc")
	}
	openList(m, doneBuild)
	if l := m.top(); len(m.stack) != 1 || l.kind != lvStrip {
		t.Fatalf("a ticket with a build: kind %v", l.kind)
	}
	press(m, "esc")

	// The same on a board.
	for _, k := range []key{readyFile, doneBuild} {
		m.tabs[tabBuild].sel = k
		press(m, "v")
		feed(m, enter(m))
		want := lvFile
		if k == doneBuild {
			want = lvStrip
		}
		if l := m.top(); l == nil || l.kind != want {
			t.Fatalf("board %s: stack %v", k, m.stack)
		}
		press(m, "esc", "v")
	}

	press(m, "tab")
	openList(m, keyWith(t, m, tabPlan, "1-"))
	if l := m.top(); l == nil || l.kind != lvStrip {
		t.Fatal("a plan did not open a strip")
	}
	press(m, "esc")
	press(m, "v")
	feed(m, enter(m))
	if l := m.top(); l == nil || l.kind != lvStrip {
		t.Fatal("a plan card did not open a strip")
	}
}

func TestEnterOnIdeaAndAdr(t *testing.T) {
	for _, c := range []struct{ ws, prefix string }{{"ideas", "idea:"}, {"adrs", "adr:"}} {
		m := open(t, copyFixture(t, c.ws), 120, 40)
		press(m, "tab")
		k := keyWith(t, m, tabPlan, c.prefix)
		openList(m, k)
		l := m.top()
		if len(m.stack) != 1 || l.kind != lvFile {
			t.Fatalf("%s: stack %d, kind %v", k, len(m.stack), l.kind)
		}
		if got := titleOf(l); got != string(m.tabs[tabPlan].targets[k].path) || !strings.HasPrefix(got, map[string]string{"idea:": "ideas/", "adr:": "plan/04_architecture/adr/"}[c.prefix]) {
			t.Errorf("%s opened %q", k, got)
		}
	}
}

// AC3, AC10: Esc returns to the strip with the row kept, then to the list.
func TestStripOpenFileEsc(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 100, 30)
	press(m, "tab")
	openList(m, "1-auth-flow")
	st := m.top()
	if st.kind != lvStrip || st.strip.sel == "" {
		t.Fatalf("strip: kind %v sel %q", st.kind, st.strip.sel)
	}
	listSel, listScroll := m.tabs[tabPlan].sel, m.tabs[tabPlan].scroll
	first := st.strip.sel
	press(m, "j")
	if st.strip.sel == first {
		t.Fatal("j did not move the strip")
	}
	if m.tabs[tabPlan].sel != listSel {
		t.Error("j moved the list")
	}
	press(m, "k")
	if st.strip.sel != first {
		t.Error("k did not move back")
	}
	press(m, "j")
	sel := st.strip.sel
	feed(m, enter(m))
	if len(m.stack) != 2 || m.top().kind != lvFile || m.top().path != sel {
		t.Fatalf("Enter on a file row: %d levels", len(m.stack))
	}
	feed(m, enter(m)) // Enter on a file does nothing
	if len(m.stack) != 2 {
		t.Error("Enter on a file pushed")
	}
	press(m, "esc")
	if len(m.stack) != 1 || m.top().kind != lvStrip || m.top().strip.sel != sel {
		t.Fatal("Esc did not return to the strip with its row")
	}
	// Inert keys.
	mode := m.tabs[tabPlan].mode
	press(m, "h", "l", "tab", "v", "left", "right")
	if m.tab != tabPlan || m.tabs[tabPlan].mode != mode || m.top().strip.sel != sel || len(m.stack) != 1 {
		t.Error("an inert key acted")
	}
	press(m, "esc")
	if len(m.stack) != 0 || m.tabs[tabPlan].sel != listSel || m.tabs[tabPlan].scroll != listScroll {
		t.Error("Esc did not return to the list with its place")
	}
	press(m, "esc")
	if len(m.stack) != 0 || m.help {
		t.Error("a second Esc did something")
	}
}

// R11: the ticket file is listed once under the ticket phase.
func TestBuildStripListsTicketOnce(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 100, 30)
	openList(m, doneBuild)
	n := 0
	for _, l := range m.top().strip.lines {
		if l.key == doneBuild {
			n++
		}
	}
	if n != 1 {
		t.Errorf("ticket listed %d times", n)
	}
}

func TestStripLinesAddsMissingTicket(t *testing.T) {
	list := views.ArtifactList{
		Strip: []views.PhaseStep{
			{Phase: "ticket", Gate: "approved", Kind: "done", Icon: "check", Files: []string{}},
			{Phase: "requirements", Gate: "not started", Kind: "draft", Icon: "circle", Files: []string{"r.md"}},
		},
		Other: []string{"x.md"},
	}
	ls := stripLines(list, nil, "t.md")
	var keys []key
	for _, l := range ls {
		if l.selectable {
			keys = append(keys, l.key)
		}
	}
	if fmt.Sprint(keys) != "[t.md r.md x.md]" {
		t.Errorf("rows %v", keys)
	}
	// Listed already: not added twice.
	list.Other = []string{"t.md"}
	if n := len(selectable(stripLines(list, nil, "t.md"))); n != 2 {
		t.Errorf("%d rows when the ticket is in Other", n)
	}
}

// R13: no file rows, no selection, and Enter does nothing.
func TestStripWithNoFilesHasNoSelection(t *testing.T) {
	list := views.ArtifactList{Strip: []views.PhaseStep{{Phase: "intake", Gate: "not started", Kind: "draft", Icon: "circle", Files: []string{}}}}
	m := open(t, copyFixture(t, "next-mixed"), 100, 30)
	ls := stripLines(list, nil, "")
	m.stack = []level{{kind: lvStrip, strip: rows{lines: ls, sel: firstKey(ls)}}}
	if m.top().strip.sel != "" {
		t.Errorf("sel %q", m.top().strip.sel)
	}
	if c := enter(m); c != nil || len(m.stack) != 1 {
		t.Error("Enter acted")
	}
	press(m, "j", "G", "pgdown")
	if m.top().strip.sel != "" {
		t.Error("a move selected a row")
	}
}

// The strip's header, reason and warning lines.
func TestStripLinesShape(t *testing.T) {
	reason := strings.Repeat("r", 200)
	list := views.ArtifactList{Strip: []views.PhaseStep{
		{Phase: "intake", Gate: "approved", Kind: "done", Icon: "check", Current: true, Files: []string{"a.md"}},
		{Phase: "research", Gate: "skipped", Kind: "done", Icon: "check", Skipped: true, Reason: reason, Files: []string{}},
	}}
	ls := stripLines(list, []outcome.Warning{{Message: "too many files"}}, "")
	var all []string
	for _, l := range ls {
		all = append(all, text(l.head, 300)+"|"+text(l.title, 300))
	}
	got := strings.Join(all, "\n")
	for _, want := range []string{"intake (current) approved", "research skipped", "    " + reason, "|a.md", "  too many files"} {
		if !strings.Contains(got, want) {
			t.Errorf("lines lack %q:\n%s", want, got)
		}
	}
	if !ls[len(ls)-1].selectable && ls[len(ls)-1].kind != kindBlock {
		t.Error("the warning is not the last line")
	}
	for _, l := range ls {
		if l.kind == kindBlock && l.selectable {
			t.Error("a block line is selectable")
		}
	}
}

// AC4: a Closed ticket opens a strip.
func closedWorkspace(t *testing.T) string {
	root := copyFixture(t, "next-mixed")
	editState(t, root, func(ch map[string]map[string]any) { ch["S-0002"]["status"] = "closed" })
	return root
}

func editState(t *testing.T, root string, f func(map[string]map[string]any)) {
	t.Helper()
	p := filepath.Join(root, "STATE.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Schema  int                       `json:"schema"`
		Changes map[string]map[string]any `json:"changes"`
	}
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	f(st.Changes)
	b, _ = json.Marshal(st)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestClosedTicketOpensStrip(t *testing.T) {
	m := open(t, closedWorkspace(t), 120, 40)
	if _, ok := m.tabs[tabBuild].targets[doneBuild]; !ok || !m.tabs[tabBuild].targets[doneBuild].strip {
		t.Fatal("closed ticket has no strip target")
	}
	if m.tabs[tabBuild].indexOf(doneBuild) >= 0 {
		t.Fatal("a closed ticket is a list row")
	}
	press(m, "v")
	// Focus the Closed column.
	ts := &m.tabs[tabBuild]
	for i, c := range ts.brd.cols {
		if c.index(doneBuild) >= 0 {
			ts.bd.focus = i
			ts.bd.cols[i].sel = doneBuild
		}
	}
	feed(m, enter(m))
	if l := m.top(); l == nil || l.kind != lvStrip {
		t.Fatalf("closed card: %v", m.stack)
	}
}

func TestBuildInBuildOpensStrip(t *testing.T) {
	m := open(t, copyFixture(t, "build-implement"), 120, 40)
	k := keyWith(t, m, tabBuild, "plan/specs/1-auth-flow/tickets/S-0002")
	if !m.tabs[tabBuild].targets[k].strip {
		t.Fatal("a ticket with an open build is not a strip")
	}
	openList(m, k)
	if m.top().kind != lvStrip {
		t.Error("no strip")
	}
}

// AC5: nothing to open.
func TestEnterWithNoTarget(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)
	press(m, "v")
	ts := &m.tabs[tabBuild]
	for i, c := range ts.brd.cols {
		if len(c.cards) == 0 {
			ts.bd.focus = i // an empty column
		}
	}
	if c := enter(m); c != nil || len(m.stack) != 0 {
		t.Error("Enter on an empty column acted")
	}
	press(m, "v")

	press(m, "?")
	if c := enter(m); c != nil || len(m.stack) != 0 || !m.help {
		t.Error("Enter acted with help open")
	}
	press(m, "?")

	m.Update(tea.WindowSizeMsg{Width: 30, Height: 10})
	if c := enter(m); c != nil || len(m.stack) != 0 {
		t.Error("Enter acted below 40x20")
	}

	e := open(t, copyFixture(t, "init"), 120, 40)
	if c := enter(e); c != nil || len(e.stack) != 0 {
		t.Error("Enter acted on a list with no selectable row")
	}

	n := New(copyFixture(t, "next-mixed"), testEnv())
	if c := enter(n); c != nil || len(n.stack) != 0 {
		t.Error("Enter acted before the workspace was read")
	}
}

// AC6: a file over the cap shows its size; invalid UTF-8 shows none.
func TestNoPreview(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	writeFile(t, root, readyFile, strings.Repeat("a", 2<<20))
	writeFile(t, root, draftFile, "ab\xff\xfecd")
	openList(m, readyFile)
	l := m.top()
	if l.kind != lvNote || l.errFirst {
		t.Fatalf("big file: kind %v", l.kind)
	}
	if got := noteText(l); !strings.Contains(got, "No preview") || !strings.Contains(got, readyFile) || !strings.Contains(got, "2.0 MiB") {
		t.Errorf("big file note:\n%s", got)
	}
	press(m, "esc")
	openList(m, draftFile)
	l = m.top()
	if l.kind != lvNote {
		t.Fatalf("binary file: kind %v", l.kind)
	}
	if got := noteText(l); !strings.Contains(got, "No preview") || !strings.Contains(got, draftFile) || strings.Contains(got, "MiB") {
		t.Errorf("binary file note:\n%s", got)
	}
	// Just over the cap rounds to one decimal.
	press(m, "esc")
	writeFile(t, root, draftFile, strings.Repeat("a", readCap+1))
	openList(m, draftFile)
	if got := noteText(m.top()); !strings.Contains(got, "1.0 MiB") {
		t.Errorf("1 MiB + 1:\n%s", got)
	}
	// Neither was ever shown, so a removal is a read error, not "No longer exists".
	abs := filepath.Join(root, filepath.FromSlash(draftFile))
	for _, o := range []readResult{outLarge, outNotText} {
		setFile(t, abs, o, "")
		batch(m)
		setFile(t, abs, outRemoved, "")
		batch(m)
		if l := m.top(); l.kind != lvNote || !l.errFirst {
			t.Errorf("%s, then removed: want a read error, got kind %v, note %q", o, l.kind, noteText(l))
		}
	}
}

// AC7: every scroll key, on a long file and a short one.
func TestFileScrollKeys(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	openPlain(t, m, root, readyFile, lines(100))
	l := m.top()
	h := m.fileH()
	if l.kind != lvFile || len(l.wrapped) != 100 || h != 27 {
		t.Fatalf("kind %v, %d lines, h %d", l.kind, len(l.wrapped), h)
	}
	last := 100 + endPad - h
	steps := []struct {
		k    key
		want int
	}{
		{"j", 1}, {"down", 2}, {"k", 1}, {"up", 0}, {"k", 0}, {"up", 0},
		{"pgdown", h}, {"pgup", 0}, {"pgup", 0},
		{"space", h}, {"G", last}, {"G", last}, {"j", last}, {"pgdown", last},
		{"g", 0}, {"end", last}, {"home", 0}, {"shift+g", last}, {"g", 0},
		{" ", h},
	}
	for _, s := range steps {
		press(m, s.k)
		if l.off != s.want {
			t.Fatalf("after %q: off %d, want %d", s.k, l.off, s.want)
		}
	}
	press(m, "esc")
	openPlain(t, m, root, draftFile, lines(5))
	l = m.top()
	for _, k := range []key{"j", "pgdown", "G", "end", "space", "k", "pgup", "g", "home"} {
		press(m, k)
		if l.off != 0 {
			t.Fatalf("short file moved on %q: %d", k, l.off)
		}
	}
}

// AC16: a symlink and a deleted file show the core message, not No preview.
func TestReadErrors(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(readyFile))); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "README.md")
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(draftFile))); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(root, filepath.FromSlash(draftFile))); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	for _, c := range []struct {
		k    key
		want string
	}{{readyFile, "cannot read"}, {draftFile, "symlink"}} {
		openList(m, c.k)
		l := m.top()
		got := noteText(l)
		if l.kind != lvNote || !l.errFirst || !strings.Contains(got, c.want) || strings.Contains(got, "No preview") {
			t.Errorf("%s: kind %v errFirst %v:\n%s", c.k, l.kind, l.errFirst, got)
		}
		press(m, "esc")
		if len(m.stack) != 0 {
			t.Error("Esc did not pop the note")
		}
	}
}

// AC17: a core error on a strip read, and the other-files cap.
func TestStripReadErrorAndCap(t *testing.T) {
	root := closedWorkspace(t)
	m := open(t, root, 120, 40)
	editState(t, root, func(ch map[string]map[string]any) { delete(ch, "S-0002") })
	press(m, "v")
	ts := &m.tabs[tabBuild]
	for i, c := range ts.brd.cols {
		if c.index(doneBuild) >= 0 {
			ts.bd.focus = i
			ts.bd.cols[i].sel = doneBuild
		}
	}
	feed(m, enter(m))
	l := m.top()
	if l == nil || l.kind != lvNote || !l.errFirst || !strings.Contains(noteText(l), "unknown change") {
		t.Fatalf("unknown change: %v\n%s", l, noteText(l))
	}
	press(m, "esc")
	if len(m.stack) != 0 {
		t.Error("Esc did not return")
	}

	root = copyFixture(t, "next-mixed")
	m = open(t, root, 120, 40)
	for i := 0; i < 1100; i++ {
		writeFile(t, root, fmt.Sprintf("plan/specs/1-auth-flow/extra/f%04d.md", i), "x")
	}
	press(m, "tab")
	openList(m, "1-auth-flow")
	ls := m.top().strip.lines
	warns := 0
	for _, l := range ls {
		if strings.Contains(text(l.head, 300), "too many files") {
			warns++
		}
	}
	if warns != 1 || !strings.Contains(text(ls[len(ls)-1].head, 300), "too many files") {
		t.Errorf("%d cap warnings; last line %q", warns, text(ls[len(ls)-1].head, 300))
	}
}

// AC19: a new file starts at the top; an empty file has no text lines.
func TestFileStartsAtTop(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	openPlain(t, m, root, readyFile, lines(100))
	press(m, "G")
	if m.top().off == 0 {
		t.Fatal("did not scroll")
	}
	press(m, "esc")
	openPlain(t, m, root, draftFile, "")
	l := m.top()
	if l.kind != lvFile || l.off != 0 || len(l.wrapped) != 0 || l.text.Lines() != 0 {
		t.Errorf("empty file: kind %v off %d lines %d", l.kind, l.off, len(l.wrapped))
	}
}

// AC19: a non-empty file opened after a scrolled one starts at its first line.
func TestSecondFileStartsAtTop(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	openPlain(t, m, root, readyFile, lines(100))
	press(m, "G")
	if m.top().off == 0 {
		t.Fatal("did not scroll")
	}
	press(m, "esc")
	openPlain(t, m, root, draftFile, "first\n"+lines(100))
	l := m.top()
	if l.kind != lvFile || l.off != 0 || len(l.wrapped) == 0 {
		t.Fatalf("second file: kind %v off %d lines %d", l.kind, l.off, len(l.wrapped))
	}
	rows := bodyRows(m)
	_, right, ok := strings.Cut(rows[1], paneSep)
	if !ok || !strings.Contains(right, "first") {
		t.Errorf("first drawn text row is not the first line: %q", rows[1])
	}
}

// AC20: resize re-wraps and clamps, and keeps the stack.
// resize sends a size and delivers the command it returns (a markdown
// re-render), as the program would.
func resize(m *Model, w, h int) {
	_, c := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	feed(m, c)
}

func TestResizeKeepsStack(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	writeFile(t, root, readyFile, strings.Repeat("word ", 400)+"\n"+lines(20))
	openList(m, readyFile)
	l := m.top()
	if l.wrapW != 55 {
		t.Fatalf("wrapW %d at 100", l.wrapW)
	}
	n100 := len(l.wrapped)
	press(m, "G")
	if l.off != n100+endPad-m.fileH() {
		t.Fatalf("off %d", l.off)
	}
	resize(m, 70, 30)
	if len(m.stack) != 1 || l.wrapW != 66 || len(l.wrapped) >= n100 {
		t.Errorf("70 wide: %d levels, wrapW %d, %d lines (was %d)", len(m.stack), l.wrapW, len(l.wrapped), n100)
	}
	if l.off > max(len(l.wrapped)+endPad-m.fileH(), 0) {
		t.Errorf("off %d not clamped", l.off)
	}
	resize(m, 100, 30)
	if l.wrapW != 55 || len(l.wrapped) != n100 || len(m.stack) != 1 {
		t.Errorf("back at 100: wrapW %d, %d lines", l.wrapW, len(l.wrapped))
	}
	resize(m, 30, 10)
	if len(m.stack) != 1 {
		t.Error("too small dropped the stack")
	}
	resize(m, 100, 30)
	if len(m.stack) != 1 || l.wrapW != 55 || l.off > max(len(l.wrapped)+endPad-m.fileH(), 0) {
		t.Errorf("after 30x10: %d levels, wrapW %d, off %d", len(m.stack), l.wrapW, l.off)
	}

	// A strip is re-revealed at the new height.
	press(m, "esc", "tab")
	openList(m, "1-auth-flow")
	st := m.top()
	press(m, "G")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	i := st.strip.index()
	if i < st.strip.scroll || i >= st.strip.scroll+m.bodyH() {
		t.Errorf("selection %d outside scroll %d + %d", i, st.strip.scroll, m.bodyH())
	}
}

// AC24, N1: a late or superseded read is dropped.
func TestStaleReadsDropped(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 100, 30)
	m.tabs[tabBuild].sel = readyFile
	a := enter(m)
	if l := m.top(); l == nil || l.kind != lvReading {
		t.Fatal("no reading level")
	}
	press(m, "esc")
	feed(m, a)
	if len(m.stack) != 0 {
		t.Fatal("a read arrived after Esc and was shown")
	}

	for _, order := range []string{"AB", "BA"} {
		m.tabs[tabBuild].sel = readyFile
		a := enter(m)
		press(m, "esc")
		m.tabs[tabBuild].sel = draftFile
		b := enter(m)
		for _, c := range order {
			if c == 'A' {
				feed(m, a)
			} else {
				feed(m, b)
			}
		}
		l := m.top()
		if len(m.stack) != 1 || l.kind != lvFile || titleOf(l) != draftFile {
			t.Errorf("%s: %d levels, want only %s", order, len(m.stack), draftFile)
		}
		press(m, "esc")
	}

	// A file read in flight above a strip does not fill the strip.
	press(m, "tab")
	m.tabs[tabPlan].sel = "1-auth-flow"
	feed(m, enter(m))
	c := enter(m)
	press(m, "esc")
	feed(m, c)
	if len(m.stack) != 1 || m.top().kind != lvStrip {
		t.Error("a stale file read changed the strip")
	}

	// AC15: a reload restarts a reading level; the first result is dropped.
	press(m, "esc")
	m.tabs[tabBuild].sel = draftFile
	first := enter(m)
	restart := m.reload(false)
	feed(m, first)
	if l := m.top(); l.kind != lvReading {
		t.Error("the first result of a restarted read applied")
	}
	for _, msg := range flatten(restart) {
		m.Update(msg)
	}
	if l := m.top(); l.kind == lvReading {
		t.Errorf("restarted read: kind %v", l.kind)
	}
}

// TestHelpInDetail: ? opens help over an open detail, and Esc closes help
// only (D-16, R5).
func TestHelpInDetail(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 100, 30)
	press(m, "tab")
	openList(m, "1-auth-flow")
	press(m, "?")
	if !m.help {
		t.Fatal("? did not open help in the detail")
	}
	press(m, "esc")
	if m.help || len(m.stack) != 1 {
		t.Fatalf("Esc: help %v, %d levels; want help closed, stack kept", m.help, len(m.stack))
	}
}
