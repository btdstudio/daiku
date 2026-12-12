package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
)

func TestEnvOutputOfGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is missing")
	}
	out, err := Env.Process.Output(env.Cmd{Program: "git", Args: []string{"--version"}})
	if err != nil || out.Code != 0 || len(out.Stdout) == 0 {
		t.Fatalf("Output = %+v, %v", out, err)
	}
}

func TestEnvMissingProgramIsAnError(t *testing.T) {
	if _, err := Env.Process.Output(env.Cmd{Program: "daiku-no-such-program"}); err == nil {
		t.Fatal("want an error")
	}
	if _, err := Env.Process.RunAttached(env.Cmd{Program: "daiku-no-such-program"}); err == nil {
		t.Fatal("want an error from RunAttached")
	}
}

func TestEnvNonZeroExitIsACodeNotAnError(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is missing")
	}
	out, err := Env.Process.Output(env.Cmd{Program: "git", Args: []string{"no-such-subcommand"}})
	if err != nil || out.Code == 0 {
		t.Fatalf("Output = %+v, %v", out, err)
	}
}

func TestEnvHonoursDirAndEnv(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is missing")
	}
	dir := t.TempDir()
	if out, err := Env.Process.Output(env.Cmd{Program: "git", Args: []string{"init", "--quiet"}, Dir: dir}); err != nil || out.Code != 0 {
		t.Fatalf("init = %+v, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatalf("git ran outside Dir: %v", err)
	}
	out, err := Env.Process.Output(env.Cmd{Program: "git", Args: []string{"config", "--get", "daiku.test"}, Dir: dir,
		Env: []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=daiku.test", "GIT_CONFIG_VALUE_0=yes"}})
	if err != nil || string(out.Stdout) != "yes\n" {
		t.Fatalf("env not passed: %+v, %v (%s)", out, err, runtime.GOOS)
	}
}
