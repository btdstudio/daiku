//go:build !windows

package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

// AC11: a special file (a FIFO) gets no title link, and is never opened.
func TestFileLinkFIFO(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "docs", "pipe.md"), 0o644); err != nil {
		t.Skipf("no mkfifo: %v", err)
	}
	if got := fileLink(absPath(root), "docs/pipe.md"); got != (shown.Target{}) {
		t.Error("a FIFO was linked")
	}
}

// AC21: a name with a backslash, and a name of exactly 255 bytes.
func TestFileLinkHostileNamesUnix(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, `docs/a\b.md`, "x")
	// The guards read a backslash as a separator, so this key has no link.
	if got := fileLink(absPath(root), `docs/a\b.md`); got != (shown.Target{}) {
		t.Error("a backslash name was linked")
	}
	name := strings.Repeat("n", 252) + ".md"
	if len(name) != 255 {
		t.Fatalf("name is %d bytes", len(name))
	}
	writeFile(t, root, "docs/"+name, "x")
	abs := filepath.Join(root, "docs", name)
	got := fileLink(absPath(root), key("docs/"+name))
	if got == (shown.Target{}) || got != shown.FileTarget(abs) {
		t.Fatalf("255-byte name: %v", got)
	}
	// Through the viewer: the frame holds the exact target and no raw control.
	m, root2 := linkModel(t, 120, 30)
	writeFile(t, root2, "docs/"+name, "# T\n")
	m.tabs[m.tab].targets[draftFile] = target{path: key("docs/" + name)}
	m.tabs[m.tab].sel = draftFile
	feed(m, enter(m))
	raw := m.View().Content
	onlyValidLinks(t, "255", raw)
	checkClean(t, "255", strings.ReplaceAll(oscOpen.ReplaceAllString(raw, ""), oscClose, ""))
	u, err := url.Parse(fileURL(filepath.Join(root2, "docs", name)))
	if err != nil || u.Path != filepath.Join(root2, "docs", name) {
		t.Errorf("target does not decode back: %v %v", u, err)
	}
	if !strings.Contains(raw, titleSeq(filepath.Join(root2, "docs", name))) && strings.Contains(raw, "\x1b]8;id=0;") {
		t.Error("the title link is not the validated target")
	}
}
