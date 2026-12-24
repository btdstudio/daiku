package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/btdstudio/daiku/internal/build/buildable"
	"github.com/btdstudio/daiku/internal/build/inbox"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/core/ticket"
	coreworkspace "github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/state"
)

// runBuild handles `daiku build`: only `new` so far.
func runBuild(root string, args []string) int {
	if len(args) == 0 || args[0] != "new" {
		fmt.Fprint(Stderr, usageText("build"))
		return 1
	}
	if err := buildNew(root, args[1:]); err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	return 0
}

// buildNew creates a build change for one ticket (design D3): it finds the
// ticket where it lives, checks it can be built, creates the build room the
// first time, and seeds the change named by the ticket's id in its repo. The
// ticket is never copied. --force gets past a closed or blocked ticket, or a
// closed plan, and logs each one.
func buildNew(root string, args []string) error {
	force := false
	var ids []string
	for _, a := range args {
		if a == "--force" {
			force = true
		} else {
			ids = append(ids, a)
		}
	}
	if len(ids) != 1 || strings.HasPrefix(ids[0], "-") {
		return errors.New(usageLine("build", "new"))
	}
	id := inbox.NormalizeID(ids[0])
	if !ticket.IDRe.MatchString(id) {
		return fmt.Errorf("daiku: %q isn't a ticket id", ids[0])
	}
	changes, err := state.ReadChanges(root)
	if err != nil {
		return err
	}
	if changes[id] != nil {
		return fmt.Errorf("daiku: %s is already a change; run `daiku switch %s`", id, id)
	}
	t, rel, plan, err := findBuildTicket(root, id)
	if err != nil {
		return err
	}
	notes, err := checkBuildable(root, t, plan, changes, force)
	if err != nil {
		return err
	}
	// Refuse unsafe state files, and a plan overview that can't be written
	// safely, before the room or the change folder is written.
	if err := state.CheckStateFiles(root); err != nil {
		return err
	}
	if err := state.CheckOverview(root, state.State{Name: id, Loop: state.BuildLoop, Sources: []string{rel}}); err != nil {
		return err
	}
	room, err := addRoom(root, icm.BuildRoom)
	if err != nil {
		return err
	}
	printRoom(room)
	if _, err := state.SeedBuildWith(root, id, t.Repo, rel, state.With{Files: room.Files, Notes: notes}); err != nil {
		return err
	}
	fmt.Fprintf(Stdout, "created build %s for %s (%s)\n", id, t.Repo, rel)
	warnAgentsLeft(room)
	return nil
}

// findBuildTicket finds ticket id in a plan change's tickets/ folder, then in the
// inbox. It returns the ticket, its path relative to root and its plan change's
// name, "" for the inbox. An id found in both places, or a planned id in the
// inbox, is an error.
func findBuildTicket(root, id string) (*ticket.Ticket, string, string, error) {
	var found []string
	var plan string // of the last found; "" once that is the inbox
	plans, err := state.PlanChanges(root)
	if err != nil {
		return nil, "", "", err
	}
	for _, c := range plans {
		if p := filepath.Join(ticketDir(root, c.Name), id+".md"); isFile(p) {
			found = append(found, p)
			plan = c.Name
		}
	}
	if p := inbox.Path(root, id); isFile(p) {
		if ticket.IsPlanned(id) {
			return nil, "", "", fmt.Errorf("daiku: %s is a planned ticket in the inbox; planned tickets live under plan/specs/", id)
		}
		found = append(found, p)
		plan = ""
	}
	switch len(found) {
	case 0:
		return nil, "", "", fmt.Errorf("daiku: no ticket %s in plan/specs/*/tickets/ or build/tickets/", id)
	case 1:
	default:
		var rels []string
		for _, p := range found {
			rels = append(rels, relTo(root, p))
		}
		return nil, "", "", fmt.Errorf("daiku: ticket %s is in more than one place: %s", id, strings.Join(rels, ", "))
	}
	data, err := coreworkspace.ReadFile(found[0])
	if err != nil {
		return nil, "", "", err
	}
	rel := relTo(root, found[0])
	t, err := ticket.Parse(data)
	if err != nil {
		return nil, "", "", fmt.Errorf("daiku: %s: %v", rel, err)
	}
	t.Path = found[0]
	if t.ID != id {
		return nil, "", "", fmt.Errorf("daiku: %s holds ticket %q, not %s", rel, t.ID, id)
	}
	return t, rel, plan, nil
}

// checkBuildable refuses a ticket that can't be built, by the rule `next` uses.
// With force, it warns about each reason force gets past and returns their log
// notes.
func checkBuildable(root string, t *ticket.Ticket, plan string, changes map[string]*state.State, force bool) ([]string, error) {
	all, _, err := buildable.Gather(root)
	if err != nil {
		return nil, err
	}
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return nil, err
	}
	var notes []string
	for _, r := range (buildable.Checker{Changes: changes, Tickets: all, Repos: reg}).Refusals(t, plan) {
		if !r.Forceable {
			return nil, r.Err
		}
		if !force {
			return nil, fmt.Errorf("%w (pass --force to override)", r.Err)
		}
		fmt.Fprintf(Stderr, "warning: %s\n", r.Err)
		notes = append(notes, "override: "+r.Err.Error())
	}
	return notes, nil
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// relTo is p relative to root, slash-separated.
func relTo(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}
