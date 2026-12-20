package settings

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// debounce is how long a burst of changes settles before onChange is called.
const debounce = 150 * time.Millisecond

// Watcher calls a sink once per settled batch of changes to settings.json.
type Watcher struct {
	fs       *fsnotify.Watcher
	onChange func()
	debounce time.Duration
	done     chan struct{}
	exited   chan struct{}
	once     sync.Once
	err      error
}

// Watch watches the config dir (not the file: editors save by rename), creating
// it first. It calls onChange once per debounced batch that touches
// settings.json, or that follows a watcher error.
func Watch(dir string, onChange func()) (*Watcher, error) {
	return watchWith(dir, onChange, debounce)
}

func watchWith(dir string, onChange func(), d time.Duration) (*Watcher, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := fw.Add(dir); err != nil {
		fw.Close()
		return nil, err
	}
	w := &Watcher{
		fs: fw, onChange: onChange, debounce: d,
		done: make(chan struct{}), exited: make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

func (w *Watcher) loop() {
	defer close(w.exited)
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()
	arm := func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(w.debounce)
	}
	for {
		select {
		case <-w.done:
			return
		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			if filepath.Base(ev.Name) == File {
				arm()
			}
		case _, ok := <-w.fs.Errors:
			if !ok {
				return
			}
			// A watcher error: re-read to be safe.
			arm()
		case <-timer.C:
			w.onChange()
		}
	}
}

// Close stops the watcher and waits for its goroutine. No call to onChange
// follows. It is safe to call more than once.
func (w *Watcher) Close() error {
	w.once.Do(func() {
		close(w.done)
		w.err = w.fs.Close()
		<-w.exited
	})
	return w.err
}
