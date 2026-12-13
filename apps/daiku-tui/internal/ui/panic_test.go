package ui

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPanicTriggerOnlyInTaggedFile checks R43: the variable is named in
// panic_on.go only, and that file carries the tag.
func TestPanicTriggerOnlyInTaggedFile(t *testing.T) {
	entries, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range entries {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		if f == "panic_test.go" {
			continue
		}
		has := strings.Contains(src, "DAIKU_TUI_PANIC")
		switch {
		case f == "panic_on.go" && (!has || !strings.HasPrefix(src, "//go:build panictest\n")):
			t.Errorf("panic_on.go must name the variable and carry the tag")
		case f != "panic_on.go" && has:
			t.Errorf("%s names DAIKU_TUI_PANIC", f)
		case f == "panic_off.go" && !strings.HasPrefix(src, "//go:build !panictest\n"):
			t.Errorf("panic_off.go lacks its tag")
		}
	}
}

// TestDefaultBinaryHasNoTrigger builds daiku-tui without the tag and looks
// for the trigger in its symbols and bytes.
func TestDefaultBinaryHasNoTrigger(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a binary")
	}
	bin := filepath.Join(t.TempDir(), "daiku-tui")
	run := func(name string, args ...string) []byte {
		cmd := exec.Command(name, args...)
		cmd.Dir = filepath.Join("..", "..")
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return out
	}
	run("go", "build", "-buildvcs=false", "-o", bin, ".")
	if nm := run("go", "tool", "nm", bin); bytes.Contains(nm, []byte("panictest")) {
		t.Error("default binary has a panictest symbol")
	}
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"DAIKU_TUI_PANIC", "panictest:"} {
		if bytes.Contains(data, []byte(s)) {
			t.Errorf("default binary holds %q", s)
		}
	}
}
