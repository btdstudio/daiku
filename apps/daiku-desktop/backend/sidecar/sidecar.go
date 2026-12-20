package sidecar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// ReadTimeout is how long a read may run before the app kills it.
const ReadTimeout = 10 * time.Second

// drain is how long to wait for the pipes after the child has ended.
const drain = time.Second

// Sidecar is where the daiku binary is. It is resolved once and never
// searched on PATH.
type Sidecar struct {
	Path string
}

// Resolve is DAIKU_BIN, else the daiku beside this executable.
func Resolve() *Sidecar {
	exeDir := "."
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	env, set := os.LookupEnv("DAIKU_BIN")
	return ResolveFrom(env, set, exeDir)
}

// ResolveFrom takes env (DAIKU_BIN) and whether it was set. Set and non-empty,
// it is kept exactly as given; a path that isn't absolute is refused when run.
func ResolveFrom(env string, set bool, exeDir string) *Sidecar {
	if set && env != "" {
		return &Sidecar{Path: env}
	}
	name := "daiku"
	if runtime.GOOS == "windows" {
		name = "daiku.exe"
	}
	return &Sidecar{Path: filepath.Join(exeDir, name)}
}

// Run runs `daiku <args>` with root as the working directory and returns the
// envelope it prints. A timeout, a bad envelope and a Usage failure come back
// as Internal.
func (s *Sidecar) Run(root string, args []string) json.RawMessage {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	if !filepath.IsAbs(s.Path) {
		return Internal("daiku-desktop: DAIKU_BIN must be an absolute path: " + s.Path)
	}
	if _, err := os.Stat(s.Path); err != nil {
		return s.missing()
	}
	ctx, cancel := context.WithTimeout(context.Background(), ReadTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.Path, args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = drain
	if err := cmd.Start(); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return s.missing()
		}
		return fail(command, "could not start: "+err.Error())
	}
	err := cmd.Wait()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fail(command, fmt.Sprintf("timed out after %d s", int(ReadTimeout.Seconds())))
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) && !errors.Is(err, exec.ErrWaitDelay) {
		return fail(command, "wait failed: "+err.Error())
	}
	return check(command, cmd.ProcessState.String(), stdout.Bytes())
}

func (s *Sidecar) missing() json.RawMessage {
	return Internal("daiku-desktop: no daiku sidecar at " + s.Path)
}

func fail(command, cause string) json.RawMessage {
	return Internal("daiku-desktop: daiku " + command + " " + cause)
}

// check returns the one envelope in stdout, or an Internal naming what is wrong.
func check(command, state string, stdout []byte) json.RawMessage {
	bad := func(cause string) json.RawMessage {
		return fail(command, cause+" ("+state+")")
	}
	if len(bytes.TrimSpace(stdout)) == 0 {
		return bad("printed nothing")
	}
	dec := json.NewDecoder(bytes.NewReader(stdout))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return bad("printed something that isn't JSON")
	}
	if dec.InputOffset() < int64(len(bytes.TrimRight(stdout, " \t\r\n"))) {
		return bad("printed more than one JSON value")
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return bad("printed an envelope of the wrong shape")
	}
	var fail struct {
		Kind    json.RawMessage `json:"kind"`
		Message json.RawMessage `json:"message"`
	}
	_, hasData := obj["data"]
	hasErr := json.Unmarshal(obj["error"], &fail) == nil && len(fail.Kind) > 0 && fail.Kind[0] == '"'
	if string(bytes.TrimSpace(obj["schema"])) != "1" || (!hasData && !hasErr) {
		return bad("printed an envelope of the wrong shape")
	}
	var kind string
	if hasErr && json.Unmarshal(fail.Kind, &kind) == nil && kind == "Usage" {
		var message string
		_ = json.Unmarshal(fail.Message, &message)
		return Internal("daiku-desktop: bad daiku command: " + message)
	}
	return bytes.TrimSpace(raw)
}
