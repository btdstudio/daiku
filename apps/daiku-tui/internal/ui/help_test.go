package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

const (
	upMark   = "  \u2191 more"
	downMark = "  \u2193 more"
)

func rowsN(n int) []shown.Shown {
	out := make([]shown.Shown, n)
	for i := range out {
		out[i] = shown.Show(strings.Repeat("r", i+1))
	}
	return out
}

func plainRows(rs []shown.Shown) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = shown.Plain(shown.Frame([]shown.Shown{r}, 40, 1))
		out[i] = strings.TrimRight(out[i], " ")
	}
	return out
}

func TestHelpFrame(t *testing.T) {
	rows := rowsN(10)
	cases := []struct {
		name         string
		off, bh      int
		up, down     bool
		first, last  int // row indexes expected when unmarked
		wantLen      int
		fitsUnmarked bool
	}{
		{"fits", 0, 10, false, false, 0, 9, 10, true},
		{"taller", 0, 12, false, false, 0, -1, 12, true},
		{"top", 0, 6, false, true, 0, -1, 6, false},
		{"middle", 2, 6, true, true, -1, -1, 6, false},
		{"end", 4, 6, true, false, -1, 9, 6, false},
		{"past end clamps", 99, 6, true, false, -1, 9, 6, false},
		{"negative clamps", -3, 6, false, true, 0, -1, 6, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := plainRows(helpFrame(rows, c.off, c.bh))
			if len(got) != c.wantLen {
				t.Fatalf("%d rows, want %d", len(got), c.wantLen)
			}
			if c.fitsUnmarked {
				for i := range rows {
					if got[i] != strings.Repeat("r", i+1) {
						t.Errorf("row %d = %q", i, got[i])
					}
				}
			}
			if (got[0] == upMark) != c.up {
				t.Errorf("first row %q, up marker %v", got[0], c.up)
			}
			if (got[len(got)-1] == downMark) != c.down {
				t.Errorf("last row %q, down marker %v", got[len(got)-1], c.down)
			}
			if c.first >= 0 && got[0] != strings.Repeat("r", c.first+1) {
				t.Errorf("first row %q", got[0])
			}
			if c.last >= 0 && got[len(got)-1] != strings.Repeat("r", c.last+1) {
				t.Errorf("last row %q", got[len(got)-1])
			}
		})
	}
}

func TestHelpMarkersAreDim(t *testing.T) {
	f := helpFrame(rowsN(10), 2, 6)
	for i, mark := range map[int]string{0: helpMoreUp, 5: helpMoreDown} {
		if f[i] != shown.Paint(shown.Dim, shown.Show(mark)) {
			t.Errorf("row %d is not the Dim-painted marker", i)
		}
		if !strings.Contains(shown.Frame([]shown.Shown{f[i]}, 40, 1), "\x1b[2m") {
			t.Errorf("row %d lacks the faint SGR", i)
		}
	}
	for _, i := range []int{1, 2, 3, 4} {
		if strings.Contains(shown.Frame([]shown.Shown{f[i]}, 40, 1), "\x1b[") {
			t.Errorf("real row %d is styled", i)
		}
	}
}

// helpAt opens help at 40x20, where it overflows.
func helpAt(t *testing.T, w, h int) *Model {
	t.Helper()
	m := open(t, copyFixture(t, "next-mixed"), w, h)
	press(m, "?")
	return m
}

func TestHelpScrollMoves(t *testing.T) {
	m := helpAt(t, 40, 20)
	top := helpMax(len(helpLines()), m.bodyH())
	if top != 4 {
		t.Fatalf("max = %d, want 4 at 40x20", top)
	}
	steps := []struct {
		keys []key
		off  int
	}{
		{[]key{"k"}, 0},
		{[]key{"j"}, 1},
		{[]key{"j"}, 2},
		{[]key{"g"}, 0},
		{[]key{"G"}, top},
		{[]key{"pgup"}, 0},
		{[]key{"pgdown"}, top},
		{[]key{"home"}, 0},
		{[]key{"end"}, top},
		{[]key{"up"}, top - 1},
		{[]key{"down"}, top},
		{[]key{"space"}, top},
	}
	for _, s := range steps {
		press(m, s.keys...)
		if m.helpOff != s.off {
			t.Fatalf("after %v: off %d, want %d", s.keys, m.helpOff, s.off)
		}
	}
}

func TestHelpPageSteps(t *testing.T) {
	m := &Model{w: 40, h: 12} // bh 10, 22 rows, max 12, page 8
	top := helpMax(len(helpLines()), m.bodyH())
	for _, s := range []struct {
		a   action
		off int
	}{{actPageDown, 8}, {actPageDown, top}, {actPageUp, top - 8}, {actPageUp, 0}, {actBottom, top}, {actTop, 0}} {
		m.helpMove(s.a)
		if m.helpOff != s.off {
			t.Fatalf("action %v: off %d, want %d", s.a, m.helpOff, s.off)
		}
	}
	m.h = 3 // bh 1: page is 1
	m.helpMove(actPageDown)
	if m.helpOff != 1 {
		t.Errorf("page at bh 1: %d, want 1", m.helpOff)
	}
}

func TestHelpResetOnOpen(t *testing.T) {
	m := helpAt(t, 40, 20)
	press(m, "G")
	press(m, "?")
	press(m, "?")
	if m.helpOff != 0 {
		t.Errorf("reopened at %d", m.helpOff)
	}
	press(m, "G", "esc", "?")
	if m.helpOff != 0 {
		t.Errorf("reopened after Esc at %d", m.helpOff)
	}
}

func TestHelpResize(t *testing.T) {
	m := helpAt(t, 40, 20)
	press(m, "G")
	send(m, tea.WindowSizeMsg{Width: 40, Height: 30})
	if m.helpOff != 0 {
		t.Errorf("taller: %d, want 0", m.helpOff)
	}
	if got := plain(m); strings.Contains(got, "more") {
		t.Errorf("markers when all fit:\n%s", got)
	}
	m.helpOff = 7 // stale from a taller window
	send(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	if want := helpMax(len(helpLines()), m.bodyH()); m.helpOff != want {
		t.Errorf("shorter: %d, want %d", m.helpOff, want)
	}
}

func TestHelpInertKeys(t *testing.T) {
	m := helpAt(t, 40, 20)
	before := plain(m)
	tab := m.tab
	press(m, "tab", "enter", "v", "e", "s", "r", "h", "l")
	if !m.help || m.tab != tab || plain(m) != before || len(m.stack) != 0 {
		t.Errorf("an inert key changed the help:\n%s", plain(m))
	}
}

func TestHelpQuits(t *testing.T) {
	m := helpAt(t, 40, 20)
	if cmd := m.press("q"); cmd == nil {
		t.Error("q did nothing in help")
	}
}

func TestHelpFromListBoardDetail(t *testing.T) {
	for name, pre := range map[string][]key{
		"list":  nil,
		"board": {"v"},
		"plan":  {"tab"},
	} {
		m := open(t, copyFixture(t, "next-mixed"), 40, 20)
		press(m, pre...)
		press(m, "?", "j")
		if !m.help || m.helpOff != 1 {
			t.Errorf("%s: help %v off %d", name, m.help, m.helpOff)
		}
	}
	m := open(t, copyFixture(t, "next-mixed"), 40, 20)
	press(m, "enter")
	if len(m.stack) == 0 {
		t.Fatal("no detail opened")
	}
	press(m, "?", "G")
	wantTop := helpMax(len(helpLines()), m.bodyH())
	if !m.help || m.helpOff != wantTop {
		t.Errorf("detail: help %v off %d", m.help, m.helpOff)
	}
	press(m, "?")
	if m.help || len(m.stack) == 0 {
		t.Error("closing help left the detail")
	}
}

// TestHelpEveryRowShows steps the offset over body heights 3 to 30: every
// row appears unmarked in some frame.
func TestHelpEveryRowShows(t *testing.T) {
	rows := helpLines()
	plainAll := plainRows(rows)
	for bh := 3; bh <= 30; bh++ {
		seen := map[int]bool{}
		for off := 0; off <= helpMax(len(rows), bh); off++ {
			f := plainRows(helpFrame(rows, off, bh))
			if len(f) != bh {
				t.Fatalf("bh %d off %d: %d rows", bh, off, len(f))
			}
			for i, r := range f {
				if r == upMark || r == downMark {
					continue
				}
				if idx := off + i; idx < len(rows) && r == plainAll[idx] {
					seen[idx] = true
				}
			}
		}
		for i := range rows {
			if !seen[i] {
				t.Errorf("bh %d: row %d (%q) never shown", bh, i, plainAll[i])
			}
		}
	}
}

// TestHelpFits40 keeps every help row inside 39 columns, so Frame never
// cuts one at 40 wide.
func TestHelpFits40(t *testing.T) {
	for _, b := range bindings {
		if w := shown.Width(b.label); w > 14 {
			t.Errorf("label %q is %d wide, max 14", text(b.label, 80), w)
		}
		if w := 2 + 14 + shown.Width(b.help); w > 39 {
			t.Errorf("row %q is %d wide, max 39", text(b.help, 80), w)
		}
	}
}

func TestHelpStaysAtEnds(t *testing.T) {
	m := helpAt(t, 40, 20)
	for _, k := range []key{"k", "up", "g", "home", "pgup"} {
		press(m, k)
		if m.helpOff != 0 {
			t.Errorf("%s at the top: off %d", k, m.helpOff)
		}
	}
	press(m, "G")
	wantTop := helpMax(len(helpLines()), m.bodyH())
	for _, k := range []key{"j", "down", "G", "end", "pgdown", "space"} {
		press(m, k)
		if m.helpOff != wantTop {
			t.Errorf("%s at the end: off %d", k, m.helpOff)
		}
	}
}

// TestHelpEveryRowByPages pages down from 0 at body heights 3 to 30.
func TestHelpEveryRowByPages(t *testing.T) {
	rows := helpLines()
	plainAll := plainRows(rows)
	for bh := 3; bh <= 30; bh++ {
		m := &Model{w: 40, h: bh + 2}
		seen := map[int]bool{}
		for {
			for i, r := range plainRows(helpFrame(rows, m.helpOff, bh)) {
				if idx := m.helpOff + i; r != upMark && r != downMark && idx < len(rows) && r == plainAll[idx] {
					seen[idx] = true
				}
			}
			if m.helpOff >= helpMax(len(rows), bh) {
				break
			}
			m.helpMove(actPageDown)
		}
		for i := range rows {
			if !seen[i] {
				t.Errorf("bh %d: row %d never shown by paging", bh, i)
			}
		}
	}
}

func TestHelpResetFromBoardAndDetail(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 40, 20)
	press(m, "v", "?", "G", "?", "?")
	if !m.help || m.helpOff != 0 {
		t.Errorf("board: help %v off %d", m.help, m.helpOff)
	}
	m = open(t, copyFixture(t, "next-mixed"), 40, 20)
	press(m, "enter", "?", "G", "?", "?")
	if !m.help || m.helpOff != 0 || len(m.stack) == 0 {
		t.Errorf("detail: help %v off %d stack %d", m.help, m.helpOff, len(m.stack))
	}
}

func TestHelpShrinkFromLarge(t *testing.T) {
	want := plain(helpAt(t, 40, 20))
	m := helpAt(t, 80, 24)
	send(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	if m.helpOff != 0 || plain(m) != want {
		t.Errorf("shrink is not the top frame, off %d", m.helpOff)
	}
	press(m, "G")
	send(m, tea.WindowSizeMsg{Width: 80, Height: len(helpLines()) + 2})
	if m.helpOff != 0 || strings.Contains(plain(m), "more") {
		t.Errorf("grow: off %d", m.helpOff)
	}
}

func TestHelpFramesAndEsc(t *testing.T) {
	for name, pre := range map[string][]key{"list": nil, "board": {"v"}, "plan": {"tab"}} {
		m := open(t, copyFixture(t, "next-mixed"), 40, 20)
		press(m, pre...)
		press(m, "?")
		top := plain(m)
		if !strings.Contains(top, downMark) || strings.Contains(top, upMark) || !strings.Contains(top, "Tab") {
			t.Errorf("%s top frame:\n%s", name, top)
		}
		press(m, "G")
		end := plain(m)
		if !strings.Contains(end, upMark) || strings.Contains(end, downMark) || !strings.Contains(end, "q, Ctrl-C") {
			t.Errorf("%s end frame:\n%s", name, end)
		}
		press(m, "esc")
		if m.help {
			t.Errorf("%s: Esc left help open", name)
		}
	}
	m := open(t, copyFixture(t, "next-mixed"), 40, 20)
	press(m, "enter")
	before, n := plain(m), len(m.stack)
	press(m, "?", "G", "esc")
	if m.help || len(m.stack) != n || plain(m) != before {
		t.Error("detail: Esc did not return to the same detail")
	}
	press(m, "?", "G")
	if !strings.Contains(plain(m), upMark) {
		t.Error("detail help did not scroll")
	}
}

// TestHelpFits80x24: every row shows at the default size, so Esc and q are
// never behind a marker there.
func TestHelpFits80x24(t *testing.T) {
	m := &Model{w: 80, h: 24}
	if top := helpMax(len(helpLines()), m.bodyH()); top != 0 {
		t.Fatalf("help overflows 80x24 by %d rows", top)
	}
}
