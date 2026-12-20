//go:build unix

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/internal/testws"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/sidecar"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
)

// A literal backslash-x1b and a real ESC both show as `a\x1bb.md`.
func TestReadArtifactRefusesTwoFilesWithOneEscapedPath(t *testing.T) {
	r := newRig(t)
	change := r.ChangeNew("Auth")
	r.Put(fmt.Sprintf(`plan/01_research/%s/a\x1bb.md`, change), []byte("one"))
	r.Put(fmt.Sprintf("plan/01_research/%s/a\x1bb.md", change), []byte("two"))
	v := r.readArtifact(t, change, fmt.Sprintf(`plan/01_research/%s/a\x1bb.md`, change))
	if get(v, "error", "kind") != "AmbiguousArtifact" || has(v, "data") {
		t.Fatalf("%v", v)
	}
}

// Hostile strings are single argv elements, run by nothing.
func TestPageStringsReachTheSidecarAsExactArgv(t *testing.T) {
	tmp := t.TempDir()
	record := filepath.Join(tmp, "rec")
	bin := testws.RecordingStub(t, record, `{"schema":1,"data":""}`)
	root, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	store := viewstate.Isolated()
	store.Allow(root)
	d := NewDesktop(&sidecar.Sidecar{Path: bin}, store)
	hostile := []string{"a b", `it's "q"`, "x; touch pwned", "$(touch pwned)", "-rf", "--json"}
	want := ""
	for _, h := range hostile {
		d.ReadArtifact(root, h, h)
		d.ReadTicket(root, h)
		d.ReadText(root, h)
		want += fmt.Sprintf("--\nread\n--json\n--escape\n--change\n%[1]s\n%[1]s\npwd:%[2]s\n"+
			"--\nread\n--json\n--escape\n--ticket\n%[1]s\npwd:%[2]s\n"+
			"--\nread\n--json\n--escape\n%[1]s\npwd:%[2]s\n", h, root)
	}
	got, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(root, "pwned")); err == nil {
		t.Fatal("a hostile string ran")
	}
}
