package estimate

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/plan"
	planlayout "github.com/btdstudio/daiku/internal/plan/layout"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// PlanTicket is one counted ticket of a plan, as a planned version keeps it (D7):
// one that isn't superseded, a feature or an epic.
type PlanTicket struct {
	ID        string   `json:"id"`
	Repo      string   `json:"repo"`
	DependsOn []string `json:"depends_on,omitempty"` // counted tickets, by id (D9)
}

// planSnapshot is the counted tickets of the plan change name, by id. It refuses
// a plan whose breakdown isn't approved, and one with nothing to count. It only
// reads.
func planSnapshot(root, name string) ([]PlanTicket, error) {
	c, err := planState(root, name)
	if err != nil {
		return nil, err
	}
	if !approved(c) {
		return nil, errs.New("EstimatePlan", fmt.Sprintf(
			"daiku: plan %q: breakdown isn't approved; run `daiku switch %s`, then `daiku gate breakdown approved`", name, name))
	}
	tickets, err := planTickets(root, name)
	if err != nil {
		return nil, err
	}
	if len(tickets) == 0 {
		return nil, errs.New("EstimatePlan", fmt.Sprintf(
			"daiku: plan %q has no ticket to count; add one that isn't superseded, a feature or an epic", name))
	}
	return tickets, nil
}

// planState is the record of the plan change name.
func planState(root, name string) (state.State, error) {
	c, err := state.FindChange(root, name)
	if kind, _ := errs.KindOf(err); kind == "UnknownChange" {
		return state.State{}, errs.New("EstimatePlan", fmt.Sprintf(
			"daiku: %q isn't a known change; pass a plan change's full name, such as 3-customer-portal", name))
	}
	if err != nil {
		return state.State{}, errs.WrapMsg("EstimateState", err.Error()+"; fix it, then run the command again", err)
	}
	if c.Loop == state.BuildLoop {
		return state.State{}, errs.New("EstimatePlan", fmt.Sprintf(
			"daiku: change %q is a build, not a plan; pass a plan change's full name", name))
	}
	return c, nil
}

// approved says whether c's breakdown is approved as it stands: a reopen clears it.
func approved(c state.State) bool { return c.Gates["breakdown"] == "approved" }

// planTickets reads the counted tickets of the plan change name. A ticket
// anywhere that can't be read refuses, because it may supersede one of them.
func planTickets(root, name string) ([]PlanTicket, error) {
	m, err := plan.Load(root, name)
	if err != nil {
		return nil, errs.WrapMsg("EstimateTicket", "daiku: cannot read the tickets: "+text.ShownPathErrorText(err)+"; fix it, then run the command again", err)
	}
	shown := func(path string) string {
		if rel, err := filepath.Rel(root, filepath.FromSlash(path)); err == nil {
			path = rel
		}
		return filepath.ToSlash(path)
	}
	if len(m.TicketProblems) > 0 {
		p := m.TicketProblems[0]
		return nil, errs.New("EstimateTicket", fmt.Sprintf("daiku: cannot read ticket %s: %s; fix the file", shown(p.ID), p.Message))
	}

	g := ticketGraph{byID: map[string]*ticket.Ticket{}, replacedBy: map[string][]string{}}
	for _, t := range m.Tickets {
		if t.ID == "" {
			return nil, errs.New("EstimateTicket", fmt.Sprintf("daiku: ticket %s has no id; give it one", shown(t.Path)))
		}
		if g.byID[t.ID] == nil {
			g.byID[t.ID] = t
		}
		if t.Supersedes != "" && t.Supersedes != t.ID {
			g.replacedBy[t.Supersedes] = append(g.replacedBy[t.Supersedes], t.ID)
		}
	}
	dir := filepath.Join(root, filepath.FromSlash(planlayout.SpecsDir), name, "tickets")
	listed := map[string]bool{}
	for _, t := range m.Tickets { // sorted by id
		if filepath.Dir(t.Path) == dir && !listed[t.ID] && !group(t) && g.replacedBy[t.ID] == nil {
			g.counted, listed[t.ID] = append(g.counted, t), true
		}
	}

	var out []PlanTicket
	for _, t := range g.counted {
		out = append(out, PlanTicket{ID: t.ID, Repo: t.Repo, DependsOn: g.dependsOn(t)})
	}
	return out, nil
}

// group says whether t only groups other tickets.
func group(t *ticket.Ticket) bool { return t.Type == ticket.Feature || t.Type == ticket.Epic }

// ticketGraph is what a dependency is resolved against.
type ticketGraph struct {
	byID       map[string]*ticket.Ticket // the whole workspace
	replacedBy map[string][]string       // the tickets that supersede each one
	counted    []*ticket.Ticket          // the plan's, by id
}

// above is the tickets over t, nearest first.
func (g ticketGraph) above(t *ticket.Ticket) []*ticket.Ticket {
	var out []*ticket.Ticket
	seen := map[string]bool{t.ID: true}
	for p := g.byID[t.Parent]; p != nil && !seen[p.ID]; p = g.byID[p.Parent] {
		out, seen[p.ID] = append(out, p), true
	}
	return out
}

// dependsOn is the counted tickets t depends on, itself left out, by id (D9). It
// includes what the features and epics above t depend on.
func (g ticketGraph) dependsOn(t *ticket.Ticket) []string {
	refs := slices.Clone(t.DependsOn)
	for _, p := range g.above(t) {
		if group(p) {
			refs = append(refs, p.DependsOn...)
		}
	}
	var out []string
	seen := map[string]bool{}
	var resolve func(ref string)
	resolve = func(ref string) {
		if seen[ref] {
			return
		}
		seen[ref] = true
		// A superseded ticket means its replacements. A superseded feature or
		// epic still means the tickets left under it too.
		for _, r := range g.replacedBy[ref] {
			resolve(r)
		}
		to := g.byID[ref]
		for _, c := range g.counted {
			switch {
			case c.ID == t.ID:
			case c.ID == ref, to != nil && group(to) && slices.ContainsFunc(g.above(c), func(p *ticket.Ticket) bool { return p.ID == ref }):
				out = append(out, c.ID)
			}
		}
	}
	for _, ref := range refs {
		resolve(ref)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// planDiff is how a plan differs from a version's tickets (D8).
type planDiff struct {
	Added, Removed, Changed []string // ticket ids
	Unapproved              bool     // the breakdown is no longer approved
	Problem                 string   // why the plan can't be read, or ""
}

// diffPlan compares the plan change name with snap. It only reads, and reports a
// plan it can't read instead of failing.
func diffPlan(root, name string, snap []PlanTicket) planDiff {
	c, err := planState(root, name)
	if err != nil {
		return planDiff{Problem: err.Error()}
	}
	d := planDiff{Unapproved: !approved(c)}
	now, err := planTickets(root, name)
	if err != nil {
		d.Problem = err.Error()
		return d
	}
	was := map[string]PlanTicket{}
	for _, t := range snap {
		was[t.ID] = t
	}
	for _, t := range now {
		old, ok := was[t.ID]
		switch {
		case !ok:
			d.Added = append(d.Added, t.ID)
		case old.Repo != t.Repo || !slices.Equal(old.DependsOn, t.DependsOn):
			d.Changed = append(d.Changed, t.ID)
		}
		delete(was, t.ID)
	}
	for _, t := range snap {
		if _, gone := was[t.ID]; gone {
			d.Removed = append(d.Removed, t.ID)
		}
	}
	return d
}
