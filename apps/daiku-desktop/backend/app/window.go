// Package app builds the desktop app's window, menu and CSP middleware.
// Only this package and main import Wails.
package app

import "github.com/wailsapp/wails/v3/pkg/application"

// WindowOptions returns the main window's options.
func WindowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:     "daiku",
		Width:     1440,
		Height:    900,
		MinWidth:  720,
		MinHeight: 480,
		URL:       "/",
	}
}
