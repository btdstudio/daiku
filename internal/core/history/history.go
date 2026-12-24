// Package history reads each repo's build history from LOG.md and STATE.json. It
// writes nothing and reads no clock: the caller passes the time zone.
package history

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	coreworkspace "github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// Event is one LOG.md line about a build or a plan.
type Event struct {
	At    time.Time // UTC
	Build string    // the change the line names: a build, or a plan
	Text  string    // after "<build>: "
}

// History is one repo's past work.
type History struct {
	Events  []Event // in time order
	Shipped int     // builds that shipped, each once
	Daily   []int   // builds shipped on each active day, in date order
}

const shipped = "ship → complete"

// Shipped says whether e is the line a build's ship gate logs on completing.
func (e Event) Shipped() bool {
	return e.Text == shipped || strings.HasPrefix(e.Text, shipped+" (")
}

// Created says whether e is the line a new change logs.
func (e Event) Created() bool { return e.Text == "created" }

// Events reads every LOG.md line that parses, plans' included, in time order.
// Equal times keep file order. No log is no events.
func Events(root string) ([]Event, error) {
	data, err := coreworkspace.ReadFile(state.LogPath(root))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errs.WrapMsg("Io", fmt.Sprintf("daiku: cannot read the log: %s; make LOG.md a readable file", text.ShownPathErrorText(err)), err)
	}
	events := []Event{} // not nil: there is a log
	for _, line := range strings.Split(string(data), "\n") {
		if e, ok := parse(strings.TrimSuffix(line, "\r")); ok {
			events = append(events, e)
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })
	return events, nil
}

// Load reads one repo's build history. Days are days in loc.
func Load(root, repo string, loc *time.Location) (History, error) {
	all, err := LoadAll(root, loc)
	return all[repo], err
}

// LoadAll reads every repo's build history from one read of the log, keyed by
// repo. A repo with no log lines about its builds has no entry. Days are days in
// loc.
func LoadAll(root string, loc *time.Location) (map[string]History, error) {
	if loc == nil {
		return nil, errs.New("History", "daiku: time zone is nil; pass the zone that days are counted in")
	}
	changes, err := state.ReadChanges(root)
	if err != nil {
		return nil, err
	}
	// Log lines don't name a repo, so a build with none or several is left out.
	repos := map[string]string{}
	for name, c := range changes {
		if c.Loop == state.BuildLoop && len(c.Repos) == 1 {
			repos[name] = c.Repos[0]
		}
	}
	log, err := Events(root)
	if err != nil || log == nil {
		return nil, err
	}
	events := map[string][]Event{} // by repo, in time order
	for _, e := range log {
		if repo, known := repos[e.Build]; known {
			events[repo] = append(events[repo], e)
		}
	}
	all := map[string]History{}
	for repo, e := range events {
		all[repo] = build(e, loc)
	}
	return all, nil
}

// build is the history that one repo's events, in time order, add up to.
func build(events []Event, loc *time.Location) History {
	h := History{Events: events}

	ships := map[string]int{} // by day; an active day with no ship holds 0
	done := map[string]bool{}
	for _, e := range h.Events {
		day := e.At.In(loc).Format("2006-01-02")
		n := 0
		if !done[e.Build] && e.Shipped() {
			done[e.Build] = true
			n = 1
		}
		ships[day] += n
	}
	h.Shipped = len(done)

	days := make([]string, 0, len(ships))
	for day := range ships {
		days = append(days, day)
	}
	sort.Strings(days)
	for _, day := range days {
		h.Daily = append(h.Daily, ships[day])
	}
	return h
}

// parse reads "- <UTC time> <build>: <text>".
func parse(line string) (Event, bool) {
	rest, ok := strings.CutPrefix(line, "- ")
	if !ok {
		return Event{}, false
	}
	stamp, rest, ok := strings.Cut(rest, " ")
	if !ok || !strings.HasSuffix(stamp, "Z") {
		return Event{}, false
	}
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return Event{}, false
	}
	name, what, ok := strings.Cut(rest, ": ")
	if !ok {
		return Event{}, false
	}
	return Event{At: at.UTC(), Build: name, Text: what}, true
}
