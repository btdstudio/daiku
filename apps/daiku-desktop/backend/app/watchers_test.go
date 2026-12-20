package app

import (
	"reflect"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/watchers"
)

// fakeWatchSet records what the service asks of the watcher set.
type fakeWatchSet struct {
	syncs   [][]string
	stopped int
}

func (f *fakeWatchSet) Sync(roots []string) { f.syncs = append(f.syncs, roots) }
func (f *fakeWatchSet) StopAll()            { f.stopped++ }

func TestNewDesktopUsesTheRealRegistry(t *testing.T) {
	if _, ok := NewDesktop(nil, nil).watchers.(*watchers.Registry); !ok {
		t.Errorf("watchers is %T", NewDesktop(nil, nil).watchers)
	}
}

func TestSyncWatchersSkipsAnUnopenedRoot(t *testing.T) {
	s := viewstate.Isolated()
	s.Allow("/open")
	d := NewDesktop(nil, s)
	f := &fakeWatchSet{}
	d.watchers = f
	d.SyncWatchers([]string{"/open", "/closed"})
	d.SyncWatchers([]string{"/closed"}) // /open lost its status: it is not wanted
	want := [][]string{{"/open"}, {}}
	if !reflect.DeepEqual(f.syncs, want) {
		t.Errorf("syncs %v, want %v", f.syncs, want)
	}
}

func TestSyncWatchersWithNoStoreWatchesNothing(t *testing.T) {
	d := NewDesktop(nil, nil)
	f := &fakeWatchSet{}
	d.watchers = f
	d.SyncWatchers([]string{"/r"})
	if !reflect.DeepEqual(f.syncs, [][]string{{}}) {
		t.Errorf("syncs %v", f.syncs)
	}
}

func TestStopWatchersStopsAll(t *testing.T) {
	d := NewDesktop(nil, nil)
	f := &fakeWatchSet{}
	d.watchers = f
	StopWatchers(d)
	if f.stopped != 1 {
		t.Errorf("stopped %d", f.stopped)
	}
}

func TestWorkspaceChangedIsEmittedByName(t *testing.T) {
	d := NewDesktop(nil, nil)
	d.workspaceChanged(watchers.Payload{Root: "/r"}) // a nil emitter emits nothing
	e := &emits{}
	SetEmitter(d, e.emit)
	d.workspaceChanged(watchers.Payload{Root: "/r"})
	if got := e.got(); !reflect.DeepEqual(got, []string{"workspace-changed"}) {
		t.Errorf("emits %v", got)
	}
}
