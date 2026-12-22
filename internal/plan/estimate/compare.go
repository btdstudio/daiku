package estimate

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/history"
	"github.com/btdstudio/daiku/internal/plan"
	"github.com/btdstudio/daiku/internal/plan/idea"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// maxDays is the most --days takes (R4).
const maxDays = 10000

// Comparison puts an estimate's given versions beside what happened. It sits
// beside the versions and changes none of them (S-0073 D1). What couldn't be
// recorded is left out.
type Comparison struct {
	Plan       string            `json:"plan"`
	Compared   string            `json:"compared"`              // YYYY-MM-DD
	Tickets    int               `json:"tickets,omitempty"`     // counted, all of them shipped
	Days       int               `json:"days,omitempty"`        // of work, as the person said
	ActiveDays int               `json:"active_days,omitempty"` // with build activity, added over repos (D8)
	Versions   []ComparedVersion `json:"versions"`              // the given ones
}

// ComparedVersion is what happened against one given version. A first version,
// which has no plan, has no ticket list to differ from.
type ComparedVersion struct {
	Version  int      `json:"version"`
	From     string   `json:"from,omitempty"` // YYYY-MM-DD, as To
	To       string   `json:"to,omitempty"`
	Weekdays int      `json:"weekdays,omitempty"` // elapsed (D6)
	Added    []string `json:"added,omitempty"`    // tickets since the version's list (D4)
	Removed  []string `json:"removed,omitempty"`
}

// Compared is what Compare did.
type Compared struct {
	Estimate Estimate
	Plan     string
}

// Compare compares every given version of estimate id with its plan, and saves
// the result. planName is the plan when the estimate doesn't know it, or "".
// days is the days of work; nil keeps what is saved. Days are days in loc.
// Everything is checked before the record, the one file it writes.
func Compare(root string, id int, planName string, days *int, today string, loc *time.Location) (Compared, error) {
	if days != nil && (*days < 1 || *days > maxDays) {
		return Compared{}, errs.New("EstimateDays", fmt.Sprintf("daiku: --days is %d; give a whole number from 1 to %d", *days, maxDays))
	}
	if loc == nil {
		return Compared{}, errs.New("EstimateDate", "daiku: the time zone is nil; pass the zone that days are counted in")
	}
	e, err := Load(root, id)
	if err != nil {
		return Compared{}, err
	}
	if _, err := time.Parse(time.DateOnly, today); err != nil {
		return Compared{}, errs.New("EstimateDate", fmt.Sprintf("daiku: today's date is %q; pass it as YYYY-MM-DD", today))
	}
	given := givenVersions(e)
	if len(given) == 0 {
		return Compared{}, errs.New("EstimateNotGiven", fmt.Sprintf(
			"daiku: estimate %d has no given version to compare; run `daiku estimate give %d` first", id, id))
	}
	if v, bad := unread(given); bad {
		return Compared{}, errs.New("EstimateInvalid", fmt.Sprintf(
			"daiku: %s/%s: version %d was given and its range can't be read; restore the file", e.Dir, recordFile, v))
	}
	name, err := findPlan(root, e, planName)
	if err != nil {
		return Compared{}, err
	}
	if _, err := planState(root, name); err != nil {
		return Compared{}, err
	}
	tickets, err := planTickets(root, name)
	if err != nil {
		return Compared{}, err
	}
	if len(tickets) == 0 {
		return Compared{}, errs.New("EstimatePlan", fmt.Sprintf(
			"daiku: plan %q has no ticket to count; add one that isn't superseded, a feature or an epic", name))
	}
	changes, err := state.ReadChanges(root)
	if err != nil {
		return Compared{}, errs.WrapMsg("EstimateState", err.Error()+"; fix it, then run the command again", err)
	}
	if open := unshipped(changes, tickets); open != nil {
		return Compared{}, errs.New("EstimateUnshipped", fmt.Sprintf(
			"daiku: plan %q has tickets that haven't shipped: %s; ship them, or supersede one that was finished outside daiku",
			name, strings.Join(open, ", ")))
	}
	events, err := history.Events(root)
	if err != nil {
		return Compared{}, err
	}

	c := Comparison{Plan: name, Compared: today, Tickets: len(tickets)}
	c.Versions, c.ActiveDays = measure(name, given, tickets, events, loc)
	switch {
	case days != nil:
		c.Days = *days
	case e.Comparison != nil:
		c.Days = e.Comparison.Days
	}
	e.Comparison = &c
	if err := save(root, e); err != nil {
		return Compared{}, errs.WrapMsg("EstimateWrite", fmt.Sprintf("daiku: cannot write %s/%s: %s; make it writable",
			e.Dir, recordFile, text.ShownPathErrorText(err)), err)
	}
	return Compared{Estimate: e, Plan: name}, nil
}

// Ready is the ids of the estimates that Compare could compare now without a
// plan being named, and that have no comparison (D17). Whatever can't be read
// leaves its estimates out: the caller has nothing to report.
func Ready(root string) []int {
	all, err := folders(root)
	if err != nil {
		return nil
	}
	var (
		ids     []int
		changes map[string]*state.State
		model   *plan.Model // every ticket, read once
	)
	for i, f := range all {
		if i > 0 && all[i-1].id == f.id || i+1 < len(all) && all[i+1].id == f.id {
			continue // Compare refuses an ambiguous id
		}
		e, err := load(root, f)
		if err != nil || e.Comparison != nil {
			continue
		}
		given := givenVersions(e)
		if _, bad := unread(given); bad || len(given) == 0 {
			continue
		}
		name, err := findPlan(root, e, "")
		if err != nil {
			continue
		}
		if _, err := planState(root, name); err != nil {
			continue
		}
		if model == nil {
			if changes, err = state.ReadChanges(root); err != nil {
				return nil
			}
			if model, err = plan.LoadAll(root); err != nil {
				return nil
			}
		}
		tickets, err := countTickets(root, name, model)
		if err == nil && len(tickets) > 0 && unshipped(changes, tickets) == nil {
			ids = append(ids, e.ID)
		}
	}
	if ids != nil {
		if _, err := history.Events(root); err != nil {
			return nil
		}
	}
	return ids
}

// givenVersions is the versions of e that a reader got.
func givenVersions(e Estimate) []Version {
	return slices.DeleteFunc(slices.Clone(e.Versions), func(v Version) bool { return v.GivenAt == "" })
}

// unread is the first of the given versions whose range can't be read.
func unread(given []Version) (int, bool) {
	for _, v := range given {
		if _, ok := v.Reading(); !ok {
			return v.Version, true
		}
	}
	return 0, false
}

// findPlan is the plan e is compared with: the one already known, which named
// must agree with, else named (D2).
func findPlan(root string, e Estimate, named string) (string, error) {
	known, ideaErr := knownPlan(root, e)
	switch {
	case known != "" && named != "" && named != known:
		return "", errs.New("EstimatePlan", fmt.Sprintf(
			"daiku: --plan %q: estimate %d is for plan %q; leave --plan out", named, e.ID, known))
	case known != "":
		return known, nil
	case named != "":
		return named, nil
	case ideaErr != nil: // D3
		return "", errs.WrapMsg("EstimateIdea", ideaErr.Error()+"; fix it, or pass --plan <change>", ideaErr)
	}
	return "", errs.New("EstimatePlan", fmt.Sprintf(
		"daiku: estimate %d has no plan to compare with; pass --plan <change>", e.ID))
}

// knownPlan is the plan e already points to, or "": its last version's, the one
// it was compared with, or the only one its idea was promoted to (D2). The last
// two count only while they are plan changes, so --plan can replace one that was
// renamed or deleted.
func knownPlan(root string, e Estimate) (string, error) {
	if p := e.Versions[len(e.Versions)-1].Plan; p != "" {
		return p, nil
	}
	if c := e.Comparison; c != nil && c.Plan != "" && isPlan(root, c.Plan) {
		return c.Plan, nil
	}
	if e.Idea == 0 {
		return "", nil
	}
	i, err := idea.Load(root, e.Idea)
	if err != nil {
		return "", err
	}
	if changes := slices.Compact(slices.Sorted(slices.Values(i.Changes))); len(changes) == 1 && isPlan(root, changes[0]) {
		return changes[0], nil
	}
	return "", nil
}

// isPlan is false only for a name that is no plan change. A record that can't be
// read says neither, and is reported when the plan is read.
func isPlan(root, name string) bool {
	_, err := planState(root, name)
	kind, _ := errs.KindOf(err)
	return kind != "EstimatePlan"
}

// unshipped is the ids of the tickets with no build whose ship gate is complete.
// A ticket with no repo can't be built.
func unshipped(recorded map[string]*state.State, tickets []PlanTicket) []string {
	var out []string
	for _, t := range tickets {
		if t.Repo == "" || !allShipped(recorded, []string{t.ID}) {
			out = append(out, t.ID)
		}
	}
	return out
}

// measure is each given version against what happened, and the active days.
// events are in time order. No time is recorded unless every ticket's build has
// its created and ship lines, because a cut-off log gives short times (D5).
func measure(planName string, given []Version, tickets []PlanTicket, events []history.Event, loc *time.Location) ([]ComparedVersion, int) {
	logs := map[string][]history.Event{} // by change
	for _, e := range events {
		logs[e.Build] = append(logs[e.Build], e)
	}
	created := func(name string) (time.Time, bool) { // the earliest
		if i := slices.IndexFunc(logs[name], history.Event.Created); i >= 0 {
			return logs[name][i].At, true
		}
		return time.Time{}, false
	}

	var started, ended time.Time // the builds'
	complete := true
	repos := map[string][]string{} // ticket ids
	for i, t := range tickets {
		repos[t.Repo] = append(repos[t.Repo], t.ID)
		at, ok := created(t.ID)
		if i == 0 || at.Before(started) {
			started = at
		}
		shipped := false
		for _, e := range logs[t.ID] {
			if e.Shipped() {
				shipped = true
				if e.At.After(ended) {
					ended = e.At
				}
			}
		}
		complete = complete && ok && shipped
	}

	var out []ComparedVersion
	for _, v := range given {
		c := ComparedVersion{Version: v.Version}
		start, ok := started, complete
		if v.Plan == "" {
			start, ok = created(planName)
			ok = ok && complete
		} else {
			d := diffTickets(v.Tickets, tickets)
			c.Added, c.Removed = d.Added, d.Removed
		}
		if ok && !start.After(ended) {
			from, to := dateIn(start, loc), dateIn(ended, loc)
			c.From, c.To, c.Weekdays = from.Format(time.DateOnly), to.Format(time.DateOnly), weekdays(from, to)
		}
		out = append(out, c)
	}

	active := 0
	if complete {
		for _, ids := range repos {
			if n := activeDays(logs, ids, loc); n != nil {
				active += *n
			}
		}
	}
	return out, active
}

// dateIn is at's date in loc, as weekdays counts it.
func dateIn(at time.Time, loc *time.Location) time.Time {
	y, m, d := at.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
