package printhtml

import (
	"fmt"
	"html"
	"math/bits"
	"strings"
)

// Timeline is how long the work takes, as the graphic draws it.
type Timeline struct {
	Unit string // "week"
	Bars []Bar
}

// Bar is one length from the shared start.
type Bar struct {
	Name   string // "Shortest"
	Length int    // in units
	Text   string // "1 week, the week of 11 January 2027"
}

// Sizes in viewBox units. Widths and positions are in hundredths, so they come
// from integers and are the same on every system.
const (
	barFull     = 640 * 100 // the longest bar
	barLeast    = 2 * 100   // keeps a very short bar visible
	barRow      = 34
	barMaxTicks = 24
)

// timelineSVG draws one bar for each value, its label above it, then an axis
// with no numbers and a caption. With no bars it returns "".
func timelineSVG(t Timeline) string {
	if len(t.Bars) == 0 || t.Unit == "" {
		return ""
	}
	longest := 0
	for _, bar := range t.Bars {
		longest = max(longest, bar.Length)
	}
	axis := len(t.Bars)*barRow + 4

	var alt, rows strings.Builder
	alt.WriteString("Timeline from start to finish.")
	for i, bar := range t.Bars {
		label := bar.Name + ": " + bar.Text
		alt.WriteString(" " + label + ".")
		fmt.Fprintf(&rows, "<text class=\"timeline-label\" x=\"0\" y=\"%d\">%s</text>\n", i*barRow+12, html.EscapeString(label))
		fmt.Fprintf(&rows, "<rect class=\"timeline-bar-%d\" x=\"0\" y=\"%d\" width=\"%s\" height=\"12\"/>\n",
			i%3+1, i*barRow+17, barNumber(max(barLeast, barAt(bar.Length, longest))))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "<svg class=\"timeline\" viewBox=\"0 0 642 %d\" role=\"img\" aria-label=\"%s\">\n", axis+22, html.EscapeString(alt.String()))
	b.WriteString(rows.String())
	fmt.Fprintf(&b, "<line class=\"timeline-axis\" x1=\"0\" y1=\"%d\" x2=\"640\" y2=\"%d\"/>\n", axis, axis)
	if longest <= barMaxTicks {
		for n := 1; n <= longest; n++ {
			x := barNumber(barAt(n, longest))
			fmt.Fprintf(&b, "<line class=\"timeline-axis\" x1=\"%s\" y1=\"%d\" x2=\"%s\" y2=\"%d\"/>\n", x, axis, x, axis+4)
		}
	}
	caption := strings.ToUpper(t.Unit[:1]) + t.Unit[1:] + "s from the start"
	fmt.Fprintf(&b, "<text class=\"timeline-caption\" x=\"0\" y=\"%d\">%s</text>\n</svg>\n", axis+18, html.EscapeString(caption))
	return b.String()
}

// barAt is where n units end, when longest units fill the width. The product is
// 128 bits wide, so no length overflows.
func barAt(n, longest int) int {
	if n <= 0 || longest <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(min(n, longest)), barFull)
	at, _ := bits.Div64(hi, lo, uint64(longest))
	return int(at)
}

// barNumber writes hundredths as a decimal.
func barNumber(n int) string {
	if n%100 == 0 {
		return fmt.Sprint(n / 100)
	}
	return fmt.Sprintf("%d.%02d", n/100, n%100)
}
