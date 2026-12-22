package estimate

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/history"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/core/ticket"
	planlayout "github.com/btdstudio/daiku/internal/plan/layout"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// Past is the workspace's finished work.
type Past struct {
	Projects []Project     // by plan number, oldest first
	Repos    []RepoHistory // every registered repo, by name
}

// Project is a plan whose tickets have all shipped.
type Project struct {
	Change  string
	Tickets int
	// ActiveDays is the days with any event of the tickets' builds, up to the
	// last ship. It is nil when the log has no ship for them.
	ActiveDays *int
}

// RepoHistory is one repo's past work in numbers.
type RepoHistory struct {
	Repo       string
	Archived   bool
	Shipped    int
	ActiveDays int
	Enough     bool // enough for a range from past work
}

// Projects reads the finished projects and each repo's totals. Days are days in
// loc. It writes nothing.
func Projects(root string, loc *time.Location) (Past, error) {
	if err := checkWorkspace(root); err != nil {
		return Past{}, err
	}
	recorded, err := state.ReadChanges(root)
	if err != nil {
		return Past{}, errs.WrapMsg("EstimateState", err.Error()+"; fix it, then run the command again", err)
	}
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return Past{}, errs.WrapMsg("EstimateRepo", err.Error()+"; fix it, then run the command again", err)
	}
	histories, err := history.LoadAll(root, loc)
	if err != nil {
		return Past{}, err
	}

	var past Past
	events := map[string][]history.Event{} // by build
	for _, h := range histories {
		for _, e := range h.Events {
			events[e.Build] = append(events[e.Build], e)
		}
	}
	plans, err := state.PlanChanges(root)
	if err != nil {
		return Past{}, errs.WrapMsg("EstimateState", err.Error()+"; fix it, then run the command again", err)
	}
	for _, p := range plans {
		if c := recorded[p.Name]; c == nil || c.Loop != state.PlanLoop {
			continue
		}
		ids, err := ticketsToShip(root, p.Name)
		if err != nil {
			return Past{}, err
		}
		if len(ids) == 0 || !allShipped(recorded, ids) {
			continue
		}
		past.Projects = append(past.Projects, Project{Change: p.Name, Tickets: len(ids), ActiveDays: activeDays(events, ids, loc)})
	}

	for _, name := range reg.Names() {
		h := histories[name]
		past.Repos = append(past.Repos, RepoHistory{
			Repo:       name,
			Archived:   reg.IsArchived(name),
			Shipped:    h.Shipped,
			ActiveDays: len(h.Daily),
			Enough:     forecast.Enough(h.Shipped, h.Daily),
		})
	}
	return past, nil
}

// ticketsToShip is the ids of a plan's tickets that have a repo and that no
// other of its tickets supersedes. A ticket that can't be parsed is left out,
// as state.BuildRows leaves it.
func ticketsToShip(root, plan string) ([]string, error) {
	dir := planlayout.SpecsDir + "/" + plan + "/tickets"
	all, _, err := ticket.LoadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return nil, errs.WrapMsg("EstimateUnreadable", fmt.Sprintf("daiku: cannot read %s/: %s; make it and its files readable", dir, text.ShownPathErrorText(err)), err)
	}
	skip := map[string]bool{} // superseded, or already listed
	for _, t := range all {
		if t.Supersedes != "" {
			skip[t.Supersedes] = true
		}
	}
	var ids []string
	for _, t := range all {
		if t.Repo != "" && !skip[t.ID] {
			ids, skip[t.ID] = append(ids, t.ID), true
		}
	}
	return ids, nil
}

// allShipped says whether every id is a build whose ship gate is complete (D24).
func allShipped(recorded map[string]*state.State, ids []string) bool {
	for _, id := range ids {
		if c := recorded[id]; c == nil || c.Loop != state.BuildLoop || c.Gates["ship"] != "complete" {
			return false
		}
	}
	return true
}

// activeDays counts the days in loc with an event of these builds, up to their
// last ship. It is nil when none of them logged one.
func activeDays(events map[string][]history.Event, ids []string, loc *time.Location) *int {
	var last time.Time
	for _, id := range ids {
		for _, e := range events[id] {
			if e.Shipped() && e.At.After(last) {
				last = e.At
			}
		}
	}
	if last.IsZero() {
		return nil
	}
	days := map[string]bool{}
	for _, id := range ids {
		for _, e := range events[id] {
			if !e.At.After(last) {
				days[e.At.In(loc).Format(time.DateOnly)] = true
			}
		}
	}
	n := len(days)
	return &n
}
