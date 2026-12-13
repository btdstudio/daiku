//go:build windows

package watch

import (
	"errors"
	"io/fs"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

const (
	winBufSize = 64 << 10
	winFilter  = windows.FILE_NOTIFY_CHANGE_FILE_NAME |
		windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_SIZE |
		windows.FILE_NOTIFY_CHANGE_LAST_WRITE |
		windows.FILE_NOTIFY_CHANGE_CREATION
)

// winBackend holds one ReadDirectoryChangesW handle per watched folder.
type winBackend struct {
	mu      sync.Mutex
	watches map[string]*winWatch
	evs     chan fsEvent
	errs    chan error
	closed  bool
}

// winWatch is one handle and its goroutine. It lives on the heap so the
// OVERLAPPED and buffer stay put while I/O is pending.
type winWatch struct {
	dir       string
	recursive bool
	hmu       sync.Mutex // guards h against a cancel after close
	h         windows.Handle
	ov        windows.Overlapped
	buf       []byte
	quit      chan struct{}
	done      chan struct{}
	ready     chan struct{} // closed once the first read is issued, or run exits
	readyOnce sync.Once
}

func (w *winWatch) signal() { w.readyOnce.Do(func() { close(w.ready) }) }

// newBackend returns an unbuffered backend: sends block until the loop reads
// or the watch is removed.
func newBackend() (backend, error) {
	return &winBackend{
		watches: map[string]*winWatch{},
		evs:     make(chan fsEvent),
		errs:    make(chan error),
	}, nil
}

func (b *winBackend) add(dir string, recursive bool) error {
	b.mu.Lock()
	w, err := b.addLocked(dir, recursive)
	b.mu.Unlock()
	if err != nil || w == nil {
		return err
	}
	// Windows records changes only after the first read is issued, so wait
	// for it. Done after unlocking: run takes b.mu when it stops itself.
	<-w.ready
	return nil
}

// addLocked registers and starts a watch. It returns nil, nil if dir is
// already watched. The caller holds b.mu.
func (b *winBackend) addLocked(dir string, recursive bool) (*winWatch, error) {
	if b.closed {
		return nil, errors.New("watch: backend closed")
	}
	if _, ok := b.watches[dir]; ok {
		return nil, nil
	}
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, &fs.PathError{Op: "watch", Path: dir, Err: err}
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		// Errno.Is maps file and path not found to fs.ErrNotExist.
		return nil, &fs.PathError{Op: "watch", Path: dir, Err: err}
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, &fs.PathError{Op: "watch", Path: dir, Err: err}
	}
	w := &winWatch{
		dir:       dir,
		recursive: recursive,
		h:         h,
		ov:        windows.Overlapped{HEvent: ev},
		buf:       make([]byte, winBufSize),
		quit:      make(chan struct{}),
		done:      make(chan struct{}),
		ready:     make(chan struct{}),
	}
	b.watches[dir] = w
	go b.run(w)
	return w, nil
}

// run reads changes until quit or a fatal error, then closes the handle.
func (b *winBackend) run(w *winWatch) {
	ev := w.ov.HEvent
	defer func() {
		w.signal()
		windows.CloseHandle(ev)
		w.hmu.Lock()
		windows.CloseHandle(w.h)
		w.h = windows.InvalidHandle
		w.hmu.Unlock()
		close(w.done)
	}()
	for {
		select {
		case <-w.quit:
			return
		default:
		}
		windows.ResetEvent(ev)
		w.ov = windows.Overlapped{HEvent: ev}
		var n uint32
		err := windows.ReadDirectoryChanges(w.h, &w.buf[0], uint32(len(w.buf)),
			w.recursive, winFilter, nil, &w.ov, 0)
		w.signal() // the first read is issued: changes are recorded from here
		if err == nil {
			err = windows.GetOverlappedResult(w.h, &w.ov, &n, true)
		}
		select {
		case <-w.quit:
			return // aborted or late: drop everything
		default:
		}
		evs, sendErr, stop := readResult(w.dir, n, err)
		if stop && evs == nil {
			// The watch ends on its own: report its folder as removed, so the
			// loop drops it and registers it afresh.
			evs = []fsEvent{{name: w.dir, op: opRemove}}
			if sendErr == nil {
				sendErr = err
			}
		}
		if evs == nil && sendErr == nil && !stop {
			var derr error
			evs, derr = decode(w.dir, w.buf, n)
			if derr != nil {
				sendErr = derr
			}
		}
		for _, e := range evs {
			select {
			case b.evs <- e:
			case <-w.quit:
				return
			}
		}
		if sendErr != nil {
			select {
			case b.errs <- sendErr:
			case <-w.quit:
				return
			}
		}
		if stop {
			// Drop the entry so a later add opens a fresh handle.
			b.mu.Lock()
			if b.watches[w.dir] == w {
				delete(b.watches, w.dir)
			}
			b.mu.Unlock()
			return
		}
	}
}

func (b *winBackend) remove(dir string) error {
	b.mu.Lock()
	w, ok := b.watches[dir]
	if ok {
		delete(b.watches, dir)
	}
	b.mu.Unlock()
	if ok {
		w.stop()
	}
	return nil
}

// stop ends the goroutine and returns once the handle is closed.
func (w *winWatch) stop() {
	close(w.quit)
	// Repeat the cancel: the goroutine may not have issued its read yet.
	t := time.NewTicker(10 * time.Millisecond)
	defer t.Stop()
	for {
		// nil cancels all I/O on the handle. ERROR_NOT_FOUND (none pending) is fine.
		w.hmu.Lock()
		if w.h != windows.InvalidHandle {
			_ = windows.CancelIoEx(w.h, nil)
		}
		w.hmu.Unlock()
		select {
		case <-w.done:
			return
		case <-t.C:
		}
	}
}

func (b *winBackend) subtree() bool          { return true }
func (b *winBackend) events() <-chan fsEvent { return b.evs }
func (b *winBackend) errors() <-chan error   { return b.errs }

func (b *winBackend) close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	ws := make([]*winWatch, 0, len(b.watches))
	for d, w := range b.watches {
		ws = append(ws, w)
		delete(b.watches, d)
	}
	b.mu.Unlock()
	for _, w := range ws {
		w.stop()
	}
	close(b.evs)
	close(b.errs)
	return nil
}
