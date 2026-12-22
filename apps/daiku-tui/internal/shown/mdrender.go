package shown

import (
	"bytes"
	"strings"

	"charm.land/glamour/v2/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	astext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// renderMD renders src with Glamour's renderer, w cells wide. It sets up what
// glamour.NewTermRenderer does, but parses and renders in two steps so that
// markParas and indentBlocks can run between them.
func renderMD(src string, w int) (string, error) {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.DefinitionList),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	// Set last: the extensions add HTML renderers to the one New makes.
	md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(
		util.Prioritized(ansi.NewRenderer(ansi.Options{
			WordWrap:         w,
			Styles:           mdStyle(),
			ChromaFormatter:  "terminal16",
			InlineTableLinks: true,
		}), 1000),
	)))
	doc := md.Parser().Parse(text.NewReader([]byte(src)))
	// Text nodes point into the source, so the marks and the rule go after its
	// end.
	marked := []byte(src)
	add := func(m string) text.Segment {
		start := len(marked)
		marked = append(marked, m...)
		return text.NewSegment(start, len(marked))
	}
	markParas(doc, add("\n"+paraMark))
	indentBlocks(doc, add("\n"+noGap), add("\n"+oneGap), add("\n"+strings.Repeat("─", ruleW)), w)
	var b bytes.Buffer
	b.Grow(len(src) * 3)
	err := md.Renderer().Render(&b, marked, doc)
	return b.String(), err
}

// markParas puts mark before each paragraph of a list item that isn't the
// item's first block. Glamour writes nothing between them, so their words
// would join.
func markParas(doc ast.Node, mark text.Segment) {
	// The walker returns no error, so neither does Walk.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Kind() != ast.KindParagraph && n.Kind() != ast.KindTextBlock {
			return ast.WalkContinue, nil
		}
		if n.Parent().Kind() == ast.KindListItem && n.PreviousSibling() != nil && n.FirstChild() != nil {
			n.InsertBefore(n, n.FirstChild(), ast.NewTextSegment(mark))
		}
		return ast.WalkSkipChildren, nil
	})
}

// indentBlocks puts each block in a list item that needs lines of its own (see
// ownLines) in a list of its own. Glamour then indents it like a nested list
// and wraps it to the narrower width. Without the indent, listItems would take
// its lines for the item's text. A heading or HTML block that comes first stays
// on the item's line. none and one are the marks for the gap before and after
// each. rule is a line break and a horizontal rule, cut to fit the w-wide
// output.
func indentBlocks(doc ast.Node, none, one, rule text.Segment, w int) {
	var found []ast.Node
	// The walker returns no error, so neither does Walk.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && n.Parent() != nil && n.Parent().Kind() == ast.KindListItem &&
			ownLines(n.Kind()) {
			found = append(found, n)
		}
		return ast.WalkContinue, nil
	})
	for _, n := range found {
		before, after := one, none
		if n.PreviousSibling() == nil {
			before = none
		}
		if gapAfter(n) {
			after = one
		}
		if n.PreviousSibling() == nil && (n.Kind() == ast.KindHeading || n.Kind() == ast.KindHTMLBlock) {
			n.Parent().InsertAfter(n.Parent(), n, ast.NewTextSegment(after))
			continue
		}
		l := ast.NewList('-')
		n.Parent().ReplaceChild(n.Parent(), n, l)
		l.AppendChild(l, ast.NewTextSegment(before))
		switch n.Kind() {
		case ast.KindThematicBreak:
			// Glamour's own rule has one width, and would wrap.
			width := min(ruleW, max(w-indentOf(l), 1))
			l.AppendChild(l, ast.NewTextSegment(text.NewSegment(rule.Start, rule.Start+len("\n")+width*len("─"))))
		case ast.KindHTMLBlock:
			// Glamour starts HTML with no line break, unlike the other blocks.
			l.AppendChild(l, ast.NewTextSegment(text.NewSegment(rule.Start, rule.Start+len("\n"))))
			l.AppendChild(l, n)
		default:
			l.AppendChild(l, n)
		}
		l.AppendChild(l, ast.NewTextSegment(after))
	}
}

// indentOf is the columns Glamour puts before the text in list l: 2 for each
// list inside another, and 1 for each quote.
func indentOf(l ast.Node) int {
	in, lists := 0, 0
	for n := l; n != nil; n = n.Parent() {
		switch n.Kind() {
		case ast.KindList:
			lists++
		case ast.KindBlockquote:
			in++
		}
	}
	return in + 2*(lists-1)
}

// ownLines reports whether a block of kind k in a list item gets lines of its
// own. Text, code and nested lists are laid out without it.
func ownLines(k ast.NodeKind) bool {
	switch k {
	case ast.KindBlockquote, ast.KindHeading, ast.KindThematicBreak, ast.KindHTMLBlock, astext.KindTable:
		return true
	}
	return false
}

// gapAfter reports whether a blank line follows n, a block in a list item. None
// does before the next item, before a list in the same item, or at the end of
// the quote or document around the list.
func gapAfter(n ast.Node) bool {
	for n.NextSibling() == nil {
		n = n.Parent()
		if n == nil || n.Kind() != ast.KindListItem && n.Kind() != ast.KindList {
			return false
		}
	}
	next := n.NextSibling()
	return next.Kind() != ast.KindListItem &&
		(next.Kind() != ast.KindList || n.Parent().Kind() != ast.KindListItem)
}
