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
