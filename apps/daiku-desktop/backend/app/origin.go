package app

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// wailsOrigin is the origin of the packaged app's webview.
const wailsOrigin = "wails://localhost"

// Origins returns the origins the page may load from: the packaged app's
// wails://localhost, plus the dev URL's scheme://host[:port] when dev has a
// scheme and a host. The guard and the middleware share this list.
func Origins(dev string) []string {
	out := []string{wailsOrigin}
	if dev == "" {
		return out
	}
	u, err := url.Parse(dev)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return out
	}
	return append(out, originOf(u))
}

// originOf returns scheme://host[:port] with the scheme and host lowercased.
func originOf(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

// AllowOrigin returns a check that is true when u has no userinfo and its
// scheme://host[:port] equals one entry of origins exactly. It never matches
// by prefix.
func AllowOrigin(origins []string) func(*url.URL) bool {
	return func(u *url.URL) bool {
		if u == nil || u.User != nil || u.Scheme == "" || u.Host == "" {
			return false
		}
		got := originOf(u)
		for _, o := range origins {
			if got == o {
				return true
			}
		}
		return false
	}
}

// guarded reports whether path is one of the two the origin check covers.
func guarded(path string) bool {
	return path == "/wails/runtime" || strings.HasPrefix(path, "/wails/stream/")
}

// allowNoOrigin decides a guarded request that carries no Origin header. It
// refuses. A same-origin GET or HEAD fallback goes here only if the app's own
// stream poll turns out to send no Origin.
func allowNoOrigin(_ *http.Request) bool {
	return false
}

// OriginMiddleware refuses a request to /wails/runtime or /wails/stream/*
// unless its Origin header is in origins. A refused request gets 403 and the
// next handler is not called. Every other path passes straight through.
func OriginMiddleware(origins []string) application.Middleware {
	allow := AllowOrigin(origins)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !guarded(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			h := r.Header.Get("Origin")
			if h == "" {
				if allowNoOrigin(r) {
					next.ServeHTTP(w, r)
					return
				}
			} else if u, err := url.Parse(h); err == nil && allow(u) {
				next.ServeHTTP(w, r)
				return
			}
			http.Error(w, "origin refused", http.StatusForbidden)
		})
	}
}
