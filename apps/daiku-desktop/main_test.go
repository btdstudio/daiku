package main

import "testing"

func TestDevURL(t *testing.T) {
	set := func(k string) string {
		if k == "DAIKU_APP_DEV_URL" {
			return "http://localhost:1420"
		}
		return ""
	}
	unset := func(string) string { return "" }

	if got := devURL(set, false); got != "http://localhost:1420" {
		t.Errorf("dev build, set = %q", got)
	}
	if got := devURL(set, true); got != "" {
		t.Errorf("production build, set = %q, want empty", got)
	}
	if got := devURL(unset, false); got != "" {
		t.Errorf("dev build, unset = %q, want empty", got)
	}
}
