package app

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/settings"
)

const testThemes = `["daiku-dark","daiku-light"]`

// emits records what the app sends to the page.
type emits struct {
	mu    sync.Mutex
	names []string
}

func (e *emits) emit(name string, _ ...any) bool {
	e.mu.Lock()
	e.names = append(e.names, name)
	e.mu.Unlock()
	return true
}

func (e *emits) got() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.names)
}

func TestSettingsLoadWithNoDirGivesDefaults(t *testing.T) {
	d := NewDesktop(nil, nil)
	SetConfig(d, Config{Themes: []byte(testThemes)})
	got := d.SettingsLoad()
	if want := settings.Defaults(); got.Theme != want.Theme || got.FontSize != want.FontSize || len(got.Warnings) != 0 {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestSettingsLoadReadsTheDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, settings.File), []byte(`{"theme":"daiku-light"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d := NewDesktop(nil, nil)
	SetConfig(d, Config{Themes: []byte(testThemes), Dir: dir})
	if got := d.SettingsLoad(); got.Theme != "daiku-light" {
		t.Errorf("theme %q", got.Theme)
	}
}

func TestSetConfigPanicsOnBadThemes(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	SetConfig(NewDesktop(nil, nil), Config{Themes: []byte("nope")})
}

func TestFontFacesRefusesAnUnsafeFamily(t *testing.T) {
	d := NewDesktop(nil, nil)
	if _, err := d.FontFaces("a;b"); err == nil {
		t.Error("FontFaces accepted a;b")
	}
	if _, err := d.FontFace("a;b", 0); err == nil {
		t.Error("FontFace accepted a;b")
	}
}

func TestWatchSettingsWithNoDirDoesNothing(t *testing.T) {
	d := NewDesktop(nil, nil)
	WatchSettings(d)
	if d.settingsWatch != nil {
		t.Error("a watcher started")
	}
}

func TestSettingsChangedIsEmittedByName(t *testing.T) {
	dir := t.TempDir()
	d := NewDesktop(nil, nil)
	SetConfig(d, Config{Themes: []byte(testThemes), Dir: dir})
	e := &emits{}
	SetEmitter(d, e.emit)
	WatchSettings(d)
	defer StopWatchers(d)
	if d.settingsWatch == nil {
		t.Fatal("no watcher")
	}
	if err := os.WriteFile(filepath.Join(dir, settings.File), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(e.got()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := e.got(); len(got) == 0 || got[0] != "settings-changed" {
		t.Errorf("emits %v", got)
	}
}

func TestWatchSettingsStartFailureIsLoggedAndTheAppGoesOn(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	d := NewDesktop(nil, nil)
	SetConfig(d, Config{Themes: []byte(testThemes), Dir: filepath.Join(f, "sub")})
	WatchSettings(d)
	if d.settingsWatch != nil {
		t.Error("a watcher started")
	}
	if !strings.Contains(buf.String(), "settings watcher not started") {
		t.Errorf("log %q", buf.String())
	}
	// A path under a file is not "missing": Load says it can't be read, and
	// still gives the defaults.
	got := d.SettingsLoad()
	if want := settings.Defaults(); got.Theme != want.Theme || got.FontSize != want.FontSize {
		t.Errorf("got %+v, want defaults", got)
	}
	if len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "can't be read") {
		t.Errorf("warnings %q", got.Warnings)
	}
	StopWatchers(d)
}
