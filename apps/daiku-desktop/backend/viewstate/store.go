package viewstate

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const (
	openCap    = 32
	recentsCap = 10
	file       = "view-state.json"
	appDir     = "com.btdstudio.daiku"
)

// Store holds the view state and the sets that say which roots reads may use:
//   - held: saved at load and not yet checked. Never allowed.
//   - trusted: open roots a load probe found to be workspaces.
//   - allowed: roots the person picked this session.
//
// One mutex guards all of it (design D10).
type Store struct {
	mu      sync.Mutex
	path    string // "" for an isolated store: nothing is read or written
	state   ViewState
	allowed []string
	trusted []string
	held    []string
	logf    func(format string, args ...any)

	probing  *probeSet // probes in flight, with its own mutex (design D9)
	deadline time.Duration
	limit    int
	probe    probeFunc
}

// newStore sets the probe defaults.
func newStore(path string, state ViewState, held []string) *Store {
	return &Store{
		path: path, state: state, held: held, logf: log.Printf,
		probing: &probeSet{}, deadline: probeDeadline, limit: probeLimit, probe: Probe,
	}
}

// Dir is the app config dir: the OS user config dir plus com.btdstudio.daiku,
// as Tauri's app_config_dir.
func Dir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, appDir), nil
}

// Isolated is an in-memory store that never reads or writes a file.
func Isolated() *Store {
	return newStore("", Default(), nil)
}

// Load reads <dir>/view-state.json. A missing, unreadable or unparseable file
// gives the defaults and is left as it is. It never writes and never probes.
// Every saved root starts held.
func Load(dir string) *Store {
	path := filepath.Join(dir, file)
	state := Default()
	if b, err := os.ReadFile(path); err == nil {
		var v ViewState
		if v.UnmarshalJSON(b) == nil {
			state = v
		}
	}
	state.Open = capped(dedupe(state.Open), openCap)
	state.Recents = capped(dedupe(state.Recents), recentsCap)
	state.Selected = firstIfNotOpen(state.Selected, state.Open)
	held := dedupe(append(slices.Clone(state.Open), state.Recents...))
	return newStore(path, state, held)
}

// dedupe drops repeats and keeps first-seen order. It never returns nil.
func dedupe(roots []string) []string {
	seen := make([]string, 0, len(roots))
	for _, r := range roots {
		if !slices.Contains(seen, r) {
			seen = append(seen, r)
		}
	}
	return seen
}

func capped(roots []string, n int) []string {
	if len(roots) > n {
		return roots[:n]
	}
	return roots
}

// firstIfNotOpen keeps sel when it is in open, else the first open root, else nil.
func firstIfNotOpen(sel *string, open []string) *string {
	if sel != nil && slices.Contains(open, *sel) {
		return sel
	}
	if len(open) > 0 {
		s := open[0]
		return &s
	}
	return nil
}

// Allow records a root the person opened this session, so reads accept it
// before the next save lands. It is no longer held.
func (s *Store) Allow(root string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held = slices.DeleteFunc(s.held, func(r string) bool { return r == root })
	if !slices.Contains(s.allowed, root) {
		s.allowed = append(s.allowed, root)
	}
}

// Allows says whether a read may use the workspace at root: it was opened this
// session, or it was checked at load and is still open. A held root never is.
func (s *Store) Allows(root string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Contains(s.allowed, root) {
		return true
	}
	return slices.Contains(s.trusted, root) && slices.Contains(s.state.Open, root)
}

// Current is a copy of the state, held roots included.
func (s *Store) Current() ViewState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.clone()
}

// ok says whether a root may be saved as open. The caller holds the lock.
func (s *Store) ok(r string) bool {
	return slices.Contains(s.allowed, r) || slices.Contains(s.trusted, r)
}

// Save replaces everything but the stored window size, then writes. The page
// can't add trust: its open roots are kept only if allowed or trusted. Held
// roots are put back, so an unchecked root isn't lost.
func (s *Store) Save(v ViewState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v = v.clone()
	var pageOpen []string
	for _, r := range dedupe(v.Open) {
		if s.ok(r) {
			pageOpen = append(pageOpen, r)
		}
	}
	open := mergeHeld(s.state.Open, s.held, pageOpen, openCap)
	recents := mergeHeld(s.state.Recents, s.held, dedupe(v.Recents), recentsCap)
	var selected *string
	if v.Selected != nil && slices.Contains(open, *v.Selected) && s.ok(*v.Selected) {
		selected = v.Selected
	} else if i := slices.IndexFunc(open, s.ok); i >= 0 {
		r := open[i]
		selected = &r
	}
	v.Open, v.Recents, v.Selected, v.Window = open, recents, selected, s.state.Window
	s.state = v
	s.write(s.state)
}

// SetWindow updates the window size in memory only.
func (s *Store) SetWindow(sz Size) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Window = &sz
}

// Flush writes the current state.
func (s *Store) Flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.write(s.state)
}

// write is atomic: a temp file beside the target, then a rename. A failure is
// logged and ignored, since view state is a convenience. An isolated store
// writes nothing. The caller holds the lock.
func (s *Store) write(v ViewState) {
	if s.path == "" {
		return
	}
	if err := s.tryWrite(v); err != nil {
		s.logf("daiku-desktop: couldn't write %s: %v", s.path, err)
	}
}

func (s *Store) tryWrite(v ViewState) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := encode(v, "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, file+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

type slot struct {
	root string
	held bool
}

// mergeHeld merges the page's kept roots with the stored list. Held roots keep
// their stored slots, the page's roots fill the other slots in the page's
// order, then the rest follow. Over cap, page roots are cut from the end first,
// so a held root is never dropped for a page root.
func mergeHeld(stored, held, kept []string, cap int) []string {
	var page []string
	for _, r := range kept {
		if !slices.Contains(held, r) {
			page = append(page, r)
		}
	}
	var out []slot
	has := func(r string) bool { return slices.ContainsFunc(out, func(s slot) bool { return s.root == r }) }
	for _, r := range stored {
		if slices.Contains(held, r) {
			if !has(r) {
				out = append(out, slot{r, true})
			}
		} else if len(page) > 0 {
			out = append(out, slot{page[0], false})
			page = page[1:]
		}
	}
	for _, p := range page {
		out = append(out, slot{p, false})
	}
	for len(out) > cap {
		i := -1
		for j := len(out) - 1; j >= 0; j-- {
			if !out[j].held {
				i = j
				break
			}
		}
		if i < 0 {
			out = out[:cap]
			break
		}
		out = slices.Delete(out, i, i+1)
	}
	roots := make([]string, 0, len(out))
	for _, s := range out {
		roots = append(roots, s.root)
	}
	return roots
}
