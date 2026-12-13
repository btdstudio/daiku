package shown

import (
	"fmt"
	"strings"
	"testing"
)

// lines returns the unwrapped lines as plain strings.
func linesOf(t Text) []string { return t.lines }

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDocLines(t *testing.T) {
	eq(t, linesOf(Doc([]byte("a\r\nb\r\n"))), []string{"a", "b"})
	eq(t, linesOf(Doc([]byte("a\nb\n"))), []string{"a", "b"})
	eq(t, linesOf(Doc([]byte("a\nb"))), []string{"a", "b"})
	eq(t, linesOf(Doc([]byte("a\n\n\nb\n"))), []string{"a", "", "", "b"})
	eq(t, linesOf(Doc([]byte("\n"))), []string{""})
	if n := Doc(nil).Lines(); n != 0 {
		t.Fatalf("empty input has %d lines", n)
	}
	if n := Doc([]byte("a\nb\n")).Lines(); n != 2 {
		t.Fatalf("Lines = %d", n)
	}
}

func TestDocLoneCR(t *testing.T) {
	eq(t, linesOf(Doc([]byte("a\rb\r\nc"))), []string{`a\rb`, "c"})
	eq(t, linesOf(Doc([]byte("a\r"))), []string{`a\r`})
}

func TestDocTabs(t *testing.T) {
	cases := map[string]string{
		"\tx":     "    x",
		"a\tx":    "a   x",
		"abc\tx":  "abc x",
		"abcd\tx": "abcd    x",
		"中\tx":    "中  x", // wide char: 2 cells, then 2 to the stop
		"中中\tx":   "中中    x",
		"a\t\tb":  "a       b",
	}
	for in, want := range cases {
		eq(t, linesOf(Doc([]byte(in))), []string{want})
	}
}

func TestDocEscapes(t *testing.T) {
	cases := map[string]string{
		"a\x1bb":   `a\x1bb`,
		"a\u202eb": `a\u202eb`,
		"a\ab":     `a\ab`,
		"a\x00b":   `a\x00b`,
		"a\u2028b": `a\u2028b`,
		"a\xffb":   `a\xffb`,
	}
	for in, want := range cases {
		eq(t, linesOf(Doc([]byte(in))), []string{want})
	}
}

func TestWrapEmptyAndFits(t *testing.T) {
	got := Doc([]byte("one\n\ntwo words\n")).Wrap(20)
	eq(t, plainAll(got), []string{"one", "", "two words"})
	if n := len(Doc(nil).Wrap(10)); n != 0 {
		t.Fatalf("empty wraps to %d lines", n)
	}
}

func plainAll(s []Shown) []string {
	out := make([]string, len(s))
	for i, x := range s {
		out[i] = x.s
	}
	return out
}

func TestWrapLeadingSpaces(t *testing.T) {
	got := plainAll(Doc([]byte("    indented words and more words\n")).Wrap(14))
	if len(got) < 2 || !strings.HasPrefix(got[0], "    indented") {
		t.Fatalf("leading spaces lost: %q", got)
	}
	for _, g := range got {
		if len(g) > 14 {
			t.Fatalf("piece too wide: %q", g)
		}
	}
	// A run wider than half the pane hard-wraps the whole line.
	got = plainAll(Doc([]byte("        word word\n")).Wrap(10))
	if got[0] != "        wo" {
		t.Fatalf("hard wrap: %q", got)
	}
	// A blank line of spaces is kept.
	got = plainAll(Doc([]byte("      \n")).Wrap(4))
	for _, g := range got {
		if len(g) > 4 {
			t.Fatalf("blank run too wide: %q", got)
		}
	}
}

func TestWrapLongRunNeverWider(t *testing.T) {
	long := strings.Repeat("x", 200)
	for w := 1; w <= 120; w++ {
		var total int
		for _, p := range Doc([]byte(long)).Wrap(w) {
			if Width(p) > w {
				t.Fatalf("w=%d: piece of %d cells", w, Width(p))
			}
			total += len(p.s)
		}
		if total != 200 {
			t.Fatalf("w=%d: %d bytes kept of 200", w, total)
		}
	}
	for w := 1; w <= 120; w++ {
		for _, in := range []string{"  " + long, "        " + long, "a b " + long + " c"} {
			for _, p := range Doc([]byte(in)).Wrap(w) {
				if Width(p) > w {
					t.Fatalf("w=%d: piece of %d cells", w, Width(p))
				}
			}
		}
	}
}

func TestWrapWideAndClusters(t *testing.T) {
	wide := strings.Repeat("中", 30)
	zwj := strings.Repeat("\U0001F468\u200D\U0001F469\u200D\U0001F467", 10)
	for w := 2; w <= 40; w++ {
		for _, in := range []string{wide, zwj, "a" + wide, "a" + zwj} {
			var joined strings.Builder
			for _, p := range Doc([]byte(in)).Wrap(w) {
				if Width(p) > w {
					t.Fatalf("w=%d: piece of %d cells", w, Width(p))
				}
				if strings.Contains(p.s, ellipsis) {
					t.Fatalf("w=%d: cut by guard: %q", w, p.s)
				}
				joined.WriteString(p.s)
			}
			if joined.String() != in {
				t.Fatalf("w=%d: content changed or cluster split: %q", w, joined.String())
			}
		}
	}
}

func TestWrapKeepsFittingWord(t *testing.T) {
	got := plainAll(Doc([]byte("aaa bbbbbbb cc\n")).Wrap(8))
	for _, g := range got {
		if strings.Contains(g, "bbb") && !strings.Contains(g, "bbbbbbb") {
			t.Fatalf("word split: %q", got)
		}
	}
	eq(t, got, []string{"aaa", "bbbbbbb", "cc"})
}

func TestWrapZeroWidth(t *testing.T) {
	for _, p := range Doc([]byte("abc")).Wrap(0) {
		if Width(p) > 1 {
			t.Fatalf("wide piece %q", p.s)
		}
	}
}
