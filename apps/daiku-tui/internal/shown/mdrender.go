package shown

import (
	"bytes"
	"strconv"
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
// markParas and layOut can run between them.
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
	layOut(doc, added{
		none: add("\n" + noGap),
		one:  add("\n" + oneGap),
		rule: add("\n" + strings.Repeat("─", ruleW)),
	}, w)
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

// ruleW is the most columns a horizontal rule takes.
const ruleW = 32

// added is the text layOut adds to a document. none and one are the marks for
// no blank line and one. rule is a line break and a horizontal rule.
type added struct{ none, one, rule text.Segment }

// newline is only the line break.
func (a added) newline() ast.Node { return textNode(text.NewSegment(a.rule.Start, a.rule.Start+1)) }

// ruleOf is the line break and a rule w columns wide, within 1 and ruleW.
func (a added) ruleOf(w int) ast.Node {
	n := min(max(w, 1), ruleW) * len("─")
	return textNode(text.NewSegment(a.rule.Start, a.rule.Start+1+n))
}

func textNode(s text.Segment) ast.Node { return ast.NewTextSegment(s) }

// block is a block layOut changes. before and after are the marks for the gaps
// around it, nil for none.
type block struct {
	n             ast.Node
	before, after *text.Segment
}

// layOut lays out what Glamour doesn't, in the w-wide output:
//   - A block in a list item goes in nested lists of its own, one per column, so
//     it starts under the item's text and wraps to fit. Without the indent,
//     listItems would take its lines for that text. A heading or HTML block that
//     comes first stays on the item's line.
//   - A horizontal rule is cut to fit.
//   - An HTML block has a blank line before and after it.
func layOut(doc ast.Node, a added, w int) {
	// The gaps depend on the blocks around each one, so find them all first.
	for _, b := range findBlocks(doc, a) {
		n, parent := b.n, b.n.Parent()
		if parent.Kind() == ast.KindListItem && !(n.PreviousSibling() == nil && inline(n)) {
			parent = nestIn(n, itemCol(parent)-ownIndent(n))
		}
		if b.before != nil {
			parent.InsertBefore(parent, n, textNode(*b.before))
			if n.Kind() == ast.KindHTMLBlock {
				// Glamour starts HTML with no line break, unlike other blocks.
				parent.InsertBefore(parent, n, a.newline())
			}
		}
		if b.after != nil {
			parent.InsertAfter(parent, n, textNode(*b.after))
		}
		if n.Kind() == ast.KindThematicBreak {
			if n.NextSibling() != nil {
				parent.InsertAfter(parent, n, a.newline())
			}
			parent.ReplaceChild(parent, n, a.ruleOf(w-indentOf(parent)))
		}
	}
}

// findBlocks lists the blocks layOut changes, outer ones first.
func findBlocks(doc ast.Node, a added) []block {
	var found []block
	// The walker returns no error, so neither does Walk.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Parent() == nil {
			return ast.WalkContinue, nil
		}
		b, prev := block{n: n}, n.PreviousSibling()
		switch k := n.Kind(); {
		case n.Parent().Kind() == ast.KindListItem && k != ast.KindParagraph && k != ast.KindTextBlock:
			b.after = &a.none
			if gapAfter(n) {
				b.after = &a.one
			}
			switch {
			case prev == nil && inline(n):
			case prev == nil, k == ast.KindList,
				isCode(n) && (prev.Kind() == ast.KindParagraph || prev.Kind() == ast.KindTextBlock):
				b.before = &a.none
			default:
				b.before = &a.one
			}
		case k == ast.KindHTMLBlock:
			if prev != nil {
				b.before = &a.one
			}
			if n.NextSibling() != nil {
				b.after = &a.one
			}
		case k != ast.KindThematicBreak:
			return ast.WalkContinue, nil
		}
		found = append(found, b)
		return ast.WalkContinue, nil
	})
	return found
}

// inline reports whether n goes on the item's line when it comes first.
func inline(n ast.Node) bool {
	return n.Kind() == ast.KindHeading || n.Kind() == ast.KindHTMLBlock
}

func isCode(n ast.Node) bool {
	return n.Kind() == ast.KindFencedCodeBlock || n.Kind() == ast.KindCodeBlock
}

// ownIndent is the columns Glamour indents n by inside a list item.
func ownIndent(n ast.Node) int {
	switch {
	case isCode(n):
		return codeMargin
	case n.Kind() == ast.KindList:
		return 1
	}
	return 0
}

// nestIn puts n in depth nested lists and returns its new parent.
func nestIn(n ast.Node, depth int) ast.Node {
	for ; depth > 0; depth-- {
		l := ast.NewList('-')
		n.Parent().ReplaceChild(n.Parent(), n, l)
		l.AppendChild(l, n)
	}
	return n.Parent()
}

// itemCol is the column an item's text starts at: after its bullet, number or
// task box.
func itemCol(item ast.Node) int {
	if c := item.FirstChild(); c != nil && c.FirstChild() != nil && c.FirstChild().Kind() == astext.KindTaskCheckBox {
		return len(taskTicked)
	}
	l, ok := item.Parent().(*ast.List)
	if !ok || !l.IsOrdered() {
		return len("- ")
	}
	num := l.Start
	for p := item.PreviousSibling(); p != nil; p = p.PreviousSibling() {
		num++
	}
	return len(strconv.Itoa(num)) + len(". ")
}

// indentOf is the columns before the text in n: 1 for each quote, and 1 for
// each list inside another.
func indentOf(n ast.Node) int {
	quotes, lists := 0, 0
	for ; n != nil; n = n.Parent() {
		switch n.Kind() {
		case ast.KindList:
			lists++
		case ast.KindBlockquote:
			quotes++
		}
	}
	return quotes + max(lists-1, 0)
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
