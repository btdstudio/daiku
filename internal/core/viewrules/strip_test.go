package viewrules

import (
	"reflect"
	"testing"

	"github.com/btdstudio/daiku/internal/core/views"
)

func artList(over ...func(*views.Change)) views.ArtifactList {
	return views.ArtifactList{
		Change: pl("4-plan", over...),
		Phases: planPhases,
		Artifacts: []views.Artifact{
			{Phase: "intake", Path: "plan/00_intake/4.md"},
			{Phase: "spec", Path: "plan/specs/4-plan/functional-spec.md"},
			{Phase: "spec", Path: "plan/specs/4-plan/other.md"},
		},
		Other: []string{},
	}
}

func step(s []views.PhaseStep, name string) views.PhaseStep {
	for _, p := range s {
		if p.Phase == name {
			return p
		}
	}
	return views.PhaseStep{}
}

// Ported from plan/phaseStrip.test.ts:22-38.
func TestStripGates(t *testing.T) {
	s := Strip(artList(phase("spec"), gates("intake", "approved", "research", "skipped", "spec", "draft")))
	var names, gs []string
	for _, p := range s {
		names = append(names, p.Phase)
		gs = append(gs, p.Gate)
	}
	if !eq(names, planPhases) {
		t.Errorf("phases %v", names)
	}
	want := []string{"approved", "skipped", "not started", "not started", "draft", "not started", "not started", "not started"}
	if !eq(gs, want) {
		t.Errorf("gates %v", gs)
	}
}

// Ported from plan/phaseStrip.test.ts:40-50, with the kind and icon of F7/F8.
func TestStripSkippedWithReason(t *testing.T) {
	s := Strip(artList(gates("research", "skipped"), func(c *views.Change) { c.Reasons["research"] = "no vendors to compare" }))
	r := step(s, "research")
	want := views.PhaseStep{
		Phase: "research", Gate: "skipped", Kind: KindDone, Icon: IconSlashed, Skipped: true,
		Reason: "no vendors to compare", Files: []string{},
	}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("%+v", r)
	}
	n := 0
	for _, p := range s {
		if p.Skipped {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d skipped", n)
	}
	if i := step(s, "intake"); i.Reason != "" || i.Kind != KindDraft || i.Icon != IconDashed || i.Gate != NotStarted {
		t.Errorf("intake %+v", i)
	}
}

// Ported from plan/phaseStrip.test.ts:52-61.
func TestStripCurrent(t *testing.T) {
	at := func(p string) []string {
		var out []string
		for _, s := range Strip(artList(phase(p))) {
			if s.Current {
				out = append(out, s.Phase)
			}
		}
		return out
	}
	if got := at("architecture"); !eq(got, []string{"architecture"}) {
		t.Errorf("%v", got)
	}
	if got := at(""); !eq(got, []string{"intake"}) {
		t.Errorf("%v", got)
	}
}

// Ported from plan/phaseStrip.test.ts:63-71.
func TestStripFiles(t *testing.T) {
	s := Strip(artList())
	if got := step(s, "spec").Files; !eq(got, []string{"plan/specs/4-plan/functional-spec.md", "plan/specs/4-plan/other.md"}) {
		t.Errorf("spec files %v", got)
	}
	if got := step(s, "research").Files; got == nil || len(got) != 0 {
		t.Errorf("research files %#v, want empty non-nil", got)
	}
}

// F8: the rule takes the list's own phases, so a build's strip works too.
func TestStripBuildAndEmpty(t *testing.T) {
	l := views.ArtifactList{Change: bd("S-1", phase("")), Phases: []string{"ticket", "requirements"}}
	s := Strip(l)
	if len(s) != 2 || !s[0].Current || s[1].Current {
		t.Errorf("%+v", s)
	}
	if got := Strip(views.ArtifactList{}); got == nil || len(got) != 0 {
		t.Errorf("empty strip %#v", got)
	}
}
