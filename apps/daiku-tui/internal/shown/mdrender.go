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
// markParas can run between them.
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
	// Text nodes point into the source, so the mark goes after its end.
	marked := []byte(src + "\n" + paraMark)
	markParas(doc, text.NewSegment(len(src), len(marked)))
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
