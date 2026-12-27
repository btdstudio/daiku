package main

import (
	tea "charm.land/bubbletea/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/ui"
)

// openTestExt is the made-up file type TestOpenFileNeverRunsAProgram registers
// on Windows.
const openTestExt = ".daikutuitest"

// TestHostHelperProcess is the child the host tests start: HOST_HELPER picks
// "ok", "exit3", "sleep" or "opened". It does nothing in a normal run.
func TestHostHelperProcess(t *testing.T) {
	// A file of that type that holds this program was run: say so. This goes by
	// the file's name, so it can't fall through to the other tests.
	if exe, err := os.Executable(); err == nil && filepath.Ext(exe) == openTestExt {
		_ = os.WriteFile(exe+".ran", nil, 0o600)
		os.Exit(0)
	}
	switch os.Getenv("HOST_HELPER") {
	case "exit3":
		os.Exit(3)
	case "sleep":
		time.Sleep(3 * time.Second)
		os.Exit(0)
	case "ok":
		os.Exit(0)
	case "opened":
		// The app registered for openTestExt: record the path it got.
		p := os.Args[len(os.Args)-1]
		_ = os.WriteFile(p+".opened", []byte(p), 0o600)
		os.Exit(0)
	}
}

func helper() ui.Argv {
	return ui.Argv{os.Args[0], "-test.run=^TestHostHelperProcess$"}
}

func TestRun(t *testing.T) {
	t.Setenv("HOST_HELPER", "ok")
	if err := runArgv(helper()); err != nil {
		t.Errorf("exit 0: %v", err)
	}
	t.Setenv("HOST_HELPER", "exit3")
	if err := runArgv(helper()); err == nil {
		t.Error("exit 3: nil")
	}
	if err := runArgv(ui.Argv{"daiku-tui-no-such-program"}); err == nil {
		t.Error("missing program: nil")
	}
	if err := runArgv(nil); err == nil {
		t.Error("empty argv: nil")
	}
}

func TestRunTimeout(t *testing.T) {
	old := runTimeout
	runTimeout = 100 * time.Millisecond
	t.Cleanup(func() { runTimeout = old })
	t.Setenv("HOST_HELPER", "sleep")
	start := time.Now()
	err := runArgv(helper())
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("err %v", err)
	}
	if time.Since(start) > 2500*time.Millisecond {
		t.Errorf("took %v", time.Since(start))
	}
}

func TestStart(t *testing.T) {
	t.Setenv("HOST_HELPER", "sleep")
	start := time.Now()
	if err := startArgv(helper()); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Errorf("Start waited %v", d)
	}
	if err := startArgv(ui.Argv{"daiku-tui-no-such-program"}); err == nil {
		t.Error("missing program: nil")
	}
	if err := startArgv(nil); err == nil {
		t.Error("empty argv: nil")
	}
}

func TestForeground(t *testing.T) {
	h := systemHost()
	cb := func(err error) tea.Msg { return err }
	if c := h.Foreground(helper(), "", cb); c == nil {
		t.Error("nil cmd")
	}
	c := h.Foreground(nil, "", cb)
	if c == nil {
		t.Fatal("nil cmd for empty argv")
	}
	if msg := c(); msg == nil {
		t.Error("empty argv gave no error")
	}
}

func TestForegroundDir(t *testing.T) {
	d := t.TempDir()
	if c := foregroundCmd(helper(), ui.Dir(d)); c.Dir != d {
		t.Errorf("Dir = %q, want %q", c.Dir, d)
	}
	if c := foregroundCmd(helper(), ""); c.Dir != "" {
		t.Errorf("empty dir set Dir = %q", c.Dir)
	}
}

func TestLinksOn(t *testing.T) {
	cases := []struct {
		name string
		e    linkEnv
		want bool
	}{
		{"rex", linkEnv{termProgram: "rex"}, true},
		{"ghostty", linkEnv{termProgram: "ghostty"}, true},
		{"iterm", linkEnv{termProgram: "iTerm.app"}, true},
		{"wezterm", linkEnv{termProgram: "WezTerm"}, true},
		{"vscode", linkEnv{termProgram: "vscode"}, true},
		{"kitty", linkEnv{kittyWindow: "1"}, true},
		{"windows terminal", linkEnv{wtSession: "x"}, true},
		{"apple terminal", linkEnv{termProgram: "Apple_Terminal"}, false},
		{"case matters", linkEnv{termProgram: "Rex"}, false},
		{"unset", linkEnv{}, false},
		{"xterm", linkEnv{termProgram: "xterm"}, false},
		{"rex in tmux", linkEnv{termProgram: "rex", tmux: "/tmp/t,1,0"}, false},
		{"rex in zellij", linkEnv{termProgram: "rex", zellij: "0"}, false},
		{"kitty in tmux", linkEnv{kittyWindow: "1", tmux: "x"}, false},
		{"force on", linkEnv{override: "1"}, true},
		{"force on in tmux", linkEnv{override: "1", tmux: "x", zellij: "0"}, true},
		{"force off", linkEnv{termProgram: "rex", override: "0"}, false},
		{"invalid override, listed", linkEnv{termProgram: "rex", override: "yes"}, true},
		{"invalid override, unlisted", linkEnv{override: "yes"}, false},
		{"invalid override, tmux", linkEnv{termProgram: "rex", tmux: "x", override: "true"}, false},
	}
	for _, c := range cases {
		if got := linksOn(c.e); got != c.want {
			t.Errorf("%s: linksOn = %v, want %v", c.name, got, c.want)
		}
	}
}
