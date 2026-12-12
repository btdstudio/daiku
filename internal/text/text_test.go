package text

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestOneLineFoldsLineBreaks(t *testing.T) {
	for _, c := range [][2]string{
		{"  a \r\n\n  b\nc  ", "a b c"},
		{"a\rb", "a b"},
		{"a\r\nb", "a b"},
		{"a \t\n\t b", "a b"},
		{"a\n\r\n\rb", "a b"},
		{"\na\n", "a"},
		{"a  b\tc", "a  b\tc"},
		{"\n", ""},
	} {
		if got := OneLine(c[0]); got != c[1] {
			t.Errorf("OneLine(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestFoldReasonOnlyTouchesReasonsWithABreak(t *testing.T) {
	for _, c := range [][2]string{
		{" a  b ", " a  b "},
		{"x\n- 2026-01-01 S-0001: ship → complete", "x - 2026-01-01 S-0001: ship → complete"},
		{"a\rb", "a b"},
		{"\n", ""},
		{" \r\n ", ""},
	} {
		if got := FoldReason(c[0]); got != c[1] {
			t.Errorf("FoldReason(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestDisplayEscapesWhatATerminalActsOn(t *testing.T) {
	for _, c := range []struct{ in, field, doc string }{
		{"Fix \x1b[2J login", `Fix \x1b[2J login`, `Fix \x1b[2J login`},
		{"\a\b\f\v\x00\x1f\x7f", `\a\b\f\v\x00\x1f\x7f`, `\a\b\f\v\x00\x1f\x7f`},
		{"a\tb", "a\tb", "a\tb"},
		{"a\nb", `a\nb`, "a\nb"},
		{"a\r\nb", `a\r\nb`, "a\r\nb"},
		{"a\rb", `a\rb`, `a\rb`},
		{"a\r", `a\r`, `a\r`},
		{"x\u0085y\u009bz", `x\u0085y\u009bz`, `x\u0085y\u009bz`},
		{"\u2028\u2029", `\u2028\u2029`, `\u2028\u2029`},
		{"ab\u202ecd\u2066\u200f\u061c", `ab\u202ecd\u2066\u200f\u061c`, `ab\u202ecd\u2066\u200f\u061c`},
		{"a\u200bb\ufeff", `a\u200bb\ufeff`, `a\u200bb\ufeff`},
		{"x\U000e0041\U000e007f", `x\U000e0041\U000e007f`, `x\U000e0041\U000e007f`},
		{`C:\x "q"`, `C:\x "q"`, `C:\x "q"`},
		{"\U0001f468\u200d\U0001f469 caf\u00e9 \u6f22\u00a0", "\U0001f468\u200d\U0001f469 caf\u00e9 \u6f22\u00a0", "\U0001f468\u200d\U0001f469 caf\u00e9 \u6f22\u00a0"},
		{"", "", ""},
	} {
		if got := Display(c.in, Field); got != c.field {
			t.Errorf("Field %q = %q, want %q", c.in, got, c.field)
		}
		if got := Display(c.in, Document); got != c.doc {
			t.Errorf("Document %q = %q, want %q", c.in, got, c.doc)
		}
	}
}

func TestDisplayEscapesInvalidUTF8Bytes(t *testing.T) {
	for _, c := range []struct {
		in   string
		m    Mode
		want string
	}{
		{"a\x9bb", Document, `a\x9bb`},
		{"a\u009bb", Document, `a\u009bb`},
		{"Caf\xe9\n", Document, "Caf\\xe9\n"},
		{"x\xe6\xbc", Field, `x\xe6\xbc`},
		{"\xe6\xbcok\x1b", Field, `\xe6\xbcok\x1b`},
		{"a\r\xff", Document, `a\r\xff`},
	} {
		if got := Display(c.in, c.m); got != c.want {
			t.Errorf("Display(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDisplayBorrowsCleanText(t *testing.T) {
	for _, clean := range []string{"plain text\twith tab\n", "caf\u00e9", ""} {
		if got := Display(clean, Document); got != clean {
			t.Errorf("Display(%q) = %q", clean, got)
		}
		if n := testing.AllocsPerRun(10, func() { _ = Display(clean, Document) }); n != 0 {
			t.Errorf("Display(%q) allocated %v times", clean, n)
		}
	}
	if got := Display("a\nb", Field); got != `a\nb` {
		t.Errorf("got %q", got)
	}
}

func TestLossy(t *testing.T) {
	for _, c := range [][2]string{
		{"", ""},
		{"plain", "plain"},
		{"caf\u00e9 \u20ac", "caf\u00e9 \u20ac"},
		{"caf\xe9", "caf\uFFFD"},
		{"\xe2\x82", "\uFFFD\uFFFD"},
		{"\xff\xfe", "\uFFFD\uFFFD"},
		{"a\xffb\xe2\x82\xacc", "a\uFFFDb\u20acc"},
	} {
		if got := Lossy(c[0]); got != c[1] {
			t.Errorf("Lossy(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestPathErrorText(t *testing.T) {
	_, missing := os.ReadFile("nope.md")
	_, dir := os.ReadFile(t.TempDir())
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"not exist", missing, "open nope.md: no such file or directory"},
		{"permission", &fs.PathError{Op: "open", Path: "p.md", Err: fs.ErrPermission}, "open p.md: permission denied"},
		{"exists", &fs.PathError{Op: "mkdir", Path: "d", Err: fs.ErrExist}, "mkdir d: file exists"},
		{"other", errors.New("boom"), "boom"},
	} {
		if got := PathErrorText(c.err); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if dir != nil && PathErrorText(dir) != dir.Error() {
		t.Errorf("another kind should keep its text: %q", PathErrorText(dir))
	}
	// PathErrorText keeps the path as given; ShownPathErrorText slashes it.
	_, nested := os.ReadFile(filepath.Join("a", "b.md"))
	if got, want := PathErrorText(nested), "open "+filepath.Join("a", "b.md")+": no such file or directory"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got, want := ShownPathErrorText(nested), "open a/b.md: no such file or directory"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	native := filepath.Join("a", "b.md")
	other := &fs.PathError{Op: "read", Path: native, Err: errors.New("boom")}
	if got, want := PathErrorText(other), "read "+native+": boom"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got, want := ShownPathErrorText(other), "read a/b.md: boom"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := ShownPathErrorText(errors.New("boom")); got != "boom" {
		t.Errorf("%q", got)
	}
	if os.PathSeparator == '\\' {
		win := &fs.PathError{Op: "open", Path: "C:\\Users\\x\\.daiku\\s.json", Err: fs.ErrNotExist}
		if got, want := ShownPathErrorText(win), "open C:/Users/x/.daiku/s.json: no such file or directory"; got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
