// Package repos is a registry of the repos a workspace works with. Logical names
// and remotes live in a committed REPOS.json. Where each repo sits on this machine
// lives in a local .<tool>/paths.json, so committed state never holds an absolute
// path and a workspace stays portable across machines and people.
package repos

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/btdstudio/daiku/internal/core/errs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/text"
)

// DefaultBranch is used when a repo is added without one.
const DefaultBranch = "main"

// Repo is one registered repo.
type Repo struct {
	Remote        string `json:"remote"`
	DefaultBranch string `json:"defaultBranch"`
	// Archived repos keep their builds' history but get no new work. Written only
	// when set, so a live entry is unchanged.
	Archived       bool   `json:"archived,omitempty"`
	ArchivedReason string `json:"archivedReason,omitempty"`
}

// Registry is a workspace's repos and their local paths.
type Registry struct {
	Repos map[string]Repo
	Paths map[string]string // name -> absolute or ~/ path
	root  string
	tool  string
}

// Problem is one thing Doctor found wrong with a repo.
type Problem struct {
	Repo   string
	Detail string
}

func registryPath(root string) string { return filepath.Join(root, "REPOS.json") }

func pathsPath(root, tool string) string {
	return filepath.Join(workspace.Dir(root, tool), "paths.json")
}

// Load reads the registry. Absent files mean an empty registry; an unparseable
// file is an error, never "no repos", because a save writes the map back.
func Load(root, tool string) (Registry, error) {
	r := Registry{Repos: map[string]Repo{}, Paths: map[string]string{}, root: root, tool: tool}
	var file struct {
		Repos map[string]Repo `json:"repos"`
	}
	if err := readJSON(tool, registryPath(root), &file); err != nil {
		return Registry{}, err
	}
	if file.Repos != nil {
		r.Repos = file.Repos
	}
	// The file is shared, so a name can come from a hand edit: check it as Add
	// does before anything uses it as a folder name.
	for _, name := range r.Names() {
		if reason := InvalidNameReason(name); reason != "" {
			return Registry{}, errs.New("InvalidRepoName", fmt.Sprintf("%s: %s: invalid repo name %q (%s)", tool, filepath.ToSlash(registryPath(root)), name, reason))
		}
	}
	if err := readJSON(tool, pathsPath(root, tool), &r.Paths); err != nil {
		return Registry{}, err
	}
	if r.Paths == nil {
		r.Paths = map[string]string{}
	}
	return r, nil
}

func readJSON(tool, path string, into any) error {
	data, err := workspace.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errs.New("CannotRead", fmt.Sprintf("%s: cannot read %s: %v", tool, filepath.ToSlash(path), err))
	}
	if err := json.Unmarshal(data, into); err != nil {
		return errs.New("StateParse", fmt.Sprintf("%s: cannot parse %s: %v", tool, filepath.ToSlash(path), err))
	}
	return nil
}

// writeJSON writes v to path, which must be a file under root that isn't
// reached through a symlink.
func writeJSON(root, path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return workspace.WriteFile(root, path, append(data, '\n'), 0o644)
}

// Save writes REPOS.json and .<tool>/paths.json. Both pass the write guard before
// either is written, so a refused paths.json leaves REPOS.json as it was.
func (r Registry) Save() error {
	reposFile, pathsFile := registryPath(r.root), pathsPath(r.root, r.tool)
	if err := workspace.CheckPath(r.root, reposFile); err != nil {
		return err
	}
	if err := workspace.CheckPath(r.root, pathsFile); err != nil {
		return err
	}
	if err := writeJSON(r.root, reposFile, map[string]any{"repos": r.Repos}); err != nil {
		return err
	}
	return writeJSON(r.root, pathsFile, r.Paths)
}

// Names lists the registered repos in order.
func (r Registry) Names() []string {
	names := make([]string, 0, len(r.Repos))
	for name := range r.Repos {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// NameRe is the grammar for a logical repo name. It keeps a name safe to use as a
// single folder name: no separators, and it can't be "." or "..".
var NameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

var reservedDeviceNames = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// InvalidNameReason says why name can't be a repo name, or "" when it can.
func InvalidNameReason(name string) string {
	if !NameRe.MatchString(name) {
		return "use lowercase letters, digits, '.', '_' and '-'"
	}
	if strings.HasSuffix(name, ".") {
		return "a trailing '.' is not allowed on Windows"
	}
	base, _, _ := strings.Cut(name, ".")
	if reservedDeviceNames[strings.ToLower(base)] {
		return "reserved device names are not allowed on Windows"
	}
	return ""
}

// Add registers a repo. An empty branch means DefaultBranch.
func (r *Registry) Add(name, remote, branch string) error {
	if reason := InvalidNameReason(name); reason != "" {
		return errs.New("InvalidRepoName", fmt.Sprintf("%s: invalid repo name %q (%s)", r.tool, name, reason))
	}
	if _, exists := r.Repos[name]; exists {
		return errs.New("RepoExists", fmt.Sprintf("%s: repo %q is already registered", r.tool, name))
	}
	if err := checkRemote(r.tool, remote); err != nil {
		return err
	}
	if branch == "" {
		branch = DefaultBranch
	}
	r.Repos[name] = Repo{Remote: remote, DefaultBranch: branch}
	return nil
}

// SetPath records where a registered repo sits on this machine. A ~/ path is kept
// as written; anything else is made absolute.
func (r *Registry) SetPath(name, path string) error {
	if _, ok := r.Repos[name]; !ok {
		return r.unknown(name)
	}
	if path == "" {
		return fmt.Errorf("%s: a path is required", r.tool)
	}
	stored, err := storedPath(path)
	if err != nil {
		return err
	}
	r.Paths[name] = stored
	return nil
}

// storedPath is how a path is kept in paths.json: ~/ paths as written, anything
// else absolute.
func storedPath(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return path, nil
	}
	return filepath.Abs(path)
}

func (r Registry) unknown(name string) error {
	return errs.New("UnknownRepo", fmt.Sprintf("%s: unknown repo %q; run `%s repo add`", r.tool, name, r.tool))
}

func expand(path string, dirs env.Dirs) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if dirs.Home == "" {
			return "", errs.New("NoHome", "$HOME is not defined")
		}
		return filepath.Join(dirs.Home, strings.TrimPrefix(path, "~")), nil
	}
	return path, nil
}

// Resolve returns a repo's path on this machine. It doesn't check the path exists;
// Doctor and EnvFlags do.
func (r Registry) Resolve(name string, dirs env.Dirs) (string, error) {
	if _, ok := r.Repos[name]; !ok {
		return "", r.unknown(name)
	}
	p, ok := r.Paths[name]
	if !ok {
		return "", errs.New("RepoNoPath", fmt.Sprintf("%s: repo %q has no local path; run `%s repo path %s <path>`", r.tool, name, r.tool, name))
	}
	return expand(p, dirs)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Doctor reports repos with no local path, a path missing on disk, or a checkout
// whose origin doesn't match the registered remote. An archived repo isn't
// expected on disk, so only a checkout that is still there is checked, for a
// swapped remote. Mismatch lines mask credentials.
func (r Registry) Doctor(dirs env.Dirs, p env.Process) []Problem {
	var problems []Problem
	for _, name := range r.Names() {
		archived := r.IsArchived(name)
		add := func(detail string) {
			if !archived {
				problems = append(problems, Problem{name, detail})
			}
		}
		path, err := r.Resolve(name, dirs)
		if err != nil {
			add("no local path")
			continue
		}
		if !isDir(path) {
			add("missing on disk: " + path)
			continue
		}
		out, err := p.Output(env.Cmd{Program: "git", Args: []string{"remote", "get-url", "origin"}, Dir: path})
		if err != nil || out.Code != 0 {
			add("not a git checkout with an origin: " + path)
			continue
		}
		origin := strings.TrimSpace(string(out.Stdout))
		if normalizeRemote(origin) != normalizeRemote(r.Repos[name].Remote) {
			problems = append(problems, Problem{name, fmt.Sprintf("remote mismatch: %s has origin %s, registered as %s", path, RedactRemote(origin), RedactRemote(r.Repos[name].Remote))})
		}
	}
	return problems
}

// Archive marks a repo archived. The reason is folded to one line and trimmed;
// empty means none.
func (r *Registry) Archive(name, reason string) error {
	repo, ok := r.Repos[name]
	if !ok {
		return r.unknown(name)
	}
	if repo.Archived {
		return errs.New("RepoAlreadyArchived", fmt.Sprintf("%s: repo %q is already archived", r.tool, name))
	}
	repo.Archived = true
	repo.ArchivedReason = strings.TrimSpace(text.FoldReason(reason))
	r.Repos[name] = repo
	return nil
}

// Unarchive makes an archived repo live again and drops its reason.
func (r *Registry) Unarchive(name string) error {
	repo, ok := r.Repos[name]
	if !ok {
		return r.unknown(name)
	}
	if !repo.Archived {
		return errs.New("RepoNotArchived", fmt.Sprintf("%s: repo %q isn't archived", r.tool, name))
	}
	repo.Archived = false
	repo.ArchivedReason = ""
	r.Repos[name] = repo
	return nil
}

// IsArchived reports whether name is a registered, archived repo.
func (r Registry) IsArchived(name string) bool { return r.Repos[name].Archived }

// ArchivedError refuses new work on the archived repo name.
func (r Registry) ArchivedError(name string) *errs.Error {
	return errs.New("ArchivedRepo", fmt.Sprintf("daiku: repo %q is archived; run `daiku repo unarchive %s` to work on it", name, name))
}

// LiveCount is how many registered repos are not archived.
func (r Registry) LiveCount() int {
	n := 0
	for _, repo := range r.Repos {
		if !repo.Archived {
			n++
		}
	}
	return n
}

var scpRemoteRe = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):([^/].*)$`)

// normalizeRemote makes the SSH and HTTPS spellings of one repo compare equal.
func normalizeRemote(remote string) string {
	s := strings.TrimSpace(remote)
	if u, err := url.Parse(s); err == nil && u.Scheme != "" && u.Host != "" {
		s = strings.ToLower(u.Hostname()) + u.Path
	} else if m := scpRemoteRe.FindStringSubmatch(s); m != nil {
		s = strings.ToLower(m[1]) + "/" + m[2]
	}
	s = strings.TrimRight(s, "/")
	return strings.TrimSuffix(s, ".git")
}

// Clone clones a repo from its registered remote and, once that succeeds, records
// its path. It refuses an existing destination.
func (r *Registry) Clone(name, dest string, dirs env.Dirs, p env.Process) error {
	repo, ok := r.Repos[name]
	if !ok {
		return r.unknown(name)
	}
	if err := checkRemote(r.tool, repo.Remote); err != nil {
		return err
	}
	stored, err := storedPath(dest)
	if err != nil {
		return err
	}
	path, err := expand(stored, dirs)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s: %s already exists", r.tool, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := p.Output(env.Cmd{Program: "git", Args: []string{"clone", "--quiet", "--", repo.Remote, path}})
	if err != nil {
		return fmt.Errorf("%s: cloning %s: %v", r.tool, name, err)
	}
	if out.Code != 0 {
		msg := strings.TrimSpace(string(out.Stdout) + string(out.Stderr))
		return fmt.Errorf("%s: cloning %s: exit status %d: %s", r.tool, name, out.Code, msg)
	}
	r.Paths[name] = stored
	return nil
}

// EnvFlags returns harness flags that give an agent access to the named repos, one
// `--add-dir <path>` per repo, shell-quoted. Every repo must exist on this machine:
// quietly leaving one out would leave an agent working without it.
func (r Registry) EnvFlags(names []string, dirs env.Dirs) (string, error) {
	var flags []string
	for _, name := range names {
		path, err := r.Resolve(name, dirs)
		if err != nil {
			return "", err
		}
		if !isDir(path) {
			return "", errs.New("RepoMissingOnDisk", fmt.Sprintf("%s: repo %q is missing on disk: %s; run `%s repo doctor`", r.tool, name, path, r.tool))
		}
		flags = append(flags, "--add-dir", shellQuote(path))
	}
	return strings.Join(flags, " "), nil
}

var shellSafeRe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func shellQuote(s string) string {
	if shellSafeRe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
