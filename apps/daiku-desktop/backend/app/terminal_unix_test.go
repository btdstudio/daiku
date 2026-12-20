//go:build unix

package app

import (
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/terminal"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
)

func waitText(t *testing.T, c *fakeConn, want string) {
	t.Helper()
	for range 600 {
		if _, s := c.snapshot(); strings.Contains(s, want) {
			return
		}
		sleepMs(10)
	}
	_, s := c.snapshot()
	t.Fatalf("never saw %q, got %q", want, s)
}

// The real login shell runs through TermStart and its output reaches the stream.
func TestTermStartRunsALoginShell(t *testing.T) {
	root := t.TempDir()
	s := viewstate.Isolated()
	s.Allow(root)
	d := NewDesktop(nil, s)
	t.Cleanup(func() { EndTerminals(d) })
	conn := newFakeConn()
	t.Cleanup(conn.close)
	d.streams[7] = conn
	sid, err := d.TermStart(root, 80, 24, 7)
	if err != nil || sid == 0 {
		t.Fatalf("sid %d, %v", sid, err)
	}
	d.TermWrite(root, "echo mark$((1+2))er\n")
	waitText(t, conn, "mark3er")
	d.TermWriteBytes(root, []byte("exit\n"))
}

// A closed connection is detached: later output no longer reaches it.
func TestStreamCloseDetaches(t *testing.T) {
	root := t.TempDir()
	s := viewstate.Isolated()
	s.Allow(root)
	d := NewDesktop(nil, s)
	d.spawn = func(r string, cols, rows uint16, onExit func(*int)) (*terminal.Session, error) {
		spec, err := terminal.LoginShell(r, cols, rows)
		if err != nil {
			return nil, err
		}
		spec.Program, spec.Argv0 = "/bin/sh", "sh"
		spec.Args = []string{"-c", `while read l; do echo "got $l"; done`}
		return terminal.Spawn(spec, onExit)
	}
	t.Cleanup(func() { EndTerminals(d) })
	conn := newFakeConn()
	done := make(chan struct{})
	go func() { d.serveStream(conn); close(done) }()
	waitStream(t, d)
	if _, err := d.TermStart(root, 80, 24, 1); err != nil {
		t.Fatal(err)
	}
	d.TermWrite(root, "one\n")
	waitText(t, conn, "got one")
	conn.close()
	<-done
	d.streamMu.Lock()
	left := len(d.streams)
	d.streamMu.Unlock()
	if left != 0 {
		t.Fatal("stream left in the table")
	}
	before, _ := conn.snapshot()
	d.TermWrite(root, "two\n")
	sleepMs(300)
	if after, text := conn.snapshot(); after != before || strings.Contains(text, "got two") {
		t.Fatalf("output reached a closed connection: %q", text)
	}
}
