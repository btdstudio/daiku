package fixtures

import (
	"bytes"
	"testing"
)

func TestRoundTrips(t *testing.T) {
	for _, b := range [][]byte{
		{},
		[]byte("plain\n"),
		[]byte("Caf\xe9 \xff\xfe\n"),
		[]byte(`back\slash \x41 stays`),
		[]byte("\xc3\xa9 valid, \xc3 cut"),
		{0x00, 0x7f, 0x80},
	} {
		e := Escape(b)
		got, err := Unescape(e)
		if err != nil || !bytes.Equal(got, b) {
			t.Errorf("%q: escaped %q, back %q, %v", b, e, got, err)
		}
	}
	if got := Escape([]byte("Caf\xe9\\")); got != `Caf\xe9\\` {
		t.Errorf("escape: %q", got)
	}
	if got := Escape([]byte("é")); got != "é" {
		t.Errorf("escape: %q", got)
	}
}

func TestBadEscapesAreRefused(t *testing.T) {
	for _, text := range []string{`\n`, `\x4`, `\xzz`, `end\`, `\u0041`} {
		if _, err := Unescape(text); err == nil {
			t.Errorf("%q: want an error", text)
		}
	}
}
