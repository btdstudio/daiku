package ui

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/workspace"
)

// Argv is a program and its arguments, each its own element: never a shell line.
type Argv []string

// absPath is an absolute file path, osName a runtime.GOOS value, envValue the
// text of an environment variable, vimExpr a Vim expression, and refusal why
// the OS opener won't take a path. Named so no plain string crosses a func
// signature (lint rule 2).
type (
	absPath  string
	osName   string
	envValue string
	vimExpr  string
	server   string
	fileExt  string
	refusal  string
)

const (
	refuseNone    refusal = ""
	refuseChars   refusal = "path has characters cmd would read"
	refuseUnknown refusal = "no opener for this system"
	refuseProgram refusal = "program"
)

// winProgramExts are the Windows extensions the shell runs rather than opens
// (D13), lower case with the dot.
var winProgramExts = map[fileExt]bool{
	".exe": true, ".com": true, ".bat": true, ".cmd": true, ".ps1": true, ".psm1": true,
	".vbs": true, ".vbe": true, ".js": true, ".jse": true, ".wsf": true, ".wsh": true,
	".msi": true, ".msp": true, ".scr": true, ".lnk": true, ".url": true, ".pif": true,
	".cpl": true, ".hta": true, ".reg": true, ".appref-ms": true,
}

// programExt is the lower-cased suffix from the last '.' of the last path element,
// split on both slashes whatever the host OS (so a Windows name is read the
// Windows way in tests anywhere). "" when the element has no dot.
func programExt(p absPath) fileExt {
	s := string(p)
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	// Windows drops trailing dots and spaces, so x.bat. runs as x.bat.
	s = strings.TrimRight(s, ". ")
	i := strings.LastIndexByte(s, '.')
	if i < 0 {
		return ""
	}
	return fileExt(strings.ToLower(s[i:]))
}

// hasControl reports a C0 control or DEL in s.
func hasControl(p absPath) bool {
	s := string(p)
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// nvimExpr builds the Vim expression that opens abs in the window beside the
// terminal, or in a split when the terminal is alone (D2). The path is a
// single-quoted Vim literal with quotes doubled, inside fnameescape (D3). ok is
// false for a path with a control character.
func nvimExpr(abs absPath) (expr vimExpr, ok bool) {
	p := string(abs)
	if hasControl(abs) {
		return "", false
	}
	lit := "'" + strings.ReplaceAll(p, "'", "''") + "'"
	return vimExpr("execute((winnr('#') == 0 ? 'belowright split' : 'wincmd p | drop') .. ' ' .. fnameescape(" + lit + "))"), true
}

// nvimArgv is the remote call that runs expr in the Neovim at srv.
func nvimArgv(srv server, expr vimExpr) Argv {
	return Argv{"nvim", "--server", string(srv), "--remote-expr", string(expr)}
}

// words splits an editor variable into argv words (D6): spaces and tabs
// separate, '...' and "..." group with the quotes removed, backslash is
// literal, nothing is expanded. An unclosed quote gives ok=false.
func words(v envValue) (Argv, bool) {
	out := Argv{}
	var cur strings.Builder
	in := false // a word has started (so "" makes an empty word)
	var quote byte
	s := string(v)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote = c
			in = true
		case c == ' ' || c == '\t':
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteByte(c)
			in = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	if in {
		out = append(out, cur.String())
	}
	return out, true
}

// openerArgv is the OS opener for abs (D7). It never runs a file (D13): macOS
// opens as text, Windows refuses program extensions, Linux and BSD refuse
// .desktop and (exe) files with an execute bit. On Windows it also refuses a
// path cmd would read as syntax; elsewhere a path is one argument and safe as is.
func openerArgv(goos osName, abs absPath, exe bool) (Argv, refusal) {
	p := string(abs)
	switch goos {
	case "darwin":
		return Argv{"open", "-t", p}, refuseNone
	case "linux", "freebsd", "openbsd", "netbsd":
		if exe || programExt(abs) == ".desktop" {
			return nil, refuseProgram
		}
		return Argv{"xdg-open", p}, refuseNone
	case "windows":
		if winProgramExts[programExt(abs)] {
			return nil, refuseProgram
		}
		if hasControl(abs) || strings.ContainsAny(p, "%^&|<>,;=") {
			return nil, refuseChars
		}
		return Argv{"cmd", "/c", "start", "", p}, refuseNone
	}
	return nil, refuseUnknown
}

// Host is how the hand-off reaches the outside: the environment values, the OS
// name and three ways to start a program. main fills it; the zero Host can
// open nothing and says so in a note. The ui package never imports os/exec.
type Host struct {
	Nvim, Visual, Editor                string                                       // env values, "" when unset
	Shell, Comspec                      string                                       // SHELL, COMSPEC
	Tmux, Zellij, RexBlock, WezTermPane string                                       // TMUX, ZELLIJ, REX_BLOCK, WEZTERM_PANE
	GOOS                                string                                       // runtime.GOOS
	Links                               bool                                         // write OSC 8 links (main decides once)
	Run                                 func(Argv) error                             // to completion
	Start                               func(Argv) error                             // no wait
	Foreground                          func(Argv, Dir, func(error) tea.Msg) tea.Cmd // suspend, run in Dir, resume
}

// WithHost sets the host and returns m.
func (m *Model) WithHost(h Host) *Model {
	m.host = h
	return m
}

// Note texts (lint rule 1: Lit takes consts).
const (
	noteNothing         = "nothing to open"
	noteNoHost          = "no way to open files here"
	noteMissing         = " is missing"
	noteFolder          = " is a folder"
	noteNvimFailed      = "Neovim hand-off failed: "
	noteStart           = "could not start "
	noteColon           = ": "
	noteEditorFail      = "editor failed: "
	noteBadVisual       = "can't read $VISUAL"
	noteBadEditor       = "can't read $EDITOR"
	noteBadConfigEditor = "can't read tui.json editor"
	noteChars           = "can't open a name with these characters here"
	noteNoOpener        = "no opener for this system"
	noteCtrl            = "path has a control character"
	noteStatFail        = "cannot check "
	noteOutside         = " is outside the workspace"
	noteSymlink         = " goes through a symlink"
	noteNotRegular      = " is not a regular file"
	noteProgram         = "won't open a program; set $EDITOR"
)

func noteJoin(parts ...shown.Shown) shown.Shown { return shown.Join(shown.Lit(""), parts...) }

// handoffChecked is the check command's result: a note to show, or the path
// ready to open, and whether Neovim took it (done) or failed (nvimErr).
type handoffChecked struct {
	note      shown.Shown
	abs       absPath
	exe       bool // an execute bit was set (the opener refuses it on Linux and BSD)
	done      bool
	nvimErr   error
	badEditor bool // configured tui.json editor was invalid; warn and fall back
}

// editorDone is a foreground editor's exit.
type editorDone struct{ err error }

// openerFailed is the opener not starting.
type openerFailed struct {
	prog string
	err  error
}

// openerStarted is the opener starting; it ends the hand-off.
type openerStarted struct{}

// handoffTarget is the file on screen that e acts on (D8).
func (m *Model) handoffTarget() (key, bool) {
	if l := m.top(); l != nil {
		if l.path != "" {
			return l.path, true
		}
		if l.kind == lvStrip && l.strip.index() >= 0 {
			return l.strip.sel, true
		}
		return "", false
	}
	ts := &m.tabs[m.tab]
	k, ok := m.selectedKey(ts)
	if !ok {
		return "", false
	}
	t, ok := ts.targets[k]
	switch {
	case !ok:
		return "", false
	case t.path != "":
		return t.path, true
	case t.ticket != "":
		return t.ticket, true
	}
	return "", false
}

// handoff is the e key: resolve the target and return the check command.
func (m *Model) handoff() tea.Cmd {
	if m.handing {
		return nil
	}
	k, ok := m.handoffTarget()
	if !ok {
		m.note = shown.Lit(noteNothing)
		return nil
	}
	h := m.host
	if h.Run == nil && h.Start == nil && h.Foreground == nil {
		m.note = shown.Lit(noteNoHost)
		return nil
	}
	badEditor := false
	if m.editor != "" {
		if argv, ok := words(m.editor); !ok || len(argv) == 0 {
			m.note = shown.Lit(noteBadConfigEditor)
			m.editor = ""
			badEditor = true
		} else {
			h.Nvim = ""
		}
	}
	root := absPath(m.root)
	m.handing = true
	return func() tea.Msg {
		defer rethrow()
		r := checkHandoff(root, k, h)
		r.badEditor = badEditor
		return r
	}
}

// guardWhy is why guardPath refused a key.
type guardWhy int

const (
	guardOK      guardWhy = iota
	guardOutside          // not local, not clean, or "."
	guardSymlink          // a component is a symlink
)

// guardPath applies the viewer's read guards (D12): k is local and clean and
// no component under root is a symlink. It returns the absolute path.
func guardPath(root absPath, k key) (absPath, guardWhy) {
	rel := strings.ReplaceAll(string(k), `\`, "/")
	if !filepath.IsLocal(filepath.FromSlash(rel)) || path.Clean(rel) != rel || rel == "." {
		return "", guardOutside
	}
	if workspace.ThroughSymlink(string(root), rel) != "" {
		return "", guardSymlink
	}
	return absPath(filepath.Join(string(root), filepath.FromSlash(rel))), guardOK
}

// pathGuard is guardPath as a yes or no.
func pathGuard(root absPath, k key) (absPath, bool) {
	abs, why := guardPath(root, k)
	return abs, why == guardOK
}

// checkHandoff applies the viewer's read guards (D12), then checks the file
// and, with NVIM set, tries the remote call. It runs off the update loop.
func checkHandoff(root absPath, k key, h Host) handoffChecked {
	abs, why := guardPath(root, k)
	switch why {
	case guardOutside:
		return handoffChecked{note: noteJoin(shown.Show(string(k)), shown.Lit(noteOutside))}
	case guardSymlink:
		return handoffChecked{note: noteJoin(shown.Show(string(k)), shown.Lit(noteSymlink))}
	}
	fi, err := os.Lstat(string(abs))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return handoffChecked{note: noteJoin(shown.Show(string(k)), shown.Lit(noteMissing))}
	case err != nil:
		return handoffChecked{note: noteJoin(shown.Lit(noteStatFail), shown.Show(string(k)), shown.Lit(noteColon), shown.Show(err.Error()))}
	case fi.IsDir():
		return handoffChecked{note: noteJoin(shown.Show(string(k)), shown.Lit(noteFolder))}
	case !fi.Mode().IsRegular():
		return handoffChecked{note: noteJoin(shown.Show(string(k)), shown.Lit(noteNotRegular))}
	}
	out := handoffChecked{abs: abs, exe: fi.Mode().Perm()&0o111 != 0}
	if h.Nvim == "" {
		return out
	}
	expr, ok := nvimExpr(abs)
	switch {
	case !ok:
		out.nvimErr = errors.New(noteCtrl)
	case h.Run == nil:
		out.nvimErr = errors.New(noteNoHost)
	default:
		if err := h.Run(nvimArgv(server(h.Nvim), expr)); err != nil {
			out.nvimErr = err
		} else {
			out.done = true
		}
	}
	return out
}

// handoffChecked takes the check's result and tries the editor, then the
// opener (D5).
func (m *Model) handoffChecked(r handoffChecked) tea.Cmd {
	m.handing = false
	if shown.Width(r.note) > 0 {
		m.note = r.note
		return nil
	}
	if r.badEditor {
		m.note = shown.Lit(noteBadConfigEditor)
	} else if r.nvimErr != nil {
		m.note = noteJoin(shown.Lit(noteNvimFailed), shown.Show(r.nvimErr.Error()))
	}
	if r.done {
		return nil
	}
	h := m.host
	spec, bad := envValue(""), shown.Lit("")
	if m.editor != "" {
		spec, bad = m.editor, shown.Lit(noteBadConfigEditor)
	} else {
		spec, bad = envValue(h.Visual), shown.Lit(noteBadVisual)
		if spec == "" {
			spec, bad = envValue(h.Editor), shown.Lit(noteBadEditor)
		}
	}
	if spec != "" {
		argv, ok := words(spec)
		if !ok || len(argv) == 0 {
			m.note = bad
			if m.editor != "" {
				m.editor = ""
				r.badEditor = false
				return m.handoffChecked(r)
			}
			return nil
		}
		if h.Foreground == nil {
			m.note = shown.Lit(noteNoHost)
			return nil
		}
		argv = append(argv, string(r.abs))
		m.handing = true
		return h.Foreground(argv, Dir(""), func(err error) tea.Msg { return editorDone{err} })
	}
	argv, why := openerArgv(osName(h.GOOS), r.abs, r.exe)
	switch why {
	case refuseNone:
	case refuseChars:
		m.note = shown.Lit(noteChars)
		return nil
	case refuseProgram:
		m.note = shown.Lit(noteProgram)
		return nil
	default:
		m.note = shown.Lit(noteNoOpener)
		return nil
	}
	if h.Start == nil {
		m.note = shown.Lit(noteNoHost)
		return nil
	}
	m.handing = true
	return func() tea.Msg {
		defer rethrow()
		if err := h.Start(argv); err != nil {
			return openerFailed{prog: argv[0], err: err}
		}
		return openerStarted{}
	}
}

// editorDone re-reads as r does, and notes a failed editor (D10).
func (m *Model) editorDone(e editorDone) tea.Cmd {
	m.handing = false
	if e.err != nil {
		m.note = noteJoin(shown.Lit(noteEditorFail), shown.Show(e.err.Error()))
	}
	return m.reload(true)
}
