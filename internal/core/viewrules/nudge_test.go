package viewrules

import (
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/views"
)

// frame/nudge.test.ts:5-6.
var now = time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)

func ago(h int) *string {
	s := now.Add(-time.Duration(h) * time.Hour).Format("2006-01-02T15:04:05.000Z07:00")
	return &s
}

func str(s string) *string { return &s }

func buildItem(over ...func(*views.NextItem)) views.NextItem {
	it := views.NextItem{Kind: "build", Ticket: "N-0020", Title: "t", Repo: "daiku", Change: "N-0020"}
	for _, o := range over {
		o(&it)
	}
	return it
}

func approveItem(since *string) views.NextItem {
	return views.NextItem{Kind: "approve", Change: "4-plan", Loop: "plan", Phase: "spec", Since: since}
}

func startItem(since *string) views.NextItem {
	return views.NextItem{Kind: "start", Change: "4-plan", Loop: "plan", Phase: "publish", Since: since}
}

// Ported from frame/nudge.test.ts:36-49 (age).
func TestAge(t *testing.T) {
	for _, c := range []struct {
		h    int
		want string
	}{{23, ""}, {24, ""}, {25, " · 25h"}, {49, " · 2d"}, {72, " · 3d"}} {
		if got := Age(ago(c.h), now); got != c.want {
			t.Errorf("Age(%dh) = %q, want %q", c.h, got, c.want)
		}
	}
	for _, s := range []*string{nil, str(""), str("bogus")} {
		if got := Age(s, now); got != "" {
			t.Errorf("Age(%v) = %q, want empty", s, got)
		}
	}
	// A stamp in the future is negative hours: nothing.
	if got := Age(str("2026-12-01T00:00:00Z"), now); got != "" {
		t.Errorf("future: %q", got)
	}
	// Fractional seconds and no fraction both parse.
	if got := Age(str("2026-11-23T10:00:00Z"), now); got != " · 26h" {
		t.Errorf("no fraction: %q", got)
	}
	// Just under 48h stays in hours, 48h exactly is 2d.
	if got := Age(ago(47), now); got != " · 47h" {
		t.Errorf("47h: %q", got)
	}
	if got := Age(ago(48), now); got != " · 2d" {
		t.Errorf("48h: %q", got)
	}
}

func tickets(status string) []views.TicketView {
	return []views.TicketView{tk("N-0020", withStatus(status), func(v *views.TicketView) { v.Path = "build/tickets/N-0020.md" })}
}

func both(t *testing.T, items []views.NextItem, ts []views.TicketView, long, short string) {
	t.Helper()
	n := NudgeFor(items, ts, now)
	if n.Long != long || n.Short != short {
		t.Errorf("long %q short %q\nwant %q %q", n.Long, n.Short, long, short)
	}
}

// Ported from frame/nudge.test.ts:52-100 (nudgeText); wide and folded are long,
// narrow is short.
func TestNudgeText(t *testing.T) {
	b := []views.NextItem{buildItem()}
	t.Run("build, long and short, by ticket status (nudge.test.ts:52-62)", func(t *testing.T) {
		both(t, b, tickets("draft"), "Next: N-0020 is a draft. Start its build when you're ready.", "Next: N-0020 · draft")
		both(t, b, tickets("ready"), "Next: N-0020 is ready. Start its build when you're ready.", "Next: N-0020 · ready")
	})
	t.Run("build drops the status clause with no ticket status (nudge.test.ts:63-69)", func(t *testing.T) {
		both(t, b, nil, "Next: N-0020. Start its build when you're ready.", "Next: N-0020")
	})
	t.Run("approve and start, long and short (nudge.test.ts:70-78)", func(t *testing.T) {
		both(t, []views.NextItem{approveItem(nil)}, nil, "Next: 4-plan spec is waiting for your approval", "Next: 4-plan · spec")
		both(t, []views.NextItem{startItem(nil)}, nil, "Next: start publish for 4-plan", "Next: 4-plan · start publish")
	})
	t.Run("appends the age in both forms (nudge.test.ts:79-90)", func(t *testing.T) {
		both(t, []views.NextItem{approveItem(ago(25))}, nil,
			"Next: 4-plan spec is waiting for your approval · 25h", "Next: 4-plan · spec · 25h")
		both(t, []views.NextItem{startItem(ago(72))}, nil,
			"Next: start publish for 4-plan · 3d", "Next: 4-plan · start publish · 3d")
		both(t, []views.NextItem{buildItem(func(i *views.NextItem) { i.Since = ago(25) })}, tickets("draft"),
			"Next: N-0020 is a draft. Start its build when you're ready. · 25h", "Next: N-0020 · draft · 25h")
		n := NudgeFor([]views.NextItem{approveItem(ago(23))}, nil, now)
		if strings.Contains(n.Long, "·") || strings.Contains(n.Short, "Next: 4-plan · spec ·") {
			t.Errorf("age under 24h: %+v", n)
		}
	})
	t.Run("nothing is waiting when the list is empty (nudge.test.ts:91-95)", func(t *testing.T) {
		both(t, nil, nil, "Nothing is waiting on you", "Nothing is waiting on you")
		n := NudgeFor([]views.NextItem{}, tickets("draft"), now)
		if n.Since != nil || n.Target != nil {
			t.Errorf("%+v", n)
		}
	})
	t.Run("an unknown kind (nudge.test.ts:96-100)", func(t *testing.T) {
		both(t, []views.NextItem{{Kind: "wat"}}, nil, "Next: something needs you", "Next: something needs you")
		if NudgeFor([]views.NextItem{{Kind: "wat"}}, nil, now).Target != nil {
			t.Error("unknown kind has a target")
		}
	})
	t.Run("a control-character id passes through unchanged (nudge.test.ts:101-105)", func(t *testing.T) {
		for _, id := range []string{"N-\\x1b[0m", "N-\x1b"} {
			it := buildItem(func(i *views.NextItem) { i.Ticket = id })
			both(t, []views.NextItem{it}, nil, "Next: "+id+". Start its build when you're ready.", "Next: "+id)
		}
	})
	t.Run("only the first item counts, and its stamp is carried raw", func(t *testing.T) {
		s := ago(72)
		n := NudgeFor([]views.NextItem{startItem(s), approveItem(nil)}, nil, now)
		if n.Long != "Next: start publish for 4-plan · 3d" || n.Since == nil || *n.Since != *s {
			t.Errorf("%+v", n)
		}
	})
	t.Run("the ticket status is the first ticket with the id", func(t *testing.T) {
		ts := []views.TicketView{tk("N-0020", withStatus("ready")), tk("N-0020", withStatus("draft"))}
		both(t, b, ts, "Next: N-0020 is ready. Start its build when you're ready.", "Next: N-0020 · ready")
	})
}

// Ported from frame/nudgeClick.test.tsx:93-148 and frame/useNudge.ts:64-82
// (where the click goes).
func TestNudgeTarget(t *testing.T) {
	ts := tickets("draft")
	t.Run("build: the ticket (nudgeClick.test.tsx:93-100)", func(t *testing.T) {
		got := NudgeFor([]views.NextItem{buildItem()}, ts, now).Target
		if got == nil || *got != (Target{Kind: "ticket", Path: "build/tickets/N-0020.md"}) {
			t.Errorf("%+v", got)
		}
	})
	t.Run("plan approve and start: the plan and phase (nudgeClick.test.tsx:102-115)", func(t *testing.T) {
		for _, it := range []views.NextItem{approveItem(nil), startItem(nil)} {
			got := NudgeFor([]views.NextItem{it}, ts, now).Target
			if got == nil || *got != (Target{Kind: "plan", Name: "4-plan", Phase: it.Phase}) {
				t.Errorf("%s: %+v", it.Kind, got)
			}
		}
	})
	t.Run("build-loop start: the ticket whose id is the change (nudgeClick.test.tsx:117-123)", func(t *testing.T) {
		it := views.NextItem{Kind: "start", Change: "N-0020", Loop: "build", Phase: "implement"}
		got := NudgeFor([]views.NextItem{it}, ts, now).Target
		if got == nil || *got != (Target{Kind: "ticket", Path: "build/tickets/N-0020.md"}) {
			t.Errorf("%+v", got)
		}
	})
	t.Run("no matching ticket: no target (nudgeClick.test.tsx:140-147)", func(t *testing.T) {
		it := buildItem(func(i *views.NextItem) { i.Ticket = "Z-9" })
		n := NudgeFor([]views.NextItem{it}, ts, now)
		if n.Target != nil || n.Long != "Next: Z-9. Start its build when you're ready." {
			t.Errorf("%+v", n)
		}
		bl := views.NextItem{Kind: "approve", Change: "Z-9", Loop: "build", Phase: "design"}
		if NudgeFor([]views.NextItem{bl}, ts, now).Target != nil {
			t.Error("build-loop item with no ticket has a target")
		}
	})
	t.Run("an unknown loop has no target", func(t *testing.T) {
		it := views.NextItem{Kind: "start", Change: "x", Loop: "odd", Phase: "p"}
		if NudgeFor([]views.NextItem{it}, ts, now).Target != nil {
			t.Error("target for an unknown loop")
		}
	})
}

func rowsFor(ids ...string) []Row {
	var out []Row
	for _, id := range ids {
		out = append(out, Row{ID: id, Ticket: "p/" + id + ".md"})
	}
	return out
}

// Ported from frame/frameNudge.test.tsx:200-248 and status/nextBadge.test.tsx:38-92
// (marks), with F5: the first build item, the first plan-loop approve or start.
func TestMarks(t *testing.T) {
	rows := rowsFor("N-0020", "N-0021")
	t.Run("a build item marks its ticket's row (frameNudge.test.tsx:201-224)", func(t *testing.T) {
		tick, plan := Marks([]views.NextItem{buildItem()}, rows)
		if tick != "p/N-0020.md" || plan != "" {
			t.Errorf("%q %q", tick, plan)
		}
	})
	t.Run("a plan approve or start item marks its plan (frameNudge.test.tsx:226-248)", func(t *testing.T) {
		for _, it := range []views.NextItem{approveItem(nil), startItem(nil)} {
			tick, plan := Marks([]views.NextItem{it}, rows)
			if tick != "" || plan != "4-plan" {
				t.Errorf("%s: %q %q", it.Kind, tick, plan)
			}
		}
	})
	t.Run("the first build item need not be item 0, nor the plan's", func(t *testing.T) {
		bl := views.NextItem{Kind: "approve", Change: "S-9", Loop: "build", Phase: "design"}
		items := []views.NextItem{bl, buildItem(func(i *views.NextItem) { i.Ticket = "N-0021" }), buildItem(), approveItem(nil)}
		tick, plan := Marks(items, rows)
		if tick != "p/N-0021.md" || plan != "4-plan" {
			t.Errorf("%q %q", tick, plan)
		}
	})
	t.Run("nothing marked with no items, or no row for the ticket (nextBadge.test.tsx)", func(t *testing.T) {
		if tick, plan := Marks(nil, rows); tick != "" || plan != "" {
			t.Errorf("%q %q", tick, plan)
		}
		if tick, _ := Marks([]views.NextItem{buildItem(func(i *views.NextItem) { i.Ticket = "Z-9" })}, rows); tick != "" {
			t.Errorf("%q", tick)
		}
	})
	t.Run("duplicate ids mark the first path in order (F5)", func(t *testing.T) {
		dup := []Row{{ID: "S-1", Ticket: "b/S-1.md"}, {ID: "S-1", Ticket: "a/S-1.md"}}
		if tick, _ := Marks([]views.NextItem{buildItem(func(i *views.NextItem) { i.Ticket = "S-1" })}, dup); tick != "a/S-1.md" {
			t.Errorf("%q", tick)
		}
	})
}
