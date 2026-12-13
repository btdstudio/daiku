package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestViewUsageErrors(t *testing.T) {
	root := newRoot(t)
	for _, args := range [][]string{{"view", "x", "--json"}, {"view", "--json", "--bogus"}} {
		code, out, errOut := runBoth(t, root, args...)
		e := parse(t, out)
		if code != 1 || e.Error == nil || e.Error.Kind != "Usage" || errOut != "" {
			t.Errorf("%v: code %d out %s err %q", args, code, out, errOut)
		}
	}
	for _, args := range [][]string{{"view"}, {"view", "--escape"}} {
		code, out, errOut := runBoth(t, root, args...)
		if code != 1 || out != "" || errOut != "usage: daiku view --json\n" {
			t.Errorf("%v: code %d out %q err %q", args, code, out, errOut)
		}
	}
}

func TestViewJSONInAWorkspace(t *testing.T) {
	root := newRoot(t)
	code, out, errOut := runBoth(t, root, "view", "--json")
	e := parse(t, out)
	if code != 0 || e.Error != nil || errOut != "" {
		t.Fatalf("code %d out %s err %q", code, out, errOut)
	}
	var d struct {
		Next struct {
			Nudge struct{ Long, Short string }
		}
	}
	if err := json.Unmarshal(e.Data, &d); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(d.Next.Nudge.Long, "Nothing is waiting") && !strings.HasPrefix(d.Next.Nudge.Long, "Next:") {
		t.Errorf("nudge %q", d.Next.Nudge.Long)
	}
}

func TestClockFor(t *testing.T) {
	want := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	if got := clockFor("2026-01-15T12:00:00Z")(); !got.Equal(want) {
		t.Errorf("fixed clock = %v", got)
	}
	if got := clockFor("2026-01-15T12:00:00.250Z")(); got.Nanosecond() != 250_000_000 {
		t.Errorf("fraction = %v", got)
	}
	for _, v := range []string{"", "bogus", "2026-01-15"} {
		if got := clockFor(v)(); time.Since(got) > time.Minute || time.Since(got) < -time.Minute {
			t.Errorf("clockFor(%q) = %v, want the real clock", v, got)
		}
	}
}

// AC8: --escape shows control characters in every string of data and warnings;
// without it they are raw.
func TestViewEscape(t *testing.T) {
	root := newRoot(t)
	dir := filepath.Join(root, "ideas", "1-bell")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	summary := "---\nid: 1\ntitle: Bell \a idea\nstatus: open\nreason:\nupdated: 2026-01-15\nchanges:\n---\n\nBody\n"
	if err := os.WriteFile(filepath.Join(dir, "summary.md"), []byte(summary), 0o644); err != nil {
		t.Fatal(err)
	}
	_, raw, _ := runBoth(t, root, "view", "--json")
	if !strings.Contains(raw, `"title": "Bell \u0007 idea"`) {
		t.Errorf("raw output lacks the control character:\n%s", raw)
	}
	_, esc, _ := runBoth(t, root, "view", "--json", "--escape")
	if !strings.Contains(esc, `"title": "Bell \\a idea"`) || strings.Contains(esc, `\u0007`) {
		t.Errorf("escaped output:\n%s", esc)
	}
}
