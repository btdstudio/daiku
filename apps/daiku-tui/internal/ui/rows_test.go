package ui

import "testing"

func testRows(n int) rows {
	r := rows{}
	for i := 0; i < n; i++ {
		r.lines = append(r.lines, line{key: tk("R", i), selectable: true})
	}
	return r
}

func TestRowsMoveNoSelection(t *testing.T) {
	for _, c := range []struct {
		n    int
		want int
	}{{1, 0}, {-1, 0}, {100, 4}, {-5, 0}} {
		r := testRows(5)
		r.sel = "missing"
		r.move(c.n, 3)
		if r.sel != tk("R", c.want) {
			t.Errorf("move(%d) from nothing: sel %q, want row %d", c.n, r.sel, c.want)
		}
	}
}

func TestRowsMoveWithSelection(t *testing.T) {
	r := testRows(5)
	r.sel = tk("R", 2)
	r.move(1, 3)
	if r.sel != tk("R", 3) {
		t.Errorf("j: %q", r.sel)
	}
	r.move(-1, 3)
	r.move(-1, 3)
	if r.sel != tk("R", 1) {
		t.Errorf("k: %q", r.sel)
	}
	r.move(100, 3)
	if r.sel != tk("R", 4) {
		t.Errorf("G: %q", r.sel)
	}
	r.move(-100, 3)
	if r.sel != tk("R", 0) {
		t.Errorf("g: %q", r.sel)
	}
}

func TestRowsRevealKeepsFirstRow(t *testing.T) {
	r := testRows(10)
	r.lines = append([]line{{head: r.lines[0].head}}, r.lines...) // unselectable header on top
	r.scroll = 5
	r.sel = tk("R", 0)
	r.reveal(4)
	if r.scroll != 0 {
		t.Errorf("scroll %d, want 0 so the header shows", r.scroll)
	}
}

func TestRowsScrollClamp(t *testing.T) {
	r := testRows(3)
	r.scroll = 7
	r.sel = tk("R", 1)
	r.reveal(10)
	if r.scroll != 0 {
		t.Errorf("h larger than lines: scroll %d", r.scroll)
	}
	r = testRows(10)
	r.sel = tk("R", 9)
	r.reveal(4)
	if r.scroll != 6 {
		t.Errorf("scroll %d, want 6", r.scroll)
	}
}
