package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// boardView is a synthetic View with n tickets in each column, in board order
// (draft, ready, in build, done, closed), and the standard plan phases.
func boardView(n ...int) viewrules.View {
	var v viewrules.View
	v.Build.ListOrder = viewrules.ListOrder
	v.Build.BoardOrder = viewrules.BoardOrder
	ki := func(kind string) viewrules.KindIcon { return viewrules.KindIcon{Kind: kind, Icon: "open"} }
	v.Build.ColumnKinds = viewrules.ColumnKinds{
		Draft: ki(viewrules.KindDraft), Ready: ki(viewrules.KindReady), InBuild: ki(viewrules.KindInBuild),
		Done: ki(viewrules.KindDone), Closed: ki(viewrules.KindDone),
	}
	mk := func(col, prefix string, n int) []viewrules.Row {
		var rs []viewrules.Row
		for i := 0; i < n; i++ {
			id := fmt.Sprintf("%s-%02d", prefix, i)
			rs = append(rs, viewrules.Row{
				Ticket: "build/tickets/" + id + ".md", ID: id, Column: col, Kind: viewrules.KindReady, Icon: "open",
				Title: "Ticket " + id + " with a title", Type: "task", Repo: "api",
			})
		}
		return rs
	}
	get := func(i int) int {
		if i < len(n) {
			return n[i]
		}
		return 0
	}
	v.Build.Columns = viewrules.Columns{
		Draft: mk(viewrules.ColDraft, "D", get(0)), Ready: mk(viewrules.ColReady, "R", get(1)),
		InBuild: mk(viewrules.ColInBuild, "B", get(2)), Done: mk(viewrules.ColDone, "X", get(3)),
		Closed: mk(viewrules.ColClosed, "C", get(4)),
	}
	v.Plan.Phases = []string{"intake", "research", "explore", "synthesis", "spec", "architecture", "breakdown", "publish"}
	return v
}

func TestWindow(t *testing.T) {
	for n := 1; n <= 9; n++ {
		for w := 22; w <= 200; w++ {
			vis := visible(n, w)
			if vis < 1 || vis > n || (w >= minColW && vis > w/minColW) {
				t.Fatalf("visible(%d,%d) = %d", n, w, vis)
			}
			first := 0
			for focus := 0; focus < n; focus++ { // sweep right
				next := window(n, vis, focus, first)
				if focus < next || focus >= next+vis {
					t.Fatalf("n=%d w=%d focus=%d: window %d..%d hides it", n, w, focus, next, next+vis-1)
				}
				if d := next - first; d < 0 || d > 1 {
					t.Fatalf("n=%d w=%d focus=%d: slid %d", n, w, focus, d)
				}
				first = next
			}
			for focus := n - 1; focus >= 0; focus-- { // and back left
				next := window(n, vis, focus, first)
				if focus < next || focus >= next+vis {
					t.Fatalf("left: n=%d w=%d focus=%d: window %d hides it", n, w, focus, next)
				}
				if d := first - next; d < 0 || d > 1 {
					t.Fatalf("left: n=%d w=%d focus=%d: slid %d", n, w, focus, d)
				}
				first = next
			}
		}
	}
	for _, c := range []struct{ w, n, want int }{{40, 5, 1}, {80, 5, 3}, {120, 5, 5}, {120, 8, 5}, {60, 5, 2}, {200, 5, 5}} {
		if got := visible(c.n, c.w); got != c.want {
			t.Errorf("visible(%d,%d) = %d, want %d", c.n, c.w, got, c.want)
		}
	}
}

func tk(col string, i int) key {
	return key(fmt.Sprintf("build/tickets/%s-%02d.md", col, i))
}

func TestBoardKeysAndFocus(t *testing.T) {
	m := synthetic(boardView(2, 3, 2, 1, 1), 120, 40)
	ts := &m.tabs[tabBuild]
	if ts.mode != modeList {
		t.Fatal("start mode is not list")
	}
	press(m, "h", "l") // nothing on a list
	if ts.bd.focus != 0 || ts.mode != modeList {
		t.Error("h/l acted on a list")
	}
	ts.sel = tk("D", 0)
	press(m, "v")
	if ts.mode != modeBoard {
		t.Fatal("v did not open the board")
	}
	press(m, "h")
	if ts.bd.focus != 0 {
		t.Error("h moved off the first column")
	}
	press(m, "l")
	if ts.bd.focus != 1 {
		t.Errorf("l: focus %d", ts.bd.focus)
	}
	press(m, "right", "right", "right", "right", "l")
	if ts.bd.focus != 4 {
		t.Errorf("right edge: focus %d", ts.bd.focus)
	}
	press(m, "left", "h")
	if ts.bd.focus != 2 {
		t.Errorf("left: focus %d", ts.bd.focus)
	}
	press(m, "v")
	if ts.mode != modeList {
		t.Error("second v did not return to the list")
	}
}

func TestBoardTabKeepsModes(t *testing.T) {
	m := synthetic(boardView(2, 3, 2, 1, 1), 120, 40)
	press(m, "v", "l", "l", "j")
	b := m.tabs[tabBuild]
	press(m, "tab")
	if m.tabs[tabPlan].mode != modeList {
		t.Error("plan tab changed mode")
	}
	press(m, "tab")
	if m.tabs[tabBuild].mode != modeBoard || m.tabs[tabBuild].bd.focus != b.bd.focus ||
		m.tabs[tabBuild].bd.cols[2] != b.bd.cols[2] {
		t.Errorf("build board state changed over Tab: %+v vs %+v", m.tabs[tabBuild].bd, b.bd)
	}
	press(m, "tab", "v")
	press(m, "tab", "tab")
	if m.tabs[tabPlan].mode != modeBoard || m.tabs[tabBuild].mode != modeBoard {
		t.Error("modes lost over two Tabs")
	}
}

func TestBoardColumnScrollIsOwn(t *testing.T) {
	m := synthetic(boardView(3, 30, 3), 120, 40)
	ts := &m.tabs[tabBuild]
	ts.sel = tk("D", 0)
	press(m, "v", "l")
	if ts.bd.focus != 1 {
		t.Fatal("not on Ready")
	}
	for i := 0; i < 15; i++ {
		press(m, "j")
	}
	if ts.bd.cols[1].scroll == 0 {
		t.Error("Ready did not scroll")
	}
	if ts.bd.cols[1].sel != tk("R", 15) {
		t.Errorf("sel %q", ts.bd.cols[1].sel)
	}
	if ts.bd.cols[0].scroll != 0 || ts.bd.cols[2].scroll != 0 {
		t.Error("another column scrolled")
	}
	press(m, "G")
	if ts.bd.cols[1].sel != tk("R", 29) {
		t.Errorf("G: sel %q", ts.bd.cols[1].sel)
	}
	press(m, "j")
	if ts.bd.cols[1].sel != tk("R", 29) {
		t.Error("j at the end moved")
	}
	// The selected card stays in view: the frame shows its id.
	if f := plain(m); !strings.Contains(f, "R-29") {
		t.Errorf("last card not shown:\n%s", f)
	}
	press(m, "g")
	if ts.bd.cols[1].sel != tk("R", 0) || ts.bd.cols[1].scroll != 0 {
		t.Errorf("g: %+v", ts.bd.cols[1])
	}
	press(m, "pgdown")
	if i := ts.brd.cols[1].index(ts.bd.cols[1].sel); i < 2 {
		t.Errorf("PgDn moved to card %d", i)
	}
	press(m, "pgup")
	if ts.bd.cols[1].sel != tk("R", 0) {
		t.Errorf("PgUp: %q", ts.bd.cols[1].sel)
	}
}

func TestBoardColumnMemory(t *testing.T) {
	m := synthetic(boardView(2, 4, 3), 120, 40)
	ts := &m.tabs[tabBuild]
	ts.sel = tk("D", 0)
	press(m, "v", "l", "j") // Ready, second card
	if ts.bd.cols[1].sel != tk("R", 1) {
		t.Fatalf("sel %q", ts.bd.cols[1].sel)
	}
	press(m, "l")
	if ts.bd.cols[2].sel != tk("B", 0) {
		t.Errorf("unvisited column did not select its first card: %q", ts.bd.cols[2].sel)
	}
	press(m, "h")
	if ts.bd.cols[1].sel != tk("R", 1) {
		t.Errorf("Ready forgot its card: %q", ts.bd.cols[1].sel)
	}
	press(m, "l", "l", "j") // Done is empty: nothing to select
	if ts.bd.cols[3].sel != "" {
		t.Error("empty column has a selection")
	}
	press(m, "j", "k", "G", "g", "pgdown")
	if ts.bd.cols[3].sel != "" || ts.bd.focus != 3 {
		t.Error("moves acted on an empty column")
	}
}

func TestBoardHandOff(t *testing.T) {
	m := synthetic(boardView(2, 4, 3, 1, 2), 120, 40)
	ts := &m.tabs[tabBuild]
	// AC11: a Ready ticket on the list, then the board, then back.
	ts.sel = tk("R", 2)
	press(m, "v")
	if ts.bd.focus != 1 || ts.bd.cols[1].sel != tk("R", 2) {
		t.Errorf("board: focus %d sel %q", ts.bd.focus, ts.bd.cols[1].sel)
	}
	press(m, "v")
	if ts.sel != tk("R", 2) {
		t.Errorf("list: sel %q", ts.sel)
	}
	// Board to list moves the list selection.
	press(m, "v", "l", "j")
	press(m, "v")
	if ts.sel != tk("B", 1) {
		t.Errorf("list sel %q, want B-01", ts.sel)
	}
	// AC13: a Closed card is not a list row; the list keeps its selection.
	press(m, "v", "l", "l")
	if ts.bd.focus != 4 {
		t.Fatalf("focus %d", ts.bd.focus)
	}
	press(m, "v")
	if ts.sel != tk("B", 1) {
		t.Errorf("closed card changed the list selection to %q", ts.sel)
	}
	// An empty column does the same.
	m2 := synthetic(boardView(0, 2), 120, 40)
	t2 := &m2.tabs[tabBuild]
	press(m2, "v") // list sel R-00 is in Ready
	press(m2, "h")
	press(m2, "v")
	if t2.sel != tk("R", 0) {
		t.Errorf("empty column: list sel %q", t2.sel)
	}
}

func TestBoardHandOffPlan(t *testing.T) {
	v := boardView()
	p := planRow("1-a", "draft")
	q := planRow("2-b", "draft")
	q.Column, q.Phase = "spec", "spec"
	v.Plan.Plans = []viewrules.PlanRow{p, q}
	v.Plan.Ideas = []viewrules.IdeaRow{{ID: 1, Title: "idea", Status: "open"}}
	m := synthetic(v, 120, 40)
	press(m, "tab", "G") // the last row is the idea or an ADR, not a plan
	ts := &m.tabs[tabPlan]
	press(m, "v")
	if ts.bd.focus != 0 || ts.bd.cols[0].sel != "1-a" {
		t.Errorf("first visit: focus %d sel %q", ts.bd.focus, ts.bd.cols[0].sel)
	}
	press(m, "l", "l", "l", "l") // spec
	if ts.bd.focus != 4 || ts.bd.cols[4].sel != "2-b" {
		t.Fatalf("focus %d sel %q", ts.bd.focus, ts.bd.cols[4].sel)
	}
	press(m, "v", "G", "v")
	if ts.bd.focus != 4 || ts.bd.cols[4].sel != "2-b" {
		t.Errorf("return visit: focus %d sel %q", ts.bd.focus, ts.bd.cols[4].sel)
	}
}

func TestBoardKeysIgnoredInHelpAndSmall(t *testing.T) {
	m := synthetic(boardView(2, 3), 120, 40)
	ts := &m.tabs[tabBuild]
	ts.sel = tk("D", 0)
	press(m, "?", "v", "h", "l")
	if ts.mode != modeList || !m.help {
		t.Error("v changed the mode while help was open")
	}
	press(m, "?", "v")
	if ts.mode != modeBoard || ts.bd.focus != 0 {
		t.Fatalf("mode %v focus %d", ts.mode, ts.bd.focus)
	}
	press(m, "?", "l", "h", "v")
	if ts.mode != modeBoard || ts.bd.focus != 0 || !m.help {
		t.Errorf("help: mode %v focus %d help %v", ts.mode, ts.bd.focus, m.help)
	}
	press(m, "?")
	send(m, tea.WindowSizeMsg{Width: 30, Height: 10})
	press(m, "l", "v")
	if ts.bd.focus != 0 || ts.mode != modeBoard {
		t.Error("keys acted below 40x20")
	}
	if _, c := m.Update(keyMsg("q")); !isQuit(c) {
		t.Error("q did not quit when small")
	}
}

func TestBoardResizeKeepsFocusVisible(t *testing.T) {
	m := synthetic(boardView(2, 3, 2, 1, 1), wide, 40)
	ts := &m.tabs[tabBuild]
	ts.sel = tk("D", 0)
	press(m, "v", "l", "l", "l", "l")
	send(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	if ts.bd.first != 4 {
		t.Errorf("first %d at 40 wide, focus 4", ts.bd.first)
	}
	send(m, tea.WindowSizeMsg{Width: wide, Height: 40})
	if ts.bd.first != 0 {
		t.Errorf("first %d at %d wide", ts.bd.first, wide)
	}
}

func TestBoardPlanWindowSlides(t *testing.T) {
	m := synthetic(boardView(), wide, 40)
	press(m, "tab", "v")
	ts := &m.tabs[tabPlan]
	for i := 0; i < 7; i++ {
		press(m, "l")
		n, vis := len(ts.brd.cols), visible(len(ts.brd.cols), m.leftW())
		if ts.bd.focus < ts.bd.first || ts.bd.focus >= ts.bd.first+vis {
			t.Fatalf("step %d: focus %d outside %d..%d of %d", i, ts.bd.focus, ts.bd.first, ts.bd.first+vis-1, n)
		}
	}
	if ts.bd.first != 3 {
		t.Errorf("first %d, want 3 (8 columns, 5 visible)", ts.bd.first)
	}
}

// AC12: a column whose sel names no card still steps.
func TestBoardStepFromMissingSelection(t *testing.T) {
	m := synthetic(boardView(0, 3), 120, 40)
	ts := &m.tabs[tabBuild]
	ts.sel = tk("R", 0)
	press(m, "v")
	f := ts.bd.focus
	cs := &ts.bd.cols[f]
	cards := ts.brd.cols[f].cards
	if len(cards) != 3 {
		t.Fatalf("focus %d has %d cards", f, len(cards))
	}
	cs.sel = "gone"
	press(m, "j")
	if cs.sel != cards[0].key {
		t.Errorf("j from missing: %q", cs.sel)
	}
	cs.sel = "gone"
	press(m, "G")
	if cs.sel != cards[2].key {
		t.Errorf("G from missing: %q", cs.sel)
	}
	press(m, "g")
	if cs.sel != cards[0].key {
		t.Errorf("g: %q", cs.sel)
	}
	press(m, "j")
	if cs.sel != cards[1].key {
		t.Errorf("j from first: %q", cs.sel)
	}
}
