package fixtures

import (
	"fmt"
	"strings"
)

// A line diff in unified format: Myers' shortest edit script, written as the similar
// crate writes it ("--- expected", "+++ actual", "@@ -a,b +c,d @@", a context radius of
// 3, and "\ No newline at end of file" after a line that lacks its newline).
// Hunks match similar's on ordinary input. Ties between equal-length edit scripts may
// fall differently.

type opKind int

const (
	opEqual opKind = iota
	opDelete
	opInsert
)

// op is a run of lines: old[oldStart:oldEnd] and new[newStart:newEnd].
type op struct {
	kind                               opKind
	oldStart, oldEnd, newStart, newEnd int
}

// splitLines splits text after each line ending, keeping it. As in similar, a
// line ends at "\n", "\r\n" or a lone "\r".
func splitLines(text string) []string {
	var lines []string
	for text != "" {
		i := strings.IndexAny(text, "\r\n")
		if i < 0 {
			lines = append(lines, text)
			break
		}
		end := i + 1
		if text[i] == '\r' && end < len(text) && text[end] == '\n' {
			end++
		}
		lines = append(lines, text[:end])
		text = text[end:]
	}
	return lines
}

// unifiedDiff is the diff of old to new, or "" when they have the same lines.
func unifiedDiff(oldText, newText, oldName, newName string, radius int) string {
	a, b := splitLines(oldText), splitLines(newText)
	groups := groupOps(diffOps(a, b), radius)
	var out strings.Builder
	for i, ops := range groups {
		if i == 0 {
			fmt.Fprintf(&out, "--- %s\n+++ %s\n", oldName, newName)
		}
		first, last := ops[0], ops[len(ops)-1]
		fmt.Fprintf(&out, "@@ -%s +%s @@\n", hunkRange(first.oldStart, last.oldEnd), hunkRange(first.newStart, last.newEnd))
		for _, o := range ops {
			switch o.kind {
			case opEqual:
				writeLines(&out, ' ', a[o.oldStart:o.oldEnd])
			case opDelete:
				writeLines(&out, '-', a[o.oldStart:o.oldEnd])
			case opInsert:
				writeLines(&out, '+', b[o.newStart:o.newEnd])
			}
		}
	}
	return out.String()
}

func writeLines(out *strings.Builder, tag byte, lines []string) {
	for _, l := range lines {
		out.WriteByte(tag)
		out.WriteString(l)
		if !strings.HasSuffix(l, "\n") && !strings.HasSuffix(l, "\r") {
			out.WriteString("\n\\ No newline at end of file\n")
		}
	}
}

// hunkRange is one side of a hunk header: "N" for one line, else "N,len".
func hunkRange(start, end int) string {
	beginning := start + 1
	n := end - start
	if n < 0 {
		n = 0
	}
	if n == 1 {
		return fmt.Sprint(beginning)
	}
	if n == 0 {
		beginning--
	}
	return fmt.Sprintf("%d,%d", beginning, n)
}

// groupOps groups ops into hunks with radius lines of context, as difflib's grouped
// opcodes do.
func groupOps(ops []op, radius int) [][]op {
	if len(ops) == 0 {
		return nil
	}
	ops = append([]op(nil), ops...)
	if o := ops[0]; o.kind == opEqual {
		n := o.oldEnd - o.oldStart
		off := min(n, radius)
		ops[0] = op{opEqual, o.oldEnd - off, o.oldEnd, o.newEnd - off, o.newEnd}
	}
	if last := len(ops) - 1; ops[last].kind == opEqual {
		o := ops[last]
		n := min(o.oldEnd-o.oldStart, radius)
		ops[last] = op{opEqual, o.oldStart, o.oldStart + n, o.newStart, o.newStart + n}
	}
	var groups [][]op
	var pending []op
	for _, o := range ops {
		if n := o.oldEnd - o.oldStart; o.kind == opEqual && n > radius*2 {
			pending = append(pending, op{opEqual, o.oldStart, o.oldStart + radius, o.newStart, o.newStart + radius})
			groups = append(groups, pending)
			pending = nil
			pending = append(pending, op{opEqual, o.oldEnd - radius, o.oldEnd, o.newEnd - radius, o.newEnd})
			continue
		}
		pending = append(pending, o)
	}
	if len(pending) > 0 && !(len(pending) == 1 && pending[0].kind == opEqual) {
		groups = append(groups, pending)
	}
	return groups
}

// diffOps is Myers' O(ND) diff of two line lists, as runs of equal, deleted and
// inserted lines (deletes before inserts within a change).
func diffOps(a, b []string) []op {
	// Trim the common prefix and suffix.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	x, y := a[pre:len(a)-suf], b[pre:len(b)-suf]
	var ops []op
	if pre > 0 {
		ops = append(ops, op{opEqual, 0, pre, 0, pre})
	}
	for _, o := range myers(x, y) {
		o.oldStart += pre
		o.oldEnd += pre
		o.newStart += pre
		o.newEnd += pre
		ops = append(ops, o)
	}
	if suf > 0 {
		ops = append(ops, op{opEqual, len(a) - suf, len(a), len(b) - suf, len(b)})
	}
	return ops
}

// window is a slice of the Myers vector starting at index lo.
type window struct {
	lo int
	v  []int
}

func (w window) at(i int) int { return w.v[i-w.lo] }

// myers diffs a and b, which share no first or last line.
func myers(a, b []string) []op {
	n, m := len(a), len(b)
	switch {
	case n == 0 && m == 0:
		return nil
	case n == 0:
		return []op{{opInsert, 0, 0, 0, m}}
	case m == 0:
		return []op{{opDelete, 0, n, 0, 0}}
	}
	maxD := n + m
	offset := maxD
	v := make([]int, 2*maxD+2)
	// trace[d] is the window of v (diagonals -d-1..d+1) before round d.
	var trace []window
	found := false
	for d := 0; d <= maxD && !found; d++ {
		lo, hi := max(0, offset-d-1), min(len(v), offset+d+2)
		trace = append(trace, window{lo, append([]int(nil), v[lo:hi]...)})
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				found = true
				break
			}
		}
	}
	// Walk the trace back into single-line moves.
	var moves []opKind
	x, y := n, m
	for d := len(trace) - 1; d > 0; d-- {
		vv := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && vv.at(offset+k-1) < vv.at(offset+k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := vv.at(offset + prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			moves = append(moves, opEqual)
			x--
			y--
		}
		if x == prevX {
			moves = append(moves, opInsert)
			y--
		} else {
			moves = append(moves, opDelete)
			x--
		}
	}
	for x > 0 && y > 0 {
		moves = append(moves, opEqual)
		x--
		y--
	}
	// moves are in reverse order; fold them into runs, deletes before inserts.
	var ops []op
	ox, oy := 0, 0
	for i := len(moves) - 1; i >= 0; {
		j := i
		for j >= 0 && moves[j] == moves[i] {
			j--
		}
		count := i - j
		switch moves[i] {
		case opEqual:
			ops = append(ops, op{opEqual, ox, ox + count, oy, oy + count})
			ox += count
			oy += count
		case opDelete:
			ops = append(ops, op{opDelete, ox, ox + count, oy, oy})
			ox += count
		case opInsert:
			ops = append(ops, op{opInsert, ox, ox, oy, oy + count})
			oy += count
		}
		i = j
	}
	return reorderChanges(ops)
}

// reorderChanges puts the deletes of each change before its inserts.
func reorderChanges(ops []op) []op {
	out := make([]op, 0, len(ops))
	for i := 0; i < len(ops); {
		if ops[i].kind == opEqual {
			out = append(out, ops[i])
			i++
			continue
		}
		j := i
		var del, ins []op
		for j < len(ops) && ops[j].kind != opEqual {
			if ops[j].kind == opDelete {
				del = append(del, ops[j])
			} else {
				ins = append(ins, ops[j])
			}
			j++
		}
		out = append(out, mergeRuns(del)...)
		out = append(out, mergeRuns(ins)...)
		i = j
	}
	return out
}

// mergeRuns joins adjacent runs of one kind into one.
func mergeRuns(ops []op) []op {
	var out []op
	for _, o := range ops {
		if n := len(out); n > 0 && out[n-1].oldEnd == o.oldStart && out[n-1].newEnd == o.newStart {
			out[n-1].oldEnd, out[n-1].newEnd = o.oldEnd, o.newEnd
			continue
		}
		out = append(out, o)
	}
	return out
}
