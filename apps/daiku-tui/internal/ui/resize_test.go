package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

func TestResizeModeActivation(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 120, 24)
	if m.resize {
		t.Fatal("resize starts active")
	}
	if m.leftPct != 40 {
		t.Fatalf("leftPct %d, want 40", m.leftPct)
	}
	press(m, "w")
	if !m.resize {
		t.Fatal("w did not enter resize mode")
	}
	if m.leftPct != 40 {
		t.Fatalf("entering resize changed leftPct to %d", m.leftPct)
	}
}

func TestResizeModeNoOpCases(t *testing.T) {
	narrow := synthetic(boardView(1, 1, 1, 1, 1), 79, 24)
	press(narrow, "w")
	if narrow.resize {
		t.Error("resize entered below splitW")
	}

	unloaded := New("unused", testEnv())
	unloaded.w, unloaded.h = 120, 24
	press(unloaded, "w")
	if unloaded.resize {
		t.Error("resize entered before the first view")
	}

	zoomed := synthetic(boardView(1, 1, 1, 1, 1), 120, 24)
	press(zoomed, "z", "w")
	if zoomed.resize {
		t.Error("resize entered while zoomed")
	}

	top := synthetic(boardView(1, 1, 1, 1, 1), 120, 24)
	top.layout = layoutTop
	press(top, "w")
	if top.resize {
		t.Error("resize entered in the top layout")
	}
}

func TestResizeArrowsAndExit(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w")
	press(m, "right")
	if m.leftPct != 42 {
		t.Fatalf("right leftPct %d, want 42", m.leftPct)
	}
	press(m, "left")
	if m.leftPct != 40 {
		t.Fatalf("left leftPct %d, want 40", m.leftPct)
	}
	for i := 0; i < 30; i++ {
		press(m, "left")
	}
	if lo, _ := resizeRange(100); m.leftPct != lo {
		t.Fatalf("clamped leftPct %d, want %d", m.leftPct, lo)
	}
	if got := m.leftW(); got != minColW {
		t.Fatalf("left pane %d, want %d", got, minColW)
	}
	press(m, "enter")
	if m.resize {
		t.Fatal("enter did not leave resize mode")
	}
	was := m.leftPct
	press(m, "right")
	if m.leftPct != was {
		t.Fatalf("normal right changed leftPct to %d", m.leftPct)
	}
	press(m, "w", "esc")
	if m.resize {
		t.Fatal("esc did not leave resize mode")
	}
}

func TestResizeQuitAndHelpPriority(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w")
	_, cmd := m.Update(keyMsg("q"))
	if !isQuit(cmd) {
		t.Fatal("q in resize mode did not quit")
	}

	m = synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w", "?")
	if !m.help || !m.resize {
		t.Fatalf("help=%v resize=%v, want both true", m.help, m.resize)
	}
	press(m, "esc")
	if m.help || !m.resize {
		t.Fatalf("after closing help help=%v resize=%v, want false true", m.help, m.resize)
	}
}

func TestResizeCueAndHelp(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	if strings.Contains(plain(m), "[resize]") {
		t.Fatal("resize cue shown before w")
	}
	press(m, "w")
	frame := plain(m)
	for _, want := range []string{"[resize]", "Left/Right (h/l) move boundary", "Enter/Esc done"} {
		if !strings.Contains(frame, want) {
			t.Errorf("cue lacks %q in\n%s", want, frame)
		}
	}

	press(m, "?")
	help := plain(m)
	for _, want := range []string{"Resize", "h, Left", "move boundary left", "l, Right", "move boundary right", "done"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q in\n%s", want, help)
		}
	}
	press(m, "?")
	if m.help || !m.resize {
		t.Fatalf("after help help=%v resize=%v, want false true", m.help, m.resize)
	}
	if !strings.Contains(plain(m), "[resize]") {
		t.Error("cue lost after closing help")
	}
}

func TestGoldenResizeCue(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w")
	got := plain(m)
	checkGolden(t, "resize-cue-100x24", got)
	checkWidths(t, "resize-cue-100x24", got, 100, 24)
}

func TestGoldenResizeHelp(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w", "?")
	got := plain(m)
	checkGolden(t, "resize-help-100x24", got)
	checkWidths(t, "resize-help-100x24", got, 100, 24)
}

func TestGoldenResizeMoved(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w", "right", "right", "enter")
	got := plain(m)
	checkGolden(t, "resize-moved-100x24", got)
	checkWidths(t, "resize-moved-100x24", got, 100, 24)
}

func TestResizeBoardFollowsSplit(t *testing.T) {
	m := synthetic(boardView(2, 3, 2, 1, 1), 120, 24)
	bs := &m.tabs[tabBuild]
	bs.sel = tk("D", 0)
	press(m, "v")
	ps := &m.tabs[tabPlan]
	n, pn := len(bs.brd.cols), len(ps.brd.cols)
	first, pFirst := bs.bd.first, ps.bd.first
	focus, pFocus := bs.bd.focus, ps.bd.focus

	press(m, "w", "right")
	if want := 120 * 42 / 100; m.leftW() != want {
		t.Fatalf("left pane %d, want %d", m.leftW(), want)
	}
	if want := window(n, visible(n, m.leftW()), focus, first); bs.bd.first != want {
		t.Errorf("Build board first %d, want %d", bs.bd.first, want)
	}
	if want := window(pn, visible(pn, m.leftW()), pFocus, pFirst); ps.bd.first != want {
		t.Errorf("Plan board first %d, want %d", ps.bd.first, want)
	}

	press(m, "enter")
	press(m, "tab")
	if want := 120 * 42 / 100; m.leftW() != want {
		t.Errorf("Plan left pane %d, want %d", m.leftW(), want)
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	if m.leftPct != 42 || m.leftW() != 42 {
		t.Errorf("after window resize pct=%d left=%d, want 42 42", m.leftPct, m.leftW())
	}
}

func TestResizeMarkdownRefits(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 100, 30)
	openList(m, draftFile)
	l := m.top()
	if l == nil || l.kind != lvFile || !l.md {
		t.Fatal("no markdown reading open")
	}
	oldW := m.detailW()
	if l.wrapW != oldW {
		t.Fatalf("wrap width %d, want %d", l.wrapW, oldW)
	}

	press(m, "w")
	l.off = len(l.wrapped)
	_, cmd := m.Update(keyMsg("right"))
	if cmd == nil {
		t.Fatal("split change did not start a refit")
	}
	feed(m, cmd)
	l = m.top()
	if m.detailW() == oldW {
		t.Errorf("detail width stayed at %d", oldW)
	}
	if l.wrapW != m.detailW() {
		t.Errorf("wrap width %d, want %d", l.wrapW, m.detailW())
	}
	if want := max(len(l.wrapped)-m.fileH(), 0); l.off != want {
		t.Errorf("scroll offset %d, want %d", l.off, want)
	}
}

func TestResizeNoFrameChange(t *testing.T) {
	cases := []struct {
		name string
		make func() *Model
	}{
		{"narrow", func() *Model { return synthetic(boardView(1, 1, 1, 1, 1), 79, 24) }},
		{"zoomed", func() *Model {
			m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
			press(m, "z")
			return m
		}},
		{"top", func() *Model {
			m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
			m.layout = layoutTop
			return m
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := c.make()
			before := plain(m)
			press(m, "w", "left", "right")
			if got := plain(m); got != before {
				t.Errorf("frame changed:\nbefore\n%s\nafter\n%s", before, got)
			}
		})
	}
}

// sepCol is the display column of the separator in the first body row.
func sepCol(m *Model) int {
	l := bodyRows(m)[0]
	return utf8.RuneCountInString(l[:strings.Index(l, paneSep)])
}

func TestResizeLayoutRightDirection(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	m.layout = layoutRight
	press(m, "w")
	start := sepCol(m)
	press(m, "left")
	if got := sepCol(m); got >= start {
		t.Errorf("Left moved the separator from %d to %d", start, got)
	}
	press(m, "right", "right")
	if got := sepCol(m); got <= start {
		t.Errorf("Right moved the separator from %d to %d", start, got)
	}
	m = synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w")
	start = sepCol(m)
	press(m, "left")
	if got := sepCol(m); got >= start {
		t.Errorf("default layout: Left moved the separator from %d to %d", start, got)
	}
}

func TestResizeRange(t *testing.T) {
	cases := []struct{ w, lo, hi int }{{80, 30, 69}, {100, 24, 75}, {120, 20, 79}}
	for _, c := range cases {
		lo, hi := resizeRange(c.w)
		if lo != c.lo || hi != c.hi {
			t.Errorf("resizeRange(%d) = %d, %d; want %d, %d", c.w, lo, hi, c.lo, c.hi)
		}
		if l, _, _ := panes(c.w, lo); l != minColW {
			t.Errorf("w %d: lo %d gives left %d", c.w, lo, l)
		}
		if l, _, _ := panes(c.w, lo-1); l != minColW && lo > 0 && c.w*(lo-1)/100 >= minColW {
			t.Errorf("w %d: lo-1 still effective", c.w)
		}
		if l, _, _ := panes(c.w, hi); l > c.w-1-minColW || c.w*hi/100 > c.w-1-minColW {
			t.Errorf("w %d: hi %d overflows", c.w, hi)
		}
		if c.w*(hi+1)/100 <= c.w-1-minColW {
			t.Errorf("w %d: hi+1 still effective", c.w)
		}
	}
}

func TestResizeNoDeadTravel(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w")
	for i := 0; i < 30; i++ {
		press(m, "left")
	}
	at := m.leftW()
	press(m, "right")
	if m.leftW() <= at {
		t.Errorf("first Right at the floor left %d -> %d", at, m.leftW())
	}
	for i := 0; i < 40; i++ {
		press(m, "right")
	}
	at = m.leftW()
	press(m, "left")
	if m.leftW() >= at {
		t.Errorf("first Left at the ceiling left %d -> %d", at, m.leftW())
	}
}

func TestResizeDefaultsUnchanged(t *testing.T) {
	for _, c := range [][3]int{{80, 32, 47}, {100, 40, 59}, {120, 48, 71}} {
		if l, r, _ := panes(c[0], 40); l != c[1] || r != c[2] {
			t.Errorf("w %d: %d/%d, want %d/%d", c[0], l, r, c[1], c[2])
		}
	}
}

func TestResizeEndsWhenSplitGoes(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 120, 24)
	press(m, "w")
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
	if m.resize {
		t.Fatal("resize stayed on below splitW")
	}
	if strings.Contains(plain(m), "[resize]") {
		t.Error("[resize] still in the tab bar")
	}
	before := m.leftPct
	press(m, "left")
	if m.leftPct != before {
		t.Errorf("Left changed leftPct %d -> %d", before, m.leftPct)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	if m.resize {
		t.Error("growing back re-entered resize mode")
	}
}

func TestResizeHelpFirst(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w", "?")
	rows := bodyRows(m)
	if len(rows) < 6 {
		t.Fatalf("only %d body rows", len(rows))
	}
	top := strings.Join(rows[:6], "\n")
	if !strings.Contains(top, "move boundary left") {
		t.Errorf("resize keys not in the first rows:\n%s", top)
	}
}

func TestResizeHL(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	press(m, "w", "l")
	if m.leftPct != 42 {
		t.Fatalf("l: leftPct %d, want 42", m.leftPct)
	}
	press(m, "h", "h")
	if m.leftPct != 38 {
		t.Fatalf("h: leftPct %d, want 38", m.leftPct)
	}
	m = synthetic(boardView(1, 1, 1, 1, 1), 100, 24)
	m.layout = layoutRight
	press(m, "w")
	start := sepCol(m)
	press(m, "h")
	if got := sepCol(m); got >= start {
		t.Errorf("h in layoutRight moved the separator %d -> %d", start, got)
	}
}
