package sidecar

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/internal/testws"
)

const okEnvelope = `{"schema":1,"data":{}}`

func at(path string) *Sidecar { return &Sidecar{Path: path} }

// message asserts an Internal envelope and returns its message.
func message(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	v := decode(t, raw)
	e, _ := v["error"].(map[string]any)
	if e["kind"] != "Internal" {
		t.Fatalf("want Internal, got %s", raw)
	}
	m, _ := e["message"].(string)
	return m
}

func TestResolveFromTakesTheEnvExactlyOrTheExeDir(t *testing.T) {
	dir := filepath.FromSlash("/x/bin")
	if got := ResolveFrom("/opt/my daiku", true, dir).Path; got != "/opt/my daiku" {
		t.Fatalf("set: %q", got)
	}
	empty := ResolveFrom("", true, dir)
	unset := ResolveFrom("", false, dir)
	if empty.Path != unset.Path {
		t.Fatalf("empty %q != unset %q", empty.Path, unset.Path)
	}
	want := "daiku"
	if runtime.GOOS == "windows" {
		want = "daiku.exe"
	}
	if unset.Path != filepath.Join(dir, want) {
		t.Fatalf("unset: %q", unset.Path)
	}
}

func TestAMissingPathIsInternalAndNamesIt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nope", "daiku")
	m := message(t, at(path).Run(dir, []string{"status"}))
	if !strings.HasPrefix(m, "daiku-desktop: no daiku sidecar at ") {
		t.Fatal(m)
	}
	if !strings.Contains(m, path) {
		t.Fatalf("%s does not name %s", m, path)
	}
}

func TestTheRealBinaryAnswers(t *testing.T) {
	ws := testws.New(t)
	v := decode(t, at(testws.Daiku()).Run(ws.Root(), []string{"status", "--json", "--escape"}))
	if v["schema"] != float64(1) {
		t.Fatalf("schema: %v", v)
	}
	if _, ok := v["data"]; !ok {
		t.Fatalf("no data: %v", v)
	}
}

// A leading-dash path never answers Usage.
func TestADashPathAgainstTheRealBinaryIsNotUsage(t *testing.T) {
	ws := testws.New(t)
	v := decode(t, at(testws.Daiku()).Run(ws.Root(), []string{"read", "--json", "--escape", "-x"}))
	if e, _ := v["error"].(map[string]any); e["kind"] == "Usage" {
		t.Fatalf("Usage: %v", v)
	}
}
