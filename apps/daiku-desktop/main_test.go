package main

import (
	"errors"
	"testing"
)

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

func TestStoreFor(t *testing.T) {
	dir := t.TempDir()
	if _, got := storeFor(false, dir, nil); got != dir {
		t.Errorf("normal build dir = %q, want %q", got, dir)
	}
	if _, got := storeFor(true, dir, nil); got != "" {
		t.Errorf("measure build dir = %q, want empty", got)
	}
	if s, got := storeFor(false, "", errors.New("no config dir")); got != "" || s == nil {
		t.Errorf("dir error: store %v dir %q, want isolated store and empty dir", s, got)
	}
}
