package ui

import "github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"

// key is a raw key name as Bubble Tea's KeyPressMsg.String() gives it.
type key string

type action int

const (
	actQuit action = iota
	actTab
	actHelp
	actClose
	actUp
	actDown
	actPageUp
	actPageDown
	actTop
	actBottom
	actView
	actLeft
	actRight
	actOpen
	actReload
	actEdit
	actShell
	actPlanFilter
	actRepoFilter
	actClearFilters
	actZoom
	actLayout
	actResize
)

// binding is one row of the key table: the key names it matches, what it does,
// and its help text. A row with an empty label is covered by the help row
// before it, so the help fits 80x24.
type binding struct {
	keys   []key
	action action
	label  shown.Shown
	help   shown.Shown
}

// bindings is the one key table. The help screen and the key handler both read
// it.
var bindings = []binding{
	{[]key{"tab"}, actTab, shown.Lit("Tab"), shown.Lit("switch Build and Plan")},
	{[]key{"v"}, actView, shown.Lit("v"), shown.Lit("list or board")},
	{[]key{"z"}, actZoom, shown.Lit("z"), shown.Lit("zoom focused pane")},
	{[]key{"L", "shift+l"}, actLayout, shown.Lit("L"), shown.Lit("cycle layout")},
	{[]key{"w"}, actResize, shown.Lit("w"), shown.Lit("resize pane split")},
	{[]key{"h", "left"}, actLeft, shown.Lit("h, Left"), shown.Lit("board: previous column")},
	{[]key{"l", "right"}, actRight, shown.Lit("l, Right"), shown.Lit("board: next column")},
	{[]key{"j", "down"}, actDown, shown.Lit("j/k, Down/Up"), shown.Lit("move down or up")},
	{[]key{"k", "up"}, actUp, shown.Lit(""), shown.Lit("")},
	{[]key{"pgdown", " ", "space"}, actPageDown, shown.Lit("PgDn/PgUp"), shown.Lit("page down or up, Space")},
	{[]key{"pgup"}, actPageUp, shown.Lit(""), shown.Lit("")},
	{[]key{"g", "home"}, actTop, shown.Lit("g/G, Home/End"), shown.Lit("first or last row")},
	{[]key{"G", "shift+g", "end"}, actBottom, shown.Lit(""), shown.Lit("")},
	{[]key{"enter"}, actOpen, shown.Lit("Enter"), shown.Lit("open")},
	{[]key{"r"}, actReload, shown.Lit("r"), shown.Lit("re-read everything")},
	{[]key{"e"}, actEdit, shown.Lit("e"), shown.Lit("open in the editor")},
	{[]key{"s"}, actShell, shown.Lit("s"), shown.Lit("shell in the repo")},
	{[]key{"p"}, actPlanFilter, shown.Lit("p"), shown.Lit("cycle plan filter")},
	{[]key{"f"}, actRepoFilter, shown.Lit("f"), shown.Lit("cycle repo filter")},
	{[]key{"x"}, actClearFilters, shown.Lit("x"), shown.Lit("clear both filters")},
	{[]key{"?"}, actHelp, shown.Lit("?"), shown.Lit("show or close help")},
	{[]key{"esc"}, actClose, shown.Lit("Esc"), shown.Lit("go back or close help")},
	{[]key{"q", "ctrl+c"}, actQuit, shown.Lit("q, Ctrl-C"), shown.Lit("quit")},
}

// lookup returns the action bound to k.
func lookup(k key) (action, bool) {
	for _, b := range bindings {
		for _, n := range b.keys {
			if n == k {
				return b.action, true
			}
		}
	}
	return 0, false
}
