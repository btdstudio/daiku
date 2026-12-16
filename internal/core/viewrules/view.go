package viewrules

import (
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/next"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/views"
)

// View is everything a client draws the Build and Plan tabs and the nudge from.
type View struct {
	Build BuildView `json:"build"`
	Plan  PlanView  `json:"plan"`
	Next  NextView  `json:"next"`
}

// BuildView is the Build tab: the tickets placed in columns.
type BuildView struct {
	ListOrder   []string        `json:"listOrder"`
	BoardOrder  []string        `json:"boardOrder"`
	Columns     Columns         `json:"columns"`
	ColumnKinds ColumnKinds     `json:"columnKinds"`
	Unreadable  []views.Problem `json:"unreadable"`
}

// Columns has all five columns, always present, in board order (a struct, so the
// key order is stable). A column with no tickets is an empty array.
type Columns struct {
	Draft   []Row `json:"draft"`
	Ready   []Row `json:"ready"`
	InBuild []Row `json:"inBuild"`
	Done    []Row `json:"done"`
	Closed  []Row `json:"closed"`
}

// KindIcon is a status kind and its icon name.
type KindIcon struct {
	Kind string `json:"kind"`
	Icon string `json:"icon"`
}

// ColumnKinds is each column's kind and icon, in board order, so a header needs
// no rule of its own, even for an empty column.
type ColumnKinds struct {
	Draft   KindIcon `json:"draft"`
	Ready   KindIcon `json:"ready"`
	InBuild KindIcon `json:"inBuild"`
	Done    KindIcon `json:"done"`
	Closed  KindIcon `json:"closed"`
}

// Row is one placed ticket, with what a row or card draws. Phase, Gate, GateKind
// and BuildRepo are present only when the ticket has an open build.
type Row struct {
	Ticket       string   `json:"ticket"`
	ID           string   `json:"id"`
	Column       string   `json:"column"`
	Kind         string   `json:"kind"`
	Icon         string   `json:"icon"`
	HoldsLock    bool     `json:"holdsLock"`
	Title        string   `json:"title"`
	Type         string   `json:"type"`
	Repo         string   `json:"repo"`
	Change       string   `json:"change"`
	ChangeClosed bool     `json:"changeClosed"`
	DependsOn    []string `json:"dependsOn"`
	Drifted      bool     `json:"drifted"`
	Published    bool     `json:"published"`
	Frozen       bool     `json:"frozen"`
	Phase        string   `json:"phase,omitempty"`
	Gate         string   `json:"gate,omitempty"`
	GateKind     string   `json:"gateKind,omitempty"`
	BuildRepo    string   `json:"buildRepo,omitempty"`
}

// PlanView is the Plan tab.
type PlanView struct {
	Plans  []PlanRow `json:"plans"`
	Ideas  []IdeaRow `json:"ideas"`
	Adrs   []AdrRow  `json:"adrs"`
	Phases []string  `json:"phases"`
}

// PlanRow is an open plan at its current phase. Column equals Phase.
type PlanRow struct {
	Name     string `json:"name"`
	Phase    string `json:"phase"`
	Gate     string `json:"gate"`
	GateKind string `json:"gateKind"`
	Icon     string `json:"icon"`
	Column   string `json:"column"`
}

// IdeaRow is one idea; Path is its summary file.
type IdeaRow struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Path   string `json:"path"`
	Status string `json:"status"`
}

// AdrRow is one ADR.
type AdrRow struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Path   string `json:"path"`
	Status string `json:"status"`
}

// NextView is the marks and the nudge. Ticket is the path of the marked ticket
// row, Plan the marked plan's name; each is omitted when none.
type NextView struct {
	Ticket string `json:"ticket,omitempty"`
	Plan   string `json:"plan,omitempty"`
	Nudge  Nudge  `json:"nudge"`
}

// Nudge is the status-bar text in both forms, the first item's stamp and where a
// click goes.
type Nudge struct {
	Long   string  `json:"long"`
	Short  string  `json:"short"`
	Since  *string `json:"since,omitempty"`
	Target *Target `json:"target,omitempty"`
}

// Target is where a nudge click goes: a ticket by path, or a plan by name and
// phase.
type Target struct {
	Kind  string `json:"kind"`
	Path  string `json:"path,omitempty"`
	Name  string `json:"name,omitempty"`
	Phase string `json:"phase,omitempty"`
}

// Compute reads the workspace at root and applies every rule. A status, tickets
// or next error fails it, in that order. An ideas or ADRs error is a warning and
// that list is empty. It reads the clock once, as e.Now().
func Compute(root string, e env.Env) (View, []outcome.Warning, error) {
	board, warns, err := views.Status(root, e)
	if err != nil {
		return View{}, nil, err
	}
	tickets, w, err := views.TicketsList(root, e)
	if err != nil {
		return View{}, nil, err
	}
	warns = append(warns, w...)
	items, w, err := next.Next(root, e)
	if err != nil {
		return View{}, nil, err
	}
	warns = append(warns, w...)
	ideas, w, err := views.IdeaList(root, e)
	if err != nil {
		warns = append(warns, outcome.Warning{Message: err.Error()})
		ideas = nil
	} else {
		warns = append(warns, w...)
	}
	adrs, w, err := views.AdrList(root, e)
	if err != nil {
		warns = append(warns, outcome.Warning{Message: err.Error()})
		adrs = nil
	} else {
		warns = append(warns, w...)
	}
	now := e.Now()

	b := Place(tickets, board)
	ticket, plan := Marks(items.Items, b.Columns.All())
	return View{
		Build: b,
		Plan:  Plans(board, ideas, adrs),
		Next:  NextView{Ticket: ticket, Plan: plan, Nudge: NudgeFor(items.Items, tickets.Tickets, now)},
	}, warns, nil
}
