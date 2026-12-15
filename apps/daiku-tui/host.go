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

// systemHost is the real hand-off host: the environment, the OS name and three
// ways to start a program. Only package main imports os/exec (D4).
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
		Run:         runArgv,
		Start:       startArgv,
		Foreground:  foregroundArgv,
	}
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
