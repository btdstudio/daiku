//go:build unix

package testws

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Stub writes a `#!/bin/sh` script named daiku, mode 0755, in its own temp
// folder and returns its path.
func Stub(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "daiku")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// RecordingStub is a stub that appends its argv (one per line, after a `--`
// marker line) and its working directory to record, then prints envelope.
func RecordingStub(t *testing.T, record, envelope string) string {
	t.Helper()
	return Stub(t, fmt.Sprintf(
		"{ echo '--'; for a in \"$@\"; do printf '%%s\\n' \"$a\"; done; echo \"pwd:$(pwd -P)\"; } >> '%s'\ncat <<'EOF_ENVELOPE'\n%s\nEOF_ENVELOPE",
		record, envelope))
}
