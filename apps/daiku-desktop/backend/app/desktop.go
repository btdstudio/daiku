package app

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/settings"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/sidecar"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/terminal"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/watchers"
)

// Runner runs `daiku <args>` in root and returns the one envelope it prints.
// *sidecar.Sidecar is the real one.
type Runner interface {
	Run(root string, args []string) json.RawMessage
}

// Store is the view state and the open-root allowlist the service needs.
// *viewstate.Store is the real one.
type Store interface {
	Allows(root string) bool
	Allow(root string)
	LoadReply() viewstate.LoadReply
	ProbeOne(root string) (viewstate.WorkspaceRef, error)
	Save(state viewstate.ViewState)
}

// Desktop is the Wails service the page calls. Wails binds every exported
// method, so only the page's methods are exported.
type Desktop struct {
	runner Runner
	store  Store

	terms *terminal.Registry
	// streams maps a stream id to its connection (D12). Its mutex is never
	// held across a call into terms.
	streamMu   sync.Mutex
	streams    map[uint32]terminal.Sink
	streamNext uint32
	// spawn and emit are seams for tests.
	spawn func(root string, cols, rows uint16, onExit func(*int)) (*terminal.Session, error)
	emit  func(name string, data ...any) bool
	// shell is the native helpers (D11). Nil until SetShell.
	shell Shell
	// settingsDir and themes come from SetConfig. settingsWatch is set by
	// WatchSettings. watchers is the workspace watcher set (a seam for tests).
	settingsDir   string
	themes        []string
	settingsWatch *settings.Watcher
	watchers      watchSet
}

// watchSet is the part of *watchers.Registry the service uses.
type watchSet interface {
	Sync(roots []string)
	StopAll()
}

// NewDesktop returns the service over a runner and a store. A nil store
// refuses every read.
func NewDesktop(r Runner, s Store) *Desktop {
	d := &Desktop{
		runner:  r,
		store:   s,
		terms:   terminal.NewRegistry(),
		streams: map[uint32]terminal.Sink{},
		spawn:   loginSpawn,
	}
	d.watchers = watchers.New(d.workspaceChanged)
	return d
}

// read refuses a root that isn't open, else runs
// `daiku <words> --json --escape <tail>` in it. Page strings go in tail as
// single elements. A panic becomes an Internal envelope.
func (d *Desktop) read(root string, words, tail []string) (out json.RawMessage) {
	defer func() {
		if r := recover(); r != nil {
			out = sidecar.Internal(fmt.Sprint(r))
		}
	}()
	if d.store == nil || !d.store.Allows(root) {
		return sidecar.NotOpen(root)
	}
	args := make([]string, 0, len(words)+2+len(tail))
	args = append(args, words...)
	args = append(args, "--json", "--escape")
	args = append(args, tail...)
	return d.runner.Run(root, args)
}

// Status is `daiku status` for the workspace at root.
func (d *Desktop) Status(root string) json.RawMessage {
	return d.read(root, []string{"status"}, nil)
}

// TicketsList is `daiku tickets list`: every ticket with its fields.
func (d *Desktop) TicketsList(root string) json.RawMessage {
	return d.read(root, []string{"tickets", "list"}, nil)
}

// Next is `daiku next`: what is waiting on the person, first to last.
func (d *Desktop) Next(root string) json.RawMessage {
	return d.read(root, []string{"next"}, nil)
}

// View is `daiku view`: the Build and Plan views and the nudge.
func (d *Desktop) View(root string) json.RawMessage {
	return d.read(root, []string{"view"}, nil)
}

// Artifacts is `daiku artifacts <change>`: a change's existing files by phase.
func (d *Desktop) Artifacts(root, change string) json.RawMessage {
	return d.read(root, []string{"artifacts"}, []string{change})
}

// ReadText is `daiku read <rel>`: a workspace file's text, or a TooLarge
// failure over the CLI's cap.
func (d *Desktop) ReadText(root, rel string) json.RawMessage {
	return d.read(root, []string{"read"}, []string{rel})
}

// IdeaList is `daiku idea list`: the ideas, with their bodies.
func (d *Desktop) IdeaList(root string) json.RawMessage {
	return d.read(root, []string{"idea", "list"}, nil)
}

// AdrList is `daiku adr list`: the ADRs, with their raw text.
func (d *Desktop) AdrList(root string) json.RawMessage {
	return d.read(root, []string{"adr", "list"}, nil)
}

// ReadArtifact is `daiku read --change <change> <path>`: a file `artifacts`
// lists for change, named by its escaped path.
func (d *Desktop) ReadArtifact(root, change, path string) json.RawMessage {
	return d.read(root, []string{"read"}, []string{"--change", change, path})
}

// ReadTicket is `daiku read --ticket <path>`: a ticket `tickets list` shows,
// named by its escaped path.
func (d *Desktop) ReadTicket(root, path string) json.RawMessage {
	return d.read(root, []string{"read"}, []string{"--ticket", path})
}

// ViewStateLoad is the saved view state with a ref for each workspace root in
// it. These are plain values, not the envelope.
func (d *Desktop) ViewStateLoad() viewstate.LoadReply {
	if d.store == nil {
		return viewstate.LoadReply{State: viewstate.Default(), Refs: []viewstate.WorkspaceRef{}}
	}
	return d.store.LoadReply()
}

// ViewStateSave replaces the saved view state (the window size stays the
// store's) and writes it.
func (d *Desktop) ViewStateSave(state viewstate.ViewState) {
	if d.store != nil {
		d.store.Save(state)
	}
}

// ProbeWorkspace says whether the folder at root is a daiku workspace. It
// checks for `.daiku/settings.json` only. A workspace is allowed for reads
// from then on. A probe that misses its deadline is an error, "still checking".
func (d *Desktop) ProbeWorkspace(root string) (viewstate.WorkspaceRef, error) {
	if d.store == nil {
		return viewstate.Probe(root), nil
	}
	ref, err := d.store.ProbeOne(root)
	if err != nil {
		return viewstate.WorkspaceRef{}, err
	}
	if ref.IsWorkspace {
		d.store.Allow(ref.Root)
	}
	return ref, nil
}
