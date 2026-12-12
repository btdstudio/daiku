// Package changed says what to watch in a workspace and what a changed path
// means. Both are pure: no I/O, nothing printed.
package changed

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// WatchPath is a folder to watch.
type WatchPath struct {
	Path      string
	Recursive bool
}

// WatchPaths lists the folders to watch: the root alone, then the five
// recursive ones. A folder that doesn't exist is still listed.
func WatchPaths(root string) []WatchPath {
	v := []WatchPath{{Path: root}}
	for _, n := range []string{".daiku", "plan", "build", "ideas", "references"} {
		v = append(v, WatchPath{Path: filepath.Join(root, n), Recursive: true})
	}
	return v
}

// Changed is what a changed path means for the views. It marshals as the
// tagged object in docs/json-schema/Changed.json.
type Changed struct {
	Kind   string
	ID     string  // ticket
	Change *string // ticket (null without a change), planArtifact, buildArtifact
	Repo   string  // buildArtifact
	Idea   int64   // idea
}

// enc marshals v without HTML escaping, as the envelope writer does.
func enc(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v)
	return bytes.TrimRight(b.Bytes(), "\n")
}

func kind(k string) Changed { return Changed{Kind: k} }

// MarshalJSON writes "kind" first, then the variant's fields.
func (c Changed) MarshalJSON() ([]byte, error) {
	var o []byte
	add := func(k string, v any) {
		o = append(o, ',')
		o = append(o, enc(k)...)
		o = append(o, ':')
		o = append(o, enc(v)...)
	}
	o = append(o, `{"kind":`...)
	o = append(o, enc(c.Kind)...)
	switch c.Kind {
	case "ticket":
		add("id", c.ID)
		add("change", c.Change)
	case "planArtifact":
		add("change", c.Change)
	case "buildArtifact":
		add("repo", c.Repo)
		add("change", c.Change)
	case "idea":
		add("id", c.Idea)
	}
	return append(o, '}'), nil
}

func str(s string) *string { return &s }

// Classify classifies a path relative to the workspace root. ok is false when
// there is nothing to refresh: an ignored file, a path no rule covers, or one
// out of contract (absolute, with a "." or ".." part, or not UTF-8). "\" and "/"
// are the same separator.
func Classify(rel string) (Changed, bool) {
	if !utf8.ValidString(rel) {
		return Changed{}, false
	}
	s := strings.ReplaceAll(rel, `\`, "/")
	if strings.HasPrefix(s, "/") {
		return Changed{}, false
	}
	var parts []string
	for _, p := range strings.Split(s, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return Changed{}, false
	}
	last := parts[len(parts)-1]
	for _, p := range parts {
		if p == "." || p == ".." || p == ".git" {
			return Changed{}, false
		}
	}
	if ignored(last) {
		return Changed{}, false
	}
	switch {
	case eq(parts, "STATE.json"), eq(parts, "LOG.md"), eq(parts, ".daiku", "active"):
		return kind("state"), true
	case eq(parts, "REPOS.json"), eq(parts, ".daiku", "paths.json"):
		return kind("repos"), true
	case eq(parts, ".daiku", "settings.json"):
		return kind("settings"), true
	case eq(parts, "AGENTS.md"):
		return kind("scaffold"), true
	case parts[0] == "references":
		return kind("reference"), true
	case parts[0] == "plan":
		return plan(parts[1:])
	case parts[0] == "build":
		return build(parts[1:])
	case parts[0] == "ideas":
		return ideas(parts[1:])
	}
	return Changed{}, false
}

func eq(parts []string, want ...string) bool {
	if len(parts) != len(want) {
		return false
	}
	for i := range want {
		if parts[i] != want[i] {
			return false
		}
	}
	return true
}

func ignored(name string) bool {
	if name == ".DS_Store" || strings.HasPrefix(name, "._") || strings.HasPrefix(name, ".#") || name == "4913" {
		return true
	}
	for _, e := range []string{".swp", ".swo", ".tmp", "~"} {
		if strings.HasSuffix(name, e) {
			return true
		}
	}
	return len(name) >= 2 && strings.HasPrefix(name, "#") && strings.HasSuffix(name, "#")
}

// mdStem is f without ".md". ok is false when f lacks the suffix or has
// nothing before it.
func mdStem(f string) (string, bool) {
	s, found := strings.CutSuffix(f, ".md")
	return s, found && s != ""
}

func digitStem(f string) (string, bool) {
	s, ok := mdStem(f)
	if !ok {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return "", false
		}
	}
	return s, true
}

func ideaID(folder string) (int64, bool) {
	n, rest, found := strings.Cut(folder, "-")
	if !found || n == "" || rest == "" {
		return 0, false
	}
	for i := 0; i < len(n); i++ {
		if n[i] < '0' || n[i] > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(n, 10, 64)
	return id, err == nil
}

func planArtifact(c string) (Changed, bool) {
	return Changed{Kind: "planArtifact", Change: str(c)}, true
}

func isScaffoldDir(s string) bool { return s == "personas" || s == "templates" }

func plan(r []string) (Changed, bool) {
	switch {
	case len(r) == 4 && r[0] == "specs" && r[2] == "tickets":
		if id, ok := mdStem(r[3]); ok {
			return Changed{Kind: "ticket", ID: id, Change: str(r[1])}, true
		}
		return planArtifact(r[1])
	case len(r) >= 2 && r[0] == "specs":
		return planArtifact(r[1])
	case len(r) >= 2 && r[0] == "04_architecture" && r[1] == "adr":
		return kind("adr"), true
	case len(r) == 2 && r[0] == "00_intake":
		if n, ok := digitStem(r[1]); ok {
			return planArtifact(n)
		}
	}
	switch {
	case len(r) == 2 && r[1] == "context.md":
		return kind("scaffold"), true
	case len(r) >= 2 && isScaffoldDir(r[1]):
		return kind("scaffold"), true
	case len(r) >= 3:
		return planArtifact(r[1])
	}
	return Changed{}, false
}

func build(r []string) (Changed, bool) {
	switch {
	case len(r) == 2 && r[0] == "tickets":
		if id, ok := mdStem(r[1]); ok {
			return Changed{Kind: "ticket", ID: id}, true
		}
		return Changed{}, false
	case len(r) >= 1 && r[0] == "tickets":
		return Changed{}, false
	case len(r) >= 3 && r[1] == "changes":
		return Changed{Kind: "buildArtifact", Repo: r[0], Change: str(r[2])}, true
	case len(r) == 2 && r[1] == "context.md":
		return kind("scaffold"), true
	case len(r) >= 2 && isScaffoldDir(r[1]):
		return kind("scaffold"), true
	}
	return Changed{}, false
}

func ideas(r []string) (Changed, bool) {
	switch {
	case len(r) == 1 && r[0] == "context.md":
		return kind("scaffold"), true
	case len(r) >= 1 && r[0] == "personas":
		return kind("scaffold"), true
	case len(r) >= 1:
		if id, ok := ideaID(r[0]); ok {
			return Changed{Kind: "idea", Idea: id}, true
		}
	}
	return Changed{}, false
}
