package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The lint keeps terminal text inside internal/shown (D4, D15). It parses every
// .go file under apps/daiku-tui, whatever its build tags, and reads syntax only.
//
// Rules, each with a planted violation in TestLintPlanted:
//  1. shown.Lit gets a string literal or a const.
//  2. In internal/ui non-test files, no func param or result has type string.
//  3. lipgloss, x/ansi, glamour, chroma and internal/text are imported only by
//     internal/shown.
//  4. Outside main.go, no os.Stdout, os.Stderr, fmt.Print* or println.
//  5. shown.Frame is called only in internal/ui/view.go.
//  6. How a string leaves shown: Plain only in test files, Fprintln only in
//     main.go, Panic only inside ui's rethrow.
//  7. No selector named WithImageProtocol, WithRemoteImages or
//     WithEnvironmentConfig in any file, tests and build-tagged ones included.
//  9. Outside internal/shown, no non-test string literal holds an OSC
//     introducer (ESC ] or U+009D), so OSC 8 is written only by shown.

const (
	shownPath  = "github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	textPath   = "github.com/btdstudio/daiku/internal/text"
	lipglossPf = "charm.land/lipgloss/"
	ansiPath   = "github.com/charmbracelet/x/ansi"
	glamourPf  = "charm.land/glamour/"
	chromaPf   = "github.com/alecthomas/chroma/"
)

// writeFuncs are os functions that change the file system.
var writeFuncs = map[string]bool{
	"Create": true, "OpenFile": true, "WriteFile": true, "Chmod": true,
	"Remove": true, "RemoveAll": true, "Rename": true, "Mkdir": true,
	"MkdirAll": true, "Truncate": true, "Symlink": true, "Link": true,
	"Lchown": true, "Chown": true, "Chtimes": true,
}

// bannedOptions are Glamour options that read the environment or the network.
var bannedOptions = map[string]bool{
	"WithImageProtocol":     true,
	"WithRemoteImages":      true,
	"WithEnvironmentConfig": true,
}

// stringAllow lists func signatures in internal/ui that may use a plain
// string, as "file:func". Each entry needs a reason.
var stringAllow = map[string]string{
	// The workspace root path: a lookup value that is never drawn, and its only
	// caller (main) and tests pass os.Getwd and temp paths.
	"model.go:New":      "workspace root path, a lookup value",
	"live.go:StartLive": "workspace root path, a lookup value, as model.go:New",
}

// lintSources checks files (slash paths relative to apps/daiku-tui) and
// returns one message per violation.
func lintSources(files map[string]string) []string {
	fset := token.NewFileSet()
	parsed := map[string]*ast.File{}
	var out []string
	consts := map[string]map[string]bool{} // dir -> package-level const names
	for name, src := range files {
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			out = append(out, name+": "+err.Error())
			continue
		}
		parsed[name] = f
		dir := path.Dir(name)
		if consts[dir] == nil {
			consts[dir] = map[string]bool{}
		}
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
				for _, s := range g.Specs {
					for _, n := range s.(*ast.ValueSpec).Names {
						consts[dir][n.Name] = true
					}
				}
			}
		}
	}
	names := make([]string, 0, len(parsed))
	for n := range parsed {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		out = append(out, lintFile(fset, name, parsed[name], consts[path.Dir(name)])...)
	}
	return out
}

func lintFile(fset *token.FileSet, name string, f *ast.File, pkgConsts map[string]bool) []string {
	var out []string
	bad := func(n ast.Node, rule int, msg string) {
		out = append(out, name+":"+strconv.Itoa(fset.Position(n.Pos()).Line)+": rule "+strconv.Itoa(rule)+": "+msg)
	}
	isTest := strings.HasSuffix(name, "_test.go")
	inShown := strings.HasPrefix(name, "internal/shown/")
	inUI := strings.HasPrefix(name, "internal/ui/")

	local := map[string]string{} // local import name -> path
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		n := path.Base(p)
		if strings.HasSuffix(p, "/v2") {
			n = path.Base(strings.TrimSuffix(p, "/v2"))
		}
		if imp.Name != nil {
			n = imp.Name.Name
		}
		local[n] = p
		if !inShown && (strings.HasPrefix(p, lipglossPf) || p == ansiPath || strings.HasPrefix(p, ansiPath+"/") || p == textPath || strings.HasPrefix(p, glamourPf) || strings.HasPrefix(p, chromaPf)) {
			bad(imp, 3, "imports "+p+" outside internal/shown")
		}
	}
	// pkgSel returns the selector name when e is <import of pkg>.Name.
	pkgSel := func(e ast.Expr, pkg string) string {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			return ""
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || id.Obj != nil || local[id.Name] != pkg {
			return ""
		}
		return sel.Sel.Name
	}

	var funcs []string // enclosing FuncDecl names
	var walk func(n ast.Node) bool
	walk = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if inUI && !isTest {
				checkStrings(n.Name.Name, n.Type, name, stringAllow, func(m string) { bad(n, 2, m) })
			}
			funcs = append(funcs, n.Name.Name)
			if n.Body != nil {
				ast.Inspect(n.Body, walk)
			}
			funcs = funcs[:len(funcs)-1]
			return false
		case *ast.BasicLit:
			if n.Kind == token.STRING && !inShown && !isTest {
				if v, err := strconv.Unquote(n.Value); err == nil && (strings.Contains(v, "\x1b]") || strings.Contains(v, "\u009d")) {
					bad(n, 9, "string literal holds an OSC introducer outside internal/shown")
				}
			}
		case *ast.FuncLit:
			if inUI && !isTest {
				checkStrings("func literal", n.Type, name, stringAllow, func(m string) { bad(n, 2, m) })
			}
		case *ast.SelectorExpr:
			if bannedOptions[n.Sel.Name] {
				bad(n, 7, "names "+n.Sel.Name)
			}
			if isTest {
				return true
			}
			if id, ok := n.X.(*ast.Ident); ok && id.Obj == nil && local[id.Name] == "os" && writeFuncs[n.Sel.Name] {
				bad(n, 8, "calls os."+n.Sel.Name)
			}
			if !strings.HasSuffix(name, "main.go") || strings.Contains(name, "/") {
				if id, ok := n.X.(*ast.Ident); ok && id.Obj == nil {
					switch local[id.Name] + "." + n.Sel.Name {
					case "os.Stdout", "os.Stderr":
						bad(n, 4, "names "+id.Name+"."+n.Sel.Name)
					case "fmt.Print", "fmt.Printf", "fmt.Println":
						bad(n, 4, "calls "+id.Name+"."+n.Sel.Name)
					}
				}
			}
		case *ast.CallExpr:
			if id, ok := n.Fun.(*ast.Ident); ok && id.Obj == nil && (id.Name == "println" || id.Name == "print") && !isTest {
				if strings.Contains(name, "/") || name != "main.go" {
					bad(n, 4, "calls builtin "+id.Name)
				}
			}
			if inShown {
				return true
			}
			if pkgSel(n.Fun, shownPath) == "Lit" && len(n.Args) == 1 {
				switch a := n.Args[0].(type) {
				case *ast.BasicLit:
					if a.Kind != token.STRING {
						bad(n, 1, "Lit of a non-string literal")
					}
				case *ast.Ident:
					if !(a.Obj != nil && a.Obj.Kind == ast.Con) && !pkgConsts[a.Name] {
						bad(n, 1, "Lit of "+a.Name+", not a const")
					}
				default:
					bad(n, 1, "Lit of an expression; pass a literal or a const")
				}
			}
			if isTest {
				return true
			}
			switch pkgSel(n.Fun, shownPath) {
			case "Frame":
				if name != "internal/ui/view.go" {
					bad(n, 5, "Frame called outside internal/ui/view.go")
				}
			case "Plain":
				bad(n, 6, "Plain is for test files")
			case "Fprintln":
				if name != "main.go" {
					bad(n, 6, "Fprintln called outside main.go")
				}
			case "Panic":
				if !(inUI && len(funcs) > 0 && funcs[len(funcs)-1] == "rethrow") {
					bad(n, 6, "Panic called outside ui's rethrow")
				}
			}
		}
		return true
	}
	// Calls in package-level var initialisers are covered by Inspect too.
	for _, d := range f.Decls {
		ast.Inspect(d, walk)
	}
	return out
}

// checkStrings reports a plain string (also *string, []string, ...string) in a
// func type's params or results.
func checkStrings(fn string, ft *ast.FuncType, file string, allow map[string]string, report func(string)) {
	if _, ok := allow[path.Base(file)+":"+fn]; ok {
		return
	}
	hasString := func(fl *ast.FieldList) bool {
		if fl == nil {
			return false
		}
		for _, field := range fl.List {
			found := false
			ast.Inspect(field.Type, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && id.Name == "string" {
					found = true
				}
				return true
			})
			if found {
				return true
			}
		}
		return false
	}
	if hasString(ft.Params) || hasString(ft.Results) {
		report(fn + " takes or returns a plain string; use a named type or shown.Shown")
	}
}

func readSources(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			files[filepath.ToSlash(p)] = string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestLintSources(t *testing.T) {
	files := readSources(t)
	if len(files) < 15 {
		t.Fatalf("found only %d files", len(files))
	}
	for _, v := range lintSources(files) {
		t.Error(v)
	}
}

// TestLintPlanted proves each rule fires on an in-memory violation, and that a
// clean file does not.
func TestLintPlanted(t *testing.T) {
	const hdr = "package ui\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"" + shownPath + "\"\n)\nvar _ = fmt.Sprint\nvar _ = os.Args\nvar _ = shown.Lit\n"
	cases := []struct {
		name, file, src string
		rule            string // "" means no violation
	}{
		{"variable to Lit", "internal/ui/a.go", hdr + "func f(x int) { v := \"a\"; _ = shown.Lit(v) }", "rule 1"},
		{"concatenation to Lit", "internal/ui/a.go", hdr + "func f() { _ = shown.Lit(\"a\" + \"b\") }", "rule 1"},
		{"const to Lit", "internal/ui/a.go", hdr + "const c = \"x\"\nfunc f() { _ = shown.Lit(c) }", ""},
		{"literal to Lit", "internal/ui/a.go", hdr + "func f() { _ = shown.Lit(\"x\") }", ""},
		{"string param", "internal/ui/a.go", hdr + "func f(s string) {}", "rule 2"},
		{"string result", "internal/ui/a.go", hdr + "func f() string { return \"\" }", "rule 2"},
		{"slice of string", "internal/ui/a.go", hdr + "func f(s ...string) {}", "rule 2"},
		{"string param in a tagged file", "internal/ui/p.go", "//go:build panictest\n" + hdr + "func f(s string) {}", "rule 2"},
		{"named type param", "internal/ui/a.go", hdr + "type key string\nfunc f(k key) {}", ""},
		{"string param in a test", "internal/ui/a_test.go", hdr + "func f(s string) {}", ""},
		{"lipgloss import", "internal/ui/a.go", "package ui\nimport _ \"charm.land/lipgloss/v2\"\n", "rule 3"},
		{"x/ansi import", "main.go", "package main\nimport _ \"github.com/charmbracelet/x/ansi\"\n", "rule 3"},
		{"internal/text import", "internal/ui/a.go", "package ui\nimport _ \"" + textPath + "\"\n", "rule 3"},
		{"lipgloss in shown", "internal/shown/a.go", "package shown\nimport _ \"charm.land/lipgloss/v2\"\n", ""},
		{"glamour import in ui", "internal/ui/a.go", "package ui\nimport _ \"charm.land/glamour/v2\"\n", "rule 3"},
		{"chroma import in main", "main.go", "package main\nimport _ \"github.com/alecthomas/chroma/v2\"\n", "rule 3"},
		{"glamour import in shown", "internal/shown/a.go", "package shown\nimport _ \"charm.land/glamour/v2\"\n", ""},
		{"WithImageProtocol in shown", "internal/shown/a.go", "package shown\nfunc f() { _ = g.WithImageProtocol }", "rule 7"},
		{"WithRemoteImages in ui", "internal/ui/a.go", "package ui\nfunc f() { _ = g.WithRemoteImages }", "rule 7"},
		{"WithEnvironmentConfig in a test", "internal/shown/a_test.go", "package shown\nfunc f() { _ = g.WithEnvironmentConfig() }", "rule 7"},
		{"WithEnvironmentConfig in a tagged file", "main.go", "//go:build x\npackage main\nfunc f() { _ = g.WithEnvironmentConfig() }", "rule 7"},
		{"os.Stdout", "internal/ui/a.go", hdr + "func f() { os.Stdout.WriteString(\"x\") }", "rule 4"},
		{"os.Stderr", "internal/shown/a.go", hdr + "func f() { _ = os.Stderr }", "rule 4"},
		{"fmt.Println", "internal/ui/a.go", hdr + "func f() { fmt.Println(\"x\") }", "rule 4"},
		{"println builtin", "internal/ui/a.go", hdr + "func f() { println(\"x\") }", "rule 4"},
		{"os.Stdout in main.go", "main.go", hdr + "func f() { _ = os.Stdout }", ""},
		{"Frame outside view.go", "internal/ui/a.go", hdr + "func f() { _ = shown.Frame(nil, 1, 1) }", "rule 5"},
		{"Frame in view.go", "internal/ui/view.go", hdr + "func f() { _ = shown.Frame(nil, 1, 1) }", ""},
		{"Plain in non-test", "internal/ui/a.go", hdr + "func f() { _ = shown.Plain(\"\") }", "rule 6"},
		{"Plain in test", "internal/ui/a_test.go", hdr + "func f() { _ = shown.Plain(\"\") }", ""},
		{"Fprintln outside main", "internal/ui/a.go", hdr + "func f() { _ = shown.Fprintln(nil, shown.Lit(\"x\")) }", "rule 6"},
		{"Fprintln in main", "main.go", hdr + "func f() { _ = shown.Fprintln(nil, shown.Lit(\"x\")) }", ""},
		{"Panic outside rethrow", "internal/ui/a.go", hdr + "func f() { _ = shown.Panic(1) }", "rule 6"},
		{"os.WriteFile", "internal/ui/a.go", hdr + "func f() { _ = os.WriteFile(\"x\", nil, 0) }", "rule 8"},
		{"os.Remove in main", "main.go", hdr + "func f() { _ = os.Remove(\"x\") }", "rule 8"},
		{"os.Chtimes", "internal/shown/a.go", hdr + "func f() { _ = os.Chtimes(\"x\", nil, nil) }", "rule 8"},
		{"os.WriteFile in a test", "internal/ui/a_test.go", hdr + "func f() { _ = os.WriteFile(\"x\", nil, 0) }", ""},
		{"OSC in ui, hex escape", "internal/ui/a.go", hdr + "var o = \"\\x1b]8;;http://x\\x1b\\\\\"", "rule 9"},
		{"OSC in ui, octal escape", "internal/ui/a.go", hdr + "var o = \"\\033]8;;\"", "rule 9"},
		{"OSC in ui, raw string", "internal/ui/a.go", hdr + "var o = `\x1b]8;;`", "rule 9"},
		{"OSC in main", "main.go", hdr + "const o = \"a\\x1b]0;t\"", "rule 9"},
		{"C1 OSC in ui", "internal/ui/a.go", hdr + "var o = \"\\u009d8;;\"", "rule 9"},
		{"OSC in shown", "internal/shown/a.go", hdr + "var o = \"\\x1b]8;;\"", ""},
		{"OSC in a ui test", "internal/ui/a_test.go", hdr + "var o = \"\\x1b]8;;\"", ""},
		{"CSI in ui", "internal/ui/a.go", hdr + "var o = \"\\x1b[31m\"", ""},
		{"Panic in rethrow", "internal/ui/model.go", hdr + "func rethrow() { _ = shown.Panic(1) }", ""},
	}
	for _, c := range cases {
		got := lintSources(map[string]string{c.file: c.src})
		switch {
		case c.rule == "" && len(got) > 0:
			t.Errorf("%s: unexpected %v", c.name, got)
		case c.rule != "" && !strings.Contains(strings.Join(got, "\n"), c.rule):
			t.Errorf("%s: want %s, got %v", c.name, c.rule, got)
		}
	}
	// A const declared in another file of the package counts.
	got := lintSources(map[string]string{
		"internal/ui/a.go": hdr + "func f() { _ = shown.Lit(msg) }",
		"internal/ui/b.go": "package ui\nconst msg = \"x\"\n",
	})
	if len(got) > 0 {
		t.Errorf("const from a sibling file: %v", got)
	}
}
