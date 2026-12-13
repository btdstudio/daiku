package viewrules

import (
	"reflect"
	"testing"

	"github.com/btdstudio/daiku/internal/core/views"
)

func board(plans ...views.Change) views.Board {
	b := status(nil)
	b.Plans = plans
	return b
}

func phase(p string) func(*views.Change) { return func(c *views.Change) { c.Phase = p } }
func gates(kv ...string) func(*views.Change) {
	return func(c *views.Change) {
		for i := 0; i+1 < len(kv); i += 2 {
			c.Gates[kv[i]] = kv[i+1]
		}
	}
}

// Ported from plan/board.test.ts:5-10 (planColumn), and board/PlanBoard.test.tsx:29-50
// (one column per planPhases entry, each plan in its phase's column).
func TestPlansColumn(t *testing.T) {
	v := Plans(board(
		pl("1-a", phase("spec"), gates("spec", "draft")),
		pl("2-b", phase("")),
		pl("3-c", phase("spec"), gates("spec", "approved")),
	), nil, nil)
	if !eq(v.Phases, planPhases) {
		t.Errorf("phases %v", v.Phases)
	}
	got := map[string][]string{}
	for _, p := range v.Plans {
		if p.Column != p.Phase {
			t.Errorf("%s: column %q, phase %q", p.Name, p.Column, p.Phase)
		}
		got[p.Column] = append(got[p.Column], p.Name+":"+p.Gate)
	}
	if !eq(got["spec"], []string{"1-a:draft", "3-c:approved"}) {
		t.Errorf("spec column %v", got["spec"])
	}
	if !eq(got["intake"], []string{"2-b:not started"}) {
		t.Errorf("an empty phase goes to the first column, not started: %v", got["intake"])
	}
}

// Ported from plan/usePlanTab.ts:39-41 and plan/PlanList.test.tsx:45-72 (plans by
// name, ideas by id, ADRs newest first).
func TestPlansOrder(t *testing.T) {
	ideas := []views.Idea{
		{ID: 10, Title: "ten", Status: "open", Dir: "ideas/10-ten"},
		{ID: 2, Title: "two", Status: "parked", Dir: "ideas/2-two"},
	}
	adrs := []views.AdrRecord{
		{Number: 1, Title: "one", Status: "accepted", Path: "adr/0001-one.md"},
		{Number: 3, Title: "three", Status: "proposed", Path: "adr/0003-three.md"},
		{Number: 2, Title: "two", Status: "accepted", Path: "adr/0002-two.md"},
	}
	v := Plans(board(pl("2-b"), pl("1-a")), ideas, adrs)
	if v.Plans[0].Name != "1-a" || v.Plans[1].Name != "2-b" {
		t.Errorf("plans %+v", v.Plans)
	}
	wantIdeas := []IdeaRow{
		{ID: 2, Title: "two", Path: "ideas/2-two/summary.md", Status: "parked"},
		{ID: 10, Title: "ten", Path: "ideas/10-ten/summary.md", Status: "open"},
	}
	if !reflect.DeepEqual(v.Ideas, wantIdeas) {
		t.Errorf("ideas %+v", v.Ideas)
	}
	if len(v.Adrs) != 3 || v.Adrs[0].Number != 3 || v.Adrs[1].Number != 2 || v.Adrs[2].Number != 1 {
		t.Errorf("adrs %+v", v.Adrs)
	}
	if v.Adrs[0] != (AdrRow{Number: 3, Title: "three", Path: "adr/0003-three.md", Status: "proposed"}) {
		t.Errorf("adr row %+v", v.Adrs[0])
	}
}

// Ported from board/PlanBoard.test.tsx:105-123 and plan/PlanList.test.tsx:177-196
// (each plan's icon follows its current phase's gate).
func TestPlansGateKinds(t *testing.T) {
	cases := []struct{ gate, kind, icon string }{
		{"draft", KindInBuild, IconHalf},
		{"await-approval", KindReady, IconOpen},
		{"approved", KindDone, IconCheck},
		{"complete", KindDone, IconCheck},
		{"skipped", KindDone, IconSlashed},
		{"", KindDraft, IconDashed},
	}
	for _, c := range cases {
		p := pl("1-p", phase("intake"))
		if c.gate != "" {
			p.Gates["intake"] = c.gate
		}
		got := Plans(board(p), nil, nil).Plans[0]
		want := c.gate
		if want == "" {
			want = NotStarted
		}
		if got.Gate != want || got.GateKind != c.kind || got.Icon != c.icon {
			t.Errorf("%q: %+v", c.gate, got)
		}
	}
}

func TestPlansEmptyShapes(t *testing.T) {
	v := Plans(board(), nil, nil)
	if v.Plans == nil || v.Ideas == nil || v.Adrs == nil || v.Phases == nil {
		t.Errorf("a list is nil: %#v", v)
	}
	// No phases (not a workspace): an unnamed phase, but no panic.
	if got := Plans(views.Board{Plans: []views.Change{pl("1-a")}}, nil, nil).Plans[0].Phase; got != "" {
		t.Errorf("phase %q", got)
	}
}

// A stored empty gate stays empty; an absent one is "not started". Both are draft.
func TestPlansEmptyVersusAbsentGate(t *testing.T) {
	v := Plans(board(
		pl("1-stored", phase("intake"), gates("intake", "")),
		pl("2-absent", phase("intake")),
	), nil, nil)
	want := []PlanRow{
		{Name: "1-stored", Phase: "intake", Gate: "", GateKind: KindDraft, Icon: IconDashed, Column: "intake"},
		{Name: "2-absent", Phase: "intake", Gate: NotStarted, GateKind: KindDraft, Icon: IconDashed, Column: "intake"},
	}
	if !reflect.DeepEqual(v.Plans, want) {
		t.Errorf("plans %+v, want %+v", v.Plans, want)
	}
}
