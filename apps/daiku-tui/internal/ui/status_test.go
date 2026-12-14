package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// oldStatus is the status function before S-0051, kept as the reference for R21.
func oldStatus(v viewrules.View, tab shown.Shown, err error, w int) shown.Shown {
	if w <= 0 {
		return shown.Lit("")
	}
	nudge := shown.Show(v.Next.Nudge.Long)
	if 1+shown.Width(nudge) > w {
		nudge = shown.Cut(shown.Show(v.Next.Nudge.Short), w-1)
	}
	if err != nil {
		nudge = shown.Paint(shown.Error, shown.Lit("read error"))
	}
	left := shown.Join(shown.Lit(""), shown.Lit(" "), nudge)
	right := shown.Join(shown.Lit(""), tab, shown.Lit("  ? help "))
	if gap := w - shown.Width(left) - shown.Width(right); gap >= 2 {
		return shown.Join(shown.Lit(""), shown.Pad(left, w-shown.Width(right)), shown.Paint(shown.Dim, right))
	}
	return shown.Cut(left, w)
}

func nudgeView(long, short string) viewrules.View {
	var v viewrules.View
	v.Next.Nudge.Long, v.Next.Nudge.Short = long, short
	return v
}

// R21: with no alert and no warnings the bytes equal the old function's.
func TestStatusNoExtrasByteIdentical(t *testing.T) {
	nudges := [][2]string{
		{"", ""},
		{"Next: start research for 3-billing, 5d", "Next: 3-billing"},
		{"Next: start research for a very long plan name that goes on", "Next: a-very-long-plan-name"},
		{"Next: 日本語の計画 👨\u200d👩\u200d👧\u200d👦", "Next: 日本"},
		{"bad\x1b[31m\u202e\xff", "x\u2028y"},
	}
	for _, n := range nudges {
		v := nudgeView(n[0], n[1])
		for _, tab := range []shown.Shown{shown.Lit("Build"), shown.Lit("Plan")} {
			for _, fe := range []error{nil, errors.New("boom")} {
				for w := -1; w < 150; w++ {
					got := status(statusIn{v: v, tab: tab, firstErr: fe}, w)
					want := oldStatus(v, tab, fe, w)
					if got != want {
						t.Fatalf("nudge %q w=%d err=%v: got %q want %q", n[0], w, fe, got, want)
					}
				}
			}
		}
	}
}

var statusV = nudgeView("Next: start research for 3-billing, 5d", "Next: 3-billing")

func st(s statusIn, w int) string {
	s.v, s.tab = statusV, shown.Lit("Build")
	return text(status(s, w), w)
}

const long = " Next: start research for 3-billing, 5d"

func TestStatusWarningCount(t *testing.T) {
	one := st(statusIn{warns: 1}, 120)
	if !strings.Contains(one, "Next: start research for 3-billing, 5d  1 warning ") || !strings.HasSuffix(one, "Build  ? help") {
		t.Errorf("1 warning at 120: %q", one)
	}
	three := st(statusIn{warns: 3}, 120)
	if !strings.Contains(three, "5d  3 warnings ") || !strings.HasSuffix(three, "Build  ? help") {
		t.Errorf("3 warnings at 120: %q", three)
	}
	// 80: the long nudge (39) fits, then the right segment (15) and room for the count.
	if got := st(statusIn{warns: 3}, 80); !strings.Contains(got, "3 warnings") || !strings.HasSuffix(got, "? help") {
		t.Errorf("3 warnings at 80: %q", got)
	}
	// 40: the long nudge (39 with its space) leaves no room for the count.
	if got := st(statusIn{warns: 3}, 40); got != long {
		t.Errorf("3 warnings at 40: %q", got)
	}
	// 40 with a longer nudge: the short one, the right segment wins over the count.
	v := nudgeView("Next: start research for a long plan name here", "Next: 3-billing")
	if got := text(status(statusIn{v: v, tab: shown.Lit("Build"), warns: 3}, 40), 40); strings.Contains(got, "warning") || !strings.HasSuffix(got, "Build  ? help") {
		t.Errorf("short nudge at 40: %q", got)
	}
}

func TestStatusAlertOrder(t *testing.T) {
	// liveOff: whole, after the nudge, before the right segment.
	for _, w := range []int{80, 120} {
		got := st(statusIn{liveOff: true}, w)
		if !strings.HasPrefix(got, long+"  live updates off") || !strings.HasSuffix(got, "Build  ? help") {
			t.Errorf("liveOff at %d: %q", w, got)
		}
	}
	// 40: the long nudge leaves no room for the alert.
	if got := st(statusIn{liveOff: true}, 40); got != long {
		t.Errorf("liveOff at 40: %q", got)
	}
	// With the short nudge (16) the alert fits and the right segment drops.
	v := nudgeView("Next: start research for a long plan name here", "Next: 3-billing")
	if got := text(status(statusIn{v: v, tab: shown.Lit("Build"), liveOff: true}, 40), 40); got != " Next: 3-billing  live updates off" {
		t.Errorf("liveOff, short nudge at 40: %q", got)
	}
	// Order: nudge, alert, count, right, at 120.
	all := st(statusIn{liveOff: true, warns: 3, reloadErr: errors.New("disk gone")}, 120)
	i := strings.Index(all, "Next:")
	j := strings.Index(all, "reload failed: disk gone")
	k := strings.Index(all, "3 warnings")
	l := strings.Index(all, "Build  ? help")
	if !(0 <= i && i < j && j < k && k < l) || strings.Contains(all, "live updates off") {
		t.Errorf("order at 120: %q", all)
	}
	both := st(statusIn{liveOff: true, warns: 3}, 120)
	if !strings.Contains(both, "live updates off  3 warnings") {
		t.Errorf("liveOff plus warnings at 120: %q", both)
	}
	// A narrow window keeps the nudge and drops what does not fit.
	for _, w := range []int{40, 80} {
		got := st(statusIn{liveOff: true, warns: 3, reloadErr: errors.New("disk gone")}, w)
		if !strings.HasPrefix(got, " Next: ") {
			t.Errorf("nudge cut at %d: %q", w, got)
		}
	}
}

func TestStatusReloadErrorCut(t *testing.T) {
	longErr := errors.New(strings.Repeat("abcdefghij", 12))
	// 120: right segment kept, error cut with an ellipsis.
	got := st(statusIn{reloadErr: longErr}, 120)
	if !strings.Contains(got, "reload failed: abcdefghij") || !strings.Contains(got, "…") || !strings.HasSuffix(got, "Build  ? help") {
		t.Errorf("long error at 120: %q", got)
	}
	if shown.Width(shown.Show(got)) > 120 {
		t.Errorf("too wide")
	}
	// 80: 39 + 2 + 15 = 56 used; right 14 + gap 2 leaves 9 text cells < 12, so the right segment drops.
	got = st(statusIn{reloadErr: longErr}, 80)
	if strings.Contains(got, "? help") || !strings.Contains(got, "reload failed: abcdefghij") || shown.Width(shown.Show(got)) != 80 {
		t.Errorf("long error at 80: %q", got)
	}
	// 40 with the short nudge (16): 40-16-2-15 = 7 cells, omitted.
	v := nudgeView("Next: start research for a long plan name here", "Next: 3-billing")
	if got = text(status(statusIn{v: v, tab: shown.Lit("Build"), reloadErr: longErr}, 40), 40); strings.Contains(got, "reload") {
		t.Errorf("long error at 40: %q", got)
	}
	// Short error fits whole beside the right segment at 120 and 80.
	for _, w := range []int{80, 120} {
		got = st(statusIn{reloadErr: errors.New("short")}, w)
		if !strings.Contains(got, "reload failed: short") {
			t.Errorf("short error at %d: %q", w, got)
		}
	}
	got = st(statusIn{reloadErr: errors.New("short")}, 120)
	if !strings.HasSuffix(got, "Build  ? help") {
		t.Errorf("short error at 120 lost the right segment: %q", got)
	}
	// Exactly 12 cells of text with the right segment: w = 39+2+15+12+2+14.
	got = st(statusIn{reloadErr: longErr}, 39+2+15+12+2+14)
	if !strings.Contains(got, "reload failed: abcdefghija…") || !strings.HasSuffix(got, "? help") {
		t.Errorf("12 cells with right: %q", got)
	}
	// 11 cells with the right segment: it drops, the error takes the room.
	got = st(statusIn{reloadErr: longErr}, 39+2+15+11+2+14)
	if strings.Contains(got, "? help") || !strings.Contains(got, "reload failed: ") {
		t.Errorf("11 cells with right: %q", got)
	}
}

func TestStatusReloadErrorHostile(t *testing.T) {
	err := errors.New("bad \x1b[31m\u202e \xff line\nnext\u2028end")
	for _, w := range []int{40, 80, 120} {
		s := status(statusIn{v: statusV, tab: shown.Lit("Build"), reloadErr: err, warns: 2}, w)
		checkClean(t, "status", shown.Plain(shown.Frame([]shown.Shown{s}, w, 1)))
	}
	if got := st(statusIn{reloadErr: err}, 120); !strings.Contains(got, `\x1b`) {
		t.Errorf("escape not visible: %q", got)
	}
}

// The nudge is never cut for another cell, and no line exceeds the width.
func TestStatusNudgeNeverCut(t *testing.T) {
	errs := []error{nil, errors.New(strings.Repeat("e", 100))}
	for w := 1; w < 150; w++ {
		base := status(statusIn{v: statusV, tab: shown.Lit("Build")}, w)
		nudge := strings.TrimRight(text(base, w), " ")
		if i := strings.Index(nudge, "  Build"); i >= 0 {
			nudge = nudge[:i]
		}
		nudge = strings.TrimRight(nudge, " ")
		for _, off := range []bool{false, true} {
			for _, n := range []int{0, 1, 3} {
				for _, e := range errs {
					s := status(statusIn{v: statusV, tab: shown.Lit("Build"), liveOff: off, warns: n, reloadErr: e}, w)
					if shown.Width(s) > w {
						t.Fatalf("w=%d: width %d", w, shown.Width(s))
					}
					if !strings.HasPrefix(text(s, w), nudge) {
						t.Fatalf("w=%d off=%v n=%d: nudge changed: %q vs %q", w, off, n, text(s, w), nudge)
					}
				}
			}
		}
	}
}

func TestStatusFirstErrorWithAlertCells(t *testing.T) {
	got := st(statusIn{firstErr: errors.New("x"), liveOff: true, warns: 1}, 120)
	if !strings.HasPrefix(got, " read error  live updates off  1 warning ") {
		t.Errorf("%q", got)
	}
}

func TestStatusNoteCell(t *testing.T) {
	n := shown.Lit("docs/a.md is missing")
	for _, w := range []int{80, 120} {
		got := st(statusIn{note: n, warns: 3}, w)
		if !strings.HasPrefix(got, long+"  docs/a.md is missing") || !strings.HasSuffix(got, "Build  ? help") {
			t.Errorf("note at %d: %q", w, got)
		}
	}
	// Ahead of the reload error and "live updates off".
	got := st(statusIn{note: n, liveOff: true, reloadErr: errors.New("disk gone")}, 120)
	if !strings.Contains(got, "docs/a.md is missing") || strings.Contains(got, "disk gone") || strings.Contains(got, "live updates") {
		t.Errorf("order: %q", got)
	}
	// Narrow: the nudge stays, the note is cut or dropped, nothing overflows.
	for _, w := range []int{20, 40, 60, 80} {
		got := st(statusIn{note: shown.Lit("a long note that will not fit in the room left after the nudge"), warns: 1}, w)
		if shown.Width(shown.Show(got)) > w || !strings.HasPrefix(got, " Next: ") {
			t.Errorf("note at %d: %q", w, got)
		}
	}
	// Whole in a view, the same on the Model.
	if got := st(statusIn{}, 80); strings.Contains(got, "missing") {
		t.Errorf("no note: %q", got)
	}
}
