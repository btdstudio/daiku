package printhtml

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"strings"
)

// Page is what one HTML page is made from.
type Page struct {
	Source   string // markdown
	Timeline Timeline
	After    int // the source line the graphic follows
}

// Result is a rendered page, or what stops it being one.
type Result struct {
	HTML    []byte // nil when Refused isn't empty
	Refused []Problem
	Warned  []Problem // links that lost their address
	Words   int
}

// Every page starts with pageOpening, and ends with a hash line.
const (
	pageOpening = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
`
	pageHashStart = "<!-- sha256:"
	pageHashEnd   = " -->\n"
)

// The empty boxes on every page edge stop a browser printing its own headers
// and footers there. No paper size is set, so the print window decides.
const pageCSS = `@page{margin:14mm 16mm;
@top-left{content:""}
@top-center{content:""}
@top-right{content:""}
@bottom-left{content:""}
@bottom-center{content:""}
@bottom-right{content:""}
}
body{margin:0;font:10pt/1.32 system-ui,"Segoe UI",Arial,sans-serif;color:#111}
@media screen{body{max-width:46em;margin:0 auto;padding:2em 1.5em}}
h1{font-size:18pt;margin:0 0 4pt}
h2{font-size:11.5pt;margin:7pt 0 2pt}
h1,h2,h3,h4,h5,h6{break-after:avoid}
p,ul,ol,table{margin:0 0 4pt}
ul,ol{padding-left:14pt}
table{border-collapse:collapse;width:100%;break-inside:avoid}
th,td{border-bottom:.5pt solid #999;text-align:left;padding:2pt 6pt 2pt 0}
.timeline{display:block;width:100%;max-width:150mm;height:auto;margin:6pt 0;break-inside:avoid}
.timeline-label,.timeline-caption{font-size:12px}
.timeline-axis{stroke:#556677}
.timeline-bar-1{fill:#8a9bab}
.timeline-bar-2{fill:#224466}
.timeline-bar-3{fill:#b4c0cc}
`

// Render makes the page, with the graphic after the last block that ends by
// line After. The bytes don't depend on the source's line endings.
func Render(p Page) Result {
	doc := convertMarkdown(p.Source)
	r := Result{Refused: doc.refused, Warned: doc.warned, Words: doc.words}
	if len(r.Refused) > 0 {
		return r
	}
	at := 0
	for at < len(doc.blocks) && doc.blocks[at].end <= p.After {
		at++
	}
	var b strings.Builder
	b.WriteString(pageOpening)
	b.WriteString("<title>" + html.EscapeString(doc.title) + "</title>\n")
	b.WriteString("<style>\n" + pageCSS + "</style>\n</head>\n<body>\n")
	for _, block := range doc.blocks[:at] {
		b.WriteString(block.html)
	}
	b.WriteString(timelineSVG(p.Timeline))
	for _, block := range doc.blocks[at:] {
		b.WriteString(block.html)
	}
	b.WriteString("</body>\n</html>\n")
	body := []byte(b.String())
	r.HTML = append(body, pageHashLine(body)...)
	return r
}

// pageHashLine is the last line of a page whose other lines are body.
func pageHashLine(body []byte) string {
	sum := sha256.Sum256(bytes.ReplaceAll(body, []byte("\r\n"), []byte("\n")))
	return pageHashStart + hex.EncodeToString(sum[:]) + pageHashEnd
}

// Unchanged says whether page was written by Render and not edited since. A
// change of line endings alone isn't an edit.
func Unchanged(page []byte) bool {
	page = bytes.ReplaceAll(page, []byte("\r\n"), []byte("\n"))
	// All text is escaped, so a page has no other comment like its hash line.
	at := bytes.Index(page, []byte(pageHashStart))
	return at > 0 && page[at-1] == '\n' && bytes.HasPrefix(page, []byte(pageOpening)) &&
		string(page[at:]) == pageHashLine(page[:at])
}
