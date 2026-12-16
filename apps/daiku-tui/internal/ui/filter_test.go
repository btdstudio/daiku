package ui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// fr is a Build row for the filter tests.
func fr(id, col, change string, closed bool, repo string) viewrules.Row {
	return viewrules.Row{
		Ticket: "t/" + id + ".md", ID: id, Column: col, Kind: viewrules.KindReady, Icon: "open",
		Title: "Title " + id, Type: "task", Repo: repo, Change: change, ChangeClosed: closed,
	}
}

// fview places rows in their columns, in the order given.
func fview(rows ...viewrules.Row) viewrules.View {
	v := boardView()
	var c viewrules.Columns
	for _, r := range rows {
		switch r.Column {
		case viewrules.ColDraft:
			c.Draft = append(c.Draft, r)
		case viewrules.ColReady:
			c.Ready = append(c.Ready, r)
		case viewrules.ColInBuild:
			c.InBuild = append(c.InBuild, r)
		case viewrules.ColDone:
			c.Done = append(c.Done, r)
		case viewrules.ColClosed:
			c.Closed = append(c.Closed, r)
		}
	}
	v.Build.Columns = c
	return v
}

// parityRows mirror apps/daiku-desktop/src/build/groups.test.ts (the three
// tickets S-1, S-2 and N-1). Keep them in step with that file.
func parityRows() []viewrules.Row {
	return []viewrules.Row{
		fr("S-1", viewrules.ColDraft, "4-plan", false, "daiku"),
		fr("S-2", viewrules.ColClosed, "5-old", true, ""),
		fr("N-1", viewrules.ColReady, "", false, "api"),
	}
}

func fboard(rows ...viewrules.Row) board { return buildBoard(fview(rows...), nil) }

func names(os []choice) []string {
	var out []string
	for _, o := range os {
		switch {
		case o.kind == chAll:
			out = append(out, "All")
		case o.kind == chNone:
			out = append(out, "-none-")
		case o.closed:
			out = append(out, string(o.name)+" (closed)")
		default:
			out = append(out, string(o.name))
		}
	}
	return out
}

// shownIDs lists each column's card keys, ignoring empty columns' nil-ness.
func shownKeys(b board) [][]key {
	out := make([][]key, len(b.cols))
	for i, c := range b.cols {
		for _, cd := range c.cards {
			out[i] = append(out[i], cd.key)
		}
	}
	return out
}

func allKeys(b board) []string {
	var out []string
	for _, c := range b.cols {
		for _, cd := range c.cards {
			out = append(out, strings.TrimSuffix(strings.TrimPrefix(string(cd.key), "t/"), ".md"))
		}
	}
	return out
}

func sortedIDs(b board) string {
	ids := allKeys(b)
	// board order is draft, ready, in build, done, closed; sort for set compare
	for i := range ids {
		for j := i + 1; j < len(ids); j++ {
			if ids[j] < ids[i] {
				ids[i], ids[j] = ids[j], ids[i]
			}
		}
	}
	return strings.Join(ids, ",")
}

// AC4, AC24 (R17): option lists and the six filter cases equal the desktop's
// (groups.test.ts).
func TestParityWithDesktop(t *testing.T) {
	full := fboard(parityRows()...)
	if got, want := names(planOptions(full)), []string{"All", "4-plan", "5-old (closed)", "-none-"}; !reflect.DeepEqual(got, want) {
		t.Errorf("plans %v, want %v", got, want)
	}
	if got, want := names(repoOptions(full)), []string{"All", "api", "daiku", "-none-"}; !reflect.DeepEqual(got, want) {
		t.Errorf("repos %v, want %v", got, want)
	}
	all, none := choice{}, choice{kind: chNone}
	nm := func(s key) choice { return choice{kind: chName, name: s} }
	cases := []struct {
		name string
		f    boardFilter
		want string
	}{
		{"all/all", boardFilter{all, all}, "N-1,S-1,S-2"},
		{"plan 4-plan", boardFilter{nm("4-plan"), all}, "S-1"},
		{"inbox", boardFilter{none, all}, "N-1"},
		{"repo api", boardFilter{all, nm("api")}, "N-1"},
		{"repo none", boardFilter{all, none}, "S-2"},
		{"plan 4-plan and repo api", boardFilter{nm("4-plan"), nm("api")}, ""},
	}
	for _, c := range cases {
		if got := sortedIDs(filterBoard(full, c.f)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// R5 to R7: names sort by bytes; the closed flag is the first card's; the lists
// ignore the filter; All and the none choice are always there.
func TestOptions(t *testing.T) {
	full := fboard(
		fr("A", viewrules.ColDraft, "b-plan", true, "zed"),
		fr("B", viewrules.ColReady, "b-plan", false, "Alpha"),
		fr("C", viewrules.ColClosed, "B-plan", false, "alpha"),
	)
	if got, want := names(planOptions(full)), []string{"All", "B-plan", "b-plan (closed)", "-none-"}; !reflect.DeepEqual(got, want) {
		t.Errorf("plans %v, want %v", got, want)
	}
	if got, want := names(repoOptions(full)), []string{"All", "Alpha", "alpha", "zed", "-none-"}; !reflect.DeepEqual(got, want) {
		t.Errorf("repos %v, want %v", got, want)
	}
	for _, o := range [][]choice{planOptions(board{}), repoOptions(board{})} {
		if got := names(o); !reflect.DeepEqual(got, []string{"All", "-none-"}) {
			t.Errorf("empty board: %v", got)
		}
	}
	// AC5: the options come from the full board, whatever the filter shows.
	if names(planOptions(full))[1] != "B-plan" {
		t.Error("options changed")
	}
}

// R8, R15: cycling, wrap, and a vanished value.
func TestNext(t *testing.T) {
	opts := planOptions(fboard(parityRows()...))
	cur := choice{}
	var seen []string
	for i := 0; i < 5; i++ {
		cur = next(opts, cur)
		seen = append(seen, names([]choice{cur})[0])
	}
	if want := []string{"4-plan", "5-old (closed)", "-none-", "All", "4-plan"}; !reflect.DeepEqual(seen, want) {
		t.Errorf("%v, want %v", seen, want)
	}
	nm := func(s key) choice { return choice{kind: chName, name: s} }
	cases := []struct {
		name string
		cur  choice
		want choice
	}{
		{"vanished between", nm("4-zzz"), nm("5-old")},
		{"vanished before all", nm("0"), nm("4-plan")},
		{"vanished after last name", nm("9-late"), choice{kind: chNone}},
		{"none vanished", choice{kind: chNone, name: "x"}, choice{}},
	}
	for _, c := range cases {
		got := next(opts, c.cur)
		if !got.is(c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	// A repo that sorts after the last repo goes to (no repo), then All.
	ropts := repoOptions(fboard(parityRows()...))
	if got := next(ropts, nm("zzz")); got.kind != chNone {
		t.Errorf("vanished repo: %+v", got)
	}
	if got := next(ropts, choice{kind: chNone}); got.kind != chAll {
		t.Errorf("after none: %+v", got)
	}
}

// R10: a name matches by what it is, not by display text.
func TestRawNames(t *testing.T) {
	full := fboard(
		fr("A", viewrules.ColDraft, "Inbox", false, "(no repo)"),
		fr("B", viewrules.ColDraft, "", false, ""),
		fr("C", viewrules.ColDraft, "All", false, "All"),
	)
	got := func(f boardFilter) string { return sortedIDs(filterBoard(full, f)) }
	if g := got(boardFilter{plan: choice{kind: chNone}}); g != "B" {
		t.Errorf("Inbox (none): %q", g)
	}
	if g := got(boardFilter{plan: choice{kind: chName, name: "Inbox"}}); g != "A" {
		t.Errorf("plan named Inbox: %q", g)
	}
	if g := got(boardFilter{repo: choice{kind: chNone}}); g != "B" {
		t.Errorf("(no repo) none: %q", g)
	}
	if g := got(boardFilter{repo: choice{kind: chName, name: "(no repo)"}}); g != "A" {
		t.Errorf("repo named (no repo): %q", g)
	}
	if g := got(boardFilter{repo: choice{kind: chName, name: "All"}}); g != "C" {
		t.Errorf("repo named All: %q", g)
	}
}

// R10, AC10: every column is kept, in order, cards keep their order, counts follow.
func TestFilterKeepsColumns(t *testing.T) {
	full := fboard(
		fr("D1", viewrules.ColDraft, "p", false, "api"),
		fr("D2", viewrules.ColDraft, "q", false, "api"),
		fr("D3", viewrules.ColDraft, "p", false, "api"),
		fr("C1", viewrules.ColClosed, "q", true, "api"),
	)
	got := filterBoard(full, boardFilter{plan: choice{kind: chName, name: "p"}})
	if len(got.cols) != len(full.cols) {
		t.Fatalf("%d columns, want %d", len(got.cols), len(full.cols))
	}
	for i := range got.cols {
		if got.cols[i].name != full.cols[i].name {
			t.Errorf("column %d is %q", i, got.cols[i].name)
		}
	}
	if k := shownKeys(got); !reflect.DeepEqual(k[0], []key{"t/D1.md", "t/D3.md"}) || len(k[4]) != 0 {
		t.Errorf("%v", k)
	}
	if len(full.cols[0].cards) != 3 {
		t.Error("the full board changed")
	}
}

// open a Build board model on v, in board mode.
func boardModel(v viewrules.View, w, h int) *Model {
	m := synthetic(v, w, h)
	press(m, "v")
	return m
}

func selOf(m *Model) key {
	ts := &m.tabs[tabBuild]
	return ts.bd.cols[ts.bd.focus].sel
}

// AC6 to AC9: the keys cycle, AND, and clear.
func TestKeysCycleAndClear(t *testing.T) {
	m := boardModel(fview(parityRows()...), 100, 30)
	steps := []struct {
		k    key
		want string
	}{
		{"p", "S-1"}, {"p", "S-2"}, {"p", "N-1"}, {"p", "N-1,S-1,S-2"},
		{"f", "N-1"}, {"f", "S-1"}, {"f", "S-2"}, {"f", "N-1,S-1,S-2"},
		{"p", "S-1"}, {"f", "S-1"}, {"f", "S-2"}, // plan 4-plan with repo none
	}
	for _, s := range steps[:8] {
		press(m, s.k)
		if got := sortedIDs(m.tabs[tabBuild].brd); got != s.want {
			t.Fatalf("after %s: %q, want %q", s.k, got, s.want)
		}
	}
	press(m, "p", "f") // 4-plan, api: AND is empty (AC9)
	if got := sortedIDs(m.tabs[tabBuild].brd); got != "" {
		t.Errorf("4-plan and api: %q", got)
	}
	press(m, "x")
	if !m.bf.none() || sortedIDs(m.tabs[tabBuild].brd) != "N-1,S-1,S-2" {
		t.Errorf("x: %+v", m.bf)
	}
	// x with both All changes nothing.
	before := m.tabs[tabBuild]
	press(m, "x")
	if !reflect.DeepEqual(before.bd, m.tabs[tabBuild].bd) {
		t.Error("x with both All moved state")
	}
	// Inbox with api: only N-1 (AC9).
	press(m, "p", "p", "p", "f")
	if got := sortedIDs(m.tabs[tabBuild].brd); got != "N-1" {
		t.Errorf("Inbox and api: %q", got)
	}
}

// AC18: the selection stays on its card when still shown, else the old index
// clamped.
func TestFilterKeepsPlace(t *testing.T) {
	m := boardModel(fview(
		fr("D1", viewrules.ColDraft, "p", false, "api"),
		fr("D2", viewrules.ColDraft, "q", false, "api"),
		fr("D3", viewrules.ColDraft, "q", false, "api"),
		fr("D4", viewrules.ColDraft, "p", false, "api"),
	), 100, 30)
	press(m, "j", "j") // D3
	if selOf(m) != "t/D3.md" {
		t.Fatalf("sel %q", selOf(m))
	}
	press(m, "p") // plan p: D1, D4. D3 is gone; its index 2 clamps to D4
	if selOf(m) != "t/D4.md" {
		t.Errorf("after p: %q", selOf(m))
	}
	press(m, "p") // plan q: D2, D3. D4 gone; index 1 -> D3
	if selOf(m) != "t/D3.md" {
		t.Errorf("after p again: %q", selOf(m))
	}
	press(m, "x")
	if selOf(m) != "t/D3.md" {
		t.Errorf("after x: %q", selOf(m))
	}
	// An empty column: no selection, no crash.
	press(m, "f", "f") // repo none: nothing passes
	if got := sortedIDs(m.tabs[tabBuild].brd); got != "" || selOf(m) != "" {
		t.Errorf("empty: %q sel %q", got, selOf(m))
	}
	m.View()
}

// AC19, AC20, R15: a reload keeps the filter; a vanished value stays set.
func TestReloadUnderFilter(t *testing.T) {
	m := boardModel(fview(parityRows()...), 100, 30)
	press(m, "p") // 4-plan
	if got := sortedIDs(m.tabs[tabBuild].brd); got != "S-1" {
		t.Fatalf("%q", got)
	}
	m.Update(loaded{view: fview(
		fr("S-1", viewrules.ColDraft, "4-plan", false, "daiku"),
		fr("S-3", viewrules.ColReady, "4-plan", false, "api"),
	)})
	if got := sortedIDs(m.tabs[tabBuild].brd); got != "S-1,S-3" {
		t.Errorf("reload under filter: %q", got)
	}
	m.Update(loaded{view: fview(fr("N-1", viewrules.ColReady, "6-new", false, "api"))})
	if m.bf.plan.name != "4-plan" || sortedIDs(m.tabs[tabBuild].brd) != "" {
		t.Errorf("vanished: %+v %q", m.bf.plan, sortedIDs(m.tabs[tabBuild].brd))
	}
	if len(m.tabs[tabBuild].brd.cols) != 5 {
		t.Error("columns dropped")
	}
	press(m, "p") // the first plan after 4-plan
	if m.bf.plan.name != "6-new" {
		t.Errorf("p from vanished: %+v", m.bf.plan)
	}
	m.Update(loaded{view: fview(fr("N-1", viewrules.ColReady, "3-early", false, "api"))})
	press(m, "p") // 6-new vanished, nothing after it: Inbox
	if m.bf.plan.kind != chNone {
		t.Errorf("p after last: %+v", m.bf.plan)
	}
	press(m, "x")
	if !m.bf.none() {
		t.Error("x")
	}
}

// R9, AC12: the keys do nothing in the list, on the Plan tab, in a detail or in help.
func TestFilterKeysInert(t *testing.T) {
	setup := func() *Model { return boardModel(fview(parityRows()...), 100, 30) }
	frozen := func(m *Model, f func(*Model)) {
		t.Helper()
		f(m)
		m.bf = boardFilter{plan: choice{kind: chName, name: "4-plan"}}
		m.refilter()
		want := boardFilter{plan: choice{kind: chName, name: "4-plan"}}
		before := m.tabs
		note := m.note
		press(m, "p", "f", "x")
		if m.bf != want {
			t.Errorf("filter changed: %+v", m.bf)
		}
		if !reflect.DeepEqual(before, m.tabs) || m.note != note {
			t.Error("state changed")
		}
	}
	t.Run("list", func(t *testing.T) { frozen(setup(), func(m *Model) { press(m, "v") }) })
	t.Run("plan tab", func(t *testing.T) { frozen(setup(), func(m *Model) { press(m, "tab") }) })
	t.Run("plan tab list", func(t *testing.T) { frozen(setup(), func(m *Model) { press(m, "tab", "v") }) })
	t.Run("help", func(t *testing.T) { frozen(setup(), func(m *Model) { press(m, "?") }) })
	t.Run("detail", func(t *testing.T) {
		frozen(setup(), func(m *Model) {
			press(m, "enter")
			if len(m.stack) == 0 {
				t.Fatal("no detail opened")
			}
		})
	})
}

// R11, AC13: the list ignores the filters and the filter survives v.
func TestListUnaffected(t *testing.T) {
	m := boardModel(fview(parityRows()...), 100, 30)
	press(m, "p") // 4-plan
	press(m, "v")
	// The list has no Closed column: N-1 and S-1 whatever the filter.
	if got := len(selectable(m.tabs[tabBuild].lines)); got != 2 {
		t.Errorf("list rows %d, want 2", got)
	}
	press(m, "p", "f", "x")
	if m.bf.plan.name != "4-plan" {
		t.Errorf("filter moved in the list: %+v", m.bf)
	}
	press(m, "v")
	if m.bf.plan.name != "4-plan" || sortedIDs(m.tabs[tabBuild].brd) != "S-1" {
		t.Errorf("board after v: %+v %q", m.bf, sortedIDs(m.tabs[tabBuild].brd))
	}
}

// R16, AC22: nothing persists; a new model starts at All.
func TestFilterNotPersisted(t *testing.T) {
	m := boardModel(fview(parityRows()...), 100, 30)
	press(m, "p", "f")
	if m.bf.none() {
		t.Fatal("not set")
	}
	if n := boardModel(fview(parityRows()...), 100, 30); !n.bf.none() {
		t.Errorf("new model: %+v", n.bf)
	}
}

// N2, AC25: hostile names stay raw in the filter and show escaped.
func TestFilterHostileNames(t *testing.T) {
	evil := "pl\x1b[31m\nan界"
	m := boardModel(fview(
		fr("A", viewrules.ColDraft, evil, false, "re\x07po"),
		fr("B", viewrules.ColDraft, "other", false, "api"),
	), 80, 24)
	press(m, "p", "p") // other, then the hostile name
	if m.bf.plan.name != key(evil) {
		t.Errorf("plan %q, want the raw name", m.bf.plan.name)
	}
	if got := sortedIDs(m.tabs[tabBuild].brd); got != "A" {
		t.Errorf("%q", got)
	}
	press(m, "f")
	frame := m.View().Content
	if strings.ContainsAny(frame, "\a") || strings.Contains(frame, "\x1b[31m\n") {
		t.Errorf("raw control bytes in the frame: %q", frame)
	}
	checkWidths(t, "hostile filter", plain(m), 80, 24)
}

// AC23: the three rows are in help, with texts that fit.
func TestFilterKeysListed(t *testing.T) {
	var all string
	for _, l := range helpLines() {
		all += text(l, 80) + "\n"
	}
	for _, w := range []string{"cycle plan filter", "cycle repo filter", "clear both filters"} {
		if !strings.Contains(all, w) {
			t.Errorf("help lacks %q", w)
		}
	}
	for k, a := range map[key]action{"p": actPlanFilter, "f": actRepoFilter, "x": actClearFilters} {
		if got, ok := lookup(k); !ok || got != a {
			t.Errorf("%q = %v, %v", k, got, ok)
		}
	}
}
