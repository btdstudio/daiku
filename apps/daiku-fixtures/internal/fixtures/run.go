package fixtures

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DefaultTimeout is how long one run may take.
const DefaultTimeout = 30 * time.Second

// KeepMarker keeps an otherwise empty folder in before/.
const KeepMarker = ".fixture-keep"

const (
	gitName     = "daiku-fixtures"
	gitEmail    = "daiku-fixtures@example.invalid"
	gitDate     = "2026-01-01T00:00:00Z"
	baseSubject = "fixture: before"
)

// waitDelay bounds how long a child's open pipes can hold a run after it exits.
const waitDelay = 5 * time.Second

// envVar is one environment variable.
type envVar struct{ key, value string }

// Sandbox is the three temp folders of one run. Close deletes them.
type Sandbox struct {
	dirs [3]string
	// Root, Home and Config are the workspace, home and config folders, canonicalised.
	Root, Home, Config string
	// Given are the same three as the OS gave them, before canonicalising.
	Given [3]string
	// toolsPath, with tools, is the folder that is the whole PATH.
	toolsPath string
	// gitConfig is an empty file that is git's global config for every process in the run.
	gitConfig string
}

// NewSandbox makes the three folders.
func NewSandbox() (*Sandbox, error) {
	var dirs [3]string
	for i, prefix := range []string{"fx-root-", "fx-home-", "fx-config-"} {
		d, err := os.MkdirTemp("", prefix)
		if err != nil {
			for _, made := range dirs[:i] {
				_ = os.RemoveAll(made)
			}
			return nil, errMsg("temp folder: " + ioErr(err))
		}
		dirs[i] = d
	}
	sb := &Sandbox{dirs: dirs, Given: dirs}
	fail := func(err error) (*Sandbox, error) {
		sb.Close()
		return nil, err
	}
	// Canonical, so macOS's /var symlink and Windows' 8.3 short names resolve, but
	// without Windows' \\?\ prefix, which git and Go handle badly.
	canon := func(d string) (string, error) {
		abs, err := filepath.Abs(d)
		if err == nil {
			abs, err = filepath.EvalSymlinks(abs)
		}
		if err != nil {
			return "", errAt(d, ioErr(err))
		}
		return stripVerbatim(abs), nil
	}
	var err error
	if sb.Root, err = canon(dirs[0]); err != nil {
		return fail(err)
	}
	if sb.Home, err = canon(dirs[1]); err != nil {
		return fail(err)
	}
	if sb.Config, err = canon(dirs[2]); err != nil {
		return fail(err)
	}
	// Outside the workspace and the config folder, so a case can't fill it.
	sb.gitConfig = pjoin(dirs[1], ".fixture-gitconfig")
	if err := os.WriteFile(sb.gitConfig, nil, 0o666); err != nil {
		return fail(errAt(sb.gitConfig, ioErr(err)))
	}
	return sb, nil
}

// Close deletes the sandbox's folders.
func (sb *Sandbox) Close() {
	for _, d := range sb.dirs {
		_ = os.RemoveAll(d)
	}
}

// limitTools makes a folder of links to just these tools, found on the caller's PATH,
// and makes it the run's whole PATH. It lives in the home folder, so it never shows in
// the workspace tree.
func (sb *Sandbox) limitTools(tools []string) error {
	if runtime.GOOS == "windows" {
		return errors.New("tools isn't supported on Windows")
	}
	bin := pjoin(sb.Home, ".fixture-bin")
	if err := os.MkdirAll(bin, 0o777); err != nil {
		return fmt.Errorf("%s: %s", bin, ioErr(err))
	}
	path := os.Getenv("PATH")
	for _, tool := range tools {
		found := ""
		for _, d := range filepath.SplitList(path) {
			if p := pjoin(d, tool); isExecutable(p) {
				found = p
				break
			}
		}
		if found == "" {
			return fmt.Errorf("tool %s isn't on PATH", rustDebug(tool))
		}
		link := pjoin(bin, tool)
		if err := os.Symlink(found, link); err != nil {
			return fmt.Errorf("%s: %s", link, ioErr(err))
		}
	}
	sb.toolsPath = bin
	return nil
}

func isExecutable(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// Expand replaces {ROOT}, {HOME} and {CONFIG} with this run's paths, written with /.
// On Windows that's still a valid path, and it stays valid inside a JSON string (a
// stored .daiku/paths.json) and unchanged by Go's %q quoting, where \ wouldn't. The
// normalizer maps every form back.
func (sb *Sandbox) Expand(s string) string {
	slash := func(p string) string { return strings.ReplaceAll(p, `\`, "/") }
	s = strings.ReplaceAll(s, "{ROOT}", slash(sb.Root))
	s = strings.ReplaceAll(s, "{HOME}", slash(sb.Home))
	return strings.ReplaceAll(s, "{CONFIG}", slash(sb.Config))
}

// baseEnv is the environment every process in the run gets, before the case's own.
func (sb *Sandbox) baseEnv(git bool) []envVar {
	var env []envVar
	if sb.toolsPath != "" {
		env = append(env, envVar{"PATH", sb.toolsPath})
	} else if path, ok := os.LookupEnv("PATH"); ok {
		env = append(env, envVar{"PATH", path})
	}
	env = append(env,
		envVar{"HOME", sb.Home},
		envVar{"XDG_CONFIG_HOME", sb.Config},
		envVar{"TZ", "UTC"},
		envVar{"LANG", "C"},
		envVar{"LC_ALL", "C"})
	if runtime.GOOS == "windows" {
		env = append(env, envVar{"USERPROFILE", sb.Home})
		if root, ok := os.LookupEnv("SystemRoot"); ok {
			env = append(env, envVar{"SystemRoot", root})
		}
	}
	// Git reads no config but the sandbox repo's own: not the system's, and not a
	// global one from {HOME} or {CONFIG}/git, which the binary could write and a case
	// could otherwise seed. Config can name commands for git to run.
	env = append(env,
		envVar{"GIT_CONFIG_NOSYSTEM", "1"},
		envVar{"GIT_CONFIG_GLOBAL", sb.gitConfig})
	if git {
		env = append(env,
			envVar{"GIT_AUTHOR_NAME", gitName},
			envVar{"GIT_AUTHOR_EMAIL", gitEmail},
			envVar{"GIT_AUTHOR_DATE", gitDate},
			envVar{"GIT_COMMITTER_NAME", gitName},
			envVar{"GIT_COMMITTER_EMAIL", gitEmail},
			envVar{"GIT_COMMITTER_DATE", gitDate})
	}
	return env
}

func environ(env []envVar) []string {
	out := make([]string, len(env))
	for i, e := range env {
		out[i] = e.key + "=" + e.value
	}
	return out
}

// stripVerbatim turns \\?\C:\x into C:\x. Any other path, including a verbatim UNC
// path (\\?\UNC\...), is returned unchanged.
func stripVerbatim(p string) string {
	if rest, ok := strings.CutPrefix(p, `\\?\`); ok {
		if len(rest) >= 3 && isASCIIAlpha(rest[0]) && rest[1] == ':' && rest[2] == '\\' {
			return rest
		}
	}
	return p
}

// rawRun is what the binary did, before observing the workspace.
type rawRun struct {
	stdout, stderr []byte
	exit           int
}

// RunCase runs one case and returns its normalised observation.
func RunCase(bin string, c Case) (Observation, error) {
	return RunCaseWithTimeout(bin, c, DefaultTimeout)
}

// RunCaseWithTimeout is RunCase with a chosen timeout. For the runner's own tests.
func RunCaseWithTimeout(bin string, c Case, timeout time.Duration) (Observation, error) {
	bin, err := filepath.Abs(bin)
	if err != nil {
		return Observation{}, errAt(bin, ioErr(err))
	}
	startSecs := unixNow()
	sb, err := NewSandbox()
	if err != nil {
		return Observation{}, err
	}
	defer sb.Close()
	if err := copySources(c, sb); err != nil {
		return Observation{}, err
	}
	if c.Spec.Tools != nil { // tools = [] means an empty PATH
		if err := sb.limitTools(c.Spec.Tools); err != nil {
			return Observation{}, errAt(c.Dir, err)
		}
	}
	env := sb.baseEnv(c.Spec.Git)

	var base *string
	if c.Spec.Git {
		b, err := gitBase(sb.Root, env)
		if err != nil {
			return Observation{}, err
		}
		if c.Spec.Origin != nil {
			if _, err := git(sb.Root, env, "remote", "add", "origin", *c.Spec.Origin); err != nil {
				return Observation{}, errAt(sb.Root, err)
			}
		}
		if err := stage(c, sb, env); err != nil {
			return Observation{}, err
		}
		base = &b
	}

	start, err := takeSnapshot(sb.Root)
	if err != nil {
		return Observation{}, errAt(c.Dir, err)
	}
	args := make([]string, len(c.Spec.Args))
	for i, a := range c.Spec.Args {
		args[i] = sb.Expand(a)
	}
	runEnv := append([]envVar(nil), env...)
	keys := make([]string, 0, len(c.Spec.Env))
	for k := range c.Spec.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		runEnv = append(runEnv, envVar{k, sb.Expand(c.Spec.Env[k])})
	}
	raw, err := spawn(bin, args, sb.Root, runEnv, timeout)
	if err != nil {
		return Observation{}, errAt(c.Dir, err)
	}
	endSecs := unixNow()

	var commitsEnv []envVar
	if c.Spec.Git {
		commitsEnv = env
	}
	obs, err := observe(sb.Root, raw, start, base, commitsEnv)
	if err != nil {
		return Observation{}, errAt(c.Dir, err)
	}
	norm := newNormalizer(sb, []int64{startSecs, endSecs}, obs.Commits)
	return obs.normalized(norm), nil
}

// DateWarnings is one warning per starting file (workspace tree/ and config/, case
// before/ and config/) that holds today's UTC date, as "<case>: <file> contains
// today's date <date>".
func DateWarnings(c Case) []string {
	today, _ := Civil(unixNow())
	var out []string
	sources := append(c.Sources(), Source{c.StageDir(), false, "stage"})
	for _, src := range sources {
		var manifest []string
		files := map[string][]byte{}
		if !isDir(src.Path) || walk(src.Path, "", &manifest, files) != nil {
			continue
		}
		rels := make([]string, 0, len(files))
		for rel := range files {
			rels = append(rels, rel)
		}
		sort.Strings(rels)
		for _, rel := range rels {
			if bytes.Contains(files[rel], []byte(today)) {
				out = append(out, fmt.Sprintf("%s: %s/%s contains today's date %s", c.Name, src.Label, rel, today))
			}
		}
	}
	return out
}

// copySources copies the case's starting folders into the sandbox: the workspace's
// tree/ and config/, then the case's before/ and config/ on top. Folders holding the
// keep marker are created; the marker itself isn't copied. Missing folders are
// skipped. Tokens expand in every UTF-8 file.
func copySources(c Case, sb *Sandbox) error {
	for _, src := range c.Sources() {
		to := sb.Root
		if src.Config {
			to = sb.Config
		}
		if err := copyTree(src.Path, to, src.Label, sb.Expand); err != nil {
			return err
		}
	}
	return nil
}

type linkPair struct{ src, dst string }

// copyTree copies from into to, adding to or replacing what's there. from itself may
// not be a symlink, and a symlink inside it must stay inside it.
//
// Links are checked twice: by their text as they're copied (a clear, early error),
// then, once everything is copied, by resolving each copy. Only the second catches
// links that climb out through other links (d -> ., e -> d/..).
func copyTree(from, to, label string, expand func(string) string) error {
	info, err := noSymlink(from)
	if err != nil {
		return err
	}
	if info == nil {
		return nil
	}
	var links []linkPair
	c := &copier{label: label, expand: expand, links: &links}
	if err := c.dir(from, to, 0); err != nil {
		return err
	}
	for _, l := range links {
		refuse := func(why string) error {
			return errAt(l.src, fmt.Sprintf("symlink %s; a case may not link outside itself", why))
		}
		real, err := canonical(l.dst)
		switch {
		case err != nil:
			return refuse(fmt.Sprintf("can't be resolved (%s)", ioErr(err)))
		case !hasPathPrefix(real, to):
			return refuse(fmt.Sprintf("resolves outside %s/", label))
		}
	}
	return nil
}

func canonical(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	return stripVerbatim(real), nil
}

// hasPathPrefix is Path::starts_with: whole components only.
func hasPathPrefix(p, prefix string) bool {
	if p == prefix {
		return true
	}
	prefix = strings.TrimRight(prefix, `/\`)
	return strings.HasPrefix(p, prefix) && len(p) > len(prefix) && os.IsPathSeparator(p[len(prefix)])
}

type copier struct {
	label  string
	expand func(string) string
	// links is each link made, as (source, copy).
	links *[]linkPair
}

// dir copies one folder; depth is how many folders below the source root it is.
func (c *copier) dir(from, to string, depth int) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return errAt(from, ioErr(err))
	}
	for _, entry := range entries {
		src := pjoin(from, entry.Name())
		nameStr := entry.Name()
		if nameStr == KeepMarker {
			continue
		}
		if isGitFile(nameStr) {
			return errAt(src, fmt.Sprintf("store %s as %s%s; under its own name it would apply to this repo", nameStr, nameStr, StoredSuffix))
		}
		name := realName(nameStr)
		if asciiLower(name) == ".git" {
			return errAt(src, "a starting file may not be named .git: it could point git elsewhere")
		}
		dst := pjoin(to, name)
		existing, _ := os.Lstat(dst)
		clash := func(what string) error {
			return errAt(src, fmt.Sprintf("%s would replace a %s with something else", c.label, what))
		}
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			// A link may replace a file (so a case can make a workspace file a
			// link), but not a folder or another link.
			if existing != nil {
				if !existing.Mode().IsRegular() {
					return clash("folder")
				}
				if err := os.Remove(dst); err != nil {
					return errAt(dst, ioErr(err))
				}
			}
			target, err := os.Readlink(src)
			if err != nil {
				return errAt(src, ioErr(err))
			}
			if !linkStaysInside(target, depth) {
				return errAt(src, fmt.Sprintf("symlink to %s leaves %s/; a case may not link outside itself", target, c.label))
			}
			if err := os.Symlink(target, dst); err != nil {
				return errAt(dst, ioErr(err))
			}
			*c.links = append(*c.links, linkPair{src, dst})
		case entry.IsDir():
			switch {
			case existing != nil && existing.IsDir():
			case existing != nil:
				return clash("file")
			default:
				if err := os.Mkdir(dst, 0o777); err != nil {
					return errAt(dst, ioErr(err))
				}
			}
			if err := c.dir(src, dst, depth+1); err != nil {
				return err
			}
		default:
			if existing != nil && !existing.Mode().IsRegular() {
				return clash("folder")
			}
			data, err := os.ReadFile(src)
			if err != nil {
				return errAt(src, ioErr(err))
			}
			if utf8.Valid(data) && bytes.IndexByte(data, '{') >= 0 {
				data = []byte(c.expand(string(data)))
			}
			if err := os.WriteFile(dst, data, 0o666); err != nil {
				return errAt(dst, ioErr(err))
			}
		}
	}
	return nil
}

// linkStaysInside reports whether a link depth folders below before/ with this target
// resolves inside before/, judged on the text alone: relative, and never climbing
// above it.
func linkStaysInside(target string, depth int) bool {
	if filepath.VolumeName(target) != "" || (target != "" && os.IsPathSeparator(target[0])) {
		return false
	}
	level := depth
	for _, part := range strings.FieldsFunc(target, func(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(byte(r)) }) {
		switch part {
		case ".":
		case "..":
			level--
			if level < 0 {
				return false
			}
		default:
			level++
		}
	}
	return true
}

// git runs git in the workspace with the run's environment and returns its stdout.
func git(root string, env []envVar, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	cmd.Env = environ(env)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("git %s: %s (is git installed?)", strings.Join(args, " "), ioErr(err))
	}
	if err := cmd.Wait(); err != nil {
		return "", fmt.Errorf("git %s failed: %s", strings.Join(args, " "), strings.TrimSpace(lossy(stderr.Bytes())))
	}
	return lossy(stdout.Bytes()), nil
}

// stage copies the case's stage/ into the workspace after the base commit and stages
// everything, so the binary starts with staged but uncommitted changes.
func stage(c Case, sb *Sandbox, env []envVar) error {
	dir := c.StageDir()
	info, err := noSymlink(dir)
	if err != nil {
		return err
	}
	if info == nil {
		return nil
	}
	if err := copyTree(dir, sb.Root, "stage", sb.Expand); err != nil {
		return err
	}
	if _, err := git(sb.Root, env, "add", "-A"); err != nil {
		return errAt(sb.Root, err)
	}
	return nil
}

// gitBase initialises the workspace repo and commits before/ as the base.
func gitBase(root string, env []envVar) (string, error) {
	run := func(args ...string) (string, error) {
		out, err := git(root, env, args...)
		if err != nil {
			return "", errAt(root, err)
		}
		return out, nil
	}
	if _, err := run("init", "-q", "-b", "main"); err != nil {
		return "", err
	}
	if _, err := run("add", "-A"); err != nil {
		return "", err
	}
	if _, err := run("-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", baseSubject); err != nil {
		return "", err
	}
	head, err := run("rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(head), nil
}

// spawn runs the command with a null stdin, capturing output, killed after timeout.
func spawn(bin string, args []string, dir string, env []envVar, timeout time.Duration) (rawRun, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = environ(env)
	cmd.WaitDelay = waitDelay
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		return rawRun{}, fmt.Errorf("start %s: %s", rustDebug(bin), ioErr(err))
	}
	err := cmd.Wait()
	if ctx.Err() != nil {
		secs := strconv.FormatFloat(float64(float32(timeout.Seconds())), 'f', -1, 32)
		return rawRun{}, fmt.Errorf("timed out after %ss", secs)
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) && !errors.Is(err, exec.ErrWaitDelay) {
		return rawRun{}, err
	}
	return rawRun{stdout.Bytes(), stderr.Bytes(), cmd.ProcessState.ExitCode()}, nil
}
