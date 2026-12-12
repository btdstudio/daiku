package views

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/btdstudio/daiku/internal/build/lock"
	"github.com/btdstudio/daiku/internal/build/ship"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/repos"
	core "github.com/btdstudio/daiku/internal/core/state"
	"github.com/btdstudio/daiku/internal/plan/source"
	"github.com/btdstudio/daiku/internal/settings"
	"github.com/btdstudio/daiku/internal/state"
)

// Known is a change as `switch` lists it.
type Known struct {
	Name   string            `json:"name"`
	Loop   string            `json:"loop"`
	ID     int               `json:"id"`
	Phase  string            `json:"phase"`
	Status string            `json:"status"`
	Gates  map[string]string `json:"gates"`
	Repos  []string          `json:"repos"`
}

// KnownChanges lists every change, closed ones included.
func KnownChanges(root string, _ env.Env) ([]Known, []outcome.Warning, error) {
	all, err := state.KnownChanges(root)
	if err != nil {
		return nil, nil, err
	}
	out := make([]Known, 0, len(all))
	for _, c := range all {
		out = append(out, Known{Name: c.Name, Loop: c.Loop, ID: c.ID, Phase: c.Phase, Status: c.Status, Gates: strMap(c.Gates), Repos: strs(c.Repos)})
	}
	return out, nil, nil
}

// Listed is changes without the closed ones, unless all.
func Listed(changes []Known, all bool) []Known {
	out := []Known{}
	for _, c := range changes {
		if all || c.Status != core.Closed {
			out = append(out, c)
		}
	}
	return out
}

// SwitchList is what `switch` lists: every change with all, else the open ones.
func SwitchList(root string, e env.Env, all bool) ([]Known, []outcome.Warning, error) {
	changes, warns, err := KnownChanges(root, e)
	if err != nil {
		return nil, nil, err
	}
	return Listed(changes, all), warns, nil
}

// Board is the active change, the vcs setting and the board of open changes (Status.json).
type Board struct {
	VCS          string        `json:"vcs"`
	Active       *ActiveStatus `json:"active"`
	NoChanges    bool          `json:"noChanges"`
	Plans        []Change      `json:"plans"`
	Builds       []RepoBuilds  `json:"builds"`
	ClosedBuilds []string      `json:"closedBuilds"`
	PlanPhases   []string      `json:"planPhases"`
}

// ActiveStatus is the active change as `status` shows it.
type ActiveStatus struct {
	Change     Change     `json:"change"`
	Phases     []string   `json:"phases"`
	Initiative string     `json:"initiative"`
	Code       []CodePath `json:"code"`
	// Ticket is a build's id, title and branch name; nil for a plan.
	Ticket []string `json:"ticket"`
}

// CodePath is a repo and its local path, nil when none is set. It serializes as
// a two-element array.
type CodePath struct {
	Repo string
	Path *string
}

// MarshalJSON writes [repo, path].
func (c CodePath) MarshalJSON() ([]byte, error) { return noEscape([]any{c.Repo, c.Path}) }

// RepoBuilds is one repo's builds on the board.
type RepoBuilds struct {
	Repo   string   `json:"repo"`
	Holder *string  `json:"holder"`
	Builds []Change `json:"builds"`
}

// BuildRow is one ticket of a plan and its build, if there is one.
type BuildRow struct {
	ID      string `json:"id"`
	Repo    string `json:"repo"`
	Phase   string `json:"phase"`
	Status  string `json:"status"`
	Started bool   `json:"started"`
	Closed  bool   `json:"closed"`
}

// Build is the row's build as one cell.
func (b BuildRow) Build() string {
	switch {
	case !b.Started:
		return "not started"
	case b.Closed:
		return "closed"
	case b.Phase == "ship" && b.Status == "complete":
		return b.Phase + " " + b.Status + " (done)"
	}
	return b.Phase + " " + b.Status
}

// PlanStatus is a plan's progress and its builds.
type PlanStatus struct {
	Plan Change     `json:"plan"`
	Rows []BuildRow `json:"rows"`
}

// Status reads the active change and the board.
func Status(root string, e env.Env) (Board, []outcome.Warning, error) {
	loaded, err := settings.LoadSettings(root)
	if err != nil {
		return Board{}, nil, err
	}
	st, err := state.LoadState(root)
	if err != nil {
		return Board{}, nil, err
	}
	changes, err := state.ReadChanges(root)
	if err != nil {
		return Board{}, nil, err
	}
	var warns []outcome.Warning
	var active *ActiveStatus
	if st.Name != "" {
		warns = skippedExplore(root, st)
		a := activeStatus(root, e, st)
		active = &a
	}
	plans := []Change{}
	closed := state.ClosedBuilds(changes)
	byRepo := map[string][]string{}
	var planNames []string
	for name, c := range changes {
		if c == nil || c.IsClosed() {
			continue
		}
		if c.Loop == state.BuildLoop {
			repo := "(no repo)"
			if len(c.Repos) > 0 {
				repo = c.Repos[0]
			}
			byRepo[repo] = append(byRepo[repo], name)
			continue
		}
		planNames = append(planNames, name)
	}
	sort.Strings(planNames)
	for _, name := range planNames {
		plans = append(plans, NewChange(withName(changes[name], name)))
	}
	repoNames := make([]string, 0, len(byRepo))
	for r := range byRepo {
		repoNames = append(repoNames, r)
	}
	sort.Strings(repoNames)
	builds := []RepoBuilds{}
	for _, r := range repoNames {
		ids := byRepo[r]
		sort.Strings(ids)
		rb := RepoBuilds{Repo: r, Builds: []Change{}}
		for _, id := range ids {
			c := withName(changes[id], id)
			if rb.Holder == nil && lock.Holds(c) {
				h := id
				rb.Holder = &h
			}
			rb.Builds = append(rb.Builds, NewChange(c))
		}
		builds = append(builds, rb)
	}
	return Board{
		VCS: loaded.VCS, Active: active, NoChanges: len(changes) == 0,
		Plans: plans, Builds: builds, ClosedBuilds: closed, PlanPhases: state.PlanPhases(),
	}, warns, nil
}

// withName is *c with its name set to name.
func withName(c *state.State, name string) state.State {
	out := *c
	out.Name = name
	return out
}

func activeStatus(root string, e env.Env, st state.State) ActiveStatus {
	var tk *ticketInfo
	if st.Loop == state.BuildLoop {
		if t := state.BuildTicket(root, st); t != nil {
			tk = &ticketInfo{id: t.ID, title: t.Title, change: t.Change, branch: ship.BranchName(t)}
		}
	}
	initiative := st.Name
	if st.Loop == state.BuildLoop {
		switch p := state.PlanOf(root, st); {
		case p != "":
			initiative = p
		case tk != nil && tk.change != "":
			initiative = tk.change + " (not in this workspace)"
		default:
			initiative = "-"
		}
	}
	reg, regErr := repos.Load(root, "daiku")
	code := []CodePath{}
	for _, n := range st.Repos {
		cp := CodePath{Repo: n}
		if regErr == nil {
			if p, err := reg.Resolve(n, e.Dirs); err == nil {
				cp.Path = &p
			}
		}
		code = append(code, cp)
	}
	a := ActiveStatus{
		Change:     NewChange(st),
		Phases:     machinePhases(st.Loop),
		Initiative: initiative,
		Code:       code,
	}
	if tk != nil {
		a.Ticket = []string{tk.id, tk.title, tk.branch}
	}
	return a
}

type ticketInfo struct{ id, title, change, branch string }

func machinePhases(loop string) []string {
	phases := state.MachineFor(loop).Phases
	out := make([]string, 0, len(phases))
	for _, p := range phases {
		out = append(out, p.Name)
	}
	return out
}

// skippedExplore warns when a change's intake is a repo but its explore phase is
// skipped.
func skippedExplore(root string, st state.State) []outcome.Warning {
	var out []outcome.Warning
	for _, src := range st.Sources {
		dir := filepath.Dir(src)
		base := filepath.Base(src)
		id, err := strconv.Atoi(strings.TrimSuffix(base, filepath.Ext(base)))
		if err != nil {
			continue
		}
		s, err := source.ReadSource(root, dir, id)
		if err != nil {
			continue
		}
		if s.Source == source.SOURCE_REPO && st.Gates["explore"] == core.Skipped {
			out = append(out, outcome.Warning{Message: fmt.Sprintf("source #%d is a repo (%s) but the explore phase is skipped", id, s.Title)})
		}
	}
	return out
}

// StatusPlan is a plan change's phase and its tickets' builds. A name that isn't
// a plan change in this workspace is a NotAPlan error.
func StatusPlan(root string, _ env.Env, name string) (PlanStatus, []outcome.Warning, error) {
	changes, err := state.ReadChanges(root)
	if err != nil {
		return PlanStatus{}, nil, err
	}
	ok, err := state.IsPlan(root, name)
	if err != nil {
		return PlanStatus{}, nil, err
	}
	if !ok {
		msg := fmt.Sprintf("daiku: %s isn't a plan change in this workspace", name)
		if c := changes[name]; c != nil && c.Loop == state.BuildLoop {
			msg += " (it's a build — bare daiku status lists it)"
		}
		return PlanStatus{}, nil, errs.New("NotAPlan", msg)
	}
	rows, err := state.BuildRows(root, name)
	if err != nil {
		return PlanStatus{}, nil, err
	}
	out := PlanStatus{Plan: NewChange(withName(changes[name], name)), Rows: []BuildRow{}}
	for _, r := range rows {
		out.Rows = append(out.Rows, BuildRow{ID: r.ID, Repo: r.Repo, Phase: r.Phase, Status: r.Status, Started: r.Started, Closed: r.Closed})
	}
	return out, nil, nil
}
