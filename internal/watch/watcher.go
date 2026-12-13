package watch

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/btdstudio/daiku/internal/core/changed"
	"github.com/btdstudio/daiku/internal/settings"
)

const (
	// Debounce is the quiet time that ends a batch.
	Debounce = 150 * time.Millisecond
	// MaxWait is the longest a batch waits, however steady the stream.
	MaxWait = time.Second
)

// Run watches the workspace at root and calls emit for each line: first a
// reloadAll, then one per debounced batch. It returns nil when stop closes, and
// emit's error if emit fails. After the first line, the gate checks stop
// before each write, so nothing is written once stop closes.
func Run(root string, emit func(Event) error, stop <-chan struct{}) error {
	return run(root, emit, stop, nil)
}

// run is Run with an extra error source, so a test can inject watcher errors.
func run(root string, emit func(Event) error, stop <-chan struct{}, inject <-chan error) error {
	// Event paths come back as given to Add, so resolve the root once: a temp
	// dir under a symlink (macOS /var) would otherwise look "outside".
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	b, err := newBackend()
	if err != nil {
		return err
	}
	defer b.close()

	l := &loop{root: real, b: b, dirs: map[string]bool{}}
	l.rooms = changed.WatchPaths(real)
	l.adr = l.readADR(adrDir(""))
	l.plan = newPlan(append(slices.Clone(l.rooms), adrWatches(real, l.rooms, l.adr)...))
	l.plan.register(exists, l.add)
	g := gate{stop: stop}
	// The first line is written even if stdin is already closed.
	if err := emit(reloadAll()); err != nil {
		return err
	}

	timer := time.NewTimer(time.Hour)
	timer.Stop()
	var first time.Time
	open := false // a batch is waiting for the timer
	arm := func() {
		now := time.Now()
		if !open {
			open, first = true, now
		}
		timer.Reset(max(min(Debounce, first.Add(MaxWait).Sub(now)), 0))
	}
	for {
		select {
		case <-stop:
			return nil
		case ev, ok := <-l.b.events():
			if !ok {
				return nil
			}
			arm()
			l.onEvent(ev)
		case _, ok := <-l.b.errors():
			if !ok {
				return nil
			}
			arm()
			l.failed = true
		case <-inject:
			arm()
			l.failed = true
		case <-timer.C:
			open = false
			if out, ok := l.flush(); ok {
				if err := g.emit(emit, out); err != nil {
					return err
				}
			}
		}
	}
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// gate holds the way out. It checks stop under its lock before each write, so
// a write in progress finishes and none starts once stop is closed.
type gate struct {
	mu   sync.Mutex
	stop <-chan struct{}
}

func (g *gate) emit(f func(Event) error, ev Event) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	select {
	case <-g.stop:
		return nil
	default:
	}
	return f(ev)
}

// loop is the state of one Run.
type loop struct {
	root    string
	b       backend
	rooms   []changed.WatchPath
	plan    *plan
	adr     string          // the ADR folder as last read, slash form
	dirs    map[string]bool // folders given to fsnotify
	pending []event
	failed  bool
}

// readADR reads the ADR folder from the settings. An error keeps cur.
func (l *loop) readADR(cur string) string {
	s, err := settings.LoadSettings(l.root)
	if err != nil {
		return cur
	}
	return adrDir(s.Effective.AdrDir)
}

// rel makes name relative to the root.
func (l *loop) rel(name string) event {
	r, err := filepath.Rel(l.root, name)
	switch {
	case err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)):
		return event{outside: true}
	case r == ".":
		return event{root: true}
	}
	return event{rel: filepath.ToSlash(r)}
}

// watchDir gives one folder to the backend.
func (l *loop) watchDir(dir string) error {
	if err := l.b.add(dir, false); err != nil {
		return err
	}
	l.dirs[dir] = true
	return nil
}

// addTree watches dir and every folder under it, without following links and
// skipping .git. found, when set, is called for each entry under dir.
// A subtree backend already covers the folders under dir (see add), so there
// the walk only reports entries, and only when found is set.
func (l *loop) addTree(dir string, found func(path string)) error {
	subtree := l.b.subtree()
	if subtree && found == nil {
		return nil
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // vanished while walking
			}
			return err
		}
		if d.IsDir() && d.Name() == ".git" && p != dir {
			return filepath.SkipDir
		}
		if p != dir && found != nil {
			found(p)
		}
		if !d.IsDir() || subtree {
			return nil
		}
		if err := l.watchDir(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
}

// add registers one watch path. On a subtree backend a recursive path is one
// watch on the path; otherwise it is one watch per folder.
func (l *loop) add(wp changed.WatchPath) bool {
	if wp.Recursive && l.b.subtree() {
		if l.b.add(wp.Path, true) != nil {
			return false
		}
		l.dirs[wp.Path] = true
		return true
	}
	if !wp.Recursive {
		return l.watchDir(wp.Path) == nil
	}
	return l.addTree(wp.Path, nil) == nil
}

// removeTree drops the watches at and under name. On a subtree backend only
// the room's own watch is recorded, so folders inside a room match nothing.
// Errors are ignored: the system may have dropped them already.
func (l *loop) removeTree(name string) {
	for d := range l.dirs {
		if d == name || strings.HasPrefix(d, name+string(filepath.Separator)) {
			_ = l.b.remove(d)
			delete(l.dirs, d)
		}
	}
}

// underRecursive reports whether name is inside a registered recursive path.
func (l *loop) underRecursive(name string) bool {
	for _, w := range l.plan.registered {
		if w.Recursive && strings.HasPrefix(name, w.Path+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (l *loop) onEvent(ev fsEvent) {
	structural := ev.op&opCreate != 0 || ev.op&opRemove != 0 || ev.op&opRename != 0
	if !structural {
		// Windows reports a write on a folder when an entry in it changes. The
		// entry's own event says what changed, so the folder's adds nothing.
		if fi, err := os.Lstat(ev.name); err == nil && fi.IsDir() {
			return
		}
	}
	e := l.rel(ev.name)
	e.structural = structural
	l.pending = append(l.pending, e)
	// Not for the root: removeTree on it would drop every room's watch, and
	// takeLost never brings them back, so a failed root watch would go silent.
	if (ev.op&opRemove != 0 || ev.op&opRename != 0) && !e.root {
		l.removeTree(ev.name)
	}
	if ev.op&opCreate == 0 || !l.underRecursive(ev.name) {
		return
	}
	if fi, err := os.Lstat(ev.name); err != nil || !fi.IsDir() {
		return
	}
	// A new folder: watch it and what's in it, and report what's already there,
	// as a file written at once was missed by a watch not yet in place.
	err := l.addTree(ev.name, func(p string) {
		c := l.rel(p)
		c.structural = true
		l.pending = append(l.pending, c)
	})
	if err != nil {
		l.failed = true
	}
}

// flush ends a batch: follow the ADR folder and the rooms, then say what to emit.
func (l *loop) flush() (Event, bool) {
	evs, failed := l.pending, l.failed
	l.pending, l.failed = nil, false

	if next := l.readADR(l.adr); next != l.adr {
		for _, w := range l.plan.follow(l.root, l.rooms, l.adr, next) {
			l.removeTree(w.Path)
		}
		l.adr = next
	}
	// A room that is gone, or was removed or renamed and is back, has lost its
	// watch on some platforms: drop it, to be registered afresh.
	moved := map[string]bool{}
	for _, e := range evs {
		if e.structural {
			moved[e.rel] = true
		}
	}
	lost := l.plan.takeLost(func(room string) bool {
		r := l.rel(room)
		return !r.root && (!exists(room) || moved[r.rel])
	})
	for _, w := range lost {
		l.removeTree(w.Path)
	}
	registered := l.plan.register(exists, l.add)
	if registered || len(lost) > 0 {
		return reloadAll(), true
	}
	return classifyBatch(l.adr, evs, failed)
}
