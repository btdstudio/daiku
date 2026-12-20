package viewstate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/btdstudio/daiku/internal/text"
)

const (
	// probeDeadline is the most a load waits for its probes, in all. A root
	// that misses it stays held.
	probeDeadline = 500 * time.Millisecond
	// probeLimit is the most probes in flight at once: a full launch, with room to spare.
	probeLimit = openCap + recentsCap + 22
)

// WorkspaceRef is a root with what to show for it. Root is raw and only ever
// passed back to reads. Name and Shown are safe to display.
type WorkspaceRef struct {
	Root        string `json:"root"`
	Name        string `json:"name"`
	Shown       string `json:"shown"`
	IsWorkspace bool   `json:"isWorkspace"`
}

// LoadReply is the state the page may see and a ref for each workspace root
// among the saved roots.
type LoadReply struct {
	State ViewState      `json:"state"`
	Refs  []WorkspaceRef `json:"refs"`
}

// probeFunc answers whether a root is a workspace.
type probeFunc func(root string) WorkspaceRef

// Probe says whether root is a daiku workspace. It only checks that
// <root>/.daiku/settings.json is a regular file: no process, no write.
func Probe(root string) WorkspaceRef {
	st, err := os.Stat(filepath.Join(root, ".daiku", "settings.json"))
	return WorkspaceRef{
		Root:        root,
		Name:        text.Display(fileName(root), text.Document),
		Shown:       text.Display(root, text.Document),
		IsWorkspace: err == nil && st.Mode().IsRegular(),
	}
}

// fileName is the last path element as Rust's Path::file_name sees it: "." and
// empty elements are skipped, and the whole root is used when there is no
// last normal element ("/", "", or a path ending in "..").
func fileName(root string) string {
	rest := filepath.ToSlash(root)
	rest = rest[min(len(filepath.VolumeName(root)), len(rest)):]
	parts := slices.DeleteFunc(strings.Split(rest, "/"), func(p string) bool { return p == "" || p == "." })
	if len(parts) == 0 || parts[len(parts)-1] == ".." {
		return root
	}
	return parts[len(parts)-1]
}

type outcome int

const (
	running outcome = iota
	found           // answered before its deadline
	gone            // missed its deadline, panicked or never started
)

// inFlight is one probe, shared by every load that reaches its root before it ends.
type inFlight struct {
	root string
	end  time.Time // the starting load's deadline: joiners wait no longer
	done chan struct{}

	mu  sync.Mutex
	out outcome
	ref WorkspaceRef
}

// probeSet is the probes in flight, at most one per root. It has its own mutex
// because probe goroutines take it.
type probeSet struct {
	mu    sync.Mutex
	cells []*inFlight
}

func (p *probeSet) len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.cells)
}

func (p *probeSet) remove(c *inFlight) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cells = slices.DeleteFunc(p.cells, func(x *inFlight) bool { return x == c })
}

// settled is the outcome of probing one root within the deadline.
type settled struct {
	ref  WorkspaceRef
	done bool // false: still being probed, or never started
}

// run probes the cell's root. Deferred, it frees the waiters and removes the
// cell, even after a panic. A result after the deadline is recorded as gone.
func (c *inFlight) run(set *probeSet, probe probeFunc) {
	defer func() {
		_ = recover()
		c.mu.Lock()
		if c.out == running {
			c.out = gone
		}
		c.mu.Unlock()
		close(c.done)
		set.remove(c)
	}()
	ref := probe(c.root)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.out == running {
		if time.Now().After(c.end) {
			c.out = gone
		} else {
			c.out, c.ref = found, ref
		}
	}
}

// probeBounded probes each root on its own goroutine and waits for them until
// a deadline. A root already being probed joins that probe and waits only
// until its deadline. A root past the limit in flight isn't probed: it's not
// done, in list order. A late result is thrown away, so a probe can't add
// trust after its deadline. It takes no store lock.
func (s *Store) probeBounded(roots []string) []settled {
	end := time.Now().Add(s.deadline)
	cells := make([]*inFlight, len(roots))
	for i, root := range roots {
		cells[i] = s.startProbe(root, end)
	}
	out := make([]settled, len(roots))
	for i, c := range cells {
		if c == nil {
			continue
		}
		t := time.NewTimer(time.Until(c.end))
		select {
		case <-c.done:
		case <-t.C:
		}
		t.Stop()
		c.mu.Lock()
		if c.out == found {
			out[i] = settled{ref: c.ref, done: true}
		}
		c.mu.Unlock()
	}
	return out
}

// startProbe joins the cell for root, starts one under the limit, or returns nil.
func (s *Store) startProbe(root string, end time.Time) *inFlight {
	set := s.probing
	set.mu.Lock()
	defer set.mu.Unlock()
	for _, c := range set.cells {
		if c.root == root {
			return c
		}
	}
	if len(set.cells) >= s.limit {
		return nil
	}
	c := &inFlight{root: root, end: end, done: make(chan struct{})}
	set.cells = append(set.cells, c)
	go c.run(set, s.probe)
	return c
}

// LoadReply is the state the page may see, and a ref for each workspace root
// among the saved roots (open, then recents, without repeats). The state
// leaves out dropped roots and roots whose probe didn't settle within the
// deadline: those stay held. Probes run with no lock held.
func (s *Store) LoadReply() LoadReply {
	s.mu.Lock()
	roots := dedupe(append(
		slices.Clone(capped(dedupe(s.state.Open), openCap)),
		capped(dedupe(s.state.Recents), recentsCap)...))
	s.mu.Unlock()
	res := s.probeBounded(roots)
	state := s.apply(res)
	refs := []WorkspaceRef{}
	for _, r := range res {
		if r.done && r.ref.IsWorkspace {
			refs = append(refs, r.ref)
		}
	}
	return LoadReply{State: s.visible(state), Refs: refs}
}

// ProbeOne probes one root through the same guard and deadline. A root already
// being probed gets that probe's result. It fails with "still checking ..." if
// the probe misses its deadline or the limit is reached.
func (s *Store) ProbeOne(root string) (WorkspaceRef, error) {
	if r := s.probeBounded([]string{root})[0]; r.done {
		return r.ref, nil
	}
	return WorkspaceRef{}, &stillChecking{text.Display(root, text.Document)}
}

type stillChecking struct{ shown string }

func (e *stillChecking) Error() string { return "still checking " + e.shown }

// apply applies probe results to the stored state. A workspace root is trusted
// if it's open, and no longer held. A root that isn't a workspace is dropped
// from open, recents and held. A pending root stays held. It filters the state
// as it is now, so a root saved since the probe is kept. It returns the full
// state, held roots included.
func (s *Store) apply(res []settled) ViewState {
	s.mu.Lock()
	defer s.mu.Unlock()
	var dropped []string
	for _, r := range res {
		if !r.done {
			continue
		}
		root := r.ref.Root
		s.held = slices.DeleteFunc(s.held, func(h string) bool { return h == root })
		if !r.ref.IsWorkspace {
			dropped = append(dropped, root)
		} else if slices.Contains(s.state.Open, root) && !slices.Contains(s.trusted, root) {
			s.trusted = append(s.trusted, root)
		}
	}
	keep := func(r string) bool { return !slices.Contains(dropped, r) }
	s.state.Open = slices.DeleteFunc(capped(dedupe(s.state.Open), openCap), func(r string) bool { return !keep(r) })
	s.state.Recents = slices.DeleteFunc(capped(dedupe(s.state.Recents), recentsCap), func(r string) bool { return !keep(r) })
	s.state.Selected = firstIfNotOpen(s.state.Selected, s.state.Open)
	return s.state.clone()
}

// visible is state without the held roots, with the selection moved off a held root.
func (s *Store) visible(state ViewState) ViewState {
	s.mu.Lock()
	held := slices.Clone(s.held)
	s.mu.Unlock()
	view := state.clone()
	notHeld := func(r string) bool { return !slices.Contains(held, r) }
	view.Open = slices.DeleteFunc(view.Open, func(r string) bool { return !notHeld(r) })
	view.Recents = slices.DeleteFunc(view.Recents, func(r string) bool { return !notHeld(r) })
	view.Selected = firstIfNotOpen(view.Selected, view.Open)
	return view
}
