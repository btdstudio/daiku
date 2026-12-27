package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/ui"
)

// runTimeout bounds a Run call. A var so tests can shorten it.
var runTimeout = 5 * time.Second

var errNoProgram = errors.New("no program to run")

// systemHost is the real hand-off host: the environment, the OS name, three
// ways to start a program and, on Windows, a way to open a file. Only package
// main imports os/exec (D4).
func systemHost() ui.Host {
	return ui.Host{
		Nvim:        os.Getenv("NVIM"),
		Visual:      os.Getenv("VISUAL"),
		Editor:      os.Getenv("EDITOR"),
		Shell:       os.Getenv("SHELL"),
		Comspec:     os.Getenv("COMSPEC"),
		Tmux:        os.Getenv("TMUX"),
		Zellij:      os.Getenv("ZELLIJ"),
		RexBlock:    os.Getenv("REX_BLOCK"),
		WezTermPane: os.Getenv("WEZTERM_PANE"),
		GOOS:        runtime.GOOS,
		Links: linksOn(linkEnv{
			termProgram: os.Getenv("TERM_PROGRAM"), kittyWindow: os.Getenv("KITTY_WINDOW_ID"),
			wtSession: os.Getenv("WT_SESSION"), tmux: os.Getenv("TMUX"), zellij: os.Getenv("ZELLIJ"),
			override: os.Getenv("DAIKU_TUI_LINKS"),
		}),
		Run:        runArgv,
		Start:      startArgv,
		Foreground: foregroundArgv,
		Open:       openHook,
	}
}

// linkEnv holds the environment values that decide whether links are on.
type linkEnv struct{ termProgram, kittyWindow, wtSession, tmux, zellij, override string }

// linksTerms are the TERM_PROGRAM values known to open OSC 8 links.
var linksTerms = []string{"rex", "ghostty", "iTerm.app", "WezTerm", "vscode"}

// linksOn decides once whether the viewer writes OSC 8 links. DAIKU_TUI_LINKS
// 1 or 0 forces it; any other value counts as unset. Otherwise a listed
// terminal turns links on, unless tmux or zellij is running.
func linksOn(e linkEnv) bool {
	switch e.override {
	case "1":
		return true
	case "0":
		return false
	}
	if e.tmux != "" || e.zellij != "" {
		return false
	}
	for _, t := range linksTerms {
		if e.termProgram == t {
			return true
		}
	}
	return e.kittyWindow != "" || e.wtSession != ""
}

// runArgv runs a to completion with no terminal, or fails after runTimeout.
func runArgv(a ui.Argv) error {
	if len(a) == 0 {
		return errNoProgram
	}
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, a[0], a[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New(a[0] + " timed out")
	}
	return err
}

// startArgv starts a and returns at once; a goroutine reaps it.
func startArgv(a ui.Argv) error {
	if len(a) == 0 {
		return errNoProgram
	}
	cmd := exec.Command(a[0], a[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// foregroundCmd is the command foregroundArgv runs: a, in dir when set.
func foregroundCmd(a ui.Argv, dir ui.Dir) *exec.Cmd {
	cmd := exec.Command(a[0], a[1:]...)
	if dir != "" {
		cmd.Dir = string(dir)
	}
	return cmd
}

// foregroundArgv suspends the program, runs a on the terminal in dir, and resumes.
func foregroundArgv(a ui.Argv, dir ui.Dir, cb func(error) tea.Msg) tea.Cmd {
	if len(a) == 0 {
		return func() tea.Msg { return cb(errNoProgram) }
	}
	return tea.ExecProcess(foregroundCmd(a, dir), func(err error) tea.Msg { return cb(err) })
}
