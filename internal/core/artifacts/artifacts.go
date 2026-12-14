// Package artifacts lists a change's files by phase and reads workspace files
// with a size cap. The phase to file mapping is daiku's own knowledge of the
// rooms' naming. Nothing here writes, and the mapping never reads a file's
// contents.
package artifacts

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/viewrules"
	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/state"
)

const (
	// otherCap is the most other files one change lists.
	otherCap = 1000
	// entryBudget is the most directory entries read for one change, skipped
	// ones included.
	entryBudget = 10_000
)

// pattern is where a phase's files are: one file, the files of a folder with an
// extension (not recursive, minus except), or the change's sources.
type pattern struct {
	exact   string
	dir     string
	ext     string
	except  []string
	sources bool
}

type phaseMap []struct {
	phase    string
	patterns []pattern
}

func exact(rel string) []pattern { return []pattern{{exact: rel}} }

func dirOf(dir string, except ...string) []pattern {
	return []pattern{{dir: dir, ext: ".md", except: except}}
}

func planMap(name string) phaseMap {
	return phaseMap{
		{"intake", []pattern{{sources: true}}},
		{"research", dirOf("plan/01_research/" + name)},
		{"explore", dirOf("plan/02_explore/"+name, "synthesis.md")},
		{"synthesis", exact("plan/02_explore/" + name + "/synthesis.md")},
		{"spec", exact("plan/specs/" + name + "/functional-spec.md")},
		{"architecture", exact("plan/specs/" + name + "/architecture.md")},
		{"breakdown", dirOf("plan/specs/" + name + "/tickets")},
		{"publish", nil},
	}
}

func buildMap(d string) phaseMap {
	return phaseMap{
		{"ticket", []pattern{{sources: true}}},
		{"requirements", exact(d + "/requirements.md")},
		{"design", exact(d + "/design.md")},
		{"tasks", exact(d + "/tasks.json")},
		{"implement", nil},
		{"test", exact(d + "/test-results.md")},
		{"review", exact(d + "/code-review.md")},
		{"security", exact(d + "/security-review.md")},
		{"ship", nil},
	}
}

// confine is rel cleaned, when it is a regular file under root that is local and
// has no symlink below the root. Otherwise ok is false, as for a missing file.
func confine(root, rel string) (string, bool) {
	rel = path.Clean(filepath.ToSlash(rel))
	if !filepath.IsLocal(filepath.FromSlash(rel)) || workspace.ThroughSymlink(root, rel) != "" {
		return "", false
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return rel, true
}

// gather is the confined files one pattern names, unsorted.
func gather(root string, c state.State, p pattern) []string {
	var out []string
	switch {
	case p.exact != "":
		if rel, ok := confine(root, p.exact); ok {
			out = append(out, rel)
		}
	case p.sources:
		for _, s := range c.Sources {
			if rel, ok := confine(root, s); ok {
				out = append(out, rel)
			}
		}
	default:
		if workspace.ThroughSymlink(root, p.dir) != "" {
			return nil
		}
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(p.dir)))
		if err != nil {
			return nil
		}
		for _, e := range entries {
			n := e.Name()
			if !utf8.ValidString(n) || !strings.HasSuffix(n, p.ext) || contains(p.except, n) {
				continue
			}
			if rel, ok := confine(root, p.dir+"/"+n); ok {
				out = append(out, rel)
			}
		}
	}
	return out
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// otherRoots are the folders whose files can be other files.
func otherRoots(c state.State, buildDir string) []string {
	if buildDir != "" {
		return []string{buildDir}
	}
	var out []string
	for _, r := range []string{"plan/01_research", "plan/02_explore", "plan/specs"} {
		out = append(out, r+"/"+c.Name)
	}
	return out
}

// walk is a bounded, deterministic walk for files no phase claims.
type walk struct {
	cap, budget int
	found       []string
	stopped     bool
}

// dir walks rel (under root) depth-first, names sorted bytewise. Symlinks,
// dot-entries and non-UTF-8 names are skipped, and never followed.
func (w *walk) dir(root, rel string, claimed map[string]bool) {
	if workspace.ThroughSymlink(root, rel) != "" {
		return
	}
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil && len(entries) == 0 {
		return
	}
	var names []string
	for _, e := range entries {
		if w.budget == 0 {
			w.stopped = true
			break
		}
		w.budget--
		if n := e.Name(); utf8.ValidString(n) && !strings.HasPrefix(n, ".") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		if w.stopped {
			return
		}
		child := rel + "/" + n
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(child)))
		if err != nil {
			continue
		}
		switch {
		case info.IsDir():
			w.dir(root, child, claimed)
		case info.Mode().IsRegular():
			p, ok := confine(root, child)
			if !ok || claimed[p] {
				continue
			}
			if len(w.found) >= w.cap {
				w.stopped = true
				return
			}
			w.found = append(w.found, p)
		}
	}
}

func capWarning(change string, n int) outcome.Warning {
	return outcome.Warning{Message: fmt.Sprintf("%s: too many files to list; showing the first %d other files", change, n)}
}

// List is a change's existing files by phase. An unknown change is UnknownChange;
// a phase with no files contributes nothing. It reads no file's contents and
// writes nothing, whatever the change's gates say.
func List(root string, _ env.Env, change string) (views.ArtifactList, []outcome.Warning, error) {
	c, err := state.FindChange(root, change)
	if err != nil {
		return views.ArtifactList{}, nil, err
	}
	buildDir := ""
	pm := planMap(c.Name)
	if c.Loop == state.BuildLoop {
		buildDir, err = state.ChangeRel(c)
		if err != nil {
			return views.ArtifactList{}, nil, err
		}
		pm = buildMap(buildDir)
	}
	machine := state.MachineFor(c.Loop)
	list := views.ArtifactList{
		Change:    views.NewChange(c),
		Phases:    []string{},
		Artifacts: []views.Artifact{},
		Other:     []string{},
		Strip:     []views.PhaseStep{},
	}
	claimed := map[string]bool{}
	for _, ph := range machine.Phases {
		list.Phases = append(list.Phases, ph.Name)
		var paths []string
		for _, m := range pm {
			if m.phase != ph.Name {
				continue
			}
			for _, p := range m.patterns {
				paths = append(paths, gather(root, c, p)...)
			}
		}
		sort.Strings(paths)
		for i, p := range paths {
			if i > 0 && paths[i-1] == p {
				continue
			}
			list.Artifacts = append(list.Artifacts, views.Artifact{Phase: ph.Name, Path: p})
			claimed[p] = true
		}
	}
	w := &walk{cap: otherCap, budget: entryBudget}
	for _, r := range otherRoots(c, buildDir) {
		w.dir(root, r, claimed)
	}
	sort.Strings(w.found)
	list.Other = append(list.Other, w.found...)
	list.Strip = viewrules.Strip(list)
	var warns []outcome.Warning
	if w.stopped {
		warns = append(warns, capWarning(c.Name, len(w.found)))
	}
	return list, warns, nil
}

// Capped is the result of a capped read: the bytes, or the size of a file over
// the cap, or a file within it that is not UTF-8 text.
type Capped struct {
	Text     []byte
	TooLarge bool
	// NotText is true for a file within the cap whose bytes aren't valid UTF-8.
	// Text is nil and Size is the bytes read.
	NotText bool
	// Size is the file's length when opened, or cap+1 if it grew past the cap
	// while being read.
	Size int64
}

// readBounded reads r (a file of length n) unless n is over the cap, in which
// case it reads nothing. Otherwise at most cap+1 bytes are read, so a file that
// grew past the cap is still bounded.
func readBounded(r io.Reader, n, limit int64) (Capped, error) {
	if n > limit {
		return Capped{TooLarge: true, Size: n}, nil
	}
	buf, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return Capped{}, err
	}
	if int64(len(buf)) > limit {
		return Capped{TooLarge: true, Size: max(n, limit+1)}, nil
	}
	if !utf8.Valid(buf) {
		return Capped{NotText: true, Size: int64(len(buf))}, nil
	}
	return Capped{Text: buf}, nil
}

// ReadTextCapped reads the workspace file rel. A file within the cap whose bytes
// aren't valid UTF-8 is reported as NotText, with no text. "\" is read as "/".
// A path that is absolute, empty, climbs out with ".." or has a "." or ".."
// part is ReadOutside; a symlink anywhere below the root is
// ReadThroughSymlink; a missing or unreadable file is CannotRead. A file over
// limit is TooLarge. The file is opened once, and at most limit+1 bytes are read.
func ReadTextCapped(root, rel string, limit int64) (Capped, error) {
	rel = strings.ReplaceAll(rel, `\`, "/")
	if !filepath.IsLocal(filepath.FromSlash(rel)) || path.Clean(rel) != rel || rel == "." {
		return Capped{}, errs.New("ReadOutside", fmt.Sprintf("daiku: won't read %s: it's outside the workspace", rel))
	}
	if link := workspace.ThroughSymlink(root, rel); link != "" {
		return Capped{}, errs.New("ReadThroughSymlink", fmt.Sprintf("daiku: won't read %s: %s is a symlink, which could lead outside the workspace", rel, filepath.ToSlash(link)))
	}
	fail := func(err error) (Capped, error) {
		return Capped{}, errs.WrapMsg("CannotRead", fmt.Sprintf("daiku: cannot read %s: %v", rel, err), err)
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	fi, err := os.Lstat(full)
	if err != nil {
		return fail(err)
	}
	if !fi.Mode().IsRegular() {
		return fail(errors.New("not a regular file"))
	}
	f, err := os.Open(full)
	if err != nil {
		return fail(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fail(err)
	}
	var n int64
	if info.Mode().IsRegular() {
		n = info.Size()
	}
	c, err := readBounded(f, n, limit)
	if err != nil {
		return fail(err)
	}
	return c, nil
}
