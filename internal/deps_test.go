package internal_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const module = "github.com/btdstudio/daiku"

const (
	fsnotify   = "github.com/fsnotify/fsnotify"
	jsonschema = "github.com/santhosh-tekuri/jsonschema/v6"
	// xtext is jsonschema's own dependency, so it follows it into CLI tests.
	xtext = "golang.org/x/text"
	// xsys is fsnotify's own dependency, so it follows it wherever fsnotify goes.
	xsys = "golang.org/x/sys"
)

// tuiModules are the third-party modules the TUI's packages may reach, the
// module set of `go list -deps ./apps/daiku-tui/...` (both build tags, three
// OSs, tests included). A module not named here fails the scan (ADR-0020 as
// amended by S-0048).
var tuiModules = []string{
	"charm.land/bubbletea/v2",               // the program loop
	"charm.land/lipgloss/v2",                // styles, in internal/shown only
	"github.com/charmbracelet/x/ansi",       // width and truncation, in internal/shown only
	"github.com/charmbracelet/ultraviolet",  // bubbletea's terminal layer
	"github.com/charmbracelet/colorprofile", // bubbletea and lipgloss colour detection
	"github.com/charmbracelet/x/term",       // bubbletea: terminal state
	"github.com/charmbracelet/x/termios",    // bubbletea: unix terminal modes
	"github.com/charmbracelet/x/windows",    // bubbletea: Windows console
	"github.com/bits-and-blooms/bitset",     // ultraviolet
	"github.com/clipperhouse/displaywidth",  // x/ansi width
	"github.com/clipperhouse/uax29/v2",      // x/ansi graphemes
	"github.com/lucasb-eyer/go-colorful",    // lipgloss colours
	"github.com/mattn/go-runewidth",         // ultraviolet width
	"github.com/muesli/cancelreader",        // bubbletea input
	"github.com/rivo/uniseg",                // runewidth graphemes
	"github.com/xo/terminfo",                // ultraviolet capabilities
	"golang.org/x/sys",                      // terminals and signals
	"golang.org/x/sync",                     // ultraviolet
	"github.com/fsnotify/fsnotify",          // linked by internal/watch (ADR-0020)

	// The markdown viewer (S-0058), in internal/shown only.
	"charm.land/glamour/v2",                // markdown to styled terminal text
	"github.com/alecthomas/chroma/v2",      // glamour: code highlighting
	"github.com/yuin/goldmark",             // glamour: markdown parser
	"github.com/yuin/goldmark-emoji",       // glamour: emoji extension
	"github.com/microcosm-cc/bluemonday",   // glamour: HTML sanitiser
	"github.com/aymerick/douceur",          // bluemonday: CSS parser
	"github.com/gorilla/css",               // douceur: CSS scanner
	"github.com/dlclark/regexp2",           // chroma: regex engine
	"github.com/srwiley/oksvg",             // glamour: SVG
	"github.com/srwiley/rasterx",           // oksvg: rasteriser
	"golang.org/x/image",                   // glamour: image decoding
	"golang.org/x/net",                     // bluemonday: HTML
	"github.com/charmbracelet/x/exp/slice", // glamour: slice helpers
	"golang.org/x/text",                    // glamour: text, bumped
}

// tuiInternal are the packages of this module a TUI package may import
// directly. views, next and artifacts import internal/state themselves, so the
// rule is on direct imports only (D-3).
var tuiInternal = []string{
	"internal/core/viewrules", "internal/core/views", "internal/core/next",
	"internal/core/artifacts", "internal/core/workspace", "internal/core/env",
	"internal/core/version", "internal/core/outcome", "internal/core/errs",
	"internal/text", "internal/watch",
	"apps/daiku-tui",
}

// desktopModules are the third-party modules the desktop app's packages may
// reach: the module set of `go list -deps -test` over desktopTargets for every
// desktopConfigs entry. Entries are explicit. A module not named here fails the
// scan (S-0060).
var desktopModules = []string{
	"github.com/wailsapp/wails/v3", // the app framework, in main and backend/app only
	"github.com/ebitengine/purego", // wails on macOS without cgo (-tags purego)
	"github.com/go-ole/go-ole",     // wails on Windows: COM
	"golang.org/x/sys",             // wails: syscalls on macOS and Windows
	"golang.org/x/term",            // wails: terminal checks
	"github.com/creack/pty",        // PTYs on Unix (backend/ptyx), no cgo
	"github.com/fsnotify/fsnotify", // linked by internal/watch and backend/settings (ADR-0023)
}

// desktopInternal are the packages of this module a desktop package may import
// directly. Packages they reach through those are not checked again.
var desktopInternal = []string{
	"internal/watch", "internal/text", "internal/jsonout",
	"internal/core/env/cleanenv", // for testws
	"apps/daiku-desktop",
}

// desktopTargets are the Go patterns for the desktop. Never apps/daiku-desktop/...:
// node_modules holds a Go package.
var desktopTargets = []string{module + "/apps/daiku-desktop", module + "/apps/daiku-desktop/backend/..."}

// desktopConfigs are the build configurations the desktop is listed under, so
// every host checks the same graph. The app has no Linux version yet.
var desktopConfigs = []config{
	{"darwin", "purego"},
	{"darwin", "purego,production"},
	{"darwin", "purego,check"},
	{"darwin", "purego,measure"},
	{"windows", ""},
	{"windows", "production"},
}

// kind is a package's role: core (the library), cli (the CLI and its main),
// watch (the file watcher), tui (the terminal viewer) or desktop (the Wails app).
func kind(pkg string) string {
	rel := strings.TrimPrefix(pkg, module+"/")
	switch {
	case rel == "apps/daiku-desktop", strings.HasPrefix(rel, "apps/daiku-desktop/"):
		return "desktop"
	case rel == "apps/daiku-tui", strings.HasPrefix(rel, "apps/daiku-tui/"):
		return "tui"
	case rel == "apps/daiku", rel == "internal/cli", strings.HasPrefix(rel, "internal/cli/"):
		return "cli"
	case rel == "internal/watch", strings.HasPrefix(rel, "internal/watch/"):
		return "watch"
	}
	return "core"
}

func isPkg(dep, pkg string) bool { return dep == pkg || strings.HasPrefix(dep, pkg+"/") }

// allowed reports whether pkg (of the given kind) may import dep (ADR-0019).
// test is true for test dependencies.
func allowed(pkgKind, dep string, standard, test bool) bool {
	if standard {
		return true
	}
	if pkgKind == "desktop" {
		if strings.HasPrefix(dep, module+"/") {
			for _, p := range desktopInternal {
				if isPkg(dep, module+"/"+p) {
					return true
				}
			}
			return false
		}
		for _, m := range desktopModules {
			if isPkg(dep, m) {
				return true
			}
		}
		return false
	}
	if pkgKind == "tui" {
		if strings.HasPrefix(dep, module+"/") {
			for _, p := range tuiInternal {
				if isPkg(dep, module+"/"+p) {
					return true
				}
			}
			return false
		}
		for _, m := range tuiModules {
			if isPkg(dep, m) {
				return true
			}
		}
		return false
	}
	if strings.HasPrefix(dep, module+"/") {
		if isPkg(dep, module+"/apps/daiku-desktop") {
			return false // only the desktop imports the desktop
		}
		if pkgKind == "core" {
			return !isPkg(dep, module+"/internal/cli") && !isPkg(dep, module+"/internal/watch")
		}
		return true
	}
	switch pkgKind {
	case "cli":
		return isPkg(dep, fsnotify) || isPkg(dep, xsys) || (test && (isPkg(dep, jsonschema) || isPkg(dep, xtext)))
	case "watch":
		return isPkg(dep, fsnotify) || isPkg(dep, xsys)
	}
	return false
}

func TestAllowedClassifier(t *testing.T) {
	for _, c := range []struct {
		kind, dep     string
		std, test, ok bool
	}{
		{"core", "strings", true, false, true},
		{"core", module + "/internal/text", false, false, true},
		{"core", module + "/internal/cli", false, false, false},
		{"core", module + "/internal/watch", false, false, false},
		{"core", fsnotify, false, false, false},
		{"core", jsonschema, false, true, false},
		{"core", "golang.org/x/sys/unix", false, false, false},
		{"cli", fsnotify, false, false, true},
		{"cli", jsonschema, false, false, false},
		{"cli", jsonschema, false, true, true},
		{"cli", xtext + "/language", false, true, true},
		{"cli", xtext + "/language", false, false, false},
		{"core", xtext + "/language", false, true, false},
		{"cli", module + "/internal/watch", false, false, true},
		{"cli", xsys + "/unix", false, false, true},
		{"watch", xsys + "/unix", false, false, true},
		{"watch", fsnotify, false, false, true},
		{"watch", jsonschema, false, true, false},
		{"watch", module + "/internal/cli", false, false, true},
		{"tui", "strings", true, false, true},
		{"tui", module + "/internal/core/viewrules", false, false, true},
		{"tui", module + "/internal/text", false, false, true},
		{"tui", module + "/apps/daiku-tui/internal/shown", false, false, true},
		{"tui", "charm.land/bubbletea/v2", false, false, true},
		{"tui", "github.com/charmbracelet/x/ansi/parser", false, false, true},
		{"tui", "golang.org/x/sys/unix", false, false, true},
		{"tui", module + "/internal/cli", false, false, false},
		{"tui", module + "/internal/state", false, false, false},
		{"tui", module + "/apps/daiku", false, false, false},
		{"tui", module + "/apps/daiku-fixtures", false, false, false},
		{"tui", module + "/internal/core/state", false, false, false},
		{"tui", "github.com/evil/module", false, false, false},
		{"tui", "github.com/charmbracelet/bubbles", false, false, false},
		{"tui", "charm.land/glamour/v2", false, false, true},
		{"core", "charm.land/bubbletea/v2", false, false, false},
		{"core", "github.com/charmbracelet/x/ansi", false, true, false},
		{"cli", "charm.land/lipgloss/v2", false, true, false},
		{"watch", "github.com/rivo/uniseg", false, false, false},
		{"desktop", "strings", true, false, true},
		{"desktop", module + "/internal/watch", false, false, true},
		{"desktop", module + "/internal/text", false, false, true},
		{"desktop", module + "/internal/jsonout", false, false, true},
		{"desktop", module + "/apps/daiku-desktop/backend/app", false, false, true},
		{"desktop", module + "/internal/cli", false, false, false},
		{"desktop", module + "/internal/core/state", false, false, false},
		{"desktop", module + "/apps/daiku", false, false, false},
		{"desktop", "github.com/wailsapp/wails/v3/pkg/application", false, false, true},
		{"desktop", "github.com/ebitengine/purego/objc", false, false, true},
		{"desktop", "golang.org/x/sys/unix", false, false, true},
		{"desktop", "github.com/evil/module", false, false, false},
		{"desktop", "charm.land/bubbletea/v2", false, false, false},
		{"desktop", "github.com/creack/pty", false, false, true},
		{"core", "github.com/creack/pty", false, false, false},
		{"cli", "github.com/creack/pty", false, false, false},
		{"tui", "github.com/creack/pty", false, false, false},
		{"core", "github.com/wailsapp/wails/v3/pkg/application", false, false, false},
		{"cli", "github.com/wailsapp/wails/v3/pkg/application", false, true, false},
		{"tui", "github.com/wailsapp/wails/v3/pkg/application", false, false, false},
		{"core", "github.com/ebitengine/purego", false, false, false},
		{"cli", "github.com/ebitengine/purego", false, true, false},
		{"tui", "github.com/ebitengine/purego", false, false, false},
		{"core", module + "/apps/daiku-desktop/backend/app", false, false, false},
		{"cli", module + "/apps/daiku-desktop", false, false, false},
		{"watch", module + "/apps/daiku-desktop/backend/app", false, false, false},
		{"tui", module + "/apps/daiku-desktop", false, false, false},
	} {
		if got := allowed(c.kind, c.dep, c.std, c.test); got != c.ok {
			t.Errorf("allowed(%s, %s, std=%v, test=%v) = %v", c.kind, c.dep, c.std, c.test, got)
		}
	}
	if kind(module+"/apps/daiku") != "cli" || kind(module+"/internal/cli") != "cli" ||
		kind(module+"/internal/watch") != "watch" || kind(module+"/internal/text") != "core" ||
		kind(module+"/apps/daiku-tui") != "tui" || kind(module+"/apps/daiku-tui/internal/ui") != "tui" ||
		kind(module+"/apps/daiku-fixtures") != "core" ||
		kind(module+"/apps/daiku-desktop") != "desktop" ||
		kind(module+"/apps/daiku-desktop/backend/app") != "desktop" {
		t.Error("kind")
	}
}

// markdownModules are the markdown viewer's modules. The CLI must not link them.
var markdownModules = []string{
	"charm.land/glamour", "github.com/alecthomas/chroma", "github.com/yuin/goldmark",
	"github.com/microcosm-cc/bluemonday", "github.com/aymerick/douceur", "github.com/gorilla/css",
	"github.com/dlclark/regexp2", "github.com/srwiley", "golang.org/x/image", "golang.org/x/net",
}

func TestCLIDoesNotLinkMarkdownModules(t *testing.T) {
	cli := module + "/apps/daiku"
	found := violations{}
	for _, l := range listAll(t, ruleConfigs, 1, cli) {
		for dep := range l.reached(cli) {
			for _, m := range markdownModules {
				if isPkg(dep, m) {
					found.add("apps/daiku links "+dep, l.config, false)
				}
			}
		}
	}
	found.report(t)
}

// config is a system and build tags to list packages for.
type config struct{ goos, tags string }

func (c config) String() string { return strings.TrimSuffix(c.goos+"/"+c.tags, "/") }

// ruleConfigs are the configurations of everything but the desktop.
var ruleConfigs = []config{
	{"linux", ""}, {"linux", "panictest,race"},
	{"darwin", ""}, {"darwin", "panictest,race"},
	{"windows", ""}, {"windows", "panictest,race"},
}

// pkgInfo is a package as `go list -json` prints it.
type pkgInfo struct {
	ImportPath, ForTest                string
	Standard, DepOnly                  bool
	GoFiles, TestGoFiles, XTestGoFiles []string
	Imports, TestImports, XTestImports []string
	Deps                               []string
	Error                              *struct{ Pos, Err string }
}

// listing is what one `go list` found under one configuration.
type listing struct {
	config
	pkgs map[string]*pkgInfo // everything listed, test variants included
	own  []*pkgInfo          // the packages asked for
}

// reached returns pkg and what it reaches, and whether each is standard.
func (l *listing) reached(pkg string) map[string]bool {
	deps := map[string]bool{}
	for _, d := range append([]string{pkg}, l.pkgs[pkg].Deps...) {
		// Test variants are listed as "path [path.test]".
		name, _, _ := strings.Cut(d, " ")
		info := l.pkgs[d]
		deps[name] = info != nil && info.Standard
	}
	return deps
}

// listAll lists the packages under every configuration at once. The three import
// rules start here, so this is where they are skipped: CI runs them on Linux only,
// which checks every system. Elsewhere they run whatever the host.
func listAll(t *testing.T, configs []config, least int, patterns ...string) []*listing {
	t.Helper()
	if os.Getenv("CI") != "" && runtime.GOOS != "linux" {
		t.Skip("CI runs the import rules in the Linux jobs of ci.yml and app.yml, for every system")
	}
	all := make([]*listing, len(configs))
	errs := make([]error, len(configs))
	var wg sync.WaitGroup
	for i, c := range configs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			all[i], errs[i] = list(c, patterns)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	for _, l := range all {
		if len(l.own) < least {
			t.Fatalf("%s: go list found only %d packages", l.config, len(l.own))
		}
	}
	return all
}

// list runs `go list` under c. The host's system, CPU, cgo and GOFLAGS don't
// change what it finds.
func list(c config, patterns []string) (*listing, error) {
	args := []string{"list", "-e", "-deps", "-test", "-tags", c.tags,
		"-json=ImportPath,ForTest,Standard,DepOnly,GoFiles,TestGoFiles,XTestGoFiles,Imports,TestImports,XTestImports,Deps,Error"}
	cmd := exec.Command("go", append(args, patterns...)...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOOS="+c.goos, "GOARCH=amd64", "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: go list: %v: %s", c, err, stderr.String())
	}
	l := &listing{config: c, pkgs: map[string]*pkgInfo{}}
	for dec := json.NewDecoder(bytes.NewReader(data)); ; {
		p := new(pkgInfo)
		if err := dec.Decode(p); err == io.EOF {
			return l, nil
		} else if err != nil {
			return nil, fmt.Errorf("%s: go list: %v", c, err)
		}
		// -e reports errors here. One is expected: the desktop's page may not be
		// built, and its imports are listed all the same.
		if p.Error != nil && !strings.Contains(p.Error.Err, "pattern all:dist: no matching files found") {
			return nil, fmt.Errorf("%s: go list: %s: %s %s", c, p.ImportPath, p.Error.Pos, p.Error.Err)
		}
		l.pkgs[p.ImportPath] = p
		if !p.DepOnly && p.ForTest == "" && !strings.HasSuffix(p.ImportPath, ".test") {
			l.own = append(l.own, p)
		}
	}
}

// violations are what a rule found, each once however many configurations have it.
type violations map[string]*violation

type violation struct {
	configs   map[string]bool
	testsOnly bool
}

func (v violations) add(what string, c config, test bool) {
	if v[what] == nil {
		v[what] = &violation{configs: map[string]bool{}, testsOnly: true}
	}
	v[what].configs[c.String()] = true
	v[what].testsOnly = v[what].testsOnly && test
}

func (v violations) report(t *testing.T) {
	t.Helper()
	for _, what := range slices.Sorted(maps.Keys(v)) {
		note := ""
		if v[what].testsOnly {
			note = ", in tests only"
		}
		t.Errorf("%s%s, on %v", what, note, slices.Sorted(maps.Keys(v[what].configs)))
	}
}

func TestImportsStayInsideTheAllowlist(t *testing.T) {
	all := listAll(t, ruleConfigs, 20, module+"/internal/...", module+"/apps/daiku", module+"/apps/daiku-tui/...")
	checkImports(t, all)
	checkAllCompiled(t, all, "../internal", "../apps/daiku", "../apps/daiku-tui")
}

func TestDesktopImportsStayInsideTheAllowlist(t *testing.T) {
	all := listAll(t, desktopConfigs, 2, desktopTargets...)
	for _, l := range all {
		for _, p := range l.own {
			if kind(p.ImportPath) != "desktop" {
				t.Errorf("%s: %s is not a desktop package", l.config, p.ImportPath)
			}
		}
	}
	checkImports(t, all)
	checkAllCompiled(t, all, "../apps/daiku-desktop")
}

// checkImports applies allowed to everything each package reaches, with and without
// its tests. For a tui or desktop package, a package of this module is checked only
// if the package imports it directly.
func checkImports(t *testing.T, all []*listing) {
	t.Helper()
	found := violations{}
	for _, l := range all {
		for _, p := range l.own {
			k := kind(p.ImportPath)
			direct := slices.Concat(p.Imports, p.TestImports, p.XTestImports)
			for _, test := range []bool{false, true} {
				root := p.ImportPath
				if test {
					root += ".test"
				}
				if l.pkgs[root] == nil {
					continue // no tests
				}
				for dep, std := range l.reached(root) {
					dep = strings.TrimSuffix(dep, ".test")
					if (k == "tui" || k == "desktop") && strings.HasPrefix(dep, module+"/") && !slices.Contains(direct, dep) {
						continue // reached through a package it may import
					}
					if !allowed(k, dep, std, test) {
						pkg := strings.TrimPrefix(p.ImportPath, module+"/")
						found.add(fmt.Sprintf("%s (%s) imports %s", pkg, k, dep), l.config, test)
					}
				}
			}
		}
	}
	found.report(t)
}

// checkAllCompiled fails on a Go file under roots that no configuration compiles,
// as the rules don't see its imports. Reading every folder here also makes `go test`
// run the rule again, not reuse a cached pass, when a file or folder changes.
func checkAllCompiled(t *testing.T, all []*listing, roots ...string) {
	t.Helper()
	compiled := map[string]bool{} // paths from the repo root
	for _, l := range all {
		for _, p := range l.own {
			dir := strings.TrimPrefix(p.ImportPath, module+"/")
			for _, f := range slices.Concat(p.GoFiles, p.TestGoFiles, p.XTestGoFiles) {
				compiled[path.Join(dir, f)] = true
			}
		}
	}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// The go command ignores these names.
			name := d.Name()
			ignored := strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
			if d.IsDir() {
				if file != root && (ignored || name == "testdata" || name == "node_modules") {
					return filepath.SkipDir
				}
				return nil
			}
			rel := strings.TrimPrefix(filepath.ToSlash(file), "../")
			if !ignored && strings.HasSuffix(name, ".go") && !compiled[rel] {
				t.Errorf("no configuration compiles %s, so its imports aren't checked: add one to ruleConfigs or desktopConfigs", rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// offenders counts the references to os.Stdout, os.Stderr, fmt.Print, fmt.Printf
// and fmt.Println in each core file. The map and the ceiling only fall: lower or
// remove an entry when its file gets cleaner, and never raise either.
var offenders = map[string]int{
	"internal/core/state/store.go": 1,
}

const ceiling = 1

func TestOffendersStayWithinTheCeiling(t *testing.T) {
	total := 0
	for _, n := range offenders {
		total += n
	}
	if total > ceiling {
		t.Errorf("offenders total %d, ceiling %d: both numbers only fall", total, ceiling)
	}
}

// refs counts the banned selector expressions in file, respecting import aliases.
func refs(t *testing.T, path string) int {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	banned := map[string]map[string]bool{
		"os":  {"Stdout": true, "Stderr": true},
		"fmt": {"Print": true, "Printf": true, "Println": true},
	}
	names := map[string]string{} // local name to package path
	for _, imp := range file.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if banned[p] == nil {
			continue
		}
		name := p
		if imp.Name != nil {
			name = imp.Name.Name
		}
		names[name] = p
	}
	n := 0
	ast.Inspect(file, func(node ast.Node) bool {
		sel, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
			if p := names[id.Name]; p != "" && banned[p][sel.Sel.Name] {
				n++
			}
		}
		return true
	})
	return n
}

func TestCoreDoesNotPrint(t *testing.T) {
	found := map[string]int{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(path)
		if d.IsDir() {
			if slash == "cli" || slash == "watch" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if n := refs(t, path); n > 0 {
			found["internal/"+slash] = n
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for file, n := range found {
		want, listed := offenders[file]
		switch {
		case !listed:
			t.Errorf("%s has %d stdout/stderr references; core must not print", file, n)
		case n > want:
			t.Errorf("%s has %d references, the list allows %d", file, n, want)
		case n < want:
			t.Errorf("%s has %d references, the list says %d: lower the entry", file, n, want)
		}
	}
	for file, want := range offenders {
		if found[file] == 0 {
			t.Errorf("%s is listed with %d but has none: remove the entry", file, want)
		}
	}
}
