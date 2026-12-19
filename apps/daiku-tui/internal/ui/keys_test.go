package ui

import (
	"strings"
	"testing"
)

// TestKeyTableNoModifiers reads the table (AC15): no key but Ctrl-C needs
// Ctrl, Alt or Cmd, and and Enter is bound.
func TestKeyTableNoModifiers(t *testing.T) {
	for _, b := range bindings {
		for _, k := range b.keys {
			s := string(k)
			for _, mod := range []string{"alt+", "meta+", "super+", "hyper+", "cmd+"} {
				if strings.Contains(s, mod) {
					t.Errorf("%q needs a modifier", s)
				}
			}
			if strings.Contains(s, "ctrl+") && (s != "ctrl+c" || b.action != actQuit) {
				t.Errorf("%q: Ctrl-C is the only ctrl key, and it quits", s)
			}
		}
	}
}

// TestShellKeyListed is AC1: s has one row, with its help label, in the help.
func TestShellKeyListed(t *testing.T) {
	n := 0
	for _, b := range bindings {
		for _, k := range b.keys {
			if k == "s" {
				n++
				if b.action != actShell {
					t.Errorf("s does %v", b.action)
				}
			}
		}
	}
	if n != 1 {
		t.Errorf("%d rows use s", n)
	}
	var all string
	for _, l := range helpLines() {
		all += text(l, 80) + "\n"
	}
	if !strings.Contains(all, "shell in the repo") {
		t.Errorf("help lacks the s row:\n%s", all)
	}
}

func TestResizeKeyBound(t *testing.T) {
	n := 0
	for _, b := range bindings {
		for _, k := range b.keys {
			if k == "w" {
				n++
				if b.action != actResize {
					t.Errorf("w does %v", b.action)
				}
			}
		}
	}
	if n != 1 {
		t.Errorf("%d rows use w", n)
	}
	if a, ok := lookup("r"); !ok || a != actReload {
		t.Errorf("r = %v, %v, want reload", a, ok)
	}
	var all string
	for _, l := range helpLines() {
		all += text(l, 80) + "\n"
	}
	if !strings.Contains(all, "resize pane split") {
		t.Errorf("help lacks the w row:\n%s", all)
	}
}

func TestEnterBound(t *testing.T) {
	if a, ok := lookup("enter"); !ok || a != actOpen {
		t.Errorf("enter = %v, %v", a, ok)
	}
	var all string
	for _, l := range helpLines() {
		all += text(l, 80) + "\n"
	}
	for _, want := range []string{"Enter", "open", "go back or close help"} {
		if !strings.Contains(all, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestBoardKeysBound(t *testing.T) {
	for _, k := range []key{"v", "h", "l", "left", "right"} {
		if _, ok := lookup(k); !ok {
			t.Errorf("%q should be bound", k)
		}
	}
	var all string
	for _, l := range helpLines() {
		all += text(l, 80) + "\n"
	}
	for _, want := range []string{"board: previous column", "board: next column", "list or board"} {
		if !strings.Contains(all, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

func TestKeyMsgRoundTrip(t *testing.T) {
	for _, b := range bindings {
		for _, k := range b.keys {
			if k == "space" || k == "shift+g" || k == " " {
				continue // aliases; a terminal sends " " and "G"
			}
			if got := key(keyMsg(k).String()); got != k {
				t.Errorf("keyMsg(%q).String() = %q", k, got)
			}
		}
	}
}

func TestHelpListsTheTable(t *testing.T) {
	var all string
	for _, l := range helpLines() {
		all += text(l, 80) + "\n"
	}
	for _, b := range bindings {
		if !strings.Contains(all, text(b.label, 80)) || !strings.Contains(all, text(b.help, 80)) {
			t.Errorf("help lacks %q", text(b.label, 80))
		}
	}
}

// TestKeyNamesUnique: no key name is bound twice, so p, f and x each have one row.
func TestKeyNamesUnique(t *testing.T) {
	seen := map[key]action{}
	for _, b := range bindings {
		for _, k := range b.keys {
			if a, dup := seen[k]; dup {
				t.Errorf("%q bound to %v and %v", k, a, b.action)
			}
			seen[k] = b.action
		}
	}
	for _, k := range []key{"p", "f", "x", "w"} {
		if _, ok := seen[k]; !ok {
			t.Errorf("%q is not bound", k)
		}
	}
}
