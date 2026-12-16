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

// seg is a status line with the filter segment, on an empty nudge so the room
// is easy to count: left is one cell, the right segment 15, two cell gaps.
func seg(p, r string, extra statusIn, w int) string {
	extra.v, extra.tab = nudgeView("", ""), shown.Lit("Build")
	extra.fplan, extra.frepo = shown.Show(p), shown.Show(r)
	got := status(extra, w)
	if n := shown.Width(got); n != w {
		return "WIDTH " + text(got, w)
	}
	return text(got, w)
}

// R12, R13, AC14, AC17: the segment's stages by width.
func TestStatusFilterSegmentStages(t *testing.T) {
	for _, c := range []struct {
		name string
		p, r string
		w    int
		want string // the segment text, "" when dropped
	}{
		{"whole", "4-plan", "api", 120, "plan: 4-plan, repo: api"},
		{"whole at the exact room", "4-plan", "api", 42, "plan: 4-plan, repo: api"}, // 1+2+23, +2, +14
		{"short labels", "4-plan", "api", 41, "p: 4-plan, r: api"},
		{"short at 40", "4-plan", "api", 40, "p: 4-plan, r: api"},
		{"unset value reads All", "4-plan", "All", 100, "plan: 4-plan, repo: All"},
		{"cut longest first", "a-very-long-plan-name", "api", 40, "p: a-very-lo…, r: api"},
		{"both cut", "a-very-long-plan-name", "another-long-repo", 40, "p: a-ver…, r: anothe…"},
		{"floor of 4 each", "a-very-long-plan-name", "another-long-repo", 35, "p: a-v…, r: ano…"},
		{"dropped", "a-very-long-plan-name", "another-long-repo", 34, ""},
	} {
		got := seg(c.p, c.r, statusIn{}, c.w)
		if strings.HasPrefix(got, "WIDTH") {
			t.Errorf("%s: %q", c.name, got)
			continue
		}
		if c.want == "" {
			if strings.Contains(got, "p: ") || strings.Contains(got, "plan:") {
				t.Errorf("%s: kept: %q", c.name, got)
			}
		} else if !strings.Contains(got, " "+c.want+" ") {
			t.Errorf("%s at %d: %q lacks %q", c.name, c.w, got, c.want)
		}
		if !strings.HasSuffix(got, "Build  ? help") {
			t.Errorf("%s: right segment changed: %q", c.name, got)
		}
	}
}

// The segment never changes the nudge or the right segment, at any width.
func TestStatusFilterSegmentWidths(t *testing.T) {
	for _, v := range []viewrules.View{statusV, nudgeView("", ""), nudgeView("Next: start research for a long plan name here", "Next: 3-billing")} {
		for w := 1; w < 160; w++ {
			plain := status(statusIn{v: v, tab: shown.Lit("Build")}, w)
			with := status(statusIn{v: v, tab: shown.Lit("Build"), fplan: shown.Show("4-plan"), frepo: shown.Show("a-long-repo-name")}, w)
			if shown.Width(with) != shown.Width(plain) {
				t.Fatalf("w=%d: width %d, want %d", w, shown.Width(with), shown.Width(plain))
			}
			a, b := text(plain, w), text(with, w)
			nudge := strings.TrimRight(strings.SplitN(a, "  ", 2)[0], " ")
			if !strings.HasPrefix(b, nudge) {
				t.Fatalf("w=%d: nudge changed: %q vs %q", w, b, a)
			}
			if strings.HasSuffix(a, "? help") && !strings.HasSuffix(b, "? help") {
				t.Fatalf("w=%d: right segment lost: %q", w, b)
			}
		}
	}
}

// AC16: an alert shows as before and the segment only after it, if it fits; the
// count is dropped before the segment.
func TestStatusFilterSegmentPriority(t *testing.T) {
	in := func(e statusIn) statusIn { return e }
	// The note comes first, then the segment.
	got := seg("4-plan", "api", in(statusIn{note: shown.Show("could not open")}), 120)
	i, j := strings.Index(got, "could not open"), strings.Index(got, "plan: 4-plan")
	if i < 0 || j < 0 || i > j {
		t.Errorf("note then segment: %q", got)
	}
	// A reload error leaves the segment where it fits.
	got = seg("4-plan", "api", in(statusIn{reloadErr: errors.New("disk gone")}), 120)
	if !strings.Contains(got, "reload failed: disk gone  plan: 4-plan, repo: api") {
		t.Errorf("reload error then segment: %q", got)
	}
	got = seg("4-plan", "api", in(statusIn{liveOff: true}), 120)
	if !strings.Contains(got, "live updates off  plan: 4-plan, repo: api") {
		t.Errorf("live off then segment: %q", got)
	}
	// Too narrow for both: the alert stays whole, the segment is dropped.
	got = seg("4-plan", "api", in(statusIn{liveOff: true}), 40)
	if !strings.Contains(got, "live updates off") || strings.Contains(got, "p: ") {
		t.Errorf("narrow, live off: %q", got)
	}
	// The count uses what is left after the segment, and goes first.
	got = seg("4-plan", "api", in(statusIn{warns: 3}), 120)
	if !strings.Contains(got, "plan: 4-plan, repo: api  3 warnings") {
		t.Errorf("segment then count: %q", got)
	}
	// At every width, a count that shows means the segment shows as it does without it.
	for w := 20; w < 160; w++ {
		with := seg("4-plan", "api", in(statusIn{warns: 3}), w)
		without := seg("4-plan", "api", in(statusIn{}), w)
		hasSeg := func(x string) string {
			for _, m := range []string{"plan: 4-plan, repo: api", "p: 4-plan, r: api"} {
				if strings.Contains(x, m) {
					return m
				}
			}
			return ""
		}
		if strings.Contains(with, "warning") && hasSeg(with) != hasSeg(without) {
			t.Fatalf("w=%d: the count cost the segment: %q vs %q", w, with, without)
		}
	}
}

// AC15: with no filter values the bytes are unchanged.
func TestStatusNoSegmentUnchanged(t *testing.T) {
	for w := 1; w < 150; w++ {
		a := status(statusIn{v: statusV, tab: shown.Lit("Build"), warns: 2, liveOff: true}, w)
		b := status(statusIn{v: statusV, tab: shown.Lit("Build"), warns: 2, liveOff: true, fplan: shown.Lit(""), frepo: shown.Lit("")}, w)
		if a != b {
			t.Fatalf("w=%d changed", w)
		}
	}
}

// AC25: hostile names show as visible escapes at the window width.
func TestStatusFilterSegmentHostile(t *testing.T) {
	p, r := "pl\x1b[31m\nan界", "re\x07po\u202e"
	for _, w := range []int{40, 80, 120} {
		s := status(statusIn{v: statusV, tab: shown.Lit("Build"), fplan: shown.Show(p), frepo: shown.Show(r)}, w)
		if shown.Width(s) > w {
			t.Errorf("w=%d: width %d", w, shown.Width(s))
		}
		for _, bad := range []string{"\x1b[31m\n", "\a", "\u202e", "\n"} {
			if strings.Contains(shown.Frame([]shown.Shown{s}, w, 1), bad) {
				t.Errorf("w=%d: raw %q", w, bad)
			}
		}
	}
}

// R12: which screens show the segment, and the values it gets.
func TestFilterSegGate(t *testing.T) {
	m := boardModel(fview(parityRows()...), 100, 30)
	empty := func() bool { p, r := m.filterSeg(); return shown.Width(p) == 0 && shown.Width(r) == 0 }
	if !empty() {
		t.Error("shown with both All")
	}
	press(m, "p", "f")
	p, r := m.filterSeg()
	if text(p, 20) != "4-plan" || text(r, 20) != "api" {
		t.Errorf("%q %q", text(p, 20), text(r, 20))
	}
	press(m, "x", "p")
	if p, r = m.filterSeg(); text(p, 20) != "4-plan" || text(r, 20) != "All" {
		t.Errorf("%q %q", text(p, 20), text(r, 20))
	}
	press(m, "p", "p")
	if p, _ = m.filterSeg(); text(p, 20) != "Inbox" {
		t.Errorf("%q", text(p, 20))
	}
	press(m, "x", "f", "f", "f")
	if _, r = m.filterSeg(); text(r, 20) != "(no repo)" {
		t.Errorf("%q", text(r, 20))
	}
	press(m, "v") // list
	if !empty() {
		t.Error("shown in the list")
	}
	press(m, "v", "tab") // plan tab
	if !empty() {
		t.Error("shown on the Plan tab")
	}
	press(m, "tab", "x", "enter") // detail open
	if len(m.stack) == 0 {
		t.Fatal("no detail")
	}
	if !empty() {
		t.Error("shown with a detail open")
	}
}

// realSeg is a status line with the long real-shaped nudge (39 cells and a
// lead space) and the right segment (14 cells).
func realSeg(p, r string, w int) string {
	return text(status(statusIn{v: statusV, tab: shown.Lit("Build"), fplan: shown.Show(p), frepo: shown.Show(r)}, w), w)
}

// AC14, AC17: the segment's stages with a nudge present. Room is w less the
// nudge (40), the right segment (14) and two gaps of two.
func TestStatusFilterSegmentWithNudge(t *testing.T) {
	for _, c := range []struct {
		w    int
		want string // the segment, "" when dropped
	}{
		{100, "plan: 4-plan, repo: api"},
		{80, "plan: 4-plan, repo: api"},
		{79, "p: 4-plan, r: api"},
		{73, "p: 4-pl…, r: api"},
		{72, "p: 4-p…, r: api"},
		{71, ""},
		{60, ""},
		{40, ""},
	} {
		got := realSeg("4-plan", "api", c.w)
		if n := shown.Width(status(statusIn{v: statusV, tab: shown.Lit("Build"), fplan: shown.Show("4-plan"), frepo: shown.Show("api")}, c.w)); n != c.w && c.w >= 57 { // below that the long nudge alone is cut, as before
			t.Errorf("w=%d: %d cells", c.w, n)
		}
		if !strings.HasPrefix(got, long) {
			t.Errorf("w=%d: nudge changed: %q", c.w, got)
		}
		if c.w >= 57 && !strings.HasSuffix(got, "Build  ? help") {
			t.Errorf("w=%d: right segment changed: %q", c.w, got)
		}
		if c.want == "" {
			if strings.Contains(got, "p: ") || strings.Contains(got, "plan:") {
				t.Errorf("w=%d: kept %q", c.w, got)
			}
		} else if !strings.Contains(got, "  "+c.want+" ") {
			t.Errorf("w=%d: %q lacks %q", c.w, got, c.want)
		}
	}
	// An unset value reads All at 100 columns.
	if got := realSeg("4-plan", "All", 100); !strings.Contains(got, "plan: 4-plan, repo: All") {
		t.Errorf("%q", got)
	}
	// At 40 columns the line is the nudge alone, exactly as without a filter.
	if a, b := realSeg("4-plan", "api", 40), text(status(statusIn{v: statusV, tab: shown.Lit("Build")}, 40), 40); a != b {
		t.Errorf("40: %q vs %q", a, b)
	}
}
