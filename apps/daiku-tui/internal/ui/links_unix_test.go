//go:build !windows

package ui

import (
	"fmt"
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

// The title link follows the execute bit when a reload finds the same bytes,
// and nothing else in the pane changes. It follows with new bytes too.
func TestTitleLinkFollowsExecBit(t *testing.T) {
	formats := []struct {
		ext  string
		body func(int) string
	}{{"txt", lines}, {"json", jsonArray}, {"md", items}}
	for _, f := range formats {
		for _, links := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s links %v", f.ext, links), func(t *testing.T) {
				m, root := linkModel(t, 100, 30)
				m.host.Links = links
				rel := "docs/x." + f.ext
				abs := filepath.Join(root, filepath.FromSlash(rel))
				writeFile(t, root, rel, f.body(60))
				openFile(m, key(rel))
				m.top().off = 9
				linked := pane(m)
				plain := strings.ReplaceAll(oscOpen.ReplaceAllString(linked, ""), oscClose, "")
				if got := strings.Contains(linked, titleSeq(abs)); got != links {
					t.Fatalf("first open: title link %v, want %v", got, links)
				}
				reload := func(when string, mode os.FileMode, same bool) {
					t.Helper()
					if err := os.Chmod(abs, mode); err != nil {
						t.Fatal(err)
					}
					msgs := held(m.reload(false))
					if got := skipped(msgs); got != same {
						t.Fatalf("%s: skipped the same bytes: %v, want %v", when, got, same)
					}
					deliver(m, msgs)
				}
				reload("executable", 0o755, true)
				samePane(t, m, plain, "executable")
				reload("not executable", 0o644, true)
				samePane(t, m, linked, "not executable")
				writeFile(t, root, rel, f.body(59))
				reload("new text, executable", 0o755, false)
				if strings.Contains(pane(m), "\x1b]8;") {
					t.Error("new text, executable: the title has a link")
				}
			})
		}
	}
}
