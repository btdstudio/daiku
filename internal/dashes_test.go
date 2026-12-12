package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// dashData are the files whose string literals hold the em-dash as data (title
// separators, table cells, a marker), not as message prose.
var dashData = map[string]bool{
	"internal/plan/spec.go":                true,
	"internal/plan/adr/adr.go":             true,
	"internal/plan/overview/overview.go":   true,
	"internal/plan/overview/markers.go":    true,
	"internal/plan/plan.go":                true,
	"internal/plan/reference/reference.go": true,
}

// TestNoEmDashInMessages fails on an em-dash in a string literal outside the
// data files. Messages read `problem; remedy`. Comments are not checked.
func TestNoEmDashInMessages(t *testing.T) {
	const emDash = "\u2014"
	fset := token.NewFileSet()
	for _, root := range []string{"../internal", "../apps/daiku"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			rel := strings.TrimPrefix(filepath.ToSlash(p), "../")
			if dashData[rel] {
				return nil
			}
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				if s, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(s, emDash) {
					t.Errorf("%s: em-dash in a string literal; write `problem; remedy`", fset.Position(lit.Pos()))
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
