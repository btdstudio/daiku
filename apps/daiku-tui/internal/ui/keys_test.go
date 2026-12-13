package ui

import (
	"strings"
	"testing"
)

// TestKeyTableNoModifiers reads the table (AC15): no key but Ctrl-C needs
// Ctrl, Alt or Cmd, and Enter and the later stories' keys are unbound.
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
	for _, k := range []key{"enter", "e", "s"} {
		if _, ok := lookup(k); ok {
			t.Errorf("%q should be unbound", k)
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
	if strings.Contains(strings.ToLower(all), "enter") {
		t.Errorf("help lists Enter:\n%s", all)
	}
	for _, b := range bindings {
		if !strings.Contains(all, text(b.label, 80)) || !strings.Contains(all, text(b.help, 80)) {
			t.Errorf("help lacks %q", text(b.label, 80))
		}
	}
}
