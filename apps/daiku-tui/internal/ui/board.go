package ui

import (
	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// card is one board card, built once when the workspace is read.
type card struct {
	key      key
	plan     bool // a Plan card: head is icon, Next, name
	icon     shown.Shown
	iconRole shown.Role
	id, name shown.Shown
	next     bool
	lock     bool
	title    shown.Shown
	build    []part // phase, then gate; empty when no build
	meta     []part // type, repo, badges
	metaDrop []int  // indexes into meta, in the order they are dropped
	deps     []shown.Shown

	// Raw values the Build filters match on (never display text).
	change       key  // the ticket's plan, empty for an inbox ticket
	changeClosed bool // that plan is closed
	repo         key  // the ticket's repo, empty when none
}

// column is one board column.
type column struct {
	name  group // raw, for lookups
	label shown.Shown
	icon  shown.Shown
	role  shown.Role
	cards []card
}

// board is a tab's columns, left to right.
type board struct {
	cols []column
}

// buildBoard places the tickets by Build.BoardOrder. A read error gives an
// empty board.
func buildBoard(v viewrules.View, err error) board {
	if err != nil {
		return board{}
	}
	var b board
	for _, name := range v.Build.BoardOrder {
		g := group(name)
		ki := columnKind(v.Build.ColumnKinds, g)
		c := column{
			name: g, label: groupLabel(g),
			icon: shown.Icon(ki.Icon), role: roleOf(statusKind(ki.Kind)),
		}
		for _, r := range columnRows(v.Build.Columns, g) {
			c.cards = append(c.cards, buildCard(v, r))
		}
		b.cols = append(b.cols, c)
	}
	return b
}

func buildCard(v viewrules.View, r viewrules.Row) card {
	c := card{
		key:  key(r.Ticket),
		icon: shown.Icon(r.Icon), iconRole: roleOf(statusKind(r.Kind)),
		id: shown.Show(r.ID), title: shown.Show(r.Title),
		next:   v.Next.Ticket != "" && r.Ticket == v.Next.Ticket,
		lock:   r.HoldsLock,
		change: key(r.Change), changeClosed: r.ChangeClosed, repo: key(r.Repo),
	}
	if r.Phase != "" {
		c.build = []part{
			{shown.Show(r.Phase), shown.InBuild},
			{shown.Show(r.Gate), roleOf(statusKind(r.GateKind))},
		}
	}
	var bs []shown.Shown
	if r.Drifted {
		bs = append(bs, shown.Lit("drifted"))
	}
	if r.Published {
		bs = append(bs, shown.Lit("published"))
	}
	if r.Frozen {
		bs = append(bs, shown.Lit("frozen"))
	}
	c.meta = []part{
		{shown.Show(r.Type), shown.Dim},
		{shown.Show(r.Repo), shown.Dim},
		{shown.Join(shown.Lit(" "), bs...), shown.Dim},
	}
	c.metaDrop = []int{0, 1}
	for _, d := range r.DependsOn {
		c.deps = append(c.deps, shown.Show(d))
	}
	return c
}

// planBoard places the open plans by Plan.Phases. A plan whose column is in no
// phase gets an extra column after the last. Ideas and ADRs are not cards.
func planBoard(v viewrules.View, err error) board {
	if err != nil {
		return board{}
	}
	var b board
	at := map[group]int{}
	add := func(g group) int {
		if i, ok := at[g]; ok {
			return i
		}
		at[g] = len(b.cols)
		b.cols = append(b.cols, column{name: g, label: shown.Show(string(g)), role: shown.Header})
		return at[g]
	}
	for _, ph := range v.Plan.Phases {
		add(group(ph))
	}
	for _, p := range v.Plan.Plans {
		i := add(group(p.Column))
		b.cols[i].cards = append(b.cols[i].cards, card{
			key: key(p.Name), plan: true,
			icon: shown.Icon(p.Icon), iconRole: roleOf(statusKind(p.GateKind)),
			name: shown.Show(p.Name),
			next: v.Next.Plan != "" && p.Name == v.Next.Plan,
			build: []part{
				{shown.Show(p.Phase), shown.Dim},
				{shown.Show(p.Gate), roleOf(statusKind(p.GateKind))},
			},
		})
	}
	return b
}
