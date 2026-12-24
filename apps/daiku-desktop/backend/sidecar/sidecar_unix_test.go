//go:build unix

package sidecar

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/internal/testws"
)

const okEnvelope = `{"schema":1,"data":{}}`

// A bare or relative DAIKU_BIN is never run or searched on PATH.
func TestARelativeDaikuBinIsRefusedAndNothingSpawns(t *testing.T) {
	record := filepath.Join(t.TempDir(), "rec")
	// A stub named daiku in the root, which ./daiku would run.
	decoy := testws.RecordingStub(t, record, okEnvelope)
	root := filepath.Dir(decoy)
	for _, bin := range []string{"daiku", "./daiku"} {
		sc := ResolveFrom(bin, true, "/x")
		if sc.Path != bin {
			t.Fatalf("path %q", sc.Path)
		}
		got := message(t, sc.Run(root, []string{"status"}))
		if want := "daiku-desktop: DAIKU_BIN must be an absolute path: " + bin; got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	if _, err := os.Stat(record); err == nil {
		t.Fatal("the decoy ran")
	}
}

func TestTheStubGetsArgvAndCwdExactly(t *testing.T) {
	tmp := t.TempDir()
	record := filepath.Join(tmp, "rec")
	bin := testws.RecordingStub(t, record, okEnvelope)
	root, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	v := decode(t, at(bin).Run(root, []string{"read", "a b", "-x", "$(y)"}))
	if d, _ := v["data"].(map[string]any); d == nil || len(d) != 0 {
		t.Fatalf("data: %v", v)
	}
	got, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("--\nread\na b\n-x\n$(y)\npwd:%s\n", root); string(got) != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

// Each bad outcome is an Internal naming the cause.
func TestBadOutcomesAreInternal(t *testing.T) {
	root := t.TempDir()

	plain := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(plain, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(plain, 0o644); err != nil {
		t.Fatal(err)
	}
	if m := message(t, at(plain).Run(root, []string{"status"})); !strings.Contains(m, "could not start") {
		t.Fatal(m)
	}

	for _, c := range []struct{ body, want string }{
		{"exit 0", "printed nothing"},
		{"echo 'not json'", "isn't JSON"},
		{"echo '{}'", "wrong shape"},
		{`echo '{"schema":2,"data":{}}'`, "wrong shape"},
		{`echo '{"schema":1,"error":{"kind":3}}'`, "wrong shape"},
		{`echo '{"schema":1,"data":1}{"schema":1,"data":2}'`, "more than one"},
		{"kill -9 $$", "signal"},
	} {
		m := message(t, at(testws.Stub(t, c.body)).Run(root, []string{"status"}))
		if !strings.HasPrefix(m, "daiku-desktop: daiku status ") {
			t.Fatalf("%s: %s", c.body, m)
		}
		if !strings.Contains(m, c.want) {
			t.Fatalf("%s: %s", c.body, m)
		}
	}
}

func TestAValidFailurePassesThroughWhateverTheExitCode(t *testing.T) {
	root := t.TempDir()
	env := `{"schema":1,"error":{"kind":"UnknownChange","message":"no"}}`
	raw := at(testws.Stub(t, "echo '"+env+"'\nexit 1")).Run(root, []string{"artifacts", "x"})
	if string(raw) != env {
		t.Fatalf("not unchanged: %s", raw)
	}
	// A success envelope with a failing exit code is returned too.
	raw = at(testws.Stub(t, "echo '"+okEnvelope+"'\nexit 3")).Run(root, []string{"status"})
	if string(raw) != okEnvelope {
		t.Fatalf("not unchanged: %s", raw)
	}
}

func TestUsageBecomesInternal(t *testing.T) {
	root := t.TempDir()
	env := `{"schema":1,"error":{"kind":"Usage","message":"unknown flag -x"}}`
	m := message(t, at(testws.Stub(t, "echo '"+env+"'\nexit 2")).Run(root, []string{"read", "-x"}))
	if want := "daiku-desktop: bad daiku command: unknown flag -x"; m != want {
		t.Fatalf("got %q", m)
	}
}

// A hung child is killed in about 10 s, and another root answers meanwhile.
func TestAHungReadTimesOutAndDoesNotBlockAnotherRoot(t *testing.T) {
	t.Parallel()
	hangRoot := t.TempDir()
	pidfile := filepath.Join(hangRoot, "pid")
	hang := testws.Stub(t, fmt.Sprintf("echo $$ > '%s'\nexec sleep 60", pidfile))
	quick := testws.Stub(t, "echo '"+okEnvelope+"'")
	started := time.Now()
	var wg sync.WaitGroup
	var hung []byte
	wg.Add(1)
	go func() {
		defer wg.Done()
		hung = at(hang).Run(hangRoot, []string{"status"})
	}()
	time.Sleep(500 * time.Millisecond)
	v := decode(t, at(quick).Run(t.TempDir(), []string{"status"}))
	if _, ok := v["data"]; !ok {
		t.Fatalf("no data: %v", v)
	}
	if time.Since(started) >= 5*time.Second {
		t.Fatal("the other root waited on the hung one")
	}
	wg.Wait()
	took := time.Since(started)
	if want := "daiku-desktop: daiku status timed out after 10 s"; message(t, hung) != want {
		t.Fatalf("got %q", message(t, hung))
	}
	if took < 9*time.Second || took >= 15*time.Second {
		t.Fatalf("took %v", took)
	}
	// The child was killed and reaped: its pid is gone.
	b, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err == nil {
		t.Fatalf("pid %d still alive", pid)
	}
}

// No daiku on PATH or in the workspace is ever run.
func TestADaikuInTheRootIsNeverRun(t *testing.T) {
	tmp := t.TempDir()
	record := filepath.Join(tmp, "rec")
	decoy := testws.RecordingStub(t, record, okEnvelope)
	root := filepath.Dir(decoy)
	// A sidecar path that doesn't exist, run from a root holding a daiku.
	m := message(t, at(filepath.Join(tmp, "elsewhere", "daiku")).Run(root, []string{"status"}))
	if !strings.Contains(m, "no daiku sidecar at") {
		t.Fatal(m)
	}
	if _, err := os.Stat(record); err == nil {
		t.Fatal("the decoy ran")
	}
	// Resolution lands beside the executable, not on PATH or in the root.
	m = message(t, ResolveFrom("", false, tmp).Run(root, []string{"status"}))
	if !strings.Contains(m, "no daiku sidecar at") {
		t.Fatal(m)
	}
	if _, err := os.Stat(record); err == nil {
		t.Fatal("the decoy ran")
	}
}
