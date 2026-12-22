package printhtml

import (
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

// The timeline's table ends on line 9, and line 10 is a blanked marker.
const pageSource = `# Portal & billing

<!-- a note of my own -->
Read [the brief](https://example.com/brief).


| Case | Length |
|------|--------|
| Shortest | 1 week |

## Scope

- Sign in
`

func pageOf(source string, after int) Page {
	return Page{Source: source, Timeline: timelineOf("week", 1, 2, 4), After: after}
}

func pageHTML(t *testing.T, p Page) string {
	t.Helper()
	r := Render(p)
	if r.HTML == nil {
		t.Fatalf("refused: %v", r.Refused)
	}
	return string(r.HTML)
}

func TestPageRender(t *testing.T) {
	got := pageHTML(t, pageOf(pageSource, 10))
	head := "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n" +
		"<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'\">\n" +
		"<title>Portal &amp; billing</title>\n<style>\n"
	if !strings.HasPrefix(got, head) {
		t.Errorf("head:\n%s", got)
	}
	want := "</table>\n" + timelineSVG(timelineOf("week", 1, 2, 4)) + "<h2>Scope</h2>\n"
	if !strings.Contains(got, want) {
		t.Errorf("the graphic isn't straight after the table:\n%s", got)
	}
	if strings.Count(got, "<svg") != 1 || strings.Contains(got, "of my own") {
		t.Errorf("page:\n%s", got)
	}
}

func TestPageGraphicPlace(t *testing.T) {
	for _, c := range []struct {
		after        int
		before, next string
	}{
		{0, "<body>\n", "<h1>"},
		{4, "</a>.</p>\n", "<table>"},
		{8, "</a>.</p>\n", "<table>"}, // inside the table
		{9, "</table>\n", "<h2>"},
		{99, "</ul>\n", "</body>"},
	} {
		got := pageHTML(t, pageOf(pageSource, c.after))
		want := c.before + timelineSVG(timelineOf("week", 1, 2, 4)) + c.next
		if !strings.Contains(got, want) {
			t.Errorf("after %d:\n%s", c.after, got)
		}
	}
	if got := pageHTML(t, Page{Source: pageSource, After: 9}); strings.Contains(got, "<svg") {
		t.Error("a graphic with no bars")
	}
}

func TestPageTitle(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"intro\n\n## Later **heading**", "Later heading"},
		{"Just <b>this</b>\nhere\n\nand more", "Just &lt;b&gt;this&lt;/b&gt; here"},
		{"</title><script>x</script>", "&lt;/title&gt;&lt;script&gt;x&lt;/script&gt;"},
		{"", ""},
	} {
		got := pageHTML(t, Page{Source: c.source})
		if !strings.Contains(got, "<title>"+c.want+"</title>") {
			t.Errorf("%q:\n%s", c.source, got)
		}
	}
}

func TestPageCSS(t *testing.T) {
	got := pageHTML(t, pageOf(pageSource, 9))
	for _, want := range []string{
		"@page{margin:14mm 16mm;",
		`@top-left{content:""}`, `@top-center{content:""}`, `@top-right{content:""}`,
		`@bottom-left{content:""}`, `@bottom-center{content:""}`, `@bottom-right{content:""}`,
		`body{margin:0;font:10pt/1.32 system-ui,"Segoe UI",Arial,sans-serif;`,
		"h1{font-size:18pt;margin:0 0 4pt}", "h2{font-size:11.5pt;margin:7pt 0 2pt}",
		"break-after:avoid", "break-inside:avoid", "border-collapse:collapse",
		".timeline{display:block;width:100%;max-width:150mm;height:auto;margin:6pt 0;",
		"font-size:12px", "stroke:", ".timeline-bar-2{fill:#224466}", "@media screen{",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q", want)
		}
	}
	if strings.Contains(got, "size:A4") || strings.Contains(got, "size:letter") || strings.Contains(got, "url(") {
		t.Error("the page sets a paper size or loads something")
	}
}

// pageText parses the page, fails on anything that could run or load, and
// returns the words of its body.
func pageText(t *testing.T, page string) []string {
	t.Helper()
	known := strings.Fields("html head meta title style body h1 h2 h3 h4 h5 h6 p strong a ul ol li table thead tbody tr th td svg text rect line")
	var words []string
	var open []string
	d := xml.NewDecoder(strings.NewReader(page))
	d.Strict, d.AutoClose, d.Entity = false, []string{"meta"}, xml.HTMLEntity
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return words
		}
		if err != nil {
			t.Fatalf("bad markup: %v\n%s", err, page)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			name := tok.Name.Local
			open = append(open, name)
			if !slices.Contains(known, name) {
				t.Errorf("element %s", name)
			}
			for _, a := range tok.Attr {
				n, v := a.Name.Local, strings.ToLower(a.Value)
				if strings.HasPrefix(n, "on") || n == "src" || n == "href" && name != "a" {
					t.Errorf("attribute %s on %s", n, name)
				}
				if strings.Contains(v, "//") && !(name == "a" && n == "href") {
					t.Errorf("address in %s %s=%q", name, n, a.Value)
				}
			}
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.CharData:
			if slices.Contains(open, "body") {
				words = append(words, strings.Fields(string(tok))...)
			}
		}
	}
}

func TestPageSafeAndOnlyItsText(t *testing.T) {
	source := "# Title\n\n<script src=//example.com/x.js>a()</script>\n\n" +
		"[go](javascript:x) <img src=x onerror=y>"
	p := Page{Source: source, After: 99, Timeline: Timeline{Unit: "week", Bars: []Bar{{"Shortest", 1, "1 week"}}}}
	r := Render(p)
	if r.HTML == nil || len(r.Warned) != 1 || r.Warned[0].Line != 5 {
		t.Fatalf("refused %v, warned %v", r.Refused, r.Warned)
	}
	got := strings.Join(pageText(t, string(r.HTML)), " ")
	want := "Title <script src=//example.com/x.js>a()</script> go <img src=x onerror=y> " +
		"Shortest: 1 week Weeks from the start"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	pageText(t, pageHTML(t, pageOf(pageSource, 9)))
}

func TestPageRefused(t *testing.T) {
	r := Render(pageOf("*a*\n\n---", 1))
	if r.HTML != nil || len(r.Refused) != 2 {
		t.Errorf("html %q, refused %v", r.HTML, r.Refused)
	}
}

func TestPageWords(t *testing.T) {
	// Portal & billing (3), Read the brief. (3), the table (5), Scope, Sign in.
	const want = 14
	if got := Render(pageOf(pageSource, 9)).Words; got != want {
		t.Errorf("words %d, want %d", got, want)
	}
}

func TestPageBytes(t *testing.T) {
	got := pageHTML(t, pageOf(pageSource, 9))
	if got != pageHTML(t, pageOf(pageSource, 9)) {
		t.Error("two renders differ")
	}
	if got != pageHTML(t, pageOf(strings.ReplaceAll(pageSource, "\n", "\r\n"), 9)) {
		t.Error("a CRLF source gives other bytes")
	}
	if strings.Contains(got, "\r") {
		t.Error("a carriage return")
	}
}

// pageSigned ends body with a hash line that matches it.
func pageSigned(body string) string {
	return body + fmt.Sprintf("<!-- sha256:%x -->\n", sha256.Sum256([]byte(body)))
}

func TestPageUnchanged(t *testing.T) {
	// A source can't write a hash line of its own.
	page := pageHTML(t, pageOf(pageSource+"\n<!-- x -->\n\nsha256 <!\\-- sha256:00 -->\n", 9))
	at := strings.LastIndex(page, "<!-- sha256:")
	body, last := page[:at], page[at:]
	if page != pageSigned(body) {
		t.Fatalf("hash line %q", last)
	}
	if strings.Contains(strings.ToLower(last), "daiku") || strings.Count(page, "<!--") != 1 {
		t.Errorf("comments in:\n%s", page)
	}
	crlf := strings.ReplaceAll(page, "\n", "\r\n")
	for name, p := range map[string]string{"fresh": page, "CRLF": crlf} {
		if !Unchanged([]byte(p)) {
			t.Errorf("%s: changed", name)
		}
	}
	for name, p := range map[string]string{
		"edited":            strings.Replace(page, "Sign in", "Sign up", 1),
		"added above":       " " + page,
		"added below":       page + "\n",
		"added line":        page + "<p>more</p>\n",
		"no final newline":  strings.TrimSuffix(page, "\n"),
		"no hash line":      body,
		"two hash lines":    page + last,
		"signed over one":   pageSigned(page),
		"short hash":        body + "<!-- sha256:00 -->\n",
		"upper hash":        body + strings.ToUpper(last),
		"joined to a line":  pageSigned(strings.TrimSuffix(body, "\n")),
		"not a page":        pageSigned("<p>hello</p>\n"),
		"someone's page":    pageSigned("<!DOCTYPE html>\n<html>\n<body>mine</body>\n</html>\n"),
		"just a hash line":  pageSigned(""),
		"empty":             "",
		"markdown":          "# Portal\n",
		"lone CR in a line": strings.Replace(page, "Sign in", "Sign\r in", 1),
	} {
		if Unchanged([]byte(p)) {
			t.Errorf("%s: unchanged", name)
		}
	}
}
