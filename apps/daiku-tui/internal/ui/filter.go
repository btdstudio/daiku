package ui

import (
	"slices"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

type choiceKind int

const (
	chAll  choiceKind = iota // no filter
	chNone                   // Inbox for a plan, (no repo) for a repo
	chName                   // one plan or repo, by its raw name
)

// choice is one filter value: a kind and a raw name. Matching never goes
// through display text, so a repo literally named "(no repo)" is a chName.
type choice struct {
	kind   choiceKind
	name   key
	closed bool // a plan option: the plan is closed
}

// boardFilter is the Build board's two filters. The zero value is All, All.
type boardFilter struct {
	plan, repo choice
}

func (f boardFilter) none() bool { return f.plan.kind == chAll && f.repo.kind == chAll }

func (c choice) is(o choice) bool { return c.kind == o.kind && c.name == o.name }

// options lists All, the names found (sorted by bytes), then the none choice.
// closed is each name's flag from the first card that carries it.
func options(names map[key]bool) []choice {
	ns := make([]key, 0, len(names))
	for n := range names {
		ns = append(ns, n)
	}
	slices.Sort(ns)
	out := make([]choice, 0, len(ns)+2)
	out = append(out, choice{kind: chAll})
	for _, n := range ns {
		out = append(out, choice{kind: chName, name: n, closed: names[n]})
	}
	return append(out, choice{kind: chNone})
}

// planOptions is built from every card in every column, never the filtered set.
func planOptions(full board) []choice {
	names := map[key]bool{}
	for _, col := range full.cols {
		for _, c := range col.cards {
			if _, ok := names[c.change]; c.change != "" && !ok {
				names[c.change] = c.changeClosed
			}
		}
	}
	return options(names)
}

// repoOptions is built like planOptions.
func repoOptions(full board) []choice {
	names := map[key]bool{}
	for _, col := range full.cols {
		for _, c := range col.cards {
			if c.repo != "" {
				names[c.repo] = false
			}
		}
	}
	return options(names)
}

// next is the option after cur, wrapping to All. A cur that is no longer in
// opts goes to the first name after it by bytes, else the trailing none choice,
// else All.
func next(opts []choice, cur choice) choice {
	for i, o := range opts {
		if o.is(cur) {
			return opts[(i+1)%len(opts)]
		}
	}
	if cur.kind == chName {
		for _, o := range opts {
			if o.kind == chName && o.name > cur.name {
				return o
			}
		}
		for _, o := range opts {
			if o.kind == chNone {
				return o
			}
		}
	}
	return choice{kind: chAll}
}

func (c choice) passes(k key) bool {
	switch c.kind {
	case chNone:
		return k == ""
	case chName:
		return k == c.name
	}
	return true
}

// filterBoard keeps every column and the cards that pass both filters, in order.
func filterBoard(full board, f boardFilter) board {
	if f.none() {
		return full
	}
	out := board{cols: make([]column, len(full.cols))}
	for i, col := range full.cols {
		col.cards = nil
		for _, c := range full.cols[i].cards {
			if f.plan.passes(c.change) && f.repo.passes(c.repo) {
				col.cards = append(col.cards, c)
			}
		}
		out.cols[i] = col
	}
	return out
}

// refilter rebuilds the Build board from the full one under bf and carries the
// place over, as a reload does.
func (m *Model) refilter() {
	ts := &m.tabs[tabBuild]
	old := ts.brd
	ts.brd = filterBoard(ts.full, m.bf)
	ts.bd = mergeBoard(old, ts.bd, ts.brd)
	m.reveal(ts)
	m.relayout(ts)
}

// filterKey runs p, f or x on the Build board.
func (m *Model) filterKey(a action) {
	full := m.tabs[tabBuild].full
	switch a {
	case actPlanFilter:
		m.bf.plan = next(planOptions(full), m.bf.plan)
	case actRepoFilter:
		m.bf.repo = next(repoOptions(full), m.bf.repo)
	default:
		if m.bf.none() {
			return
		}
		m.bf = boardFilter{}
	}
	m.refilter()
}

// Display texts for the unset and none choices (D11).
const (
	textAll    = "All"
	textInbox  = "Inbox"
	textNoRepo = "(no repo)"
)

// show is a choice's display text: a name is escaped, the rest are literals.
func (c choice) show(none shown.Shown) shown.Shown {
	switch c.kind {
	case chNone:
		return none
	case chName:
		return shown.Show(string(c.name))
	}
	return shown.Lit(textAll)
}

// filterSeg is the status line's filter values, or two empty values when no
// segment shows: not the Build board, a detail open, or both filters All.
func (m *Model) filterSeg() (p, r shown.Shown) {
	ts := &m.tabs[tabBuild]
	if m.tab != tabBuild || ts.mode != modeBoard || m.err != nil || len(m.stack) > 0 || m.bf.none() {
		return shown.Lit(""), shown.Lit("")
	}
	return m.bf.plan.show(shown.Lit(textInbox)), m.bf.repo.show(shown.Lit(textNoRepo))
}
