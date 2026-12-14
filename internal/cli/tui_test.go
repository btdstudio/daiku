package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/env/envtest"
)

// fakeViewer writes a stand-in daiku-tui into dir and returns its path.
func fakeViewer(t *testing.T, dir string) string {
	t.Helper()
	name, body, mode := "daiku-tui", "#!/bin/sh\n", os.FileMode(0o755)
	if runtime.GOOS == "windows" {
		name, body = "daiku-tui.exe", ""
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

// fakeSelf writes a stand-in daiku into dir and returns its path.
func fakeSelf(t *testing.T, dir string) string {
	t.Helper()
	name := "daiku"
	if runtime.GOOS == "windows" {
		name = "daiku.exe"
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// onPath makes dir the whole PATH.
func onPath(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".EXE")
	}
}

// realPath resolves symlinks so paths compare equal (macOS temp dirs).
func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestFindViewerBeside(t *testing.T) {
	onPath(t, t.TempDir())
	dir := t.TempDir()
	self := fakeSelf(t, dir)
	want := fakeViewer(t, dir)
	got, ok := findViewer(self)
	if !ok || realPath(t, got) != realPath(t, want) {
		t.Fatalf("findViewer = %q, %v; want %q", got, ok, want)
	}
}

func TestFindViewerPathOnly(t *testing.T) {
	bin := t.TempDir()
	want := fakeViewer(t, bin)
	onPath(t, bin)
	self := fakeSelf(t, t.TempDir())
	got, ok := findViewer(self)
	if !ok || realPath(t, got) != realPath(t, want) {
		t.Fatalf("findViewer = %q, %v; want %q", got, ok, want)
	}
}

func TestFindViewerBesideWinsOverPath(t *testing.T) {
	bin := t.TempDir()
	fakeViewer(t, bin)
	onPath(t, bin)
	dir := t.TempDir()
	self := fakeSelf(t, dir)
	want := fakeViewer(t, dir)
	got, ok := findViewer(self)
	if !ok || realPath(t, got) != realPath(t, want) {
		t.Fatalf("findViewer = %q, %v; want %q", got, ok, want)
	}
}

func TestFindViewerNone(t *testing.T) {
	onPath(t, t.TempDir())
	self := fakeSelf(t, t.TempDir())
	if got, ok := findViewer(self); ok {
		t.Fatalf("findViewer = %q, true; want not found", got)
	}
}

func TestFindViewerEmptySelfUsesPath(t *testing.T) {
	bin := t.TempDir()
	want := fakeViewer(t, bin)
	onPath(t, bin)
	got, ok := findViewer("")
	if !ok || realPath(t, got) != realPath(t, want) {
		t.Fatalf("findViewer = %q, %v; want %q", got, ok, want)
	}
	onPath(t, t.TempDir())
	if got, ok := findViewer(""); ok {
		t.Fatalf("findViewer = %q, true; want not found", got)
	}
}

func TestFindViewerReturnsAbsolute(t *testing.T) {
	bin := t.TempDir()
	fakeViewer(t, bin)
	onPath(t, bin)
	got, ok := findViewer("")
	if !ok || !filepath.IsAbs(got) {
		t.Fatalf("findViewer = %q, %v; want an absolute path", got, ok)
	}
}

func TestFindViewerThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	onPath(t, t.TempDir())
	real := t.TempDir()
	target := fakeSelf(t, real)
	want := fakeViewer(t, real)
	link := filepath.Join(t.TempDir(), "daiku")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	got, ok := findViewer(link)
	if !ok || realPath(t, got) != realPath(t, want) {
		t.Fatalf("findViewer = %q, %v; want %q", got, ok, want)
	}
}

func TestFindViewerExeBeside(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	onPath(t, t.TempDir())
	dir := t.TempDir()
	self := fakeSelf(t, dir)
	want := fakeViewer(t, dir)
	got, ok := findViewer(self)
	if !ok || realPath(t, got) != realPath(t, want) {
		t.Fatalf("findViewer = %q, %v; want %q", got, ok, want)
	}
}

func TestFindViewerSkipsNonExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no mode bits on Windows")
	}
	onPath(t, t.TempDir())
	dir := t.TempDir()
	self := fakeSelf(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "daiku-tui"), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := findViewer(self); ok {
		t.Fatalf("findViewer = %q, true; want a non-executable file skipped", got)
	}
}

// execFails is a process whose Exec can't start the program.
type execFails struct{ env.Process }

func (execFails) Exec(env.Cmd) (int, error) { return 0, errors.New("no such file") }

// tuiEnv swaps in a scripted process and puts a fake viewer on PATH; it returns
// the process and the viewer's path.
func tuiEnv(t *testing.T) (*envtest.Process, string) {
	t.Helper()
	e, p := envtest.New(t)
	swapEnv(t, e)
	bin := t.TempDir()
	viewerPath := fakeViewer(t, bin)
	onPath(t, bin)
	return p, viewerPath
}

func TestRunTUIPassesArgsVerbatim(t *testing.T) {
	for _, args := range [][]string{{"a", "b"}, {"--version"}, {"--help"}, {"-h"}, {"--json"}, {"--", "x"}} {
		p, viewerPath := tuiEnv(t)
		p.Reply(env.Output{Code: 3})
		code, _ := captureStderr(t, func() int { return runTUI(args) })
		if code != 3 {
			t.Errorf("runTUI(%q) = %d, want 3", args, code)
		}
		if len(p.Calls) != 1 || len(p.Execed) != 1 {
			t.Fatalf("runTUI(%q): calls %v, execed %v; want one Exec", args, p.Calls, p.Execed)
		}
		c := p.Calls[0]
		if realPath(t, c.Program) != realPath(t, viewerPath) || c.Dir != "" || !reflect.DeepEqual(c.Args, args) {
			t.Errorf("runTUI(%q) ran %+v; want %s with the same args and no Dir", args, c, viewerPath)
		}
	}
}

func TestRunTUIHelpFlagBelongsToViewer(t *testing.T) {
	p, _ := tuiEnv(t)
	p.Reply(env.Output{})
	var out string
	code, _ := captureStderr(t, func() int {
		c, o := captureStdout(t, func() int { return Run([]string{"tui", "--help"}) })
		out = o
		return c
	})
	if code != 0 || out != "" {
		t.Errorf("Run tui --help = %d, stdout %q; want 0 and no daiku help", code, out)
	}
	if len(p.Execed) != 1 || !reflect.DeepEqual(p.Calls[0].Args, []string{"--help"}) {
		t.Errorf("calls %+v, execed %v; want one Exec with --help", p.Calls, p.Execed)
	}
}

func TestRunTUINotFound(t *testing.T) {
	e, p := envtest.New(t)
	swapEnv(t, e)
	onPath(t, t.TempDir())
	// The test binary has no daiku-tui beside it.
	var out string
	code, stderr := captureStderr(t, func() int {
		c, o := captureStdout(t, func() int { return runTUI([]string{"x"}) })
		out = o
		return c
	})
	if code != 1 || out != "" || stderr != "daiku-tui not found; reinstall daiku\n" {
		t.Errorf("runTUI = %d, stdout %q, stderr %q", code, out, stderr)
	}
	if len(p.Calls) != 0 {
		t.Errorf("Exec called: %v", p.Calls)
	}
}

func TestRunTUIExecError(t *testing.T) {
	e, _ := envtest.New(t)
	e.Process = execFails{e.Process}
	swapEnv(t, e)
	bin := t.TempDir()
	path := fakeViewer(t, bin)
	onPath(t, bin)
	code, stderr := captureStderr(t, func() int { return runTUI(nil) })
	want := "daiku tui: " + path + ": no such file\n"
	if code != 1 || stderr != want {
		t.Errorf("runTUI = %d, stderr %q", code, stderr)
	}
}
