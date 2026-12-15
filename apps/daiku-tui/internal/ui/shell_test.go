package ui

import (
	"reflect"
	"testing"
)

func TestShellMethodPrecedence(t *testing.T) {
	all := map[method]func(*Host){
		viaTmux:    func(h *Host) { h.Tmux = "t" },
		viaZellij:  func(h *Host) { h.Zellij = "z" },
		viaRex:     func(h *Host) { h.RexBlock = "b" },
		viaWezTerm: func(h *Host) { h.WezTermPane = "1" },
	}
	order := []method{viaTmux, viaZellij, viaRex, viaWezTerm}
	for i, a := range order {
		for _, b := range order[i+1:] {
			var h Host
			all[a](&h)
			all[b](&h)
			if got := shellMethod(h); got != a {
				t.Errorf("%v with %v: got %v", a, b, got)
			}
		}
		var h Host
		all[a](&h)
		if got := shellMethod(h); got != a {
			t.Errorf("only %v: got %v", a, got)
		}
	}
	if got := shellMethod(Host{Nvim: "/tmp/nvim.sock"}); got != viaSuspend {
		t.Errorf("NVIM only: %v", got)
	}
	if got := shellMethod(Host{}); got != viaSuspend {
		t.Errorf("none: %v", got)
	}
	// Empty strings are unset: the next one decides.
	if got := shellMethod(Host{Tmux: "", Zellij: "", RexBlock: "b"}); got != viaRex {
		t.Errorf("empty skipped: %v", got)
	}
}

func TestSplitArgv(t *testing.T) {
	dirs := []Dir{"/w/d", "/w/a b/d", "/w/x\x1b[2Jy"}
	for _, d := range dirs {
		h := Host{RexBlock: "blk 1"}
		dir := string(d)
		want := map[method]Argv{
			viaTmux:    {"tmux", "split-window", "-h", "-c", dir},
			viaZellij:  {"zellij", "action", "new-pane", "--direction", "right", "--cwd", dir},
			viaRex:     {"rex", "split", "-b", "blk 1", "--split", "right", "-c", dir},
			viaWezTerm: {"wezterm", "cli", "split-pane", "--right", "--cwd", dir},
		}
		for m, w := range want {
			got := splitArgv(m, h, d)
			if !reflect.DeepEqual(got, w) {
				t.Errorf("%v %q: %q, want %q", m, dir, got, w)
			}
			if got[0] == "sh" || got[0] == "bash" || got[0] == "cmd" {
				t.Errorf("%v starts a shell: %q", m, got)
			}
			if toolOf(m) == "" || string(toolOf(m)) != got[0] {
				t.Errorf("%v tool %q, argv %q", m, toolOf(m), got[0])
			}
		}
	}
	if splitArgv(viaSuspend, Host{}, "/w") != nil || toolOf(viaSuspend) != "" {
		t.Error("suspend has a split")
	}
}

func TestShellArgv(t *testing.T) {
	cases := []struct {
		h    Host
		want Argv
	}{
		{Host{GOOS: "darwin", Shell: "/bin/zsh"}, Argv{"/bin/zsh"}},
		{Host{GOOS: "darwin"}, Argv{"/bin/sh"}},
		{Host{GOOS: "linux", Shell: "/usr/bin/fish", Comspec: "x"}, Argv{"/usr/bin/fish"}},
		{Host{GOOS: "linux"}, Argv{"/bin/sh"}},
		{Host{GOOS: "windows", Comspec: `C:\Windows\System32\cmd.exe`, Shell: "/bin/sh"}, Argv{`C:\Windows\System32\cmd.exe`}},
		{Host{GOOS: "windows", Shell: "/bin/sh"}, Argv{"cmd.exe"}},
	}
	for _, c := range cases {
		got := shellArgv(c.h)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.h, got, c.want)
		}
		if len(got) != 1 {
			t.Errorf("args given: %q", got)
		}
	}
}
