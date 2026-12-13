// Package ui is daiku-tui's Bubble Tea model.
package ui

import (
	tea "charm.land/bubbletea/v2"
	"sync/atomic"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// Smallest usable window.
const (
	minW = 40
	minH = 20
)

type tabID int

const (
	tabBuild tabID = iota
	tabPlan
)

type loaded struct {
	view viewrules.View
	err  error
}

// tabState is one tab's list lines and board, and where the person is in each.
type tabState struct {
	lines  []line
	sel    key
	scroll int

	mode viewMode
	brd  board
	bd   boardState
}

// Model is the viewer: two list tabs over one read of the workspace.
type Model struct {
	root string
	env  env.Env

	w, h int
	tab  tabID
	help bool
	done bool
	view viewrules.View
	err  error
	tabs [2]tabState
}

// New returns the model for the workspace at root.
func New(root string, e env.Env) *Model {
	return &Model{root: root, env: e, w: 80, h: 24}
}

// Init starts the one read of the workspace.
func (m *Model) Init() tea.Cmd {
	defer rethrow()
	read := func() tea.Msg {
		defer rethrow()
		v, _, err := viewrules.Compute(m.root, m.env)
		return loaded{view: v, err: err}
	}
	return tea.Batch(read, initHook())
}

func (m *Model) tooSmall() bool { return m.w < minW || m.h < minH }

// bodyH is the rows between the tab bar and the status line.
func (m *Model) bodyH() int { return max(m.h-2, 1) }

// Update handles size, the read result and keys.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer rethrow()
	updateHook(msg)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		for i := range m.tabs {
			m.reveal(&m.tabs[i])
			m.relayout(&m.tabs[i])
		}
	case loaded:
		m.done, m.view, m.err = true, msg.view, msg.err
		m.tabs[tabBuild] = tabState{lines: buildLines(m.view, m.err), brd: buildBoard(m.view, m.err)}
		m.tabs[tabPlan] = tabState{lines: planLines(m.view, m.err), brd: planBoard(m.view, m.err)}
		for i := range m.tabs {
			ts := &m.tabs[i]
			ts.sel = firstKey(ts.lines)
			ts.bd.cols = make([]colState, len(ts.brd.cols))
			m.relayout(ts)
		}
	case tea.KeyPressMsg:
		return m, m.press(key(msg.String()))
	}
	return m, nil
}

func (m *Model) press(k key) tea.Cmd {
	a, ok := lookup(k)
	if !ok {
		return nil
	}
	if a == actQuit {
		return tea.Quit
	}
	if m.tooSmall() {
		return nil
	}
	if m.help {
		if a == actHelp || a == actClose {
			m.help = false
		}
		return nil
	}
	ts := &m.tabs[m.tab]
	board := ts.mode == modeBoard
	switch a {
	case actTab:
		m.tab = 1 - m.tab
	case actHelp:
		m.help = true
	case actView:
		if m.done {
			m.flip(ts)
		}
	case actLeft:
		if board {
			m.focusStep(ts, -1)
		}
	case actRight:
		if board {
			m.focusStep(ts, 1)
		}
	case actDown:
		m.step(ts, 1, 1)
	case actUp:
		m.step(ts, -1, -1)
	case actPageDown:
		m.step(ts, m.bodyH(), m.pageStep(ts))
	case actPageUp:
		m.step(ts, -m.bodyH(), -m.pageStep(ts))
	case actTop:
		m.step(ts, -len(ts.lines), -ts.brd.colCards(ts.bd.focus))
	case actBottom:
		m.step(ts, len(ts.lines), ts.brd.colCards(ts.bd.focus))
	}
	return nil
}

// step moves the list selection by rows, or the board's by cards.
func (m *Model) step(ts *tabState, rows, cards int) {
	if ts.mode == modeBoard {
		m.cardStep(ts, cards)
		return
	}
	m.move(ts, rows)
}

// selectable lists the indexes of the lines a move can land on.
func selectable(ls []line) []int {
	var out []int
	for i, l := range ls {
		if l.selectable {
			out = append(out, i)
		}
	}
	return out
}

func firstKey(ls []line) key {
	if s := selectable(ls); len(s) > 0 {
		return ls[s[0]].key
	}
	return ""
}

// index is the position of the selected line, or -1.
func (ts *tabState) index() int {
	for i, l := range ts.lines {
		if l.selectable && l.key == ts.sel {
			return i
		}
	}
	return -1
}

// move steps the selection n selectable lines, stopping at the ends.
func (m *Model) move(ts *tabState, n int) {
	s := selectable(ts.lines)
	if len(s) == 0 {
		return
	}
	p := 0
	for i, idx := range s {
		if ts.lines[idx].key == ts.sel {
			p = i
		}
	}
	p = min(max(p+n, 0), len(s)-1)
	ts.sel = ts.lines[s[p]].key
	m.reveal(ts)
}

// reveal scrolls so the selection is visible, and clamps the scroll.
func (m *Model) reveal(ts *tabState) {
	bh := m.bodyH()
	if i := ts.index(); i >= 0 {
		if i < ts.scroll {
			ts.scroll = i
		}
		if i >= ts.scroll+bh {
			ts.scroll = i - bh + 1
		}
		if s := selectable(ts.lines); i == s[0] && i < bh {
			ts.scroll = 0
		}
	}
	ts.scroll = min(max(ts.scroll, 0), max(len(ts.lines)-bh, 0))
}

// tabName is the active tab's label.
func (m *Model) tabName() shown.Shown {
	if m.tab == tabPlan {
		return shown.Lit("Plan")
	}
	return shown.Lit("Build")
}

var lastPanic atomic.Pointer[error]

// rethrow, deferred, raises a panic again with an escaped value, since Bubble
// Tea prints a panic value raw. It records the value for LastPanic.
func rethrow() {
	if r := recover(); r != nil {
		err := shown.Panic(r)
		lastPanic.Store(&err)
		panic(err)
	}
}

// LastPanic is the escaped value of the last panic seen by Init, Update,
// View or a command, or nil.
func LastPanic() error {
	if p := lastPanic.Load(); p != nil {
		return *p
	}
	return nil
}
