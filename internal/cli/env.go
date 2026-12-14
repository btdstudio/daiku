package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"time"

	"github.com/btdstudio/daiku/internal/core/env"
)

// Env is what the CLI hands core: the real clock, process and folders. Tests
// swap it for envtest and restore it with t.Cleanup.
var Env = func() env.Env {
	home, _ := os.UserHomeDir()
	return env.Env{Now: clock(), Process: realProcess{}, Dirs: env.Dirs{Home: home}}
}()

// clock is the real clock, or the fixed one DAIKU_NOW names.
func clock() func() time.Time { return clockFor(os.Getenv("DAIKU_NOW")) }

// clockFor is the real clock, unless v is an RFC 3339 time, which fixes it. That
// is for tests, so goldens don't age. An empty or unparsable v is ignored.
func clockFor(v string) func() time.Time {
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return func() time.Time { return t }
	}
	return time.Now
}

// realProcess runs programs over os/exec, never through a shell.
type realProcess struct{}

func execCmd(c env.Cmd) *exec.Cmd {
	cmd := exec.Command(c.Program, c.Args...)
	cmd.Dir = c.Dir
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	return cmd
}

// Output runs c with stdin closed and captures stdout and stderr. A program that
// starts and exits non-zero is not an error; one that can't start is.
func (realProcess) Output(c env.Cmd) (env.Output, error) {
	cmd := execCmd(c)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	out := env.Output{Code: 0, Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		out.Code = exit.ExitCode()
		return out, nil
	}
	return out, err
}

// attachedCode maps an abnormal end (a negative code) to 1.
func attachedCode(n int) int {
	if n < 0 {
		return 1
	}
	return n
}

// RunAttached runs c on the person's terminal and returns its exit code.
func (realProcess) RunAttached(c env.Cmd) (int, error) {
	cmd := execCmd(c)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal()
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}
