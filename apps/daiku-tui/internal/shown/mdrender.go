package shown

import (
	"bytes"

	"charm.land/glamour/v2/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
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
	// Text nodes point into the source, so the marks go after its end.
	marked := []byte(src)
	mark := func(m string) text.Segment {
		start := len(marked)
		marked = append(marked, "\n"+m...)
		return text.NewSegment(start, len(marked))
	}
	markParas(doc, mark(paraMark))
	indentBlocks(doc, mark(noGap), mark(oneGap))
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

// indentBlocks puts each quote in a list item, and each heading that isn't the
// item's first block, in a list of its own. Glamour then indents it like a
// nested list and wraps it to the narrower width. Without the indent,
// listItems would take its lines for the item's text. A heading that comes first
// stays on the item's line. none and one are the marks for the gap before and
// after each.
func indentBlocks(doc ast.Node, none, one text.Segment) {
	var found []ast.Node
	// The walker returns no error, so neither does Walk.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && n.Parent() != nil && n.Parent().Kind() == ast.KindListItem &&
			(n.Kind() == ast.KindBlockquote || n.Kind() == ast.KindHeading) {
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
		if n.Kind() == ast.KindHeading && n.PreviousSibling() == nil {
			n.Parent().InsertAfter(n.Parent(), n, ast.NewTextSegment(after))
			continue
		}
		l := ast.NewList('-')
		n.Parent().ReplaceChild(n.Parent(), n, l)
		l.AppendChild(l, ast.NewTextSegment(before))
		l.AppendChild(l, n)
		l.AppendChild(l, ast.NewTextSegment(after))
	}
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
