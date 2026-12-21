package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
)

func originServe(origin, method, target string) (code int, called bool) {
	h := OriginMiddleware(Origins(""))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(method, target, nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, called
}

func TestOriginGuardedPaths(t *testing.T) {
	cases := []struct{ method, target string }{
		{http.MethodPost, "/wails/runtime"},
		{http.MethodPost, "/wails/runtime?object=1&method=2"},
		{http.MethodGet, "/wails/stream/poll"},
		{http.MethodPost, "/wails/stream/send"},
	}
	for _, c := range cases {
		for _, bad := range []string{"https://evil.example", "", "null"} {
			code, called := originServe(bad, c.method, c.target)
			if code != http.StatusForbidden || called {
				t.Errorf("%s %s origin %q: code %d called %v, want 403 and not called", c.method, c.target, bad, code, called)
			}
		}
		code, called := originServe("wails://localhost", c.method, c.target)
		if code != http.StatusOK || !called {
			t.Errorf("%s %s wails origin: code %d called %v, want pass", c.method, c.target, code, called)
		}
	}
}

func originServeReferer(referer, method, target string) (code int, called bool) {
	return originServeRefererDev("", referer, method, target)
}

func originServeRefererDev(dev, referer, method, target string) (code int, called bool) {
	h := OriginMiddleware(Origins(dev))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(method, target, nil)
	req.Header.Set("Referer", referer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, called
}

func TestOriginNoOriginReferer(t *testing.T) {
	cases := []struct {
		referer, method, target string
		pass                    bool
	}{
		{"wails://localhost/index.html", http.MethodPost, "/wails/runtime", true},
		{"wails://localhost/index.html", http.MethodGet, "/wails/stream/poll", true},
		{"https://evil.example/x", http.MethodPost, "/wails/runtime", false},
		{"https://evil.example/x", http.MethodGet, "/wails/stream/poll", false},
		{"wails://localhost.evil.example/x", http.MethodGet, "/wails/stream/poll", false},
		{"", http.MethodGet, "/wails/stream/poll", false},
		{"%zz", http.MethodPost, "/wails/runtime", false},
	}
	for _, c := range cases {
		code, called := originServeReferer(c.referer, c.method, c.target)
		if c.pass != (code == http.StatusOK && called) || (!c.pass && code != http.StatusForbidden) {
			t.Errorf("%s %s referer %q: code %d called %v, want pass=%v", c.method, c.target, c.referer, code, called, c.pass)
		}
	}
}

func TestOriginDevReferer(t *testing.T) {
	const dev = "http://localhost:1420"
	cases := []struct {
		dev, referer string
		pass         bool
	}{
		{dev, "wails://localhost:1420/", true},
		{dev, "wails://localhost:1420/index.html", true},
		{dev, "wails://localhost/", true},
		{dev, "wails://localhost:1421/", false},
		{dev, "wails://localhost.evil.example:1420/", false},
		{"", "wails://localhost:1420/", false},
		{"http://localhost", "wails://localhost:1420/", false},
	}
	for _, c := range cases {
		code, called := originServeRefererDev(c.dev, c.referer, http.MethodPost, "/wails/runtime")
		if c.pass != (code == http.StatusOK && called) || (!c.pass && code != http.StatusForbidden) {
			t.Errorf("dev %q referer %q: code %d called %v, want pass=%v", c.dev, c.referer, code, called, c.pass)
		}
	}
}

func TestOriginUnguardedPaths(t *testing.T) {
	for _, p := range []string{"/index.html", "/wails/runtime.js", "/wails/streamx"} {
		code, called := originServe("", http.MethodGet, p)
		if code != http.StatusOK || !called {
			t.Errorf("%s: code %d called %v, want pass with no origin", p, code, called)
		}
	}
}

func TestOrigins(t *testing.T) {
	if got := Origins(""); !slices.Equal(got, []string{"wails://localhost"}) {
		t.Errorf("Origins(\"\") = %v", got)
	}
	want := []string{"wails://localhost", "http://localhost:5173", "wails://localhost:5173"}
	if got := Origins("http://localhost:5173/x"); !slices.Equal(got, want) {
		t.Errorf("Origins(dev) = %v, want %v", got, want)
	}
	wantPort := []string{"wails://localhost", "http://localhost:5173", "wails://localhost:5173"}
	if got := Origins("http://localhost:5173"); !slices.Equal(got, wantPort) {
		t.Errorf("Origins(dev with a port) = %v, want %v", got, wantPort)
	}
	if got := Origins("http://localhost"); !slices.Equal(got, []string{"wails://localhost", "http://localhost"}) {
		t.Errorf("Origins(dev without a port) = %v", got)
	}
	if got := Origins("localhost:5173"); len(got) != 1 {
		t.Errorf("Origins without a host or scheme = %v", got)
	}
}

func TestAllowOrigin(t *testing.T) {
	allow := AllowOrigin(Origins("http://localhost:5173"))
	for raw, want := range map[string]bool{
		"wails://localhost":      true,
		"WAILS://LOCALHOST":      true,
		"http://localhost:5173":  true,
		"wails://localhost.evil": false,
		"wails://user@localhost": false,
		"http://localhost:5174":  false,
		"http://localhost":       false,
		"https://localhost:5173": false,
		"wails://localhost:5173": true,
		"wails://localhost:1":    false,
		"https://evil.example":   false,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := allow(u); got != want {
			t.Errorf("AllowOrigin(%q) = %v, want %v", raw, got, want)
		}
	}
	for _, u := range []*url.URL{{Scheme: "http", Host: "localhost:5173"}, {Scheme: "wails", Host: "localhost:5173"}} {
		if AllowOrigin(Origins(""))(u) {
			t.Errorf("dev origin %s allowed in production list", u)
		}
	}
}

func TestLogRefused(t *testing.T) {
	const prefix = "daiku: navigation refused: "
	cases := []struct{ name, raw, want string }{
		{"full", "https://user:pw@example.com/a?token=x#y", "https://example.com"},
		{"data", "data:text/html,x", "data:"},
		{"file", "file:///etc/x", "file:"},
		{"empty host", "https://:8443/a", "https:"},
		{"empty", "", "unreadable URL"},
		{"no scheme", "example.com/a?token=x", "unreadable URL"},
		{"scheme-relative", "//example.com/a", "unreadable URL"},
		{"bad escape", "%zz", "unreadable URL"},
		{"port", "https://user:pw@example.com:8443/a?token=x", "https://example.com:8443"},
		{"ipv6", "https://[::1]:8443/a", "https://[::1]:8443"},
		{"control char", "https://a%C2%9Bb/x", "https://a%C2%9Bb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			logRefused(&buf, c.raw)
			if want := prefix + c.want + "\n"; buf.String() != want {
				t.Errorf("logRefused(%q) = %q, want %q", c.raw, buf.String(), want)
			}
		})
	}
}
