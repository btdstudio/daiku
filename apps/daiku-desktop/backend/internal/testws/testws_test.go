package testws

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	if err := Setup(); err != nil {
		fmt.Fprintln(os.Stderr, "testws:", err)
		os.Exit(1)
	}
	code := m.Run()
	Cleanup()
	os.Exit(code)
}

// Ports the_sidecar_answers_status_in_a_workspace.
func TestTheSidecarAnswersStatusInAWorkspace(t *testing.T) {
	ws := New(t)
	v := ws.JSON("status")
	if v["schema"] != float64(1) {
		t.Errorf("schema = %v: %v", v["schema"], v)
	}
	if _, ok := v["data"]; !ok {
		t.Errorf("no data: %v", v)
	}
}

// Ports workspace_helpers_build_changes_repos_and_tickets.
func TestWorkspaceHelpersBuildChangesReposAndTickets(t *testing.T) {
	ws := New(t)
	change := ws.ChangeNew("Auth")
	ws.Gate("intake", "await-approval")
	ws.RepoAdd("api")
	ws.TicketNew("Fix typo", "api")
	ws.Put("notes/a.md", []byte("hi"))
	got, err := os.ReadFile(filepath.Join(ws.Root(), "notes/a.md"))
	if err != nil || string(got) != "hi" {
		t.Fatalf("put: %q, %v", got, err)
	}
	v := ws.JSON("tickets", "list")
	tickets := v["data"].(map[string]any)["tickets"].([]any)
	if tickets[0].(map[string]any)["title"] != "Fix typo" {
		t.Errorf("tickets = %v", v)
	}
	v = ws.JSON("artifacts", change)
	if _, ok := v["data"].(map[string]any)["artifacts"].([]any); !ok {
		t.Errorf("artifacts = %v", v)
	}
}
