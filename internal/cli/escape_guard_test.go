package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/btdstudio/daiku/internal/text"
)

// The escape guard (S-0041 design, "Reflective copy"): with --escape, no JSON
// read form may leave a character that text.Display would change. A view type
// that marshals from an unexported field would escape nothing, and this fails.

// guardWorkspace is the case's shared workspace, or "".
func guardWorkspace(toml string) string {
	for _, line := range strings.Split(toml, "\n") {
		if rest, ok := strings.CutPrefix(line, "workspace = "); ok {
			return strings.Trim(rest, `"`)
		}
	}
	return ""
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		name := d.Name()
		if name == ".fixture-keep" {
			return nil
		}
		dst := filepath.Join(to, strings.TrimSuffix(rel, ".fixture"))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

const hostile = "\x1b[2J\u202e\u2028x"

// hostilize adds names holding control characters to a copied workspace: a
// clone of every change, extra files in every change folder and extra tickets.
func hostilize(t *testing.T, root string) {
	t.Helper()
	sp := filepath.Join(root, "STATE.json")
	if data, err := os.ReadFile(sp); err == nil {
		var st map[string]any
		if json.Unmarshal(data, &st) == nil {
			if ch, ok := st["changes"].(map[string]any); ok {
				for name, v := range ch {
					ch[name+hostile] = v
				}
				out, _ := json.Marshal(st)
				if err := os.WriteFile(sp, out, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	var dirs, tickets []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir() && strings.Count(rel, "/") == 2 && strings.HasPrefix(rel, "plan/0"):
			dirs = append(dirs, p)
		case d.IsDir() && strings.HasPrefix(rel, "plan/specs/") && strings.Count(rel, "/") == 2:
			dirs = append(dirs, p)
		case d.IsDir() && strings.HasPrefix(rel, "build/") && strings.Contains(rel, "/changes/") && strings.Count(rel, "/") == 3:
			dirs = append(dirs, p)
		case !d.IsDir() && strings.Contains(rel, "/tickets/") && strings.HasSuffix(rel, ".md"):
			tickets = append(tickets, p)
		}
		return nil
	})
	for _, d := range dirs {
		if err := os.WriteFile(filepath.Join(d, "a"+hostile+".md"), []byte("x"+hostile), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range tickets {
		data, _ := os.ReadFile(p)
		dst := strings.TrimSuffix(p, ".md") + hostile + ".md"
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// assertEscaped fails when out is not valid JSON or holds a character Display
// would change.
func assertEscaped(t *testing.T, label, out string) {
	t.Helper()
	if !json.Valid([]byte(out)) {
		t.Errorf("%s: not valid JSON: %.200q", label, out)
		return
	}
	if !utf8.ValidString(out) || text.Display(out, text.Document) != out {
		t.Errorf("%s: output holds a character Display would escape: %.300q", label, out)
	}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			if text.Display(x, text.Document) != x {
				t.Errorf("%s: string %.100q would change", label, x)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for k, e := range x {
				walk(k)
				walk(e)
			}
		}
	}
	var v any
	if err := json.Unmarshal([]byte(out), &v); err == nil {
		walk(v)
	}
}

func TestEscapeGuardEveryJSONCase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("control characters are not valid in Windows names")
	}
	list, err := os.ReadFile("../../fixtures/go-json-passing.txt")
	if err != nil {
		t.Fatal(err)
	}
	ok, errs := 0, 0
	for _, name := range strings.Fields(string(list)) {
		if strings.HasPrefix(name, "#") || !strings.Contains(name, "-") {
			continue
		}
		dir := filepath.Join("../../fixtures/json-cases", name)
		raw, err := os.ReadFile(filepath.Join(dir, "case.toml"))
		if err != nil {
			continue // a comment word
		}
		ws, cargs := guardWorkspace(string(raw)), caseArgs(t, string(raw))
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			t.Setenv("HOME", t.TempDir())
			root := t.TempDir()
			if ws != "" {
				copyDir(t, filepath.Join("../../fixtures/workspaces", ws, "tree"), root)
			}
			if _, err := os.Stat(filepath.Join(dir, "before")); err == nil {
				copyDir(t, filepath.Join(dir, "before"), root)
			}
			if err := os.MkdirAll(filepath.Join(root, ".daiku"), 0o755); err != nil {
				t.Fatal(err)
			}
			hostilize(t, root)
			args := strings.Split(strings.NewReplacer("{ROOT}", root).Replace(strings.Join(cargs, "\x00")), "\x00")
			_, out, _ := runBoth(t, root, append(args, "--escape")...)
			assertEscaped(t, name, out)
			var e envelope
			if json.Unmarshal([]byte(out), &e) == nil && e.Error == nil {
				ok++
			} else {
				errs++
			}
		})
	}
	t.Logf("%d cases succeeded, %d failed under the hostile workspace", ok, errs)
	if ok < 20 {
		t.Errorf("only %d cases succeeded: the hostile workspace breaks too many", ok)
	}
}

// Each distinct read form once, with names and file contents holding controls.
func TestEscapeGuardReadForms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("control characters are not valid in Windows names")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	copyDir(t, "../../fixtures/workspaces/plan-published/tree", root)
	hostilize(t, root)
	putFile(t, root, "notes"+hostile+".md", []byte("text "+hostile+"\r\n\r"))
	putFile(t, root, "bad.bin", []byte("ok \xff\xfe"+hostile))
	putFile(t, root, "big.txt", []byte(strings.Repeat("x", 1<<20+1)))
	const rd = "plan/01_research/1-auth-flow/"
	shown := text.Display("a"+hostile+".md", text.Document)
	tshown := text.Display("S-0002"+hostile+".md", text.Document)
	forms := map[string][]string{
		"bare":           {"read", "notes" + hostile + ".md"},
		"bare shown":     {"read", text.Display("notes"+hostile+".md", text.Document)},
		"not text":       {"read", "bad.bin"},
		"too large":      {"read", "big.txt"},
		"outside":        {"read", "../x" + hostile},
		"change hit":     {"read", "--change", "1-auth-flow", rd + shown},
		"change miss":    {"read", "--change", "1-auth-flow", rd + "nope" + hostile},
		"change unknown": {"read", "--change", "nope" + hostile, "x.md"},
		"ticket hit":     {"read", "--ticket", "plan/specs/1-auth-flow/tickets/" + tshown},
		"ticket miss":    {"read", "--ticket", "nope" + hostile},
		"usage":          {"read", "--ticket", "--change", "x" + hostile, "y"},
	}
	for name, args := range forms {
		_, out, _ := runBoth(t, root, append(args, "--json", "--escape")...)
		assertEscaped(t, name, out)
		if strings.TrimSpace(out) == "" {
			t.Errorf("%s: no output", name)
		}
	}
}
