// Package envtest builds an env.Env for tests: a fixed clock, folders under a
// temp dir and a scripted process.
package envtest

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/env"
)

// Now is the fixed clock's time.
var Now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// Process records each Cmd and replies from a FIFO of scripted Outputs.
type Process struct {
	t        testing.TB
	Calls    []env.Cmd
	Attached []int // indexes in Calls made with RunAttached
	Execed   []int // indexes in Calls made with Exec
	replies  []env.Output
}

// Reply queues an Output for the next command.
func (p *Process) Reply(o env.Output) { p.replies = append(p.replies, o) }

func (p *Process) next(c env.Cmd) env.Output {
	p.Calls = append(p.Calls, c)
	if len(p.replies) == 0 {
		p.t.Helper()
		p.t.Fatalf("unscripted command: %s", fmt.Sprint(append([]string{c.Program}, c.Args...)))
	}
	o := p.replies[0]
	p.replies = p.replies[1:]
	return o
}

// Output implements env.Process.
func (p *Process) Output(c env.Cmd) (env.Output, error) { return p.next(c), nil }

// RunAttached implements env.Process.
func (p *Process) RunAttached(c env.Cmd) (int, error) {
	p.Attached = append(p.Attached, len(p.Calls))
	return p.next(c).Code, nil
}

// Exec implements env.Process.
func (p *Process) Exec(c env.Cmd) (int, error) {
	p.Execed = append(p.Execed, len(p.Calls))
	return p.next(c).Code, nil
}

// New returns an Env with a fixed clock, folders under t.TempDir() and a
// scripted process, which is also returned.
func New(t testing.TB) (env.Env, *Process) {
	t.Helper()
	p := &Process{t: t}
	dir := t.TempDir()
	return env.Env{
		Now:     func() time.Time { return Now },
		Process: p,
		Dirs:    env.Dirs{Home: filepath.Join(dir, "home"), Config: filepath.Join(dir, "config")},
	}, p
}
