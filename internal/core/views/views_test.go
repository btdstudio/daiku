package views

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/jsonout"
)

func render(t *testing.T, v any) string {
	t.Helper()
	var b bytes.Buffer
	if err := jsonout.Write(&b, jsonout.Ok(v, nil)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func put(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStatusEmptyWorkspaceShape(t *testing.T) {
	root := t.TempDir()
	put(t, root, ".daiku/settings.json", `{"vcs":"none"}`)
	b, warns, err := Status(root, env.Env{})
	if err != nil || len(warns) != 0 {
		t.Fatal(err, warns)
	}
	got := render(t, b)
	for _, want := range []string{`"vcs": "none"`, `"active": null`, `"noChanges": true`, `"plans": []`, `"builds": []`, `"closedBuilds": []`, `"planPhases": [`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
}

func TestStatusBoardAndPlan(t *testing.T) {
	root := t.TempDir()
	put(t, root, ".daiku/settings.json", `{"vcs":"none"}`)
	put(t, root, "plan/specs/1-a/.keep", "")
	put(t, root, "STATE.json", `{"schema":1,"changes":{"1-a":{"loop":"plan","phase":"intake","status":"draft","gates":{},"sources":[]}}}`)
	b, _, err := Status(root, env.Env{})
	if err != nil || len(b.Plans) != 1 || b.Plans[0].Repos == nil || b.Plans[0].Reasons == nil {
		t.Fatalf("%+v %v", b, err)
	}
	if !strings.Contains(render(t, b), `"reasons": {}`) || !strings.Contains(render(t, b), `"repos": []`) {
		t.Error("reasons and repos must serialize as empty, not null")
	}
	p, _, err := StatusPlan(root, env.Env{}, "1-a")
	if err != nil || p.Plan.Name != "1-a" || len(p.Rows) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	_, _, err = StatusPlan(root, env.Env{}, "9-nope")
	if k, _ := errs.KindOf(err); k != "NotAPlan" {
		t.Errorf("kind = %q", k)
	}
	known, _, err := SwitchList(root, env.Env{}, false)
	if err != nil || len(known) != 1 || known[0].ID != 1 {
		t.Fatalf("%+v %v", known, err)
	}
	if !strings.Contains(render(t, known), `"repos": []`) {
		t.Error("known repos")
	}
}

func TestCodePathAndEnvKinds(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := "/x/<y>"
	got := render(t, []CodePath{{Repo: "a", Path: &p}, {Repo: "b"}})
	if !strings.Contains(got, "\"/x/<y>\"") || !strings.Contains(got, "null") {
		t.Errorf("code = %s", got)
	}
	_, _, err := EnvView(t.TempDir(), env.Env{})
	if k, _ := errs.KindOf(err); k != "NoActiveChange" {
		t.Errorf("kind = %q", k)
	}
	l, _, err := Settings(t.TempDir(), env.Env{})
	if err != nil || l.VCS != "git" || l.Project == nil {
		t.Errorf("%+v %v", l, err)
	}
	if BuildVersion().Version == "" {
		t.Error("version")
	}
}
