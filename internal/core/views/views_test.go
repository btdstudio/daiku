package views

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/ticket"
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

func writeTicket(t *testing.T, root, rel string, tk ticket.Ticket) {
	t.Helper()
	n, err := ticket.New(tk)
	if err != nil {
		t.Fatal(err)
	}
	put(t, root, rel, string(n.Bytes()))
}

func ticketWorkspace(t *testing.T) string {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	put(t, root, ".daiku/settings.json", `{"vcs":"none"}`)
	put(t, root, "STATE.json", `{"schema":1,"changes":{"1-a":{"loop":"plan","phase":"intake","status":"draft","gates":{},"sources":[]}}}`)
	writeTicket(t, root, "plan/specs/1-a/tickets/S-0002.md", ticket.Ticket{ID: "S-0002", Type: "story", Title: "Second", Repo: "r", Change: "1-a", Body: "\nb<&>\n"})
	writeTicket(t, root, "plan/specs/1-a/tickets/S-0001.md", ticket.Ticket{ID: "S-0001", Type: "story", Title: "First", Repo: "r", Change: "1-a", DependsOn: []string{"S-0002"}})
	put(t, root, "plan/specs/1-a/tickets/T-0005.md", "---\nid: [\n---\n")
	return root
}

func TestTicketsListShape(t *testing.T) {
	root := ticketWorkspace(t)
	l, _, err := TicketsList(root, env.Env{})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Tickets) != 2 || l.Tickets[0].ID != "S-0001" || l.Tickets[1].Path != "plan/specs/1-a/tickets/S-0002.md" {
		t.Fatalf("%+v", l.Tickets)
	}
	if len(l.Unreadable) != 1 || l.Unreadable[0].ID != "plan/specs/1-a/tickets/T-0005.md" {
		t.Fatalf("%+v", l.Unreadable)
	}
	got := render(t, l)
	for _, want := range []string{`"changeClosed": false`, `"external": {}`, `"labels": []`, `"body": "\nb<&>\n"`, `"reference": ""`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
}

func TestTicketsStatusOrderCheck(t *testing.T) {
	root := ticketWorkspace(t)
	s, _, err := TicketsStatus(root, env.Env{})
	if err != nil || len(s.Buckets) != 5 || s.Buckets[0].Name != "draft" || len(s.Buckets[0].IDs) != 2 {
		t.Fatalf("%+v %v", s, err)
	}
	if s.Buckets[1].IDs == nil {
		t.Error("ids must not be nil")
	}
	_, _, err = TicketsOrder(root, env.Env{})
	if k, _ := errs.KindOf(err); k != "UnreadableTicket" {
		t.Errorf("kind = %q (%v)", k, err)
	}
	if err := os.Remove(filepath.Join(root, "plan/specs/1-a/tickets/T-0005.md")); err != nil {
		t.Fatal(err)
	}
	o, _, err := TicketsOrder(root, env.Env{})
	if err != nil || len(o) != 2 || o[0].ID != "S-0002" {
		t.Fatalf("%+v %v", o, err)
	}
	c, _, err := TicketsCheck(root, env.Env{})
	if err != nil || c.Count != 2 || c.Warnings == nil {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestTicketsOrderCycleKind(t *testing.T) {
	root := ticketWorkspace(t)
	os.Remove(filepath.Join(root, "plan/specs/1-a/tickets/T-0005.md"))
	writeTicket(t, root, "plan/specs/1-a/tickets/S-0002.md", ticket.Ticket{ID: "S-0002", Type: "story", Title: "Second", Repo: "r", Change: "1-a", DependsOn: []string{"S-0001"}})
	_, _, err := TicketsOrder(root, env.Env{})
	if k, _ := errs.KindOf(err); k != "TicketOrder" || err.Error() != "daiku: dependency cycle among S-0001, S-0002" {
		t.Errorf("%v: %v", k, err)
	}
}

func TestRoomViews(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	put(t, root, "plan/00_intake/2.md", "---\nid: 2\ntitle: Interviews\nsource: issue\n---\nNotes.")
	put(t, root, "plan/04_architecture/adr/0001-use-pg.md", "# 0001 — Use PG\n\n- Status: proposed\n- Date: 2026-01-15\n- Deciders: team\n\n## Context\n")
	put(t, root, "ideas/1-a-b/summary.md", "---\nid: 1\ntitle: A b\nstatus: open\nupdated: 2026-01-15\nchanges:\n---\n\n## Problem\n")
	put(t, root, "references/notes.md", "x")
	e := env.Env{}
	srcs, _, err := SourceList(root, e)
	if err != nil || len(srcs) != 1 || srcs[0].Path != "plan/00_intake/2.md" {
		t.Fatalf("%+v %v", srcs, err)
	}
	_, _, err = SourceShow(root, e, 9)
	if k, _ := errs.KindOf(err); k != "SourceNotFound" {
		t.Errorf("kind = %q", k)
	}
	r, _, err := AdrShow(root, e, 1)
	if err != nil || r.File != "0001-use-pg.md" || r.Path != "plan/04_architecture/adr/0001-use-pg.md" {
		t.Fatalf("%+v %v", r, err)
	}
	_, _, err = AdrShow(root, e, 9)
	if k, _ := errs.KindOf(err); k != "AdrNotFound" {
		t.Errorf("kind = %q", k)
	}
	if got := render(t, r); !strings.Contains(got, "\"path\": \"plan/04_architecture/adr/0001-use-pg.md\",\n    \"file\"") {
		t.Errorf("field order: %s", got)
	}
	ideas, _, err := IdeaList(root, e)
	if err != nil || len(ideas) != 1 || ideas[0].Changes == nil {
		t.Fatalf("%+v %v", ideas, err)
	}
	sum, _, err := IdeaSummaryOf(root, e, 1)
	if err != nil || !strings.HasPrefix(sum.Summary, "---\nid: 1") {
		t.Fatalf("%+v %v", sum, err)
	}
	_, _, err = IdeaSummaryOf(root, e, 9)
	if k, _ := errs.KindOf(err); k != "IdeaNotFound" {
		t.Errorf("kind = %q", k)
	}
	c, _, err := ReferencesCheck(root, e)
	if err != nil || !c.Present || c.Files != 1 || c.Findings == nil || len(c.Findings) != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	if got := render(t, c); !strings.Contains(got, `"message": "notes.md: not in references/index.md"`) {
		t.Errorf("%s", got)
	}
	c, _, _ = ReferencesCheck(t.TempDir(), e)
	if c.Present || !strings.Contains(render(t, c), `"findings": []`) {
		t.Errorf("%+v", c)
	}
}

func TestRepoListAndPRTemplate(t *testing.T) {
	root := t.TempDir()
	put(t, root, "REPOS.json", `{"repos":{"api":{"remote":"https://u:pw@h/api.git","defaultBranch":"main"},"old":{"remote":"r","defaultBranch":"main","archived":true,"archivedReason":"gone"}}}`)
	put(t, root, ".daiku/paths.json", `{"api":"/src/api"}`)
	rows, _, err := RepoList(root, env.Env{})
	if err != nil || len(rows) != 2 {
		t.Fatalf("%+v %v", rows, err)
	}
	if strings.Contains(rows[0].Remote, "pw") || rows[0].Path == nil || *rows[0].Path != "/src/api" || rows[1].Path != nil {
		t.Errorf("%+v", rows)
	}
	got := render(t, rows)
	for _, want := range []string{`"archived": false`, `"archivedReason": ""`, `"path": null`, `"archivedReason": "gone"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	put(t, root, "REPOS.json", `{"repos":{"../x":{}}}`)
	_, _, err = RepoList(root, env.Env{})
	if k, _ := errs.KindOf(err); k != "InvalidRepoName" {
		t.Errorf("kind = %q", k)
	}

	tpl, _, err := PRTemplateOf(root, t.TempDir(), nil, "")
	if err != nil || tpl.Origin == "" || tpl.Body == "" {
		t.Fatalf("%+v %v", tpl, err)
	}
	if got := render(t, tpl); !strings.Contains(got, `"origin"`) || !strings.Contains(got, `"body"`) {
		t.Errorf("%s", got)
	}
}

func TestStatusPlanNotAPlanMessage(t *testing.T) {
	root := t.TempDir()
	put(t, root, ".daiku/settings.json", `{"vcs":"none"}`)
	put(t, root, "build/api/changes/S-0001/.keep", "")
	put(t, root, "STATE.json", `{"schema":1,"changes":{"S-0001":{"loop":"build","repo":"api","phase":"ticket","status":"draft","gates":{},"sources":[]}}}`)
	for name, want := range map[string]string{
		"9-nope": "daiku: 9-nope isn't a plan change in this workspace",
		"S-0001": "daiku: S-0001 isn't a plan change in this workspace (it's a build; bare daiku status lists it)",
	} {
		_, _, err := StatusPlan(root, env.Env{}, name)
		if err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
	}
}
