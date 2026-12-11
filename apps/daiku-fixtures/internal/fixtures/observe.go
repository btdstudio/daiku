package fixtures

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// Observation is what a run produced, normalised by RunCase.
type Observation struct {
	// Stdout and Stderr are as the binary wrote them: bytes, valid UTF-8 or not.
	Stdout []byte
	Stderr []byte
	Exit   int
	// Manifest is every path in the workspace, sorted: "d path", "f path" or
	// "l path -> target", with forward slashes. .git/ is left out.
	Manifest []string
	// Files is each file's content, by its manifest path.
	Files map[string][]byte
	// Changes is what the run changed in the workspace, compared with its starting
	// files: "+ <entry>" added, "- <entry>" removed, "~ <entry>" a file whose content
	// or a link whose target changed. Sorted by path; a removal comes before an
	// addition at the same path. This, not the whole tree, is what [expect] records.
	Changes []string
	// GitLog is, for git cases, git log --reverse --name-status --format=%s after the
	// base; nil otherwise.
	GitLog *string
	// Commits is every commit id in the workspace repo, used to normalise.
	Commits []string
}

// StdoutText is stdout as text, lossily, for messages and tests.
func (o Observation) StdoutText() string { return lossy(o.Stdout) }

// StderrText is stderr as text, lossily, for messages and tests.
func (o Observation) StderrText() string { return lossy(o.Stderr) }

// snapshot is the workspace as it was just before the binary ran.
type snapshot struct {
	manifest []string
	files    map[string][]byte
}

// takeSnapshot records the workspace's entries and file contents (.git/ left out).
func takeSnapshot(root string) (snapshot, error) {
	var manifest []string
	files := map[string][]byte{}
	if err := walk(root, "", &manifest, files); err != nil {
		return snapshot{}, err
	}
	return snapshot{manifest, files}, nil
}

// changes are the changes from start to the given tree, as Observation.Changes
// describes. Contents are compared as raw bytes, before any normalising.
func changes(start snapshot, manifest []string, files map[string][]byte) []string {
	byPath := func(m []string) map[string]string {
		out := make(map[string]string, len(m))
		for _, e := range m {
			out[entryPath(e)] = e
		}
		return out
	}
	before, after := byPath(start.manifest), byPath(manifest)
	paths := make([]string, 0, len(before)+len(after))
	for p := range before {
		paths = append(paths, p)
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	out := []string{}
	for _, path := range paths {
		b, hadB := before[path]
		a, hasA := after[path]
		switch {
		case !hadB && hasA:
			out = append(out, "+ "+a)
		case hadB && !hasA:
			out = append(out, "- "+b)
		case b[:2] != a[:2]:
			out = append(out, "- "+b, "+ "+a)
		case strings.HasPrefix(a, "l ") && a != b:
			out = append(out, "~ "+a)
		case strings.HasPrefix(a, "f ") && !sameFile(start.files, files, path):
			out = append(out, "~ "+a)
		}
	}
	return out
}

// sameFile compares the two maps' entries as Option<&Vec<u8>> does: absent differs
// from empty.
func sameFile(a, b map[string][]byte, path string) bool {
	x, okX := a[path]
	y, okY := b[path]
	return okX == okY && string(x) == string(y)
}

func observe(root string, raw rawRun, start snapshot, base *string, gitEnv []envVar) (Observation, error) {
	var manifest []string
	files := map[string][]byte{}
	if err := walk(root, "", &manifest, files); err != nil {
		return Observation{}, err
	}
	sort.SliceStable(manifest, func(i, j int) bool { return entryPath(manifest[i]) < entryPath(manifest[j]) })
	ch := changes(start, manifest, files)

	var gitLog *string
	var commits []string
	if base != nil && gitEnv != nil {
		log, err := git(root, gitEnv, "log", "--reverse", "--name-status", "--format=%s", *base+"..HEAD")
		if err != nil {
			return Observation{}, err
		}
		ids, err := git(root, gitEnv, "rev-list", "--all")
		if err != nil {
			return Observation{}, err
		}
		gitLog = &log
		commits = strings.Fields(ids)
	}
	return Observation{
		Stdout:   raw.stdout,
		Stderr:   raw.stderr,
		Exit:     raw.exit,
		Manifest: manifest,
		Files:    files,
		Changes:  ch,
		GitLog:   gitLog,
		Commits:  commits,
	}, nil
}

// entryPath is the path part of a manifest entry.
func entryPath(entry string) string {
	rest := entry[2:]
	p, _, _ := strings.Cut(rest, " -> ")
	return p
}

func walk(dir, prefix string, manifest *[]string, files map[string][]byte) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("%s: %s", dir, ioErr(err))
	}
	for _, entry := range entries {
		name := entry.Name()
		if prefix == "" && name == ".git" {
			continue
		}
		rel := prefix + name
		path := pjoin(dir, name)
		switch {
		case entry.Type()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return fmt.Errorf("%s: %s", path, ioErr(err))
			}
			target = strings.ReplaceAll(target, `\`, "/")
			*manifest = append(*manifest, "l "+rel+" -> "+target)
		case entry.IsDir():
			*manifest = append(*manifest, "d "+rel)
			if err := walk(path, rel+"/", manifest, files); err != nil {
				return err
			}
		default:
			*manifest = append(*manifest, "f "+rel)
			bytes, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("%s: %s", path, ioErr(err))
			}
			files[rel] = bytes
		}
	}
	return nil
}

// normalized applies the normaliser to every text output.
func (o Observation) normalized(n *Normalizer) Observation {
	o.Stdout = n.applyBytes(o.Stdout)
	o.Stderr = n.applyBytes(o.Stderr)
	if o.GitLog != nil {
		l := n.apply(*o.GitLog)
		o.GitLog = &l
	}
	for k, b := range o.Files {
		o.Files[k] = n.applyBytes(b)
	}
	return o
}
