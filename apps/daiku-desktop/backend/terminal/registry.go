package terminal

import (
	"slices"
	"sync"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/ptyx"
)

// Registry holds one session per workspace root.
type Registry struct {
	mu       sync.Mutex // guards sessions
	sessions map[string]*Session
	starting sync.Mutex // held across StartOrAttach, so a root spawns once
	closed   bool       // set by EndAll; guarded by starting
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{sessions: map[string]*Session{}}
}

// Get returns the session for root, or nil.
func (r *Registry) Get(root string) *Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[root]
}

// StartOrAttach starts (or re-attaches to) the session for root and streams
// it to sink. A root that allowed refuses gets ErrNotOpen and spawn is not
// called. Once EndAll has begun it returns ErrClosed for a new start and for
// a re-attach alike, and spawn is not called. A live session is resized and
// attached, and keeps its sid. It returns the session's sid.
func (r *Registry) StartOrAttach(root string, cols, rows uint16, sink Sink,
	allowed func(string) bool, spawn func() (*Session, error)) (uint32, error) {
	if !allowed(root) {
		return 0, ErrNotOpen
	}
	r.starting.Lock()
	defer r.starting.Unlock()
	if r.closed {
		return 0, ErrClosed
	}
	cols, rows = Clamp(cols, 80), Clamp(rows, 24)
	if s := r.Get(root); s != nil && !s.Closed() {
		s.Resize(cols, rows)
		s.attach(sink)
		return s.SID(), nil
	}
	s, err := spawn()
	if err != nil {
		return 0, err
	}
	s.attach(sink)
	r.mu.Lock()
	old := r.sessions[root]
	r.sessions[root] = s
	r.mu.Unlock()
	if old != nil {
		go old.End()
	}
	return s.SID(), nil
}

// Sync ends every session whose root is not in open, or that allowed
// refuses. It never starts one. Each ends on its own goroutine, so Sync
// returns at once.
func (r *Registry) Sync(open []string, allowed func(string) bool) {
	var gone []*Session
	r.mu.Lock()
	for root, s := range r.sessions {
		if !slices.Contains(open, root) || !allowed(root) {
			gone = append(gone, s)
			delete(r.sessions, root)
		}
	}
	r.mu.Unlock()
	for _, s := range gone {
		go s.End()
	}
}

// Detach drops sink from every session that streams to it.
func (r *Registry) Detach(sink Sink) {
	for _, s := range r.all() {
		s.detach(sink)
	}
}

// HideAll hides every session. None dies.
func (r *Registry) HideAll() {
	for _, s := range r.all() {
		s.SetHidden(true)
	}
}

// EndAll ends every session and returns once every tree is gone. All share
// one ptyx.EndGrace. It first waits for any start in flight, which is then
// ended too, and makes every later StartOrAttach return ErrClosed.
func (r *Registry) EndAll() {
	r.starting.Lock()
	r.closed = true
	r.starting.Unlock()
	r.mu.Lock()
	all := make([]*Session, 0, len(r.sessions))
	for root, s := range r.sessions {
		all = append(all, s)
		delete(r.sessions, root)
	}
	r.mu.Unlock()
	ps := make([]ptyx.Pty, len(all))
	for i, s := range all {
		ps[i] = s.beginEnd()
	}
	ptyx.EndAll(ps, ptyx.EndGrace)
	for _, s := range all {
		s.closeUp()
	}
}

// all snapshots the sessions, so no registry lock is held while calling them.
func (r *Registry) all() []*Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*Session, 0, len(r.sessions))
	for _, s := range r.sessions {
		out = append(out, s)
	}
	return out
}
