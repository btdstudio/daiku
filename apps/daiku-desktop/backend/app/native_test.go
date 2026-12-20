package app

import (
	"errors"
	"testing"
)

type fakeShell struct {
	picked  string
	pickErr error
	clip    string
	hasClip bool
	writeOK bool
	opened  []string
	openErr error
}

func (f *fakeShell) PickFolder() (string, error) { return f.picked, f.pickErr }
func (f *fakeShell) ReadText() (string, bool)    { return f.clip, f.hasClip }
func (f *fakeShell) WriteText(s string) bool {
	if !f.writeOK {
		return false
	}
	f.clip, f.hasClip = s, true
	return true
}
func (f *fakeShell) Open(u string) error { f.opened = append(f.opened, u); return f.openErr }

func TestOpenURLAcceptsHTTPS(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.com/a?b": "https://example.com/a?b",
		"HTTPS://Example.com":     "https://Example.com",
	} {
		f := &fakeShell{}
		d := &Desktop{}
		SetShell(d, f)
		if err := d.OpenURL(in); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if len(f.opened) != 1 || f.opened[0] != want {
			t.Fatalf("%q opened %v, want %q", in, f.opened, want)
		}
	}
}

func TestOpenURLRefusesTheRest(t *testing.T) {
	for _, in := range []string{
		"http://example.com", "file:///etc/passwd", "javascript:alert(1)",
		"mailto:a@b.c", "data:text/html,x", "/relative/path", "example.com",
		"https://", "https://user:pw@host", "https://user@host", "%zz",
	} {
		f := &fakeShell{}
		d := &Desktop{}
		SetShell(d, f)
		if err := d.OpenURL(in); err == nil {
			t.Errorf("%q: want a refusal", in)
		}
		if len(f.opened) != 0 {
			t.Errorf("%q opened %v", in, f.opened)
		}
	}
}

func TestOpenFolder(t *testing.T) {
	d := &Desktop{}
	SetShell(d, &fakeShell{picked: "/some/dir"})
	if got, err := d.OpenFolder(); err != nil || got != "/some/dir" {
		t.Fatalf("got %q, %v", got, err)
	}
	SetShell(d, &fakeShell{})
	if got, err := d.OpenFolder(); err != nil || got != "" {
		t.Fatalf("cancel: got %q, %v", got, err)
	}
	boom := errors.New("boom")
	SetShell(d, &fakeShell{pickErr: boom})
	if _, err := d.OpenFolder(); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

func TestClipboardRoundTrip(t *testing.T) {
	d := &Desktop{}
	SetShell(d, &fakeShell{writeOK: true})
	if got := d.ClipboardRead(); got != "" {
		t.Fatalf("empty: got %q", got)
	}
	if err := d.ClipboardWrite("hi"); err != nil {
		t.Fatal(err)
	}
	if got := d.ClipboardRead(); got != "hi" {
		t.Fatalf("got %q", got)
	}
	SetShell(d, &fakeShell{})
	if err := d.ClipboardWrite("x"); err == nil {
		t.Fatal("want an error when SetText fails")
	}
}

func TestHelpersAreSafeWithNoShell(t *testing.T) {
	d := &Desktop{}
	if _, err := d.OpenFolder(); err == nil {
		t.Error("OpenFolder: want an error")
	}
	if got := d.ClipboardRead(); got != "" {
		t.Errorf("ClipboardRead: %q", got)
	}
	if err := d.ClipboardWrite("x"); err == nil {
		t.Error("ClipboardWrite: want an error")
	}
	if err := d.OpenURL("https://example.com"); err == nil {
		t.Error("OpenURL: want an error")
	}
}
