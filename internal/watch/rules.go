// Package watch streams what changed in a workspace. This file and plan.go are
// pure rules, ported from the app's watch.rs; watcher.go owns fsnotify.
package watch

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/btdstudio/daiku/internal/core/changed"
	"github.com/btdstudio/daiku/internal/settings"
)

// Event is one line of `daiku watch --json`. Changed is never nil.
type Event struct {
	Changed   []changed.Changed `json:"changed"`
	ReloadAll bool              `json:"reloadAll"`
}

func reloadAll() Event { return Event{Changed: []changed.Changed{}, ReloadAll: true} }

// event is one watcher event, reduced to what the rules need.
type event struct {
	rel        string // slash path relative to the root
	structural bool   // created, removed or renamed
	outside    bool   // the path is not under the root
	root       bool   // the path is the root itself
}

// containers are folders whose own creation, removal or rename can change what
// the views show although Classify names nothing for them.
var containers = []string{"plan", "plan/specs", "build", "build/tickets"}

func isContainer(rel string) bool {
	for _, c := range containers {
		if rel == c {
			return true
		}
	}
	return false
}

// adrDir is the ADR folder the settings name: slash form, "" for the root.
func adrDir(adr string) string {
	if adr == "" {
		adr = settings.DefaultSettings().AdrDir
	}
	adr = path.Clean(filepath.ToSlash(adr))
	if adr == "." {
		return ""
	}
	return adr
}

// adrWatches are the watches an ADR folder needs beyond WatchPaths: none inside
// a room, which is watched whole; otherwise the folder and each folder above it,
// so that creating any of them is seen. dir is as adrDir returns it.
func adrWatches(root string, rooms []changed.WatchPath, dir string) []changed.WatchPath {
	if dir == "" {
		return nil
	}
	parts := strings.Split(dir, "/")
	var above []string
	for i := range parts {
		above = append(above, strings.Join(parts[:i+1], "/"))
	}
	top := filepath.Join(root, filepath.FromSlash(above[0]))
	for _, r := range rooms {
		if r.Path == top {
			return nil
		}
	}
	var out []changed.WatchPath
	for _, p := range above {
		out = append(out, changed.WatchPath{Path: filepath.Join(root, filepath.FromSlash(p))})
	}
	return out
}

// touchesADRs reports whether an event on rel can change the ADRs listed from
// dir: a Markdown file in it, the folder itself, or a folder above it that was
// created, removed or renamed.
func touchesADRs(dir, rel string, structural bool) bool {
	if rel == dir {
		return true
	}
	parent := ""
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		parent = rel[:i]
	}
	base := rel[strings.LastIndexByte(rel, '/')+1:]
	if parent == dir && len(base) > len(".md") && strings.HasSuffix(base, ".md") {
		return true
	}
	return structural && strings.HasPrefix(dir, rel+"/")
}

// key makes Changed comparable (Change is a pointer).
type key struct {
	kind, id, repo, change string
	idea                   int64
	hasChange              bool
}

func keyOf(c changed.Changed) key {
	k := key{kind: c.Kind, id: c.ID, repo: c.Repo, idea: c.Idea}
	if c.Change != nil {
		k.hasChange, k.change = true, *c.Change
	}
	return k
}

// classifyBatch turns one batch into a line, or ok=false when there is nothing
// to say. A failed batch (watcher error, lost events), a root or outside path,
// or a structural change to a container reloads all. Otherwise each path is
// classified, with Adr added for the ADR folder, and deduplicated in first-seen
// order.
func classifyBatch(adr string, evs []event, failed bool) (Event, bool) {
	if failed {
		return reloadAll(), true
	}
	out := []changed.Changed{}
	seen := map[key]bool{}
	for _, e := range evs {
		if e.outside || e.root {
			return reloadAll(), true
		}
		if e.structural && isContainer(e.rel) {
			return reloadAll(), true
		}
		var cs []changed.Changed
		if c, ok := changed.Classify(e.rel); ok {
			cs = append(cs, c)
		}
		if touchesADRs(adr, e.rel, e.structural) {
			cs = append(cs, changed.Changed{Kind: "adr"})
		}
		for _, c := range cs {
			if k := keyOf(c); !seen[k] {
				seen[k] = true
				out = append(out, c)
			}
		}
	}
	if len(out) == 0 {
		return Event{}, false
	}
	return Event{Changed: out}, true
}
