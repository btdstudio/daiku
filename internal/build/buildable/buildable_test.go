package buildable

import (
	"slices"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/repos"
	core "github.com/btdstudio/daiku/internal/core/state"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/state"
)

func mk(t *testing.T, tk ticket.Ticket) *ticket.Ticket {
	t.Helper()
	if tk.Title == "" {
		tk.Title = "x"
	}
	if tk.Body == "" {
		tk.Body = "\n"
	}
	out, err := ticket.New(tk)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func checker() Checker {
	return Checker{
		Changes: map[string]*state.State{
			"1-open":   {Loop: state.PlanLoop},
			"2-closed": {Loop: state.PlanLoop, Status: core.Closed},
			"N-0010":   {Loop: state.BuildLoop, Gates: map[string]string{"ship": core.Complete}},
			"N-0011":   {Loop: state.BuildLoop},
		},
		Repos: repos.Registry{Repos: map[string]repos.Repo{"api": {}, "old": {Archived: true}}},
	}
}

func got(c Checker, tk *ticket.Ticket, plan string) (msgs []string, forceable []bool) {
	for _, r := range c.Refusals(tk, plan) {
		msgs = append(msgs, r.Err.Error())
		forceable = append(forceable, r.Forceable)
	}
	return msgs, forceable
}

func TestRefusalsOneReason(t *testing.T) {
	native := ticket.Ticket{ID: "N-0001", Type: ticket.Task, Repo: "api"}
	for _, tc := range []struct {
		name, plan, want string
		forceable        bool
		change           func(*ticket.Ticket)
	}{
		{"none", "", "", false, func(*ticket.Ticket) {}},
		{"none in an open plan", "1-open", "", false, func(*ticket.Ticket) {}},
		{"invalid", "", "daiku: invalid ticket: N-0001: ", false, func(tk *ticket.Ticket) { tk.Type = ticket.Story }},
		{"draft planned", "1-open", "daiku: S-0001 is draft; only a ready or published planned ticket can be built", false,
			func(tk *ticket.Ticket) { tk.ID, tk.Type, tk.Status = "S-0001", ticket.Story, ticket.StatusDraft }},
		{"unregistered repo", "", "daiku: N-0001's repo \"web\" isn't registered; run `daiku repo add web <remote>`", false,
			func(tk *ticket.Ticket) { tk.Repo = "web" }},
		{"archived repo", "", "daiku: repo \"old\" is archived; run `daiku repo unarchive old` to work on it", false,
			func(tk *ticket.Ticket) { tk.Repo = "old" }},
		{"closed ticket", "", "daiku: N-0001 is closed", true, func(tk *ticket.Ticket) { tk.Status = ticket.StatusClosed }},
		{"closed plan", "2-closed", "daiku: N-0001's plan 2-closed is closed", true, func(*ticket.Ticket) {}},
		{"unfinished dependency", "", "daiku: N-0001 is blocked: N-0011 isn't done", true,
			func(tk *ticket.Ticket) { tk.DependsOn = []string{"N-0011"} }},
		{"unknown dependency", "", "daiku: N-0001 is blocked: N-0099 isn't in this workspace", true,
			func(tk *ticket.Ticket) { tk.DependsOn = []string{"N-0099"} }},
		{"shipped and closed dependencies", "", "", false,
			func(tk *ticket.Ticket) { tk.DependsOn = []string{"N-0010", "N-0012"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := checker()
			c.Tickets = []Found{{Ticket: mk(t, ticket.Ticket{ID: "N-0012", Type: ticket.Task, Repo: "api", Status: ticket.StatusClosed})}}
			tk := native
			tc.change(&tk)
			msgs, forceable := got(c, mk(t, tk), tc.plan)
			if tc.want == "" {
				if msgs != nil {
					t.Fatalf("refusals = %q, want none", msgs)
				}
				return
			}
			if len(msgs) != 1 || !strings.HasPrefix(msgs[0], tc.want) || forceable[0] != tc.forceable {
				t.Fatalf("refusals = %q %v, want %q %v", msgs, forceable, tc.want, tc.forceable)
			}
		})
	}
}

// AC8: closed ticket, closed plan, then dependencies.
func TestRefusalsOrder(t *testing.T) {
	c := checker()
	tk := mk(t, ticket.Ticket{ID: "N-0001", Type: ticket.Task, Repo: "api", Status: ticket.StatusClosed,
		DependsOn: []string{"N-0011", "N-0099"}})
	all := []string{
		"daiku: N-0001 is closed",
		"daiku: N-0001's plan 2-closed is closed",
		"daiku: N-0001 is blocked: N-0011 isn't done, N-0099 isn't in this workspace",
	}
	check := func(plan string, want []string) {
		t.Helper()
		if msgs, _ := got(c, tk, plan); !slices.Equal(msgs, want) {
			t.Errorf("refusals = %q, want %q", msgs, want)
		}
	}
	check("2-closed", all)
	tk = mk(t, ticket.Ticket{ID: "N-0001", Type: ticket.Task, Repo: "api", DependsOn: tk.DependsOn})
	check("2-closed", all[1:])
	check("1-open", all[2:])

	// The ones that can't be forced come first.
	tk = mk(t, ticket.Ticket{ID: "N-0001", Type: ticket.Task, Repo: "web", Status: ticket.StatusClosed})
	if msgs, forceable := got(c, tk, ""); !slices.Equal(forceable, []bool{false, true}) {
		t.Errorf("refusals = %q %v", msgs, forceable)
	}
}

// D7: a hand-edited dependency can't put control characters in the message.
func TestRefusalsQuotesAnOddDependency(t *testing.T) {
	tk := mk(t, ticket.Ticket{ID: "N-0001", Type: ticket.Task, Repo: "api"})
	tk.DependsOn = []string{"a\nb\x1b[31m"}
	msgs, _ := got(checker(), tk, "")
	want := []string{`daiku: N-0001 is blocked: "a\nb\x1b[31m" isn't in this workspace`}
	if !slices.Equal(msgs, want) {
		t.Fatalf("refusals = %q, want %q", msgs, want)
	}
}
