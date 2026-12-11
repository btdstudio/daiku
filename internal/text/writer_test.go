package text

import (
	"bytes"
	"testing"
)

func through(t *testing.T, writes ...string) string {
	t.Helper()
	var out bytes.Buffer
	w := NewWriter(&out)
	for _, c := range writes {
		n, err := w.Write([]byte(c))
		if err != nil || n != len(c) {
			t.Fatalf("Write(%q) = %d, %v", c, n, err)
		}
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestWriterFieldEscapesLineBreaksToo(t *testing.T) {
	if got := Display("/srv/a\nb", Field); got != `/srv/a\nb` {
		t.Error(got)
	}
	if got := Display("https://h/x\u202e", Field); got != `https://h/x\u202e` {
		t.Error(got)
	}
	if got := Display("C:\\src\tapi", Field); got != "C:\\src\tapi" {
		t.Error(got)
	}
}

func TestWriterCleanTextPassesThrough(t *testing.T) {
	if got := through(t, "S-0001  Fix login\n", "\tok\n"); got != "S-0001  Fix login\n\tok\n" {
		t.Error(got)
	}
}

func TestWriterEscapesWhatATerminalActsOn(t *testing.T) {
	if got := through(t, "Fix \x1b[2J login\n"); got != "Fix \\x1b[2J login\n" {
		t.Error(got)
	}
	if got := through(t, "a\x9bb\n"); got != "a\\x9bb\n" {
		t.Error(got)
	}
}

func TestWriterCharSplitAcrossWritesIsJudgedWhole(t *testing.T) {
	if got := through(t, "x\xe2", "\x80", "\xae y"); got != `x\u202e y` {
		t.Error(got)
	}
	if got := through(t, "caf\xc3", "\xa9\n"); got != "caf\u00e9\n" {
		t.Error(got)
	}
}

func TestWriterCRLFSplitAcrossWritesIsKept(t *testing.T) {
	if got := through(t, "line\r", "\nnext"); got != "line\r\nnext" {
		t.Error(got)
	}
	if got := through(t, "a\r", "b"); got != `a\rb` {
		t.Error(got)
	}
}

func TestWriterTailIsEmittedAsFinal(t *testing.T) {
	if got := through(t, "end\r"); got != `end\r` {
		t.Error(got)
	}
	if got := through(t, "cut\xe6\xbc"); got != `cut\xe6\xbc` {
		t.Error(got)
	}
}
