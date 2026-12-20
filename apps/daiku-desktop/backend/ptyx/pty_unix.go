//go:build unix

package ptyx

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// unixPty is one shell on a PTY master. The shell is a session leader, so its
// process group id is its pid.
type unixPty struct {
	f    *os.File
	cmd  *exec.Cmd
	done chan struct{} // closed by the reaper once exit and werr are set
	exit Exit
	werr error

	mu     sync.Mutex // guards groups
	groups []int      // process groups recorded by Hangup

	closeOnce sync.Once
	closeErr  error
}

// Start runs s.Program on a new PTY. An empty Program is an error.
func Start(s Spec) (Pty, error) {
	if s.Program == "" {
		return nil, errors.New("ptyx: Spec.Program is required")
	}
	cmd := exec.Command(s.Program, s.Args...)
	cmd.Dir, cmd.Env = s.Dir, s.Env
	if s.Argv0 != "" {
		cmd.Args[0] = s.Argv0
	}
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: s.Cols, Rows: s.Rows})
	if err != nil {
		return nil, err
	}
	p := &unixPty{f: f, cmd: cmd, done: make(chan struct{})}
	go p.reap()
	return p, nil
}

// reap is the only caller of cmd.Wait. It stores the result, then closes done.
func (p *unixPty) reap() {
	err := p.cmd.Wait()
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee):
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			p.exit = Exit{Code: -1, Signaled: true}
		} else {
			p.exit = Exit{Code: ee.ExitCode()}
		}
	case err != nil:
		p.werr = err
	}
	close(p.done)
}

// gone reports, without blocking, whether the shell has been reaped.
func (p *unixPty) gone() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// Read maps EIO, which the master returns once every slave fd is closed, to EOF.
func (p *unixPty) Read(b []byte) (int, error) {
	n, err := p.f.Read(b)
	if errors.Is(err, syscall.EIO) {
		err = io.EOF
	}
	return n, err
}

func (p *unixPty) Write(b []byte) (int, error) { return p.f.Write(b) }

// Close closes the master. It is idempotent.
func (p *unixPty) Close() error {
	p.closeOnce.Do(func() { p.closeErr = p.f.Close() })
	return p.closeErr
}

func (p *unixPty) Pid() int { return p.cmd.Process.Pid }

func (p *unixPty) Resize(cols, rows uint16) error {
	return pty.Setsize(p.f, &pty.Winsize{Cols: cols, Rows: rows})
}

// foreground is the terminal's foreground group (tcgetpgrp), or 0 if unknown.
func (p *unixPty) foreground() int {
	g, err := unix.IoctlGetInt(int(p.f.Fd()), unix.TIOCGPGRP)
	if err != nil || g <= 0 {
		return 0
	}
	return g
}

// Redraw sends SIGWINCH to the foreground group, else to the shell
// (terminal.rs winch).
func (p *unixPty) Redraw() error {
	g := p.foreground()
	if g == 0 {
		if p.gone() {
			return nil // the pid may be reused
		}
		g = p.Pid()
	}
	return signalGroup(g, syscall.SIGWINCH)
}

// Hangup records the shell's group and the foreground group, then sends them
// SIGHUP. After the shell is reaped it does nothing (terminal.rs hangup).
func (p *unixPty) Hangup() error {
	if p.gone() {
		return nil // the pid may be reused
	}
	gs := []int{p.Pid()}
	if g := p.foreground(); g != 0 && g != gs[0] {
		gs = append(gs, g)
	}
	p.mu.Lock()
	p.groups = gs // recorded first, so a concurrent TreeAlive sees them
	p.mu.Unlock()
	var err error
	for _, g := range gs {
		err = errors.Join(err, signalGroup(g, syscall.SIGHUP))
	}
	return err
}

// Kill sends SIGKILL to every live group of the tree. It is idempotent.
func (p *unixPty) Kill() error {
	p.mu.Lock()
	gs := append([]int(nil), p.groups...)
	p.mu.Unlock()
	if len(gs) == 0 {
		if p.gone() {
			return nil // nothing shows a group is still ours
		}
		gs = []int{p.Pid()}
		if g := p.foreground(); g != 0 && g != gs[0] {
			gs = append(gs, g)
		}
	}
	var err error
	for _, g := range gs {
		if groupAlive(g) {
			err = errors.Join(err, signalGroup(g, syscall.SIGKILL))
		}
	}
	return err
}

// TreeAlive reports whether the shell or any recorded group is left.
func (p *unixPty) TreeAlive() bool {
	if !p.gone() {
		return true
	}
	p.mu.Lock()
	gs := append([]int(nil), p.groups...)
	p.mu.Unlock()
	for _, g := range gs {
		if groupAlive(g) {
			return true
		}
	}
	return false
}

// Wait blocks until the shell is reaped. It may be called any number of times.
func (p *unixPty) Wait() (Exit, error) {
	<-p.done
	return p.exit, p.werr
}

// groupAlive reports whether any process is left in g. EPERM counts as alive
// (terminal.rs group_alive).
func groupAlive(g int) bool {
	return syscall.Kill(-g, 0) != syscall.ESRCH
}

// signalGroup signals group g, ignoring a group that is already gone.
func signalGroup(g int, sig syscall.Signal) error {
	if err := syscall.Kill(-g, sig); err != nil && err != syscall.ESRCH {
		return err
	}
	return nil
}
