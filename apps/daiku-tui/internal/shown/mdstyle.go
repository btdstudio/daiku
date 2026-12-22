package shown

import (
	"strings"

	"charm.land/glamour/v2/ansi"
)

func strp(s string) *string { return &s }
func boolp(b bool) *bool    { return &b }
func uintp(n uint) *uint    { return &n }

// Chroma's terminal16 formatter (formatters/tty_indexed.go, ttyTables[16])
// maps a style colour to the nearest of 16 exact values, printed as SGR:
//
//	#000000 30  #7f0000 31  #007f00 32  #7f7fe0 33
//	#00007f 34  #7f007f 35  #007f7f 36  #e5e5e5 37
//	#555555 90  #ff0000 91  #00ff00 92  #ffff00 93
//	#0000ff 94  #ff00ff 95  #00ffff 96  #ffffff 97
//
// Each code entry below is one of those values, so it prints as one SGR.
const (
	chGreen   = "#007f00" // 32
	chYellow  = "#7f7fe0" // 33
	chMagenta = "#7f007f" // 35
	chCyan    = "#007f7f" // 36
	chGrey    = "#555555" // 90
)

func fg(hex string) ansi.StylePrimitive { return ansi.StylePrimitive{Color: strp(hex)} }

// heading is a heading level: n bars, bold, and a colour when given.
func heading(n int, color string) ansi.StyleBlock {
	p := ansi.StylePrimitive{Prefix: strings.Repeat("▌", n) + " ", Bold: boolp(true)}
	if color != "" {
		p.Color = strp(color)
	}
	return ansi.StyleBlock{StylePrimitive: p}
}

// ruleW is the width of a horizontal rule.
const ruleW = 32

// mdStyle is the viewer's style, built in code. Colours are the 16 ANSI
// indexes "0" to "15", so output never carries 256-colour or truecolour SGR.
func mdStyle() ansi.StyleConfig {
	return ansi.StyleConfig{
		Document: ansi.StyleBlock{Margin: uintp(0)},
		BlockQuote: ansi.StyleBlock{
			// Glamour never draws Faint, so the quote is bright black.
			StylePrimitive: ansi.StylePrimitive{Color: strp("8")},
			Indent:         uintp(1),
			IndentToken:    strp("│"),
		},
		List:          ansi.StyleList{LevelIndent: 2},
		Heading:       ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{BlockSuffix: "\n"}},
		Emph:          ansi.StylePrimitive{Italic: boolp(true)},
		Strong:        ansi.StylePrimitive{Bold: boolp(true)},
		Strikethrough: ansi.StylePrimitive{CrossedOut: boolp(true)},
		H1:            heading(1, "5"),
		H2:            heading(2, "5"),
		H3:            heading(3, ""),
		H4:            heading(4, ""),
		H5:            heading(5, ""),
		H6:            heading(6, ""),
		HorizontalRule: ansi.StylePrimitive{
			Format: "\n" + strings.Repeat("─", ruleW) + "\n",
		},
		Item:        ansi.StylePrimitive{BlockPrefix: itemMark + "• " + textMark},
		Enumeration: ansi.StylePrimitive{BlockPrefix: itemMark + ". " + textMark},
		Task: ansi.StyleTask{
			StylePrimitive: ansi.StylePrimitive{BlockPrefix: itemMark + textMark},
			Ticked:         taskTicked,
			Unticked:       taskUnticked,
		},
		Link:      ansi.StylePrimitive{Color: strp("4"), Underline: boolp(true)},
		LinkText:  ansi.StylePrimitive{Bold: boolp(true)},
		Image:     ansi.StylePrimitive{Format: "{{/* */}}"},
		ImageText: ansi.StylePrimitive{Format: "{{.text}}"},
		Code: ansi.StyleBlock{
			StylePrimitive: ansi.StylePrimitive{Prefix: "`", Suffix: "`"},
		},
		CodeBlock: ansi.StyleCodeBlock{
			StyleBlock: ansi.StyleBlock{Margin: uintp(2)},
			Chroma: &ansi.Chroma{
				Keyword:          fg(chMagenta),
				KeywordType:      fg(chCyan),
				KeywordNamespace: fg(chMagenta),
				NameFunction:     fg(chYellow),
				NameBuiltin:      fg(chCyan),
				NameTag:          fg(chMagenta),
				NameAttribute:    fg(chYellow),
				LiteralString:    fg(chGreen),
				LiteralNumber:    fg(chYellow),
				Comment:          fg(chGrey),
			},
		},
		Table: ansi.StyleTable{
			CenterSeparator: strp("┼"),
			ColumnSeparator: strp("│"),
			RowSeparator:    strp("─"),
		},
	}
}
