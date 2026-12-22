package estimate

import (
	"fmt"
	"strings"

	"github.com/btdstudio/daiku/internal/core/errs"
)

// The marker lines of daiku's two blocks, in the order a document holds them.
// Each is matched by prefix, so the wording after it can change.
var markers = [4]string{
	"<!-- daiku:answer",
	"<!-- /daiku:answer",
	"<!-- daiku:timeline",
	"<!-- /daiku:timeline",
}

// findBlocks splits doc into lines that keep their endings, and finds the line of
// each marker. Each must appear once, in order, as a comment that fills its line.
// name is the document, for errors.
func findBlocks(name string, doc []byte) (lines []string, at [4]int, err error) {
	refuse := func(format string, args ...any) ([]string, [4]int, error) {
		return nil, [4]int{}, errs.New("EstimateMarkers", "daiku: "+name+": "+fmt.Sprintf(format, args...))
	}
	lines = strings.SplitAfter(string(doc), "\n")
	var found [4]bool
	for i, l := range lines {
		for m, marker := range markers {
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
	for m, marker := range markers {
		if !found[m] {
			return refuse("missing marker %s -->; put that line back", marker)
		}
	}
	for m := 1; m < len(markers); m++ {
		if at[m] < at[m-1] {
			return refuse("marker %s --> on line %d is out of order; put the answer block first, then the timeline block, each opened then closed",
				markers[m], at[m]+1)
		}
	}
	return lines, at, nil
}

// replaceBlocks puts answer and timeline between their markers, with the line
// ending of each opening marker's line. Every other byte is kept.
func replaceBlocks(name string, doc []byte, answer, timeline string) ([]byte, error) {
	lines, at, err := findBlocks(name, doc)
	if err != nil {
		return nil, err
	}
	block := func(open int, text string) string {
		if strings.HasSuffix(lines[open], "\r\n") {
			return strings.ReplaceAll(text, "\n", "\r\n")
		}
		return text
	}
	join := func(from, to int) string { return strings.Join(lines[from:to], "") }
	return []byte(join(0, at[0]+1) + block(at[0], answer) +
		join(at[1], at[2]+1) + block(at[2], timeline) +
		join(at[3], len(lines))), nil
}

// staleBlocks returns the opening line number of each block that doesn't hold
// answer or timeline, reading CRLF as LF.
func staleBlocks(name string, doc []byte, answer, timeline string) ([]int, error) {
	lines, at, err := findBlocks(name, doc)
	if err != nil {
		return nil, err
	}
	var stale []int
	for i, want := range []string{answer, timeline} {
		open, end := at[2*i], at[2*i+1]
		if strings.ReplaceAll(strings.Join(lines[open+1:end], ""), "\r\n", "\n") != want {
			stale = append(stale, open+1)
		}
	}
	return stale, nil
}
