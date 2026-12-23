package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// selectedDrawn is whether the frame marks name as selected: a list row starts
// "> ", a board card has ">" against its icon.
func selectedDrawn(m *Model, name string) bool {
	for _, l := range strings.Split(plain(m), "\n") {
		if m.tabs[m.tab].mode == modeBoard {
			if strings.Contains(l, ">"+glyph(l)+" "+name) {
				return true
			}
		} else if strings.HasPrefix(l, "> ") && strings.Contains(l, name) {
			return true
		}
	}
	return false
}

// TestSelectedRowDrawnAfterPaneChange guards that a change of pane size leaves
// the Plan tab's selection in the first frame that shows it, on either tab. It
// reads the frame, since the model's scroll can look right while the row is cut.
func TestSelectedRowDrawnAfterPaneChange(t *testing.T) {
	var v viewrules.View
	for i := 1; i <= 60; i++ {
		// Zero padded, so no name is part of another.
		v.Plan.Plans = append(v.Plan.Plans, planRow(fmt.Sprintf("%02d-plan", i), "draft"))
	}
	down := slices.Repeat([]key{"j"}, 20) // selects row 21
	keys := func(parts ...[]key) []key { return slices.Concat(parts...) }
	zoomDown := keys([]key{"z"}, down)

	type tc struct {
		name   string
		layout layoutMode
		keys   []key
		end    []key // pressed after keys
		height int   // if set, the terminal is resized to it after end
		back   bool  // Tab back to Plan last
		file   bool  // a file is open across end
		row    string
	}
	var cases []tc
	for _, k := range []key{"z", "esc"} {
		cases = append(cases,
			tc{name: "zoom ends with " + string(k), layout: layoutTop, keys: zoomDown, end: []key{k}, row: "21-plan"},
			tc{name: "zoom ends with " + string(k) + ", file open", layout: layoutTop, keys: keys(zoomDown, []key{"enter"}), end: []key{k}, file: true, row: "21-plan"},
			tc{name: "zoom ends with " + string(k) + " on the other tab", layout: layoutTop, keys: keys(zoomDown, []key{"tab"}), end: []key{k}, back: true, row: "21-plan"},
		)
	}
	cases = append(cases,
		tc{name: "layout changed on the other tab", keys: keys(down, []key{"tab"}), end: []key{"L", "L"}, back: true, row: "21-plan"},
		tc{name: "layout changed on the other tab, board", keys: keys([]key{"v"}, down, []key{"tab"}), end: []key{"L", "L"}, back: true, row: "21-plan"},
		tc{name: "layout changed on the same tab", keys: down, end: []key{"L", "L"}, row: "21-plan"},
		tc{name: "zoom starts", layout: layoutTop, keys: down, end: []key{"z"}, row: "21-plan"},
		tc{name: "zoom starts on the last row", layout: layoutTop, keys: []key{"G"}, end: []key{"z"}, row: "60-plan"},
		tc{name: "zoom starts on the other tab", layout: layoutTop, keys: keys(down, []key{"tab"}), end: []key{"z"}, back: true, row: "21-plan"},
		tc{name: "terminal shortened on the other tab", layout: layoutTop, keys: keys(down, []key{"tab"}), height: 20, back: true, row: "21-plan"},
	)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := synthetic(v, 100, 30)
			m.layout = c.layout
			press(m, "tab")
			press(m, c.keys...)
			if c.file && len(m.stack) != 1 {
				t.Fatalf("before: stack=%d, want a file open", len(m.stack))
			}
			press(m, c.end...)
			if c.file && len(m.stack) != 1 {
				t.Fatalf("after: stack=%d, want the file still open", len(m.stack))
			}
			if c.height > 0 {
				send(m, tea.WindowSizeMsg{Width: 100, Height: c.height})
			}
			if c.back {
				press(m, "tab")
			}
			if m.tab != tabPlan || m.layout != layoutTop {
				t.Fatalf("tab=%v layout=%v, want Plan in the top layout", m.tab, m.layout)
			}
			if !selectedDrawn(m, c.row) {
				t.Errorf("%s is not drawn as selected:\n%s", c.row, plain(m))
			}
		})
	}
}
