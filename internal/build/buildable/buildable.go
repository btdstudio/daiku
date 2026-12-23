// Package buildable answers one question for `next` and `build new`: can this
// ticket be built?
package buildable

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/btdstudio/daiku/internal/build/inbox"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/repos"
	core "github.com/btdstudio/daiku/internal/core/state"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/state"
)

// Found is a ticket and the plan change it is in, "" for the inbox.
type Found struct {
	Ticket *ticket.Ticket
	Plan   string
}

// Gather reads every ticket of every plan change and the inbox. Files that
// can't be read as tickets come back as problems.
func Gather(root string) ([]Found, []ticket.Problem, error) {
	changes, err := state.PlanChanges(root)
	if err != nil {
		return nil, nil, err
	}
	var out []Found
	var bad []ticket.Problem
	for _, c := range changes {
		ts, b, err := ticket.LoadDir(filepath.Join(state.ChangeDir(root, c.Name), "tickets"))
		if err != nil {
			return nil, nil, err
		}
		for _, t := range ts {
			out = append(out, Found{Ticket: t, Plan: c.Name})
		}
		bad = append(bad, b...)
	}
	ts, b, err := inbox.List(root)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range ts {
		out = append(out, Found{Ticket: t})
	}
	return out, append(bad, b...), nil
}

// Checker holds what decides whether a ticket can be built.
type Checker struct {
	Changes map[string]*state.State
	Tickets []Found
	Repos   repos.Registry
}

// Refusal is one reason a ticket can't be built.
type Refusal struct {
	Err       *errs.Error
	Forceable bool // `build new --force` gets past it
}

// Refusals is every reason t, in plan change plan, can't be built, the first to
// report first. None means it can. The forceable ones come last, so nobody is
// told to force and then refused for something else.
func (c Checker) Refusals(t *ticket.Ticket, plan string) []Refusal {
	var out []Refusal
	add := func(forceable bool, kind, format string, args ...any) {
		out = append(out, Refusal{errs.New(kind, "daiku: "+fmt.Sprintf(format, args...)), forceable})
	}
	if problems := ticket.ValidateFile(t); len(problems) > 0 {
		add(false, "InvalidTicket", "invalid ticket: %s", problems[0])
	}
	if ticket.IsPlanned(t.ID) && t.Status != ticket.StatusReady && t.Status != ticket.StatusPublished {
		add(false, "NotReady", "%s is %s; only a ready or published planned ticket can be built", t.ID, t.Status)
	}
	if t.Repo == "" {
		add(false, "NoRepo", "%s has no repo; a build needs one", t.ID)
	} else if _, ok := c.Repos.Repos[t.Repo]; !ok {
		add(false, "UnknownRepo", "%s's repo %q isn't registered; run `daiku repo add %s <remote>`", t.ID, t.Repo, t.Repo)
	} else if c.Repos.IsArchived(t.Repo) {
		out = append(out, Refusal{c.Repos.ArchivedError(t.Repo), false})
	}
	if t.Status == ticket.StatusClosed {
		add(true, "TicketClosed", "%s is closed", t.ID)
	}
	if p := c.Changes[plan]; p != nil && p.IsClosed() {
		add(true, "PlanClosed", "%s's plan %s is closed", t.ID, plan)
	}
	var waits []string
	for _, d := range t.DependsOn {
		done, known := c.done(d)
		if done {
			continue
		}
		// depends_on isn't checked for shape: quote anything that isn't an id,
		// so it can't reach the terminal or LOG.md raw.
		name := d
		if !ticket.IDRe.MatchString(d) {
			name = fmt.Sprintf("%q", d)
		}
		if known {
			waits = append(waits, name+" isn't done")
		} else {
			waits = append(waits, name+" isn't in this workspace")
		}
	}
	if len(waits) > 0 {
		add(true, "Blocked", "%s is blocked: %s", t.ID, strings.Join(waits, ", "))
	}
	return out
}

// done reports whether dependency id is done (its build shipped, or a ticket
// with that id is closed) and whether the workspace has it at all.
func (c Checker) done(id string) (done, known bool) {
	if b := c.Changes[id]; b != nil && b.Loop == state.BuildLoop {
		if b.Gates["ship"] == core.Complete {
			return true, true
		}
		known = true
	}
	for _, f := range c.Tickets {
		if f.Ticket.ID != id {
			continue
		}
		if f.Ticket.Status == ticket.StatusClosed {
			return true, true
		}
		known = true
	}
	return false, known
}
