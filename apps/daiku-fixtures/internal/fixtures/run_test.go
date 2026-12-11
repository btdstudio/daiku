package fixtures

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripsVerbatimDrivePrefixOnly(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`\\?\C:\Users\runneradmin\x`, `C:\Users\runneradmin\x`},
		{`\\?\d:\t`, `d:\t`},
		{`\\?\UNC\server\share`, `\\?\UNC\server\share`},
		{`\\?\C:`, `\\?\C:`},
		{`C:\already\plain`, `C:\already\plain`},
		{"/private/var/folders/x", "/private/var/folders/x"},
	} {
		if got := stripVerbatim(c.in); got != c.want {
			t.Errorf("stripVerbatim(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestLinksMustStayInsideBefore(t *testing.T) {
	for _, c := range []struct {
		target string
		depth  int
		want   bool
	}{
		{"a.txt", 0, true},
		{"sub/../a.txt", 0, true},
		{"./a", 0, true},
		{"../a.txt", 1, true},
		{"../a.txt", 0, false},
		{"sub/../../a", 0, false},
		{"../../x", 1, false},
		{"/etc/passwd", 0, false},
		{"/etc/passwd", 3, false},
	} {
		if got := linkStaysInside(c.target, c.depth); got != c.want {
			t.Errorf("linkStaysInside(%q, %d) = %v, want %v", c.target, c.depth, got, c.want)
		}
	}
}

func TestCopyTreeExpandsTextAndKeepsBinary(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	files := map[string][]byte{
		"t.json":    []byte(`{"p": "{ROOT}/x"}`),
		"b.bin":     {0xff, '{', 'R'},
		"plain.txt": []byte("{ROOT"),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(from, name), data, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	expand := func(s string) string { return strings.ReplaceAll(s, "{ROOT}", "/real") }
	if err := copyTree(from, to, "before", expand); err != nil {
		t.Fatal(err)
	}
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join(to, n))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("t.json"); got != `{"p": "/real/x"}` {
		t.Errorf("t.json %q", got)
	}
	if got := read("b.bin"); got != "\xff{R" {
		t.Errorf("b.bin %q", got)
	}
	if got := read("plain.txt"); got != "{ROOT" {
		t.Errorf("plain.txt %q", got)
	}
}

// Expanded paths use /, so they can sit in JSON and survive %q.
func TestExpandWritesPathsWithSlashes(t *testing.T) {
	sb, err := NewSandbox()
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()
	got := sb.Expand(`{"api": "{ROOT}", "h": "{HOME}/x", "c": "{CONFIG}"}`)
	if strings.Contains(got, `\`) {
		t.Fatalf("backslash in %s", got)
	}
	var v map[string]string
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatal(err)
	}
	if want := strings.ReplaceAll(sb.Root, `\`, "/"); v["api"] != want {
		t.Errorf("api %q, want %q", v["api"], want)
	}
}

func TestSandboxPathsHaveNoVerbatimPrefix(t *testing.T) {
	sb, err := NewSandbox()
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()
	for _, p := range []string{sb.Root, sb.Home, sb.Config} {
		if strings.HasPrefix(p, `\\?\`) {
			t.Errorf("verbatim prefix: %s", p)
		}
		if !filepath.IsAbs(p) || !isDir(p) {
			t.Errorf("not an absolute folder: %s", p)
		}
	}
}
