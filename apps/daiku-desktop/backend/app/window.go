// Package app builds the desktop app's window, menu and CSP middleware.
// Only this package and main import Wails.
package app

import (
	"math"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
)

const (
	defaultWidth  = 1440
	defaultHeight = 900
	minWidth      = 720
	minHeight     = 480
)

// side rounds v and raises it to min. A value that is not positive gives def.
func side(v float64, def, min int) int {
	if !(v > 0) || math.IsInf(v, 0) {
		return def
	}
	n := int(math.Round(v))
	if n < min {
		return min
	}
	return n
}

// WindowOptions returns the main window's options. The window starts hidden
// (Install shows it on ApplicationStarted) at the saved size, or 1440x900
// when saved is nil or not positive. Each side is at least the minimum.
func WindowOptions(saved *viewstate.Size) application.WebviewWindowOptions {
	w, h := defaultWidth, defaultHeight
	if saved != nil && saved.Width > 0 && saved.Height > 0 {
		w = side(saved.Width, defaultWidth, minWidth)
		h = side(saved.Height, defaultHeight, minHeight)
	}
	return application.WebviewWindowOptions{
		Title:     "daiku",
		Width:     w,
		Height:    h,
		MinWidth:  minWidth,
		MinHeight: minHeight,
		URL:       "/",
		Hidden:    true,
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHidden,
			// WebKit skips buttons on Tab unless this is on.
			WebviewPreferences: application.MacWebviewPreferences{TabFocusesLinks: application.Enabled},
		},
	}
}
