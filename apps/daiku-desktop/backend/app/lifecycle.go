package app

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/native"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
)

// Traffic light offset. Calibrated against a Tauri screenshot: the lights
// center at (23, 22) pt in both.
const lightsX, lightsY = 16, 20

// Lifecycle holds the close and quit ordering rules. Every func field may be
// nil. Install fills hide, show and recordSize from the window.
type Lifecycle struct {
	hide       func()
	hideTerms  func()
	endTerms   func()
	stopWatch  func()
	flush      func()
	show       func()
	recordSize func()
	quitting   atomic.Bool
	// realClose lets a close happen: a measure build exits by closing.
	realClose bool
}

func call(f func()) {
	if f != nil {
		f()
	}
}

// Close handles a window close. While quitting it does nothing and the window
// closes. With realClose it only flushes the view state and lets the close
// happen (a measure build exits by closing). Otherwise it cancels the close
// and hides the window, hides the terminal sessions, records the size and
// flushes the view state.
func (l *Lifecycle) Close(cancel func()) {
	if l.quitting.Load() {
		return
	}
	if l.realClose {
		call(l.flush)
		return
	}
	call(cancel)
	call(l.hide)
	call(l.hideTerms)
	call(l.recordSize)
	call(l.flush)
}

// BeginQuit marks the app as quitting and returns true, so it suits
// application.Options.ShouldQuit.
func (l *Lifecycle) BeginQuit() bool {
	l.quitting.Store(true)
	return true
}

// Shutdown ends the terminal sessions, stops the file watchers, then flushes
// the view state. It suits application.Options.OnShutdown.
func (l *Lifecycle) Shutdown() {
	call(l.endTerms)
	call(l.stopWatch)
	call(l.flush)
}

// NewLifecycle returns a Lifecycle wired to the desktop's terminals and the
// view-state store. Install adds the window parts.
func NewLifecycle(d *Desktop, store *viewstate.Store) *Lifecycle {
	return &Lifecycle{
		hideTerms: func() { HideTerminals(d) },
		endTerms:  func() { EndTerminals(d) },
		stopWatch: func() { StopWatchers(d) },
		flush:     store.Flush,
		realClose: Measuring,
	}
}

// Install binds the window and app events to l. It shows the window on
// ApplicationStarted, hides it on close, shows it on reopen, records the size
// on resize (not in full screen), installs the navigation guard on the first
// of runtime-ready or the first finished navigation, and keeps the traffic
// lights in place with native observers. Call it after the window exists.
func Install(a *application.App, win *application.WebviewWindow, l *Lifecycle, store *viewstate.Store, origins []string) {
	l.hide = func() { win.Hide() }
	l.show = func() {
		win.Show()
		win.UnMinimise()
		win.Focus()
	}
	l.recordSize = func() {
		// A full-screen size is not the windowed size: keep the last one.
		if win.IsFullscreen() {
			return
		}
		w, h := win.Size()
		if w > 0 && h > 0 {
			store.SetWindow(viewstate.Size{Width: float64(w), Height: float64(h)})
		}
	}

	// The lights are kept in place by native observers that re-apply the inset
	// inside AppKit's own resize notification, so there is no late frame. They
	// install once, on the first of the show, runtime-ready and navigation
	// events, whichever arrives first.
	var lightsOnce sync.Once
	keepLights := func() {
		lightsOnce.Do(func() {
			application.InvokeAsync(func() {
				native.KeepTrafficLights(win.NativeWindow(), lightsX, lightsY)
			})
		})
	}

	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		l.Close(e.Cancel)
	})
	a.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		call(l.show)
	})
	a.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		win.Show()
	})
	win.OnWindowEvent(events.Common.WindowDidResize, func(*application.WindowEvent) {
		call(l.recordSize)
	})
	win.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		keepLights()
		// AppKit may reset the buttons on show: apply the inset again.
		application.InvokeAsync(func() {
			native.InsetTrafficLights(win.NativeWindow(), lightsX, lightsY)
		})
	})

	// The guard installs once, on the first of these: the runtime announces
	// itself only on a page that loads /wails/runtime.js, while the first
	// finished navigation fires on any page.
	var once sync.Once
	guard := func() {
		once.Do(func() {
			application.InvokeAsync(func() {
				err := native.InstallNavGuard(win.NativeWindow(), AllowOrigin(origins), func(u string) {
					fmt.Fprintf(os.Stderr, "daiku: navigation refused: %s\n", u)
				})
				if err != nil {
					fmt.Fprintf(os.Stderr, "daiku: navigation guard not installed: %v\n", err)
				}
			})
		})
	}
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		keepLights()
		guard()
	})
	win.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(*application.WindowEvent) {
		keepLights()
		guard()
	})
}
