package app

import (
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/terminal"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
)

func sleepMs(n int) { time.Sleep(time.Duration(n) * time.Millisecond) }

// fakeConn is a stream connection: Send records frames, Receive blocks until
// close, then fails.
type fakeConn struct {
	mu     sync.Mutex
	frames [][]byte
	text   []byte
	gone   chan struct{}
	once   sync.Once
}

func newFakeConn() *fakeConn { return &fakeConn{gone: make(chan struct{})} }

func (c *fakeConn) Send(f []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.frames = append(c.frames, append([]byte(nil), f...))
	if len(f) > 4 {
		c.text = append(c.text, f[4:]...)
	}
	return nil
}

func (c *fakeConn) Receive() ([]byte, error) {
	<-c.gone
	return nil, errors.New("closed")
}

func (c *fakeConn) close() { c.once.Do(func() { close(c.gone) }) }

func (c *fakeConn) snapshot() (int, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.frames), string(c.text)
}

// Every method refuses a root that is not open, and nothing starts.
func TestTermMethodsRefuseARootNotOpen(t *testing.T) {
	for name, store := range map[string]Store{"closed": viewstate.Isolated(), "nil": nil} {
		t.Run(name, func(t *testing.T) {
			var spawns atomic.Int32
			d := NewDesktop(nil, store)
			d.spawn = func(string, uint16, uint16, func(*int)) (*terminal.Session, error) {
				spawns.Add(1)
				return nil, errors.New("must not spawn")
			}
			conn := newFakeConn()
			defer conn.close()
			go d.serveStream(conn)
			waitStream(t, d)
			if _, err := d.TermStart("/r", 80, 24, 1); !errors.Is(err, terminal.ErrNotOpen) ||
				err.Error() != "not an open workspace" {
				t.Fatalf("TermStart: %v", err)
			}
			d.TermWrite("/r", "x")
			d.TermWriteBytes("/r", []byte("x"))
			d.TermResize("/r", 10, 10)
			d.TermAck("/r", 5)
			d.TermSetHidden("/r", true)
			d.SyncSessions([]string{"/r"})
			if spawns.Load() != 0 || d.terms.Get("/r") != nil {
				t.Fatal("a refused root started something")
			}
		})
	}
}

// waitStream waits until one connection is in the table.
func waitStream(t *testing.T, d *Desktop) {
	t.Helper()
	for range 500 {
		d.streamMu.Lock()
		n := len(d.streams)
		d.streamMu.Unlock()
		if n > 0 {
			return
		}
		sleepMs(10)
	}
	t.Fatal("stream never registered")
}

// An open root with an unknown stream id errors and starts nothing.
func TestTermStartUnknownStream(t *testing.T) {
	s := viewstate.Isolated()
	s.Allow("/r")
	var spawns atomic.Int32
	d := NewDesktop(nil, s)
	d.spawn = func(string, uint16, uint16, func(*int)) (*terminal.Session, error) {
		spawns.Add(1)
		return nil, errors.New("must not spawn")
	}
	_, err := d.TermStart("/r", 80, 24, 99)
	if err == nil || err.Error() != "unknown terminal stream" {
		t.Fatalf("got %v", err)
	}
	if spawns.Load() != 0 || d.terms.Get("/r") != nil {
		t.Fatal("started something")
	}
}

// After EndTerminals, TermStart for an open root with a registered stream
// returns ErrClosed and never spawns.
func TestTermStartAfterEndTerminals(t *testing.T) {
	s := viewstate.Isolated()
	s.Allow("/r")
	var spawns atomic.Int32
	d := NewDesktop(nil, s)
	d.spawn = func(string, uint16, uint16, func(*int)) (*terminal.Session, error) {
		spawns.Add(1)
		return nil, errors.New("must not spawn")
	}
	conn := newFakeConn()
	defer conn.close()
	go d.serveStream(conn)
	waitStream(t, d)
	d.streamMu.Lock()
	var id uint32
	for k := range d.streams {
		id = uint32(k)
	}
	d.streamMu.Unlock()
	EndTerminals(d)
	if _, err := d.TermStart("/r", 80, 24, id); !errors.Is(err, terminal.ErrClosed) {
		t.Fatalf("got %v, want ErrClosed", err)
	}
	if spawns.Load() != 0 {
		t.Fatal("spawned after EndTerminals")
	}
}

// The handler sends the hello first, and unregisters on close.
func TestStreamHelloAndUnregister(t *testing.T) {
	d := NewDesktop(nil, viewstate.Isolated())
	conn := newFakeConn()
	done := make(chan struct{})
	go func() { d.serveStream(conn); close(done) }()
	waitStream(t, d)
	conn.close()
	<-done
	if n, _ := conn.snapshot(); n != 1 || string(conn.frames[0]) != string(terminal.Hello(1)) {
		t.Fatalf("frames %q", conn.frames)
	}
	d.streamMu.Lock()
	defer d.streamMu.Unlock()
	if len(d.streams) != 0 {
		t.Fatal("stream left in the table")
	}
}

// The exit event carries the root and the code, null when killed.
func TestTerminalExitPayload(t *testing.T) {
	three := 3
	for _, c := range []struct {
		code *int
		want string
	}{
		{&three, `{"root":"/r","code":3}`},
		{nil, `{"root":"/r","code":null}`},
	} {
		b, err := json.Marshal(ExitPayload{Root: "/r", Code: c.code})
		if err != nil || string(b) != c.want {
			t.Fatalf("got %s, %v", b, err)
		}
	}
	d := NewDesktop(nil, nil)
	d.exited("/r", nil) // a nil emitter emits nothing
	var name string
	var got []any
	SetEmitter(d, func(n string, data ...any) bool { name, got = n, data; return true })
	d.exited("/r", &three)
	p, ok := got[0].(ExitPayload)
	if name != "terminal-exit" || len(got) != 1 || !ok || p.Root != "/r" || *p.Code != 3 {
		t.Fatalf("%q %v", name, got)
	}
}
