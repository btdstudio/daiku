package envtest

import (
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
)

func TestFakeRecordsAndReplies(t *testing.T) {
	e, p := New(t)
	if !e.Now().Equal(Now) {
		t.Errorf("Now = %v", e.Now())
	}
	if e.Dirs.Home == "" || e.Dirs.Config == "" {
		t.Errorf("Dirs = %+v", e.Dirs)
	}
	p.Reply(env.Output{Code: 0, Stdout: []byte("ok")})
	p.Reply(env.Output{Code: 3})
	out, err := e.Process.Output(env.Cmd{Program: "git", Args: []string{"status"}})
	if err != nil || string(out.Stdout) != "ok" {
		t.Fatalf("Output = %+v, %v", out, err)
	}
	code, err := e.Process.RunAttached(env.Cmd{Program: "gh"})
	if err != nil || code != 3 {
		t.Fatalf("RunAttached = %d, %v", code, err)
	}
	if len(p.Calls) != 2 || p.Calls[0].Program != "git" || p.Calls[1].Program != "gh" {
		t.Errorf("Calls = %+v", p.Calls)
	}
	if len(p.Attached) != 1 || p.Attached[0] != 1 {
		t.Errorf("Attached = %v", p.Attached)
	}
}
