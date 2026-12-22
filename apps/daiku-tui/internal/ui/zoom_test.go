package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func checkZoomFrame(t *testing.T, name string, m *Model) {
	t.Helper()
	ls := strings.Split(plain(m), "\n")
	if len(ls) != m.h {
		t.Fatalf("%s: got %d lines, want %d", name, len(ls), m.h)
	}
	if !strings.Contains(ls[0], "[zoom]") {
		t.Errorf("%s: tab bar missing [zoom]: %q", name, ls[0])
	}
	if !strings.Contains(ls[len(ls)-1], "? help") {
		t.Errorf("%s: status bar missing: %q", name, ls[len(ls)-1])
	}
	isBoard := m.top() == nil && m.tabs[m.tab].mode == modeBoard
	for i, row := range ls[1 : len(ls)-1] {
		if !isBoard && strings.Contains(row, paneSep) {
			t.Errorf("%s: body row %d unexpectedly has split separator: %q", name, i, row)
		}
	}
	if isBoard && strings.Contains(plain(m), strings.TrimSpace(placeholder)) {
		t.Errorf("%s: zoomed board unexpectedly shows detail placeholder", name)
	}
}

func TestZoomListBoardAndDetail(t *testing.T) {
	// AC1 & AC2 on list pane.
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)
	if m.zoom {
		t.Fatal("started zoomed")
	}
	checkPanes(t, "list-before", m)

	press(m, "z")
	if !m.zoom || m.leftW() != 120 {
		t.Fatalf("list zoom: zoom=%v leftW=%d", m.zoom, m.leftW())
	}
	checkZoomFrame(t, "list-zoomed", m)

	press(m, "z")
	if m.zoom || m.leftW() == 120 {
		t.Fatalf("list unzoom via z: zoom=%v leftW=%d", m.zoom, m.leftW())
	}
	checkPanes(t, "list-after-z", m)

	// AC1 & AC2 on board pane (exit via Esc).
	press(m, "v", "z")
	if !m.zoom || m.tabs[m.tab].mode != modeBoard || m.leftW() != 120 {
		t.Fatalf("board zoom: zoom=%v mode=%v leftW=%d", m.zoom, m.tabs[m.tab].mode, m.leftW())
	}
	checkZoomFrame(t, "board-zoomed", m)

	press(m, "esc")
	lw, _, _ := m.panes(m.w)
	if m.zoom || m.tabs[m.tab].mode != modeBoard || m.leftW() != lw {
		t.Fatalf("board unzoom via Esc: zoom=%v mode=%v leftW=%d want %d", m.zoom, m.tabs[m.tab].mode, m.leftW(), lw)
	}
	if !strings.Contains(plain(m), strings.TrimSpace(placeholder)) {
		t.Error("board unzoom via Esc did not restore right pane")
	}

	// AC1 & AC2 on detail viewer (Esc unzooms without popping stack; second Esc pops).
	press(m, "v", "enter")
	if len(m.stack) != 1 {
		t.Fatalf("detail stack len=%d, want 1", len(m.stack))
	}
	press(m, "z")
	if !m.zoom || m.detailW() != fileInner(120, m.maxWidth) {
		t.Fatalf("detail zoom: zoom=%v detailW=%d", m.zoom, m.detailW())
	}
	checkZoomFrame(t, "detail-zoomed", m)

	press(m, "esc")
	if m.zoom || len(m.stack) != 1 {
		t.Fatalf("detail Esc unzoom: zoom=%v stack=%d", m.zoom, len(m.stack))
	}
	checkPanes(t, "detail-after-esc", m)

	press(m, "esc")
	if len(m.stack) != 0 {
		t.Fatalf("second Esc should pop detail stack, got %d", len(m.stack))
	}
}

func TestZoomSwitchAndResize(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)

	// AC3: switching list -> board -> detail while zoomed keeps zoom active.
	press(m, "z", "v")
	if !m.zoom || m.tabs[m.tab].mode != modeBoard || m.leftW() != 120 {
		t.Fatalf("zoomed flip to board: zoom=%v mode=%v leftW=%d", m.zoom, m.tabs[m.tab].mode, m.leftW())
	}
	checkZoomFrame(t, "zoomed-board", m)

	press(m, "enter")
	if !m.zoom || len(m.stack) == 0 || m.detailW() != fileInner(120, m.maxWidth) {
		t.Fatalf("zoomed enter detail: zoom=%v stack=%d detailW=%d", m.zoom, len(m.stack), m.detailW())
	}
	checkZoomFrame(t, "zoomed-detail", m)

	// AC4: resize while zoomed updates widths cleanly.
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if !m.zoom || m.leftW() != 100 || m.detailW() != fileInner(100, m.maxWidth) {
		t.Fatalf("resize while zoomed: zoom=%v leftW=%d detailW=%d", m.zoom, m.leftW(), m.detailW())
	}
	checkZoomFrame(t, "zoomed-resized", m)
}

// TestZoomOnlyWhenSplit: below the split width z does nothing and shows no
// [zoom], and a zoom set when wide does not take Esc once narrow.
func TestZoomOnlyWhenSplit(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 60, 30)
	if _, _, split := m.panes(m.w); split {
		t.Fatal("60 columns should not split")
	}
	press(m, "z")
	if m.zoom || strings.Contains(plain(m), "[zoom]") {
		t.Fatalf("narrow z: zoom=%v\n%s", m.zoom, plain(m))
	}
	press(m, "enter", "z")
	if m.zoom || len(m.stack) != 1 {
		t.Fatalf("narrow detail z: zoom=%v stack=%d", m.zoom, len(m.stack))
	}

	send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	press(m, "z")
	if !m.zoomed() {
		t.Fatal("wide z did not zoom")
	}
	send(m, tea.WindowSizeMsg{Width: 60, Height: 30})
	if m.zoomed() || strings.Contains(plain(m), "[zoom]") {
		t.Fatalf("narrow after wide zoom: zoomed=%v", m.zoomed())
	}
	press(m, "esc")
	if len(m.stack) != 0 {
		t.Fatalf("Esc should close the detail, stack=%d", len(m.stack))
	}
	send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if !m.zoomed() {
		t.Error("zoom lost after growing back")
	}
}
