package state

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

func kindIs(t *testing.T, err error, want string) {
	t.Helper()
	if k, ok := errs.KindOf(err); !ok || k != want {
		t.Errorf("kind = %q, %v (err %v), want %q", k, ok, err, want)
	}
}

func TestStateFileKinds(t *testing.T) {
	for _, c := range []struct{ body, kind string }{
		{`{"changes":{`, "StateParse"},
		{`{"schema":99,"changes":{}}`, "StateSchema"},
		{`{"schema":1,"changes":{"1-x":{"phase":"a"}}}`, "StateNoLoop"},
		{`{"schema":1,"changes":{"1-x":{"loop":"zzz"}}}`, "StateUnknownLoop"},
	} {
		root, s := t.TempDir(), store()
		if err := os.WriteFile(s.StatePath(root), []byte(c.body), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := s.ReadChanges(root)
		kindIs(t, err, c.kind)
	}
	root, s := t.TempDir(), store()
	if err := os.Mkdir(s.StatePath(root), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := s.ReadChanges(root)
	kindIs(t, err, "CannotRead")
}

func TestUnknownChangeAndActiveKinds(t *testing.T) {
	root, s := t.TempDir(), store()
	_, err := s.Switch(root, "9-nope")
	kindIs(t, err, "UnknownChange")
	_, _, err = s.active(root)
	kindIs(t, err, "NoActiveChange")

	// A pointer at a name with no folder, and at one that is a file.
	if err := os.MkdirAll(filepath.Join(root, ".sample"), 0o755); err != nil {
		t.Fatal(err)
	}
	ptr := filepath.Join(root, ".sample", "active")
	if err := os.WriteFile(ptr, []byte("3-gone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = s.active(root)
	kindIs(t, err, "ActiveNoFolder")
	if err := os.MkdirAll(filepath.Join(root, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "specs", "3-gone"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = s.active(root)
	kindIs(t, err, "ActiveInvalid")
}

func TestLoopAndNameKinds(t *testing.T) {
	s := store()
	_, err := s.loopOf(Change{Name: "1-x", Loop: "zzz"})
	kindIs(t, err, "UnknownLoopFor")
	l, _ := s.loop(planLoop)
	_, err = s.relDir(Change{Name: "Bad Name"}, l)
	kindIs(t, err, "InvalidChangeName")
	l.Folder = func(Change) (string, error) { return "../x", nil }
	_, err = s.relDir(Change{Name: "1-x"}, l)
	kindIs(t, err, "ChangeFolderOutside")
}
