// Temporary: T4 replaces this file with the ReadDirectoryChangesW backend.

//go:build windows

package watch

import (
	"sync"

	"github.com/fsnotify/fsnotify"
)

// fsBackend wraps fsnotify: one watch per folder, no subtree support.
type fsBackend struct {
	w    *fsnotify.Watcher
	evs  chan fsEvent
	errs chan error
	done chan struct{}
	wg   sync.WaitGroup
	once sync.Once
	err  error
}

func newBackend() (backend, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	b := &fsBackend{
		w:    w,
		evs:  make(chan fsEvent),
		errs: make(chan error),
		done: make(chan struct{}),
	}
	b.wg.Add(1)
	go b.pump()
	return b, nil
}

// pump converts fsnotify's events until close, or until fsnotify closes a channel.
func (b *fsBackend) pump() {
	defer b.wg.Done()
	defer close(b.evs)
	defer close(b.errs)
	for {
		select {
		case <-b.done:
			return
		case ev, ok := <-b.w.Events:
			if !ok {
				return
			}
			select {
			case b.evs <- fsEvent{name: ev.Name, op: convertOp(ev.Op)}:
			case <-b.done:
				return
			}
		case err, ok := <-b.w.Errors:
			if !ok {
				return
			}
			select {
			case b.errs <- err:
			case <-b.done:
				return
			}
		}
	}
}

func convertOp(o fsnotify.Op) op {
	var r op
	if o.Has(fsnotify.Create) {
		r |= opCreate
	}
	if o.Has(fsnotify.Remove) {
		r |= opRemove
	}
	if o.Has(fsnotify.Rename) {
		r |= opRename
	}
	if o.Has(fsnotify.Write) {
		r |= opWrite
	}
	return r
}

func (b *fsBackend) add(dir string, _ bool) error { return b.w.Add(dir) }
func (b *fsBackend) remove(dir string) error      { return b.w.Remove(dir) }
func (b *fsBackend) subtree() bool                { return false }
func (b *fsBackend) events() <-chan fsEvent       { return b.evs }
func (b *fsBackend) errors() <-chan error         { return b.errs }

func (b *fsBackend) close() error {
	b.once.Do(func() {
		close(b.done)
		b.err = b.w.Close()
		b.wg.Wait()
	})
	return b.err
}
