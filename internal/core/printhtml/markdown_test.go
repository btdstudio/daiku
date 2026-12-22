package printhtml

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func mdPage(d mdDoc) string {
	var b strings.Builder
	for _, bl := range d.blocks {
		b.WriteString(bl.html)
	}
	return b.String()
}

func mdEndings(t *testing.T, src string, check func(t *testing.T, d mdDoc)) {
	t.Helper()
	t.Run("lf", func(t *testing.T) { check(t, convertMarkdown(src)) })
	t.Run("crlf", func(t *testing.T) { check(t, convertMarkdown(strings.ReplaceAll(src, "\n", "\r\n"))) })
}

func TestMarkdownConverted(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"headings", "# One\n## Two ##\n###### Six\n####### seven", "<h1>One</h1>\n<h2>Two</h2>\n<h6>Six</h6>\n<p>####### seven</p>\n"},
		{"soft wrap", "a first\n  second\nthird", "<p>a first\nsecond\nthird</p>\n"},
		{"two paragraphs", "a\n\nb  ", "<p>a</p>\n<p>b</p>\n"},
		{"bold", "**big** and **two\nlines**", "<p><strong>big</strong> and <strong>two\nlines</strong></p>\n"},
		{"lone marks", "snake_case 5 * 3 a ` b _ c **d", "<p>snake_case 5 * 3 a ` b _ c **d</p>\n"},
		{"lone tildes", "~5 days or ~10 days", "<p>~5 days or ~10 days</p>\n"},
		{"ampersand", "R&D & more &nothing;", "<p>R&amp;D &amp; more &amp;nothing;</p>\n"},
		{"link", "see [the **site**](https://example.com/a_(b)?x=1&y=2 \"T\")", "<p>see <a href=\"https://example.com/a_(b)?x=1&amp;y=2\">the <strong>site</strong></a></p>\n"},
		{"mail", "[m](<mailto:a@example.com>)", "<p><a href=\"mailto:a@example.com\">m</a></p>\n"},
		{"bold link", "**[a](HTTP://example.com)**", "<p><strong><a href=\"HTTP://example.com\">a</a></strong></p>\n"},
		{"brackets", "[FILL] and [a] (b) [^1]", "<p>[FILL] and [a] (b) [^1]</p>\n"},
		{"not a definition", "[Note]: call them", "<p>[Note]: call them</p>\n"},
		{"bullets", "- a\n- b\nwrapped\n  more\n\n- c", "<ul>\n<li>a</li>\n<li>b\nwrapped\nmore</li>\n<li>c</li>\n</ul>\n"},
		{"other bullets", "* a\n\n+ b", "<ul>\n<li>a</li>\n</ul>\n<ul>\n<li>b</li>\n</ul>\n"},
		{"numbers", "1. a\n2. b", "<ol>\n<li>a</li>\n<li>b</li>\n</ol>\n"},
		{"start", "3) a\n4) b", "<ol start=\"3\">\n<li>a</li>\n<li>b</li>\n</ol>\n"},
		{"list interrupts", "text\n- a", "<p>text</p>\n<ul>\n<li>a</li>\n</ul>\n"},
		{"number in text", "built in\n2026. Then", "<p>built in\n2026. Then</p>\n"},
		{"table", "| | B | C | D |\n|---|:--|:-:|--:|\n| a \\| b | **c** | | d |",
			"<table>\n<thead>\n<tr><th></th><th style=\"text-align:left\">B</th><th style=\"text-align:center\">C</th><th style=\"text-align:right\">D</th></tr>\n</thead>\n<tbody>\n" +
				"<tr><td>a | b</td><td style=\"text-align:left\"><strong>c</strong></td><td style=\"text-align:center\"></td><td style=\"text-align:right\">d</td></tr>\n</tbody>\n</table>\n"},
		{"escapes", `\*a\* \_b\_ \# \[c](d) \<!-- e --> f\g`, "<p>*a* _b_ # [c](d) &lt;!-- e --&gt; f\\g</p>\n"},
		{"raw html", "<div class=\"x\">\n<b>a</b> <i data-x=\"**y**\">", "<p>&lt;div class=&#34;x&#34;&gt;\n&lt;b&gt;a&lt;/b&gt; &lt;i data-x=&#34;**y**&#34;&gt;</p>\n"},
		{"footnote marks mid-line", "a\nb [^1]: c [^ d]: e", "<p>a\nb [^1]: c [^ d]: e</p>\n"},
		{"empty", "\n\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			mdEndings(t, c.src, func(t *testing.T, d mdDoc) {
				if len(d.refused)+len(d.warned) != 0 {
					t.Fatalf("problems: %v %v", d.refused, d.warned)
				}
				if got := mdPage(d); got != c.want {
					t.Errorf("got  %q\nwant %q", got, c.want)
				}
			})
		})
	}
}

func TestMarkdownRefused(t *testing.T) {
	for _, c := range []struct {
		name, src string
		line      int
		what      string
	}{
		{"setext =", "Title\n===", 2, "underlined"},
		{"setext -", "Title\n-", 2, "underlined"},
		{"setext in item", "- a\n  ---", 2, "underlined"},
		{"rule", "a\n\n---", 3, "rule"},
		{"spaced rule", "* * *", 1, "rule"},
		{"rule after list", "- a\n---", 2, "rule"},
		{"hard break spaces", "a  \nb", 1, "hard line break"},
		{"hard break slash", "- a\\\n  b", 1, "hard line break"},
		{"underscore bold", "x\n__b__", 2, "underscores"},
		{"italic star", "*a*", 1, "italics"},
		{"italic underscore", "an _a_ b", 1, "italics"},
		{"bold italic", "***a***", 1, "italics"},
		{"italic over lines", "a *b\nc* d", 1, "italics"},
		{"code span", "a `b` c", 1, "code"},
		{"code span over lines", "a `<!--\nb` -->", 1, "code"},
		{"comment in code", "`<!-- a -->`", 1, "code"},
		{"strike", "~~a~~", 1, "struck"},
		{"single strike", "~a~", 1, "struck"},
		{"image", "![a](https://example.com/x.png)", 1, "image"},
		{"definition", "[a][b]\n\n[b]: https://example.com", 3, "reference"},
		{"definition two lines", "[b]:\nhttps://example.com \"t\"", 1, "reference"},
		{"definition in item", "- [b]: /x", 1, "reference"},
		{"footnote", "a[^1]\n\n[^1]: note here", 3, "footnote"},
		{"footnote after text", "See the note[^1].\n[^1]: Prices exclude tax.", 2, "footnote"},
		{"footnote in item", "- See the note[^1].\n  [^1]: Prices exclude tax.", 2, "footnote"},
		{"autolink", "<https://example.com>", 1, "angle brackets"},
		{"mail autolink", "<a@example.com>", 1, "angle brackets"},
		{"nested", "- a\n  - b", 2, "nested list"},
		{"nested after blank", "- a\n\n  1. b", 3, "nested list"},
		{"nested on one line", "- - a", 1, "nested list"},
		{"task", "- [ ] a", 1, "task list"},
		{"done task", "1. [x] a", 1, "task list"},
		{"item paragraphs", "- a\n\n  b", 3, "several paragraphs"},
		{"heading in item", "- # a", 1, "block inside a list item"},
		{"quote in item", "- a\n  > b", 2, "block inside a list item"},
		{"empty item", "- a\n-\n- b", 2, "empty list item"},
		{"code in item", "-     a", 1, "code"},
		{"fence", "a\n```\n<!--\n```", 2, "code block"},
		{"tilde fence", "~~~\n*a*\n~~~", 1, "code block"},
		{"indented", "a\n\n    b", 3, "code block"},
		{"tab indented", "\tb", 1, "code block"},
		{"quote", "> a\n> b", 1, "quote"},
		{"entity", "a&nbsp;b", 1, "entity"},
		{"numeric entity", "&#42;a", 1, "entity"},
		{"no outer pipes", "a | b\n--|--\n1 | 2", 1, "outer pipes"},
		{"no closing pipe", "| a | b\n|---|---|", 1, "outer pipes"},
		{"row without pipes", "| a |\n|---|\ntext", 3, "outer pipes"},
		{"short row", "| a | b |\n|---|---|\n| 1 |", 3, "number of cells"},
		{"long row", "| a |\n|---|\n| 1 | 2 |", 3, "number of cells"},
		{"short delimiter", "| a | b |\n|---|", 2, "number of cells"},
		{"table after item", "- a\n| b |\n|---|", 2, "list item"},
		{"unclosed comment", "a\n\nb <!-- c\nd", 3, "never closed"},
		{"text after comment", "<!-- a --> **b**", 1, "after a comment"},
		{"text after long comment", "<!--\na\n--> b", 3, "after a comment"},
		{"text between comments", "<!-- a --> b <!-- c\nd -->", 1, "after a comment"},
		{"text between long comments", "<!-- a\nb --> c <!-- d\ne -->", 2, "after a comment"},
		{"comment over blank", "a <!--\n\n--> b", 1, "past its paragraph"},
		{"comment over list", "a <!--\n- b\n--> c", 1, "past its paragraph"},
		{"comment in heading", "# a <!--\nb -->", 1, "past its paragraph"},
		{"indented comment", "a\n\n    <!-- b -->", 3, "code block"},
		{"comment over item", "- a <!--\n2) --> b", 1, "past its paragraph"},
		{"delimiter in item", "- a\n|-", 2, "delimiter row"},
		{"delimiter in text", "x\n2)\n|-", 3, "delimiter row"},
		{"rule in item", "+ a\n    * * *", 2, "block inside a list item"},
		{"comment over comment", "a <!--\n<!-- -->", 1, "past its paragraph"},
		{"indented comment in text", "a\n    <!--\n\n-->", 2, "past its paragraph"},
		{"uneven strike", "~~a~", 1, "struck"},
		{"lone cr", "a\rb", 1, "carriage return"},
	} {
		t.Run(c.name, func(t *testing.T) {
			mdEndings(t, c.src, func(t *testing.T, d mdDoc) {
				for _, p := range d.refused {
					if p.Line == c.line && strings.Contains(p.What, c.what) {
						if strings.ContainsAny(p.Text, "\n\x00") || p.Text == "" {
							t.Errorf("text %q", p.Text)
						}
						return
					}
				}
				t.Errorf("want line %d %q, got %v", c.line, c.what, d.refused)
			})
		})
	}
}

func TestMarkdownListsEveryProblem(t *testing.T) {
	d := convertMarkdown("*a*\n\n> q\n\n- b\n  - c\n\n`d` and ![e](f)")
	var lines []int
	for _, p := range d.refused {
		lines = append(lines, p.Line)
	}
	if want := []int{1, 3, 6, 8, 8}; !slices.Equal(lines, want) {
		t.Errorf("lines %v, want %v: %v", lines, want, d.refused)
	}
}

func TestMarkdownComments(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"one line", "<!-- a -->\nb", "<p>b</p>\n"},
		{"inline", "a<!-- x -->b <!---->c<!-->", "<p>ab c</p>\n"},
		{"multi-line", "a\n<!--\n\n# hidden\n-->\nb", "<p>a</p>\n<p>b</p>\n"},
		{"inline multi-line", "a <!-- x\ny --> b", "<p>a  b</p>\n"},
		{"splits lists", "1. a\n<!-- c -->\n1. b", "<ol>\n<li>a</li>\n</ol>\n<ol>\n<li>b</li>\n</ol>\n"},
		{"inside item", "1. a\n   <!-- c -->\n1. b", "<ol>\n<li>a</li>\n<li>b</li>\n</ol>\n"},
		{"two on a line", "<!-- a --> <!-- b\nc -->\nd", "<p>d</p>\n"},
		{"in cell", "| a<!-- | --> |\n|---|", "<table>\n<thead>\n<tr><th>a</th></tr>\n</thead>\n</table>\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			mdEndings(t, c.src, func(t *testing.T, d mdDoc) {
				if len(d.refused) != 0 {
					t.Fatalf("refused: %v", d.refused)
				}
				if got := mdPage(d); got != c.want {
					t.Errorf("got  %q\nwant %q", got, c.want)
				}
			})
		})
	}
}

func TestMarkdownLinesAndText(t *testing.T) {
	mdEndings(t, "<!--\nx\n-->\nintro\n\n# The **big** [one](https://example.com)\n\n- a b\n- c\n  d\n\n| e | f g |\n|---|---|\n\nlast", func(t *testing.T, d mdDoc) {
		var ends []int
		for _, b := range d.blocks {
			ends = append(ends, b.end)
		}
		if want := []int{4, 6, 10, 13, 15}; !slices.Equal(ends, want) {
			t.Errorf("ends %v, want %v", ends, want)
		}
		if d.words != 12 {
			t.Errorf("words %d", d.words)
		}
		if d.title != "The big one" {
			t.Errorf("title %q", d.title)
		}
	})
	if got := convertMarkdown("- a\n  b\n- c").title; got != "a b c" {
		t.Errorf("title %q", got)
	}
}

// Every word outside a comment is on the page, or the document is refused.
func TestMarkdownKeepsText(t *testing.T) {
	// "@" becomes a word of its own. The comments are whole, so no word is in one.
	pieces := []string{"@", "<!-- x -->", "<!-- x\ny -->", " ", "\n", "- ", "1. "}
	var build func(depth int, src string, words []string)
	build = func(depth int, src string, words []string) {
		if d := convertMarkdown(src); len(d.refused) == 0 {
			page := mdPage(d)
			for _, w := range words {
				if !strings.Contains(page, w) {
					t.Fatalf("%q lost %q: %q", src, w, page)
				}
			}
		}
		if depth == 6 {
			return
		}
		for _, p := range pieces {
			if p == "@" {
				w := "w" + strconv.Itoa(len(words))
				build(depth+1, src+w, append(words, w))
			} else {
				build(depth+1, src+p, words)
			}
		}
	}
	build(0, "", nil)
}

// mdOwn matches each tag the converter may write. All text is escaped, so every
// "<" in the output starts a tag.
var mdOwn = regexp.MustCompile(`^(</?(h[1-6]|p|strong|a|ul|ol|li|table|thead|tbody|tr|th|td)>|<ol start="[0-9]+">|<t[hd] style="text-align:(left|center|right)">|<a href="(?i:https?://|mailto:)[^"<>\x00-\x20]*">)`)

func mdSafe(t *testing.T, page string) {
	t.Helper()
	for i := range page {
		if page[i] == '<' && !mdOwn.MatchString(page[i:]) {
			t.Fatalf("unknown markup at %q in %q", page[i:], page)
		}
	}
}

func TestMarkdownSafety(t *testing.T) {
	for _, src := range []string{
		"<script>alert(1)</script>",
		"<img src=x onerror=alert(1)>",
		"<SCRIPT\nSRC=//example.com/x.js></SCRIPT>",
		"# <a href=\"javascript:x\" onclick='y'>",
		"| <iframe> |\n|---|\n| <style> |",
		"[a](https://example.com/\"onmouseover=\"x)",
	} {
		d := convertMarkdown(src)
		mdSafe(t, mdPage(d))
	}
	for _, address := range []string{
		"javascript:alert(1)", "JaVaScRiPt:alert(1)", "<java\tscript:alert(1)>", "<\x01javascript:x>",
		"javascript&#58;alert(1)", "&#x6A;avascript:x", "javascript&colon;x", "https://example.com/&#10;",
		"<https://example.com/\x7f>", "data:text/html,x", "vbscript:x", "file:///etc/x", "//example.com", "/a", "#a", "", `javascript\:x`,
	} {
		d := convertMarkdown("x\n[**go** now](" + address + ")")
		if want := "<p>x\n<strong>go</strong> now</p>\n"; mdPage(d) != want {
			t.Errorf("%q: got %q", address, mdPage(d))
		}
		if len(d.refused) != 0 || len(d.warned) != 1 || d.warned[0].Line != 2 {
			t.Errorf("%q: refused %v warned %v", address, d.refused, d.warned)
		}
	}
}

func FuzzMarkdown(f *testing.F) {
	for _, s := range []string{
		"# a\n\n- **b** [c](https://d)\n1. e", "| a | b |\n|:--|--:|\n| \\| | <x> |", "a <!-- b\nc --> d\n<!--",
		"![[[a](b)](c)](d) ***e_f*** ~g~ `h`", "> q\n```\nx\n```\n\n    y\n---\n[z]: /u", "- a\n\n  b\n  - c\r\n\t* [ ] d",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		d := convertMarkdown(src)
		mdSafe(t, mdPage(d))
		lines := strings.Count(src, "\n") + 1
		for _, p := range append(d.refused, d.warned...) {
			if p.Line < 1 || p.Line > lines {
				t.Fatalf("line %d of %d", p.Line, lines)
			}
		}
	})
}
