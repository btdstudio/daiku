// Package ptyx is the minimal terminal backend interface: one running shell
// session, and the shared hangup, grace, kill sequence that ends it.
package ptyx

import (
	"io"
	"time"
)

// Spec says what to run. The program never comes from the workspace.
type Spec struct {
	Program    string   // required; the caller picks the shell
	Args       []string // e.g. a login flag
	Dir        string   // "" = current dir
	Env        []string // KEY=VAL; nil = inherit
	Cols, Rows uint16
}

// Exit is how the child ended. Signaled is true when a signal (or a forced
// kill) ended it, and Code is then -1.
type Exit struct {
	Code     int
	Signaled bool
}

// Pty is one running terminal session.
type Pty interface {
	// Read maps the end-of-output error to io.EOF. Close is idempotent.
	io.ReadWriteCloser
	// Resize sets the terminal size.
	Resize(cols, rows uint16) error
	// Redraw makes the foreground program repaint.
	Redraw() error
	// Hangup asks the whole tree to end.
	Hangup() error
	// Kill force-ends the whole tree. It is idempotent and safe after Hangup.
	Kill() error
	// TreeAlive reports whether any process of the session is left.
	TreeAlive() bool
	// Wait blocks until the shell is reaped.
	Wait() (Exit, error)
	// Pid is the shell's process id.
	Pid() int
}

// EndGrace is how long Hangup gets before Kill (terminal.rs END_GRACE).
const EndGrace = 400 * time.Millisecond

// End hangs up the session, waits until its tree is gone or grace passes, then
// kills, reaps and closes it.
func End(p Pty, grace time.Duration) {
	_ = p.Hangup()
	deadline := time.Now().Add(grace)
	for p.TreeAlive() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	_ = p.Kill()
	_, _ = p.Wait()
	_ = p.Close()
}
