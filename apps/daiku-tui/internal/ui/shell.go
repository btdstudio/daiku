package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/views"
)

// Dir is a working folder for a program. "" means the current folder.
type Dir string

// method is how a shell is opened.
type method int

const (
	viaSuspend method = iota
	viaTmux
	viaZellij
	viaRex
	viaWezTerm
)

// tool is the program name a note shows for a split method.
type tool string

const (
	toolTmux    tool = "tmux"
	toolZellij  tool = "zellij"
	toolRex     tool = "rex"
	toolWezTerm tool = "wezterm"
)

// toolOf names the program behind a split method, "" for suspend.
func toolOf(m method) tool {
	switch m {
	case viaTmux:
		return toolTmux
	case viaZellij:
		return toolZellij
	case viaRex:
		return toolRex
	case viaWezTerm:
		return toolWezTerm
	}
	return ""
}

// shellMethod is the first multiplexer the host names, else suspend. Nvim is
// not consulted.
func shellMethod(h Host) method {
	switch {
	case h.Tmux != "":
		return viaTmux
	case h.Zellij != "":
		return viaZellij
	case h.RexBlock != "":
		return viaRex
	case h.WezTermPane != "":
		return viaWezTerm
	}
	return viaSuspend
}

// splitArgv is the call that opens a pane to the right in d. The folder and
// the Rex block are one element each. Suspend has no split.
func splitArgv(m method, h Host, d Dir) Argv {
	dir := string(d)
	switch m {
	case viaTmux:
		// tmux expands formats in -c, and #(cmd) runs a command: double each #.
		return Argv{"tmux", "split-window", "-h", "-c", strings.ReplaceAll(dir, "#", "##")}
	case viaZellij:
		return Argv{"zellij", "action", "new-pane", "--direction", "right", "--cwd", dir}
	case viaRex:
		return Argv{"rex", "split", "--block=" + h.RexBlock, "--split", "right", "-c", dir}
	case viaWezTerm:
		return Argv{"wezterm", "cli", "split-pane", "--right", "--cwd", dir}
	}
	return nil
}

// shellArgv is the person's shell, started with no arguments.
func shellArgv(h Host) Argv {
	if h.GOOS == "windows" {
		if h.Comspec != "" {
			return Argv{h.Comspec}
		}
		return Argv{"cmd.exe"}
	}
	if h.Shell != "" {
		return Argv{h.Shell}
	}
	return Argv{"/bin/sh"}
}

// Note texts for the s key (lint rule 1: Lit takes consts). Each is distinct.
const (
	noteNoRepo     = "no repo for this item"
	noteNoPath     = " has no local path"
	noteNoFolder   = " folder missing"
	notePane       = "could not open a pane: "
	noteShellFail  = "shell failed: "
	noteNoShell    = "no way to open a shell here"
	noteCannotRead = "cannot read "
)

// shellRef says where a shell's repo comes from: a change (its first repo, read
// off the update loop) or a repo name. Both empty means none (D2).
type shellRef struct{ change, repo key }

// shellChecked is the check's result for a suspend: the folder and the shell.
type shellChecked struct {
	dir  Dir
	argv Argv
}

// shellDone ends a split, or a refused check, with the note to show if any.
type shellDone struct{ note shown.Shown }

// shellExited is a suspended shell's end.
type shellExited struct{ err error }

// noRepoName is the board's name for no repo (viewrules' unexported noRepo).
const noRepoName = "(no repo)"

// shellTarget is the reference for what is on screen (D3).
func (m *Model) shellTarget() (shellRef, bool) {
	var change, repo key
	if len(m.stack) > 0 {
		l := m.stack[0]
		change, repo = l.change, l.repo
	} else {
		ts := &m.tabs[m.tab]
		k, ok := m.selectedKey(ts)
		if !ok {
			return shellRef{}, false
		}
		t, ok := ts.targets[k]
		if !ok {
			return shellRef{}, false
		}
		if t.strip {
			change = t.change
		} else {
			repo = t.repo
		}
	}
	switch {
	case change != "":
		return shellRef{change: change}, true
	case repo != "":
		return shellRef{repo: repo}, true
	}
	return shellRef{}, false
}

// shell is the s key: resolve the target and return the check command.
func (m *Model) shell() tea.Cmd {
	if m.handing {
		return nil
	}
	ref, ok := m.shellTarget()
	if !ok {
		m.note = shown.Lit(noteNoRepo)
		return nil
	}
	h := m.host
	if h.Run == nil && h.Foreground == nil {
		m.note = shown.Lit(noteNoShell)
		return nil
	}
	root, e := absPath(m.root), m.env
	m.handing = true
	return func() tea.Msg {
		defer rethrow()
		return checkShell(root, e, ref, h)
	}
}

// checkShell finds the repo folder and, for a split, runs it. It runs off the
// update loop and returns a shellDone or a shellChecked.
func checkShell(root absPath, e env.Env, ref shellRef, h Host) tea.Msg {
	repo := ref.repo
	if ref.change != "" {
		r, err := views.ChangeRepo(string(root), string(ref.change))
		if err != nil {
			return shellDone{noteJoin(shown.Lit(noteCannotRead), shown.Show(string(ref.change)), shown.Lit(noteColon), shown.Show(err.Error()))}
		}
		if r == "" {
			return shellDone{shown.Lit(noteNoRepo)}
		}
		repo = key(r)
	}
	p, err := views.RepoPath(string(root), e, string(repo))
	if k, _ := errs.KindOf(err); k == "RepoNoPath" {
		return shellDone{noteJoin(shown.Show(string(repo)), shown.Lit(noteNoPath))}
	}
	if err != nil {
		return shellDone{noteJoin(shown.Lit(noteCannotRead), shown.Show(string(repo)), shown.Lit(noteColon), shown.Show(err.Error()))}
	}
	p = filepath.Clean(p) // native separators: a hand-edited C:/x becomes C:\x on Windows
	if !filepath.IsAbs(p) {
		// A hand-edited relative path: treated as no path (R5).
		return shellDone{noteJoin(shown.Show(string(repo)), shown.Lit(noteNoPath))}
	}
	if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
		return shellDone{noteJoin(shown.Show(string(repo)), shown.Lit(noteNoFolder))}
	}
	dir := Dir(p)
	meth := shellMethod(h)
	if meth == viaSuspend {
		return shellChecked{dir: dir, argv: shellArgv(h)}
	}
	if h.Run == nil {
		return shellDone{shown.Lit(noteNoShell)}
	}
	if err := h.Run(splitArgv(meth, h, dir)); err != nil {
		return shellDone{noteJoin(shown.Lit(notePane), shown.Show(string(toolOf(meth))), shown.Lit(noteColon), shown.Show(err.Error()))}
	}
	return shellDone{}
}

// shellDone ends the hand-off. A split leaves the model alone (D10).
func (m *Model) shellDone(d shellDone) {
	m.handing = false
	if shown.Width(d.note) > 0 {
		m.note = d.note
	}
}

// shellChecked suspends into the shell. Only Update may return Foreground.
func (m *Model) shellChecked(c shellChecked) tea.Cmd {
	h := m.host
	if h.Foreground == nil {
		m.handing = false
		m.note = shown.Lit(noteNoShell)
		return nil
	}
	return h.Foreground(c.argv, c.dir, func(err error) tea.Msg { return shellExited{err} })
}

// shellExited reloads as r does. A shell that ran and exited, whatever its
// code, is no error; any other error is a start failure (D7).
func (m *Model) shellExited(x shellExited) tea.Cmd {
	m.handing = false
	var ex interface{ ExitCode() int }
	if x.err != nil && !errors.As(x.err, &ex) {
		m.note = noteJoin(shown.Lit(noteShellFail), shown.Show(x.err.Error()))
	}
	return m.reload(true)
}
