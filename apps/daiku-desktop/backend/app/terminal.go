package app

import (
	"errors"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/terminal"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// ExitPayload is the "terminal-exit" event: a root's shell ended. Code is
// null when it was killed.
type ExitPayload struct {
	Root string `json:"root"`
	Code *int   `json:"code"`
}

// loginSpawn starts the login shell for root.
func loginSpawn(root string, cols, rows uint16, onExit func(*int)) (*terminal.Session, error) {
	spec, err := terminal.LoginShell(root, cols, rows)
	if err != nil {
		return nil, err
	}
	return terminal.Spawn(spec, onExit)
}

// allows reports whether root is an open workspace. A nil store refuses all.
func (d *Desktop) allows(root string) bool {
	return d.store != nil && d.store.Allows(root)
}

// session returns root's session, or nil when root is refused or has none.
func (d *Desktop) session(root string) *terminal.Session {
	if !d.allows(root) {
		return nil
	}
	return d.terms.Get(root)
}

// TermStart starts or re-attaches root's shell, streaming to the connection
// that announced stream. It returns the session id.
func (d *Desktop) TermStart(root string, cols, rows uint16, stream uint32) (uint32, error) {
	if !d.allows(root) {
		return 0, terminal.ErrNotOpen
	}
	d.streamMu.Lock()
	sink, ok := d.streams[stream]
	d.streamMu.Unlock()
	if !ok {
		return 0, errors.New("unknown terminal stream")
	}
	return d.terms.StartOrAttach(root, cols, rows, sink, d.allows, func() (*terminal.Session, error) {
		return d.spawn(root, cols, rows, func(code *int) {
			d.exited(root, code)
		})
	})
}

// exited reports a shell's end to the page.
func (d *Desktop) exited(root string, code *int) {
	if d.emit != nil {
		d.emit("terminal-exit", ExitPayload{Root: root, Code: code})
	}
}

// TermWrite sends typed text to root's shell.
func (d *Desktop) TermWrite(root, data string) {
	if s := d.session(root); s != nil {
		s.Write([]byte(data))
	}
}

// TermWriteBytes sends raw bytes (a paste) to root's shell.
func (d *Desktop) TermWriteBytes(root string, data []byte) {
	if s := d.session(root); s != nil {
		s.Write(data)
	}
}

// TermResize resizes root's terminal.
func (d *Desktop) TermResize(root string, cols, rows uint16) {
	if s := d.session(root); s != nil {
		s.Resize(cols, rows)
	}
}

// TermAck credits bytes the page has written to its terminal.
func (d *Desktop) TermAck(root string, bytes int) {
	if s := d.session(root); s != nil {
		s.Ack(bytes)
	}
}

// TermSetHidden hides or shows root's terminal.
func (d *Desktop) TermSetHidden(root string, hidden bool) {
	if s := d.session(root); s != nil {
		s.SetHidden(hidden)
	}
}

// SyncSessions ends every session whose root is not in open.
func (d *Desktop) SyncSessions(open []string) {
	d.terms.Sync(open, d.allows)
}

// streamConn is the part of *application.StreamConn the handler uses.
type streamConn interface {
	Send(data []byte) error
	Receive() ([]byte, error)
}

// serveStream registers conn, announces its id, discards inbound frames
// until Receive fails, then unregisters and detaches it.
func (d *Desktop) serveStream(conn streamConn) {
	d.streamMu.Lock()
	d.streamNext++
	id := d.streamNext
	d.streams[id] = conn
	d.streamMu.Unlock()
	defer func() {
		d.streamMu.Lock()
		delete(d.streams, id)
		d.streamMu.Unlock()
		d.terms.Detach(conn)
	}()
	if conn.Send(terminal.Hello(id)) != nil {
		return
	}
	for {
		if _, err := conn.Receive(); err != nil {
			return
		}
	}
}

// TerminalStream is the Wails stream handler for terminal output.
func TerminalStream(d *Desktop) application.StreamHandler {
	return func(c *application.StreamConn) { d.serveStream(c) }
}

// SetEmitter sets how "terminal-exit" reaches the page. Nil emits nothing.
func SetEmitter(d *Desktop, emit func(name string, data ...any) bool) { d.emit = emit }

// HideTerminals hides every session. None dies.
func HideTerminals(d *Desktop) { d.terms.HideAll() }

// EndTerminals ends every session and returns once each tree is gone.
func EndTerminals(d *Desktop) { d.terms.EndAll() }
