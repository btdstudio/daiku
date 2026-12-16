package ui

// applyView swaps in a fresh view and keeps each tab's place.
func (m *Model) applyView(msg loaded) {
	m.view = msg.view
	m.done = true
	for i := range m.tabs {
		old := m.tabs[i]
		ts := tabState{mode: old.mode}
		if tabID(i) == tabBuild {
			ts.lines = buildLines(m.view, nil, msg.warns)
			ts.full, ts.targets = buildBoard(m.view, nil), buildTargets(m.view)
			ts.brd = filterBoard(ts.full, m.bf)
		} else {
			ts.lines = planLines(m.view, nil)
			ts.full, ts.targets = planBoard(m.view, nil), planTargets(m.view)
			ts.brd = ts.full
		}
		ts.rows = mergeRows(old.rows, ts.lines)
		ts.bd = mergeBoard(old.brd, old.bd, ts.brd)
		m.reveal(&ts)
		m.relayout(&ts)
		m.tabs[i] = ts
	}
}

// mergeRows keeps old's place in a fresh set of lines. The selection stays on
// its key, else takes the slot it had, clamped. The caller runs reveal.
func mergeRows(old rows, lines []line) rows {
	out := rows{lines: lines, sel: old.sel, scroll: old.scroll}
	s := selectable(lines)
	for _, i := range s {
		if old.sel != "" && lines[i].key == old.sel {
			return out
		}
	}
	p := -1
	if old.sel != "" {
		for n, i := range selectable(old.lines) {
			if old.lines[i].key == old.sel {
				p = n
				break
			}
		}
	}
	switch {
	case p < 0:
		out.sel = firstKey(lines)
	case len(s) == 0:
		out.sel = ""
	default:
		out.sel = lines[s[min(p, len(s)-1)]].key
	}
	return out
}

// mergeBoard carries a board's place over to nb, matching columns by name.
// A card that is gone gives way to the card at its old index, clamped.
func mergeBoard(old board, bd boardState, nb board) boardState {
	if !bd.seen {
		return boardState{cols: make([]colState, len(nb.cols))}
	}
	out := boardState{first: bd.first, seen: true, cols: make([]colState, len(nb.cols))}
	if len(nb.cols) == 0 {
		return out
	}
	oldAt := func(name group) int {
		for j, c := range old.cols {
			if c.name == name && j < len(bd.cols) {
				return j
			}
		}
		return -1
	}
	for i := range nb.cols {
		j := oldAt(nb.cols[i].name)
		if j < 0 {
			continue
		}
		cs := bd.cols[j]
		if nb.cols[i].index(cs.sel) < 0 {
			p := old.cols[j].index(cs.sel)
			cs.sel = ""
			if p >= 0 && len(nb.cols[i].cards) > 0 {
				cs.sel = nb.cols[i].cards[min(p, len(nb.cols[i].cards)-1)].key
			}
		}
		out.cols[i] = cs
	}
	var k key
	var name group
	named := bd.focus < len(bd.cols) && bd.focus < len(old.cols)
	if named {
		k, name = bd.cols[bd.focus].sel, old.cols[bd.focus].name
	}
	if k != "" {
		for i := range nb.cols {
			if nb.cols[i].index(k) >= 0 {
				out.toBoard(&nb, k)
				return out
			}
		}
	}
	out.focus = min(bd.focus, len(nb.cols)-1)
	if named {
		for i := range nb.cols {
			if nb.cols[i].name == name {
				out.focus = i
				break
			}
		}
	}
	nb.cols[out.focus].pick(&out.cols[out.focus])
	return out
}
