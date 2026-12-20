// Package watchers runs one supervised watch.Run per open workspace root and
// hands each event to a sink. Nothing here writes under a workspace.
package watchers

import (
	"sync"
	"time"

	"github.com/btdstudio/daiku/internal/jsonout"
	"github.com/btdstudio/daiku/internal/watch"
)

const (
	firstBackoff = time.Second
	maxBackoff   = 30 * time.Second
	resetAfter   = 60 * time.Second
	stopGrace    = time.Second
)

// Payload is the workspace-changed event: the root and the watch event,
// flattened into {root, changed, reloadAll}.
type Payload struct {
	Root string `json:"root"`
	watch.Event
}

// Sink receives each event. It is called under the root's gate lock.
type Sink func(Payload)

// payload escapes the event as `daiku watch --escape` does. The root stays raw.
func payload(root string, ev watch.Event) Payload {
	e := jsonout.Escaped(ev).(watch.Event)
	e.Changed = nonNil(e.Changed)
	return Payload{Root: root, Event: e}
}

// nonNil turns a nil slice into an empty one, so it marshals as [].
func nonNil[S ~[]E, E any](s S) S {
	if s == nil {
		return S{}
	}
	return s
}

// gate lets a worker's events through until it is shut. It holds its lock
// across the sink call, so nothing is emitted once close has returned.
type gate struct {
	mu   sync.Mutex
	shut bool
	sink Sink
}

func (g *gate) emit(p Payload) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.shut {
		g.sink(p)
	}
}

func (g *gate) close() {
	g.mu.Lock()
	g.shut = true
	g.mu.Unlock()
}

// worker is one root's supervisor.
type worker struct {
	gate *gate
	stop chan struct{}
}

func (w *worker) end() {
	w.gate.close()
	close(w.stop)
}

// Registry holds one worker per open root.
type Registry struct {
	mu      sync.Mutex
	workers map[string]*worker
	sink    Sink
	run     func(string, func(watch.Event) error, <-chan struct{}) error
	after   func(time.Duration) <-chan time.Time
	now     func() time.Time
	wg      sync.WaitGroup
}

// New makes a registry that sends every event to sink.
func New(sink Sink) *Registry {
	return &Registry{
		workers: map[string]*worker{},
		sink:    sink,
		run:     watch.Run,
		after:   time.After,
		now:     time.Now,
	}
}

// Sync makes the running workers match roots, the complete wanted set. Roots
// already running are left alone. It never waits: once it returns, no removed
// root emits again.
func (r *Registry) Sync(roots []string) {
	want := make(map[string]bool, len(roots))
	for _, root := range roots {
		want[root] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for root, w := range r.workers {
		if !want[root] {
			w.end()
			delete(r.workers, root)
		}
	}
	for root := range want {
		if _, ok := r.workers[root]; ok {
			continue
		}
		w := &worker{gate: &gate{sink: r.sink}, stop: make(chan struct{})}
		r.workers[root] = w
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			r.supervise(root, w)
		}()
	}
}

// StopAll ends every worker, then waits for them for at most one second.
func (r *Registry) StopAll() {
	r.mu.Lock()
	for root, w := range r.workers {
		w.end()
		delete(r.workers, root)
	}
	r.mu.Unlock()
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(stopGrace):
	}
}

func stopped(stop <-chan struct{}) bool {
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

// supervise runs watch.Run for root until stop closes. A run that returns
// restarts after a backoff that doubles up to 30 s and resets after a run of
// 60 s that emitted. A run that fails before its first event sends one extra
// reloadAll per streak of failures.
func (r *Registry) supervise(root string, w *worker) {
	backoff := firstBackoff
	failing := false
	for {
		if stopped(w.stop) {
			return
		}
		wrote := false
		started := r.now()
		_ = r.run(root, func(ev watch.Event) error {
			wrote = true
			w.gate.emit(payload(root, ev))
			return nil
		}, w.stop)
		if stopped(w.stop) {
			return
		}
		if !wrote {
			if !failing {
				w.gate.emit(payload(root, watch.Event{ReloadAll: true}))
				failing = true
			}
		} else {
			failing = false
			if r.now().Sub(started) >= resetAfter {
				backoff = firstBackoff
			}
		}
		select {
		case <-r.after(backoff):
		case <-w.stop:
			return
		}
		backoff = min(backoff*2, maxBackoff)
	}
}
