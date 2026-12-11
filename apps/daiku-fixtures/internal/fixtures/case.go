package fixtures

import (
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

// Os is an operating system a case can be skipped on.
type Os string

// The operating systems a case can name.
const (
	Macos   Os = "macos"
	Linux   Os = "linux"
	Windows Os = "windows"
)

// UnmarshalText reads a skip_on entry.
func (o *Os) UnmarshalText(text []byte) error {
	switch s := string(text); Os(s) {
	case Macos, Linux, Windows:
		*o = Os(s)
		return nil
	default:
		return fmt.Errorf("unknown variant %s, expected one of macos, linux, windows", rustDebug(s))
	}
}

// CurrentOS is the OS this binary was built for, if it's one cases can name.
func CurrentOS() (Os, bool) {
	switch runtime.GOOS {
	case "darwin":
		return Macos, true
	case "linux":
		return Linux, true
	case "windows":
		return Windows, true
	}
	return "", false
}

// Name is the OS's name in case.toml.
func (o Os) Name() string { return string(o) }

// CaseSpec is the contents of case.toml.
type CaseSpec struct {
	// Args are passed to the binary. {ROOT}, {HOME} and {CONFIG} expand.
	Args []string `toml:"args"`
	// Env holds extra environment variables. Values expand like args.
	Env map[string]string `toml:"env"`
	// UnorderedStdout compares stdout lines as a sorted list.
	UnorderedStdout bool `toml:"unordered_stdout"`
	// Git runs in a git repo and records git-log.
	Git bool `toml:"git"`
	// Origin (git cases only) is the run's repo's origin remote after the base commit.
	Origin *string `toml:"origin"`
	// SkipOn lists the operating systems the case doesn't run on.
	SkipOn []Os `toml:"skip_on"`
	// Workspace is a shared starting workspace under <cases>/../workspaces/.
	Workspace *string `toml:"workspace"`
	// Tools, when set, make PATH hold only these tools, resolved from the caller's PATH.
	Tools []string `toml:"tools"`
	// Expect is the expected result, written by capture; nil until then.
	Expect *Expect `toml:"expect"`
}

// Expect is a case's expected result: the [expect] table at the end of case.toml,
// which capture writes. Empty parts are left out.
type Expect struct {
	Exit   int32  `toml:"exit"`
	Stdout string `toml:"stdout"`
	Stderr string `toml:"stderr"`
	// StdoutBytes is stdout when it isn't valid UTF-8, in the escaped form; then
	// Stdout is empty.
	StdoutBytes string `toml:"stdout_bytes"`
	// StderrBytes is stderr likewise.
	StderrBytes string `toml:"stderr_bytes"`
	// Changes is what the run changed in the workspace; see Observation.Changes.
	Changes []string `toml:"changes"`
	// GitLog is, for git cases, the log of the commits the run made.
	GitLog string `toml:"git_log"`
}

// ParseSpec reads case.toml text, refusing unknown keys and a missing args.
func ParseSpec(text string) (CaseSpec, error) {
	var spec CaseSpec
	md, err := toml.Decode(text, &spec)
	if err != nil {
		return CaseSpec{}, err
	}
	if u := md.Undecoded(); len(u) > 0 {
		return CaseSpec{}, fmt.Errorf("unknown field `%s`", u[0])
	}
	if !md.IsDefined("args") {
		return CaseSpec{}, fmt.Errorf("missing field `args`")
	}
	if spec.Expect != nil && !md.IsDefined("expect", "exit") {
		return CaseSpec{}, fmt.Errorf("missing field `exit`")
	}
	return spec, nil
}

// StdoutBytesValue is the expected stdout's bytes, from whichever form is stored.
func (e *Expect) StdoutBytesValue() ([]byte, error) {
	return either(e.Stdout, e.StdoutBytes, "stdout")
}

// StderrBytesValue is the expected stderr's bytes, from whichever form is stored.
func (e *Expect) StderrBytesValue() ([]byte, error) {
	return either(e.Stderr, e.StderrBytes, "stderr")
}

// either is text, or the bytes escaped stands for; never both.
func either(text, escaped, name string) ([]byte, error) {
	switch {
	case escaped == "":
		return []byte(text), nil
	case text == "":
		b, err := Unescape(escaped)
		if err != nil {
			return nil, fmt.Errorf("%s_bytes: %w", name, err)
		}
		return b, nil
	}
	return nil, fmt.Errorf("set %s or %s_bytes, not both", name, name)
}

// ExpectHeader is the line that starts a case's expectation in case.toml.
const ExpectHeader = "[expect]"

// Source is a starting folder: where it is, whether it goes to the config folder, and
// its label in messages.
type Source struct {
	Path   string
	Config bool
	Label  string
}

// Case is a loaded case.
type Case struct {
	Name string
	Dir  string
	Spec CaseSpec
	// WorkspaceDir is the named workspace's folder, which holds tree/ and maybe
	// config/; "" when the case names none.
	WorkspaceDir string
	// Inputs is case.toml up to its [expect] table: the inputs, kept as written.
	Inputs string
}

// BeforeDir is the starting workspace. A missing folder means an empty workspace,
// since git can't store an empty one.
func (c Case) BeforeDir() string { return pjoin(c.Dir, "before") }

// ExpectDir holds the files the run added or changed, at their paths. A case whose
// run writes no file has no expect/.
func (c Case) ExpectDir() string { return pjoin(c.Dir, "expect") }

// ConfigDir holds files for the run's global config folder (XDG_CONFIG_HOME).
func (c Case) ConfigDir() string { return pjoin(c.Dir, "config") }

// StageDir holds files added to the run's repo and staged (git add) after the base
// commit, for git cases.
func (c Case) StageDir() string { return pjoin(c.Dir, "stage") }

// Sources are the starting folders in copy order: the workspace's tree/ and config/,
// then the case's before/ and config/.
func (c Case) Sources() []Source {
	var out []Source
	if c.WorkspaceDir != "" && c.Spec.Workspace != nil {
		name := *c.Spec.Workspace
		out = append(out,
			Source{pjoin(c.WorkspaceDir, "tree"), false, "workspaces/" + name + "/tree"},
			Source{pjoin(c.WorkspaceDir, "config"), true, "workspaces/" + name + "/config"})
	}
	return append(out,
		Source{c.BeforeDir(), false, "before"},
		Source{c.ConfigDir(), true, "config"})
}

// SkippedHere is the OS the case is skipped on here, if any.
func (c Case) SkippedHere() (Os, bool) {
	os, ok := CurrentOS()
	if !ok || !slices.Contains(c.Spec.SkipOn, os) {
		return "", false
	}
	return os, true
}

// LoadCase loads one case folder.
//
// The case folder, case.toml, before and expect may not be symlinks: a committed
// case must not reach outside itself.
func LoadCase(dir string) (Case, error) {
	info, err := noSymlink(dir)
	if err != nil {
		return Case{}, err
	}
	if info == nil {
		return Case{}, errAt(dir, "no such case")
	}
	file := pjoin(dir, "case.toml")
	if _, err := noSymlink(file); err != nil {
		return Case{}, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Case{}, errAt(file, ioErr(err))
	}
	text := string(data)
	if !isUTF8(data) {
		return Case{}, errAt(file, "stream did not contain valid UTF-8")
	}
	spec, err := ParseSpec(text)
	if err != nil {
		return Case{}, errAt(file, err)
	}
	inputs := splitInputs(text)
	if e := spec.Expect; e != nil {
		if _, err := e.StdoutBytesValue(); err != nil {
			return Case{}, errAt(file, err)
		}
		if _, err := e.StderrBytesValue(); err != nil {
			return Case{}, errAt(file, err)
		}
	}
	for _, sub := range []string{"before", "expect", "config", "stage"} {
		if _, err := folderOrNone(pjoin(dir, sub)); err != nil {
			return Case{}, err
		}
	}
	if !spec.Git && exists(pjoin(dir, "stage")) {
		return Case{}, errAt(pjoin(dir, "stage"), "stage/ needs git = true: it's staged after the base commit")
	}
	keys := make([]string, 0, len(spec.Env))
	for k := range spec.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err := reservedEnv(key); err != nil {
			return Case{}, errAt(file, err)
		}
	}
	if spec.Origin != nil {
		if !spec.Git {
			return Case{}, errAt(file, "origin needs git = true")
		}
		if err := originURL(*spec.Origin); err != nil {
			return Case{}, errAt(file, "origin: "+err.Error())
		}
	}
	if err := noGitConfig(pjoin(dir, "config")); err != nil {
		return Case{}, err
	}
	for _, tool := range spec.Tools {
		if err := plainName(tool); err != nil {
			return Case{}, errAt(file, "tools: "+err.Error())
		}
	}
	workspaceDir := ""
	if spec.Workspace != nil {
		name := *spec.Workspace
		if err := plainName(name); err != nil {
			return Case{}, errAt(file, "workspace: "+err.Error())
		}
		cases := parent(dir)
		wdir := pjoin(cases, "..", "workspaces", name)
		tree := pjoin(wdir, "tree")
		winfo, err := noSymlink(wdir)
		if err != nil {
			return Case{}, err
		}
		if winfo == nil {
			return Case{}, errAt(file, fmt.Sprintf("workspace %s has no %s", rustDebug(name), tree))
		}
		tinfo, err := folderOrNone(tree)
		if err != nil {
			return Case{}, err
		}
		if tinfo == nil {
			return Case{}, errAt(file, fmt.Sprintf("workspace %s has no %s", rustDebug(name), tree))
		}
		if _, err := folderOrNone(pjoin(wdir, "config")); err != nil {
			return Case{}, err
		}
		if err := noGitConfig(pjoin(wdir, "config")); err != nil {
			return Case{}, err
		}
		workspaceDir = wdir
	}
	return Case{
		Name:         baseName(dir),
		Dir:          dir,
		Spec:         spec,
		WorkspaceDir: workspaceDir,
		Inputs:       inputs,
	}, nil
}

// LoadCases loads every case under dir (folders holding case.toml), sorted by name, or
// only the named ones when names isn't empty.
func LoadCases(dir string, names []string) ([]Case, error) {
	if len(names) > 0 {
		out := make([]Case, 0, len(names))
		for _, n := range names {
			d := pjoin(dir, n)
			if !isFile(pjoin(d, "case.toml")) {
				return nil, errAt(d, "no such case")
			}
			c, err := LoadCase(d)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
		return out, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errAt(dir, ioErr(err))
	}
	var dirs []string
	for _, e := range entries {
		p := pjoin(dir, e.Name())
		if isFile(pjoin(p, "case.toml")) {
			dirs = append(dirs, p)
		}
	}
	sort.Strings(dirs)
	out := make([]Case, 0, len(dirs))
	for _, d := range dirs {
		c, err := LoadCase(d)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func isUTF8(b []byte) bool {
	for _, c := range utf8Chunks(b) {
		if len(c.invalid) > 0 {
			return false
		}
	}
	return true
}

// isFile follows symlinks, as Path::is_file.
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// isDir follows symlinks, as Path::is_dir.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// exists follows symlinks, as Path::exists.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// noSymlink is the metadata of path without following a symlink, nil if it doesn't
// exist, or an error if it is a symlink.
func noSymlink(path string) (fs.FileInfo, error) {
	info, err := os.Lstat(path)
	switch {
	case err == nil && info.Mode()&fs.ModeSymlink != 0:
		return nil, errAt(path, "is a symlink; a case may not link outside itself")
	case err == nil:
		return info, nil
	case os.IsNotExist(err):
		return nil, nil
	}
	return nil, errAt(path, ioErr(err))
}

// folderOrNone is the metadata of a folder that may be missing; an error if it's a
// symlink or a file.
func folderOrNone(path string) (fs.FileInfo, error) {
	info, err := noSymlink(path)
	if err != nil {
		return nil, err
	}
	if info != nil && !info.IsDir() {
		return nil, errAt(path, "not a folder")
	}
	return info, nil
}

// plainName checks a workspace or tool name: one plain path component.
func plainName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\:") || strings.Contains(name, "\x00") {
		return fmt.Errorf("%s must be a plain name", rustDebug(name))
	}
	return nil
}

// originURL refuses an origin that could reach git as anything but a URL: empty, an
// option (-...), control characters, or a remote helper (ext::...), which a fetch
// would run as a command.
func originURL(url string) error {
	if url == "" {
		return fmt.Errorf("must not be empty")
	}
	if strings.HasPrefix(url, "-") {
		return fmt.Errorf("%s must not start with '-'", rustDebug(url))
	}
	if strings.IndexFunc(url, unicode.IsControl) >= 0 {
		return fmt.Errorf("%s must not hold control characters", rustDebug(url))
	}
	if scheme, _, ok := strings.Cut(url, "::"); ok && scheme != "" && isASCIIAlpha(scheme[0]) {
		helper := true
		for i := 0; i < len(scheme); i++ {
			c := scheme[i]
			if !isASCIIAlpha(c) && (c < '0' || c > '9') && !strings.ContainsRune("+.-", rune(c)) {
				helper = false
				break
			}
		}
		if helper {
			return fmt.Errorf("%s is a remote helper", rustDebug(url))
		}
	}
	return nil
}

func isASCIIAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// reservedEnv refuses a case env key that could redirect a process: the variables the
// runner sets, and git's, the dynamic loader's and macOS's loader variables.
func reservedEnv(key string) error {
	fixed := []string{"PATH", "HOME", "XDG_CONFIG_HOME", "USERPROFILE", "SYSTEMROOT", "TZ", "LANG", "LC_ALL"}
	upper := asciiUpperOnly(key)
	prefixed := false
	for _, p := range []string{"GIT_", "LD_", "DYLD_", "XDG_"} {
		if strings.HasPrefix(upper, p) {
			prefixed = true
		}
	}
	if slices.Contains(fixed, upper) || prefixed || key == "" || strings.Contains(key, "=") {
		return fmt.Errorf("env: %s can't be set by a case (the runner sets it, or it could redirect git or the loader)", rustDebug(key))
	}
	return nil
}

func asciiUpperOnly(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

// noGitConfig refuses a git folder (any case) in a config folder: it would be git's
// global config, which can name commands for git to run. config/ is for daiku's own
// settings.
func noGitConfig(config string) error {
	entries, err := os.ReadDir(config)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if asciiLower(e.Name()) == "git" {
			return errAt(pjoin(config, e.Name()), "config/ may not hold git's config; it's for daiku's settings")
		}
	}
	return nil
}

// splitInputs is the part of case.toml before its [expect] header line. capture
// replaces everything from that line on, and checks the inputs read back unchanged.
func splitInputs(text string) string {
	var inputs strings.Builder
	rest := text
	for rest != "" {
		line := rest
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			line, rest = rest[:i+1], rest[i+1:]
		} else {
			rest = ""
		}
		if strings.TrimSpace(line) == ExpectHeader {
			return inputs.String()
		}
		inputs.WriteString(line)
	}
	return inputs.String()
}
