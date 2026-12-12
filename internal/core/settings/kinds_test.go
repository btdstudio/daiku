package settings

import (
	"path/filepath"
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

func wantKind(t *testing.T, err error, kind string) {
	t.Helper()
	if got, ok := errs.KindOf(err); !ok || got != kind {
		t.Errorf("kind = %q, %v (err %v), want %q", got, ok, err, kind)
	}
}

func TestSettingsKinds(t *testing.T) {
	dir := t.TempDir()
	bad, arr := filepath.Join(dir, "bad.json"), filepath.Join(dir, "arr.json")
	writeJSON(t, bad, `{nope`)
	writeJSON(t, arr, `[]`)
	_, err := spec().ReadIfExists(bad)
	wantKind(t, err, "SettingsParse")
	_, err = spec().ReadIfExists(arr)
	wantKind(t, err, "SettingsNotObject")
	_, err = spec().ReadIfExists(dir)
	wantKind(t, err, "Io")
	wantKind(t, CheckGates("sample", "x"), "InvalidGates")
	wantKind(t, CheckVCS("sample", "x"), "InvalidVcs")
	_, err = VCSOf("sample", map[string]any{"vcs": 3})
	wantKind(t, err, "InvalidVcs")
}
