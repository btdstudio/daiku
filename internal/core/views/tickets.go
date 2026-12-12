package views

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/btdstudio/daiku/internal/build/inbox"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/repos"
	core "github.com/btdstudio/daiku/internal/core/state"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/plan"
	"github.com/btdstudio/daiku/internal/state"
)

// Problem is one thing wrong with a ticket.
type Problem struct {
	ID        string `json:"id"`
	Message   string `json:"message"`
	Reference string `json:"reference"`
}

// String is the line the text forms print.
func (p Problem) String() string { return p.ID + ": " + p.Message }

// CheckReport is `tickets check`'s findings. Any error makes the check fail.
type CheckReport struct {
	Errors   []Problem `json:"errors"`
	Warnings []string  `json:"warnings"`
	Count    int       `json:"count"`
}

// Bucket is the ids of the tickets in one status.
type Bucket struct {
	Name string   `json:"name"`
	IDs  []string `json:"ids"`
}

// TicketsStatusReport is each bucket in order and the files that couldn't be read.
type TicketsStatusReport struct {
	Buckets    []Bucket  `json:"buckets"`
	Unreadable []Problem `json:"unreadable"`
}

// TicketView is one ticket as a client shows it.
type TicketView struct {
	ID           string            `json:"id"`
	Type         string            `json:"type"`
	Title        string            `json:"title"`
	Repo         string            `json:"repo"`
	Change       string            `json:"change"`
	ChangeClosed bool              `json:"changeClosed"`
	Inbox        bool              `json:"inbox"`
	Path         string            `json:"path"`
	Status       string            `json:"status"`
	DependsOn    []string          `json:"dependsOn"`
	Parent       string            `json:"parent"`
	Requirements []string          `json:"requirements"`
	Labels       []string          `json:"labels"`
	External     map[string]string `json:"external"`
	Drifted      bool              `json:"drifted"`
	Frozen       bool              `json:"frozen"`
	Body         string            `json:"body"`
}

// TicketList is every ticket, sorted by id then path, and the unreadable files.
type TicketList struct {
	Tickets    []TicketView `json:"tickets"`
	Unreadable []Problem    `json:"unreadable"`
}

// Ordered is one line of `tickets order`.
type Ordered struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func ticketDir(root, change string) string {
	return filepath.Join(state.ChangeDir(root, change), "tickets")
}

// LoadTickets reads every plan ticket in the workspace, across all changes, and
// the files that couldn't be parsed.
func LoadTickets(root string) ([]*ticket.Ticket, []ticket.Problem, error) {
	changes, err := state.PlanChanges(root)
	if err != nil {
		return nil, nil, err
	}
	var all []*ticket.Ticket
	var problems []ticket.Problem
	for _, c := range changes {
		tickets, bad, err := ticket.LoadDir(ticketDir(root, c.Name))
		if err != nil {
			return nil, nil, err
		}
		all = append(all, tickets...)
		problems = append(problems, bad...)
	}
	return all, problems, nil
}

// GateStatus is a change's status for phase, or "unset" when it has none.
func GateStatus(gates map[string]string, phase string) string {
	if s := gates[phase]; s != "" {
		return s
	}
	return "unset"
}

// relTo is p relative to root, slash-separated.
func relTo(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

// relID drops the root prefix from a problem id that is a path under it.
func relID(root, id string) string {
	prefix := filepath.ToSlash(root)
	if prefix != "." {
		if rest, ok := strings.CutPrefix(id, prefix+"/"); ok {
			return rest
		}
	}
	return id
}

func problems(root string, ps []ticket.Problem) []Problem {
	out := make([]Problem, 0, len(ps))
	for _, p := range ps {
		out = append(out, Problem{ID: relID(root, p.ID), Message: p.Message, Reference: p.Ref})
	}
	return out
}

// inboxProblems reads the inbox and adds the X- location rule (spec R27): a pulled
// ticket lives in build/tickets/, so one among the plan tickets is an error.
func inboxProblems(root string, planned []*ticket.Ticket) ([]*ticket.Ticket, []ticket.Problem, error) {
	all, ps, err := inbox.List(root)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range planned {
		if prefix, _, _ := strings.Cut(t.ID, "-"); prefix == ticket.PulledPrefix {
			ps = append(ps, ticket.Problem{ID: t.ID, Message: "pulled tickets live in build/tickets/, not " + relTo(root, t.Path)})
		}
	}
	return all, ps, nil
}

// TicketsCheck validates every ticket. Errors in the report decide the exit code.
func TicketsCheck(root string, _ env.Env) (CheckReport, []outcome.Warning, error) {
	all, ps, err := LoadTickets(root)
	if err != nil {
		return CheckReport{}, nil, err
	}
	// The inbox is checked with the plan tickets, so a repo or schema problem in
	// an N- or X- ticket is caught too, and an X- ticket outside it is an error.
	inboxed, located, err := inboxProblems(root, all)
	if err != nil {
		return CheckReport{}, nil, err
	}
	ps = append(ps, located...)
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return CheckReport{}, nil, err
	}
	// An inbox ticket may point at tickets planned in another workspace, which
	// aren't here: that's a warning, not an error (S-0043 D6). A planned ticket's
	// missing reference stays an error.
	inInbox := map[string]bool{}
	for _, t := range inboxed {
		inInbox[t.ID] = true
	}
	warnings := []string{}
	for _, p := range ticket.ValidateWorkspace(append(slices.Clone(all), inboxed...), reg.Names()) {
		if p.Ref != "" && inInbox[p.ID] {
			warnings = append(warnings, p.ID+": "+strings.TrimSuffix(p.Message, " doesn't exist")+" isn't in this workspace (planned elsewhere)")
			continue
		}
		ps = append(ps, p)
	}
	// A ready ticket whose breakdown was reopened is warned about, not reverted.
	changes, err := state.ReadChanges(root)
	if err != nil {
		return CheckReport{}, nil, err
	}
	for _, t := range all {
		if t.Status != ticket.StatusReady {
			continue
		}
		var gates map[string]string
		if c := changes[t.Change]; c != nil {
			gates = c.Gates
		}
		if s := GateStatus(gates, "breakdown"); s != "approved" {
			warnings = append(warnings, fmt.Sprintf("%s: ready, but breakdown for %s is %q", t.ID, t.Change, s))
		}
	}
	// Requirement, coverage and ADR findings for every change (S-0027).
	m, err := plan.LoadAll(root)
	if err != nil {
		return CheckReport{}, nil, err
	}
	for _, f := range plan.Problems(m) {
		if f.Severity == plan.Error {
			ps = append(ps, ticket.Problem{ID: f.ID, Message: f.Message})
		} else {
			warnings = append(warnings, f.ID+": "+f.Message)
		}
	}
	return CheckReport{Errors: problems(root, ps), Warnings: warnings, Count: len(all) + len(inboxed)}, nil, nil
}

// TicketsStatus lists the ticket ids by draft, ready, published, unfrozen and
// drifted.
func TicketsStatus(root string, _ env.Env) (TicketsStatusReport, []outcome.Warning, error) {
	all, ps, err := LoadTickets(root)
	if err != nil {
		return TicketsStatusReport{}, nil, err
	}
	buckets := map[string][]string{}
	for _, t := range all {
		bucket := t.Status
		if t.Drifted() {
			bucket = "drifted"
		} else if t.Status == ticket.StatusPublished && !t.Frozen() {
			bucket = "unfrozen"
		}
		buckets[bucket] = append(buckets[bucket], t.ID)
	}
	out := TicketsStatusReport{Buckets: []Bucket{}, Unreadable: problems(root, ps)}
	for _, name := range []string{ticket.StatusDraft, ticket.StatusReady, ticket.StatusPublished, "unfrozen", "drifted"} {
		ids := append([]string{}, buckets[name]...)
		sort.Strings(ids)
		out.Buckets = append(out.Buckets, Bucket{Name: name, IDs: ids})
	}
	return out, nil, nil
}

// TicketsList lists every ticket of every plan change and the inbox, sorted by id
// then path. Unreadable files are reported, not fatal.
func TicketsList(root string, _ env.Env) (TicketList, []outcome.Warning, error) {
	changes, err := state.PlanChanges(root)
	if err != nil {
		return TicketList{}, nil, err
	}
	out := TicketList{Tickets: []TicketView{}}
	var bad []ticket.Problem
	for _, c := range changes {
		ts, b, err := ticket.LoadDir(ticketDir(root, c.Name))
		if err != nil {
			return TicketList{}, nil, err
		}
		for _, t := range ts {
			out.Tickets = append(out.Tickets, ticketView(root, t, c.Name, c.Status == core.Closed, false))
		}
		bad = append(bad, b...)
	}
	inboxed, b, err := inbox.List(root)
	if err != nil {
		return TicketList{}, nil, err
	}
	for _, t := range inboxed {
		out.Tickets = append(out.Tickets, ticketView(root, t, "", false, true))
	}
	bad = append(bad, b...)
	sort.SliceStable(out.Tickets, func(i, j int) bool {
		a, b := out.Tickets[i], out.Tickets[j]
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Path < b.Path
	})
	out.Unreadable = problems(root, bad)
	return out, nil, nil
}

func ticketView(root string, t *ticket.Ticket, change string, closed, inboxed bool) TicketView {
	ext := make(map[string]string, len(t.External))
	for k, v := range t.External {
		ext[k] = v
	}
	return TicketView{
		ID: t.ID, Type: t.Type, Title: t.Title, Repo: t.Repo,
		Change: change, ChangeClosed: closed, Inbox: inboxed,
		Path: relTo(root, t.Path), Status: t.Status,
		DependsOn: strs(t.DependsOn), Parent: t.Parent,
		Requirements: strs(t.Requirements), Labels: strs(t.Labels),
		External: ext, Drifted: t.Drifted(), Frozen: t.Frozen(), Body: t.Body,
	}
}

// TicketsOrder lists the tickets in publish order.
func TicketsOrder(root string, _ env.Env) ([]Ordered, []outcome.Warning, error) {
	all, ps, err := LoadTickets(root)
	if err != nil {
		return nil, nil, err
	}
	if len(ps) > 0 {
		return nil, nil, errs.New("UnreadableTicket", fmt.Sprintf("daiku: unreadable ticket: %s", relID(root, ps[0].ID)+": "+ps[0].Message))
	}
	ordered, err := ticket.Order(all)
	if err != nil {
		return nil, nil, errs.New("TicketOrder", fmt.Sprintf("daiku: %v", err))
	}
	out := make([]Ordered, 0, len(ordered))
	for _, t := range ordered {
		out = append(out, Ordered{ID: t.ID, Title: t.Title})
	}
	return out, nil, nil
}
