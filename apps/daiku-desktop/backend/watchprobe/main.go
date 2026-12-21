// Command watchprobe times the raw OS watcher under internal/watch (fsnotify,
// no debounce), as watch_probe.rs timed the raw notify watcher. It watches a
// folder tree, prints "ready <epoch-ms>" once every folder is added, then
// "event <epoch-ms>" for the first event after at least 500 ms of quiet.
// scripts/measure.sh pairs each event line with a daiku gate. It exits 0 when
// stdin closes.
//
// Usage: watchprobe <folder>
package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// quiet is the gap after which the next event is reported.
const quiet = 500 * time.Millisecond

// gate passes an event when it is the first or at least quiet after the last.
type gate struct {
	last time.Time
	set  bool
}

// pass reports whether the event at now is reported, and records it.
func (g *gate) pass(now time.Time) bool {
	ok := !g.set || now.Sub(g.last) >= quiet
	g.last, g.set = now, true
	return ok
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: watchprobe <folder>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Stdin, os.Stdout, time.Now); err != nil {
		fmt.Fprintln(os.Stderr, "watchprobe:", err)
		os.Exit(1)
	}
}

// addTree watches root and every folder under it, skipping .git and symlinks.
func addTree(w *fsnotify.Watcher, root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil // a folder that vanished mid-walk
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() == ".git" && path != root {
			return filepath.SkipDir
		}
		if err := w.Add(path); err != nil {
			if path == root {
				return err
			}
		}
		return nil
	})
}

// run watches root until in reaches EOF, writing the ready and event lines to out.
func run(root string, in io.Reader, out io.Writer, now func() time.Time) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	if err := addTree(w, root); err != nil {
		return err
	}

	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, in)
		close(done)
	}()

	fmt.Fprintf(out, "ready %d\n", now().UnixMilli())

	var g gate
	for {
		select {
		case <-done:
			return nil
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			at := now()
			if ev.Has(fsnotify.Create) {
				if fi, err := os.Lstat(ev.Name); err == nil && fi.IsDir() {
					_ = addTree(w, ev.Name)
				}
			}
			if g.pass(at) {
				fmt.Fprintf(out, "event %d\n", at.UnixMilli())
			}
		case <-w.Errors:
			// Errors are not events.
		}
	}
}
