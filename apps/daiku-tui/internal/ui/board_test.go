package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// workspaceNames lists the fixture workspaces.
func workspaceNames(t *testing.T) []string {
	t.Helper()
	es, err := os.ReadDir(fixturesDir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		if e.IsDir() && !strings.HasPrefix(e.Name(), "git-") && e.Name() != "init" {
			out = append(out, e.Name())
		}
	}
	return out
}

// TestBoardsFollowCompute checks placement against viewrules directly (AC1, AC5).
func TestBoardsFollowCompute(t *testing.T) {
	for _, ws := range workspaceNames(t) {
		t.Run(ws, func(t *testing.T) {
			root := copyFixture(t, ws)
			v, _, err := viewrules.Compute(root, testEnv())
			if err != nil {
				t.Skip("no view")
			}
			bb := buildBoard(v, nil)
			if len(bb.cols) != len(v.Build.BoardOrder) {
				t.Fatalf("%d build columns, want %d", len(bb.cols), len(v.Build.BoardOrder))
			}
			for i, name := range v.Build.BoardOrder {
				if string(bb.cols[i].name) != name {
					t.Errorf("column %d: %q, want %q", i, bb.cols[i].name, name)
				}
				rows := columnRows(v.Build.Columns, group(name))
				if len(bb.cols[i].cards) != len(rows) {
					t.Fatalf("%s: %d cards, want %d", name, len(bb.cols[i].cards), len(rows))
				}
				for j, r := range rows {
					if bb.cols[i].cards[j].key != key(r.Ticket) {
						t.Errorf("%s card %d: %q, want %q", name, j, bb.cols[i].cards[j].key, r.Ticket)
					}
				}
			}
			pb := planBoard(v, nil)
			if len(pb.cols) != len(v.Plan.Phases) {
				t.Fatalf("%d plan columns, want %d phases", len(pb.cols), len(v.Plan.Phases))
			}
			total := 0
			for i, ph := range v.Plan.Phases {
				if string(pb.cols[i].name) != ph {
					t.Errorf("plan column %d: %q, want %q", i, pb.cols[i].name, ph)
				}
				var want []key
				for _, p := range v.Plan.Plans {
					if p.Column == ph {
						want = append(want, key(p.Name))
					}
				}
				if len(pb.cols[i].cards) != len(want) {
					t.Fatalf("%s: %d cards, want %d", ph, len(pb.cols[i].cards), len(want))
				}
				for j, k := range want {
					if pb.cols[i].cards[j].key != k {
						t.Errorf("%s card %d: %q, want %q", ph, j, pb.cols[i].cards[j].key, k)
					}
				}
				total += len(want)
			}
			if total != len(v.Plan.Plans) {
				t.Errorf("%d plans on the board, want %d", total, len(v.Plan.Plans))
			}
			for _, c := range pb.cols {
				for _, cd := range c.cards {
					if strings.HasPrefix(string(cd.key), "idea:") || strings.HasPrefix(string(cd.key), "adr:") {
						t.Errorf("%q is a card", cd.key)
					}
				}
			}
		})
	}
}

func TestPlanBoardExtraColumn(t *testing.T) {
	var v viewrules.View
	v.Plan.Phases = []string{"intake", "spec"}
	p := planRow("1-a", "draft")
	q := planRow("2-b", "draft")
	q.Column = "odd"
	r := planRow("3-c", "draft")
	r.Column = "odd"
	v.Plan.Plans = []viewrules.PlanRow{p, q, r}
	b := planBoard(v, nil)
	if len(b.cols) != 3 || b.cols[2].name != "odd" || len(b.cols[2].cards) != 2 {
		t.Fatalf("columns: %+v", b.cols)
	}
}

func TestBoardEmptyOnError(t *testing.T) {
	if b := buildBoard(viewrules.View{}, os.ErrNotExist); len(b.cols) != 0 {
		t.Error("build board not empty")
	}
	if b := planBoard(viewrules.View{}, os.ErrNotExist); len(b.cols) != 0 {
		t.Error("plan board not empty")
	}
}
