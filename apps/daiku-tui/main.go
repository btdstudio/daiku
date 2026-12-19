// Command daiku-tui is a read-only terminal viewer for a daiku workspace.
package main

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/apps/daiku-tui/internal/ui"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/version"
	"github.com/btdstudio/daiku/internal/core/workspace"
)

const usage = `usage: daiku-tui [--version | --help]

Shows the daiku workspace in the current folder, read-only.
Keys: Tab switches Build and Plan, ? shows help, q quits.`

// readOnly refuses every process through the core: core runs no process. The
// editor hand-off is the UI's own (spec R16 carve-out), through ui.Host.
type readOnly struct{}

func (readOnly) Output(env.Cmd) (env.Output, error) {
	return env.Output{}, errors.New("daiku-tui is read-only")
}

func (readOnly) RunAttached(env.Cmd) (int, error) {
	return 0, errors.New("daiku-tui is read-only")
}

func (readOnly) Exec(env.Cmd) (int, error) {
	return 0, errors.New("daiku-tui is read-only")
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns the exit code: 0 for a normal quit, 1 for a usage error or a
// folder that is not a workspace, 2 for a panic, 128+n for signal n.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 {
		switch args[0] {
		case "--version":
			_ = shown.Fprintln(stdout, shown.Show(version.String()))
			return 0
		case "--help":
			_ = shown.Fprintln(stdout, shown.Lit(usage))
			return 0
		}
	}
	if len(args) > 0 {
		_ = shown.Fprintln(stderr, shown.Lit(usage))
		return 1
	}
	cwd, err := os.Getwd()
	if err != nil {
		_ = shown.Fprintln(stderr, shown.Join(shown.Lit(""), shown.Lit("daiku-tui: "), shown.Show(err.Error())))
		return 1
	}
	if !workspace.Is(cwd, "daiku") {
		_ = shown.Fprintln(stderr, shown.Join(shown.Lit(""),
			shown.Lit("daiku-tui: "), shown.Show(cwd), shown.Lit(" is not a daiku workspace")))
		return 1
	}
	home, _ := os.UserHomeDir()
	e := env.Env{Now: time.Now, Process: readOnly{}, Dirs: env.Dirs{Home: home, Config: configDir()}}

	scrubTeaEnv()
	// Bubble Tea's own handler would exit 0 on SIGTERM and ignore SIGHUP, so
	// handle them here: record the signal and quit, so the terminal is restored.
	p := tea.NewProgram(ui.New(cwd, e).WithHost(systemHost()), tea.WithoutSignalHandler())
	stopLive := ui.StartLive(p.Send, cwd)
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)
	got := make(chan os.Signal, 1)
	done := make(chan struct{})
	go func() {
		select {
		case s := <-sigs:
			got <- s
			// Quit is a no-op until Run has started, so retry until it ends.
			for {
				p.Quit()
				select {
				case <-done:
					return
				case <-time.After(20 * time.Millisecond):
				}
			}
		case <-done:
		}
	}()
	_, err = p.Run()
	stopLive()
	close(done)

	select {
	case s := <-got:
		if sig, ok := s.(syscall.Signal); ok {
			return 128 + int(sig)
		}
		return 1
	default:
	}
	switch {
	case errors.Is(err, tea.ErrProgramPanic):
		why := err
		if v := ui.LastPanic(); v != nil {
			why = v
		}
		_ = shown.Fprintln(stderr, shown.Join(shown.Lit(""),
			shown.Lit("daiku-tui: internal error: "), shown.Show(why.Error())))
		return 2
	case err != nil:
		_ = shown.Fprintln(stderr, shown.Join(shown.Lit(""), shown.Lit("daiku-tui: "), shown.Show(err.Error())))
		return 1
	}
	return 0
}

// scrubTeaEnv drops Bubble Tea's debug variables, which write to disk.
func scrubTeaEnv() {
	_ = os.Unsetenv("TEA_DEBUG")
	_ = os.Unsetenv("TEA_TRACE")
}

// configDir is $XDG_CONFIG_HOME, or "" when it is unset or relative: the XDG
// spec says to ignore a relative path.
func configDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(d) {
		return d
	}
	return ""
}
