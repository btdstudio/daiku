package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

// wide is a window whose left pane is 120 cells, so every board column shows.
const wide = 300

func TestPanes(t *testing.T) {
	for w := 40; w <= 200; w++ {
		l, r, split := panes(w, 40)
		if split != (w >= 80) {
			t.Fatalf("w=%d split=%v", w, split)
		}
		if !split {
			if l != w || r != w {
				t.Fatalf("w=%d unsplit panes %d/%d", w, l, r)
			}
			continue
		}
		if l+1+r != w || l < minColW {
			t.Fatalf("w=%d panes %d/%d", w, l, r)
		}
	}
	for _, c := range [][3]int{{80, 32, 47}, {100, 40, 59}, {120, 48, 71}} {
		if l, r, _ := panes(c[0], 40); l != c[1] || r != c[2] {
			t.Errorf("w=%d: %d/%d, want %d/%d", c[0], l, r, c[1], c[2])
		}
	}
}

func TestPanesPercentage(t *testing.T) {
	for w := 40; w <= 200; w++ {
		for _, pct := range []int{-20, 0, 40, 100, 200} {
			l, r, split := panes(w, pct)
			if split != (w >= 80) {
				t.Fatalf("w=%d pct=%d split=%v", w, pct, split)
			}
			if !split {
				if l != w || r != w {
					t.Fatalf("w=%d pct=%d unsplit panes %d/%d", w, pct, l, r)
				}
				continue
			}
			if l < minColW || r < minColW || l+1+r != w {
				t.Fatalf("w=%d pct=%d panes %d/%d", w, pct, l, r)
			}
		}
	}
	if l, r, _ := panes(80, 0); l != minColW || r != 80-minColW-1 {
		t.Errorf("pct 0 at 80: %d/%d", l, r)
	}
	if l, r, _ := panes(80, 100); l != 80-minColW-1 || r != minColW {
		t.Errorf("pct 100 at 80: %d/%d", l, r)
	}
}

func TestModelPanesUsesLeftPct(t *testing.T) {
	m := New("unused", testEnv())
	m.w = 100
	if l, r, ok := m.panes(100); !ok || l != 40 || r != 59 {
		t.Fatalf("default split %d/%d ok=%v", l, r, ok)
	}
	m.leftPct = 60
	if l, r, ok := m.panes(100); !ok || l != 60 || r != 39 {
		t.Fatalf("adjusted split %d/%d ok=%v", l, r, ok)
	}
}

// TestBoardAtSplitWidth covers AC11: at 80 wide the board gets 32 cells, one
// column, and l slides the window.
func TestBoardAtSplitWidth(t *testing.T) {
	m := synthetic(boardView(2, 3, 2, 1, 1), 80, 24)
	ts := &m.tabs[tabBuild]
	ts.sel = tk("D", 0)
	press(m, "v")
	if n := visible(len(ts.brd.cols), m.leftW()); n != 1 {
		t.Fatalf("visible columns %d", n)
	}
	lines := strings.Split(shown.Plain(m.View().Content), "\n")
	for i, l := range lines[1 : len(lines)-1] {
		left, _, ok := strings.Cut(l, "│")
		if !ok || utf8.RuneCountInString(left) != m.leftW() {
			t.Fatalf("row %d: bad split %q", i, l)
		}
	}
	press(m, "l", "l")
	if ts.bd.focus != 2 || ts.bd.first != 2 {
		t.Errorf("focus %d first %d, want 2 2", ts.bd.focus, ts.bd.first)
	}
}

// AC11: with a detail open over the Build board at 80x24, h, l, left and right
// leave the board's focus and window alone; Esc gives them back, and the board
// keeps one column, never under minColW.
func TestBoardDetailKeysInert(t *testing.T) {
	m := synthetic(boardView(2, 3, 2, 1, 1), 80, 24)
	ts := &m.tabs[tabBuild]
	ts.sel = tk("D", 0)
	press(m, "v")
	feed(m, enter(m))
	if len(m.stack) == 0 {
		t.Fatal("no detail opened")
	}
	focus, first := ts.bd.focus, ts.bd.first
	checkBoard := func(when string) {
		t.Helper()
		if n := visible(len(ts.brd.cols), m.leftW()); n != 1 {
			t.Errorf("%s: visible columns %d, want 1", when, n)
		}
		if m.leftW() < minColW {
			t.Errorf("%s: left pane %d under minColW %d", when, m.leftW(), minColW)
		}
		if ts.bd.focus != focus || ts.bd.first != first {
			t.Errorf("%s: focus %d first %d, want %d %d", when, ts.bd.focus, ts.bd.first, focus, first)
		}
	}
	checkBoard("detail open")
	for _, k := range []key{"h", "l", "left", "right"} {
		press(m, k)
		checkBoard("after " + string(k))
		if len(m.stack) == 0 {
			t.Fatalf("%s closed the detail", k)
		}
	}
	press(m, "esc")
	if len(m.stack) != 0 {
		t.Fatalf("esc left %d levels", len(m.stack))
	}
	checkBoard("after esc")
	press(m, "l")
	if ts.bd.focus != focus+1 || ts.bd.first != first+1 {
		t.Errorf("l after esc: focus %d first %d, want %d %d", ts.bd.focus, ts.bd.first, focus+1, first+1)
	}
	if n := visible(len(ts.brd.cols), m.leftW()); n != 1 {
		t.Errorf("visible columns %d after l", n)
	}
}
