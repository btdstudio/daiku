package ui

import "testing"

// mkLines builds lines from keys: a header before each group, rows selectable.
// A key "-" is a non-selectable blank.
func mkLines(ks ...key) []line {
	var out []line
	for _, k := range ks {
		switch k {
		case "-":
			out = append(out, line{kind: kindBlank})
		case "#":
			out = append(out, line{kind: kindHeader})
		default:
			out = append(out, line{kind: kindRow, key: k, selectable: true})
		}
	}
	return out
}

func TestMergeRows(t *testing.T) {
	five := func() []line { return mkLines("#", "a", "b", "c", "d", "e") }
	cases := []struct {
		name string
		old  []line
		sel  key
		new  []line
		want key
	}{
		{"kept in place", five(), "c", mkLines("#", "a", "b", "c", "d", "e"), "c"},
		{"moved to another group", mkLines("#", "a", "b", "#", "c"), "b",
			mkLines("#", "a", "#", "b", "c"), "b"},
		{"removed middle", five(), "c", mkLines("#", "a", "b", "d", "e"), "d"},
		{"removed last", five(), "e", mkLines("#", "a", "b", "c", "d"), "d"},
		{"removed first", five(), "a", mkLines("#", "b", "c", "d", "e"), "b"},
		{"all removed", five(), "b", mkLines("#", "-"), ""},
		{"from empty selection", five(), "", mkLines("#", "x", "y"), "x"},
		{"selection absent from old", five(), "zz", mkLines("#", "x", "y"), "x"},
		{"old empty, new has rows", nil, "", mkLines("#", "x"), "x"},
		{"plan keys", mkLines("#", "plan:1-a", "idea:3", "adr:7"), "idea:3",
			mkLines("#", "plan:1-a", "adr:7"), "adr:7"},
		{"strip file paths", mkLines("requirements.md", "design.md", "sub/tasks.json"), "design.md",
			mkLines("requirements.md", "sub/tasks.json"), "sub/tasks.json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			old := rows{lines: c.old, sel: c.sel, scroll: 3}
			got := mergeRows(old, c.new)
			if got.sel != c.want {
				t.Errorf("sel %q, want %q", got.sel, c.want)
			}
			if got.scroll != 3 {
				t.Errorf("scroll %d, want 3", got.scroll)
			}
			if len(got.lines) != len(c.new) {
				t.Errorf("lines not replaced")
			}
		})
	}
}

func TestMergeRowsAllRemovedMoveNoop(t *testing.T) {
	got := mergeRows(rows{lines: mkLines("a", "b"), sel: "a"}, mkLines("#"))
	got.move(1, 3)
	got.move(-1, 3)
	if got.sel != "" {
		t.Errorf("sel %q after move on no rows", got.sel)
	}
}

func TestMergeRowsReveal(t *testing.T) {
	var ks []key
	for i := 0; i < 20; i++ {
		ks = append(ks, tk("R", i))
	}
	old := rows{lines: mkLines(ks...), sel: tk("R", 15), scroll: 13}
	// Row 15 goes away and so do the last rows, so the slot clamps to the end.
	got := mergeRows(old, mkLines(ks[:15]...))
	if got.sel != tk("R", 14) {
		t.Fatalf("sel %q", got.sel)
	}
	if got.scroll != 13 {
		t.Fatalf("scroll %d before reveal", got.scroll)
	}
	got.reveal(4)
	if i := got.index(); i < got.scroll || i >= got.scroll+4 {
		t.Errorf("selection %d not in view from %d", i, got.scroll)
	}
	// A selection above the kept scroll is brought back into view.
	old = rows{lines: mkLines(ks...), sel: tk("R", 2), scroll: 10}
	got = mergeRows(old, mkLines(ks...))
	got.reveal(4)
	if got.scroll != 2 {
		t.Errorf("scroll %d, want 2", got.scroll)
	}
}

// mkBoard builds a board from columns given as name then card keys.
func mkBoard(cols ...[]string) board {
	var b board
	for _, c := range cols {
		col := column{name: group(c[0])}
		for _, k := range c[1:] {
			col.cards = append(col.cards, card{key: key(k)})
		}
		b.cols = append(b.cols, col)
	}
	return b
}

func col(name string, ks ...string) []string { return append([]string{name}, ks...) }

func TestMergeBoard(t *testing.T) {
	type cs = colState
	cases := []struct {
		name   string
		old    board
		bd     boardState
		nb     board
		focus  int
		sels   []key
		scroll []int
	}{
		{
			name: "focused card moves Draft to Ready",
			old:  mkBoard(col("Draft", "a", "b"), col("Ready", "c")),
			bd:   boardState{focus: 0, seen: true, cols: []cs{{sel: "b", scroll: 1}, {sel: "c"}}},
			nb:   mkBoard(col("Draft", "a"), col("Ready", "b", "c")),
			// Draft's sel b is gone: old index 1 clamps to a. Focus follows b.
			focus: 1, sels: []key{"a", "b"}, scroll: []int{1, 0},
		},
		{
			name:  "focused card removed, index clamped",
			old:   mkBoard(col("Draft", "a", "b", "c")),
			bd:    boardState{focus: 0, seen: true, cols: []cs{{sel: "c"}}},
			nb:    mkBoard(col("Draft", "a", "b")),
			focus: 0, sels: []key{"b"}, scroll: []int{0},
		},
		{
			name:  "focused card removed, middle takes the slot",
			old:   mkBoard(col("Draft", "a", "b", "c")),
			bd:    boardState{focus: 0, seen: true, cols: []cs{{sel: "b"}}},
			nb:    mkBoard(col("Draft", "a", "c")),
			focus: 0, sels: []key{"c"}, scroll: []int{0},
		},
		{
			name:  "focused column empties",
			old:   mkBoard(col("Draft", "a")),
			bd:    boardState{focus: 0, seen: true, cols: []cs{{sel: "a"}}},
			nb:    mkBoard(col("Draft")),
			focus: 0, sels: []key{""}, scroll: []int{0},
		},
		{
			name:  "other column's card removed, index clamped",
			old:   mkBoard(col("Draft", "a"), col("Ready", "x", "y", "z")),
			bd:    boardState{focus: 0, seen: true, cols: []cs{{sel: "a"}, {sel: "z", scroll: 2}}},
			nb:    mkBoard(col("Draft", "a"), col("Ready", "x", "y")),
			focus: 0, sels: []key{"a", "y"}, scroll: []int{0, 2},
		},
		{
			name: "plan board gains a column before the focus",
			old:  mkBoard(col("Plans", "p1", "p2"), col("Ideas", "i1", "i2")),
			bd: boardState{focus: 1, first: 1, seen: true,
				cols: []cs{{sel: "p2", scroll: 1}, {sel: "i2", scroll: 4}}},
			nb:    mkBoard(col("New", "n1"), col("Plans", "p1", "p2"), col("Ideas", "i1", "i2")),
			focus: 2, sels: []key{"", "p2", "i2"}, scroll: []int{0, 1, 4},
		},
		{
			name: "focused column name disappears",
			old:  mkBoard(col("A", "a"), col("B", "b"), col("C", "c")),
			bd: boardState{focus: 2, seen: true,
				cols: []cs{{sel: "a"}, {sel: "b"}, {sel: "c"}}},
			nb:    mkBoard(col("A", "a"), col("B", "b")),
			focus: 1, sels: []key{"a", "b"}, scroll: []int{0, 0},
		},
		{
			name: "focused column name disappears, pick when sel unknown",
			old:  mkBoard(col("A", "a"), col("B")),
			bd:   boardState{focus: 1, seen: true, cols: []cs{{sel: "a"}, {}}},
			nb:   mkBoard(col("A", "a"), col("C", "c1", "c2")),
			// B is gone and had no sel; C is a new name at the clamped focus.
			focus: 1, sels: []key{"a", "c1"}, scroll: []int{0, 0},
		},
		{
			name:  "unseen resets",
			old:   mkBoard(col("A", "a")),
			bd:    boardState{focus: 0, first: 2, cols: []cs{{sel: "a", scroll: 3}}},
			nb:    mkBoard(col("A", "a"), col("B", "b")),
			focus: 0, sels: []key{"", ""}, scroll: []int{0, 0},
		},
		{
			name:  "empty new board",
			old:   mkBoard(col("A", "a")),
			bd:    boardState{focus: 0, seen: true, cols: []cs{{sel: "a"}}},
			nb:    board{},
			focus: 0, sels: nil, scroll: nil,
		},
		{
			name:  "empty old board, columns appear",
			old:   board{},
			bd:    boardState{seen: true},
			nb:    mkBoard(col("A", "a"), col("B", "b")),
			focus: 0, sels: []key{"a", ""}, scroll: []int{0, 0},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := mergeBoard(c.old, c.bd, c.nb)
			if got.focus != c.focus {
				t.Errorf("focus %d, want %d", got.focus, c.focus)
			}
			if len(got.cols) != len(c.nb.cols) {
				t.Fatalf("%d cols, want %d", len(got.cols), len(c.nb.cols))
			}
			for i := range got.cols {
				if got.cols[i].sel != c.sels[i] || got.cols[i].scroll != c.scroll[i] {
					t.Errorf("col %d: %+v, want sel %q scroll %d", i, got.cols[i], c.sels[i], c.scroll[i])
				}
			}
			if c.bd.seen && len(c.nb.cols) > 0 {
				if !got.seen || got.first != c.bd.first {
					t.Errorf("seen/first lost: %+v", got)
				}
			}
			if !c.bd.seen && (got.seen || got.first != 0) {
				t.Errorf("unseen not reset: %+v", got)
			}
		})
	}
}
