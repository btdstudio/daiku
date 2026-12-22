package printhtml

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type timelineElement struct {
	name, text string
	attr       map[string]string
}

// timelineElements parses the SVG, so badly formed markup fails the test.
func timelineElements(t *testing.T, svg string) []timelineElement {
	t.Helper()
	var out []timelineElement
	d := xml.NewDecoder(strings.NewReader(svg))
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("bad markup: %v\n%s", err, svg)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			e := timelineElement{name: tok.Name.Local, attr: map[string]string{}}
			for _, a := range tok.Attr {
				e.attr[a.Name.Local] = a.Value
			}
			out = append(out, e)
		case xml.CharData:
			if s := strings.TrimSpace(string(tok)); s != "" {
				out[len(out)-1].text += s
			}
		}
	}
}

func timelineNamed(all []timelineElement, name string) []timelineElement {
	var out []timelineElement
	for _, e := range all {
		if e.name == name {
			out = append(out, e)
		}
	}
	return out
}

func timelineNumber(t *testing.T, e timelineElement, name string) float64 {
	t.Helper()
	n, err := strconv.ParseFloat(e.attr[name], 64)
	if err != nil {
		t.Fatalf("%s %s = %q", e.name, name, e.attr[name])
	}
	return n
}

// timelineTicks are the lines that aren't the axis itself.
func timelineTicks(all []timelineElement) []timelineElement {
	var out []timelineElement
	for _, e := range timelineNamed(all, "line") {
		if e.attr["x1"] == e.attr["x2"] {
			out = append(out, e)
		}
	}
	return out
}

func timelineOf(unit string, low, likely, high int) Timeline {
	text := func(n int) string {
		if n == 1 {
			return "1 " + unit
		}
		return strconv.Itoa(n) + " " + unit + "s"
	}
	return Timeline{Unit: unit, Bars: []Bar{
		{"Shortest", low, text(low)},
		{"Most likely", likely, text(likely)},
		{"Longest", high, text(high)},
	}}
}

func TestTimelineBars(t *testing.T) {
	tests := []struct {
		name              string
		low, likely, high int
		widths            []float64
		ticks             int
	}{
		{"in proportion", 1, 2, 4, []float64{160, 320, 640}, 4},
		{"equal values", 3, 3, 3, []float64{640, 640, 640}, 3},
		{"thirds", 1, 2, 3, []float64{213.33, 426.66, 640}, 3},
		{"one unit", 1, 1, 1, []float64{640, 640, 640}, 1},
		{"24 units", 6, 12, 24, []float64{160, 320, 640}, 24},
		{"25 units", 5, 10, 25, []float64{128, 256, 640}, 0},
		{"very long", 1, 500, 1000, []float64{2, 320, 640}, 0},
		{"huge", 1, math.MaxInt / 2, math.MaxInt, []float64{2, 319.99, 640}, 0},
		{"nothing", 0, 0, 0, []float64{2, 2, 2}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			all := timelineElements(t, timelineSVG(timelineOf("week", tt.low, tt.likely, tt.high)))
			bars := timelineNamed(all, "rect")
			texts := timelineNamed(all, "text")
			if len(bars) != 3 || len(texts) != 4 {
				t.Fatalf("%d bars and %d texts", len(bars), len(texts))
			}
			var widths []float64
			classes := map[string]bool{}
			for i, b := range bars {
				if b.attr["x"] != "0" {
					t.Errorf("bar %d starts at %q", i, b.attr["x"])
				}
				widths = append(widths, timelineNumber(t, b, "width"))
				classes[b.attr["class"]] = true
				// Each label is above its bar, and below the bar before it.
				y := timelineNumber(t, b, "y")
				if label := timelineNumber(t, texts[i], "y"); label >= y || i > 0 &&
					label-10 <= timelineNumber(t, bars[i-1], "y")+timelineNumber(t, bars[i-1], "height") {
					t.Errorf("label %d at %v, its bar at %v", i, label, y)
				}
			}
			if !slices.Equal(widths, tt.widths) {
				t.Errorf("widths = %v, want %v", widths, tt.widths)
			}
			if len(classes) != 3 {
				t.Errorf("bar classes = %v", classes)
			}
			if got := len(timelineTicks(all)); got != tt.ticks {
				t.Errorf("%d ticks, want %d", got, tt.ticks)
			}
		})
	}
}

func TestTimelineWords(t *testing.T) {
	tl := Timeline{Unit: "week", Bars: []Bar{
		{"Shortest", 1, "1 week, the week of 11 January 2027"},
		{"Most likely", 2, "2 weeks, the week of 18 January 2027"},
		{"Longest", 4, "4 weeks, the week of 1 February 2027"},
	}}
	all := timelineElements(t, timelineSVG(tl))
	var got []string
	for _, e := range timelineNamed(all, "text") {
		got = append(got, e.text)
	}
	want := []string{
		"Shortest: 1 week, the week of 11 January 2027",
		"Most likely: 2 weeks, the week of 18 January 2027",
		"Longest: 4 weeks, the week of 1 February 2027",
		"Weeks from the start",
	}
	if !slices.Equal(got, want) {
		t.Errorf("texts = %q", got)
	}
	root := all[0]
	alt := "Timeline from start to finish. " + strings.Join(want[:3], ". ") + "."
	if root.name != "svg" || root.attr["role"] != "img" || root.attr["aria-label"] != alt {
		t.Errorf("root = %+v", root)
	}
	// No other element holds text: the axis has no number and no date.
	for _, e := range all {
		if e.name != "text" && e.text != "" {
			t.Errorf("%s holds %q", e.name, e.text)
		}
	}
	number := regexp.MustCompile(`\d+`)
	var from []string
	for _, b := range tl.Bars {
		from = append(from, number.FindAllString(b.Text, -1)...)
	}
	for _, s := range append(got, alt) {
		for _, n := range number.FindAllString(s, -1) {
			if !slices.Contains(from, n) {
				t.Errorf("%q holds %s, which no bar's text has", s, n)
			}
		}
	}
}

func TestTimelineCaption(t *testing.T) {
	for unit, want := range map[string]string{
		"week":        "Weeks from the start",
		"month":       "Months from the start",
		"working day": "Working days from the start",
	} {
		texts := timelineNamed(timelineElements(t, timelineSVG(timelineOf(unit, 1, 2, 3))), "text")
		if got := texts[len(texts)-1].text; got != want {
			t.Errorf("%s: caption = %q", unit, got)
		}
	}
}

func TestTimelineEscapes(t *testing.T) {
	const bad = `"<script>&'`
	svg := timelineSVG(Timeline{Unit: bad, Bars: []Bar{{bad, 1, bad}}})
	if strings.Contains(svg, "<script") {
		t.Fatalf("not escaped:\n%s", svg)
	}
	all := timelineElements(t, svg)
	if got := timelineNamed(all, "text")[0].text; got != bad+": "+bad {
		t.Errorf("label = %q", got)
	}
	if got := all[0].attr["aria-label"]; !strings.Contains(got, bad+": "+bad) {
		t.Errorf("aria-label = %q", got)
	}
}

func TestTimelineNoBars(t *testing.T) {
	if got := timelineSVG(Timeline{Unit: "week"}); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestTimelineBytes(t *testing.T) {
	got := timelineSVG(Timeline{Unit: "week", Bars: []Bar{{"Shortest", 1, "1 week"}, {"Longest", 2, "2 weeks"}}})
	want := `<svg class="timeline" viewBox="0 0 642 94" role="img" aria-label="Timeline from start to finish. Shortest: 1 week. Longest: 2 weeks.">
<text class="timeline-label" x="0" y="12">Shortest: 1 week</text>
<rect class="timeline-bar-1" x="0" y="17" width="320" height="12"/>
<text class="timeline-label" x="0" y="46">Longest: 2 weeks</text>
<rect class="timeline-bar-2" x="0" y="51" width="640" height="12"/>
<line class="timeline-axis" x1="0" y1="72" x2="640" y2="72"/>
<line class="timeline-axis" x1="320" y1="72" x2="320" y2="76"/>
<line class="timeline-axis" x1="640" y1="72" x2="640" y2="76"/>
<text class="timeline-caption" x="0" y="90">Weeks from the start</text>
</svg>
`
	if got != want {
		t.Errorf("got:\n%s", got)
	}
}
