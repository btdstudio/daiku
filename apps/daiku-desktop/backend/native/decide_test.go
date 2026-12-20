package native

import (
	"net/url"
	"testing"
)

func own(u *url.URL) bool {
	return u.Scheme == "wails" && u.Host == "localhost" && u.User == nil
}

func mustParse(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name      string
		url       string
		nilURL    bool
		newWindow bool
		want      bool
	}{
		{name: "own origin", url: "wails://localhost/index.html", want: true},
		{name: "remote https", url: "https://example.com/", want: false},
		{name: "same host other scheme", url: "https://localhost/", want: false},
		{name: "new window own origin", url: "wails://localhost/", newWindow: true, want: false},
		{name: "nil url", nilURL: true, want: false},
		{name: "about blank", url: "about:blank", want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var u *url.URL
			if !c.nilURL {
				u = mustParse(t, c.url)
			}
			if got := Decide(u, c.newWindow, own); got != c.want {
				t.Fatalf("Decide = %v, want %v", got, c.want)
			}
		})
	}
}

func TestDecideNilAllow(t *testing.T) {
	if Decide(mustParse(t, "wails://localhost/"), false, nil) {
		t.Fatal("nil allow must refuse")
	}
}
