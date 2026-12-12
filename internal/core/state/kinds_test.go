package state

import (
	"bytes"
	"fmt"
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

// TestMessagesReadProblemSemicolonRemedy pins the full text of the messages
// that give a remedy after a semicolon.
func TestMessagesReadProblemSemicolonRemedy(t *testing.T) {
	write := func(t *testing.T, root string, rel, body string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const recorded = `{"schema":1,"changes":{"3-x":{"loop":"plan"}}}`
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, root string)
		want  string
	}{
		{"unrecorded folder is a file", func(t *testing.T, root string) {
			write(t, root, ".sample/active", "3-x\n")
			write(t, root, "specs/3-x", "")
		}, `sample: active change "3-x" isn't a valid change folder; run ` + "`sample switch <change>`"},
		{"unrecorded, no folder", func(t *testing.T, root string) {
			write(t, root, ".sample/active", "3-x\n")
		}, `sample: active change "3-x" has no folder; run ` + "`sample switch <change>`"},
		{"recorded, invalid name", func(t *testing.T, root string) {
			write(t, root, ".sample/active", "Bad Name\n")
			write(t, root, "STATE.json", `{"schema":1,"changes":{"Bad Name":{"loop":"plan"}}}`)
		}, `sample: active change "Bad Name" isn't a valid change folder; run ` + "`sample switch <change>`"},
		{"recorded, no folder", func(t *testing.T, root string) {
			write(t, root, ".sample/active", "3-x\n")
			write(t, root, "STATE.json", recorded)
		}, `sample: active change "3-x" has no folder specs/3-x/; run ` + "`sample switch <change>`"},
		{"recorded, folder is a file", func(t *testing.T, root string) {
			write(t, root, ".sample/active", "3-x\n")
			write(t, root, "STATE.json", recorded)
			write(t, root, "specs/3-x", "")
		}, `sample: active change "3-x" isn't a valid change folder; run ` + "`sample switch <change>`"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, s := t.TempDir(), store()
			c.setup(t, root)
			_, _, err := s.active(root)
			if err == nil || err.Error() != c.want {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}

	t.Run("newer schema", func(t *testing.T) {
		root, s := t.TempDir(), store()
		write(t, root, "STATE.json", `{"schema":99,"changes":{}}`)
		_, err := s.ReadChanges(root)
		want := fmt.Sprintf("sample: %s has schema 99, newer than this version supports (%d); upgrade sample", filepath.ToSlash(s.StatePath(root)), Schema)
		if err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
	})

	t.Run("not in a git repo", func(t *testing.T) {
		root, s := t.TempDir(), store()
		s.Commit = true
		var warn bytes.Buffer
		s.Warn = &warn
		if err := s.commit(root, "m", nil); err != nil {
			t.Fatal(err)
		}
		want := "warning: " + filepath.ToSlash(root) + ` is not in a git repo, so this state change was not committed; set "vcs": "none" if this workspace is meant to be local` + "\n"
		if warn.String() != want {
			t.Errorf("warning = %q, want %q", warn.String(), want)
		}
	})
}
