package cli

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// hangLimit is how long a test waits before it calls something a hang.
const hangLimit = 20 * time.Second

// watching is a running `daiku watch --json` with its stdin and stdout piped.
type watching struct {
	t     *testing.T
	stdin *os.File
	lines chan string
	code  chan int
}

func startWatch(t *testing.T, dir string, args ...string) *watching {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	chdir(t, dir)
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origIn, origOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inR, outW
	w := &watching{t: t, stdin: inW, lines: make(chan string, 100), code: make(chan int, 1)}
	go func() {
		sc := bufio.NewScanner(outR)
		for sc.Scan() {
			w.lines <- sc.Text()
		}
		close(w.lines)
	}()
	go func() {
		c := Run(append([]string{"watch"}, args...))
		outW.Close()
		w.code <- c
		close(w.code) // so the cleanup doesn't wait after finish has read it
	}()
	t.Cleanup(func() {
		inW.Close()
		select {
		case <-w.code:
		case <-time.After(hangLimit):
		}
		os.Stdin, os.Stdout = origIn, origOut
		inR.Close()
		outR.Close()
	})
	return w
}

func (w *watching) next() string {
	w.t.Helper()
	select {
	case l, ok := <-w.lines:
		if !ok {
			w.t.Fatal("stdout closed")
		}
		return l
	case <-time.After(hangLimit):
		w.t.Fatal("no line")
	}
	return ""
}

// until reads lines until one contains want.
func (w *watching) until(want string) string {
	w.t.Helper()
	var seen []string
	for {
		select {
		case l, ok := <-w.lines:
			if !ok {
				w.t.Fatalf("stdout closed; saw %q", seen)
			}
			if strings.Contains(l, want) {
				return l
			}
			seen = append(seen, l)
		case <-time.After(hangLimit):
			w.t.Fatalf("no line with %s; saw %q", want, seen)
		}
	}
}

// finish closes stdin and checks the exit code and that nothing else is written.
func (w *watching) finish() {
	w.t.Helper()
	w.stdin.Close()
	select {
	case c := <-w.code:
		if c != 0 {
			w.t.Errorf("exit %d", c)
		}
	case <-time.After(hangLimit):
		w.t.Fatal("watch did not stop at stdin EOF")
	}
	if l, ok := <-w.lines; ok {
		w.t.Errorf("line after stdin closed: %s", l)
	}
}

func TestWatchJSONFlow(t *testing.T) {
	root := newRoot(t)
	putFile(t, root, ".daiku/settings.json", []byte(`{"adrDir":"docs/adr"}`))
	putFile(t, root, "plan/specs/1-x/tickets/S-1.md", []byte("a"))
	putFile(t, root, "docs/adr/.keep", nil)
	w := startWatch(t, root, "--json")
	if got, want := w.next(), `{"schema":1,"data":{"changed":[],"reloadAll":true}}`; got != want {
		t.Fatalf("first line %s", got)
	}
	putFile(t, root, "plan/specs/1-x/tickets/S-1.md", []byte("b"))
	w.until(`{"kind":"ticket","id":"S-1","change":"1-x"}`)
	putFile(t, root, "STATE.json", []byte("{}"))
	w.until(`{"kind":"state"}`)
	putFile(t, root, "docs/adr/0001-x.md", []byte("x"))
	w.until(`{"kind":"adr"}`)
	if err := os.RemoveAll(filepath.Join(root, "plan", "specs")); err != nil {
		t.Fatal(err)
	}
	w.until(`"reloadAll":true`)
	w.finish()
}

func TestWatchJSONEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("control characters are not valid in Windows names")
	}
	root := newRoot(t)
	putFile(t, root, "plan/specs/1-x/tickets/S-1.md", []byte("a"))
	w := startWatch(t, root, "--json", "--escape")
	w.next()
	putFile(t, root, "plan/specs/1-x\x1by/tickets/S-\x1b2.md", []byte("a"))
	l := w.until("S-")
	var v struct {
		Data struct {
			Changed []struct {
				Kind   string `json:"kind"`
				ID     string `json:"id"`
				Change string `json:"change"`
			} `json:"changed"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(l), &v); err != nil {
		t.Fatalf("%s: %v", l, err)
	}
	if strings.ContainsRune(l, 0x1b) {
		t.Errorf("raw escape in %q", l)
	}
	found := false
	for _, c := range v.Data.Changed {
		if c.Kind == "ticket" && c.ID == `S-\x1b2` && c.Change == `1-x\x1by` {
			found = true
		}
	}
	if !found {
		t.Errorf("line %s", l)
	}
	w.finish()
}

func TestWatchUsageErrors(t *testing.T) {
	root := newRoot(t)
	for _, args := range [][]string{{"watch", "x", "--json"}, {"watch", "--json", "--bogus"}} {
		code, out, errOut := runBoth(t, root, args...)
		e := parse(t, out)
		if code != 1 || e.Error == nil || e.Error.Kind != "Usage" || errOut != "" {
			t.Errorf("%v: code %d out %s err %q", args, code, out, errOut)
		}
	}
	code, out, errOut := runBoth(t, root, "watch")
	if code != 1 || out != "" || errOut != "usage: daiku watch --json\n" {
		t.Errorf("text: code %d out %q err %q", code, out, errOut)
	}
}
