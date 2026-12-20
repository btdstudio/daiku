package terminal

import (
	"reflect"
	"testing"
)

func TestPickShell(t *testing.T) {
	list := "# comment\n\n/bin/sh\n  /bin/bash  \n#/bin/fish\n/usr/bin/with space\n"
	both := func(p string) bool { return p == "/bin/zsh" || p == "/bin/sh" }
	onlySh := func(p string) bool { return p == "/bin/sh" }
	for _, c := range []struct {
		name, env, list string
		exists          func(string) bool
		want            string
	}{
		{"absolute listed", "/bin/sh", list, both, "/bin/sh"},
		{"listed with spaces", "/bin/bash", list, both, "/bin/bash"},
		{"env with spaces", " /bin/sh ", list, both, "/bin/sh"},
		{"listed with a space in the path", "/usr/bin/with space", list, both, "/usr/bin/with space"},
		{"commented out", "/bin/fish", list, both, "/bin/zsh"},
		{"relative", "sh", "sh\n", both, "/bin/zsh"},
		{"unlisted", "/bin/dash", list, both, "/bin/zsh"},
		{"empty", "", list, both, "/bin/zsh"},
		{"zsh fallback", "", "", both, "/bin/zsh"},
		{"sh fallback when zsh is missing", "/bin/dash", list, onlySh, "/bin/sh"},
		{"sh fallback when nothing exists", "", "", func(string) bool { return false }, "/bin/sh"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := PickShell(c.env, c.list, c.exists); got != c.want {
				t.Fatalf("PickShell = %q, want %q", got, c.want)
			}
		})
	}
}

func TestShellEnv(t *testing.T) {
	in := []string{
		"PATH=/usr/bin",
		"SHELL=/bin/fish",
		"HOME=/home/a",
		"TERM=dumb",
		"DAIKU_BIN=/x/daiku",
		"DAIKU_APP_MEASURE_ROOT=/m",
		"DAIKU_APP_OTHER=1",
		"FRONTEND_DEVSERVER_URL=http://localhost:5173",
		"COLORTERM=no",
		"TERM_PROGRAM=other",
		"DAIKU_HOME=/keep",
		"LANG=en_US.UTF-8",
	}
	want := []string{
		"PATH=/usr/bin",
		"HOME=/home/a",
		"DAIKU_HOME=/keep",
		"LANG=en_US.UTF-8",
		"SHELL=/bin/sh",
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"TERM_PROGRAM=daiku",
	}
	if got := ShellEnv(in, "/bin/sh"); !reflect.DeepEqual(got, want) {
		t.Fatalf("ShellEnv =\n%q\nwant\n%q", got, want)
	}
	extra := []string{"SHELL=/bin/sh", "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=daiku"}
	for _, empty := range [][]string{nil, {}} {
		got := ShellEnv(empty, "/bin/sh")
		if got == nil || !reflect.DeepEqual(got, extra) {
			t.Fatalf("ShellEnv(empty) = %q, want %q", got, extra)
		}
	}
}

func TestShellSpec(t *testing.T) {
	env := []string{"PATH=/bin", "SHELL=/bin/bash", "DAIKU_APP_X=1"}
	exists := func(string) bool { return true }
	s := ShellSpec("/work", 0, 5000, env, "/bin/bash\n", exists)
	if s.Program != "/bin/bash" || s.Argv0 != "-bash" || s.Args != nil || s.Dir != "/work" {
		t.Fatalf("spec = %+v", s)
	}
	if s.Cols != 80 || s.Rows != 1000 {
		t.Fatalf("size = %dx%d, want 80x1000", s.Cols, s.Rows)
	}
	want := []string{"PATH=/bin", "SHELL=/bin/bash", "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=daiku"}
	if !reflect.DeepEqual(s.Env, want) {
		t.Fatalf("env = %q, want %q", s.Env, want)
	}
	// An unlisted $SHELL falls back, and SHELL is the shell we run.
	s = ShellSpec("/work", 100, 30, env, "", exists)
	if s.Program != "/bin/zsh" || s.Argv0 != "-zsh" || s.Cols != 100 || s.Rows != 30 {
		t.Fatalf("fallback spec = %+v", s)
	}
	if s.Env[len(s.Env)-4] != "SHELL=/bin/zsh" {
		t.Fatalf("env = %q", s.Env)
	}
}
