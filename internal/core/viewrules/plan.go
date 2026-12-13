package viewrules

import (
	"sort"

	"github.com/btdstudio/daiku/internal/core/views"
)

// Plans orders the Plan tab: open plans by name, ideas by id, ADRs newest first
// (plan/usePlanTab.ts:39-41). A plan's phase is its own, or the first phase when
// empty, and its column is that phase (plan/board.ts:5-7). A stored empty gate
// stays empty; only an absent one is "not started".
func Plans(board views.Board, ideas []views.Idea, adrs []views.AdrRecord) PlanView {
	plans := append([]views.Change{}, board.Plans...)
	sort.SliceStable(plans, func(i, j int) bool { return plans[i].Name < plans[j].Name })
	phases := append([]string{}, board.PlanPhases...)
	out := PlanView{Plans: make([]PlanRow, 0, len(plans)), Ideas: []IdeaRow{}, Adrs: []AdrRow{}, Phases: phases}
	for _, c := range plans {
		phase := c.Phase
		if phase == "" && len(phases) > 0 {
			phase = phases[0]
		}
		gate, ok := c.Gates[phase]
		if !ok {
			gate = NotStarted
		}
		kind, icon := KindOfGate(gate)
		out.Plans = append(out.Plans, PlanRow{Name: c.Name, Phase: phase, Gate: gate, GateKind: kind, Icon: icon, Column: phase})
	}
	is := append([]views.Idea{}, ideas...)
	sort.SliceStable(is, func(i, j int) bool { return is[i].ID < is[j].ID })
	for _, i := range is {
		out.Ideas = append(out.Ideas, IdeaRow{ID: i.ID, Title: i.Title, Path: i.Dir + "/summary.md", Status: i.Status})
	}
	as := append([]views.AdrRecord{}, adrs...)
	sort.SliceStable(as, func(i, j int) bool { return as[i].Number > as[j].Number })
	for _, a := range as {
		out.Adrs = append(out.Adrs, AdrRow{Number: a.Number, Title: a.Title, Path: a.Path, Status: a.Status})
	}
	return out
}
