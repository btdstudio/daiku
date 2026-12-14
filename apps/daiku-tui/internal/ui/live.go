package ui

import (
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/watch"
)

// watchBatch asks for a re-read; all forces the open files to be read again.
type watchBatch struct{ all bool }

// watchEnded says the watcher stopped.
type watchEnded struct{}

// watchPanic carries a panic from the watcher to Update.
type watchPanic struct{ v any }

// watchRun and joinBound are variables so tests can swap them.
var (
	watchRun  = watch.Run
	joinBound = 2 * time.Second
)

// live holds the pending batch shared by the watch and pump goroutines.
type live struct {
	send func(tea.Msg)
	root string

	mu  sync.Mutex
	has bool
	all bool

	wake   chan struct{}
	stopCh chan struct{}
	quit   chan struct{}
	wg     sync.WaitGroup
}

// StartLive starts the watcher and the pump, and returns stop. Neither
// goroutine touches the Model: they only call send.
func StartLive(send func(tea.Msg), root string) (stop func()) {
	l := &live{
		send:   send,
		root:   root,
		wake:   make(chan struct{}, 1),
		stopCh: make(chan struct{}),
		quit:   make(chan struct{}),
	}
	l.wg.Add(2)
	go l.watch()
	go l.pump()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(l.stopCh)
			close(l.quit)
			done := make(chan struct{})
			go func() {
				l.wg.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(joinBound):
			}
		})
	}
}

// emit records a change and wakes the pump. It never blocks and never sends.
func (l *live) emit(ev watch.Event) error {
	watchHook()
	l.mu.Lock()
	l.has = true
	l.all = l.all || ev.ReloadAll
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
	return nil
}

// recoverTo sends a panic to Update as the raw value; rethrow escapes it.
func (l *live) recoverTo() {
	if r := recover(); r != nil {
		l.send(watchPanic{v: r})
	}
}

// watch runs the watcher until it returns.
func (l *live) watch() {
	defer l.wg.Done()
	defer l.recoverTo()
	_ = watchRun(l.root, l.emit, l.stopCh)
	select {
	case <-l.stopCh:
	default:
		l.send(watchEnded{})
	}
}

// pump turns wake-ups into one watchBatch each, sending outside the lock.
func (l *live) pump() {
	defer l.wg.Done()
	defer l.recoverTo()
	for {
		select {
		case <-l.quit:
			return
		case <-l.wake:
			l.mu.Lock()
			has, all := l.has, l.all
			l.has, l.all = false, false
			l.mu.Unlock()
			if has {
				l.send(watchBatch{all: all})
			}
		}
	}
}
