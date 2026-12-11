package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Every print goes through Stdout or Stderr, so ADR-0008 applies to all of it.
func TestNoDirectPrintsOutsideOutputGo(t *testing.T) {
	var files []string
	for _, dir := range []string{".", filepath.Join("..", "..", "apps", "daiku")} {
		m, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	banned := map[string]map[string]bool{
		"os":  {"Stdout": true, "Stderr": true},
		"fmt": {"Print": true, "Printf": true, "Println": true},
	}
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || filepath.Base(f) == "output.go" {
			continue
		}
		checked++
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && banned[id.Name][sel.Sel.Name] {
				t.Errorf("%s: %s.%s: use Stdout or Stderr (output.go)", fset.Position(sel.Pos()), id.Name, sel.Sel.Name)
			}
			return true
		})
	}
	if checked < 5 {
		t.Fatalf("checked only %d files", checked)
	}
}

func TestTextOutputShowsControlCharacters(t *testing.T) {
	root := workspace(t)
	if code := runSource(root, []string{"new", "--title", "Fix \x1b[2J login"}); code != 0 {
		t.Fatalf("source new = %d", code)
	}
	code, out := captureStdout(t, func() int {
		defer Flush()
		return runSource(root, []string{"list"})
	})
	if code != 0 {
		t.Fatalf("source list = %d", code)
	}
	if strings.ContainsRune(out, 0x1b) {
		t.Errorf("output holds a raw ESC: %q", out)
	}
	if !strings.Contains(out, `\x1b`) {
		t.Errorf("output lacks the escape: %q", out)
	}
}
