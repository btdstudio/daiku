package app

import "github.com/btdstudio/daiku/apps/daiku-desktop/backend/watchers"

// workspaceChanged is the watchers' sink: it emits "workspace-changed".
func (d *Desktop) workspaceChanged(p watchers.Payload) {
	if d.emit != nil {
		d.emit("workspace-changed", p)
	}
}

// SyncWatchers makes the watched roots match roots. A root that is not open
// is dropped without an error, and with no store nothing is watched.
func (d *Desktop) SyncWatchers(roots []string) {
	allowed := make([]string, 0, len(roots))
	for _, r := range roots {
		if d.allows(r) {
			allowed = append(allowed, r)
		}
	}
	d.watchers.Sync(allowed)
}

// StopWatchers stops the workspace watchers, then the settings watcher.
func StopWatchers(d *Desktop) {
	d.watchers.StopAll()
	if d.settingsWatch != nil {
		_ = d.settingsWatch.Close()
	}
}
