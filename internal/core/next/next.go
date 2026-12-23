// Package next says what is waiting on the person: gates to approve, phases to
// start and tickets ready to build, in the order to show them. It writes nothing
// and reads no clock.
package next

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/btdstudio/daiku/internal/build/buildable"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/repos"
	core "github.com/btdstudio/daiku/internal/core/state"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/state"
)

type kind int

const (
	approve kind = iota
	start
)

// firstOpen is the first phase of an open change that needs the person, if any:
// an await-approval gate to approve, or a phase that hasn't started. A draft or
// in-progress phase, any other status, or running off the end gives ok false.
func firstOpen(c state.State) (k kind, phase string, ok bool) {
	for _, p := range state.MachineFor(c.Loop).Phases {
		switch c.Gates[p.Name] {
		case core.Approved, core.Skipped, core.Complete:
			continue
		case core.AwaitApproval:
			return approve, p.Name, true
		case "":
			return start, p.Name, true
		default:
			return 0, "", false
		}
	}
	return 0, "", false
}

// sinceLess orders stamps: present before absent, then ascending by bytes.
func sinceLess(a, b *string) bool {
	switch {
	case a != nil && b != nil:
		return *a < *b
	case a != nil:
		return true
	}
	return false
}

func stamp(c *state.State) *string {
	if c == nil || c.UpdatedAt == "" {
		return nil
	}
	s := c.UpdatedAt
	return &s
}

// buildSince is the latest updatedAt among the dependencies' builds, else the
// plan's, else nil.
func buildSince(g buildable.Found, changes map[string]*state.State) *string {
	var best *string
	for _, d := range g.Ticket.DependsOn {
		if s := stamp(changes[d]); s != nil && (best == nil || *s > *best) {
			best = s
		}
	}
	if best != nil {
		return best
	}
	return stamp(changes[g.Plan])
}

// Next lists what is waiting on the person. It fails only on an IO or state
// error; a bad ticket file or registry is a warning.
func Next(root string, _ env.Env) (views.NextList, []outcome.Warning, error) {
	changes, err := state.ReadChanges(root)
	if err != nil {
		return views.NextList{}, nil, err
	}
	activeName, err := state.ReadActive(root)
	if err != nil {
		return views.NextList{}, nil, err
	}
	if c := changes[activeName]; c == nil || c.IsClosed() {
		activeName = ""
	}
	names := make([]string, 0, len(changes))
	for n := range changes {
		names = append(names, n)
	}
	sort.Strings(names)

	type stamped struct {
		since *string
		item  views.NextItem
	}
	var current []views.NextItem
	var approves, starts []stamped
	for _, n := range names {
		c := changes[n]
		if c.IsClosed() {
			continue
		}
		k, phase, ok := firstOpen(*c)
		if !ok {
			continue
		}
		since := stamp(c)
		isActive := activeName == n
		item := views.NextItem{Kind: "start", Change: n, Loop: c.Loop, Phase: phase, Active: isActive, Since: since}
		if k == approve {
			item.Kind = "approve"
		}
		switch {
		case isActive:
			current = append(current, item)
		case k == approve:
			approves = append(approves, stamped{since, item})
		default:
			starts = append(starts, stamped{since, item})
		}
	}
	sort.SliceStable(approves, func(i, j int) bool { return sinceLess(approves[i].since, approves[j].since) })
	sort.SliceStable(starts, func(i, j int) bool { return sinceLess(starts[i].since, starts[j].since) })

	all, bad, err := buildable.Gather(root)
	if err != nil {
		return views.NextList{}, nil, err
	}
	var warns []outcome.Warning
	for _, p := range bad {
		warns = append(warns, outcome.Warning{Message: views.RelID(root, p.ID) + ": " + p.Message})
	}

	var builds []views.NextItem
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		warns = append(warns, outcome.Warning{Message: fmt.Sprintf("repos: %v; no tickets offered to build", err)})
	} else {
		check := buildable.Checker{Changes: changes, Tickets: all, Repos: reg}
		counts := map[string]int{}
		for _, g := range all {
			counts[g.Ticket.ID]++
		}
		var kept []buildable.Found
		for _, g := range all {
			t := g.Ticket
			if counts[t.ID] != 1 ||
				// `build new` finds a ticket by its file name.
				!strings.HasSuffix(filepath.ToSlash(t.Path), "/"+t.ID+".md") ||
				(g.Plan == "" && ticket.IsPlanned(t.ID)) ||
				changes[t.ID] != nil ||
				len(check.Refusals(t, g.Plan)) > 0 {
				continue
			}
			kept = append(kept, g)
		}
		ts := make([]*ticket.Ticket, len(kept))
		for i, g := range kept {
			ts[i] = g.Ticket
		}
		order := make([]int, len(kept))
		if ordered, err := ticket.Order(ts); err != nil {
			warns = append(warns, outcome.Warning{Message: fmt.Sprintf("tickets: %v; showing tickets to build by id", err)})
			for i := range order {
				order[i] = i
			}
			sort.SliceStable(order, func(a, b int) bool { return ts[order[a]].ID < ts[order[b]].ID })
		} else {
			idx := map[*ticket.Ticket]int{}
			for i, t := range ts {
				idx[t] = i
			}
			for i, t := range ordered {
				order[i] = idx[t]
			}
		}
		for _, i := range order {
			g := kept[i]
			builds = append(builds, views.NextItem{
				Kind: "build", Ticket: g.Ticket.ID, Title: g.Ticket.Title, Repo: g.Ticket.Repo,
				Change: g.Plan, Since: buildSince(g, changes),
			})
		}
	}

	items := []views.NextItem{}
	items = append(items, current...)
	for _, s := range approves {
		items = append(items, s.item)
	}
	for _, s := range starts {
		items = append(items, s.item)
	}
	items = append(items, builds...)
	return views.NextList{Items: items}, warns, nil
}
