package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func serve(on bool) *httptest.ResponseRecorder {
	h := CSPMiddleware(on)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	return rec
}

func TestCSPHeaderOn(t *testing.T) {
	rec := serve(true)
	if got := rec.Header().Get("Content-Security-Policy"); got != CSP {
		t.Errorf("header = %q, want %q", got, CSP)
	}
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want the next handler's", rec.Code)
	}
}

func TestCSPHeaderOff(t *testing.T) {
	if got := serve(false).Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("header = %q, want none", got)
	}
}

func TestCSPNoInlineScript(t *testing.T) {
	if strings.Contains(CSP, "unsafe-eval") || strings.Contains(CSP, "script-src") {
		t.Errorf("CSP loosens script: %q", CSP)
	}
	// 'unsafe-inline' is allowed for style-src only.
	for _, part := range strings.Split(CSP, ";") {
		part = strings.TrimSpace(part)
		if strings.Contains(part, "'unsafe-inline'") && !strings.HasPrefix(part, "style-src ") {
			t.Errorf("directive %q allows unsafe-inline", part)
		}
	}
}

// The meta in index.html is the header policy plus the Tauri IPC sources in
// connect-src. S-0066 drops those, then the two are equal.
func TestCSPMatchesIndexHTMLMeta(t *testing.T) {
	html, err := os.ReadFile("../../index.html")
	if err != nil {
		t.Fatal(err)
	}
	metas := regexp.MustCompile(`(?s)<meta\s+http-equiv="Content-Security-Policy"\s+content="([^"]*)"`).FindAllStringSubmatch(string(html), -1)
	if len(metas) != 1 {
		t.Fatalf("found %d CSP metas, want 1", len(metas))
	}
	meta := strings.Replace(metas[0][1], "connect-src 'self' ipc: http://ipc.localhost", "connect-src 'self'", 1)
	if meta != CSP {
		t.Errorf("meta (connect-src reduced) = %q\nCSP = %q", meta, CSP)
	}
}
