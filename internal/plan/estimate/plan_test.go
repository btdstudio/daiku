package estimate

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/state"
)

const portal = "3-customer-portal"

// recordPlan adds a plan change to STATE.json, with breakdown at gate. An empty
// gate is one never gated.
func recordPlan(t *testing.T, root, name, gate string) {
	t.Helper()
	gates := map[string]string{}
	if gate != "" {
		gates["breakdown"] = gate
	}
	recordChange(t, root, name, map[string]any{"loop": "plan", "gates": gates})
}

func recordChange(t *testing.T, root, name string, change map[string]any) {
	t.Helper()
	var s struct {
		Changes map[string]any `json:"changes"`
	}
	if err := json.Unmarshal([]byte(readFile(t, root, "STATE.json")), &s); err != nil {
		t.Fatal(err)
	}
	if s.Changes == nil {
		s.Changes = map[string]any{}
	}
	s.Changes[name] = change
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "STATE.json", string(data))
}

// ticketIn writes a ticket into plan. lines are its other frontmatter lines.
func ticketIn(t *testing.T, root, plan, id, typ string, lines ...string) {
	t.Helper()
	front := append([]string{"schema: 1", "id: " + id, "type: " + typ, "title: Work", "status: draft"}, lines...)
	write(t, root, "plan/specs/"+plan+"/tickets/"+id+".md", "---\n"+strings.Join(front, "\n")+"\n---\n\nBody.\n")
}

// planned is a workspace with an approved plan of three tickets in two repos.
func planned(t *testing.T) string {
	t.Helper()
	root := setUp(t)
	recordPlan(t, root, portal, "approved")
	ticketIn(t, root, portal, "S-9001", "story", "repo: portal")
	ticketIn(t, root, portal, "S-9002", "story", "repo: portal", "depends_on: [S-9001]")
	ticketIn(t, root, portal, "T-9003", "task", "repo: web")
	return root
}

var plannedTickets = []PlanTicket{
	{ID: "S-9001", Repo: "portal"},
	{ID: "S-9002", Repo: "portal", DependsOn: []string{"S-9001"}},
	{ID: "T-9003", Repo: "web"},
}

func snapshotOf(t *testing.T, root string) []PlanTicket {
	t.Helper()
	before := tree(t, root)
	got, err := planSnapshot(root, portal)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(tree(t, root), before) {
		t.Error("reading the plan changed the workspace")
	}
	return got
}

func TestPlanSnapshotCountsTickets(t *testing.T) {
	root := planned(t)
	ticketIn(t, root, portal, "E-9004", "epic")
	ticketIn(t, root, portal, "F-9005", "feature", "parent: E-9004")
	ticketIn(t, root, portal, "S-9006", "story", "repo: web") // replaced in this plan
	ticketIn(t, root, portal, "S-9007", "story", "repo: web", "supersedes: S-9006")
	ticketIn(t, root, portal, "S-9008", "story", "repo: web") // replaced from another
	ticketIn(t, root, "4-other", "S-9009", "story", "repo: web", "supersedes: S-9008")
	ticketIn(t, root, portal, "S-9010", "story") // no repo

	want := []PlanTicket{plannedTickets[0], plannedTickets[1], {ID: "S-9007", Repo: "web"}, {ID: "S-9010"}, plannedTickets[2]}
	if got := snapshotOf(t, root); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestPlanSnapshotCountsEachTicketOnce(t *testing.T) {
	root := planned(t)
	write(t, root, "plan/specs/"+portal+"/tickets/copy.md", readFile(t, root, "plan/specs/"+portal+"/tickets/S-9001.md"))
	if got := snapshotOf(t, root); !reflect.DeepEqual(got, plannedTickets) {
		t.Errorf("got %+v", got)
	}
}

// D9: what a dependency means.
func TestPlanSnapshotDependencies(t *testing.T) {
	root := setUp(t)
	recordPlan(t, root, portal, "approved")
	in := func(id, typ string, lines ...string) {
		ticketIn(t, root, portal, id, typ, append(lines, "repo: portal")...)
	}
	in("E-9001", "epic", "depends_on: [S-9010]")
	in("F-9002", "feature", "parent: E-9001", "depends_on: [S-9011]")
	in("F-9003", "feature")
	in("S-9004", "story", "parent: F-9003")
	in("S-9005", "story", "parent: F-9003")
	in("S-9010", "story")
	in("S-9011", "story")
	in("S-9012", "story")                       // replaced by S-9013
	in("S-9013", "story", "supersedes: S-9012") // which S-9014 replaces in turn
	in("S-9014", "story", "supersedes: S-9013") // so this is the one meant
	ticketIn(t, root, "4-other", "S-9015", "story", "repo: portal")
	in("S-9016", "story", "parent: E-9001")
	in("S-9021", "story")                         // replaced by S-9020 itself, below
	in("F-9022", "feature")                       // replaced by F-9023
	in("F-9023", "feature", "supersedes: F-9022") // but S-9024 stays under it
	in("S-9024", "story", "parent: F-9022")
	in("S-9025", "story", "parent: F-9023")
	in("E-9026", "epic")                       // replaced by E-9027
	in("E-9027", "epic", "supersedes: E-9026") // but S-9028 stays under it
	in("S-9028", "story", "parent: E-9026")
	in("S-9029", "story", "parent: E-9027")

	for _, c := range []struct {
		name  string
		lines []string // S-9020's
		want  []string
	}{
		{"superseded", []string{"depends_on: [S-9012]"}, []string{"S-9014"}},
		{"feature", []string{"depends_on: [F-9003]"}, []string{"S-9004", "S-9005"}},
		{"epic", []string{"depends_on: [E-9001]"}, []string{"S-9016"}},
		{"superseded feature", []string{"depends_on: [F-9022]"}, []string{"S-9024", "S-9025"}},
		{"its replacement alone", []string{"depends_on: [F-9023]"}, []string{"S-9025"}},
		{"superseded epic", []string{"depends_on: [E-9026]"}, []string{"S-9028", "S-9029"}},
		{"under the superseded feature", []string{"parent: F-9022", "depends_on: [F-9022]"}, []string{"S-9024", "S-9025"}},
		{"inherited", []string{"parent: F-9002"}, []string{"S-9010", "S-9011"}},
		{"outside the plan", []string{"depends_on: [S-9015, S-9999]"}, nil},
		{"itself under a feature", []string{"parent: F-9003", "depends_on: [F-9003]"}, []string{"S-9004", "S-9005"}},
		{"itself replaced", []string{"supersedes: S-9021", "depends_on: [S-9021]"}, nil},
		{"once", []string{"depends_on: [S-9004, F-9003]"}, []string{"S-9004", "S-9005"}},
	} {
		in("S-9020", "story", c.lines...)
		got := snapshotOf(t, root)
		i := slices.IndexFunc(got, func(p PlanTicket) bool { return p.ID == "S-9020" })
		if i < 0 || !slices.Equal(got[i].DependsOn, c.want) {
			t.Errorf("%s: got %+v, want S-9020 to depend on %v", c.name, got, c.want)
		}
	}
}

func TestPlanSnapshotRefusals(t *testing.T) {
	ticketPath := "plan/specs/" + portal + "/tickets/S-9001.md"
	for _, c := range []struct {
		name, plan string
		change     func(t *testing.T, root string)
		kind       string
		has        []string
	}{
		{"unknown", "9-nothing", nil, "EstimatePlan", []string{`"9-nothing"`, "known change"}},
		{"not a name", "../x", nil, "EstimatePlan", []string{`"../x"`}},
		{"build", "S-9100", func(t *testing.T, root string) {
			recordChange(t, root, "S-9100", map[string]any{"loop": "build", "repos": []string{"portal"}})
			write(t, root, "build/portal/changes/S-9100/note.md", "x")
		}, "EstimatePlan", []string{`"S-9100"`, "is a build"}},
		{"never gated", portal, func(t *testing.T, root string) { recordPlan(t, root, portal, "") },
			"EstimatePlan", []string{portal, "breakdown isn't approved"}},
		{"reopened", portal, func(t *testing.T, root string) { reopen(t, root) },
			"EstimatePlan", []string{portal, "breakdown isn't approved"}},
		{"no counted ticket", portal, func(t *testing.T, root string) {
			ticketIn(t, root, "4-other", "S-9020", "story", "supersedes: S-9001")
			ticketIn(t, root, "4-other", "S-9021", "story", "supersedes: S-9002")
			ticketIn(t, root, portal, "T-9003", "feature")
		}, "EstimatePlan", []string{portal, "no ticket to count"}},
		{"broken ticket", portal, func(t *testing.T, root string) { write(t, root, ticketPath, "---\nid: S-9001\n") },
			"EstimateTicket", []string{ticketPath}},
		{"broken ticket elsewhere", portal, func(t *testing.T, root string) {
			write(t, root, "plan/specs/4-other/tickets/S-9050.md", "---\n")
		}, "EstimateTicket", []string{"4-other/tickets/S-9050.md"}},
		{"no id", portal, func(t *testing.T, root string) { write(t, root, ticketPath, "no frontmatter\n") },
			"EstimateTicket", []string{ticketPath}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := planned(t)
			if c.change != nil {
				c.change(t, root)
			}
			before := tree(t, root)
			_, err := planSnapshot(root, c.plan)
			wantRefusal(t, err, c.kind, append(c.has, "; ")...)
			if !maps.Equal(tree(t, root), before) {
				t.Error("a refusal changed the workspace")
			}
		})
	}
}

// reopen takes the plan back to its breakdown, as `daiku reopen` does.
func reopen(t *testing.T, root string) {
	t.Helper()
	if _, err := state.SwitchTo(root, portal); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Reopen(root, "breakdown", "more work"); err != nil {
		t.Fatal(err)
	}
}

func TestDiffPlan(t *testing.T) {
	root := planned(t)
	snap := snapshotOf(t, root)
	if got := diffPlan(root, portal, snap); !reflect.DeepEqual(got, planDiff{}) {
		t.Errorf("unchanged: got %+v", got)
	}
	ticketIn(t, root, portal, "S-9002", "story", "repo: web") // other repo, no dependency
	ticketIn(t, root, portal, "S-9004", "story", "repo: web", "supersedes: T-9003")
	reopen(t, root)
	before := tree(t, root)
	want := planDiff{Added: []string{"S-9004"}, Removed: []string{"T-9003"}, Changed: []string{"S-9002"}, Unapproved: true}
	if got := diffPlan(root, portal, snap); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !maps.Equal(tree(t, root), before) {
		t.Error("diffPlan changed the workspace")
	}
}

func TestDiffPlanDependencyChange(t *testing.T) {
	root := planned(t)
	snap := snapshotOf(t, root)
	ticketIn(t, root, portal, "S-9002", "story", "repo: portal")
	if got := diffPlan(root, portal, snap); !reflect.DeepEqual(got, planDiff{Changed: []string{"S-9002"}}) {
		t.Errorf("got %+v", got)
	}
}

func TestDiffPlanThatCannotBeRead(t *testing.T) {
	root := planned(t)
	snap := snapshotOf(t, root)
	write(t, root, "plan/specs/"+portal+"/tickets/S-9001.md", "---\n")
	got := diffPlan(root, portal, snap)
	if !strings.Contains(got.Problem, "S-9001.md") || got.Added != nil || got.Removed != nil || got.Changed != nil {
		t.Errorf("got %+v", got)
	}
	if got := diffPlan(root, "9-gone", snap); !strings.Contains(got.Problem, "9-gone") {
		t.Errorf("got %+v", got)
	}
}
