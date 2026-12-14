package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

// kind is a package's role: core (the library), cli (the CLI and its main),
// watch (the file watcher) or tui (the terminal viewer).
func kind(pkg string) string {
	rel := strings.TrimPrefix(pkg, module+"/")
	switch {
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
	} {
		if got := allowed(c.kind, c.dep, c.std, c.test); got != c.ok {
			t.Errorf("allowed(%s, %s, std=%v, test=%v) = %v", c.kind, c.dep, c.std, c.test, got)
		}
	}
	if kind(module+"/apps/daiku") != "cli" || kind(module+"/internal/cli") != "cli" ||
		kind(module+"/internal/watch") != "watch" || kind(module+"/internal/text") != "core" ||
		kind(module+"/apps/daiku-tui") != "tui" || kind(module+"/apps/daiku-tui/internal/ui") != "tui" ||
		kind(module+"/apps/daiku-fixtures") != "core" {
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
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	for _, dep := range goList(t, "-deps", module+"/apps/daiku") {
		for _, m := range markdownModules {
			if dep == m || strings.HasPrefix(dep, m+"/") {
				t.Errorf("apps/daiku links %s", dep)
			}
		}
	}
}

func goList(t *testing.T, args ...string) []string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %v: %v", args, err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

func TestImportsStayInsideTheAllowlist(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	pkgs := goList(t, "-f", "{{.ImportPath}}", module+"/internal/...", module+"/apps/daiku", module+"/apps/daiku-tui/...")
	if len(pkgs) < 20 {
		t.Fatalf("found only %d packages: %v", len(pkgs), pkgs)
	}
	for _, pkg := range pkgs {
		k := kind(pkg)
		// A tui package is checked on its direct imports in this module, and on
		// every third-party package it reaches (the module allowlist).
		direct := map[string]bool{}
		if k == "tui" {
			for _, tags := range []string{"", "panictest"} {
				for _, imp := range goList(t, "-tags", tags, "-f", `{{join .Imports "\n"}}{{"\n"}}{{join .TestImports "\n"}}{{"\n"}}{{join .XTestImports "\n"}}`, pkg) {
					direct[imp] = true
				}
			}
		}
		for _, test := range []bool{false, true} {
			args := []string{"-deps", "-f", "{{.ImportPath}} {{.Standard}}"}
			if k == "tui" {
				args = append(args, "-tags", "panictest")
			}
			if test {
				args = append(args, "-test")
			}
			for _, line := range goList(t, append(args, pkg)...) {
				// Test variants print as "path [path.test]", and test mains as "path.test".
				fields := strings.Fields(line)
				if len(fields) < 2 {
					continue
				}
				dep := strings.TrimSuffix(fields[0], ".test")
				std := fields[len(fields)-1] == "true"
				if k == "tui" && strings.HasPrefix(dep, module+"/") && !direct[dep] {
					continue // reached through a package it may import
				}
				if !allowed(k, dep, std, test) {
					t.Errorf("%s (%s, test=%v) imports %s", pkg, k, test, dep)
				}
			}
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
