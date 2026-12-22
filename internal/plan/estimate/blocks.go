package estimate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/btdstudio/daiku/internal/core/errs"
)

// The marker lines of daiku's blocks, in the order a document holds them. Each
// is matched by prefix, so the wording after it can change. The last two, the
// road map's, are a planned version's only.
var markers = [6]string{
	"<!-- daiku:answer",
	"<!-- /daiku:answer",
	"<!-- daiku:timeline",
	"<!-- /daiku:timeline",
	"<!-- daiku:roadmap",
	"<!-- /daiku:roadmap",
}

// blockTexts is what daiku's blocks of v's document hold, in order.
func blockTexts(v Version, r Reading) []string {
	texts := []string{Answer(r), Timeline(r)}
	if v.Plan != "" {
		texts = append(texts, Roadmap(r, v.Pieces))
	}
	return texts
}

// findBlocks splits doc into lines that keep their endings, and finds the line of
// each marker: four, or six when planned is true. Each must appear once, in
// order, as a comment that fills its line. name is the document, for errors.
func findBlocks(name string, doc []byte, planned ...bool) (lines []string, at []int, err error) {
	refuse := func(format string, args ...any) ([]string, []int, error) {
		return nil, nil, errs.New("EstimateMarkers", "daiku: "+name+": "+fmt.Sprintf(format, args...))
	}
	want, order := markers[:4], "put the answer block first, then the timeline block"
	if slices.Contains(planned, true) {
		want, order = markers[:], order+", then the road map block"
	}
	lines = strings.SplitAfter(string(doc), "\n")
	at = make([]int, len(want))
	found := make([]bool, len(want))
	for i, l := range lines {
		for m, marker := range want {
			if !strings.HasPrefix(l, marker) {
				continue
			}
			if found[m] {
				return refuse("repeated marker %s --> (lines %d and %d); keep one", marker, at[m]+1, i+1)
			}
			// An open comment would hide the block, and text after it
			// would pass as daiku's.
			comment := strings.TrimRight(l, " \t\r\n")
			if end := strings.Index(comment, "-->"); end < 0 || end != len(comment)-len("-->") {
				return refuse("unclosed marker %s --> on line %d; end the line at its -->", marker, i+1)
			}
			found[m], at[m] = true, i
		}
	}
	for m, marker := range want {
		if !found[m] {
			return refuse("missing marker %s -->; put that line back", marker)
		}
	}
	for m := 1; m < len(want); m++ {
		if at[m] < at[m-1] {
			return refuse("marker %s --> on line %d is out of order; %s, each opened then closed",
				want[m], at[m]+1, order)
		}
	}
	return lines, at, nil
}

// replaceBlocks puts each of texts between its markers, with the line ending of
// each opening marker's line. Every other byte is kept. texts are the answer,
// the timeline and, for a planned version, the road map.
func replaceBlocks(name string, doc []byte, texts ...string) ([]byte, error) {
	lines, at, err := findBlocks(name, doc, len(texts) == 3)
	if err != nil {
		return nil, err
	}
	join := func(from, to int) string { return strings.Join(lines[from:to], "") }
	out := join(0, at[0]+1)
	for i, text := range texts {
		if strings.HasSuffix(lines[at[2*i]], "\r\n") {
			text = strings.ReplaceAll(text, "\n", "\r\n")
		}
		next := len(lines)
		if i+1 < len(texts) {
			next = at[2*i+2] + 1
		}
		out += text + join(at[2*i+1], next)
	}
	return []byte(out), nil
}

// staleBlocks returns the opening line number of each block that doesn't hold
// its text, reading CRLF as LF. texts are as replaceBlocks takes them.
func staleBlocks(name string, doc []byte, texts ...string) ([]int, error) {
	lines, at, err := findBlocks(name, doc, len(texts) == 3)
	if err != nil {
		return nil, err
	}
	var stale []int
	for i, want := range texts {
		open, end := at[2*i], at[2*i+1]
		if strings.ReplaceAll(strings.Join(lines[open+1:end], ""), "\r\n", "\n") != want {
			stale = append(stale, open+1)
		}
	}
	return stale, nil
}
