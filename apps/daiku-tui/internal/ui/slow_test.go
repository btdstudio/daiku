package ui

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

// blockRender swaps the render for one that waits until release is called,
// and lowers the deadline. release is safe to call twice.
func blockRender(t *testing.T) (calls *atomic.Int32, release func()) {
	t.Helper()
	oldR, oldD := renderMarkdown, renderDeadline
	calls = new(atomic.Int32)
	gate := make(chan struct{})
	var once sync.Once
	release = func() { once.Do(func() { close(gate) }) }
	renderMarkdown = func([]byte, int, bool) ([]shown.Shown, shown.Fallback) {
		calls.Add(1)
		<-gate
		return nil, shown.FbFailed
	}
	renderDeadline = 50 * time.Millisecond
	t.Cleanup(func() {
		release()
		waitIdle(t)
		renderMarkdown, renderDeadline = oldR, oldD
	})
	return calls, release
}

func waitIdle(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(2 * time.Minute); abandoned.Load() > 0; {
		if time.Now().After(end) {
			t.Fatal("an abandoned render never ended")
		}
		time.Sleep(time.Millisecond)
	}
}

// R22a.
func TestMarkdownSlowRender(t *testing.T) {
	m, _ := mdWorkspace(t, "docs/ok.md")
	oldR := renderMarkdown
	calls, release := blockRender(t)

	start := time.Now()
	feed(m, openPath(m, "docs/ok.md"))
	if d := time.Since(start); d > time.Second {
		t.Errorf("slow render took %v to show the note", d)
	}
	got := wrappedText(m.top())
	if got[0] != noteSlow || got[1] != "" || got[2] != "# Title" {
		t.Errorf("slow view: %q", got)
	}

	// While it still blocks, a second open goes straight to the plain view.
	start = time.Now()
	feed(m, openPath(m, "docs/ok.md"))
	if d := time.Since(start); d > 40*time.Millisecond {
		t.Errorf("second open took %v", d)
	}
	if got = wrappedText(m.top()); got[0] != noteSlow {
		t.Errorf("second view: %q", got)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("render called %d times, want 1", n)
	}

	// A resize also skips the render.
	if l := m.top(); l != nil && l.md {
		feed(m, m.reRender(l))
		if n := calls.Load(); n != 1 {
			t.Errorf("re-render called the render: %d", n)
		}
	}

	// Once the blocked render ends, the next open renders normally.
	release()
	waitIdle(t)
	renderMarkdown = oldR
	feed(m, openPath(m, "docs/ok.md"))
	l := m.top()
	if !strings.Contains(shownText(l), "▌") || strings.Contains(shownText(l), "Shown as plain") {
		t.Errorf("after release: %q", wrappedText(l))
	}
}

// A render that ends in time does not block the next one.
func TestMarkdownFastRendersNotBlocked(t *testing.T) {
	m, _ := mdWorkspace(t, "docs/ok.md")
	for i := 0; i < 3; i++ {
		feed(m, openPath(m, "docs/ok.md"))
		if got := wrappedText(m.top()); strings.Contains(strings.Join(got, ""), "Shown as plain") {
			t.Fatalf("open %d fell back: %q", i, got)
		}
	}
	if abandoned.Load() != 0 {
		t.Errorf("abandoned = %d", abandoned.Load())
	}
}

// A stale slow result is still dropped by its token.
func TestMarkdownSlowStaleToken(t *testing.T) {
	m, _ := mdWorkspace(t, "docs/ok.md", "docs/two.md")
	blockRender(t)
	c := openPath(m, "docs/ok.md")
	r := c() // the slow view, not yet delivered
	m.stack = nil
	feed(m, m.pushFile("docs/two.md")) // a newer read supersedes it
	before := wrappedText(m.top())
	m.Update(r)
	if got := wrappedText(m.top()); strings.Join(got, "|") != strings.Join(before, "|") {
		t.Errorf("stale result changed the view: %q", got)
	}
}

// The real render on a heading flood: the note within 2.5 s (R22a).
func TestMarkdownHeadingFlood(t *testing.T) {
	if raceOn {
		t.Skip("the abandoned render runs too long under -race")
	}
	m, root := mdWorkspace(t)
	body := strings.Repeat("# a\n", 16<<10) // 64 KiB
	writeFile(t, root, "docs/flood.md", body)
	start := time.Now()
	feed(m, openPath(m, "docs/flood.md"))
	d := time.Since(start)
	t.Logf("heading flood: %v", d)
	// The abandoned render may run on for a while; later tests need it gone.
	t.Cleanup(func() { waitIdle(t) })
	got := wrappedText(m.top())
	if d > 2500*time.Millisecond {
		t.Errorf("took %v", d)
	}
	if got[0] != noteSlow {
		t.Logf("first line %q (render finished in time?)", got[0])
	}
}
