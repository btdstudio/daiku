package shown

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebTargetAccepts(t *testing.T) {
	for _, s := range []string{
		"https://example.com",
		"https://example.com/page",
		"HTTPS://Example.com/a?b=c#d",
		"https://example.com:8443/x%20y",
		"https://host:8443/path",
	} {
		if got, ok := webTarget(s); !ok || got.s != s {
			t.Errorf("webTarget(%q) = %q, %v", s, got.s, ok)
		}
	}
}

func TestWebTargetRefuses(t *testing.T) {
	for _, s := range []string{
		"", "http://x", "file:///etc/passwd", "javascript:alert(1)", "data:text/html,x",
		"mailto:a@b", "ftp://x", "other.md", "../x", "#top", "https:///nohost", "https://",
		"https:/x", "https://e.com/a b", "https://e.com/a\"b", "https://e.com/a<b>",
		"https://e.com/a\\b", "https://e.com/a{b}", "https://e.com/a|b", "https://e.com/a^b",
		"https://e.com/a`b", "https://e.com/x\x1b", "https://e.com/x\a", "https://e.com/x\u009c",
		"https://e.com/x\u202e", "https://e.com/x\n", "https://e.com/x\x7f", "https://é.com/x",
		"https://e.com/é", "https://e.com/%zz", "https://u@host", "https://u@host:8443", "https://u:p@host:8443/x", "https://u:p@host", "https://github.com@evil.example", "https://u@example.com/x", "https://e.com/x\\x1b",
	} {
		if got, ok := webTarget(s); ok || got.s != "" {
			t.Errorf("webTarget(%q) accepted", s)
		}
	}
}

func TestWebTargetCap(t *testing.T) {
	pre := "https://e.com/"
	if _, ok := webTarget(pre + strings.Repeat("a", maxTarget-len(pre))); !ok {
		t.Error("2048 bytes refused")
	}
	if _, ok := webTarget(pre + strings.Repeat("a", maxTarget-len(pre)+1)); ok {
		t.Error("2049 bytes accepted")
	}
}

func TestFileTarget(t *testing.T) {
	cases := []struct{ abs, want string }{
		{"/tmp/w/plan/a.md", "file:///tmp/w/plan/a.md"},
		{"/tmp/a b#c?d%e/é.md", "file:///tmp/a%20b%23c%3Fd%25e/%C3%A9.md"},
		{"C:/Users/a b/x.md", "file:///C:/Users/a%20b/x.md"},
		{"/tmp/q\"<>^|`{}.md", "file:///tmp/q%22%3C%3E%5E%7C%60%7B%7D.md"},
	}
	for _, c := range cases {
		got := FileTarget(c.abs)
		if got.s != c.want {
			t.Errorf("FileTarget(%q) = %q, want %q", c.abs, got.s, c.want)
		}
	}
}

func TestFileTargetRoundTrip(t *testing.T) {
	abs := "/tmp/a b#c?d%e/é\\x.md"
	u, err := url.Parse(FileTarget(abs).s)
	if err != nil || u.Scheme != "file" || u.Host != "" || u.Path != filepath.ToSlash(abs) {
		t.Errorf("round trip: %v %+v", err, u)
	}
}

func TestFileTargetRefuses(t *testing.T) {
	for _, s := range []string{"", "rel/x.md", "/tmp/" + strings.Repeat("a", 2100)} {
		if got := FileTarget(s); got.s != "" {
			t.Errorf("FileTarget(%q) = %q", s, got.s)
		}
	}
}

func TestLinked(t *testing.T) {
	lab := Lit("path")
	if got := Linked(Target{}, lab); got != lab {
		t.Errorf("zero target changed the label: %q", got.s)
	}
	tg := FileTarget("/tmp/a.md")
	want := "\x1b]8;id=0;file:///tmp/a.md\x1b\\path\x1b]8;;\x1b\\"
	got := Linked(tg, lab)
	if got.s != want {
		t.Errorf("Linked = %q, want %q", got.s, want)
	}
	if Width(got) != 4 || Pad(got, 6).s != want+"  " {
		t.Errorf("width %d", Width(got))
	}
}

func TestFileTargetEncodesControls(t *testing.T) {
	if got := FileTarget("/tmp/\x1bx\ny").s; got != "file:///tmp/%1Bx%0Ay" {
		t.Errorf("got %q", got)
	}
}
