// Package native holds the macOS window hooks the desktop app needs: a
// navigation guard on the web view and the traffic light inset. They call the
// Objective-C runtime through purego (no cgo) and import no Wails package. Off
// macOS the hooks are no-ops. The guard's decision is the pure Decide, so it is
// tested on every OS.
package native

import "net/url"

// Decide reports whether a navigation may go ahead. It refuses a navigation
// that opens a new window (no target frame) and a nil URL. Otherwise it
// returns allow(u).
func Decide(u *url.URL, newWindow bool, allow func(*url.URL) bool) bool {
	if newWindow || u == nil || allow == nil {
		return false
	}
	return allow(u)
}
