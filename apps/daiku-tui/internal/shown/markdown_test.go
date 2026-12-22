package shown

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// allElements has one of each element AC1 names.
const allElements = "---\ntitle: T\n---\n" +
	"# H1\n\n## H2\n\n### H3\n\n#### H4\n\n##### H5\n\n###### H6\n\n" +
	"A paragraph with *emphasis*, **strong** and a `span`.\n\n" +
	"- one\n  - nested\n    - deeper\n\n1. first\n2. second\n\n" +
	"- [x] done\n- [ ] todo\n\n" +
	"| name | value |\n|------|-------|\n| a | 1 |\n| b | 2 |\n\n" +
	"> quoted text\n\n```\nplain fence\n```\n\n---\n\n[a](https://x.test)\n"

func lines(t *testing.T, src string, w int) ([]Shown, string) {
	t.Helper()
	l, fb := Markdown([]byte(src), w, false)
	if fb != FbNone {
		t.Fatalf("fallback %d for %q", fb, src)
	}
	return l, joinAll(l)
}

func joinAll(l []Shown) string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.s)
		b.WriteByte('\n')
	}
	return b.String()
}

func plain(l []Shown) []string {
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = ansi.Strip(s.s)
	}
	return out
}

func TestMarkdownEveryElement(t *testing.T) {
	for _, w := range []int{40, 100} {
		l, _ := lines(t, allElements, w)
		for i, s := range l {
			if Width(s) > w {
				t.Errorf("w=%d line %d is %d wide: %q", w, i, Width(s), s.s)
			}
		}
		p := plain(l)
		text := strings.Join(p, "\n")
		for _, line := range p {
			if strings.HasPrefix(line, "#") {
				t.Errorf("w=%d: line starts with #: %q", w, line)
			}
		}
		for _, bar := range []string{"▌ H1", "▌▌ H2", "▌▌▌ H3",
			"▌▌▌▌ H4", "▌▌▌▌▌ H5",
			"▌▌▌▌▌▌ H6"} {
			if !strings.Contains(text, bar) {
				t.Errorf("w=%d: missing heading %q", w, bar)
			}
		}
		for _, want := range []string{
			"[x] done", "[ ] todo", "• one", "  • nested", "    • deeper",
			"1. first", "2. second", "│quoted text", "────────",
			"`span`", "│ value", "┼", "a https://x.test", "│ title: T",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("w=%d: missing %q in\n%s", w, want, text)
			}
		}
		if !strings.Contains(text, "─┼─") {
			t.Errorf("w=%d: table has no row separator", w)
		}
		if strings.Contains(text, "---") {
			t.Errorf("w=%d: front matter marker shown", w)
		}
		// Leading and trailing empty lines are trimmed.
		if l[0] == (Shown{}) || l[len(l)-1] == (Shown{}) {
			t.Errorf("w=%d: body has an empty edge line", w)
		}
	}
}

func TestMarkdownLinksAndImages(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
		not       []string
	}{
		{"link", "[a](https://x.test)", []string{"a https://x.test"}, nil},
		{"autolink", "<https://x.test>", []string{"https://x.test"}, []string{"https://x.test https://x.test"}},
		{"same label", "[https://x.test](https://x.test)", []string{"https://x.test https://x.test"}, nil},
		{"bad url", "[a](%zz)", []string{"a"}, []string{"%zz"}},
		{"image", "![alt](http://127.0.0.1:1/i.png)", []string{"alt"}, []string{"127.0.0.1", "→"}},
		{"image no alt", "x\n\n![](u)\n\ny", []string{"x", "y"}, []string{"u"}},
		{"html", "<b>x</b>", []string{"x"}, []string{"<b>", "</b>"}},
		{"mermaid", "```mermaid\ngraph TD\n  A-->B\n```", []string{"graph TD", "A-->B"}, nil},
	}
	for _, c := range cases {
		l, raw := lines(t, c.src, 80)
		if strings.Contains(raw, "\x1b]") {
			t.Errorf("%s: OSC in %q", c.name, raw)
		}
		text := strings.Join(plain(l), "\n")
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: missing %q in %q", c.name, w, text)
			}
		}
		for _, n := range c.not {
			if strings.Contains(text, n) {
				t.Errorf("%s: has %q in %q", c.name, n, text)
			}
		}
	}
	// A link that wraps keeps label and url on the plain text.
	l, _ := lines(t, "[label](https://example.test/a/long/path)", 20)
	if got := strings.Join(plain(l), " "); !strings.Contains(got, "label") || !strings.Contains(got, "https://example.test") {
		t.Errorf("wrapped link: %q", got)
	}
}

var fgSGR = regexp.MustCompile(`\x1b\[(?:[0-9;]*;)?(?:3[0-7]|9[0-7])(?:;[0-9;]*)?m`)

func TestMarkdownChromaTags(t *testing.T) {
	code := map[string]string{
		"rust": "fn main() { let s = \"x\"; // c\n}", "rs": "fn main() { let s = \"x\"; }",
		"typescript": "const s: string = \"x\"; // c", "ts": "const n: number = 1;",
		"json": "{\"k\": \"v\", \"n\": 1}", "toml": "[t]\nk = \"v\"\nn = 1",
		"yaml": "k: \"v\"\nn: 1\n# c", "sh": "echo \"x\" # c\nif true; then ls; fi",
		"bash": "echo \"x\" # c", "zsh": "echo \"x\" # c", "shell": "echo \"x\" # c",
	}
	for tag, src := range code {
		_, raw := lines(t, "```"+tag+"\n"+src+"\n```", 80)
		if !fgSGR.MatchString(raw) {
			t.Errorf("%s: no foreground colour in %q", tag, raw)
		}
	}
	for _, tag := range []string{"", "mermaid", "nosuchlang"} {
		_, raw := lines(t, "```"+tag+"\ngraph TD\n  A-->B\n$ ls -la\n```", 80)
		if fgSGR.MatchString(raw) {
			t.Errorf("tag %q: foreground colour in %q", tag, raw)
		}
	}
	// Fences with no tag or an unknown one are retagged, so Chroma never guesses.
	goLike := "func main() { x := 1 }\npackage main"
	for _, fence := range []string{
		"```\n" + goLike + "\n```",
		"```foo\n" + goLike + "\n```",
		"```mermaid\n" + goLike + "\n```",
		"~~~\n" + goLike + "\n~~~",
		"> ```\n> " + strings.ReplaceAll(goLike, "\n", "\n> ") + "\n> ```",
		"- item\n\n  ```\n  " + strings.ReplaceAll(goLike, "\n", "\n  ") + "\n  ```",
		"````\n```\n" + goLike + "\n````",
		"```\n" + goLike,
		"```\n" + goLike + "\n```\n\n```\n" + goLike + "\n```",
	} {
		_, raw := lines(t, fence, 80)
		raw = strings.ReplaceAll(raw, "\x1b[90m", "") // the quote's own grey
		if fgSGR.MatchString(raw) {
			t.Errorf("coloured fence %q: %q", fence, raw)
		}
	}
	// A known tag stays coloured, also after a retagged fence.
	_, raw := lines(t, "```\nx\n```\n\n```rust\nfn main() { let s = \"x\"; }\n```", 80)
	if !fgSGR.MatchString(raw) {
		t.Errorf("rust fence not coloured: %q", raw)
	}
}

func TestRetagFences(t *testing.T) {
	in := []string{"```", "x", "```", "~~~~ foo bar", "```", "~~~~", "```go", "```", "> ``` ", "```", "``` `x`", "`", "1. ````"}
	got := retagFences(in)
	want := []string{"```text", "x", "```", "~~~~text bar", "```", "~~~~", "```go", "```", "> ```text", "```", "``` `x`", "`", "1. ````text"}
	if len(got) != len(want) {
		t.Fatalf("len %d", len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: got %q, want %q", i, got[i], want[i])
		}
	}
	if in[0] != "```" {
		t.Error("input modified")
	}
}

func TestKnownLexer(t *testing.T) {
	for _, w := range []string{"rust", "rs", "typescript", "ts", "json", "toml", "yaml", "sh", "bash", "zsh", "shell", "text", "go", "Rust"} {
		if !knownLexer(w) {
			t.Errorf("%q not known", w)
		}
	}
	for _, w := range []string{"", "foo", "mermaid", "x.go"} {
		if knownLexer(w) {
			t.Errorf("%q known", w)
		}
	}
}

// fenceInputs are 1 MiB inputs of many fences, as hostile files could be.
func fenceInputs() map[string]string {
	var b strings.Builder
	distinct := func() string {
		b.Reset()
		for i := 0; b.Len() < 1<<20; i++ {
			fmt.Fprintf(&b, "```t%d\nx\n```\n", i)
		}
		return b.String()
	}
	rep := func(unit string) string { return strings.Repeat(unit, (1<<20)/len(unit)) }
	return map[string]string{
		"a unknown":  rep("```foo\nx\n```\n"),
		"b distinct": distinct(),
		"c known":    rep("```rust\nfn a(){}\n```\n"),
	}
}

func TestRetagFencesUnknownTagsAreFast(t *testing.T) {
	for name, src := range fenceInputs() {
		if name == "c known" {
			continue
		}
		doc := Doc([]byte(src))
		start := time.Now()
		got := retagFences(doc.lines)
		d := time.Since(start)
		t.Logf("%s: %d lines in %v", name, len(got), d)
		if !raceOn && d > time.Second {
			t.Errorf("%s: took %v", name, d)
		}
		if got[0] != "```text" && got[0] != "```rust" {
			t.Errorf("%s: first line %q", name, got[0])
		}
	}
}

func TestMarkdownFenceTimes(t *testing.T) {
	for name, src := range fenceInputs() {
		start := time.Now()
		l, fb := Markdown([]byte(src), 80, false)
		t.Logf("%s: fb %d, %d lines in %v", name, fb, len(l), time.Since(start))
	}
}

func TestRetagFencesLinear(t *testing.T) {
	src := strings.Repeat("```\ncode line\n```\n\n", 1<<20/20)
	doc := Doc([]byte(src))
	start := time.Now()
	got := retagFences(doc.lines)
	d := time.Since(start)
	t.Logf("%d lines in %v", len(got), d)
	if d > time.Second {
		t.Errorf("took %v", d)
	}
	if got[0] != "```text" {
		t.Errorf("first line %q", got[0])
	}
}

// The visible escapes of ADR-0008, as the file's bytes show them.
var hostile = "A\x1bB\u202eC\aD\x00E\rF\u2028G"

var hostileWant = []string{"\\x1b", "\\u202e", "\\a", "\\x00", "\\r", "\\u2028"}

var sgrSeq = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func assertSafe(t *testing.T, name string, l []Shown) {
	t.Helper()
	for _, s := range l {
		for _, r := range sgrSeq.ReplaceAllString(s.s, "") {
			if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || dropRune(r) {
				t.Errorf("%s: raw %U in %q", name, r, s.s)
				return
			}
		}
	}
}

func TestMarkdownHostile(t *testing.T) {
	h := hostile
	cases := []struct {
		name, src string
	}{
		{"heading", "# " + h},
		{"paragraph", h},
		{"code span", "`" + h + "`"},
		{"fence", "```\n" + h + "\n```"},
		{"fence tagged", "```rust\n" + h + "\n```"},
		{"table cell", "| a |\n|---|\n| " + h + " |"},
		{"quote", "> " + h},
		{"list item", "- " + h},
		{"link label", "[" + h + "](https://x.test)"},
		{"link destination", "[a](https://x.test/" + h + ")"},
		{"image alt", "![" + h + "](u)"},
		{"raw html", "<span>" + h + "</span>"},
		{"html block", "<div>\n" + h + "\n</div>"},
		{"front matter", "---\n" + h + "\n---\nbody"},
	}
	for _, c := range cases {
		l, raw := lines(t, c.src, 60)
		assertSafe(t, c.name, l)
		text := strings.Join(plain(l), "")
		for _, w := range hostileWant {
			if !strings.Contains(text, w) {
				t.Errorf("%s: missing %s in %q", c.name, w, text)
			}
		}
		if strings.Contains(raw, "\x1b]") {
			t.Errorf("%s: OSC in output", c.name)
		}
	}
}

func TestMarkdownFallbacks(t *testing.T) {
	l, fb := Markdown([]byte(strings.Repeat("> ", 33)+"x"), 80, false)
	if fb != FbNested || l != nil {
		t.Errorf("33 quotes: fb %d, %d lines", fb, len(l))
	}
	if _, fb := Markdown([]byte(strings.Repeat("> ", 32)+"x"), 80, false); fb != FbNone {
		t.Errorf("32 quotes: fb %d", fb)
	}

	renderHook = func() { panic("boom") }
	l, fb = Markdown([]byte("x"), 80, false)
	renderHook = nil
	if fb != FbFailed || l != nil {
		t.Errorf("panic: fb %d, %d lines", fb, len(l))
	}

	// FbTooLarge: the cap is a var, lowered here so the test stays fast.
	old := maxRendered
	maxRendered = 100
	l, fb = Markdown([]byte(strings.Repeat("a paragraph of words\n\n", 40)), 80, false)
	maxRendered = old
	if fb != FbTooLarge || l != nil {
		t.Errorf("too large: fb %d, %d lines", fb, len(l))
	}
	if maxRendered != 8<<20 {
		t.Errorf("cap is %d, want 8 MiB", maxRendered)
	}
}

func TestMarkdownIgnoresEnvironment(t *testing.T) {
	_, a := lines(t, allElements, 60)
	t.Setenv("GLAMOUR_STYLE", "dark")
	t.Setenv("TERM", "dumb")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "1")
	_, b := lines(t, allElements, 60)
	if a != b {
		t.Errorf("output changed with the environment")
	}
}

func TestMarkdownEdges(t *testing.T) {
	for _, src := range []string{"", "\n\n", "---\n---\n"} {
		l, fb := Markdown([]byte(src), 40, false)
		if fb != FbNone || len(l) != 0 {
			t.Errorf("%q: fb %d, %d lines", src, fb, len(l))
		}
	}
	// Width below 1 counts as 1 and never panics.
	if _, fb := Markdown([]byte("# x\n\ntext"), 0, false); fb != FbNone {
		t.Errorf("w=0: fb %d", fb)
	}
	// Invalid UTF-8 shows as an escape.
	l, _ := lines(t, "a\xffb", 40)
	if got := strings.Join(plain(l), ""); !strings.Contains(got, `\xff`) {
		t.Errorf("invalid byte: %q", got)
	}
}

func TestMarkdownCharRefs(t *testing.T) {
	refs := []struct{ ref, want string }{
		{"&#x1b;", `\x1b`},
		{"&#X1B;", `\x1b`},
		{"&#27;", `\x1b`},
		{"&#0;", `\x00`},
		{"&#x202e;", `\u202e`},
		{"&#x2028;", `\u2028`},
		{"&#x200b;", `\u200b`},
		{"&#xfeff;", `\ufeff`},
		{"&#xe0041;", `\U000e0041`},
		{"&lrm;", `\u200e`},
		{"&rlm;", `\u200f`},
		{"&ZeroWidthSpace;", `\u200b`},
	}
	elems := []struct{ name, pre, post string }{
		{"paragraph", "a ", " b"},
		{"heading", "# a ", " b"},
		{"link label", "[a ", " b](https://x.test)"},
		{"table cell", "| h |\n|---|\n| a ", " b |"},
		{"code span", "`a ", " b`"},
		{"fence", "```\na ", " b\n```"},
	}
	for _, e := range elems {
		for _, r := range refs {
			l, _ := lines(t, e.pre+r.ref+e.post, 60)
			assertSafe(t, e.name+" "+r.ref, l)
			if got := strings.Join(plain(l), ""); !strings.Contains(got, r.want) {
				t.Errorf("%s %s: want %s in %q", e.name, r.ref, r.want, got)
			}
		}
	}
	// A reference that spells an SGR sequence adds none.
	_, raw := lines(t, "&#x1b;[31mX", 60)
	if strings.Contains(raw, "\x1b[31m") {
		t.Errorf("SGR from the file: %q", raw)
	}
	// Harmless references still decode.
	l, _ := lines(t, "a &amp; b &#169; c &#x41; &copy;", 60)
	if got := strings.Join(plain(l), ""); got != "a & b \u00a9 c A \u00a9" {
		t.Errorf("harmless refs: %q", got)
	}
	// Not references: left as written.
	for _, src := range []string{"&#;", "&#x;", "&#12345678;", "&#x1234567;", "&nosuchname;", "&#xd800;", "&#x110000;", "& ;"} {
		if got := escapeRefs([]string{src}); got[0] != src {
			t.Errorf("%q changed to %q", src, got[0])
		}
	}
}

func TestEscapeRefsShares(t *testing.T) {
	in := []string{"a &amp; b", "plain"}
	if out := escapeRefs(in); &out[0] != &in[0] {
		t.Error("allocated with no change")
	}
	in = []string{"x", "&#x1b;"}
	out := escapeRefs(in)
	if in[1] != "&#x1b;" || out[1] != `\x1b` {
		t.Errorf("in %q out %q", in, out)
	}
}

const mdLinkDoc = "see [docs](https://example.com/page) now\n"

func mdSeqs(l []Shown) string { return joinAll(l) }

func TestMarkdownLinksOn(t *testing.T) {
	on, fb := Markdown([]byte(mdLinkDoc), 80, true)
	if fb != FbNone {
		t.Fatalf("fb %d", fb)
	}
	off, _ := Markdown([]byte(mdLinkDoc), 80, false)
	s := mdSeqs(on)
	open := "\x1b]8;id="
	if n := strings.Count(s, open); n != 2 {
		t.Fatalf("want 2 opens (text and URL), got %d in %q", n, s)
	}
	if n := strings.Count(s, "\x1b]8;;\x1b\\"); n != 2 {
		t.Errorf("want 2 closes, got %d", n)
	}
	if !strings.Contains(s, ";https://example.com/page\x1b\\") || strings.Contains(s, "\a") {
		t.Errorf("form: %q", s)
	}
	if strings.Contains(mdSeqs(off), "\x1b]") {
		t.Errorf("links off kept an OSC: %q", mdSeqs(off))
	}
	if got, want := Plain(stripOSC(s)), Plain(mdSeqs(off)); got != want {
		t.Errorf("visible text differs:\n%q\n%q", got, want)
	}
}

// stripOSC removes OSC 8 sequences (ST-terminated), leaving the rest.
func stripOSC(s string) string {
	for {
		i := strings.Index(s, "\x1b]")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], "\x1b\\")
		if j < 0 {
			return s[:i]
		}
		s = s[:i] + s[i+j+2:]
	}
}

func TestMarkdownLinksRefused(t *testing.T) {
	for _, tg := range []string{
		"http://x", "file:///etc/passwd", "javascript:alert(1)", "data:text/html,x", "mailto:a@b",
		"ftp://x", "other.md", "../x", "#top", "https:///nohost",
		"https://e.com/a\\b", "https://e.com/a\"b", "https://e.com/a<b>",
	} {
		l, fb := Markdown([]byte("[t]("+tg+")\n"), 80, true)
		s := mdSeqs(l)
		if fb != FbNone && strings.Contains(s, "\x1b]") {
			t.Errorf("%q: fallback %d holds an OSC: %q", tg, fb, s)
		}
		if strings.Contains(s, "\x1b]8;id=") {
			t.Errorf("%q linked: %q", tg, s)
		}
	}
}

func TestMarkdownLinksHostile(t *testing.T) {
	for _, tg := range []string{
		"https://e.com/x\x1b]8;;\x1b\\", "https://e.com/x\a", "https://e.com/x\u009c",
		"https://e.com/x\u202e", "https://e.com/x&#27;", "https://e.com/x&#10;y", "https://e.com/x\x1b",
	} {
		l, fb := Markdown([]byte("[t]("+tg+")\n[u](https://e.com/ok)\n"), 80, true)
		s := mdSeqs(l)
		if fb != FbNone {
			if strings.Contains(s, "\x1b]") {
				t.Errorf("%q: fallback %d holds an OSC: %q", tg, fb, s)
			}
			continue
		}
		stripped := stripOSC(s)
		if strings.ContainsAny(stripped, "\a\u009c\u202e") || strings.Contains(stripped, "\x1b]") {
			t.Errorf("%q leaked: %q", tg, s)
		}
		if strings.Count(s, "\x1b]8;id=") != strings.Count(s, "\x1b]8;;\x1b\\") {
			t.Errorf("%q unbalanced: %q", tg, s)
		}
	}
}

func TestMarkdownLinksWrapped(t *testing.T) {
	src := "[" + strings.Repeat("word ", 12) + "end](https://e.com/x)\n"
	l, fb := Markdown([]byte(src), 20, true)
	if fb != FbNone {
		t.Fatal(fb)
	}
	n := 0
	for _, ln := range l {
		o, c := strings.Count(ln.s, "\x1b]8;id="), strings.Count(ln.s, "\x1b]8;;\x1b\\")
		if o != c {
			t.Errorf("line not closed: %q", ln.s)
		}
		n += o
	}
	if n < 3 {
		t.Errorf("only %d link opens over %d lines", n, len(l))
	}
}

func TestMarkdownManyLinks(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		b.WriteString("[a](https://e.com/x) ")
	}
	if _, fb := Markdown([]byte(b.String()), 80, true); fb != FbNone && fb != FbTooLarge {
		t.Errorf("5000 links: fb %d", fb)
	}
	big := "[a](https://e.com/" + strings.Repeat("a", 1<<20) + ")\n"
	l, fb := Markdown([]byte(big), 80, true)
	if fb == FbNone && strings.Contains(mdSeqs(l), "\x1b]8;id=") {
		t.Error("1 MiB target was linked")
	}
}

// List items follow each other with no blank line, at every level and for every
// kind of list, also when the source has blank lines between them. A blank line
// still separates a list from the text around it.
func TestMarkdownItemSpacing(t *testing.T) {
	src := "Intro.\n\n- one\n\n- two\n  - a\n  - b\n\n1. first\n2. second\n\n- [ ] task\n- [x] done\n\nx\x1fy\nz\n"
	l, _ := lines(t, src, 60)
	got := strings.Join(plain(l), "\n")
	want := strings.Join([]string{
		"Intro.", "",
		"• one", "• two", "  • a", "  • b", "",
		"1. first", "2. second", "",
		"[ ] task", "[x] done", "",
		`x\x1fy z`,
	}, "\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// An item's wrapped lines start under its text, nested, numbered, task and
// quoted alike, and no line passes the width.
func TestMarkdownItemHang(t *testing.T) {
	long := " item text long enough to wrap around the pane width for sure"
	src := "-" + long + "\n  -" + long + "\n\n1." + long + "\n\n- [ ]" + long + "\n\n> -" + long + "\n"
	l, _ := lines(t, src, 40)
	got := plain(l)
	want := []string{
		"• item text long enough to wrap around",
		"  the pane width for sure",
		"  • item text long enough to wrap around",
		"    the pane width for sure", "",
		"1. item text long enough to wrap around",
		"   the pane width for sure", "",
		"[ ] item text long enough to wrap around",
		"    the pane width for sure", "",
		"│",
		"│• item text long enough to wrap around",
		"│  the pane width for sure",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, s := range l {
		if Width(s) > 40 {
			t.Errorf("%q is %d wide", Plain(s.s), Width(s))
		}
	}
}

// An item's later paragraphs start under its text after one blank line: when
// wrapped, nested, numbered, task, quoted, and after a nested list or code.
func TestMarkdownItemParagraphs(t *testing.T) {
	long := "text long enough to wrap around the pane width"
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"bullet", "- one\n\n  " + long + "\n\n  third\n\n- two\n", []string{
			"• one", "", "  text long enough to wrap", "  around the pane width", "", "  third", "• two"}},
		{"nested", "- a\n  - b\n\n    c\n\n  d\n- e\n", []string{
			"• a", "  • b", "", "    c", "", "  d", "• e"}},
		{"numbered", "9. a\n\n   b\n10. c\n\n    d\n", []string{
			"9. a", "", "   b", "10. c", "", "    d"}},
		{"task", "- [ ] a\n\n  b\n- [x] c\n", []string{"[ ] a", "", "    b", "[x] c"}},
		{"quoted", "> - a\n>\n>   " + long + "\n> - b\n", []string{
			"│", "│• a", "│", "│  text long enough to wrap", "│  around the pane width", "│• b"}},
		{"after code", "- a\n\n  ```\n  x\n  ```\n\n  b\n- c\n", []string{"• a", "  x", "", "  b", "• c"}},
		{"after code, tight", "- a\n  ```\n  x\n  ```\n  b\n- c\n", []string{"• a", "  x", "", "  b", "• c"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, _ := lines(t, c.src, 28)
			got, want := strings.Join(plain(l), "\n"), strings.Join(c.want, "\n")
			if got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// A quote or heading in an item gets its own lines, indented like a nested
// list and wrapped to fit. One blank line sets it off from the text around it,
// and none comes before the next item.
func TestMarkdownItemBlocks(t *testing.T) {
	long := "text long enough to wrap around the pane"
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"heading", "- a\n\n  # " + long + "\n\n  b\n- c\n", []string{
			"• a", "", "  ▌ text long enough to wrap", "  around the pane", "", "  b", "• c"}},
		{"quote", "- a\n  > " + long + "\n- b\n\nEnd.\n", []string{
			"• a", "", "  │text long enough to wrap", "  │around the pane", "• b", "", "End."}},
		{"first", "- > q\n\n  a\n- # H\n- b\n", []string{"•", "  │q", "", "  a", "• ▌ H", "• b"}},
		{"nested", "- a\n  - b\n    > q\n\n    # H\n  - c\n- d\n  > last\n\nEnd.\n", []string{
			"• a", "  • b", "", "    │q", "", "    ▌ H", "  • c", "• d", "", "  │last", "", "End."}},
		{"numbered and task", "1. a\n   > q\n2. b\n\n- [ ] t\n  # H\n", []string{
			"1. a", "", "   │q", "2. b", "", "[ ] t", "", "    ▌ H"}},
		{"quoted", "> - a\n>   > q\n>\n>   # H\n> - b\n", []string{
			"│", "│• a", "│", "│  │q", "│", "│  ▌ H", "│• b"}},
		{"beside code and lists", "- a\n  > q\n\n  ```\n  x\n  ```\n  # H\n  - s\n- b\n", []string{
			"• a", "", "  │q", "", "  x", "", "  ▌ H", "  • s", "• b"}},
		{"list in the quote", "- a\n  > b\n  > - c\n  >   > d\n\n  e\n", []string{
			"• a", "", "  │b", "  │", "  │ • c", "  │", "  │   │d", "", "  e"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, _ := lines(t, c.src, 28)
			got, want := strings.Join(plain(l), "\n"), strings.Join(c.want, "\n")
			if got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			for _, s := range l {
				if Width(s) > 28 {
					t.Errorf("%q is %d wide", Plain(s.s), Width(s))
				}
			}
		})
	}
}

// Rules, HTML blocks and tables in an item get their own lines too. A rule
// shrinks to fit, and no text is lost.
func TestMarkdownItemRulesHTMLTables(t *testing.T) {
	table := "| a | b |\n  |--|--|\n  | 1 | 2 |\n"
	rule := func(n int) string { return strings.Repeat("─", n) }
	for _, c := range []struct {
		name, src string
		w         int
		want      []string
	}{
		{"rule", "- a\n\n  ---\n\n  b\n- c\n  ***\n- d\n", 40, []string{
			"• a", "", "  " + rule(32), "", "  b", "• c", "", "  " + rule(32), "• d"}},
		{"narrow rule", "- a\n  - b\n\n    ***\n- c\n", 28, []string{
			"• a", "  • b", "", "    " + rule(24), "• c"}},
		{"quoted rule", "> - a\n>\n>   ---\n> - b\n", 28, []string{
			"│", "│• a", "│", "│  " + rule(25), "│• b"}},
		{"html", "- a\n\n  <div>x</div>\n\n- b\n\n  <p>\n  one\n  </p>\n\n  c\n", 28, []string{
			"• a", "", "  x", "• b", "", "  one", "", "  c"}},
		{"hidden html", "- a\n\n  <!-- x -->\n\n  b\n- c\n\n  <!-- x -->\n- d\n", 28, []string{
			"• a", "", "  b", "• c", "• d"}},
		{"table", "- a\n\n  " + table + "\n  b\n- c\n", 23, []string{
			"• a", "", "   a        │ b", "  " + rule(10) + "┼" + rule(10), "   1        │ 2", "", "  b", "• c"}},
		{"first", "- ***\n- <div>x</div>\n- " + table + "- b\n", 23, []string{
			"•", "  " + rule(21), "• x", "•", "   a        │ b", "  " + rule(10) + "┼" + rule(10), "   1        │ 2", "• b"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l, _ := lines(t, c.src, c.w)
			p := plain(l)
			for i := range p {
				p[i] = strings.TrimRight(p[i], " ")
			}
			got, want := strings.Join(p, "\n"), strings.Join(c.want, "\n")
			if got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// Every block in an item starts under the item's text, whatever the width of
// its bullet, number or task box, and wraps to fit.
func TestMarkdownItemColumn(t *testing.T) {
	for _, c := range []struct {
		marker string
		col    int
	}{{"- ", 2}, {"1. ", 3}, {"10. ", 4}, {"- [ ] ", 4}} {
		in := strings.Repeat(" ", len(strings.TrimSuffix(c.marker, "[ ] ")))
		src := c.marker + "a\n" + in + "- sub\n\n" + in + "```\n" + in + "code\n" + in + "```\n\n" +
			in + "> q\n\n" + in + "# H\n\n" + in + "---\n\n" + in + "<p>html</p>\n\n" + in + "para\n\n" +
			in + "| c |\n" + in + "|--|\n" + in + "| 1 |\n\nEnd.\n"
		l, _ := lines(t, src, 30)
		p := plain(l)[1:]
		pad := strings.Repeat(" ", c.col)
		for _, want := range []string{"• sub", "code", "│q", "▌ H", strings.Repeat("─", 30-c.col), "html", "para", " c"} {
			found := false
			for _, s := range p {
				found = found || strings.TrimRight(s, " ") == pad+want
			}
			if !found {
				t.Errorf("%q: %q is not at column %d in\n%s", c.marker, want, c.col, strings.Join(p, "\n"))
			}
		}
		if n := len(p); p[n-1] != "End." || p[n-2] != "" {
			t.Errorf("%q: list is not set off from the text after it", c.marker)
		}
		for _, s := range l {
			if Width(s) > 30 {
				t.Errorf("%q: %q is %d wide", c.marker, Plain(s.s), Width(s))
			}
		}
	}
}

// Outside lists, a rule shrinks to fit and an HTML block has a blank line on
// each side. Hidden HTML adds none.
func TestMarkdownRulesAndHTML(t *testing.T) {
	src := "a\n\n---\n\n<p>x</p>\n\nb\n\n<!-- c -->\n\n> q\n>\n> ---\n\n<p>y</p>\n\n- d\n\n<p>z</p>\n"
	for _, c := range []struct{ w, rule, quoted int }{{24, 24, 23}, {32, 32, 31}, {60, 32, 32}} {
		l, _ := lines(t, src, c.w)
		want := strings.Join([]string{
			"a", "", strings.Repeat("─", c.rule), "", "x", "", "b", "",
			"│q", "│", "│" + strings.Repeat("─", c.quoted), "", "y", "", "• d", "", "z",
		}, "\n")
		if got := strings.Join(plain(l), "\n"); got != want {
			t.Errorf("w %d: got\n%s\nwant\n%s", c.w, got, want)
		}
	}
}

// The blank lines added in a quoted list leave its bar's colour alone.
func TestMarkdownItemBlocksBar(t *testing.T) {
	l, _ := lines(t, "> - a\n>\n>   p\n>\n>   > q\n>\n>   # H\n> - b\n", 28)
	for i, s := range l {
		if !strings.HasPrefix(s.s, "│") {
			t.Errorf("line %d: bar is styled: %q", i, s.s)
		}
	}
}

// Quotes and items nested in turn, up to the depth limit, render in time.
func TestMarkdownItemBlocksDeep(t *testing.T) {
	start := time.Now()
	for _, w := range []int{12, 80} {
		for _, src := range []string{
			strings.Repeat("- > ", maxNest/2) + "x\n",
			strings.Repeat("100000000. ", maxNest) + "x\n",
		} {
			l, _ := lines(t, src, w)
			assertSafe(t, "deep", l)
		}
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}

// A wrapped item of hostile text stays safe and inside the width.
func TestMarkdownItemHangHostile(t *testing.T) {
	bad := "x\x1b[31m\u202e\a\x00\r\u2028\x17\x1c\x1d\x1e\x1fy "
	for _, w := range []int{12, 20, 40} {
		l, _ := lines(t, "- "+strings.Repeat(bad, 6)+"\n  - [ ] "+strings.Repeat(bad, 6)+"\n\n    "+strings.Repeat(bad, 6)+"\n\n    > "+strings.Repeat(bad, 6)+"\n\n    # "+strings.Repeat(bad, 6)+"\n\n    ---\n\n    <p>"+strings.Repeat(bad, 6)+"</p>\n\n    | a |\n    |--|\n    | "+strings.Repeat(bad, 6)+" |\n", w)
		assertSafe(t, "hang", l)
		for _, s := range l {
			if Width(s) > w {
				t.Errorf("w %d: %q is %d wide", w, Plain(s.s), Width(s))
			}
		}
	}
}
