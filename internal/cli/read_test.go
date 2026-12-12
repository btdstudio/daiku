package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/artifacts"
)

// readJSON runs `daiku read ... --json` in dir and returns the code, the
// envelope and stderr.
func readJSON(t *testing.T, dir string, args ...string) (int, envelope, string) {
	t.Helper()
	code, out, errOut := runBoth(t, dir, append([]string{"read"}, append(args, "--json")...)...)
	return code, parse(t, out), errOut
}

func dataString(t *testing.T, e envelope) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(e.Data, &s); err != nil {
		t.Fatalf("data %s: %v", e.Data, err)
	}
	return s
}

func putFile(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadJSONBarePath(t *testing.T) {
	root := workspace(t)
	putFile(t, root, "notes/a.md", []byte("hello\n"))
	putFile(t, root, "notes/empty.md", nil)
	putFile(t, root, "notes/bom.md", []byte("\xef\xbb\xbfhi"))
	putFile(t, root, "notes/cap.txt", bytes.Repeat([]byte("a"), 1<<20))
	putFile(t, root, "notes/over.txt", bytes.Repeat([]byte("a"), 1<<20+1))
	putFile(t, root, "notes/bad.txt", []byte("ok \xff\xfe"))
	f, err := os.Create(filepath.Join(root, "notes", "big.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(64 << 20); err != nil {
		t.Fatal(err)
	}
	f.Close()

	for _, tc := range []struct {
		path, want string
	}{
		{"notes/a.md", "hello\n"},
		{"notes/empty.md", ""},
		{"notes/bom.md", "\xef\xbb\xbfhi"},
	} {
		code, e, errOut := readJSON(t, root, tc.path)
		if code != 0 || errOut != "" || e.Error != nil || dataString(t, e) != tc.want {
			t.Errorf("%s: code=%d err=%q env=%+v", tc.path, code, errOut, e)
		}
	}
	code, e, _ := readJSON(t, root, "notes/cap.txt")
	if code != 0 || len(dataString(t, e)) != 1<<20 {
		t.Errorf("exact cap: code=%d", code)
	}

	for _, tc := range []struct{ path, kind, msg, bytes string }{
		{"notes/over.txt", "TooLarge", "file too large to show (1.0 MiB)", "1048577"},
		{"notes/big.bin", "TooLarge", "file too large to show (64.0 MiB)", "67108864"},
		{"notes/bad.txt", "NotText", "file is not UTF-8 text", ""},
		{"../outside", "ReadOutside", "", ""},
		{"notes/missing", "CannotRead", "", ""},
	} {
		code, out, errOut := runBoth(t, root, "read", tc.path, "--json")
		e := parse(t, out)
		if code != 1 || errOut != "" || e.Error == nil || e.Error.Kind != tc.kind {
			t.Errorf("%s: code=%d err=%q out=%s", tc.path, code, errOut, out)
			continue
		}
		if tc.msg != "" && e.Error.Message != tc.msg {
			t.Errorf("%s: message %q", tc.path, e.Error.Message)
		}
		if has := strings.Contains(out, `"bytes"`); has != (tc.bytes != "") || (has && !strings.Contains(out, `"bytes": `+tc.bytes)) {
			t.Errorf("%s: bytes in %s", tc.path, out)
		}
	}
}

func TestTooLargeRounding(t *testing.T) {
	for _, tc := range []struct {
		size int64
		want string
	}{
		{1<<20 + 1, "1.0"},
		{2 << 20, "2.0"},
		{1<<20 + 52428, "1.0"},
		{1<<20 + 52429, "1.1"},
		{10<<20 - 1, "10.0"},
		{1536 << 10, "1.5"},
	} {
		if got := tooLargeMessage(tc.size); got != "file too large to show ("+tc.want+" MiB)" {
			t.Errorf("%d: %s", tc.size, got)
		}
	}
}

func TestReadJSONUsage(t *testing.T) {
	root := workspace(t)
	for _, args := range [][]string{
		{},
		{"--change", "1-auth-flow"},
		{"--change"},
		{"--ticket"},
		{"--change", "1-auth-flow", "--ticket", "x"},
		{"a", "b"},
		{"--bogus", "a"},
		{"--ticket", "--ticket", "a"},
	} {
		code, e, errOut := readJSON(t, root, args...)
		if code != 1 || errOut != "" || e.Error == nil || e.Error.Kind != "Usage" || e.Error.Message != usageLine("read") {
			t.Errorf("%v: code=%d err=%q env=%+v", args, code, errOut, e)
		}
	}
}

func TestReadJSONChange(t *testing.T) {
	root := workspace(t)
	writeChangeFile(t, root, "functional-spec.md", "# spec\n")
	writeChangeFile(t, root, "notes.txt", "n\n")
	list, _, err := artifacts.List(root, Env, "1-auth-flow")
	if err != nil || len(list.Artifacts) == 0 || len(list.Other) == 0 {
		t.Fatalf("listing %+v: %v", list, err)
	}
	for _, p := range []string{list.Artifacts[0].Path, list.Other[0]} {
		code, e, errOut := readJSON(t, root, "--change", "1-auth-flow", p)
		if code != 0 || errOut != "" || dataString(t, e) == "" {
			t.Errorf("%s: code=%d err=%q env=%+v", p, code, errOut, e)
		}
	}
	code, e, _ := readJSON(t, root, "--change", "1-auth-flow", "nope.md")
	if code != 1 || e.Error.Kind != "NotAnArtifact" || e.Error.Message != "nope.md isn't a file of 1-auth-flow" {
		t.Errorf("not listed: %+v", e.Error)
	}
	code, e, _ = readJSON(t, root, "--change", "9-nope", "x")
	if code != 1 || e.Error.Kind != "UnknownChange" {
		t.Errorf("unknown change: %+v", e.Error)
	}
}

func TestReadJSONChangeEscapedAndAmbiguous(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("control characters are not valid in Windows file names")
	}
	root := workspace(t)
	dir := filepath.ToSlash(filepath.Join("plan", "specs", "1-auth-flow"))
	esc := dir + "/a\x1bb.txt"
	putFile(t, root, esc, []byte("esc\n"))
	shownPath := shown(esc)
	if shownPath == esc {
		t.Fatalf("not escaped: %q", shownPath)
	}
	code, e, _ := readJSON(t, root, "--change", "1-auth-flow", shownPath)
	if code != 0 || dataString(t, e) != "esc\n" {
		t.Errorf("escaped path: code=%d %+v", code, e)
	}
	// A file named like the escaped form collides with it.
	putFile(t, root, shownPath, []byte("plain\n"))
	code, e, _ = readJSON(t, root, "--change", "1-auth-flow", shownPath)
	if code != 1 || e.Error.Kind != "AmbiguousArtifact" || e.Error.Message != shownPath+" names more than one file of 1-auth-flow" {
		t.Errorf("ambiguous: code=%d %+v", code, e.Error)
	}
}

func TestReadJSONTicket(t *testing.T) {
	root := citeWorkspace(t)
	newTicket(t, root, "story", "Login", "--repo", "app")
	rel := filepath.ToSlash(strings.TrimPrefix(ticketPath(root, "S-0001"), root+string(filepath.Separator)))
	code, e, errOut := readJSON(t, root, "--ticket", rel)
	if code != 0 || errOut != "" || !strings.Contains(dataString(t, e), "Login") {
		t.Errorf("ticket: code=%d err=%q env=%+v", code, errOut, e)
	}
	code, e, _ = readJSON(t, root, "--ticket", "plan/specs/1-auth-flow/tickets/S-9999.md")
	if code != 1 || e.Error.Kind != "NotATicket" ||
		e.Error.Message != "daiku: plan/specs/1-auth-flow/tickets/S-9999.md isn't a ticket of this workspace" {
		t.Errorf("not a ticket: %+v", e.Error)
	}
}

func TestReadJSONTicketAmbiguous(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("control characters are not valid in Windows file names")
	}
	root := citeWorkspace(t)
	newTicket(t, root, "story", "Login", "--repo", "app")
	body, err := os.ReadFile(ticketPath(root, "S-0001"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.ToSlash(filepath.Dir(strings.TrimPrefix(ticketPath(root, "S-0001"), root+string(filepath.Separator))))
	esc := dir + "/S-0002\x1b.md"
	putFile(t, root, esc, body)
	code, e, _ := readJSON(t, root, "--ticket", shown(esc))
	if code != 0 || !strings.Contains(dataString(t, e), "Login") {
		t.Errorf("escaped ticket: code=%d %+v", code, e)
	}
	// A ticket named like the escaped form collides with it.
	putFile(t, root, shown(esc), body)
	code, e, _ = readJSON(t, root, "--ticket", shown(esc))
	if code != 1 || e.Error.Kind != "AmbiguousTicket" || e.Error.Message != shown(esc)+" names more than one ticket" {
		t.Errorf("ambiguous: code=%d %+v", code, e.Error)
	}
}

func TestReadJSONEscape(t *testing.T) {
	root := workspace(t)
	putFile(t, root, "c.txt", []byte("a\x1bb\n"))
	code, out, errOut := runBoth(t, root, "read", "c.txt", "--json", "--escape")
	if code != 0 || errOut != "" || strings.Contains(out, "\x1b") || !strings.Contains(out, `\\x1b`) && !strings.Contains(out, `\\u001b`) && !strings.Contains(out, `\\e`) {
		t.Errorf("escape: code=%d err=%q out=%q", code, errOut, out)
	}
}

func TestReadText(t *testing.T) {
	root := workspace(t)
	putFile(t, root, "c.txt", []byte("a\x1bb\n"))
	putFile(t, root, "bad.txt", []byte("\xff"))
	code, out, errOut := runBoth(t, root, "read", "c.txt")
	Flush()
	if code != 0 || errOut != "" || strings.Contains(out, "\x1b") || !strings.HasPrefix(out, "a") || !strings.HasSuffix(out, "b\n") || len(out) <= len("a\x1bb\n") {
		t.Errorf("text: code=%d err=%q out=%q", code, errOut, out)
	}
	code, out, errOut = runBoth(t, root, "read", "bad.txt")
	if code != 1 || out != "" || errOut != "file is not UTF-8 text\n" {
		t.Errorf("failure: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runBoth(t, root, "read", "../x")
	if code != 1 || out != "" || !strings.Contains(errOut, "outside the workspace") {
		t.Errorf("outside: code=%d out=%q err=%q", code, out, errOut)
	}
	// --escape is an ordinary extra argument without --json.
	code, out, errOut = runBoth(t, root, "read", "c.txt", "--escape")
	if code != 1 || out != "" || strings.TrimSpace(errOut) != usageLine("read") {
		t.Errorf("--escape: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runBoth(t, root, "read")
	if code != 1 || strings.TrimSpace(errOut) != usageLine("read") {
		t.Errorf("no path: code=%d err=%q", code, errOut)
	}
}
