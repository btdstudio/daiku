//go:build unix

package testws

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Ports a_recording_stub_records_argv_and_cwd.
func TestARecordingStubRecordsArgvAndCwd(t *testing.T) {
	tmp := t.TempDir()
	record := filepath.Join(tmp, "rec")
	const env = `{"schema":1,"data":{}}`
	bin := RecordingStub(t, record, env)
	cmd := exec.Command(bin, "a b", "-x")
	cmd.Dir = tmp
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != env {
		t.Errorf("stdout = %q", got)
	}
	b, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if want := "--\na b\n-x\npwd:" + cwd + "\n"; string(b) != want {
		t.Errorf("record = %q, want %q", b, want)
	}
}
