package app

import (
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// CSP is the policy the Go app serves. It is the Tauri policy with connect-src
// 'self'. index.html carries the same policy plus the Tauri IPC sources until
// S-0066, and a test keeps the two in step.
const CSP = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; object-src 'none'"

// CSPMiddleware sets the Content-Security-Policy header on every response
// when on is true, and does nothing when it is false (the dev server).
func CSPMiddleware(on bool) application.Middleware {
	return func(next http.Handler) http.Handler {
		if !on {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", CSP)
			next.ServeHTTP(w, r)
		})
	}
}
