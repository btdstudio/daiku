// Package history reads one repo's build history from LOG.md and STATE.json. It
// writes nothing and reads no clock: the caller passes the time zone.
package history

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// Event is one LOG.md line about a build.
type Event struct {
	At    time.Time // UTC
	Build string
	Text  string // after "<build>: "
}

// History is one repo's past work.
type History struct {
	Events  []Event // in time order
	Shipped int     // builds that shipped, each once
	Daily   []int   // builds shipped on each active day, in date order
}

const shipped = "ship → complete"

// Load reads one repo's build history. Days are days in loc.
func Load(root, repo string, loc *time.Location) (History, error) {
	if loc == nil {
		return History{}, errs.New("History", "daiku: time zone is nil; pass the zone that days are counted in")
	}
	changes, err := state.ReadChanges(root)
	if err != nil {
		return History{}, err
	}
	// Log lines don't name a repo, so a build with none or several is left out.
	repos := map[string]string{}
	for name, c := range changes {
		if c.Loop == state.BuildLoop && len(c.Repos) == 1 {
			repos[name] = c.Repos[0]
		}
	}
	path := state.LogPath(root)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return History{}, nil
	}
	if err != nil {
		return History{}, errs.WrapMsg("Io", fmt.Sprintf("daiku: cannot read the log: %s; make LOG.md a readable file", text.ShownPathErrorText(err)), err)
	}
	return build(string(data), repos, repo, loc), nil
}

// build is the history of repo in the log's text. repos maps a build to its repo.
// Lines it doesn't recognise are skipped.
func build(log string, repos map[string]string, repo string, loc *time.Location) History {
	var h History
	for _, line := range strings.Split(log, "\n") {
		if e, ok := parse(strings.TrimSuffix(line, "\r")); ok {
			if r, known := repos[e.Build]; known && r == repo {
				h.Events = append(h.Events, e)
			}
		}
	}
	// Stable, so equal times keep file order.
	sort.SliceStable(h.Events, func(i, j int) bool { return h.Events[i].At.Before(h.Events[j].At) })

	ships := map[string]int{} // by day; an active day with no ship holds 0
	done := map[string]bool{}
	for _, e := range h.Events {
		day := e.At.In(loc).Format("2006-01-02")
		n := 0
		if !done[e.Build] && (e.Text == shipped || strings.HasPrefix(e.Text, shipped+" (")) {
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
