package cli

import (
	"fmt"

	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/state"
)

// newRoom is a room a command added, and what of it goes in the command's commit.
type newRoom struct {
	Name    string
	Created bool
	// Files are the files to commit.
	Files []string
	// AgentsLeft reports that AGENTS.md was written but stays out of the commit,
	// because it already had uncommitted changes.
	AgentsLeft bool
}

// addRoom adds room if the workspace doesn't have it. It looks at AGENTS.md
// before writing to it, so a person's uncommitted edits are never committed.
// On an error the result reports no room.
func addRoom(root, room string) (newRoom, error) {
	edited := false
	if !icm.HasRoom(root, room) {
		var err error
		if edited, err = state.Uncommitted(root, icm.AgentsFile); err != nil {
			return newRoom{}, err
		}
	}
	// Called for a room that's there too: it refuses a symlinked one.
	r, err := icm.EnsureRoom(root, room)
	if err != nil {
		return newRoom{}, err
	}
	out := newRoom{Name: room, Created: r.Created, Files: r.Files}
	if r.Agents {
		if edited {
			out.AgentsLeft = true
		} else {
			out.Files = append(out.Files, icm.AgentsFile)
		}
	}
	return out, nil
}

// printRoom reports a room this command created, even when a later step failed.
func printRoom(r newRoom) {
	if r.Created {
		fmt.Fprintf(Stdout, "created room %s/\n", r.Name)
	}
}

// warnAgentsLeft says that AGENTS.md was left out of the commit just made.
func warnAgentsLeft(r newRoom) {
	if r.AgentsLeft {
		fmt.Fprintf(Stderr, "warning: %s already had uncommitted changes, so its new %s/ sections were not committed; commit it when you're ready\n", icm.AgentsFile, r.Name)
	}
}
