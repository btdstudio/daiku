package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

// readResult is what a read of a file can give.
type readResult string

const (
	outFile    readResult = "file"
	outRemoved readResult = "removed"
	outError   readResult = "error"
	outLarge   readResult = "too large"
	outNotText readResult = "not text"
)

// setFile makes the next read of the file at abs give o. body is the text for
// outFile. A folder in the file's place gives a read error on every OS.
func setFile(t *testing.T, abs string, o readResult, body string) {
	t.Helper()
	if err := os.RemoveAll(abs); err != nil {
		t.Fatal(err)
	}
	var err error
	switch o {
	case outFile:
		err = os.WriteFile(abs, []byte(body), 0o644)
	case outError:
		err = os.Mkdir(abs, 0o755)
	case outLarge:
		err = os.WriteFile(abs, make([]byte, readCap+1), 0o644)
	case outNotText:
		err = os.WriteFile(abs, []byte("a\xff\xfe"), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// longFile is an empty file whose path is wider than the pane, so that a note
// shows whether its lines are cut or wrapped.
func longFile(t *testing.T, root, ext string) (rel, abs string) {
	t.Helper()
	rel = "docs/" + strings.Repeat("long-name-", 10) + "." + ext
	writeFile(t, root, rel, "")
	return rel, filepath.Join(root, filepath.FromSlash(rel))
}

// pane is the detail pane as the screen draws it, colours included.
func pane(m *Model) string {
	_, w, _ := m.panes(m.w)
	return shown.Frame(m.rightLines(w, m.detailH()), w, m.detailH())
}

// samePane fails the test at the first row where m's pane differs from want.
func samePane(t *testing.T, m *Model, want, when string) {
	t.Helper()
	got := strings.Split(pane(m), "\n")
	for i, w := range strings.Split(want, "\n") {
		if i >= len(got) || got[i] != w {
			t.Fatalf("%s: row %d of the pane differs\ngot  %q\nwant %q", when, i, got[min(i, len(got)-1)], w)
		}
	}
}

// sameNext checks that m draws like fresh, now and through the same reloads,
// before and after each result lands. isFile says both show a file, so a plain
// reload finds the same bytes and skips them.
func sameNext(t *testing.T, m, fresh *Model, isFile bool, change func()) {
	t.Helper()
	reload := func(when string, all, same bool) {
		t.Helper()
		a, b := held(m.reload(all)), held(fresh.reload(all))
		samePane(t, m, pane(fresh), when+", before the result")
		if x, y := skipped(a), skipped(b); x != same || y != same {
			t.Fatalf("%s: skipped the same bytes: %v, fresh open %v, want %v", when, x, y, same)
		}
		deliver(m, a)
		deliver(fresh, b)
		samePane(t, m, pane(fresh), when)
	}
	samePane(t, m, pane(fresh), "first result")
	reload("plain reload", false, isFile)
	reload("full reload", true, false)
	reload("plain reload after a full one", false, isFile)
	change()
	reload("plain reload of a changed file", false, false)
}

// skipped is whether a file read in msgs found the bytes already shown.
func skipped(msgs []tea.Msg) bool {
	for _, msg := range msgs {
		if r, ok := msg.(fileRead); ok && r.same {
			return true
		}
	}
	return false
}

// AC2: after any read result, the next one draws and reloads as in a fresh
// open. Two things stay on purpose: a file still shown keeps its scroll, and a
// shown file that is removed says so.
func TestReadOutcomePairs(t *testing.T) {
	formats := []struct {
		ext  string
		body func(int) string
	}{{"txt", lines}, {"json", jsonArray}, {"md", items}}
	all := []readResult{outFile, outRemoved, outError, outLarge, outNotText}
	for _, f := range formats {
		for _, from := range all {
			for _, to := range all {
				// Only a shown or removed file can say it was removed. After
				// anything else a missing file is a plain read error.
				if to == outRemoved && from != outFile && from != outRemoved {
					continue
				}
				t.Run(f.ext+"/"+string(from)+" to "+string(to), func(t *testing.T) {
					root := copyFixture(t, "next-mixed")
					rel, abs := longFile(t, root, f.ext)
					// Start from a scrolled file, so there is state to forget.
					m := open(t, root, 100, 30)
					setFile(t, abs, outFile, f.body(60))
					openFile(m, key(rel))
					m.top().off = 9
					setFile(t, abs, from, f.body(55))
					batch(m)
					setFile(t, abs, to, f.body(50))
					batch(m)
					if to == outRemoved {
						gone := func(when string) {
							t.Helper()
							if l := m.top(); l.kind != lvNote || l.errFirst || noteText(l) != rel+"\nNo longer exists" {
								t.Fatalf("%s: kind %v, drawn as error %v, note %q", when, l.kind, l.errFirst, noteText(l))
							}
						}
						gone("first result")
						batch(m)
						gone("plain reload")
						run(m, m.reload(true))
						gone("full reload")
						return
					}
					fresh := open(t, root, 100, 30)
					openFile(fresh, key(rel))
					if from == outFile && to == outFile {
						fresh.top().off = 9
					}
					sameNext(t, m, fresh, to == outFile, func() { setFile(t, abs, outFile, f.body(45)) })
				})
			}
		}
	}
}

// AC3: a "No preview" note is not drawn as an error because the level showed
// one before, even with the file shown in between.
func TestNoPreviewAfterErrorAndFile(t *testing.T) {
	for _, to := range []readResult{outLarge, outNotText} {
		t.Run(string(to), func(t *testing.T) {
			root := copyFixture(t, "next-mixed")
			rel, abs := longFile(t, root, "txt")
			m := open(t, root, 100, 30)
			setFile(t, abs, outError, "")
			openFile(m, key(rel))
			if l := m.top(); l.kind != lvNote || !l.errFirst {
				t.Fatalf("no error note to start from: kind %v", l.kind)
			}
			setFile(t, abs, outFile, "x\n")
			batch(m)
			if l := m.top(); l.kind != lvFile {
				t.Fatalf("no file in between: kind %v", l.kind)
			}
			setFile(t, abs, to, "")
			batch(m)
			fresh := open(t, root, 100, 30)
			openFile(fresh, key(rel))
			samePane(t, m, pane(fresh), "unlike a fresh open")
		})
	}
}

// Once a removed file has given a read error, the level forgets that it showed
// the file: removing it again gives the error, not "No longer exists".
func TestRemovedIsForgottenAfterAnError(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	writeFile(t, root, "docs/d.txt", "x\n")
	abs := filepath.Join(root, "docs", "d.txt")
	openFile(m, "docs/d.txt")
	for _, o := range []readResult{outRemoved, outError, outRemoved} {
		setFile(t, abs, o, "")
		batch(m)
	}
	if l := m.top(); l.kind != lvNote || !l.errFirst {
		t.Errorf("want a read error: kind %v, drawn as error %v, note %q", l.kind, l.errFirst, noteText(l))
	}
}

// AC9: of two re-reads in flight, the older one changes nothing when it lands
// last.
func TestOlderRereadLandsLast(t *testing.T) {
	m, root := mdWorkspace(t)
	writeFile(t, root, "docs/a.txt", "zero\n")
	openFile(m, "docs/a.txt")
	writeFile(t, root, "docs/a.txt", "one\n")
	older := held(m.reload(false))
	writeFile(t, root, "docs/a.txt", "two\n")
	batch(m)
	if got := shownText(m.top()); got != "two" {
		t.Fatalf("the newer read shows %q", got)
	}
	want := pane(m)
	deliver(m, older)
	samePane(t, m, want, "after the older read")
}

// AC8: a strip that fails to read twice, then returns, keeps its selection.
func TestStripErrorTwiceKeepsSelection(t *testing.T) {
	m, root := stripOver(t, "requirements.md", "design.md", "tasks.md")
	first := m.top().strip.sel
	press(m, "j", "j")
	sel, want := m.top().strip.sel, pane(m)
	if sel == first {
		t.Fatal("the selection didn't move")
	}
	state := filepath.Join(root, "STATE.json")
	b, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	editState(t, root, func(ch map[string]map[string]any) { delete(ch, "S-0002") })
	batch(m)
	failed := pane(m)
	batch(m)
	if l := m.top(); l.kind != lvNote || !l.errFirst {
		t.Fatalf("second failed read: kind %v, drawn as error %v", l.kind, l.errFirst)
	}
	samePane(t, m, failed, "second failed read")
	if err := os.WriteFile(state, b, 0o644); err != nil {
		t.Fatal(err)
	}
	batch(m)
	if l := m.top(); l.kind != lvStrip || l.strip.sel != sel {
		t.Fatalf("strip back: kind %v, selected %q, want %q", l.kind, l.strip.sel, sel)
	}
	samePane(t, m, want, "strip back")
}
