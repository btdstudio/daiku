package state

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// On Windows these roots hold backslashes, so a message that shows the native
// path fails the checks below. On other systems they pin the shown form.

func slashedRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "a")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestStateMessagesShowSlashedPaths(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"parse", `{`, "cannot parse "},
		{"schema", `{"schema":99,"changes":{}}`, "sample: "},
		{"no loop", `{"schema":1,"changes":{"1-x":{"phase":"intake","status":"draft","gates":{"intake":"draft"},"sources":[]}}}`, "sample: "},
		{"unknown loop", `{"schema":1,"changes":{"1-x":{"loop":"gone","phase":"intake","status":"draft","gates":{"intake":"draft"},"sources":[]}}}`, "sample: "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root, s := slashedRoot(t), store()
			if err := os.WriteFile(s.StatePath(root), []byte(c.body), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := s.ReadChanges(root)
			if want := c.want + filepath.ToSlash(s.StatePath(root)); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err = %v, want it to hold %q", err, want)
			}
		})
	}
}

func TestSeedExistsShowsSlashedPath(t *testing.T) {
	root, s := slashedRoot(t), store()
	if _, err := s.Seed(root, "1-x", planLoop, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	_, err := s.Seed(root, "1-x", planLoop, SeedOptions{})
	if want := "already exists in " + filepath.ToSlash(s.StatePath(root)); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want it to hold %q", err, want)
	}
}

func TestStateReadErrorsShowSlashedPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file read as a folder does not fail the same way on Windows")
	}
	root, s := slashedRoot(t), store()
	if err := os.WriteFile(filepath.Join(root, "specs"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := s.NextID(root, planLoop)
	if want := "cannot read " + filepath.ToSlash(filepath.Join(root, "specs")); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want it to hold %q", err, want)
	}
	root = slashedRoot(t)
	if err := os.Mkdir(s.StatePath(root), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = s.ReadChanges(root)
	if want := "cannot read " + filepath.ToSlash(s.StatePath(root)); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want it to hold %q", err, want)
	}
}
