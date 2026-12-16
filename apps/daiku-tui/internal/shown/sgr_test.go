package shown

import (
	"regexp"
	"strings"
	"testing"
)

func strs(ls []Shown) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.s
	}
	return out
}

// sgrOnly reports whether every ESC in s starts a kept SGR sequence and no
// other control byte is present. It mirrors R15 for the colour tests.
var keptSeq = regexp.MustCompile(`^\x1b\[((?:0|1|2|3|4|7|9|21|22|23|24|27|29|39|3[0-7]|9[0-7])?(?:;(?:0|1|2|3|4|7|9|21|22|23|24|27|29|39|3[0-7]|9[0-7])?)*)m`)

func sgrOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == 0x1b {
			m := keptSeq.FindString(s[i:])
			if m == "" {
				return false
			}
			i += len(m) - 1
			continue
		}
		if c < 0x20 && c != '\n' || c == 0x7f {
			return false
		}
		if c == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f {
			return false
		}
	}
	return true
}

func TestFilterDropsHostileSequences(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"osc8 bel", "\x1b]8;;http://x\ahello\x1b]8;;\a", "hello"},
		{"osc8 st", "\x1b]8;;http://x\x1b\\hello\x1b]8;;\x1b\\", "hello"},
		{"osc title", "a\x1b]0;evil\ab", "ab"},
		{"cup", "a\x1b[5;5Hb", "ab"},
		{"ed", "a\x1b[2Jb", "ab"},
		{"private hide", "a\x1b[?25lb", "ab"},
		{"private alt", "a\x1b[?1049hb", "ab"},
		{"da", "a\x1b[>cb", "ab"},
		{"c1 csi", "a\u009bb", "ab"},
		{"c1 osc", "a\u009db", "ab"},
		{"decsc", "a\x1b7b", "ab"},
		{"ris", "a\x1bcb", "ab"},
		{"256 colour", "a\x1b[38;5;196mb", "ab"},
		{"truecolour", "a\x1b[38;2;1;2;3mb", "ab"},
		{"background", "a\x1b[48;5;1mb", "ab"},
		{"mixed dropped whole", "a\x1b[1;38;5;1mb", "ab"},
		{"lone esc", "ab\x1b", "ab"},
		{"unterminated csi", "ab\x1b[31", "ab"},
		{"unterminated osc", "ab\x1b]0;title and more", "ab"},
		{"c0 and del", "a\x00\x01\r\x7fb", "ab"},
		{"invalid utf8", "a\xffb\xc3", "ab"},
		{"bidi", "a\u202eb\u2028c", "abc"},
		{"intermediate", "a\x1b[1 qb", "ab"},
		{"colon param", "a\x1b[4:3mb", "ab"},
		{"esc keeps newline", "a\x1b\nb", "a\nb"},
	}
	for _, c := range cases {
		got := strings.Join(strs(filterSGR([]byte(c.in), 80, false)), "\n")
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFilterKeepsSGR(t *testing.T) {
	for _, in := range []string{"\x1b[31mred\x1b[0m", "\x1b[1mb\x1b[22m", "\x1b[mx\x1b[m", "\x1b[1;31;4mx\x1b[m", "\x1b[92mx\x1b[39m"} {
		got := filterSGR([]byte(in), 80, false)
		if len(got) != 1 {
			t.Fatalf("%q: %d lines", in, len(got))
		}
		if !strings.Contains(got[0].s, in[:strings.Index(in, "m")+1]) {
			t.Errorf("%q: opening sequence lost: %q", in, got[0].s)
		}
		if !sgrOnly(got[0].s) {
			t.Errorf("%q: not SGR-only: %q", in, got[0].s)
		}
	}
}

func TestFilterReopensAcrossLines(t *testing.T) {
	got := strs(filterSGR([]byte("\x1b[31mone\ntwo\x1b[0m\nthree"), 80, false))
	want := []string{"\x1b[31mone\x1b[m", "\x1b[31mtwo\x1b[0m", "three"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFilterReopenCombined(t *testing.T) {
	got := strs(filterSGR([]byte("\x1b[1m\x1b[32mone\ntwo"), 80, false))
	if len(got) != 2 || got[1] != "\x1b[1;32mtwo\x1b[m" {
		t.Errorf("got %q", got)
	}
}

func TestFilterLines(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a\n", []string{"a"}},
		{"a\n\nb\n", []string{"a", "", "b"}},
		{"a   \nb  \x1b[0m  \n", []string{"a", "b\x1b[0m"}},
		{"   \n", []string{""}},
	}
	for _, c := range cases {
		got := strs(filterSGR([]byte(c.in), 80, false))
		if strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFilterCutsToWidth(t *testing.T) {
	got := filterSGR([]byte("\x1b[31m"+strings.Repeat("x", 50)+"\x1b[0m\n"), 10, false)
	if len(got) != 1 || Width(got[0]) > 10 {
		t.Fatalf("got %q width %d", got[0].s, Width(got[0]))
	}
	if !strings.HasSuffix(Plain(got[0].s), "…") {
		t.Errorf("no ellipsis: %q", got[0].s)
	}
	if got := filterSGR([]byte("abc"), 0, false); len(got) != 1 || Width(got[0]) > 1 {
		t.Errorf("w 0: %q", got[0].s)
	}
}

// A broken renderer's output: whatever it emits, only kept SGR survives.
func TestFilterHostileRendererOutput(t *testing.T) {
	hostile := "\x1b]8;;http://evil\x07link\x1b]8;;\x07\n" +
		"\x1b[2J\x1b[H\x1b[?1049h\x1b[31mred\x1b[38;5;9m\n" +
		"\x1bPdcs\x1b\\ \x1b_apc\x1b\\ \x1bc \x1b[6n \x1b[>0c \u009b31m \u0090x\n" +
		"\x07\x08\x0b\x0c\r\x00\x7f \xff\xfe \u202e rlo\n" +
		"\x1b[1;2;3;4;7;9;21;22;23;24;27;29;39;30;37;90;97m ok \x1b[m\x1b[999m\x1b[31;m"
	for _, w := range []int{1, 5, 40, 100} {
		for _, l := range filterSGR([]byte(hostile), w, false) {
			if !sgrOnly(l.s) {
				t.Errorf("w %d: not SGR-only: %q", w, l.s)
			}
			if Width(l) > w {
				t.Errorf("w %d: width %d: %q", w, Width(l), l.s)
			}
		}
	}
}

func TestFilterSGRDropsZeroWidth(t *testing.T) {
	in := "a\u200bb\ufeffc\U000e0041d"
	got := filterSGR([]byte(in), 20, false)
	if len(got) != 1 || got[0].s != "abcd" {
		t.Errorf("got %q", got)
	}
}

const (
	lkOpen  = "\x1b]8;id=%d;https://e.com/x\x1b\\"
	lkClose = "\x1b]8;;\x1b\\"
)

func lkOpenN(n int) string { return strings.Replace(lkOpen, "%d", string(rune('0'+n)), 1) }

func TestFilterLinksOn(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"valid st", "a\x1b]8;;https://e.com/x\x1b\\b\x1b]8;;\x1b\\c", "a" + lkOpenN(1) + "b" + lkClose + "c"},
		{"bel rewritten", "a\x1b]8;id=99;https://e.com/x\ab\x1b]8;;\ac", "a" + lkOpenN(1) + "b" + lkClose + "c"},
		{"title", "a\x1b]0;evil\ab", "ab"},
		{"extra params", "a\x1b]8;foo=1;https://e.com/x\ab\x1b]8;;\ac", "abc"},
		{"id and more", "a\x1b]8;id=1:x=2;https://e.com/x\ab\x1b]8;;\ac", "abc"},
		{"id letters", "a\x1b]8;id=ab;https://e.com/x\ab\x1b]8;;\ac", "abc"},
		{"control target", "a\x1b]8;;https://e.com/\x01x\ab\x1b]8;;\ac", "abc"},
		{"space target", "a\x1b]8;;https://e.com/x y\ab\x1b]8;;\ac", "abc"},
		{"http", "a\x1b]8;;http://e.com/x\ab\x1b]8;;\ac", "abc"},
		{"file", "a\x1b]8;;file:///etc/passwd\ab\x1b]8;;\ac", "abc"},
		{"unterminated", "a\x1b]8;;https://e.com/x b", "a"},
		{"close without open", "a\x1b]8;;\ab", "ab"},
		{"open at end closes", "a\x1b]8;;https://e.com/x\ab", "a" + lkOpenN(1) + "b" + lkClose},
		{"second open", "\x1b]8;;https://e.com/x\ab\x1b]8;;https://e.com/x\ac", lkOpenN(1) + "b" + lkClose + lkOpenN(2) + "c" + lkClose},
	}
	for _, c := range cases {
		got := strings.Join(strs(filterSGR([]byte(c.in), 80, true)), "\n")
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFilterLinksOffDropsAll(t *testing.T) {
	in := "a\x1b]8;id=1;https://e.com/x\x1b\\b\x1b]8;;\x1b\\c\x1b]8;;https://e.com/x\ad\x1b]8;;\a"
	if got := strings.Join(strs(filterSGR([]byte(in), 80, false)), "\n"); got != "abcd" {
		t.Errorf("got %q", got)
	}
}

func TestFilterLinkPerLine(t *testing.T) {
	in := "x\x1b]8;id=7;https://e.com/x\aone\ntwo\nthree\x1b]8;;\ay"
	got := strs(filterSGR([]byte(in), 80, true))
	want := []string{
		"x" + lkOpenN(1) + "one" + lkClose,
		lkOpenN(1) + "two" + lkClose,
		lkOpenN(1) + "three" + lkClose + "y",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, l := range got {
		if strings.Count(l, "\x1b]8;id=") != strings.Count(l, lkClose) {
			t.Errorf("line not closed: %q", l)
		}
	}
	// A link open at the end of input is closed, also across a final newline.
	got = strs(filterSGR([]byte("\x1b]8;;https://e.com/x\aone\ntwo"), 80, true))
	if !strings.HasSuffix(got[1], lkClose) || !strings.HasSuffix(got[0], lkClose) {
		t.Errorf("end of input: %q", got)
	}
}

func TestFilterLinkWithSGR(t *testing.T) {
	in := "\x1b[31m\x1b]8;;https://e.com/x\aone\ntwo\x1b]8;;\a\x1b[0m"
	got := strs(filterSGR([]byte(in), 80, true))
	if len(got) != 2 || !strings.HasPrefix(got[1], "\x1b[31m"+lkOpenN(1)+"two") || !strings.Contains(got[1], lkClose) {
		t.Errorf("got %q", got)
	}
}

func TestFilterLinkCutAtEveryWidth(t *testing.T) {
	text := "a long link text over cells"
	in := "\x1b]8;;https://e.com/x\a" + text + "\x1b]8;;\a"
	for w := 1; w <= len(text)+2; w++ {
		got := filterSGR([]byte(in), w, true)
		if len(got) != 1 {
			t.Fatalf("w=%d: %d lines", w, len(got))
		}
		s := got[0].s
		if Width(got[0]) > w {
			t.Errorf("w=%d: width %d", w, Width(got[0]))
		}
		if strings.Count(s, "\x1b]8;id=") != strings.Count(s, lkClose) {
			t.Errorf("w=%d: unclosed: %q", w, s)
		}
		if !strings.HasSuffix(s, lkClose) {
			t.Errorf("w=%d: text after the close: %q", w, s)
		}
		// Cut again on a joined line, as a pane join does.
		for cw := 1; cw <= w; cw++ {
			c := Cut(got[0], cw).s
			if strings.Count(c, "\x1b]8;id=") != strings.Count(c, lkClose) {
				t.Errorf("w=%d cut %d: unclosed: %q", w, cw, c)
			}
		}
	}
}

func TestFilterLinkWidthsMatchPlain(t *testing.T) {
	with := "ab\x1b]8;;https://e.com/x\acd\x1b]8;;\aef"
	for w := 1; w <= 8; w++ {
		a := filterSGR([]byte(with), w, true)
		b := filterSGR([]byte("abcdef"), w, false)
		if Width(a[0]) != Width(b[0]) || Cut(a[0], w-1).s == "" && Cut(b[0], w-1).s != "" {
			t.Errorf("w=%d: widths %d vs %d", w, Width(a[0]), Width(b[0]))
		}
		if p, q := Pad(a[0], 9), Pad(b[0], 9); Width(p) != Width(q) {
			t.Errorf("w=%d: pad %d vs %d", w, Width(p), Width(q))
		}
	}
}

// AC17: Width, Cut and Pad of a linked line equal those of the same line with
// the sequences removed, at every width.
func TestLinkedLineEqualsPlain(t *testing.T) {
	lines := []Shown{
		Linked(FileTarget("/tmp/a.md"), Show("docs/a b.md")),
		{"\x1b[1mab" + lkOpenN(1) + "cd\u00e9\u4e2d" + lkClose + "ef\x1b[m"},
		{lkOpenN(1) + "x" + lkClose},
	}
	for _, a := range lines {
		b := Shown{stripOSC(a.s)}
		if Width(a) != Width(b) {
			t.Errorf("%q: width %d vs %d", a.s, Width(a), Width(b))
		}
		for k := 0; k <= Width(a)+2; k++ {
			ca, cb := Cut(a, k), Cut(b, k)
			if Width(ca) != Width(cb) || Plain(ca.s) != Plain(cb.s) {
				t.Errorf("%q cut %d: %q vs %q", a.s, k, ca.s, cb.s)
			}
			pa, pb := Pad(a, k), Pad(b, k)
			if Width(pa) != Width(pb) || Plain(pa.s) != Plain(pb.s) {
				t.Errorf("%q pad %d: %q vs %q", a.s, k, pa.s, pb.s)
			}
		}
	}
}
