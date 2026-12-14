package ui

import (
	"strconv"
	"strings"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

type lineKind int

const (
	kindHeader lineKind = iota
	kindRow
	kindBlock
	kindBlank
)

// part is a right-hand cell of a row.
type part struct {
	s    shown.Shown
	role shown.Role
}

// line is one drawn line, built once when the workspace is read.
type line struct {
	kind       lineKind
	key        key
	selectable bool

	head shown.Shown // header and block text

	// Row cells. icon and id may be empty.
	icon     shown.Shown
	iconRole shown.Role
	id       shown.Shown
	next     bool
	title    shown.Shown
	right    []part
	drop     []int // indexes into right, in the order they are dropped

	idW, nextW int // column widths for the tab
}

func num(n int) shown.Shown { return shown.Show(strconv.Itoa(n)) }

func count(label shown.Shown, n int) shown.Shown {
	return shown.Join(shown.Lit(""), label, shown.Lit(" ("), num(n), shown.Lit(")"))
}

// group and statusKind are raw names from viewrules, used only for lookups.
type (
	group      string
	statusKind string
)

// roleOf maps a viewrules status kind to a role.
func roleOf(kind statusKind) shown.Role {
	switch kind {
	case viewrules.KindInBuild:
		return shown.InBuild
	case viewrules.KindReady:
		return shown.Ready
	case viewrules.KindDone:
		return shown.Done
	}
	return shown.Draft
}

func groupLabel(g group) shown.Shown {
	switch g {
	case viewrules.ColInBuild:
		return shown.Lit("In build")
	case viewrules.ColReady:
		return shown.Lit("Ready")
	case viewrules.ColDraft:
		return shown.Lit("Draft")
	case viewrules.ColDone:
		return shown.Lit("Done")
	case viewrules.ColClosed:
		return shown.Lit("Closed")
	}
	return shown.Show(string(g))
}

func columnRows(c viewrules.Columns, g group) []viewrules.Row {
	switch g {
	case viewrules.ColInBuild:
		return c.InBuild
	case viewrules.ColReady:
		return c.Ready
	case viewrules.ColDraft:
		return c.Draft
	case viewrules.ColDone:
		return c.Done
	case viewrules.ColClosed:
		return c.Closed
	}
	return nil
}

func columnKind(k viewrules.ColumnKinds, g group) viewrules.KindIcon {
	switch g {
	case viewrules.ColInBuild:
		return k.InBuild
	case viewrules.ColReady:
		return k.Ready
	case viewrules.ColDraft:
		return k.Draft
	case viewrules.ColDone:
		return k.Done
	}
	return k.Closed
}

func header(icon shown.Shown, role shown.Role, label shown.Shown, n int) line {
	h := shown.Paint(shown.Header, count(label, n))
	if shown.Width(icon) > 0 {
		h = shown.Join(shown.Lit(" "), shown.Paint(role, icon), h)
	}
	return line{kind: kindHeader, head: shown.Join(shown.Lit(""), shown.Lit("  "), h)}
}

// errorLines is the body of a tab when the read failed (R28).
func errorLines(err error) []line {
	return []line{
		{kind: kindBlock, head: shown.Paint(shown.Error, shown.Lit("Cannot read the workspace:"))},
		{kind: kindBlock, head: shown.Show(err.Error())},
	}
}

// buildLines draws the Build list. Warnings follow the Unreadable block.
func buildLines(v viewrules.View, err error, warns []outcome.Warning) []line {
	if err != nil {
		return errorLines(err)
	}
	var out []line
	idW, nextW := 0, 0
	for _, name := range v.Build.ListOrder {
		g := group(name)
		ki := columnKind(v.Build.ColumnKinds, g)
		rows := columnRows(v.Build.Columns, g)
		out = append(out, header(shown.Icon(ki.Icon), roleOf(statusKind(ki.Kind)), groupLabel(g), len(rows)))
		for _, r := range rows {
			l := line{
				kind: kindRow, key: key(r.Ticket), selectable: true,
				icon: shown.Icon(r.Icon), iconRole: roleOf(statusKind(r.Kind)),
				id: shown.Show(r.ID), title: shown.Show(r.Title),
				next: v.Next.Ticket != "" && r.Ticket == v.Next.Ticket,
			}
			var phase, lock, badges shown.Shown
			if g == viewrules.ColInBuild {
				phase = shown.Show(r.Phase)
				if r.HoldsLock {
					lock = shown.Lit("lock")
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
			badges = shown.Join(shown.Lit(" "), bs...)
			l.right = []part{
				{phase, shown.InBuild}, {lock, shown.InBuild}, {badges, shown.Dim}, {shown.Show(r.Repo), shown.Dim},
			}
			l.drop = []int{3, 2}
			idW = max(idW, shown.Width(l.id))
			if l.next {
				nextW = 4
			}
			out = append(out, l)
		}
	}
	if len(v.Build.Unreadable) > 0 {
		out = append(out, line{kind: kindBlank},
			line{kind: kindBlock, head: shown.Paint(shown.Error, shown.Lit("Unreadable tickets"))})
		for _, p := range v.Build.Unreadable {
			out = append(out, line{kind: kindBlock, head: shown.Join(shown.Lit(": "), shown.Join(shown.Lit(""), shown.Lit("  "), shown.Show(p.ID)), shown.Show(p.Message))})
		}
	}
	if len(warns) > 0 {
		out = append(out, line{kind: kindBlank},
			line{kind: kindBlock, head: shown.Paint(shown.Error, shown.Lit("Warnings"))})
		for _, w := range warns {
			out = append(out, line{kind: kindBlock, head: shown.Join(shown.Lit(""), shown.Lit("  "), shown.Show(w.Message))})
		}
	}
	return withWidths(out, idW, nextW)
}

func planLines(v viewrules.View, err error) []line {
	if err != nil {
		return errorLines(err)
	}
	var out []line
	nextW := 0
	out = append(out, header(shown.Lit(""), 0, shown.Lit("Plans"), len(v.Plan.Plans)))
	for _, p := range v.Plan.Plans {
		l := line{
			kind: kindRow, key: key(p.Name), selectable: true,
			icon: shown.Icon(p.Icon), iconRole: roleOf(statusKind(p.GateKind)),
			title: shown.Show(p.Name),
			next:  v.Next.Plan != "" && p.Name == v.Next.Plan,
			right: []part{{shown.Show(p.Phase), shown.Dim}, {shown.Show(p.Gate), roleOf(statusKind(p.GateKind))}},
			drop:  []int{1, 0},
		}
		if l.next {
			nextW = 4
		}
		out = append(out, l)
	}
	for i := range out {
		out[i].nextW = nextW
	}
	out = append(out, header(shown.Lit(""), 0, shown.Lit("Ideas"), len(v.Plan.Ideas)))
	idW := 0
	start := len(out)
	for _, i := range v.Plan.Ideas {
		l := line{
			kind: kindRow, key: key("idea:" + strconv.Itoa(i.ID)), selectable: true,
			id: num(i.ID), title: shown.Show(i.Title),
			right: []part{{shown.Show(i.Status), shown.Dim}}, drop: []int{0},
		}
		idW = max(idW, shown.Width(l.id))
		out = append(out, l)
	}
	for i := start; i < len(out); i++ {
		out[i].idW = idW
	}
	out = append(out, header(shown.Lit(""), 0, shown.Lit("ADRs"), len(v.Plan.Adrs)))
	idW, start = 0, len(out)
	for _, a := range v.Plan.Adrs {
		n := strconv.Itoa(a.Number)
		if len(n) < 4 {
			n = strings.Repeat("0", 4-len(n)) + n
		}
		l := line{
			kind: kindRow, key: key("adr:" + strconv.Itoa(a.Number)), selectable: true,
			id: shown.Show(n), title: shown.Show(a.Title),
			right: []part{{shown.Show(a.Status), shown.Dim}}, drop: []int{0},
		}
		idW = max(idW, shown.Width(l.id))
		out = append(out, l)
	}
	for i := start; i < len(out); i++ {
		out[i].idW = idW
	}
	return out
}

func withWidths(ls []line, idW, nextW int) []line {
	for i := range ls {
		ls[i].idW, ls[i].nextW = idW, nextW
	}
	return ls
}
