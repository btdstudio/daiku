// Package ui is daiku-tui's Bubble Tea model.
package ui

import (
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/outcome"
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
	view  viewrules.View
	warns []outcome.Warning
	err   error
}

// reloadTick is the slow safety-net timer.
type reloadTick struct{}

// reloadEvery is how often the tick re-reads the workspace.
var reloadEvery = 10 * time.Minute

// tickAfter arms one reloadTick. Tests replace it.
var tickAfter = func(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return reloadTick{} })
}

// tabState is one tab's list lines and board, and where the person is in each.
type tabState struct {
	rows

	targets map[key]target
	mode    viewMode
	brd     board // what is shown: full under the filters on the Build tab
	full    board // every card, before the filters
	bd      boardState
}

// Model is the viewer: two list tabs over one read of the workspace.
type Model struct {
	root string
	env  env.Env

	w, h    int
	tab     tabID
	layout  layoutMode
	leftPct int  // the left pane's share while a split is visible
	topPct  int  // the top pane's share of the body height in the top layout
	resize  bool // resize mode is active
	zoom    bool
	help    bool
	helpOff int  // first help row shown
	done    bool // a read landed
	good    bool // a view has been applied
	view    viewrules.View
	err     error
	tabs    [2]tabState
	bf      boardFilter // the Build board's filters, in memory only

	handing   bool  // a hand-off is in flight; e does nothing
	viewBusy  bool  // a view read is in flight
	viewAgain bool  // a trigger came during it
	liveOff   bool  // the watcher ended
	reloadErr error // the last reload failed; the old view stays
	warns     []outcome.Warning

	stack    []level // the detail, at most two levels
	host     Host
	maxWidth int         // the widest a file is drawn, 0 for no limit
	editor   envValue    // configured "editor" command from tui.json, "" when unset
	note     shown.Shown // the hand-off message, cleared by the next key
	seq      int         // the last read token
}

// New returns the model for the workspace at root.
func New(root string, e env.Env) *Model {
	m := &Model{root: root, env: e, w: 80, h: 24, leftPct: 40, topPct: 40}
	m.layout, m.editor, m.maxWidth, m.note = m.loadSettings()
	return m
}

// readView is the command that reads the workspace.
func (m *Model) readView() tea.Cmd {
	root, e := m.root, m.env
	return func() tea.Msg {
		defer rethrow()
		v, w, err := viewrules.Compute(root, e)
		return loaded{view: v, warns: w, err: err}
	}
}

// Init starts the first read and the safety-net tick.
func (m *Model) Init() tea.Cmd {
	defer rethrow()
	m.viewBusy = true
	return tea.Batch(m.readView(), tickAfter(reloadEvery), initHook())
}

// reload re-reads the view (one at a time) and every open level.
func (m *Model) reload(all bool) tea.Cmd {
	var view tea.Cmd
	if m.viewBusy {
		m.viewAgain = true
	} else {
		m.viewBusy = true
		view = m.readView()
	}
	return tea.Batch(view, m.rereadLevels(all))
}

func (m *Model) tooSmall() bool { return m.w < minW || m.h < minH }

// bodyH is the rows between the tab bar and the status line.
func (m *Model) bodyH() int { return max(m.h-2, 1) }

const (
	minTopH = 6
	minBotH = 6
)

// splitV is the top layout's rows for a bh-row body: topH is pct percent of
// bh, clamped so each pane keeps its minimum, then one rule row. Below the
// least body that fits both minimums the fixed 2/5 fallback stays.
func splitV(bh, pct int) (topH, bottomH int) {
	if bh >= minTopH+1+minBotH {
		pct = max(min(pct, 100), 0)
		topH = max(min(bh*pct/100, bh-1-minBotH), minTopH)
		return topH, bh - topH - 1
	}
	topH = max(bh*2/5, minTopH)
	if topH >= bh-1 {
		topH = max(bh/2, 1)
	}
	bottomH = max(bh-topH-1, 1)
	return topH, bottomH
}

// splitV supplies the model's session height share.
func (m *Model) splitV() (topH, bottomH int) { return splitV(m.bodyH(), m.topPct) }

// rowsPct is the smallest pct whose top pane reaches rows at body height bh.
func rowsPct(rows, bh int) int {
	for pct := 0; pct < 100; pct++ {
		if t, _ := splitV(bh, pct); t >= rows {
			return pct
		}
	}
	return 100
}

// canZoom is whether z changes the screen: the body is split in two.
func (m *Model) canZoom() bool {
	_, _, split := m.panes(m.w)
	return split || m.layout == layoutTop
}

// zoomed is whether the focused pane fills the body. A zoom set at a wider
// size waits, unshown, until the body splits again.
func (m *Model) zoomed() bool { return m.zoom && m.canZoom() }

func (m *Model) listH() int {
	if !m.zoomed() && m.layout == layoutTop {
		t, _ := m.splitV()
		return t
	}
	return m.bodyH()
}

func (m *Model) detailH() int {
	if !m.zoomed() && m.layout == layoutTop {
		_, b := m.splitV()
		return b
	}
	return m.bodyH()
}

// Update handles size, the read result and keys.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer rethrow()
	updateHook(msg)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.resize && !m.canResize() {
			m.resize = false
		}
		m.helpOff = min(m.helpOff, helpMax(len(m.helpRows()), m.bodyH()))
		return m, m.fitPanes()
	case loaded:
		return m, m.viewLoaded(msg)
	case watchBatch:
		return m, m.reload(msg.all)
	case reloadTick:
		return m, tea.Batch(m.reload(false), tickAfter(reloadEvery))
	case watchEnded:
		m.liveOff = true
	case watchPanic:
		panic(msg.v)
	case stripRead:
		m.fillStrip(msg)
	case fileRead:
		return m, m.fillFile(msg)
	case mdRendered:
		m.fillRendered(msg)
	case handoffChecked:
		return m, m.handoffChecked(msg)
	case editorDone:
		return m, m.editorDone(msg)
	case shellDone:
		m.shellDone(msg)
	case shellChecked:
		return m, m.shellChecked(msg)
	case shellExited:
		return m, m.shellExited(msg)
	case openerStarted:
		m.handing = false
	case openerFailed:
		m.handing = false
		m.note = noteJoin(shown.Lit(noteStart), shown.Show(msg.prog), shown.Lit(noteColon), shown.Show(msg.err.Error()))
	case tea.KeyPressMsg:
		m.note = shown.Lit("")
		return m, m.press(key(msg.String()))
	}
	return m, nil
}

// viewLoaded takes a view read's result and starts the queued one.
func (m *Model) viewLoaded(msg loaded) tea.Cmd {
	m.viewBusy = false
	var next tea.Cmd
	if m.viewAgain {
		m.viewAgain = false
		m.viewBusy = true
		next = m.readView()
	}
	switch {
	case msg.err != nil && m.good:
		m.reloadErr = msg.err
	case msg.err != nil:
		m.replaceView(msg)
	case !m.good:
		m.replaceView(msg)
		m.good, m.reloadErr = true, nil
		m.warns = msg.warns
	default:
		m.applyView(msg)
		m.reloadErr, m.err, m.warns = nil, nil, msg.warns
	}
	return next
}

// replaceView builds both tabs fresh from msg.
func (m *Model) replaceView(msg loaded) {
	m.done, m.view, m.err = true, msg.view, msg.err
	bfull, pfull := buildBoard(m.view, m.err), planBoard(m.view, m.err)
	m.tabs[tabBuild] = tabState{rows: rows{lines: buildLines(m.view, m.err, msg.warns)}, full: bfull, brd: filterBoard(bfull, m.bf), targets: buildTargets(m.view)}
	m.tabs[tabPlan] = tabState{rows: rows{lines: planLines(m.view, m.err)}, full: pfull, brd: pfull, targets: planTargets(m.view)}
	for i := range m.tabs {
		ts := &m.tabs[i]
		ts.sel = firstKey(ts.lines)
		ts.bd.cols = make([]colState, len(ts.brd.cols))
		m.relayout(ts)
	}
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
		switch a {
		case actHelp, actClose:
			m.help, m.helpOff = false, 0
		case actDown, actUp, actPageDown, actPageUp, actTop, actBottom:
			m.helpMove(a)
		}
		return nil
	}
	if a == actResize {
		if m.canResize() {
			m.resize = true
		}
		return nil
	}
	if m.resize {
		return m.pressResize(k)
	}
	if len(m.stack) > 0 {
		return m.pressDetail(a)
	}
	ts := &m.tabs[m.tab]
	board := ts.mode == modeBoard
	switch a {
	case actTab:
		m.tab = 1 - m.tab
	case actHelp:
		m.help, m.helpOff = true, 0
	case actOpen:
		return m.openTarget(ts)
	case actReload:
		return m.reload(true)
	case actEdit:
		return m.handoff()
	case actShell:
		return m.shell()
	case actView:
		if m.done {
			m.flip(ts)
		}
	case actZoom:
		if m.canZoom() {
			m.zoom = !m.zoom
			return m.fitPanes()
		}
	case actLayout:
		return m.cycleLayout()
	case actClose:
		if m.zoomed() {
			m.zoom = false
			return m.fitPanes()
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
		m.step(ts, m.listH(), m.pageStep(ts))
	case actPageUp:
		m.step(ts, -m.listH(), -m.pageStep(ts))
	case actPlanFilter, actRepoFilter, actClearFilters:
		if m.tab == tabBuild && board {
			m.filterKey(a)
		}
	case actTop:
		m.step(ts, -len(ts.lines), -ts.brd.colCards(ts.bd.focus))
	case actBottom:
		m.step(ts, len(ts.lines), ts.brd.colCards(ts.bd.focus))
	}
	return nil
}

const resizeStep = 2

// canResize is whether a split is visible to adjust: the top layout at any
// width, or a side-by-side split.
func (m *Model) canResize() bool {
	_, _, split := m.panes(m.w)
	return m.done && !m.tooSmall() && !m.zoomed() && (m.layout == layoutTop || split)
}

// resizeRange is the leftPct range that changes the left width at width w:
// the lowest pct with w*pct/100 >= minColW, the highest with
// w*pct/100 <= w-1-minColW.
func resizeRange(w int) (lo, hi int) {
	lo = (100*minColW + w - 1) / w
	hi = (100*(w-minColW) - 1) / w
	return max(lo, 0), min(hi, 100)
}

// clampPct keeps pct inside the effective range at width w.
func clampPct(pct, w int) int {
	lo, hi := resizeRange(w)
	return max(min(pct, hi), lo)
}

// pressResize handles keys while resize mode is active. Arrows (and h, l)
// move the separator visually; quit and help keep their priority in press.
func (m *Model) pressResize(k key) tea.Cmd {
	step := 0
	row := 0
	switch k {
	case "left", "h":
		step = -resizeStep
	case "right", "l":
		step = resizeStep
	case "up", "k":
		row = -1
	case "down", "j":
		row = 1
	case "enter", "esc":
		m.resize = false
		return nil
	case "?":
		m.help, m.helpOff = true, 0
		return nil
	default:
		return nil
	}
	if m.layout == layoutTop {
		if row == 0 {
			return nil
		}
		bh := m.bodyH()
		cur, _ := m.splitV()
		want := max(min(cur+row, bh-1-minBotH), minTopH)
		if want == cur {
			return nil
		}
		m.topPct = rowsPct(want, bh)
	} else {
		if step == 0 {
			return nil
		}
		if m.layout == layoutRight {
			step = -step // the list is right of the separator
		}
		before := m.leftPct
		m.leftPct = clampPct(clampPct(m.leftPct, m.w)+step, m.w)
		if m.leftPct == before {
			return nil
		}
	}
	return m.fitPanes()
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

// move steps the selection n selectable lines, stopping at the ends.
func (m *Model) move(ts *tabState, n int) { ts.move(n, m.listH()) }

// reveal scrolls so the selection is visible, and clamps the scroll.
func (m *Model) reveal(ts *tabState) { ts.reveal(m.listH()) }

// fitPanes brings both tabs and the open detail levels in line with the panes'
// size. Call it after anything that changes that size.
func (m *Model) fitPanes() tea.Cmd {
	for i := range m.tabs {
		m.reveal(&m.tabs[i])
		m.relayout(&m.tabs[i])
	}
	return m.refit()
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
