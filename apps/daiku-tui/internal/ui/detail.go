package ui

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"math"
	"os"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/artifacts"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/viewrules"
	"github.com/btdstudio/daiku/internal/core/views"
)

// readCap is the most a file read returns (a file over it is TooLarge).
const readCap = 1 << 20

type levelKind int

const (
	lvReading levelKind = iota // a read is in flight
	lvStrip
	lvFile
	lvNote // no preview, or a read error
)

// level is one layer of the detail stack.
type level struct {
	kind  levelKind
	tok   int // the initial read and markdown re-render token
	rtok  int // the re-read token of a shown level, 0 when none
	title shown.Shown
	link  shown.Target // the title's file link, set by a read; zero when none

	// Raw keys, for reads and notes. A level's source is change if set, else path.
	path, ticket, change key
	repo                 key // a root ticket file's repo, for s

	force  bool     // a forced re-read is pending (r)
	gone   bool     // the file was shown, then removed: a re-read keeps the note
	sum    [32]byte // sha256 of the text shown, for a plain file
	hasSum bool

	strip rows // lvStrip

	text    shown.Text     // lvFile
	wrapped []shown.Shown  // lvFile
	raw     []byte         // lvFile, markdown: the file bytes, for a re-render
	md      bool           // lvFile: shown as markdown
	fb      shown.Fallback // lvFile, text: why JSON shows as plain text; its note leads
	wrapW   int
	off     int

	msg      shown.Text // lvNote
	errFirst bool       // the first line of msg is an error
}

// target is what Enter opens for an item. Keys are raw.
type target struct {
	strip                bool
	change, path, ticket key
	repo                 key // a draft or ready ticket's repo, for s
}

type stripRead struct {
	tok   int
	list  views.ArtifactList
	warns []outcome.Warning
	err   error
}

type fileRead struct {
	tok    int
	capped artifacts.Capped
	err    error
	sum    [32]byte
	same   bool // the bytes equal the shown ones
	link   shown.Target

	json  bool
	text  shown.Text // JSON: the indented text, or the plain text on a fallback
	md    bool
	lines []shown.Shown // markdown: the rendered lines, or the plain view on a fallback
	fb    shown.Fallback
	w     int // the width the markdown was rendered at
}

// mdRendered is a markdown re-render's result.
type mdRendered struct {
	tok, w int
	lines  []shown.Shown
	fb     shown.Fallback
}

// renderMarkdown is the render, a var so a test can swap it.
var renderMarkdown = shown.Markdown

// Notes for a markdown file shown as plain text (R21, R22).
const (
	noteNested   = "Shown as plain text: nested more than 32 levels."
	noteTooLarge = "Shown as plain text: rendered output is too large."
	noteFailed   = "Shown as plain text: could not render."
	noteSlow     = "Shown as plain text: took too long to render."

	noteNotJSON   = "Shown as plain text: not valid JSON."
	noteJSONLarge = "Shown as plain text: too large to indent."
)

func fallbackNote(fb shown.Fallback) shown.Shown {
	switch fb {
	case shown.FbNested:
		return shown.Lit(noteNested)
	case shown.FbTooLarge:
		return shown.Lit(noteTooLarge)
	case shown.FbSlow:
		return shown.Lit(noteSlow)
	case shown.FbNotJSON:
		return shown.Lit(noteNotJSON)
	case shown.FbJSONTooLarge:
		return shown.Lit(noteJSONLarge)
	}
	return shown.Lit(noteFailed)
}

// renderDeadline is how long renderMd waits for a render (R22a). A var so a
// test can lower it.
var renderDeadline = 2 * time.Second

// abandoned counts renders that missed the deadline and still run. While it
// is above 0, no new render starts.
var abandoned atomic.Int32

type rendered struct {
	lines []shown.Shown
	fb    shown.Fallback
}

// renderMd renders raw at w. On a fallback the lines are a Dim note, an empty
// line and the plain text (D9). It runs in a command. A render over
// renderDeadline is left running and the plain view returns; until it ends,
// later calls return the plain view at once (R22a). The goroutine only sends
// on a buffered channel, so it never touches the Model or blocks.
func renderMd(raw []byte, w int, links bool) ([]shown.Shown, shown.Fallback) {
	if abandoned.Load() > 0 {
		return plainView(raw, w, shown.FbSlow)
	}
	render := renderMarkdown
	done := make(chan rendered, 1)
	var state atomic.Int32 // 0 running, 1 abandoned, 2 finished
	go func() {
		var r rendered
		defer func() {
			if recover() != nil {
				r = rendered{fb: shown.FbFailed}
			}
			done <- r
			if !state.CompareAndSwap(0, 2) {
				abandoned.Add(-1)
			}
		}()
		r.lines, r.fb = render(raw, w, links)
	}()
	timer := time.NewTimer(renderDeadline)
	defer timer.Stop()
	select {
	case r := <-done:
		return finishRender(raw, w, r)
	case <-timer.C:
		if state.CompareAndSwap(0, 1) {
			abandoned.Add(1)
			return plainView(raw, w, shown.FbSlow)
		}
		return finishRender(raw, w, <-done)
	}
}

func finishRender(raw []byte, w int, r rendered) ([]shown.Shown, shown.Fallback) {
	if r.fb == shown.FbNone {
		return r.lines, r.fb
	}
	return plainView(raw, w, r.fb)
}

func plainView(raw []byte, w int, fb shown.Fallback) ([]shown.Shown, shown.Fallback) {
	out := []shown.Shown{shown.Paint(shown.Dim, fallbackNote(fb)), shown.Lit("")}
	return append(out, shown.Doc(raw).Wrap(w)...), fb
}

// extOf is the lower-case extension of a path's last segment, with its dot.
// A name with a leading dot and no other dot has none (D1).
func extOf(p key) key {
	name := string(p)
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if strings.HasPrefix(name, ".") && !strings.Contains(name[1:], ".") {
		return ""
	}
	return key(strings.ToLower(path.Ext(name)))
}

// isMarkdown is true for a path ending in .md or .markdown, any case.
func isMarkdown(p key) bool {
	e := extOf(p)
	return e == ".md" || e == ".markdown"
}

// isJSON is true for a path ending in .json, any case.
func isJSON(p key) bool { return extOf(p) == ".json" }

// buildTargets resolves Enter for every Build row, Closed rows included.
func buildTargets(v viewrules.View) map[key]target {
	out := map[key]target{}
	for _, g := range []group{viewrules.ColDraft, viewrules.ColReady, viewrules.ColInBuild, viewrules.ColDone, viewrules.ColClosed} {
		for _, r := range columnRows(v.Build.Columns, g) {
			if r.Phase != "" || r.Column == viewrules.ColClosed {
				out[key(r.Ticket)] = target{strip: true, change: key(r.ID), ticket: key(r.Ticket)}
			} else {
				t := target{path: key(r.Ticket)}
				if r.Repo != noRepoName {
					t.repo = key(r.Repo)
				}
				out[key(r.Ticket)] = t
			}
		}
	}
	return out
}

// planTargets resolves Enter for every Plan row.
func planTargets(v viewrules.View) map[key]target {
	out := map[key]target{}
	for _, p := range v.Plan.Plans {
		out[key(p.Name)] = target{strip: true, change: key(p.Name)}
	}
	for _, i := range v.Plan.Ideas {
		out[key("idea:"+strconv.Itoa(i.ID))] = target{path: key(i.Path)}
	}
	for _, a := range v.Plan.Adrs {
		out[key("adr:"+strconv.Itoa(a.Number))] = target{path: key(a.Path)}
	}
	return out
}

func (m *Model) top() *level {
	if len(m.stack) == 0 {
		return nil
	}
	return &m.stack[len(m.stack)-1]
}

// detailW is the width the detail pane draws at.
func (m *Model) detailW() int {
	if m.zoomed() || m.layout == layoutTop {
		return fileInner(m.w, m.maxWidth)
	}
	_, r, _ := m.panes(m.w)
	return fileInner(r, m.maxWidth)
}

// filePad is the blank cells before a file in a w-wide pane: filePadW from
// filePadMin up, none below, and more when maxW (0 for no limit) caps the
// file's width, so that it is centred.
func filePad(w, maxW int) int {
	pad := 0
	if w >= filePadMin {
		pad = filePadW
	}
	if maxW > 0 {
		pad = max(pad, (w-maxW)/2)
	}
	return pad
}

const (
	filePadW   = 2
	filePadMin = 40

	// endPad is the blank lines under a file scrolled to its end.
	endPad = 1
)

// fileInner is the width a file wraps at in a w-wide pane, at most maxW when
// that is above 0.
func fileInner(w, maxW int) int {
	in := max(w-2*filePad(w, maxW), 1)
	if maxW > 0 {
		in = min(in, maxW)
	}
	return in
}

// fileH is the lines a file shows under its path line.
func (m *Model) fileH() int { return max(m.detailH()-1, 1) }

// selectedKey is the key Enter acts on in the current tab, if any.
func (m *Model) selectedKey(ts *tabState) (key, bool) {
	if ts.mode == modeBoard {
		return ts.bd.toList(&ts.brd)
	}
	if ts.index() < 0 {
		return "", false
	}
	return ts.sel, true
}

// openTarget starts a fresh stack on the selected item.
func (m *Model) openTarget(ts *tabState) tea.Cmd {
	k, ok := m.selectedKey(ts)
	if !ok {
		return nil
	}
	t, ok := ts.targets[k]
	if !ok {
		return nil
	}
	m.stack = nil
	if t.strip {
		m.seq++
		m.stack = append(m.stack, level{kind: lvReading, tok: m.seq, title: shown.Show(string(t.change)), ticket: t.ticket, change: t.change})
		return m.readStrip(t.change, m.seq)
	}
	cmd := m.pushFile(t.path)
	m.stack[0].repo = t.repo
	return cmd
}

// pushFile pushes a reading level for path and starts its read.
func (m *Model) pushFile(path key) tea.Cmd {
	m.seq++
	m.stack = append(m.stack, level{kind: lvReading, tok: m.seq, title: shown.Show(string(path)), path: path})
	return m.readFile(path, m.seq, nil)
}

func (m *Model) readStrip(change key, tok int) tea.Cmd {
	root, e, c := m.root, m.env, string(change)
	return func() tea.Msg {
		defer rethrow()
		list, warns, err := artifacts.List(root, e, c)
		return stripRead{tok: tok, list: list, warns: warns, err: err}
	}
}

// readFile reads fp in a command. With prev set, bytes equal to it return
// same before any JSON or markdown work (D9).
func (m *Model) readFile(fp key, tok int, prev *[32]byte) tea.Cmd {
	root, p, md, js, w := m.root, string(fp), isMarkdown(fp), isJSON(fp), m.detailW()
	links := m.host.Links
	var old [32]byte
	has := prev != nil
	if has {
		old = *prev
	}
	return func() tea.Msg {
		defer rethrow()
		c, err := artifacts.ReadTextCapped(root, p, readCap)
		r := fileRead{tok: tok, capped: c, err: err}
		if err == nil && !c.TooLarge && !c.NotText {
			r.sum = sha256.Sum256(c.Text)
			if has && r.sum == old {
				return fileRead{tok: tok, same: true}
			}
		}
		if md && err == nil && !c.TooLarge && !c.NotText {
			r.md, r.w = true, w
			r.lines, r.fb = renderMd(c.Text, w, links)
		}
		if links && err == nil {
			r.link = fileLink(absPath(root), fp)
		}
		if js && err == nil && !c.TooLarge && !c.NotText {
			r.json = true
			r.text, r.fb = shown.JSON(c.Text)
		}
		return r
	}
}

// fileLink is the link target for the file at fp, or the zero Target when a
// guard refuses it: the key is local and clean, no component is a symlink, no
// control byte, and the file is regular and not executable (R12). It runs in
// the read command, never in draw.
func fileLink(root absPath, fp key) shown.Target {
	abs, ok := pathGuard(root, fp)
	if !ok || hasControl(abs) {
		return shown.Target{}
	}
	fi, err := os.Lstat(string(abs))
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 != 0 {
		return shown.Target{}
	}
	return shown.FileTarget(string(abs))
}

// reading is the level still waiting for token tok. A restarted note below
// the top can wait too (D11).
func (m *Model) reading(tok int) *level {
	for i := range m.stack {
		if l := &m.stack[i]; l.kind == lvReading && l.tok == tok {
			return l
		}
	}
	return nil
}

func errNote(l *level, err error) {
	l.kind, l.msg, l.errFirst = lvNote, shown.Doc([]byte(err.Error())), true
}

func (m *Model) fillStrip(r stripRead) {
	l := m.reading(r.tok)
	if l == nil {
		m.refillStrip(r)
		return
	}
	if r.err != nil {
		errNote(l, r.err)
		return
	}
	// A note turned back into a strip keeps its place by path (AC10).
	l.kind = lvStrip
	l.strip = mergeRows(l.strip, stripLines(r.list, r.warns, l.ticket))
	l.strip.reveal(m.detailH())
}

// rereadLevel is the level waiting for re-read token tok, anywhere in the stack.
func (m *Model) rereadLevel(tok int) *level {
	for i := range m.stack {
		if m.stack[i].rtok == tok {
			return &m.stack[i]
		}
	}
	return nil
}

func (m *Model) refillStrip(r stripRead) {
	l := m.rereadLevel(r.tok)
	if l == nil || l.kind != lvStrip {
		return
	}
	l.rtok = 0
	if r.err != nil {
		errNote(l, r.err)
		return
	}
	l.strip = mergeRows(l.strip, stripLines(r.list, r.warns, l.ticket))
	l.strip.reveal(m.detailH())
}

// rereadLevels restarts the reads of the open levels (D7 to D11). Reading
// levels and notes read again as a first read.
func (m *Model) rereadLevels(all bool) tea.Cmd {
	var cmds []tea.Cmd
	for i := range m.stack {
		l := &m.stack[i]
		m.seq++
		switch l.kind {
		case lvReading, lvNote:
			l.kind, l.tok, l.rtok, l.force, l.off = lvReading, m.seq, 0, false, 0
			if l.change != "" {
				cmds = append(cmds, m.readStrip(l.change, m.seq))
			} else {
				cmds = append(cmds, m.readFile(l.path, m.seq, nil))
			}
		case lvStrip:
			l.rtok = m.seq
			cmds = append(cmds, m.readStrip(l.change, m.seq))
		case lvFile:
			l.force = l.force || all
			l.rtok = m.seq
			var prev *[32]byte
			if !l.force && l.hasSum {
				sum := l.sum
				prev = &sum
			}
			cmds = append(cmds, m.readFile(l.path, m.seq, prev))
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) fillFile(r fileRead) tea.Cmd {
	l := m.reading(r.tok)
	if l == nil {
		return m.refillFile(r)
	}
	gone := l.gone
	l.gone = false
	if r.err == nil {
		l.link = r.link
	}
	switch {
	case gone && errors.Is(r.err, fs.ErrNotExist):
		l.kind, l.msg, l.errFirst, l.gone = lvNote, goneNote(l.path), false, true
	case r.err != nil:
		errNote(l, r.err)
	case r.capped.TooLarge:
		l.kind, l.msg = lvNote, noPreview(l.path, r.capped.Size, true)
	case r.capped.NotText:
		l.kind, l.msg = lvNote, noPreview(l.path, 0, false)
	case r.json:
		l.kind, l.text, l.fb = lvFile, r.text, r.fb
		l.sum, l.hasSum = r.sum, true
		l.rewrap(m.detailW(), m.fileH())
	case r.md:
		l.kind, l.md, l.raw = lvFile, true, r.capped.Text
		l.sum, l.hasSum = r.sum, true
		l.wrapped, l.wrapW = r.lines, r.w
		l.clamp(m.fileH())
		if r.w != m.detailW() {
			return m.reRender(l)
		}
	default:
		l.kind, l.text = lvFile, shown.Doc(r.capped.Text)
		l.sum, l.hasSum = r.sum, true
		l.rewrap(m.detailW(), m.fileH())
	}
	return nil
}

// refillFile applies a re-read of a shown file. The offset is kept and
// clamped.
func (m *Model) refillFile(r fileRead) tea.Cmd {
	l := m.rereadLevel(r.tok)
	if l == nil || l.kind != lvFile {
		return nil
	}
	l.rtok = 0
	if r.same {
		l.force = false
		return nil
	}
	l.force = false
	if r.err == nil {
		l.link = r.link
	}
	switch {
	case errors.Is(r.err, fs.ErrNotExist):
		l.kind, l.msg, l.errFirst, l.hasSum, l.gone = lvNote, goneNote(l.path), false, false, true
	case r.err != nil:
		errNote(l, r.err)
		l.hasSum = false
	case r.capped.TooLarge:
		l.kind, l.msg, l.hasSum = lvNote, noPreview(l.path, r.capped.Size, true), false
	case r.capped.NotText:
		l.kind, l.msg, l.hasSum = lvNote, noPreview(l.path, 0, false), false
	case r.json:
		l.text, l.fb, l.md = r.text, r.fb, false
		l.sum, l.hasSum = r.sum, true
		l.rewrap(m.detailW(), m.fileH())
	case r.md:
		l.md, l.raw = true, r.capped.Text
		l.wrapped, l.wrapW = r.lines, r.w
		l.sum, l.hasSum = r.sum, true
		l.clamp(m.fileH())
		if r.w != m.detailW() {
			return m.reRender(l)
		}
	default:
		l.text, l.fb, l.md = shown.Doc(r.capped.Text), shown.FbNone, false
		l.sum, l.hasSum = r.sum, true
		l.rewrap(m.detailW(), m.fileH())
	}
	return nil
}

// reRender renders the markdown level again at the current width, in a
// command with a new token.
func (m *Model) reRender(l *level) tea.Cmd {
	m.seq++
	l.tok = m.seq
	tok, raw, w, links := m.seq, l.raw, m.detailW(), m.host.Links
	return func() tea.Msg {
		defer rethrow()
		lines, fb := renderMd(raw, w, links)
		return mdRendered{tok: tok, w: w, lines: lines, fb: fb}
	}
}

// fillRendered applies a re-render to the top level when it is still current.
func (m *Model) fillRendered(r mdRendered) {
	l := m.top()
	if l == nil || l.kind != lvFile || !l.md || l.tok != r.tok || r.w != m.detailW() {
		return
	}
	l.wrapped, l.wrapW = r.lines, r.w
	l.clamp(m.fileH())
}

// pathBytes is path with a newline shown as \n.
func pathBytes(path key) []byte {
	var p []byte
	for _, b := range []byte(path) {
		if b == '\n' {
			p = append(p, '\\', 'n')
			continue
		}
		p = append(p, b)
	}
	return p
}

// goneNote is the note for a file that no longer exists.
func goneNote(path key) shown.Text {
	return shown.Doc(append(pathBytes(path), "\nNo longer exists"...))
}

// noPreview is the note for a file that can't be shown: its path, and for a
// file over the cap its size in MiB. A newline in the path is shown as \n.
func noPreview(path key, size int64, withSize bool) shown.Text {
	p := append([]byte("No preview\n"), pathBytes(path)...)
	if withSize {
		p = append(p, '\n')
		p = strconv.AppendFloat(p, math.Round(float64(size)*10/1048576)/10, 'f', 1, 64)
		p = append(p, " MiB"...)
	}
	return shown.Doc(p)
}

// rewrap wraps a file level at w and keeps its offset in range for h lines.
func (l *level) rewrap(w, h int) {
	l.wrapped, l.wrapW = l.text.Wrap(w), w
	if l.fb != shown.FbNone {
		l.wrapped = append([]shown.Shown{shown.Paint(shown.Dim, fallbackNote(l.fb)), shown.Lit("")}, l.wrapped...)
	}
	l.clamp(h)
}

// clamp keeps the offset in range for h lines. A file scrolls endPad lines past
// its end.
func (l *level) clamp(h int) {
	l.off = min(max(l.off, 0), max(len(l.wrapped)+endPad-h, 0))
}

// refit re-wraps the file levels and re-reveals the strip levels, after a
// resize. A markdown level at a new width re-renders in the returned command.
// Only the top level can be a file (pushFile runs from a strip or a list), so
// only the top is re-rendered.
func (m *Model) refit() tea.Cmd {
	var cmd tea.Cmd
	for i := range m.stack {
		l := &m.stack[i]
		switch l.kind {
		case lvStrip:
			l.strip.reveal(m.detailH())
		case lvFile:
			if l.md {
				if l.wrapW != m.detailW() && !m.tooSmall() && i == len(m.stack)-1 {
					cmd = m.reRender(l)
				} else {
					l.clamp(m.fileH())
				}
				continue
			}
			if l.wrapW != m.detailW() {
				l.rewrap(m.detailW(), m.fileH())
			} else {
				l.clamp(m.fileH())
			}
		}
	}
	return cmd
}

// pressDetail handles a key while the stack is not empty.
func (m *Model) pressDetail(a action) tea.Cmd {
	l := m.top()
	switch a {
	case actHelp:
		m.help, m.helpOff = true, 0
	case actZoom:
		if !m.canZoom() {
			return nil
		}
		m.zoom = !m.zoom
		m.relayout(&m.tabs[m.tab])
		return m.refit()
	case actLayout:
		return m.cycleLayout()
	case actClose:
		if m.zoomed() {
			m.zoom = false
			m.relayout(&m.tabs[m.tab])
			return m.refit()
		}
		m.stack = m.stack[:len(m.stack)-1]
	case actReload:
		return m.reload(true)
	case actEdit:
		return m.handoff()
	case actShell:
		return m.shell()
	case actOpen:
		if l.kind == lvStrip && l.strip.index() >= 0 {
			return m.pushFile(l.strip.sel)
		}
	case actDown:
		m.detailMove(l, 1, false)
	case actUp:
		m.detailMove(l, -1, false)
	case actPageDown:
		m.detailMove(l, 1, true)
	case actPageUp:
		m.detailMove(l, -1, true)
	case actTop:
		m.detailEnd(l, false)
	case actBottom:
		m.detailEnd(l, true)
	}
	return nil
}

// detailMove moves the top level by a line, or a page.
func (m *Model) detailMove(l *level, dir int, page bool) {
	switch l.kind {
	case lvStrip:
		n := dir
		if page {
			n *= m.detailH()
		}
		l.strip.move(n, m.detailH())
	case lvFile:
		n := dir
		if page {
			n *= m.fileH()
		}
		l.off += n
		l.clamp(m.fileH())
	}
}

// detailEnd goes to the first or last row, or line.
func (m *Model) detailEnd(l *level, last bool) {
	switch l.kind {
	case lvStrip:
		n := -len(l.strip.lines)
		if last {
			n = len(l.strip.lines)
		}
		l.strip.move(n, m.detailH())
	case lvFile:
		l.off = 0
		if last {
			l.off = len(l.wrapped)
		}
		l.clamp(m.fileH())
	}
}

// stripLines builds the strip's lines: a header per phase with its files, the
// other files, then one line per warning. ticket (a build's own ticket file)
// is listed under the ticket phase when no source lists it.
func stripLines(list views.ArtifactList, warns []outcome.Warning, ticket key) []line {
	listed := map[string]bool{}
	for _, s := range list.Strip {
		for _, f := range s.Files {
			listed[f] = true
		}
	}
	for _, f := range list.Other {
		listed[f] = true
	}
	var out []line
	for _, s := range list.Strip {
		role := roleOf(statusKind(s.Kind))
		gate := shown.Show(s.Gate)
		if s.Skipped {
			gate = shown.Lit("skipped")
		}
		parts := []shown.Shown{shown.Paint(role, shown.Icon(s.Icon)), shown.Paint(shown.Header, shown.Show(s.Phase))}
		if s.Current {
			parts = append(parts, shown.Lit("(current)"))
		}
		parts = append(parts, shown.Paint(role, gate))
		out = append(out, line{kind: kindHeader, head: shown.Join(shown.Lit(""), shown.Lit("  "), shown.Join(shown.Lit(" "), parts...))})
		if s.Reason != "" {
			out = append(out, line{kind: kindBlock, head: shown.Join(shown.Lit(""), shown.Lit("    "), shown.Paint(shown.Dim, shown.Show(s.Reason)))})
		}
		files := s.Files
		if ticket != "" && s.Phase == "ticket" && !listed[string(ticket)] {
			files = append([]string{string(ticket)}, files...)
		}
		for _, f := range files {
			out = append(out, fileRow(key(f)))
		}
	}
	if len(list.Other) > 0 {
		out = append(out, header(shown.Lit(""), 0, shown.Lit("Other files"), len(list.Other)))
		for _, f := range list.Other {
			out = append(out, fileRow(key(f)))
		}
	}
	for _, w := range warns {
		out = append(out, warnLine(w))
	}
	return out
}

func fileRow(path key) line {
	return line{kind: kindRow, key: path, selectable: true, title: shown.Show(string(path))}
}

func warnLine(w outcome.Warning) line {
	return line{kind: kindBlock, head: shown.Join(shown.Lit(""), shown.Lit("  "), shown.Paint(shown.Dim, shown.Show(w.Message)))}
}
