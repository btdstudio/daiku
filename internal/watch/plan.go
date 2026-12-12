package watch

import (
	"slices"

	"github.com/btdstudio/daiku/internal/core/changed"
)

// plan tracks which watch paths are registered and which are still wanted: their
// folders don't exist, vanished, or couldn't be watched. It never creates one.
type plan struct {
	missing    []changed.WatchPath
	registered []changed.WatchPath
	// failed holds the missing paths whose last registration failed, so a
	// repeated failure isn't reported again.
	failed map[string]bool
}

func newPlan(w []changed.WatchPath) *plan {
	return &plan{missing: slices.Clone(w), failed: map[string]bool{}}
}

// register tries every missing path that exists, one at a time, so one failure
// doesn't hold back the rest. A failed path stays missing. It reports whether
// the views may now be stale: a path was registered (changes made before then
// went unseen) or failed for the first time.
func (p *plan) register(exists func(string) bool, add func(changed.WatchPath) bool) bool {
	stale := false
	missing := p.missing
	p.missing = nil
	for _, w := range missing {
		switch {
		case !exists(w.Path):
			delete(p.failed, w.Path)
			p.missing = append(p.missing, w)
		case add(w):
			delete(p.failed, w.Path)
			p.registered = append(p.registered, w)
			stale = true
		default:
			if !p.failed[w.Path] {
				p.failed[w.Path] = true
				stale = true
			}
			p.missing = append(p.missing, w)
		}
	}
	return stale
}

// replace stops wanting old and wants new instead. It returns the registered
// paths that are no longer wanted.
func (p *plan) replace(old, new []changed.WatchPath) []changed.WatchPath {
	dropped := func(w changed.WatchPath) bool { return slices.Contains(old, w) && !slices.Contains(new, w) }
	p.missing = slices.DeleteFunc(p.missing, dropped)
	for _, w := range old {
		if dropped(w) {
			delete(p.failed, w.Path)
		}
	}
	var gone, kept []changed.WatchPath
	for _, w := range p.registered {
		if dropped(w) {
			gone = append(gone, w)
		} else {
			kept = append(kept, w)
		}
	}
	p.registered = kept
	for _, w := range new {
		if !slices.Contains(old, w) {
			p.missing = append(p.missing, w)
		}
	}
	return gone
}

// takeLost moves the registered paths lost accepts back to missing and returns
// them.
func (p *plan) takeLost(lost func(string) bool) []changed.WatchPath {
	var gone, kept []changed.WatchPath
	for _, w := range p.registered {
		if lost(w.Path) {
			gone = append(gone, w)
		} else {
			kept = append(kept, w)
		}
	}
	p.registered = kept
	p.missing = append(p.missing, gone...)
	return gone
}

// follow moves the ADR watches from the folder from to the folder to and
// returns the registered watches to drop.
func (p *plan) follow(root string, rooms []changed.WatchPath, from, to string) []changed.WatchPath {
	return p.replace(adrWatches(root, rooms, from), adrWatches(root, rooms, to))
}
