package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/version"
)

// The tests re-run the test binary as daiku-tui: with DAIKU_TUI_TEST_MAIN set,
// TestMain calls run and exits.
func TestMain(m *testing.M) {
	if os.Getenv("DAIKU_TUI_TEST_MAIN") == "1" {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func runIn(t *testing.T, dir string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "DAIKU_TUI_TEST_MAIN=1")
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return o.String(), e.String(), code
}

func noAltScreen(t *testing.T, outs ...string) {
	t.Helper()
	for _, s := range outs {
		if strings.Contains(s, "\x1b[?1049h") || strings.Contains(s, "\x1b") {
			t.Errorf("terminal sequence in output: %q", s)
		}
	}
}

func TestVersionAndHelp(t *testing.T) {
	dir := t.TempDir() // not a workspace: neither flag reads one
	o, e, code := runIn(t, dir, "--version")
	var want strings.Builder
	if err := shown.Fprintln(&want, shown.Show(version.String())); err != nil {
		t.Fatal(err)
	}
	if code != 0 || o != want.String() || e != "" {
		t.Errorf("--version: code %d out %q (want %q) err %q", code, o, want.String(), e)
	}
	o, e, code = runIn(t, dir, "--help")
	if code != 0 || !strings.Contains(o, "usage: daiku-tui") || e != "" {
		t.Errorf("--help: code %d out %q err %q", code, o, e)
	}
	noAltScreen(t, o, e)
}

func TestBogusArgument(t *testing.T) {
	o, e, code := runIn(t, t.TempDir(), "--bogus")
	if code != 1 || o != "" || !strings.Contains(e, "usage: daiku-tui") {
		t.Errorf("code %d out %q err %q", code, o, e)
	}
	_, _, code = runIn(t, t.TempDir(), "--version", "extra")
	if code != 1 {
		t.Errorf("extra argument: code %d", code)
	}
}

func TestNotAWorkspace(t *testing.T) {
	empty := t.TempDir()
	withDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(withDir, ".daiku", "settings.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{"empty": empty, "settings.json is a directory": withDir} {
		o, e, code := runIn(t, dir)
		if code != 1 || !strings.Contains(e, "is not a daiku workspace") {
			t.Errorf("%s: code %d err %q", name, code, e)
		}
		noAltScreen(t, o, e)
	}
}

func TestNotAWorkspaceEscapesFolderName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "evil\x1b[2Jdir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Skipf("filesystem refuses the name: %v", err)
	}
	o, e, code := runIn(t, dir)
	if code != 1 || !strings.Contains(e, `evil\x1b[2Jdir`) {
		t.Errorf("code %d err %q", code, e)
	}
	noAltScreen(t, o, e)
}

func TestScrubTeaEnv(t *testing.T) {
	t.Setenv("TEA_DEBUG", "x")
	t.Setenv("TEA_TRACE", "y")
	scrubTeaEnv()
	for _, k := range []string{"TEA_DEBUG", "TEA_TRACE"} {
		if _, ok := os.LookupEnv(k); ok {
			t.Errorf("%s still set", k)
		}
	}
}

func TestConfigDirIgnoresRelative(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "cfg")
	for _, c := range []struct{ in, want string }{{abs, abs}, {"rel/cfg", ""}, {"", ""}} {
		t.Setenv("XDG_CONFIG_HOME", c.in)
		if got := configDir(); got != c.want {
			t.Errorf("XDG_CONFIG_HOME=%q: got %q, want %q", c.in, got, c.want)
		}
	}
}
