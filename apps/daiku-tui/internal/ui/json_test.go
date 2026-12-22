package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

// jsonWorkspace is next-mixed with the given files written under docs/.
func jsonWorkspace(t *testing.T, files map[string]string) (*Model, string) {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	for n, body := range files {
		writeFile(t, root, "docs/"+n, body)
	}
	return open(t, root, 100, 30), root
}

// AC8.
func TestIsJSON(t *testing.T) {
	for _, c := range []struct {
		name string
		json bool
	}{
		{"a.json", true}, {"A.JSON", true}, {"x.Json", true}, {"dir.d/file.json", true}, {"a.b.json", true},
		{".json", false}, {"a.jsonl", false}, {"a.json.bak", false}, {"a.jsonc", false},
		{"README", false}, {"dir.json/inner", false}, {"a.md", false}, {"a.txt", false},
	} {
		if got := isJSON(key(c.name)); got != c.json {
			t.Errorf("isJSON(%q) = %v", c.name, got)
		}
	}
	if !isMarkdown("a.md") || isMarkdown("a.json") {
		t.Error("isMarkdown changed")
	}
}

// AC1, AC5, AC9.
func TestJSONDispatch(t *testing.T) {
	exact := `"` + strings.Repeat("a", readCap-2) + `"`
	m, root := jsonWorkspace(t, map[string]string{
		"ok.json":      `{"a":[1,2],"b":{}}`,
		"bad.json":     `{not json`,
		"empty.json":   "",
		"big.json":     strings.Repeat(" ", readCap+1),
		"binary.json":  "{\"a\":\"\xff\"}",
		"exact.json":   exact,
		"deep.json":    strings.Repeat("[", 5000) + strings.Repeat("]", 5000),
		"plain.txt":    `{"a":1}`,
		"upper.JSON":   `[1]`,
		"notjson.json": "   ",
	})
	_ = root
	open1 := func(rel key) *level {
		feed(m, openPath(m, rel))
		return m.top()
	}

	l := open1("docs/ok.json")
	want := []string{"{", `  "a": [`, "    1,", "    2", "  ],", `  "b": {}`, "}"}
	if l.kind != lvFile || l.fb != shown.FbNone || strings.Join(wrappedText(l), "\n") != strings.Join(want, "\n") {
		t.Errorf("ok.json: kind %v fb %v:\n%s", l.kind, l.fb, shownText(l))
	}

	l = open1("docs/bad.json")
	got := wrappedText(l)
	if l.kind != lvFile || len(got) != 3 || got[0] != noteNotJSON || got[1] != "" || got[2] != "{not json" {
		t.Errorf("bad.json: %q", got)
	}

	l = open1("docs/deep.json")
	got = wrappedText(l)
	if l.kind != lvFile || len(got) < 3 || got[0] != noteJSONLarge || got[1] != "" {
		t.Errorf("deep.json: %q", got[:min(len(got), 3)])
	}

	l = open1("docs/empty.json")
	if l.kind != lvFile || len(l.wrapped) != 0 {
		t.Errorf("empty.json: kind %v, %d lines", l.kind, len(l.wrapped))
	}

	l = open1("docs/notjson.json")
	if got = wrappedText(l); l.kind != lvFile || len(got) < 1 || got[0] != noteNotJSON {
		t.Errorf("whitespace-only: %q", got)
	}

	for _, n := range []string{"big.json", "binary.json"} {
		l = open1(key("docs/" + n))
		if l.kind != lvNote || !strings.HasPrefix(noteText(l), "No preview") {
			t.Errorf("%s: kind %v: %s", n, l.kind, noteText(l))
		}
	}

	l = open1("docs/exact.json")
	if l.kind != lvFile || l.fb != shown.FbNone || len(l.wrapped) == 0 {
		t.Errorf("exact.json: kind %v fb %v", l.kind, l.fb)
	}

	l = open1("docs/upper.JSON")
	if got = wrappedText(l); l.kind != lvFile || strings.Join(got, "|") != "[|  1|]" {
		t.Errorf("upper.JSON: %q", got)
	}

	l = open1("docs/plain.txt")
	if got = wrappedText(l); strings.Join(got, "|") != `{"a":1}` {
		t.Errorf("plain.txt: %q", got)
	}

	l = open1("docs/missing.json")
	if l.kind != lvNote || !l.errFirst {
		t.Errorf("missing.json: kind %v errFirst %v", l.kind, l.errFirst)
	}
}

// AC10.
func TestJSONResize(t *testing.T) {
	long := strings.Repeat("word ", 40)
	m, _ := jsonWorkspace(t, map[string]string{
		"wide.json": `{"a":{"b":{"k":"` + long + `"}}}`,
		"bad.json":  strings.Repeat("x ", 150),
	})
	feed(m, openPath(m, "docs/wide.json"))
	l := m.top()
	n0 := len(l.wrapped)
	press(m, "G")
	for _, w := range []int{100, 70, 40, 100} {
		_, c := m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		if c != nil {
			t.Fatalf("width %d started a command", w)
		}
		if l.wrapW != m.detailW() {
			t.Errorf("width %d: wrapW %d, want %d", w, l.wrapW, m.detailW())
		}
		for i, s := range l.wrapped {
			if n := shown.Width(s); n > m.detailW() {
				t.Fatalf("width %d: line %d is %d wide", w, i, n)
			}
		}
		if l.off > max(len(l.wrapped)+endPad-m.fileH(), 0) {
			t.Errorf("width %d: off %d not clamped", w, l.off)
		}
	}
	resize(m, 40, 30)
	if len(l.wrapped) <= n0 {
		t.Errorf("%d lines at 40, %d at 100", len(l.wrapped), n0)
	}
	// Continuation lines of the string keep its indent (3 levels: 6 spaces).
	for i, s := range wrappedText(l) {
		if strings.Contains(s, "word") && !strings.HasPrefix(s, "      ") {
			t.Errorf("line %d lost its indent: %q", i, s)
		}
	}

	m.stack = nil
	feed(m, openPath(m, "docs/bad.json"))
	l = m.top()
	for _, w := range []int{100, 70, 40, 100} {
		if _, c := m.Update(tea.WindowSizeMsg{Width: w, Height: 30}); c != nil {
			t.Fatalf("width %d started a command", w)
		}
		got := wrappedText(l)
		if len(got) < 3 || !strings.HasPrefix(noteNotJSON, strings.TrimRight(got[0], " ")) || got[1] != "" {
			t.Errorf("width %d: first lines %q", w, got[:min(len(got), 2)])
		}
	}
}

// AC11.
func TestJSONStaleResults(t *testing.T) {
	m, _ := jsonWorkspace(t, map[string]string{"a.json": `{"a":1}`, "b.json": `{"b":2}`})
	a := openPath(m, "docs/a.json")
	press(m, "esc")
	feed(m, a)
	if len(m.stack) != 0 {
		t.Fatal("a result after Esc was shown")
	}

	a = openPath(m, "docs/a.json")
	b := openPath(m, "docs/b.json")
	feed(m, a)
	feed(m, b)
	l := m.top()
	if len(m.stack) != 1 || l.kind != lvFile || titleOf(l) != "docs/b.json" || !strings.Contains(shownText(l), `"b": 2`) {
		t.Fatalf("want only b, got %d levels:\n%s", len(m.stack), shownText(l))
	}
}

// AC13.
func TestJSONKeysAndHelp(t *testing.T) {
	var b strings.Builder
	b.WriteString("[")
	for i := range 100 {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("1")
	}
	b.WriteString("]")
	m, _ := jsonWorkspace(t, map[string]string{"n.json": b.String()})
	feed(m, openPath(m, "docs/n.json"))
	l := m.top()
	if len(l.wrapped) != 102 {
		t.Fatalf("%d lines", len(l.wrapped))
	}
	press(m, "j")
	if l.off != 1 {
		t.Errorf("j: off %d", l.off)
	}
	press(m, "k")
	press(m, "G")
	if l.off != len(l.wrapped)+endPad-m.fileH() {
		t.Errorf("G: off %d", l.off)
	}
	press(m, "g")
	if l.off != 0 {
		t.Errorf("g: off %d", l.off)
	}
	press(m, "pgdown")
	if l.off != m.fileH() {
		t.Errorf("pgdown: off %d", l.off)
	}
	press(m, "?")
	if !m.help || len(m.stack) != 1 || l.off != m.fileH() {
		t.Errorf("help: %v, %d levels, off %d", m.help, len(m.stack), l.off)
	}
	m.help = false
	press(m, "esc")
	if len(m.stack) != 0 {
		t.Error("esc did not close the file")
	}
}

// AC14: opening, scrolling and resizing .json files changes nothing.
func TestReadOnlyJSON(t *testing.T) {
	m, root := jsonWorkspace(t, map[string]string{
		"a.json":    `{"a":[1,2,{"b":null}],"c":"` + strings.Repeat("x ", 100) + `"}`,
		"bad.json":  `{nope`,
		"deep.json": strings.Repeat("[", 5000) + strings.Repeat("]", 5000),
	})
	before := readTree(t, root)
	for _, rel := range []key{"docs/a.json", "docs/bad.json", "docs/deep.json"} {
		m.stack = nil
		feed(m, m.pushFile(rel))
		if m.top() == nil || m.top().kind == lvReading {
			t.Fatalf("%s did not open", rel)
		}
		for _, k := range []key{"j", "pgdown", "G", "g", "?"} {
			press(m, k)
			m.help = false
		}
		resize(m, 50, 20)
		resize(m, 100, 30)
	}
	press(m, "q")
	after := readTree(t, root)
	if len(before) != len(after) {
		t.Fatalf("file count %d -> %d", len(before), len(after))
	}
	for p, v := range before {
		if after[p] != v {
			t.Errorf("%s changed", p)
		}
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal(err)
	}
}

// hostileJSON is a .json file whose strings and keys hold hostile characters,
// as JSON escapes and raw where JSON allows. Built from runes and a backslash
// so no hostile byte sits in the source.
func hostileJSON() string {
	bs := string(rune(92))
	raw := hRlo + hLs + string(rune(0x7f)) + string(rune(0x85)) + string(rune(0x200b)) +
		string(rune(0xfeff)) + string(rune(0xe0041))
	esc := bs + "u001b" + "[31m" + bs + "u202e" + bs + "u0007" + bs + "u0000" + bs + "r" + bs + "u2028"
	return "{\n" +
		"  \"key " + raw + " " + esc + "\": \"value " + raw + " " + esc + "\",\n" +
		"  \"list\": [\"" + raw + "\", \"" + esc + "\", 1, true, null]\n" +
		"}\n"
}

// hostileBadJSON is invalid JSON holding raw hostile bytes.
func hostileBadJSON() string {
	return "{not json " + hEsc + "[31m" + hRlo + hBel + hNul + "\r" + hLs + string(rune(0x7f)) + string(rune(0x85)) + string(rune(0xfeff)) + "\n"
}

const prettyJSON = `{"name":"daiku","tags":["a","b",{"deep":[1,2.50,null,true]}],"empty":{},"none":[],"text":"a long string value that wraps in a narrow pane so that the indent is kept on every line","quote":"say \"hi\"\tand\\go"}`

// jsonGoldenCases are the .json golden files: next-mixed-json-<case>-<WxH>.
func jsonGoldenCases() []struct{ name, body string } {
	return []struct{ name, body string }{
		{"pretty", prettyJSON},
		{"hostile", hostileJSON()},
		{"invalid", "{\"a\": 1,}\n"},
		{"large", strings.Repeat("[", 5000) + strings.Repeat("]", 5000)},
	}
}

// TestJSONGoldens covers AC15 at the three sizes.
func TestJSONGoldens(t *testing.T) {
	for _, c := range jsonGoldenCases() {
		for _, sz := range detailSizes {
			name := fmt.Sprintf("next-mixed-json-%s-%dx%d", c.name, sz.w, sz.h)
			t.Run(name, func(t *testing.T) {
				root := copyFixture(t, "next-mixed")
				m := open(t, root, sz.w, sz.h)
				openMD(t, m, root, draftFile, "docs/"+c.name+".json", c.body)
				if l := m.top(); l.kind != lvFile || l.md {
					t.Fatalf("not a plain file level: %v", l.kind)
				}
				checkClean(t, name, m.View().Content)
				got := plain(m)
				checkWidths(t, name, got, sz.w, sz.h)
				checkGolden(t, name, got)
			})
		}
	}
}
