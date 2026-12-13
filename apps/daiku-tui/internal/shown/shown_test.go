package shown

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestShowEscapes(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"esc", "a\x1b[31mb", `a\x1b[31mb`},
		{"rlo", "a\u202eb", `a\u202eb`},
		{"invalid byte", "a\xffb", `a\xffb`},
		{"tab", "a\tb", "a b"},
		{"newline", "a\nb", `a\nb`},
		{"plain", "héllo", "héllo"},
	}
	for _, c := range cases {
		if got := Show(c.in).s; got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestZeroValue(t *testing.T) {
	var z Shown
	if z.s != "" || Width(z) != 0 || Cut(z, 5).s != "" {
		t.Errorf("zero value not empty: %+v", z)
	}
}

func TestJoin(t *testing.T) {
	if got := Join(Lit(", "), Lit("a"), Lit("b"), Lit("c")).s; got != "a, b, c" {
		t.Errorf("got %q", got)
	}
	if got := Join(Lit(","), Lit("a")).s; got != "a" {
		t.Errorf("got %q", got)
	}
	if got := Join(Lit(",")).s; got != "" {
		t.Errorf("got %q", got)
	}
}

var wideInputs = map[string]string{
	"cjk":       "日本語のタイトルです",
	"emoji zwj": "a👨‍👩‍👧‍👦b👩‍💻c👨‍👩‍👧‍👦d",
	"combining": "éééé café ạ̈",
	"mixed":     "ab日c👩‍💻d́e",
}

func TestCutNeverExceedsOrSplits(t *testing.T) {
	for name, in := range wideInputs {
		full := Show(in)
		for w := 0; w <= Width(full)+2; w++ {
			got := Cut(full, w)
			if Width(got) > w {
				t.Errorf("%s w=%d: width %d > w (%q)", name, w, Width(got), got.s)
			}
			if w >= Width(full) && got != full {
				t.Errorf("%s w=%d: fits but was cut", name, w)
			}
			if Width(full) > w && w > 0 && !hasSuffix(got.s, ellipsis) {
				t.Errorf("%s w=%d: no ellipsis in %q", name, w, got.s)
			}
		}
	}
}

func hasSuffix(s, suf string) bool {
	return len(s) >= len(suf) && s[len(s)-len(suf):] == suf
}

func TestCutKeepsClusters(t *testing.T) {
	fam := "👨‍👩‍👧‍👦"
	for w := 1; w < 8; w++ {
		got := Cut(Show("x"+fam+"y"), w).s
		// The family is one cluster: either whole or absent.
		if n := countRune(got, '‍'); n != 0 && n != 3 {
			t.Errorf("w=%d: split cluster %q", w, got)
		}
	}
	if got := Cut(Show("éé"), 2).s; got != "é"+ellipsis && got != "éé" {
		t.Errorf("combining cut: %q", got)
	}
}

func countRune(s string, r rune) int {
	n := 0
	for _, c := range s {
		if c == r {
			n++
		}
	}
	return n
}

func TestWidth(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{{"abc", 3}, {"日本", 4}, {"é", 1}, {"👨‍👩‍👧‍👦", 2}}
	for _, c := range cases {
		if got := Width(Lit(c.in)); got != c.want {
			t.Errorf("Width(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestPad(t *testing.T) {
	if got := Pad(Lit("日"), 5).s; got != "日   " {
		t.Errorf("got %q", got)
	}
	if got := Pad(Lit("abcdef"), 3).s; got != "abcdef" {
		t.Errorf("wider changed: %q", got)
	}
}

func TestFrame(t *testing.T) {
	for _, size := range [][2]int{{40, 20}, {120, 40}, {5, 3}, {1, 1}} {
		w, h := size[0], size[1]
		lines := []Shown{Show("日本語日本語日本語日本語日本語日本語日本語日本語日本語日本語"), Lit("short"), Paint(Selection, Lit("sel"))}
		for len(lines) < h+5 {
			lines = append(lines, Lit("x"))
		}
		out := Plain(Frame(lines, w, h))
		rows := splitLines(out)
		if len(rows) != h {
			t.Fatalf("%dx%d: %d lines", w, h, len(rows))
		}
		for i, r := range rows {
			if got := ansi.StringWidth(r); got != w {
				t.Errorf("%dx%d line %d: width %d", w, h, i, got)
			}
		}
	}
	// Fewer lines than h pads with blanks.
	rows := splitLines(Frame([]Shown{Lit("a")}, 4, 3))
	if len(rows) != 3 || rows[0] != "a   " || rows[2] != "    " {
		t.Errorf("padding: %q", rows)
	}
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func TestFprintln(t *testing.T) {
	var b strings.Builder
	if err := Fprintln(&b, Show("a\x1bb")); err != nil {
		t.Fatal(err)
	}
	if b.String() != "a"+`\x1b`+"b\n" {
		t.Errorf("got %q", b.String())
	}
}

func TestPanicEscapes(t *testing.T) {
	err := Panic("boom " + "\x1b[31m " + "\u202e")
	want := "boom " + `\x1b[31m \u202e`
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}
	if Panic(err).Error() != want {
		t.Errorf("escaping twice changed the text: %q", Panic(err).Error())
	}
	if got := Panic(42).Error(); got != "42" {
		t.Errorf("non-string value: %q", got)
	}
}
