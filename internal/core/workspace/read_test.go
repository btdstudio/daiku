package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// What isn't special reads as os.ReadFile would.
func TestReadFileOrdinary(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{"file": file, "folder": dir, "missing": filepath.Join(dir, "none")}
	if link := filepath.Join(dir, "link"); os.Symlink("file", link) == nil {
		paths["link"] = link
	}
	for name, path := range paths {
		if err := CheckRegular(path); err != nil {
			t.Errorf("%s: CheckRegular = %v", name, err)
		}
		want, wantErr := os.ReadFile(path)
		got, err := ReadFile(path)
		if string(got) != string(want) || (err == nil) != (wantErr == nil) ||
			(err != nil && err.Error() != wantErr.Error()) || errors.Is(err, fs.ErrNotExist) != errors.Is(wantErr, fs.ErrNotExist) {
			t.Errorf("%s: ReadFile = %q, %v; os.ReadFile = %q, %v", name, got, err, want, wantErr)
		}
	}
}
