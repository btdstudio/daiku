package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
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
	if !top.resize {
		t.Error("resize did not enter in the top layout")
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
	if want := max(len(l.wrapped)+endPad-m.fileH(), 0); l.off != want {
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
		{"narrow right", func() *Model {
			m := synthetic(boardView(1, 1, 1, 1, 1), 79, 24)
			m.layout = layoutRight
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

// topM is a loaded top-layout model at w x h.
func topM(w, h int) *Model {
	m := synthetic(boardView(2, 3, 2, 1, 1), w, h)
	m.layout = layoutTop
	return m
}

// ruleRow is the index of the rule among the body rows, which is the top
// pane's height.
func ruleRow(t *testing.T, m *Model) int {
	t.Helper()
	for i, l := range bodyRows(m) {
		if l != "" && strings.Trim(l, "─") == "" {
			return i
		}
	}
	t.Fatal("no rule row in\n" + plain(m))
	return -1
}

func TestSplitVDefaultMatchesOld(t *testing.T) {
	for bh := 18; bh <= 120; bh++ {
		top := max(bh*2/5, minTopH)
		if top >= bh-1 {
			top = max(bh/2, 1)
		}
		bot := max(bh-top-1, 1)
		if gt, gb := splitV(bh, 40); gt != top || gb != bot {
			t.Fatalf("bh %d: %d/%d, want %d/%d", bh, gt, gb, top, bot)
		}
	}
}

func TestSplitVFallbackBelow13(t *testing.T) {
	for bh := 1; bh < 13; bh++ {
		top := max(bh*2/5, minTopH)
		if top >= bh-1 {
			top = max(bh/2, 1)
		}
		bot := max(bh-top-1, 1)
		for _, pct := range []int{0, 40, 100} {
			if gt, gb := splitV(bh, pct); gt != top || gb != bot {
				t.Fatalf("bh %d pct %d: %d/%d, want %d/%d", bh, pct, gt, gb, top, bot)
			}
		}
	}
}

func TestSplitVClamps(t *testing.T) {
	for _, bh := range []int{13, 18, 40, 100} {
		for _, pct := range []int{-5, 0, 100, 150} {
			top, bot := splitV(bh, pct)
			if top < minTopH || bot < minBotH || top+1+bot != bh {
				t.Errorf("bh %d pct %d: %d/%d", bh, pct, top, bot)
			}
		}
	}
}

func TestRowsPctRoundTrip(t *testing.T) {
	for bh := 18; bh <= 100; bh++ {
		for rows := minTopH; rows <= bh-1-minBotH; rows++ {
			pct := rowsPct(rows, bh)
			if got, _ := splitV(bh, pct); got != rows {
				t.Fatalf("bh %d rows %d: pct %d gives %d", bh, rows, pct, got)
			}
			if pct > 0 {
				if got, _ := splitV(bh, pct-1); got >= rows {
					t.Fatalf("bh %d rows %d: pct %d is not the smallest", bh, rows, pct)
				}
			}
		}
	}
}

func TestResizeTopSharesIndependent(t *testing.T) {
	m := topM(100, 30)
	if m.leftPct != 40 || m.topPct != 40 {
		t.Fatalf("defaults %d/%d, want 40/40", m.leftPct, m.topPct)
	}
	press(m, "w", "down")
	if m.topPct == 40 || m.leftPct != 40 {
		t.Errorf("down: top %d left %d", m.topPct, m.leftPct)
	}
	m = synthetic(boardView(1, 1, 1, 1, 1), 100, 30)
	press(m, "w", "right")
	if m.leftPct != 42 || m.topPct != 40 {
		t.Errorf("right: left %d top %d", m.leftPct, m.topPct)
	}
}

func TestResizeTopCueAndHelp(t *testing.T) {
	m := topM(100, 30)
	press(m, "w")
	frame := plain(m)
	for _, want := range []string{"[resize]", "Up/Down (k/j) move boundary", "Enter/Esc done"} {
		if !strings.Contains(frame, want) {
			t.Errorf("cue lacks %q in\n%s", want, frame)
		}
	}
	if strings.Contains(frame, "Left/Right") {
		t.Error("top cue names Left/Right")
	}
	if n := shown.Width(shown.Show(strings.TrimRight(strings.Split(frame, "\n")[0], " "))); n > 80 {
		t.Errorf("cue row is %d wide, want at most 80", n)
	}
	press(m, "?")
	help := plain(m)
	for _, want := range []string{"Resize", "k, Up", "move boundary up", "j, Down", "move boundary down"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q in\n%s", want, help)
		}
	}
	if strings.Contains(help, "move boundary left") {
		t.Error("top help names Left")
	}
	// the side-by-side cue stays unchanged
	m = synthetic(boardView(1, 1, 1, 1, 1), 100, 30)
	press(m, "w")
	if f := plain(m); !strings.Contains(f, "Left/Right (h/l)") || strings.Contains(f, "Up/Down") {
		t.Errorf("side-by-side cue changed:\n%s", f)
	}
}

func TestResizeTopOneRowPerPress(t *testing.T) {
	m := topM(100, 30)
	press(m, "w")
	r := ruleRow(t, m)
	for _, c := range []struct {
		k    key
		want int
	}{{"up", -1}, {"down", 1}, {"k", -1}, {"j", 1}, {"up", -1}, {"up", -1}, {"down", 1}} {
		press(m, c.k)
		got := ruleRow(t, m)
		if got != r+c.want {
			t.Fatalf("%s: rule %d -> %d, want %+d", c.k, r, got, c.want)
		}
		r = got
	}
	if top, bot := m.splitV(); top+1+bot != m.bodyH() || top != r {
		t.Errorf("split %d/%d does not match rule %d", top, bot, r)
	}
}

func TestResizeTopLeftRightInert(t *testing.T) {
	m := topM(100, 30)
	press(m, "w")
	before, pct := plain(m), m.topPct
	press(m, "left", "right", "h", "l")
	if plain(m) != before || m.topPct != pct || m.leftPct != 40 {
		t.Error("Left/Right/h/l changed the top layout")
	}
	// Up/Down do nothing side by side
	s := synthetic(boardView(1, 1, 1, 1, 1), 100, 30)
	press(s, "w")
	before = plain(s)
	press(s, "up", "down", "k", "j")
	if plain(s) != before || s.leftPct != 40 || s.topPct != 40 {
		t.Error("Up/Down changed the side-by-side layout")
	}
}

func TestResizeTopEnds(t *testing.T) {
	m := topM(100, 30)
	press(m, "w")
	for i := 0; i < 40; i++ {
		press(m, "up")
	}
	if got := ruleRow(t, m); got != minTopH {
		t.Fatalf("top end: rule %d, want %d", got, minTopH)
	}
	pct := m.topPct
	if c := m.pressResize("up"); c != nil || m.topPct != pct {
		t.Error("Up at the 6-row end changed something")
	}
	press(m, "down")
	if got := ruleRow(t, m); got != minTopH+1 {
		t.Errorf("first Down from the end: rule %d, want %d", got, minTopH+1)
	}

	for i := 0; i < 60; i++ {
		press(m, "down")
	}
	bh := m.bodyH()
	if got := ruleRow(t, m); got != bh-1-minBotH {
		t.Fatalf("bottom end: rule %d, want %d", got, bh-1-minBotH)
	}
	pct = m.topPct
	if c := m.pressResize("down"); c != nil || m.topPct != pct {
		t.Error("Down at the 6-row end changed something")
	}
	press(m, "up")
	if got := ruleRow(t, m); got != bh-2-minBotH {
		t.Errorf("first Up from the end: rule %d, want %d", got, bh-2-minBotH)
	}
}

func TestResizeTopSharedAcrossTabs(t *testing.T) {
	m := topM(100, 30)
	press(m, "w", "down", "down", "enter")
	r := ruleRow(t, m)
	press(m, "tab")
	if got := ruleRow(t, m); got != r {
		t.Errorf("Plan rule %d, want %d", got, r)
	}
	press(m, "tab")
	if got := ruleRow(t, m); got != r {
		t.Errorf("Build rule %d, want %d", got, r)
	}
}

func TestResizeTopPlainReading(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	m.layout = layoutTop
	m.relayout(&m.tabs[m.tab])
	openPlain(t, m, root, draftFile, lines(100))
	l := m.top()
	if l == nil || l.kind != lvFile {
		t.Fatal("no file reading open")
	}
	wrapW := l.wrapW
	press(m, "w")
	for i := 0; i < 5; i++ {
		l.off = max(len(l.wrapped)+endPad-m.fileH(), 0)
		h := m.detailH()
		press(m, "up")
		if m.detailH() != h+1 {
			t.Fatalf("detail height %d, want %d", m.detailH(), h+1)
		}
		if l.wrapW != wrapW {
			t.Errorf("wrap width %d, want %d", l.wrapW, wrapW)
		}
		if want := max(len(l.wrapped)+endPad-m.fileH(), 0); l.off > want {
			t.Errorf("offset %d above %d", l.off, want)
		}
	}
	// the pane draws its new height
	if got := len(bodyRows(m)); got != m.bodyH() {
		t.Errorf("%d body rows, want %d", got, m.bodyH())
	}
	if !strings.Contains(plain(m), "line 100") {
		t.Error("last line not shown after the pane grew")
	}
}

func TestResizeTopMarkdownReading(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 100, 30)
	m.layout = layoutTop
	m.relayout(&m.tabs[m.tab])
	openList(m, draftFile)
	l := m.top()
	if l == nil || !l.md {
		t.Fatal("no markdown reading open")
	}
	wrapW := l.wrapW
	press(m, "w")
	l.off = len(l.wrapped)
	_, cmd := m.Update(keyMsg("up"))
	feed(m, cmd)
	l = m.top()
	if l.wrapW != wrapW || m.detailW() != wrapW {
		t.Errorf("wrap width %d (detail %d), want %d", l.wrapW, m.detailW(), wrapW)
	}
	if want := max(len(l.wrapped)+endPad-m.fileH(), 0); l.off > want {
		t.Errorf("offset %d above %d", l.off, want)
	}
}

func TestResizeTopBoardFollows(t *testing.T) {
	m := topM(100, 30)
	bs := &m.tabs[tabBuild]
	press(m, "w")
	h := m.colH(len(bs.brd.cols))
	press(m, "down", "down")
	if got := m.colH(len(bs.brd.cols)); got != h+2 {
		t.Errorf("colH %d, want %d", got, h+2)
	}
	press(m, "up", "up", "up")
	if got := m.colH(len(bs.brd.cols)); got != h-1 {
		t.Errorf("colH %d, want %d", got, h-1)
	}
	if rows := bodyRows(m); len(rows) != m.bodyH() {
		t.Errorf("%d body rows, want %d", len(rows), m.bodyH())
	}
}

func TestResizeTopNarrow(t *testing.T) {
	m := topM(79, 30)
	press(m, "w")
	if !m.resize {
		t.Fatal("w did not enter at 79 columns")
	}
	r := ruleRow(t, m)
	press(m, "down")
	if got := ruleRow(t, m); got != r+1 {
		t.Errorf("rule %d -> %d, want %d", r, got, r+1)
	}
	if n := shown.Width(shown.Show(strings.TrimRight(strings.Split(plain(m), "\n")[0], " "))); n > 79 {
		t.Errorf("cue row is %d wide at 79", n)
	}
}

func TestResizeLayoutKeyInertAndValuesKept(t *testing.T) {
	m := topM(100, 30)
	press(m, "w", "down", "down", "enter")
	top := m.topPct
	press(m, "w", "esc")
	m.layout = layoutLeft
	press(m, "w", "right", "enter")
	left := m.leftPct
	m.layout = layoutTop
	press(m, "w")
	before := plain(m)
	press(m, "L")
	if m.layout != layoutTop || plain(m) != before || !m.resize {
		t.Error("L acted inside resize mode")
	}
	press(m, "enter")
	for i := 0; i < 3; i++ {
		press(m, "L")
	}
	if m.topPct != top || m.leftPct != left {
		t.Errorf("after cycling top %d left %d, want %d %d", m.topPct, m.leftPct, top, left)
	}
}

func TestResizeTopModeEnds(t *testing.T) {
	m := topM(100, 30)
	press(m, "w")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 15}) // too small
	if m.resize {
		t.Error("mode stayed in a too-small window")
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.resize {
		t.Error("growing back re-entered the mode")
	}
	press(m, "w")
	m.zoom = true
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.resize {
		t.Error("mode stayed while zoomed")
	}
	// a layout that stops splitting ends the mode on the next resize
	m = topM(100, 30)
	press(m, "w")
	m.layout = layoutLeft
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	if m.resize {
		t.Error("mode stayed once no split showed")
	}
}

func TestGoldenResizeTopCue(t *testing.T) {
	m := topM(100, 30)
	press(m, "w")
	got := plain(m)
	checkGolden(t, "resize-top-cue-100x30", got)
	checkWidths(t, "resize-top-cue-100x30", got, 100, 30)
}

func TestGoldenResizeTopMoved(t *testing.T) {
	m := topM(100, 30)
	press(m, "w", "down", "down", "down")
	got := plain(m)
	checkGolden(t, "resize-top-moved-100x30", got)
	checkWidths(t, "resize-top-moved-100x30", got, 100, 30)
}

func TestResizeNarrowCue(t *testing.T) {
	const short = "Up/Down, Enter"
	for _, w := range []int{40, 50, 67} {
		m := topM(w, 24)
		press(m, "w")
		first := strings.Split(plain(m), "\n")[0]
		if !strings.Contains(first, "[resize]") || !strings.Contains(first, short) {
			t.Errorf("w=%d first row %q lacks [resize] or the short cue", w, first)
		}
		if strings.Contains(first, "move boundary") {
			t.Errorf("w=%d first row %q has the full cue", w, first)
		}
	}
	for _, w := range []int{68, 100} {
		m := topM(w, 24)
		press(m, "w")
		first := strings.Split(plain(m), "\n")[0]
		if !strings.Contains(first, "[resize]") || !strings.Contains(first, "Up/Down (k/j) move boundary, Enter/Esc done") {
			t.Errorf("w=%d first row %q lacks the full top cue", w, first)
		}
	}
	m := synthetic(boardView(1, 1, 1, 1, 1), 80, 24)
	press(m, "w")
	if first := strings.Split(plain(m), "\n")[0]; !strings.Contains(first, "Left/Right (h/l) move boundary, Enter/Esc done") {
		t.Errorf("80 cols side by side first row %q lacks the full cue", first)
	}
}
