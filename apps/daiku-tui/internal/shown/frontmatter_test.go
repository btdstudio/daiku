package shown

import (
	"strings"
	"testing"
)

func TestSplitFront(t *testing.T) {
	cases := []struct {
		name, in string
		front    []string
		body     string
		ok       bool
	}{
		{"lf", "---\na: 1\nb: 2\n---\nbody\n", []string{"a: 1", "b: 2"}, "body\n", true},
		{"crlf", "---\r\na: 1\r\n---\r\nbody\r\n", []string{"a: 1"}, "body\r\n", true},
		{"empty pair", "---\n---\nbody", nil, "body", true},
		{"empty pair no body", "---\n---\n", nil, "", true},
		{"close without newline", "---\na\n---", []string{"a"}, "", true},
		{"blank front line", "---\na\n\nb\n---\n", []string{"a", "", "b"}, "", true},
		{"no close", "---\na: 1\nbody\n", nil, "---\na: 1\nbody\n", false},
		{"first line has text", "--- x\na\n---\nbody", nil, "--- x\na\n---\nbody", false},
		{"front only", "---\nk: v\n---", []string{"k: v"}, "", true},
		{"not on line 1", "\n---\na\n---\nbody", nil, "\n---\na\n---\nbody", false},
		{"empty file", "", nil, "", false},
		{"marker no newline", "---", nil, "---", false},
		{"marker newline only", "---\n", nil, "---\n", false},
		{"closing has trailing space", "---\na\n--- \nb", nil, "---\na\n--- \nb", false},
	}
	for _, c := range cases {
		front, body, ok := splitFront([]byte(c.in))
		var got []string
		for _, l := range front {
			got = append(got, string(l))
		}
		if ok != c.ok || string(body) != c.body || strings.Join(got, "\x00") != strings.Join(c.front, "\x00") || len(got) != len(c.front) {
			t.Errorf("%s: got front %q body %q ok %v", c.name, got, body, ok)
		}
	}
}

func TestFrontLines(t *testing.T) {
	if got := frontLines(nil, 40); got != nil {
		t.Errorf("no front: %q", strs(got))
	}
	long := strings.Repeat("word ", 40)
	got := frontLines([][]byte{[]byte("k: v"), []byte(long), nil}, 40)
	if len(got) < 5 {
		t.Fatalf("too few lines: %q", strs(got))
	}
	if last := got[len(got)-1]; last.s != "" {
		t.Errorf("no closing empty line: %q", last.s)
	}
	for i, l := range got[:len(got)-1] {
		p := Plain(l.s)
		if !strings.HasPrefix(p, gutter) {
			t.Errorf("line %d lacks the gutter: %q", i, p)
		}
		if Width(l) > 40 {
			t.Errorf("line %d is %d wide", i, Width(l))
		}
		if !strings.Contains(l.s, "\x1b[2m") && !strings.Contains(l.s, "\x1b[") {
			t.Errorf("line %d not styled: %q", i, l.s)
		}
	}
	if Plain(got[0].s) != "│ k: v" {
		t.Errorf("first: %q", Plain(got[0].s))
	}
}

func TestFrontLinesEscapesAndNarrow(t *testing.T) {
	got := frontLines([][]byte{[]byte("a\x1b[2Jb\u202e")}, 20)
	for _, l := range got {
		p := Plain(l.s)
		if strings.ContainsAny(p, "\x1b\u202e") {
			t.Errorf("raw control: %q", p)
		}
	}
	if !strings.Contains(Plain(got[0].s), `\x1b`) {
		t.Errorf("escape not visible: %q", Plain(got[0].s))
	}
	for _, w := range []int{1, 2, 3} {
		for _, l := range frontLines([][]byte{[]byte("abcdef")}, w) {
			if Width(l) > w {
				t.Errorf("w %d: %q", w, l.s)
			}
		}
	}
}
