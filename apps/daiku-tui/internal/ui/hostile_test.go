package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hostileWorkspace is next-mixed plus data that tries to reach the terminal:
// ESC and RLO in a title, invalid UTF-8 and a tab in another, and the same in
// a plan name, an idea title, an ADR title, a repo name and an unreadable path.
func hostileWorkspace(t *testing.T) string {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	w := func(rel, s string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const esc, rlo = "\x1b", "\u202e"
	w("build/tickets/N-0100.md", "---\nschema: 1\nid: N-0100\ntype: task\ntitle: \"evil "+esc+"[31mred"+esc+"]0;x "+rlo+"gnp.exe\"\nrepo: api\nlabels: []\nstatus: draft\n---\n\nbody\n")
	w("build/tickets/N-0101.md", "---\nschema: 1\nid: N-0101\ntype: task\ntitle: \"bad \xff\xfe byte\ttab\"\nrepo: \"ap"+esc+"[2Ji\"\nlabels: []\nstatus: ready\n---\n\nbody\n")
	// Windows refuses control characters in file names, so the name holds RLO.
	w("build/tickets/N-0102"+rlo+".md", "not a ticket "+esc+"[31m\n")
	w("ideas/9-evil/summary.md", "---\nid: 9\ntitle: \"idea "+esc+"[41m"+rlo+"x\"\nstatus: open\nreason:\nupdated: 2026-01-15\nchanges:\n---\n\n## Problem\n")
	w("plan/04_architecture/adr/0009-evil.md", "# 0009 - adr "+esc+"[7m"+rlo+"x\n\n- Status: proposed\n- Date: 2026-01-15\n- Deciders: team\n")
	// A plan whose name holds an ESC: a key in STATE.json, whose JSON escape
	// decodes to the raw byte.
	state := filepath.Join(root, "STATE.json")
	data, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	evil := `"changes": {
    "9-evil\u001b[2J\u202eplan": {
      "loop": "plan", "phase": "intake", "status": "draft",
      "gates": {"intake": "draft"}, "sources": [], "updatedAt": "2026-01-15T00:00:00.000Z"
    },`
	data = []byte(strings.Replace(string(data), `"changes": {`, evil, 1))
	if err := os.WriteFile(state, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// hostileBoardWorkspace is hostileWorkspace plus a ticket whose type, repo and
// depends_on hold ESC and RLO.
func hostileBoardWorkspace(t *testing.T) string {
	t.Helper()
	root := hostileWorkspace(t)
	const esc, rlo = "\x1b", "\u202e"
	body := "---\nschema: 1\nid: N-0103\ntype: \"ta" + esc + "[31msk" + rlo + "x\"\ntitle: board card\nrepo: \"re" + esc + "[2Jpo" + rlo + "\"\n" +
		"depends_on: [\"S-" + esc + "[7m1" + rlo + "\", \"\xff\"]\nadrs: []\nlabels: []\nstatus: ready\n---\n\nbody\n"
	p := filepath.Join(root, "build", "tickets", "N-0103.md")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}
