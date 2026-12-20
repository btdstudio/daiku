//go:build !check

package main

import (
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func checkMiddleware() application.Middleware {
	return func(next http.Handler) http.Handler { return next }
}

func installCheck(*application.App, *application.WebviewWindow) {}

// checkExit is the process exit code for a Run result.
func checkExit(err error) int {
	if err != nil {
		return 1
	}
	return 0
}
