package viewrules

import (
	"sort"

	"github.com/btdstudio/daiku/internal/core/views"
)

// ListOrder is the Build list's groups; closed is not one (build/groups.ts:8).
var ListOrder = []string{ColInBuild, ColReady, ColDraft, ColDone}

// BoardOrder is the Build board's columns, left to right (build/groups.ts:10).
var BoardOrder = []string{ColDraft, ColReady, ColInBuild, ColDone, ColClosed}

// noRepo names the repo group of a build with no repo, as status does.
const noRepo = "(no repo)"

// BuildInfo is an open build joined to the repo group it sits in.
type BuildInfo struct {
	Build     views.Change
	Repo      string
	HoldsLock bool
}

// Index is the open builds by name; a build is named by its ticket id. A
// duplicate name keeps the first (board/columns.ts:14-28).
func Index(board views.Board) map[string]BuildInfo {
	out := map[string]BuildInfo{}
	for _, g := range board.Builds {
		repo := g.Repo
		if repo == "" {
			repo = noRepo
		}
		for _, b := range g.Builds {
			if _, ok := out[b.Name]; ok {
				continue
			}
			out[b.Name] = BuildInfo{Build: b, Repo: repo, HoldsLock: g.Holder != nil && *g.Holder == b.Name}
		}
	}
	return out
}

// Column is the column a ticket sits in, and false for none. First match wins:
// closed, an open build (done when ship is complete, else inBuild), then the
// ticket's own status (board/columns.ts:34-45).
func Column(t views.TicketView, builds map[string]BuildInfo, closed map[string]bool) (string, bool) {
	if closed[t.ID] {
		return ColClosed, true
	}
	if info, ok := builds[t.ID]; ok {
		if info.Build.Gates["ship"] == "complete" {
			return ColDone, true
		}
		return ColInBuild, true
	}
	switch t.Status {
	case "ready", "published":
		return ColReady, true
	case "draft":
		return ColDraft, true
	}
	return "", false
}

// byID orders by id, then path, by bytes (build/groups.ts:25-26).
func byID(a, b views.TicketView) bool {
	if a.ID != b.ID {
		return a.ID < b.ID
	}
	return a.Path < b.Path
}

// Place puts every ticket in its column and orders each: id then path, and done
// newest build first, ties by id then path (build/groups.ts:28-53).
func Place(tickets views.TicketList, board views.Board) BuildView {
	builds := Index(board)
	closed := map[string]bool{}
	for _, id := range board.ClosedBuilds {
		closed[id] = true
	}
	cols := map[string][]views.TicketView{}
	for _, t := range tickets.Tickets {
		if c, ok := Column(t, builds, closed); ok {
			cols[c] = append(cols[c], t)
		}
	}
	for _, ts := range cols {
		sort.SliceStable(ts, func(i, j int) bool { return byID(ts[i], ts[j]) })
	}
	done := cols[ColDone]
	sort.SliceStable(done, func(i, j int) bool {
		ui, uj := builds[done[i].ID].Build.UpdatedAt, builds[done[j].ID].Build.UpdatedAt
		if ui != uj {
			return ui > uj
		}
		return byID(done[i], done[j])
	})
	rows := func(col string) []Row {
		out := make([]Row, 0, len(cols[col]))
		for _, t := range cols[col] {
			out = append(out, row(t, col, builds))
		}
		return out
	}
	unreadable := tickets.Unreadable
	if unreadable == nil {
		unreadable = []views.Problem{}
	}
	return BuildView{
		ListOrder:  append([]string{}, ListOrder...),
		BoardOrder: append([]string{}, BoardOrder...),
		Columns: Columns{
			Draft: rows(ColDraft), Ready: rows(ColReady), InBuild: rows(ColInBuild),
			Done: rows(ColDone), Closed: rows(ColClosed),
		},
		ColumnKinds: columnKinds(),
		Unreadable:  unreadable,
	}
}

func columnKinds() ColumnKinds {
	ki := func(col string) KindIcon {
		k, i := KindOfColumn(col)
		return KindIcon{Kind: k, Icon: i}
	}
	return ColumnKinds{
		Draft: ki(ColDraft), Ready: ki(ColReady), InBuild: ki(ColInBuild),
		Done: ki(ColDone), Closed: ki(ColClosed),
	}
}

func row(t views.TicketView, col string, builds map[string]BuildInfo) Row {
	kind, icon := KindOfColumn(col)
	deps := t.DependsOn
	if deps == nil {
		deps = []string{}
	}
	r := Row{
		Ticket: t.Path, ID: t.ID, Column: col, Kind: kind, Icon: icon,
		Title: t.Title, Type: t.Type, Repo: t.Repo, Change: t.Change, ChangeClosed: t.ChangeClosed, DependsOn: append([]string{}, deps...),
		Drifted: t.Drifted, Published: t.Status == "published", Frozen: t.Frozen,
	}
	if info, ok := builds[t.ID]; ok {
		r.HoldsLock = info.HoldsLock
		r.Phase = info.Build.Phase
		r.Gate = info.Build.Status
		r.GateKind, _ = KindOfGate(info.Build.Status)
		r.BuildRepo = info.Repo
	}
	return r
}

// All is every row, in board order.
func (c Columns) All() []Row {
	var out []Row
	for _, rs := range [][]Row{c.Draft, c.Ready, c.InBuild, c.Done, c.Closed} {
		out = append(out, rs...)
	}
	return out
}
