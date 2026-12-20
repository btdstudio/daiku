package app

import (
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
	h := OriginMiddleware(Origins(""))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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
	want := []string{"wails://localhost", "http://localhost:5173"}
	if got := Origins("http://localhost:5173/x"); !slices.Equal(got, want) {
		t.Errorf("Origins(dev) = %v, want %v", got, want)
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
	if AllowOrigin(Origins(""))(&url.URL{Scheme: "http", Host: "localhost:5173"}) {
		t.Error("dev origin allowed in production list")
	}
}
