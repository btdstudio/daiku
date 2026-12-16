package viewrules

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/btdstudio/daiku/internal/core/views"
)

func col(t views.TicketView, b views.Board) (string, bool) {
	closed := map[string]bool{}
	for _, id := range b.ClosedBuilds {
		closed[id] = true
	}
	return Column(t, Index(b), closed)
}

func wantCol(t *testing.T, tick views.TicketView, b views.Board, want string) {
	t.Helper()
	got, ok := col(tick, b)
	if want == "" {
		if ok {
			t.Errorf("%s (%s): column %q, want none", tick.ID, tick.Status, got)
		}
		return
	}
	if !ok || got != want {
		t.Errorf("%s (%s): column %q (%v), want %q", tick.ID, tick.Status, got, ok, want)
	}
}

// Ported from board/columns.test.ts:9-60 (columnFor).
func TestColumn(t *testing.T) {
	none := status(nil)
	t.Run("closed beats a shipped build (columns.test.ts:9-12, rule 1)", func(t *testing.T) {
		s := status([]group{{repo: "daiku", builds: []views.Change{bd("S-1", shipped())}}}, "S-1")
		wantCol(t, tk("S-1"), s, ColClosed)
	})
	t.Run("an open build with ship complete is done (columns.test.ts:14-17, rule 2)", func(t *testing.T) {
		s := status([]group{{repo: "daiku", builds: []views.Change{bd("S-1", shipped())}}})
		wantCol(t, tk("S-1", withStatus("ready")), s, ColDone)
	})
	t.Run("any other open build is inBuild whatever the ticket status (columns.test.ts:19-25, rule 3)", func(t *testing.T) {
		s := status([]group{{repo: "daiku", builds: []views.Change{bd("S-1", func(c *views.Change) { c.Gates["ship"] = "in-progress" })}}})
		wantCol(t, tk("S-1", withStatus("published")), s, ColInBuild)
		wantCol(t, tk("S-1", withStatus("draft")), s, ColInBuild)
	})
	t.Run("no build, ready or published is ready (columns.test.ts:27-30, rule 4)", func(t *testing.T) {
		wantCol(t, tk("S-1", withStatus("ready")), none, ColReady)
		wantCol(t, tk("S-1", withStatus("published")), none, ColReady)
	})
	t.Run("no build, draft is draft (columns.test.ts:32-34, rule 5)", func(t *testing.T) {
		wantCol(t, tk("S-1", withStatus("draft")), none, ColDraft)
	})
	t.Run("no build and another status is no column (columns.test.ts:36-39, rule 6)", func(t *testing.T) {
		wantCol(t, tk("S-1", withStatus("closed")), none, "")
		wantCol(t, tk("S-1", withStatus("weird")), none, "")
		wantCol(t, tk("S-1", withStatus("")), none, "")
	})
	t.Run("an inbox ticket is placed by its build (columns.test.ts:41-45)", func(t *testing.T) {
		s := status([]group{{repo: "api", builds: []views.Change{bd("N-0001", func(c *views.Change) { c.Repos = []string{"api"} })}}})
		wantCol(t, tk("N-0001", func(v *views.TicketView) { v.Change, v.Repo = "", "api" }), s, ColInBuild)
	})
	t.Run("a ticket id with no build is placed by its status (columns.test.ts:47-50)", func(t *testing.T) {
		s := status([]group{{repo: "daiku", builds: []views.Change{bd("S-9")}}})
		wantCol(t, tk("S-1", withStatus("ready")), s, ColReady)
	})
}

// Ported from board/columns.test.ts:54-79 (buildIndex).
func TestIndex(t *testing.T) {
	t.Run("records the repo and whether the build holds its repo's lock", func(t *testing.T) {
		s := status([]group{
			{repo: "daiku", holder: "S-1", builds: []views.Change{bd("S-1"), bd("S-2")}},
			{repo: "api", builds: []views.Change{bd("N-1")}},
		})
		idx := Index(s)
		for _, c := range []struct {
			id, repo string
			lock     bool
		}{{"S-1", "daiku", true}, {"S-2", "daiku", false}, {"N-1", "api", false}} {
			got := idx[c.id]
			if got.Repo != c.repo || got.HoldsLock != c.lock {
				t.Errorf("%s: %+v, want repo %s lock %v", c.id, got, c.repo, c.lock)
			}
		}
	})
	t.Run("the first build with an id wins (columns.test.ts:70-79)", func(t *testing.T) {
		s := status([]group{
			{repo: "a", builds: []views.Change{bd("S-1", func(c *views.Change) { c.Phase = "design" })}},
			{repo: "b", builds: []views.Change{bd("S-1", func(c *views.Change) { c.Phase = "test" })}},
		})
		got := Index(s)["S-1"]
		if got.Build.Phase != "design" || got.Repo != "a" {
			t.Errorf("%+v", got)
		}
	})
	t.Run("a build with no repo is in the (no repo) group, as status names it", func(t *testing.T) {
		got := Index(status([]group{{repo: "(no repo)", builds: []views.Change{bd("S-1")}}}))["S-1"]
		if got.Repo != "(no repo)" {
			t.Errorf("%+v", got)
		}
	})
	t.Run("only the named holder holds the lock; none for no holder", func(t *testing.T) {
		got := Index(status([]group{{repo: "daiku", builds: []views.Change{bd("S-1")}}}))["S-1"]
		if got.HoldsLock {
			t.Error("holds the lock with no holder")
		}
	})
}

func place(tickets []views.TicketView, b views.Board) BuildView {
	return Place(views.TicketList{Tickets: tickets}, b)
}

// Ported from build/groups.test.ts:10-48 (groupsFor).
func TestPlaceGroups(t *testing.T) {
	tickets := []views.TicketView{
		tk("S-3", withStatus("draft")), tk("S-1", withStatus("ready")), tk("S-2", withStatus("draft")),
		tk("S-4"), tk("S-5"), tk("S-6"), tk("S-7", withStatus("closed")), tk("S-8"),
	}
	s := status([]group{{repo: "daiku", builds: []views.Change{
		bd("S-4"),
		bd("S-5", shipped(), func(c *views.Change) { c.UpdatedAt = "2026-01-02T00:00:00.000Z" }),
		bd("S-6", shipped(), func(c *views.Change) { c.UpdatedAt = "2026-01-05T00:00:00.000Z" }),
	}}}, "S-8")
	v := place(tickets, s)

	t.Run("the list and board orders, and unplaced or closed tickets are out of the list (groups.test.ts:26-32)", func(t *testing.T) {
		if !eq(v.ListOrder, []string{"inBuild", "ready", "draft", "done"}) {
			t.Errorf("listOrder %v", v.ListOrder)
		}
		if !eq(v.BoardOrder, []string{"draft", "ready", "inBuild", "done", "closed"}) {
			t.Errorf("boardOrder %v", v.BoardOrder)
		}
		var listed []string
		for _, c := range ListOrder {
			listed = append(listed, ids(rowsOf(v, c))...)
		}
		for _, id := range listed {
			if id == "S-8" || id == "S-7" {
				t.Errorf("%s is in a list group", id)
			}
		}
		if !eq(ids(v.Columns.Closed), []string{"S-8"}) {
			t.Errorf("closed %v", ids(v.Columns.Closed))
		}
	})
	t.Run("sorts by id, and done newest build first (groups.test.ts:34-48)", func(t *testing.T) {
		if got := ids(v.Columns.Draft); !eq(got, []string{"S-2", "S-3"}) {
			t.Errorf("draft %v", got)
		}
		if got := ids(v.Columns.InBuild); !eq(got, []string{"S-4"}) {
			t.Errorf("inBuild %v", got)
		}
		if got := ids(v.Columns.Done); !eq(got, []string{"S-6", "S-5"}) {
			t.Errorf("done %v", got)
		}
		if got := ids(v.Columns.Ready); !eq(got, []string{"S-1"}) {
			t.Errorf("ready %v", got)
		}
	})
}

func rowsOf(v BuildView, col string) []Row {
	switch col {
	case ColDraft:
		return v.Columns.Draft
	case ColReady:
		return v.Columns.Ready
	case ColInBuild:
		return v.Columns.InBuild
	case ColDone:
		return v.Columns.Done
	}
	return v.Columns.Closed
}

// Ported from board/BuildBoard.test.tsx:13-77 ("five columns", placement).
func TestPlaceFiveColumns(t *testing.T) {
	all := []views.TicketView{
		tk("S-1", withStatus("draft")), tk("S-2", withStatus("ready")), tk("S-3", withStatus("published")),
		tk("S-4"), tk("S-5"), tk("S-6"),
		tk("N-1", func(v *views.TicketView) { v.Change, v.Inbox, v.Repo, v.Status, v.Type = "", true, "", "draft", "task" }),
		tk("O-1", func(v *views.TicketView) { v.Change, v.ChangeClosed, v.Status = "1-old", true, "draft" }),
	}
	s := status([]group{{repo: "daiku", builds: []views.Change{
		bd("S-4"),
		bd("S-5", func(c *views.Change) { c.Phase, c.Status = "ship", "complete"; c.Gates["ship"] = "complete" }),
	}}}, "S-6")
	v := place(all, s)
	want := map[string][]string{
		ColDraft: {"N-1", "O-1", "S-1"}, ColReady: {"S-2", "S-3"}, ColInBuild: {"S-4"},
		ColDone: {"S-5"}, ColClosed: {"S-6"},
	}
	for c, w := range want {
		if got := ids(rowsOf(v, c)); !eq(got, w) {
			t.Errorf("%s = %v, want %v", c, got, w)
		}
	}
}

// Ported from build/BuildList.test.tsx:86-103 (lock mark, phase, repo) and
// board/BuildBoard.test.tsx:79-87 (build's phase and status on a card).
func TestPlaceBuildFieldsAndLock(t *testing.T) {
	s := status([]group{{repo: "daiku", holder: "S-1", builds: []views.Change{
		bd("S-1", func(c *views.Change) { c.Phase = "implement" }),
		bd("S-2", func(c *views.Change) { c.Phase = "design"; c.Status = "await-approval" }),
	}}})
	v := place([]views.TicketView{tk("S-1"), tk("S-2"), tk("S-3", withStatus("ready"))}, s)
	by := map[string]Row{}
	for _, r := range v.Columns.All() {
		by[r.ID] = r
	}
	s1, s2, s3 := by["S-1"], by["S-2"], by["S-3"]
	if !s1.HoldsLock || s1.Phase != "implement" || s1.BuildRepo != "daiku" || s1.Gate != "in-progress" || s1.GateKind != KindInBuild {
		t.Errorf("S-1 %+v", s1)
	}
	if s2.HoldsLock || s2.Phase != "design" || s2.Gate != "await-approval" || s2.GateKind != KindReady {
		t.Errorf("S-2 %+v", s2)
	}
	if s3.HoldsLock || s3.Phase != "" || s3.Gate != "" || s3.GateKind != "" || s3.BuildRepo != "" {
		t.Errorf("S-3 has build fields: %+v", s3)
	}
	if s1.Kind != KindInBuild || s1.Icon != IconHalf || s3.Kind != KindReady || s3.Icon != IconOpen {
		t.Errorf("kind or icon: %+v %+v", s1, s3)
	}
}

// Ported from board/BuildBoard.test.tsx:165-171 (closed draws the check of done).
func TestPlaceClosedReadsAsDone(t *testing.T) {
	v := place([]views.TicketView{tk("S-6")}, status(nil, "S-6"))
	r := v.Columns.Closed[0]
	if r.Column != ColClosed || r.Kind != KindDone || r.Icon != IconCheck {
		t.Errorf("%+v", r)
	}
}

// AC13: a row carries what a row or card draws.
func TestPlaceRowFields(t *testing.T) {
	r := place([]views.TicketView{tk("S-3", func(v *views.TicketView) {
		v.Status, v.Frozen, v.Drifted = "published", true, true
		v.DependsOn = []string{"S-1", "S-2"}
		v.Repo, v.Type, v.Title = "api", "task", "Third"
	})}, status(nil)).Columns.Ready[0]
	want := Row{
		Ticket: "plan/specs/4-plan/tickets/S-3.md", ID: "S-3", Column: ColReady, Kind: KindReady, Icon: IconOpen,
		Title: "Third", Type: "task", Repo: "api", Change: "4-plan", DependsOn: []string{"S-1", "S-2"},
		Drifted: true, Published: true, Frozen: true,
	}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("%+v\nwant %+v", r, want)
	}
}

// R1: a row carries its plan and whether that plan is closed; an inbox row has no plan.
func TestPlaceRowChange(t *testing.T) {
	v := place([]views.TicketView{
		tk("S-1"),
		tk("S-2", func(v *views.TicketView) { v.Change, v.ChangeClosed = "5-old", true }),
		tk("S-3", func(v *views.TicketView) { v.Change = "" }),
	}, status(nil))
	got := map[string]Row{}
	for _, r := range v.Columns.All() {
		got[r.ID] = r
	}
	for id, w := range map[string][2]any{
		"S-1": {"4-plan", false}, "S-2": {"5-old", true}, "S-3": {"", false},
	} {
		if got[id].Change != w[0] || got[id].ChangeClosed != w[1] {
			t.Errorf("%s: %q %v, want %v", id, got[id].Change, got[id].ChangeClosed, w)
		}
	}
}

func TestPlaceEmptyShapes(t *testing.T) {
	v := place(nil, status(nil))
	for _, c := range BoardOrder {
		if rows := rowsOf(v, c); rows == nil || len(rows) != 0 {
			t.Errorf("%s = %#v, want empty non-nil", c, rows)
		}
	}
	if v.Unreadable == nil {
		t.Error("unreadable is nil")
	}
	r := place([]views.TicketView{{ID: "S-1", Status: "draft"}}, status(nil)).Columns.Draft[0]
	if r.DependsOn == nil {
		t.Error("dependsOn is nil")
	}
}

// groups.ts:25-26: ties on id go by path, by bytes.
func TestPlaceOrdersByIDThenPath(t *testing.T) {
	a := tk("S-1", func(v *views.TicketView) { v.Path = "b/S-1.md" })
	b := tk("S-1", func(v *views.TicketView) { v.Path = "a/S-1.md" })
	v := place([]views.TicketView{a, b, tk("S-0")}, status(nil))
	var paths []string
	for _, r := range v.Columns.Draft {
		paths = append(paths, r.Ticket)
	}
	if !eq(paths, []string{"plan/specs/4-plan/tickets/S-0.md", "a/S-1.md", "b/S-1.md"}) {
		t.Errorf("%v", paths)
	}
}

// groups.ts:47-51: a done ticket's build with no updatedAt counts as "" (last),
// and ties go by id.
func TestPlaceDoneTies(t *testing.T) {
	s := status([]group{{repo: "daiku", builds: []views.Change{
		bd("S-1", shipped(), func(c *views.Change) { c.UpdatedAt = "" }),
		bd("S-2", shipped()), bd("S-3", shipped()),
	}}})
	v := place([]views.TicketView{tk("S-1"), tk("S-2"), tk("S-3")}, s)
	if got := ids(v.Columns.Done); !eq(got, []string{"S-2", "S-3", "S-1"}) {
		t.Errorf("done %v", got)
	}
}

func TestPlaceKeepsUnreadable(t *testing.T) {
	bad := []views.Problem{{ID: "x.md", Message: "bad", Reference: ""}}
	v := Place(views.TicketList{Unreadable: bad}, status(nil))
	if !reflect.DeepEqual(v.Unreadable, bad) {
		t.Errorf("%+v", v.Unreadable)
	}
}

// columnKinds has all five columns in board order; closed reads as done.
func TestPlaceColumnKinds(t *testing.T) {
	v := place(nil, status(nil))
	want := ColumnKinds{
		Draft:   KindIcon{KindDraft, IconDashed},
		Ready:   KindIcon{KindReady, IconOpen},
		InBuild: KindIcon{KindInBuild, IconHalf},
		Done:    KindIcon{KindDone, IconCheck},
		Closed:  KindIcon{KindDone, IconCheck},
	}
	if v.ColumnKinds != want {
		t.Errorf("columnKinds %+v, want %+v", v.ColumnKinds, want)
	}
	b, err := json.Marshal(v.ColumnKinds)
	if err != nil {
		t.Fatal(err)
	}
	const keys = `{"draft":{"kind":"draft","icon":"dashed"},"ready":{"kind":"ready","icon":"open"},"inBuild":{"kind":"inBuild","icon":"half"},"done":{"kind":"done","icon":"check"},"closed":{"kind":"done","icon":"check"}}`
	if string(b) != keys {
		t.Errorf("json %s", b)
	}
}
