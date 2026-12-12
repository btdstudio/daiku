package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/state"
)

// runBoth runs Run(args) in dir with stdout and stderr captured.
func runBoth(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	chdir(t, dir)
	code, stderr = captureStderr(t, func() int {
		c, out := captureStdout(t, func() int { return Run(args) })
		stdout = out
		return c
	})
	return code, stdout, stderr
}

type envelope struct {
	Schema int             `json:"schema"`
	Data   json.RawMessage `json:"data"`
	Error  *struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
	} `json:"error"`
}

func parse(t *testing.T, s string) envelope {
	t.Helper()
	var e envelope
	if err := json.Unmarshal([]byte(s), &e); err != nil || e.Schema != 1 {
		t.Fatalf("not an envelope: %q (%v)", s, err)
	}
	return e
}

func TestTakeFlags(t *testing.T) {
	rest, ok, esc := takeFlags([]string{"a", "--json", "b", "--json"})
	if !ok || esc || strings.Join(rest, " ") != "a b" {
		t.Errorf("%v %v %v", rest, ok, esc)
	}
	rest, ok, esc = takeFlags([]string{"--escape", "a", "--json", "--escape"})
	if !ok || !esc || strings.Join(rest, " ") != "a" {
		t.Errorf("%v %v %v", rest, ok, esc)
	}
	rest, ok, esc = takeFlags([]string{"a", "--escape"})
	if ok || esc || strings.Join(rest, " ") != "a --escape" {
		t.Errorf("%v %v %v", rest, ok, esc)
	}
}

func TestRunJSONLeavesNonReadFormsToTheTextPath(t *testing.T) {
	for _, args := range [][]string{
		{"tickets", "new", "x", "y", "--json"},
		{"tickets", "frob", "--json"},
		{"switch", "1-x", "--json"},
		{"repo", "frob", "--json"},
		{"source", "new", "--json"},
		{"adr", "frob", "--json"},
		{"idea", "new", "x", "--json"},
		{"gate", "intake", "--json"},
		{"status"},
	} {
		if _, ok := RunJSON(args[0], args[1:]); ok {
			t.Errorf("%v was handled", args)
		}
	}
}

func TestStrayJSONFlagIsAnOrdinaryArgument(t *testing.T) {
	root := workspace(t)
	code, out, errOut := runBoth(t, root, "tickets", "new", "x", "y", "--json")
	if code != 1 || out != "" || errOut == "" {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, _ := runBoth(t, root, "tickets", "frob", "--json"); code != 1 || out != "" {
		t.Errorf("tickets frob: code=%d out=%q", code, out)
	}
	_, _, errOut = runBoth(t, root, "tickets", "frob", "--json")
	if !strings.HasPrefix(errOut, "usage:\n  daiku tickets new") {
		t.Errorf("group usage on stderr = %q", errOut)
	}
}

func TestSwitchWithAChangeAndJSONSwitches(t *testing.T) {
	root := workspace(t)
	if code := runChange(root, []string{"new", "Second"}); code != 0 {
		t.Fatal(code)
	}
	code, out, _ := runBoth(t, root, "switch", "1-auth-flow", "--json")
	if code != 0 || !strings.Contains(out, "switched to 1-auth-flow") {
		t.Errorf("code=%d out=%q", code, out)
	}
	if got, _ := state.ReadActive(root); got != "1-auth-flow" {
		t.Errorf("active = %q", got)
	}
}

func TestHelpBeatsJSON(t *testing.T) {
	root := workspace(t)
	code, out, errOut := runBoth(t, root, "status", "--json", "--help")
	if code != 0 || !strings.HasPrefix(out, "usage: daiku status") || errOut != "" {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestJSONFailuresWriteOnlyToStdout(t *testing.T) {
	root := workspace(t)
	for _, tc := range []struct {
		args []string
		kind string
	}{
		{[]string{"status", "a", "b", "--json"}, "Usage"},
		{[]string{"artifacts", "9-nope", "--json"}, "UnknownChange"},
		{[]string{"artifacts", "--json"}, "Usage"},
		{[]string{"next", "x", "--json"}, "Usage"},
		{[]string{"adr", "show", "x", "--json"}, "Usage"},
		{[]string{"source", "show", "x", "--json"}, "Usage"},
		{[]string{"idea", "show", "0", "--json"}, "Usage"},
		{[]string{"tickets", "--json"}, "Usage"},
		{[]string{"pr", "--json"}, "Usage"},
		{[]string{"pr", "--template", "--json"}, "NoActiveBuild"},
	} {
		code, out, errOut := runBoth(t, root, tc.args...)
		e := parse(t, out)
		if code != 1 || errOut != "" || e.Error == nil || e.Error.Kind != tc.kind {
			t.Errorf("%v: code=%d err=%q out=%q", tc.args, code, errOut, out)
		}
	}
}

func TestJSONSuccessesWriteOnlyToStdout(t *testing.T) {
	root := workspace(t)
	for _, args := range [][]string{
		{"settings", "--json"}, {"status", "--json"}, {"switch", "--json"}, {"switch", "--all", "--json"},
		{"env", "--json"}, {"next", "--json"}, {"artifacts", "1-auth-flow", "--json"},
		{"tickets", "check", "--json"}, {"tickets", "list", "--json"}, {"source", "--json"},
		{"adr", "list", "--json"}, {"idea", "list", "--json"}, {"repo", "list", "--json"},
		{"references", "check", "--json"},
	} {
		code, out, errOut := runBoth(t, root, args...)
		e := parse(t, out)
		if code != 0 || errOut != "" || e.Error != nil || len(e.Data) == 0 {
			t.Errorf("%v: code=%d err=%q out=%q", args, code, errOut, out)
		}
	}
}

func TestVersionJSON(t *testing.T) {
	code, out := captureStdout(t, func() int {
		c, _ := RunJSON("version", []string{"--json"})
		return c
	})
	e := parse(t, out)
	if code != 0 || !strings.Contains(string(e.Data), `"version"`) {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestEscapeFlag(t *testing.T) {
	root := workspace(t)
	dir := filepath.Join(root, "plan", "specs", "1-auth-flow")
	if err := os.WriteFile(filepath.Join(dir, "a\x1bb.md"), []byte("x"), 0o644); err != nil {
		t.Skip("file name not allowed:", err)
	}
	// Success: the escape is on either side of --json.
	_, plain, _ := runBoth(t, root, "artifacts", "1-auth-flow", "--json")
	if !strings.Contains(plain, `\u001b`) {
		t.Fatalf("no ESC in plain output: %q", plain)
	}
	for _, args := range [][]string{
		{"artifacts", "1-auth-flow", "--json", "--escape"},
		{"artifacts", "--escape", "1-auth-flow", "--json"},
	} {
		code, out, errOut := runBoth(t, root, args...)
		parse(t, out)
		if code != 0 || errOut != "" || strings.Contains(out, `\u001b`) || !strings.Contains(out, `a\\x1bb.md`) {
			t.Errorf("%v: code=%d err=%q out=%q", args, code, errOut, out)
		}
	}
	// Failure: the message holds the raw name.
	for _, args := range [][]string{
		{"artifacts", "9-\x1b", "--json", "--escape"},
		{"artifacts", "--escape", "9-\x1b", "--json"},
	} {
		code, out, errOut := runBoth(t, root, args...)
		e := parse(t, out)
		if code != 1 || errOut != "" || e.Error == nil || e.Error.Kind != "UnknownChange" ||
			strings.Contains(out, `\u001b`) || !strings.Contains(e.Error.Message, `\x1b`) {
			t.Errorf("%v: code=%d err=%q out=%q", args, code, errOut, out)
		}
	}
	// The flag does not leak into the next read.
	_, out, _ := runBoth(t, root, "artifacts", "1-auth-flow", "--json")
	if out != plain {
		t.Errorf("escape leaked: %q", out)
	}
}

func TestEscapeWithoutJSONIsAnOrdinaryArgument(t *testing.T) {
	root := workspace(t)
	c1, o1, e1 := runBoth(t, root, "status", "a", "b")
	c2, o2, e2 := runBoth(t, root, "status", "a", "b", "--escape")
	if c1 != 1 || c2 != 1 || o1 != "" || o2 != "" || e1 == "" || e2 == "" {
		t.Errorf("%d %q %q / %d %q %q", c1, o1, e1, c2, o2, e2)
	}
}
