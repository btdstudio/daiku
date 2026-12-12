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

// kind is a package's role: core (the library), cli (the CLI and its main) or
// watch (the file watcher).
func kind(pkg string) string {
	rel := strings.TrimPrefix(pkg, module+"/")
	switch {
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
	} {
		if got := allowed(c.kind, c.dep, c.std, c.test); got != c.ok {
			t.Errorf("allowed(%s, %s, std=%v, test=%v) = %v", c.kind, c.dep, c.std, c.test, got)
		}
	}
	if kind(module+"/apps/daiku") != "cli" || kind(module+"/internal/cli") != "cli" ||
		kind(module+"/internal/watch") != "watch" || kind(module+"/internal/text") != "core" {
		t.Error("kind")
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
	pkgs := goList(t, "-f", "{{.ImportPath}}", module+"/internal/...", module+"/apps/daiku")
	if len(pkgs) < 20 {
		t.Fatalf("found only %d packages: %v", len(pkgs), pkgs)
	}
	for _, pkg := range pkgs {
		k := kind(pkg)
		for _, test := range []bool{false, true} {
			args := []string{"-deps", "-f", "{{.ImportPath}} {{.Standard}}"}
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
