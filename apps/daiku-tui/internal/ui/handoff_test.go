package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNvimExpr(t *testing.T) {
	got, ok := nvimExpr("/w/a'b c|%.md")
	if !ok {
		t.Fatal("not ok")
	}
	want := vimExpr(`execute((winnr('#') == 0 ? 'belowright split' : 'wincmd p | drop') .. ' ' .. fnameescape('/w/a''b c|%.md'))`)
	if got != want {
		t.Errorf("got %s", got)
	}
	if !strings.Contains(string(got), "fnameescape(") {
		t.Error("no fnameescape")
	}
	for _, p := range []absPath{"/a\nb", "/a\x1bb", "/a\x7fb", "/a\x00b"} {
		if _, ok := nvimExpr(p); ok {
			t.Errorf("%q: ok", p)
		}
	}
}

func TestNvimArgv(t *testing.T) {
	got := nvimArgv("/tmp/s", "1 + 1")
	want := Argv{"nvim", "--server", "/tmp/s", "--remote-expr", "1 + 1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestWords(t *testing.T) {
	cases := []struct {
		in   envValue
		want Argv
		ok   bool
	}{
		{"vi -u NONE", Argv{"vi", "-u", "NONE"}, true},
		{`"C:\Program Files\ed.exe" -w`, Argv{`C:\Program Files\ed.exe`, "-w"}, true},
		{`a"b c"d`, Argv{"ab cd"}, true},
		{`'a "b" c' x`, Argv{`a "b" c`, "x"}, true},
		{"a\t\tb  c", Argv{"a", "b", "c"}, true},
		{`a\ b`, Argv{`a\`, "b"}, true},
		{`$HOME ~`, Argv{"$HOME", "~"}, true},
		{`""`, Argv{""}, true},
		{"", Argv{}, true},
		{" \t ", Argv{}, true},
		{`vi "a`, nil, false},
		{`vi 'a`, nil, false},
	}
	for _, c := range cases {
		got, ok := words(c.in)
		if ok != c.ok || (ok && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("%q: got %q %v, want %q %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestOpenerArgv(t *testing.T) {
	cases := []struct {
		goos osName
		abs  absPath
		want Argv
	}{
		{"darwin", "/w/a b.md", Argv{"open", "/w/a b.md"}},
		{"linux", "/w/a b.md", Argv{"xdg-open", "/w/a b.md"}},
		{"freebsd", "/w/x", Argv{"xdg-open", "/w/x"}},
		{"openbsd", "/w/x", Argv{"xdg-open", "/w/x"}},
		{"netbsd", "/w/x", Argv{"xdg-open", "/w/x"}},
		{"windows", `C:\w\a b.md`, Argv{"cmd", "/c", "start", "", `C:\w\a b.md`}},
	}
	for _, c := range cases {
		got, why := openerArgv(c.goos, c.abs)
		if why != refuseNone || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q %q", c.goos, got, why)
		}
	}
	for _, goos := range []osName{"plan9", "js", ""} {
		if got, why := openerArgv(goos, "/x"); got != nil || why == refuseNone {
			t.Errorf("%s: got %q %q", goos, got, why)
		}
	}
}

func TestOpenerWindowsRefusals(t *testing.T) {
	for _, c := range []string{"%", "^", "&", "|", "<", ">", "\n", "\x1b", "\x7f"} {
		got, why := openerArgv("windows", absPath(`C:\w\a`+c+`b`))
		if got != nil || why != refuseChars {
			t.Errorf("%q: got %q %q", c, got, why)
		}
	}
	// Other systems pass the same names through as one element.
	got, why := openerArgv("linux", "/w/a&b|c%d")
	if why != refuseNone || got[len(got)-1] != "/w/a&b|c%d" {
		t.Errorf("got %q %q", got, why)
	}
}

// AC23: no argv starts a shell, and cmd appears only as cmd /c start "".
func TestNoShell(t *testing.T) {
	paths := []absPath{"/w/a b", `C:\w\a b`, "/w/'x'"}
	for _, goos := range []osName{"darwin", "linux", "freebsd", "openbsd", "netbsd", "windows"} {
		for _, p := range paths {
			argv, _ := openerArgv(goos, p)
			if argv == nil {
				continue
			}
			switch argv[0] {
			case "sh", "bash", "zsh":
				t.Errorf("%s: shell %q", goos, argv)
			case "cmd":
				if !reflect.DeepEqual(argv[:4], Argv{"cmd", "/c", "start", ""}) || len(argv) != 5 || argv[4] != string(p) {
					t.Errorf("%s: cmd argv %q", goos, argv)
				}
			}
			if argv[len(argv)-1] != string(p) {
				t.Errorf("%s: path not last element: %q", goos, argv)
			}
		}
	}
	expr, _ := nvimExpr("/w/a")
	if a := nvimArgv("s", expr); a[0] != "nvim" {
		t.Errorf("nvim argv %q", a)
	}
}

// nvimEval runs expr in the Neovim at sock and returns its output.
func nvimEval(t *testing.T, sock, expr string) string {
	t.Helper()
	out, err := exec.Command("nvim", "--server", sock, "--remote-expr", expr).CombinedOutput()
	if err != nil {
		t.Fatalf("remote-expr %s: %v: %s", expr, err, out)
	}
	return strings.TrimSpace(string(out))
}

// AC12: a headless nvim opens exactly the named file and keeps the terminal.
func TestNvimHeadless(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file names with | are not legal on Windows")
	}
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("nvim not on PATH")
	}
	sockDir, err := os.MkdirTemp("", "nv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "s")
	cmd := exec.Command("nvim", "--clean", "--headless", "--listen", sock, "-c", "terminal")
	cmd.Env = append(os.Environ(), "HOME="+sockDir, "XDG_CONFIG_HOME="+sockDir, "XDG_DATA_HOME="+sockDir, "XDG_STATE_HOME="+sockDir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("nvim socket never appeared")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// The socket can exist a moment before nvim serves it.
	for {
		if out, err := exec.Command("nvim", "--server", sock, "--remote-expr", "1").CombinedOutput(); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("nvim not serving: %v: %s", err, out)
		}
		time.Sleep(20 * time.Millisecond)
	}

	dir := t.TempDir()
	first := filepath.Join(dir, `a'b c|%.md`)
	second := filepath.Join(dir, "other.md")
	for _, f := range []string{first, second} {
		if err := os.WriteFile(f, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	open := func(f string) {
		t.Helper()
		expr, ok := nvimExpr(absPath(f))
		if !ok {
			t.Fatal("expr refused")
		}
		nvimEval(t, sock, string(expr))
	}
	// Window buffer names, one per window, as a Vim list literal.
	names := `join(map(range(1, winnr('$')), 'fnamemodify(bufname(winbufnr(v:val)), ":p")'), "\n")`
	terms := `len(filter(map(range(1, winnr('$')), 'bufname(winbufnr(v:val))'), 'v:val =~# "^term://"'))`

	open(first)
	if got := nvimEval(t, sock, `fnamemodify(bufname('%'), ':p')`); got != first {
		t.Fatalf("current buffer %q, want %q", got, first)
	}
	if got := nvimEval(t, sock, `winnr('$')`); got != "2" {
		t.Fatalf("windows %s, want 2", got)
	}
	if got := nvimEval(t, sock, terms); got != "1" {
		t.Fatalf("terminal windows %s, want 1\n%s", got, nvimEval(t, sock, names))
	}

	// Back to the terminal window, then a second file lands in the other one.
	nvimEval(t, sock, `execute('wincmd p')`)
	if got := nvimEval(t, sock, `bufname('%') =~# '^term://'`); got != "1" {
		t.Fatalf("not in the terminal window")
	}
	open(second)
	if got := nvimEval(t, sock, `fnamemodify(bufname('%'), ':p')`); got != second {
		t.Fatalf("current buffer %q, want %q", got, second)
	}
	if got := nvimEval(t, sock, `winnr('$')`); got != "2" {
		t.Fatalf("windows %s, want 2", got)
	}
	if got := nvimEval(t, sock, terms); got != "1" {
		t.Fatalf("terminal windows %s, want 1", got)
	}
}
