package app

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// wailsOrigin is the origin of the packaged app's webview.
const wailsOrigin = "wails://localhost"

// Origins returns the origins the page may load from: the packaged app's
// wails://localhost, plus the dev URL's scheme://host[:port] when dev has a
// scheme and a host. When dev also has a port, wails://localhost:<port> is
// added: Wails loads the dev page from it (GetStartURL), and the page's calls
// carry it as their Referer. The guard and the middleware share this list.
func Origins(dev string) []string {
	out := []string{wailsOrigin}
	if dev == "" {
		return out
	}
	u, err := url.Parse(dev)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return out
	}
	out = append(out, originOf(u))
	if port := u.Port(); port != "" {
		out = append(out, wailsOrigin+":"+port)
	}
	return out
}

// originOf returns scheme://host[:port] with the scheme and host lowercased.
func originOf(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

// logRefused writes one line to w for a refused navigation. It names only the
// scheme and host[:port] of raw: the rest can hold a token.
func logRefused(w io.Writer, raw string) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		fmt.Fprintln(w, "daiku: navigation refused: unreadable URL")
		return
	}
	safe := url.URL{Scheme: u.Scheme}
	if u.Hostname() != "" {
		safe.Host = u.Host
	}
	fmt.Fprintf(w, "daiku: navigation refused: %s\n", safe.String())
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

// allowNoOrigin decides a guarded request that carries no Origin header. The
// WKWebView sends no Origin and no Sec-Fetch-Site on the packaged app's custom
// scheme, for the runtime call and the stream poll alike, so the spec's
// Sec-Fetch-Site fallback never matches. It passes only when the Referer is on
// an allowed origin: a page cannot set Referer, and the guard keeps the webview
// on the allowed origins. A request with no Referer, or a foreign one, is refused.
func allowNoOrigin(r *http.Request, allow func(*url.URL) bool) bool {
	u, err := url.Parse(r.Header.Get("Referer"))
	return err == nil && allow(u)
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
				if allowNoOrigin(r, allow) {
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
