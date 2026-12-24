package internal_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// guardedCalls are the os functions that open a file by name. On a named pipe
// they block, and a device can be endless.
var guardedCalls = []string{"ReadFile", "Open", "OpenFile", "WriteFile", "Create"}

// fileUse is one function's use of one of guardedCalls.
type fileUse struct {
	file, function, call string
}

// uncheckedFiles are the uses that don't go through workspace.ReadFile or
// workspace.WriteFile, each with why that's safe.
var uncheckedFiles = map[fileUse]string{
	// The check itself.
	{"internal/core/workspace/read.go", "ReadFile", "ReadFile"}:    "reads after CheckRegular",
	{"internal/core/workspace/write.go", "WriteFile", "WriteFile"}: "writes after CheckPath",
	{"internal/core/workspace/write.go", "OpenFile", "OpenFile"}:   "opens after CheckPath",

	// Files the person names on the command line, read as they are so that
	// <(command) works.
	{"internal/cli/tickets.go", "ticketsPull", "ReadFile"}:     "tickets pull <file>",
	{"internal/cli/cli.go", "runAdr", "ReadFile"}:              "adr new --file",
	{"internal/cli/ship.go", "runPR", "ReadFile"}:              "pr --body-file",
	{"internal/plan/estimate/export.go", "Export", "OpenFile"}: "estimate export --out; checkTarget refuses all but a regular file",

	// Reads with their own check.
	{"internal/core/artifacts/artifacts.go", "ReadTextCapped", "Open"}: "daiku read takes only a regular file (Lstat)",
	{"internal/build/ship/template.go", "readRepoTemplate", "Open"}:    "FindRepoTemplate takes only a regular file",
	{"internal/plan/estimate/export.go", "checkTarget", "ReadFile"}:    "reads after Lstat finds a regular file",

	// Writes behind another check.
	{"internal/core/changelog/changelog.go", "Append", "OpenFile"}:   "its caller, Store.Log, runs CheckPath first",
	{"internal/core/scaffold/scaffold.go", "writeFile", "WriteFile"}: "writes after the link check and CheckRegular",
	{"internal/icm/icm.go", "WriteAgents", "WriteFile"}:              "after a link check and workspace.ReadFile of the same file",
	{"internal/plan/idea/idea.go", "createFile", "OpenFile"}:         "O_EXCL opens nothing that exists",
}

// usedFiles are f's uses of guardedCalls, called or passed on, whatever name os
// is imported under. A dot import of os would hide them, so it's one too.
func usedFiles(fset *token.FileSet, f *ast.File, file string) (uses []fileUse, lines []int) {
	name := ""
	for _, imp := range f.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err != nil || path != "os" {
			continue
		}
		name = "os"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			uses = append(uses, fileUse{file, "", `import . "os"`})
			lines = append(lines, fset.Position(imp.Pos()).Line)
		}
	}
	for _, decl := range f.Decls {
		function := ""
		if fn, ok := decl.(*ast.FuncDecl); ok {
			function = fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || !slices.Contains(guardedCalls, sel.Sel.Name) {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == name {
				uses = append(uses, fileUse{file, function, sel.Sel.Name})
				lines = append(lines, fset.Position(sel.Pos()).Line)
			}
			return true
		})
	}
	return uses, lines
}

// TestFilesAreOpenedThroughTheCheck fails on a new unchecked read or write in
// the CLI or the viewer, and on an exception that no longer matches anything.
func TestFilesAreOpenedThroughTheCheck(t *testing.T) {
	fset := token.NewFileSet()
	found := map[fileUse]bool{}
	for _, root := range []string{"../internal", "../apps/daiku", "../apps/daiku-tui"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			uses, lines := usedFiles(fset, f, strings.TrimPrefix(filepath.ToSlash(p), "../"))
			for i, u := range uses {
				found[u] = true
				if _, ok := uncheckedFiles[u]; !ok {
					t.Errorf("%s:%d: os.%s in %s; use workspace.ReadFile or workspace.WriteFile (internal/core/workspace), or list it in uncheckedFiles with why", u.file, lines[i], u.call, u.function)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for u, reason := range uncheckedFiles {
		if !found[u] {
			t.Errorf("uncheckedFiles: no os.%s in %s of %s (%q); remove the entry", u.call, u.function, u.file, reason)
		}
	}
}

func TestUsedFilesSeesRenamedImports(t *testing.T) {
	for src, want := range map[string]string{
		`package p; import "os"; func f() { os.ReadFile("a") }`:             "[{x.go f ReadFile}]",
		`package p; import o "os"; func f() { func() { o.Create("a") }() }`: "[{x.go f Create}]",
		`package p; import "os"; var open = os.Open`:                        "[{x.go  Open}]",
		`package p; import . "os"`:                                          `[{x.go  import . "os"}]`,
		`package p; import "os"; func f() { os.Stat("a") }`:                 "[]",
		`package p; func f(os T) { os.Open("a") }`:                          "[]",
	} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "x.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		if uses, _ := usedFiles(fset, f, "x.go"); fmt.Sprint(uses) != want {
			t.Errorf("%s: %v, want %s", src, uses, want)
		}
	}
}
