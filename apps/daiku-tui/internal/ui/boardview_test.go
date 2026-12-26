package ui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// fullCard is a Build card with every part set.
func fullCard() card {
	return buildCard(viewrules.View{Next: viewrules.NextView{Ticket: "t"}}, viewrules.Row{
		Ticket: "t", ID: "S-0049", Kind: viewrules.KindInBuild, Icon: "half", HoldsLock: true,
		Title: "daiku-tui Build and Plan boards", Type: "story", Repo: "daiku",
		DependsOn: []string{"S-0046", "S-0048"}, Drifted: true, Published: true, Frozen: true,
		Phase: "implement", Gate: "in-progress", GateKind: viewrules.KindInBuild,
	})
}

func plainLines(ls []shown.Shown) []string {
	var out []string
	for _, l := range strings.Split(shown.Plain(shown.Frame(ls, 300, len(ls))), "\n") {
		out = append(out, strings.TrimRight(l, " "))
	}
	return out
}

// TestFullCardFits covers AC3 and AC18: every line is exactly the width, type
// then repo drop before the badges are cut, and the head parts stay.
func TestFullCardFits(t *testing.T) {
	c := fullCard()
	if got := cardH(c); got != 5 {
		t.Fatalf("cardH %d, want 5", got)
	}
	for w := 22; w <= 60; w++ {
		raw := fitCard(c, w, false)
		ls := plainLines(raw)
		if len(ls) != cardH(c) {
			t.Fatalf("w=%d: %d lines, cardH %d", w, len(ls), cardH(c))
		}
		for i, l := range raw {
			if n := shown.Width(l); n != w {
				t.Errorf("w=%d line %d: width %d: %q", w, i, n, ls[i])
			}
		}
		if !strings.HasPrefix(ls[0], "◐ S-0049 Next lock") {
			t.Errorf("w=%d head: %q", w, ls[0])
		}
		if !strings.HasPrefix(ls[2], "implement ") {
			t.Errorf("w=%d phase: %q", w, ls[2])
		}
		if !strings.HasPrefix(ls[4], "dep: S-0046") {
			t.Errorf("w=%d deps: %q", w, ls[4])
		}
		meta := strings.TrimSpace(ls[3])
		full := "story daiku drifted published frozen"
		switch {
		case len(full) <= w:
			if meta != full {
				t.Errorf("w=%d meta %q", w, meta)
			}
		case len("daiku drifted published frozen") <= w:
			if meta != "daiku drifted published frozen" {
				t.Errorf("w=%d meta %q (type should drop first)", w, meta)
			}
		case len("drifted published frozen") <= w:
			if meta != "drifted published frozen" {
				t.Errorf("w=%d meta %q (repo should drop second)", w, meta)
			}
		default:
			if !strings.HasPrefix(meta, "drifted") || !strings.Contains(meta, "…") {
				t.Errorf("w=%d meta %q (badges should be cut)", w, meta)
			}
		}
	}
}

func TestCardWithoutBuildOrDeps(t *testing.T) {
	c := buildCard(viewrules.View{}, viewrules.Row{Ticket: "t", ID: "N-1", Title: "x", Type: "task", Repo: "api"})
	if cardH(c) != 3 {
		t.Errorf("cardH %d, want 3 (head, title, meta)", cardH(c))
	}
	for _, l := range plainLines(fitCard(c, 40, false)) {
		if strings.Contains(l, "dep:") || strings.Contains(l, "implement") {
			t.Errorf("unexpected line %q", l)
		}
	}
	long := buildCard(viewrules.View{}, viewrules.Row{Ticket: "t", ID: "N-1", Title: "x", DependsOn: []string{"X-a-very-long-pm-identifier"}})
	if long.hasDeps() || cardH(long) != 2 {
		t.Error("deps that can't show their first id should drop whole")
	}
}

// TestBoardFramesFit covers AC17: every board frame of every fixture is
// exactly w wide and h tall. Workspaces run in parallel. A walk ends once a
// step leaves stateOf unchanged, since it would only draw that frame again.
func TestBoardFramesFit(t *testing.T) {
	for _, ws := range workspaceNames(t) {
		t.Run(ws, func(t *testing.T) {
			t.Parallel()
			root := copyFixture(t, ws)
			for _, tab := range []tabID{tabBuild, tabPlan} {
				for _, sz := range []size{{40, 20}, {41, 21}, {47, 25}, {60, 30}, {80, 24}, {100, 40}, {120, 40}, {130, 33}} {
					m := open(t, root, sz.w, sz.h)
					if tab == tabPlan {
						press(m, "tab")
					}
					press(m, "v")
					for i, last := 0, ""; i < 8 && stateOf(m) != last; i++ {
						exactFrame(t, fmt.Sprintf("tab %d %dx%d step %d", tab, sz.w, sz.h, i), plain(m), sz.w, sz.h)
						last = stateOf(m)
						press(m, "l", "j")
					}
				}
			}
		})
	}
}

// TestBoardFrameMarks covers AC19: with colour off the focus, the selection
// and the icons are still there.
func TestBoardFrameMarks(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)
	press(m, "v")
	f := plain(m)
	for _, want := range []string{"[", "]", ">", "○", "Next"} {
		if !strings.Contains(f, want) {
			t.Errorf("no %q in\n%s", want, f)
		}
	}
	if n := strings.Count(f, "│"); n < 4 {
		t.Errorf("%d separators", n)
	}
}

func TestBoardNavLine(t *testing.T) {
	m := synthetic(boardView(1, 1, 1, 1, 1), 40, 20)
	ts := &m.tabs[tabBuild]
	ts.sel = tk("R", 0)
	press(m, "v")
	ls := strings.Split(plain(m), "\n")
	if !strings.HasPrefix(ls[1], "< Ready 2/5") || !strings.HasSuffix(ls[1], ">") {
		t.Errorf("nav line %q", ls[1])
	}
	m2 := synthetic(boardView(1, 1, 1, 1, 1), wide, 40)
	m2.tabs[tabBuild].sel = tk("R", 0)
	press(m2, "v")
	if strings.Contains(plain(m2), "Ready 2/5") {
		t.Error("nav line shown with every column visible")
	}
}

// cardText is the plain text a card leads with: its id, or its name.
func cardText(c card) string {
	s := c.id
	if c.plan {
		s = c.name
	}
	return strings.TrimRight(shown.Plain(shown.Frame([]shown.Shown{s}, 200, 1)), " ")
}

// exactFrame fails unless the frame is exactly w wide and h tall.
func exactFrame(t *testing.T, name, f string, w, h int) {
	t.Helper()
	ls := strings.Split(f, "\n")
	if len(ls) != h {
		t.Fatalf("%s: %d lines, want %d", name, len(ls), h)
	}
	for i, l := range ls {
		if n := shown.Width(shown.Show(l)); n != w {
			t.Fatalf("%s line %d: width %d, want %d: %q", name, i, n, w, l)
		}
	}
}

// reachBoard walks every column and card of the tab's board at 40x20 and
// fails unless each card is selected once and drawn at that moment.
func reachBoard(t *testing.T, name string, m *Model, tab tabID) {
	t.Helper()
	ts := &m.tabs[tab]
	want := map[key]card{}
	for _, c := range ts.brd.cols {
		for _, cd := range c.cards {
			want[cd.key] = cd
		}
	}
	if len(want) == 0 {
		t.Fatalf("%s: no cards", name)
	}
	reached := map[key]bool{}
	visit := func() {
		k := ts.bd.cols[ts.bd.focus].sel
		cd, ok := want[k]
		if !ok {
			return
		}
		f := plain(m)
		exactFrame(t, name, f, 40, 20)
		txt := cardText(cd)
		if r := []rune(txt); len(r) > 8 {
			txt = string(r[:8])
		}
		if !strings.Contains(f, txt) {
			t.Fatalf("%s: selected %q (%q) not drawn:\n%s", name, k, txt, f)
		}
		reached[k] = true
	}
	n := len(ts.brd.cols)
	press(m, "g")
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			press(m, "h")
		}
		for j := 0; j < i; j++ {
			press(m, "l")
		}
		press(m, "g")
		visit()
		for steps := 0; steps <= ts.brd.colCards(i)+1; steps++ {
			press(m, "j")
			visit()
		}
		press(m, "G")
		visit()
		for steps := 0; steps <= ts.brd.colCards(i)+1; steps++ {
			press(m, "k")
			visit()
		}
		press(m, "g")
		visit()
	}
	for k := range want {
		if !reached[k] {
			t.Errorf("%s: card %q not reached", name, k)
		}
	}
}

// TestBoardEveryCardReachableAt40x20 covers AC17 and R32: every card of every
// board is reachable and drawn at the smallest size.
func TestBoardEveryCardReachableAt40x20(t *testing.T) {
	for _, c := range boardCases() {
		for _, tab := range c.tabs {
			id := tabBuild
			if tab == "plan" {
				id = tabPlan
			}
			m := open(t, copyFixture(t, c.ws), 40, 20)
			if id == tabPlan {
				press(m, "tab")
			}
			press(m, "v")
			reachBoard(t, c.ws+"-"+tab, m, id)
		}
	}
	m := synthetic(boardView(30, 12, 3, 1, 2), 40, 20)
	press(m, "v")
	reachBoard(t, "synthetic", m, tabBuild)
}

// TestBoardTooSmall covers AC17: a board on shows the too-small line, keys
// but q do nothing, and growing back shows the board with the same focus.
func TestBoardTooSmall(t *testing.T) {
	for _, tab := range []tabID{tabBuild, tabPlan} {
		for _, sz := range []size{{30, 10}, {39, 20}, {40, 19}} {
			m := open(t, copyFixture(t, "next-mixed"), wide, 40)
			if tab == tabPlan {
				press(m, "tab")
			}
			press(m, "v", "l", "j")
			before := plain(m)
			ts := &m.tabs[tab]
			focus := ts.bd.focus
			send(m, tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
			first, mode := ts.bd.first, ts.mode
			cols := append([]colState(nil), ts.bd.cols...)
			got := plain(m)
			exactFrame(t, "small", got, sz.w, sz.h)
			if !strings.HasPrefix(got, tooSmallMsg) {
				t.Errorf("tab %d %v: %q", tab, sz, got)
			}
			press(m, "v", "h", "l", "j", "k", "tab", "?")
			if m.tab != tab || m.help || ts.mode != mode || ts.bd.focus != focus ||
				ts.bd.first != first || !reflect.DeepEqual(ts.bd.cols, cols) {
				t.Errorf("tab %d %v: a key acted when too small", tab, sz)
			}
			if _, c := m.Update(keyMsg("q")); !isQuit(c) {
				t.Errorf("tab %d %v: q did not quit", tab, sz)
			}
			send(m, tea.WindowSizeMsg{Width: wide, Height: 40})
			if after := plain(m); after != before || ts.mode != modeBoard || ts.bd.focus != focus {
				t.Errorf("tab %d %v: board not restored:\n%s", tab, sz, after)
			}
		}
	}
}
