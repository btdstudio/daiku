package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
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

// Hostile characters, built from runes so no control byte sits in the source.
var (
	hEsc = string(rune(0x1b))
	hBel = string(rune(0x07))
	hNul = string(rune(0))
	hRlo = string(rune(0x202e))
	hLs  = string(rune(0x2028))
)

const (
	hostilePlan = "8-hostile"
	hostileDir  = "plan/01_research/" + hostilePlan + "/"
)

// hostileFileName is legal on Windows: RLO and U+2028 only.
var hostileFileName = hostileDir + "n" + hRlo + hLs + "x.md"

// hostileDetailWorkspace is next-mixed plus a plan whose skip reason, phase
// file name and file text hold ESC, RLO, BEL, NUL, a lone CR and U+2028.
func hostileDetailWorkspace(t *testing.T) string {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	bad := "r" + hEsc + "[31m" + hRlo + hBel + hNul + "\r" + hLs + "end"
	editState(t, root, func(ch map[string]map[string]any) {
		ch[hostilePlan] = map[string]any{
			"loop": "plan", "phase": "research", "status": "in-progress",
			"gates":     map[string]any{"intake": "approved", "research": "skipped"},
			"reasons":   map[string]any{"research": bad},
			"sources":   []any{},
			"updatedAt": "2026-01-15T00:00:00.000Z",
		}
	})
	writeFile(t, root, "plan/specs/"+hostilePlan+"/README.md", "# hostile\n")
	writeFile(t, root, hostileFileName, "text "+bad+"\nsecond "+hEsc+"[2J line\n")
	return root
}

// checkClean fails if the frame, once the viewer's own SGR is removed, holds a
// C0 control (but newline), DEL, a C1 control, a bidi control, a line or
// paragraph separator or invalid UTF-8.
func checkClean(t *testing.T, name, raw string) {
	t.Helper()
	rest := sgr.ReplaceAllString(raw, "")
	if !utf8.ValidString(rest) {
		t.Errorf("%s: invalid UTF-8", name)
	}
	for _, r := range rest {
		switch {
		case r < 0x20 && r != '\n', r == 0x7f, r >= 0x80 && r <= 0x9f,
			r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0x2028, r == 0x2029:
			t.Errorf("%s: control %U in the render", name, r)
			return
		}
	}
}

// AC14, AC15: the hostile plan's strip and file show escapes, never bytes, and
// the file with the hostile name opens by its raw path.
func TestHostileDetail(t *testing.T) {
	for _, s := range []size{{40, 20}, {80, 24}, {100, 30}} {
		m := open(t, hostileDetailWorkspace(t), s.w, s.h)
		press(m, "tab")
		openList(m, hostilePlan)
		label := "strip"
		if l := m.top(); l == nil || l.kind != lvStrip || l.strip.sel != key(hostileFileName) {
			t.Fatalf("%dx%d: strip not open on the hostile file: %v", s.w, s.h, l)
		}
		checkClean(t, label, m.View().Content)
		strip := plain(m)
		feed(m, enter(m))
		if l := m.top(); l == nil || l.kind != lvFile || l.path != key(hostileFileName) {
			t.Fatalf("%dx%d: the hostile file did not open by its raw path: %v", s.w, s.h, m.top())
		}
		checkClean(t, "file", m.View().Content)
		file := plain(m)
		if s.w == 100 {
			for _, want := range []string{`\x1b[31m`, `\u202e`, `\u2028`, `\r`} {
				if !strings.Contains(strip+file, want) {
					t.Errorf("visible escape %q missing", want)
				}
			}
			if !strings.Contains(file, `\x1b[2J`) {
				t.Error("the file's ESC is not shown escaped")
			}
		}
	}
}

// hostileMarkdown holds the hostile text in every AC4 position. The raw
// bytes are built from runes, so none sits in the source.
func hostileMarkdown() string {
	bad := "x" + hEsc + "[31m" + hRlo + hBel + hNul + "\r" + hLs + "y"
	return "---\nk: " + bad + "\n---\n\n" +
		"# head " + bad + "\n\n" +
		"para " + bad + " end\n\n" +
		"span `" + bad + "` done\n\n" +
		"```\nfence " + bad + "\n```\n\n" +
		"| h1 | h2 |\n| -- | -- |\n| " + bad + " | ok |\n\n" +
		"> quote " + bad + "\n\n" +
		"- item " + bad + "\n\n" +
		"[label " + bad + "](https://e.com/" + bad + ")\n\n" +
		"![alt " + bad + "](https://e.com/i.png)\n\n" +
		"<span title=\"" + bad + "\">html " + bad + "</span>\n"
}

// AC4, N1: the hostile markdown reaches the frame only as visible escapes.
func TestHostileMarkdown(t *testing.T) {
	for _, s := range detailSizes {
		root := copyFixture(t, "next-mixed")
		m := open(t, root, s.w, s.h)
		openMD(t, m, root, draftFile, "docs/hostile.md", hostileMarkdown())
		l := m.top()
		if l.kind != lvFile || !l.md {
			t.Fatalf("%dx%d: kind %v", s.w, s.h, l.kind)
		}
		for _, k := range []key{"", "j", "pgdown", "G", "g"} {
			if k != "" {
				press(m, k)
			}
			checkClean(t, fmt.Sprintf("%dx%d %q", s.w, s.h, k), m.View().Content)
		}
		var all strings.Builder
		for _, line := range l.wrapped {
			r := raw(line)
			checkClean(t, "line", r)
			all.WriteString(shown.Plain(r) + "\n")
		}
		for _, want := range []string{`\x1b`, `\u202e`, `\a`, `\x00`, `\r`, `\u2028`} {
			if !strings.Contains(all.String(), want) {
				t.Errorf("%dx%d: visible escape %s missing", s.w, s.h, want)
			}
		}
	}
}

// AC4, N1: hostile JSON, valid or not, reaches the frame only as visible
// escapes.
func TestHostileJSON(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		{"valid", hostileJSON(), []string{`\x1b`, `\u202e`, `\a`, `\x00`, `\r`, `\u2028`, `\x7f`, `\u0085`, `\u200b`, `\ufeff`}},
		{"invalid", hostileBadJSON(), []string{`\x1b`, `\u202e`, `\a`, `\x00`, `\r`, `\u2028`, `\x7f`, `\u0085`, `\ufeff`}},
	} {
		for _, s := range detailSizes {
			root := copyFixture(t, "next-mixed")
			m := open(t, root, s.w, s.h)
			openMD(t, m, root, draftFile, "docs/hostile.json", c.body)
			l := m.top()
			if l.kind != lvFile || l.md {
				t.Fatalf("%s %dx%d: kind %v", c.name, s.w, s.h, l.kind)
			}
			for _, k := range []key{"", "j", "pgdown", "G", "g"} {
				if k != "" {
					press(m, k)
				}
				checkClean(t, fmt.Sprintf("%s %dx%d %q", c.name, s.w, s.h, k), m.View().Content)
			}
			var all strings.Builder
			for _, line := range l.wrapped {
				r := raw(line)
				checkClean(t, "line", r)
				all.WriteString(shown.Plain(r))
			}
			flat := strings.Join(strings.Fields(all.String()), "")
			for _, want := range c.want {
				if !strings.Contains(flat, want) {
					t.Errorf("%s %dx%d: visible escape %s missing", c.name, s.w, s.h, want)
				}
			}
		}
	}
}

// hostileText holds ESC, RLO, U+2028, an invalid byte and a newline.
func hostileText(tag string) string {
	return tag + hEsc + "[31m" + hRlo + hLs + "\xff" + "\n" + "end"
}

// AC16: a reload that brings in a hostile ticket, plan, strip file and
// warning, then a reload error and a panic value, reach the frame only as
// visible escapes.
func TestHostileReload(t *testing.T) {
	for _, s := range []size{{40, 20}, {80, 24}, {100, 30}} {
		root := copyFixture(t, "next-mixed")
		m := open(t, root, s.w, s.h)
		press(m, "tab")
		openList(m, "1-auth-flow")
		if len(m.stack) != 1 || m.top().kind != lvStrip {
			t.Fatalf("%dx%d: no strip", s.w, s.h)
		}
		// A ticket: hostile title and repo; the file name holds RLO and U+2028.
		writeFile(t, root, "build/tickets/N-0200"+hRlo+hLs+".md",
			"---\nschema: 1\nid: N-0200\ntype: task\ntitle: \"t "+hEsc+"[31m"+hRlo+hLs+"\\n\xff x\"\nrepo: \"r"+hEsc+"[2J\"\nlabels: []\nstatus: ready\n---\n\nbody\n")
		// A plan, with a newline and ESC in its name.
		editState(t, root, func(ch map[string]map[string]any) {
			ch["9-evil"+hEsc+"[2J"+hRlo+"\nplan"] = map[string]any{
				"loop": "plan", "phase": "intake", "status": "draft",
				"gates": map[string]any{"intake": "draft"}, "sources": []any{}, "updatedAt": "2026-01-15T00:00:00.000Z",
			}
		})
		// A strip file in the open strip's plan.
		sf := "plan/01_research/1-auth-flow/n" + hRlo + hLs + "x.md"
		writeFile(t, root, sf, "text "+hostileText("r")+"\n")
		// A warning: an idea with no frontmatter, in a hostile directory.
		writeFile(t, root, "ideas/5-bad"+hRlo+hLs+"/summary.md", "none\n")
		batch(m)
		if len(m.warns) == 0 {
			t.Fatalf("%dx%d: no warning", s.w, s.h)
		}
		found := false
		for _, ln := range m.top().strip.lines {
			found = found || ln.key == key(sf)
		}
		if !found {
			t.Errorf("%dx%d: the strip did not pick up the hostile file", s.w, s.h)
		}
		label := fmt.Sprintf("%dx%d", s.w, s.h)
		var all strings.Builder
		frame := func(name string) {
			raw := m.View().Content
			checkClean(t, label+" "+name, raw)
			all.WriteString(shown.Plain(raw))
		}
		frame("strip")
		press(m, "esc")
		frame("plan")
		press(m, "tab")
		frame("build")
		press(m, "v")
		frame("build board")
		press(m, "tab")
		frame("plan board")
		// A reload error with the same text.
		m.Update(loaded{err: errors.New(hostileText("e"))})
		if m.reloadErr == nil {
			t.Fatal("no reload error")
		}
		frame("reload error")
		if s.w == 100 {
			flat := all.String()
			for _, want := range []string{`\x1b`, `\u202e`, `\u2028`} {
				if !strings.Contains(flat, want) {
					t.Errorf("visible escape %q missing", want)
				}
			}
		}
		// The panic value, as rethrown.
		r := recovered(func() { m.Update(watchPanic{v: hostileText("p")}) })
		err, ok := r.(error)
		if !ok {
			t.Fatalf("%s: rethrown value is %T", label, r)
		}
		checkClean(t, label+" panic", err.Error())
		if !strings.Contains(err.Error(), `\x1b`) || !strings.Contains(err.Error(), `\u202e`) {
			t.Errorf("%s: panic text not escaped: %q", label, err.Error())
		}
		if lp := LastPanic(); lp == nil || lp.Error() != err.Error() {
			t.Errorf("%s: LastPanic %v", label, lp)
		}
	}
}
