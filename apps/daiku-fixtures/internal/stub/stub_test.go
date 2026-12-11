package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/testbin"
)

var stubBin string

func TestMain(m *testing.M) {
	code := func() int {
		defer testbin.Cleanup()
		var err error
		stubBin, err = testbin.Build("github.com/btdstudio/daiku/apps/daiku-fixtures/internal/stub", "daiku-fixtures-stub")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return m.Run()
	}()
	os.Exit(code)
}

// runStub runs the built stub in cwd and returns stdout, stderr and the exit code.
func runStub(t *testing.T, cwd string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(stubBin, args...)
	cmd.Dir = cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	text := func(b *bytes.Buffer) string { return strings.ReplaceAll(b.String(), "\r\n", "\n") }
	return text(&stdout), text(&stderr), code
}

func TestStepsRunInOrder(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runStub(t, dir,
		"print", "one", ";", "eprint", "two", ";", "write", "a/b.txt", "hi", ";", "mkdir",
		"empty", ";", "print", "three", ";", "exit", "3", ";", "print", "never")
	if stdout != "one\nthree\n" {
		t.Errorf("stdout %q", stdout)
	}
	if stderr != "two\n" {
		t.Errorf("stderr %q", stderr)
	}
	if code != 3 {
		t.Errorf("exit %d", code)
	}
	b, err := os.ReadFile(filepath.Join(dir, "a/b.txt"))
	if err != nil || string(b) != "hi" {
		t.Errorf("a/b.txt %q, %v", b, err)
	}
	if info, err := os.Stat(filepath.Join(dir, "empty")); err != nil || !info.IsDir() {
		t.Errorf("empty: %v", err)
	}
}

func TestTimeStepsHaveISOShapes(t *testing.T) {
	dir := t.TempDir()
	stdout, _, code := runStub(t, dir, "now", ";", "today")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	all := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	ts := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$`)
	day := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	if len(all) != 2 || !ts.MatchString(all[0]) || !day.MatchString(all[1]) {
		t.Fatalf("lines %q", all)
	}
	if !strings.HasPrefix(all[0], all[1]) && !(all[0] < all[1]) {
		t.Errorf("%q, %q", all[0], all[1])
	}
}

func TestUnknownStepExits2(t *testing.T) {
	dir := t.TempDir()
	_, stderr, code := runStub(t, dir, "bogus")
	if code != 2 {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(stderr, "unknown step") {
		t.Errorf("stderr %q", stderr)
	}
}
