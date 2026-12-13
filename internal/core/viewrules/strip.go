package viewrules

import "github.com/btdstudio/daiku/internal/core/views"

// Strip is every phase of a change in order, with its gate, kind, icon, skip
// reason and files (plan/phaseStrip.ts:15-33). The gate is the change's own, or
// "not started"; the current phase is the change's, or the first.
func Strip(list views.ArtifactList) []views.PhaseStep {
	out := make([]views.PhaseStep, 0, len(list.Phases))
	current := list.Change.Phase
	if current == "" && len(list.Phases) > 0 {
		current = list.Phases[0]
	}
	for _, name := range list.Phases {
		gate, ok := list.Change.Gates[name]
		if !ok {
			gate = NotStarted
		}
		kind, icon := KindOfGate(gate)
		files := []string{}
		for _, a := range list.Artifacts {
			if a.Phase == name {
				files = append(files, a.Path)
			}
		}
		out = append(out, views.PhaseStep{
			Phase: name, Gate: gate, Kind: kind, Icon: icon,
			Skipped: gate == "skipped", Reason: list.Change.Reasons[name],
			Current: name == current, Files: files,
		})
	}
	return out
}
