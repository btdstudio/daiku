package cli

import (
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
)

func TestAttachedCode(t *testing.T) {
	for in, want := range map[int]int{-1: 1, 0: 0, 7: 7} {
		if got := attachedCode(in); got != want {
			t.Errorf("attachedCode(%d) = %d, want %d", in, got, want)
		}
	}
}

// TestExecHelperProcess runs the real Exec when re-run by TestExecPassesExitCode.
func TestExecHelperProcess(t *testing.T) {
	if os.Getenv("GO_EXEC_HELPER") != "1" {
		return
	}
	c := env.Cmd{Program: "/bin/sh", Args: []string{"-c", "exit 7"}}
	if runtime.GOOS == "windows" {
		c = env.Cmd{Program: "cmd", Args: []string{"/c", "exit 7"}}
	}
	code, err := realProcess{}.Exec(c)
	if err != nil {
		os.Exit(99)
	}
	os.Exit(code)
}

func TestExecPassesExitCode(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestExecHelperProcess$")
	cmd.Env = append(os.Environ(), "GO_EXEC_HELPER=1")
	err := cmd.Run()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() != 7 {
		t.Fatalf("exit = %v, want code 7", err)
	}
}

func TestExecRefusesDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows runs attached and allows Dir")
	}
	// A non-empty Dir fails before exec'ing, so the test process survives.
	if _, err := (realProcess{}).Exec(env.Cmd{Program: "/bin/sh", Dir: t.TempDir()}); err == nil {
		t.Fatal("want an error for a non-empty Dir")
	}
}
