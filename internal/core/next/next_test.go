package next

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/state"
)

type gate [2]string

func put(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func entry(name, loop, status, updated string, gates ...gate) string {
	var g []string
	for _, x := range gates {
		g = append(g, fmt.Sprintf("%q:%q", x[0], x[1]))
	}
	return fmt.Sprintf(`%q:{"loop":%q,"phase":"x","status":%q,"gates":{%s},"sources":[],"repos":["app"],"updatedAt":%q}`,
		name, loop, status, strings.Join(g, ","), updated)
}

func plan(name, updated string, gates ...gate) string {
	return entry(name, "plan", "approved", updated, gates...)
}

func build(name, updated string, gates ...gate) string {
	return entry(name, "build", "approved", updated, gates...)
}

// ws is a workspace with these STATE entries, and repos app and old (archived).
func ws(t *testing.T, entries ...string) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, ".daiku/settings.json", "{\"overview\": \"manual\", \"vcs\": \"none\"}\n")
	put(t, root, "STATE.json", `{"schema":1,"changes":{`+strings.Join(entries, ",")+`}}`)
	put(t, root, "REPOS.json", `{"schema": 1, "repos": {"app": {"remote": "https://example.com/app.git"}, "old": {"remote": "https://example.com/old.git", "archived": true}}}`+"\n")
	return root
}

func story(id, status, repo, extra string) string {
	external := ""
	if status == "published" {
		external = "external:\n  jira: J-1\n"
	}
	return fmt.Sprintf("---\nschema: 1\nid: %s\ntype: story\ntitle: Ticket %s\nrepo: %s\nstatus: %s\n%s%s---\nBody\n", id, id, repo, status, external, extra)
}

func native(id, status, repo string) string {
	return fmt.Sprintf("---\nschema: 1\nid: %s\ntype: task\ntitle: Native %s\nrepo: %s\nstatus: %s\n---\nBody\n", id, id, repo, status)
}

func planTicket(t *testing.T, root, plan, id, text string) {
	t.Helper()
	put(t, root, fmt.Sprintf("plan/specs/%s/tickets/%s.md", plan, id), text)
}

func run(t *testing.T, root string) ([]string, []string) {
	t.Helper()
	l, warns, err := Next(root, env.Env{})
	if err != nil {
		t.Fatal(err)
	}
	var out, ws []string
	for _, i := range l.Items {
		switch i.Kind {
		case "build":
			out = append(out, "build "+i.Ticket)
		default:
			out = append(out, i.Kind+" "+i.Change+" "+i.Phase)
		}
	}
	for _, w := range warns {
		ws = append(ws, w.Message)
	}
	return out, ws
}

func builds(t *testing.T, root string) []string {
	t.Helper()
	got, _ := run(t, root)
	var out []string
	for _, g := range got {
		if id, ok := strings.CutPrefix(g, "build "); ok {
			out = append(out, id)
		}
	}
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

var shipped = []gate{
	{"ticket", "approved"}, {"requirements", "approved"}, {"design", "approved"}, {"tasks", "approved"},
	{"implement", "complete"}, {"test", "approved"}, {"review", "approved"}, {"security", "skipped"}, {"ship", "complete"},
}

func TestWalk(t *testing.T) {
	c := func(loop string, gates ...gate) state.State {
		s := state.State{Name: "c", Loop: loop, Gates: map[string]string{}}
		for _, g := range gates {
			s.Gates[g[0]] = g[1]
		}
		return s
	}
	a := "approved"
	for _, tc := range []struct {
		name string
		c    state.State
		k    kind
		ph   string
		ok   bool
	}{
		{"start intake", c("plan"), start, "intake", true},
		{"approve intake", c("plan", gate{"intake", "await-approval"}), approve, "intake", true},
		{"skips", c("plan", gate{"intake", a}, gate{"research", a}, gate{"synthesis", "skipped"}), start, "explore", true},
		{"skipped continues", c("plan", gate{"intake", "skipped"}, gate{"research", a}), start, "explore", true},
		{"start implement", c("build", gate{"ticket", a}, gate{"requirements", a}, gate{"design", a}, gate{"tasks", a}), start, "implement", true},
		{"complete continues", c("build", gate{"ticket", a}, gate{"requirements", a}, gate{"design", a}, gate{"tasks", a}, gate{"implement", "complete"}), start, "test", true},
		{"draft", c("plan", gate{"intake", "draft"}), 0, "", false},
		{"in progress", c("build", gate{"ticket", a}, gate{"requirements", a}, gate{"design", a}, gate{"tasks", a}, gate{"implement", "in-progress"}), 0, "", false},
		{"unknown", c("plan", gate{"intake", "weird"}), 0, "", false},
		{"end", c("build", shipped...), 0, "", false},
	} {
		k, ph, ok := firstOpen(tc.c)
		if k != tc.k || ph != tc.ph || ok != tc.ok {
			t.Errorf("%s: got %v %q %v", tc.name, k, ph, ok)
		}
	}
}

func TestActiveBuildApproveComesFirst(t *testing.T) {
	root := ws(t,
		plan("1-x", "2026-01-02T00:00:00.000Z", gate{"intake", "approved"}, gate{"research", "skipped"}, gate{"explore", "skipped"}, gate{"synthesis", "skipped"}, gate{"spec", "await-approval"}),
		build("S-0013", "2026-01-03T00:00:00.000Z", gate{"ticket", "approved"}, gate{"requirements", "approved"}, gate{"design", "approved"}, gate{"tasks", "approved"}, gate{"implement", "complete"}, gate{"test", "approved"}, gate{"review", "await-approval"}),
	)
	put(t, root, ".daiku/active", "S-0013\n")
	got, _ := run(t, root)
	eq(t, got, []string{"approve S-0013 review", "approve 1-x spec"})
	l, _, _ := Next(root, env.Env{})
	if !l.Items[0].Active || l.Items[1].Active {
		t.Errorf("%+v", l.Items)
	}
}

func TestNothingForDraftInProgressClosedShippedOrOdd(t *testing.T) {
	root := ws(t,
		plan("1-draft", "2026-01-01T00:00:00.000Z", gate{"intake", "draft"}),
		build("S-0001", "2026-01-01T00:00:00.000Z", gate{"ticket", "approved"}, gate{"requirements", "approved"}, gate{"design", "approved"}, gate{"tasks", "approved"}, gate{"implement", "in-progress"}),
		entry("2-closed", "plan", "closed", "2026-01-01T00:00:00.000Z", gate{"intake", "await-approval"}),
		build("S-0002", "2026-01-01T00:00:00.000Z", shipped...),
		plan("3-odd", "2026-01-01T00:00:00.000Z", gate{"intake", "strange"}),
	)
	got, _ := run(t, root)
	eq(t, got, nil)
}

func TestDanglingOrClosedActiveMeansNone(t *testing.T) {
	root := ws(t,
		plan("1-x", "2026-01-01T00:00:00.000Z", gate{"intake", "await-approval"}),
		entry("2-y", "plan", "closed", "2026-01-01T00:00:00.000Z"),
	)
	for _, name := range []string{"nope", "2-y", ""} {
		put(t, root, ".daiku/active", name+"\n")
		l, _, err := Next(root, env.Env{})
		if err != nil || len(l.Items) != 1 || l.Items[0].Active {
			t.Errorf("%q: %+v %v", name, l.Items, err)
		}
	}
}

func TestUnreadableActiveFileIsAnError(t *testing.T) {
	root := ws(t)
	if err := os.MkdirAll(filepath.Join(root, ".daiku/active"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Next(root, env.Env{}); err == nil {
		t.Error("want an error")
	}
}

func TestUnrecordedPlanFolderIsNotWalked(t *testing.T) {
	root := ws(t)
	if err := os.MkdirAll(filepath.Join(root, "plan/specs/1-ghost"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, _ := run(t, root)
	eq(t, got, nil)
}

func twoTickets(t *testing.T, entries ...string) string {
	t.Helper()
	root := ws(t, append([]string{plan("1-x", "2026-01-01T00:00:00.000Z")}, entries...)...)
	planTicket(t, root, "1-x", "S-0001", story("S-0001", "published", "app", ""))
	planTicket(t, root, "1-x", "S-0002", story("S-0002", "published", "app", "depends_on: [S-0001]\n"))
	return root
}

func TestDependencies(t *testing.T) {
	review := []gate{{"ticket", "approved"}, {"requirements", "approved"}, {"design", "approved"}, {"tasks", "approved"}, {"implement", "complete"}, {"test", "approved"}, {"review", "await-approval"}}
	for _, tc := range []struct {
		entry string
		want  []string
	}{
		{build("S-0001", "2026-01-05T00:00:00.000Z", review...), nil},
		{build("S-0001", "2026-01-05T00:00:00.000Z", shipped...), []string{"S-0002"}},
		{entry("S-0001", "build", "closed", "2026-01-05T00:00:00.000Z", shipped...), []string{"S-0002"}},
		{entry("S-0001", "build", "closed", "2026-01-05T00:00:00.000Z", gate{"ticket", "approved"}), nil},
	} {
		root := twoTickets(t, tc.entry)
		// S-0001 has a build record, so it is never offered itself.
		eq(t, builds(t, root), tc.want)
	}
}

func TestClosedTicketAndUnknownDependency(t *testing.T) {
	root := ws(t, plan("1-x", "2026-01-01T00:00:00.000Z"))
	put(t, root, "build/tickets/N-0001.md", native("N-0001", "closed", "app"))
	planTicket(t, root, "1-x", "S-0002", story("S-0002", "published", "app", "depends_on: [N-0001]\n"))
	eq(t, builds(t, root), []string{"S-0002"})
	planTicket(t, root, "1-x", "S-0002", story("S-0002", "published", "app", "depends_on: [S-0099]\n"))
	eq(t, builds(t, root), nil)
}

func TestOnlyTheInboxDraftIsOfferedAmongTheIneligible(t *testing.T) {
	root := ws(t,
		plan("1-x", "2026-01-01T00:00:00.000Z"),
		entry("2-y", "plan", "closed", "2026-01-01T00:00:00.000Z"),
		build("S-0003", "2026-01-01T00:00:00.000Z", gate{"ticket", "approved"}),
	)
	put(t, root, "build/tickets/N-0001.md", native("N-0001", "draft", "app"))
	planTicket(t, root, "1-x", "S-0001", story("S-0001", "draft", "app", ""))
	planTicket(t, root, "1-x", "S-0003", story("S-0003", "published", "app", ""))
	planTicket(t, root, "1-x", "S-0004", story("S-0004", "published", "old", ""))
	planTicket(t, root, "2-y", "S-0005", story("S-0005", "published", "app", ""))
	eq(t, builds(t, root), []string{"N-0001"})
}

func TestDriftedEmptyRepoUnregisteredDuplicateAndUnrecordedPlan(t *testing.T) {
	root := ws(t, plan("1-x", "2026-01-01T00:00:00.000Z"), plan("2-y", "2026-01-01T00:00:00.000Z"))
	planTicket(t, root, "1-x", "S-0001", story("S-0001", "published", "app",
		"published_hash: \"v2:00000000000000000000000000000000.00000000000000000000000000000000\"\n"))
	planTicket(t, root, "1-x", "S-0002", story("S-0002", "published", "", ""))
	planTicket(t, root, "1-x", "S-0003", story("S-0003", "published", "nowhere", ""))
	planTicket(t, root, "1-x", "S-0004", story("S-0004", "published", "app", ""))
	planTicket(t, root, "2-y", "S-0004", story("S-0004", "published", "app", ""))
	planTicket(t, root, "3-z", "S-0005", story("S-0005", "published", "app", ""))
	eq(t, builds(t, root), []string{"S-0005"})
}

func TestPlannedIDInTheInboxAndMismatchedFileNameAreNotOffered(t *testing.T) {
	root := ws(t)
	put(t, root, "build/tickets/S-0001.md", story("S-0001", "published", "app", ""))
	put(t, root, "build/tickets/N-0009.md", native("N-0001", "draft", "app"))
	put(t, root, "build/tickets/N-0002.md", native("N-0002", "draft", "app"))
	eq(t, builds(t, root), []string{"N-0002"})
}

func TestBadRegistryIsAWarningAndNoBuilds(t *testing.T) {
	root := ws(t, plan("1-x", "2026-01-01T00:00:00.000Z", gate{"intake", "await-approval"}))
	put(t, root, "build/tickets/N-0001.md", native("N-0001", "draft", "app"))
	put(t, root, "REPOS.json", "{not json")
	got, warns := run(t, root)
	eq(t, got, []string{"approve 1-x intake"})
	if len(warns) != 1 || !strings.HasPrefix(warns[0], "repos: ") || !strings.HasSuffix(warns[0], "; no tickets offered to build") {
		t.Errorf("%q", warns)
	}
}

func TestUnparseableTicketFileIsOneWarning(t *testing.T) {
	root := ws(t, plan("1-x", "2026-01-01T00:00:00.000Z"))
	put(t, root, "plan/specs/1-x/tickets/bad.md", "no frontmatter\n")
	_, warns := run(t, root)
	eq(t, builds(t, root), nil)
	if len(warns) != 1 || !strings.Contains(warns[0], "bad.md") || strings.Contains(warns[0], root) {
		t.Errorf("%q", warns)
	}
}

func TestEveryKindInOrderWithSince(t *testing.T) {
	root := ws(t,
		plan("1-act", "2026-01-09T00:00:00.000Z", gate{"intake", "approved"}, gate{"research", "skipped"}, gate{"explore", "skipped"}, gate{"synthesis", "skipped"}, gate{"spec", "await-approval"}),
		plan("2-late", "2026-01-08T00:00:00.000Z", gate{"intake", "await-approval"}),
		plan("3-early", "2026-01-02T00:00:00.000Z", gate{"intake", "await-approval"}),
		plan("4-none", "", gate{"intake", "await-approval"}),
		plan("5-same", "2026-01-02T00:00:00.000Z", gate{"intake", "await-approval"}),
		plan("6-start-b", "2026-01-06T00:00:00.000Z", gate{"intake", "approved"}),
		plan("7-start-a", "2026-01-05T00:00:00.000Z", gate{"intake", "approved"}),
		build("S-0001", "2026-01-04T00:00:00.000Z", shipped...),
		build("S-0010", "2026-01-07T00:00:00.000Z", shipped...),
	)
	put(t, root, ".daiku/active", "1-act\n")
	planTicket(t, root, "7-start-a", "S-0003", story("S-0003", "published", "app", "depends_on: [S-0001, S-0010]\n"))
	planTicket(t, root, "7-start-a", "S-0002", story("S-0002", "published", "app", ""))
	put(t, root, "build/tickets/N-0001.md", native("N-0001", "draft", "app"))
	got, _ := run(t, root)
	eq(t, got, []string{
		"approve 1-act spec", "approve 3-early intake", "approve 5-same intake", "approve 2-late intake", "approve 4-none intake",
		"start 7-start-a research", "start 6-start-b research", "build N-0001", "build S-0002", "build S-0003",
	})
	l, _, _ := Next(root, env.Env{})
	since := func(i int) string {
		if l.Items[i].Since == nil {
			return "<nil>"
		}
		return *l.Items[i].Since
	}
	for i, want := range map[int]string{0: "2026-01-09T00:00:00.000Z", 4: "<nil>", 7: "<nil>", 8: "2026-01-05T00:00:00.000Z", 9: "2026-01-07T00:00:00.000Z"} {
		if since(i) != want {
			t.Errorf("since(%d) = %s, want %s", i, since(i), want)
		}
	}
}

func TestBuildsFollowDependenciesThenID(t *testing.T) {
	root := ws(t, plan("1-x", "2026-01-01T00:00:00.000Z"))
	planTicket(t, root, "1-x", "S-0001", story("S-0001", "published", "app", "depends_on: [S-0002]\n"))
	planTicket(t, root, "1-x", "S-0002", story("S-0002", "published", "app", ""))
	planTicket(t, root, "1-x", "S-0003", story("S-0003", "published", "app", ""))
	eq(t, builds(t, root), []string{"S-0002", "S-0003"})
}

func TestACycleFallsBackToIDOrderWithAWarning(t *testing.T) {
	root := ws(t, plan("1-x", "2026-01-01T00:00:00.000Z"))
	planTicket(t, root, "1-x", "S-0002", story("S-0002", "published", "app", "parent: S-0001\n"))
	planTicket(t, root, "1-x", "S-0001", story("S-0001", "published", "app", "parent: S-0002\n"))
	planTicket(t, root, "1-x", "S-0003", story("S-0003", "published", "app", ""))
	_, warns := run(t, root)
	eq(t, builds(t, root), []string{"S-0001", "S-0002", "S-0003"})
	if len(warns) != 1 || !strings.HasPrefix(warns[0], "tickets: ") || !strings.HasSuffix(warns[0], "; showing tickets to build by id") {
		t.Errorf("%q", warns)
	}
}

func TestEqualSinceIsOrderedByName(t *testing.T) {
	root := ws(t,
		plan("2-b", "2026-01-15T00:00:00.000Z", gate{"intake", "await-approval"}),
		plan("1-a", "2026-01-15T00:00:00.000Z", gate{"intake", "await-approval"}),
		plan("3-c", "2026-01-15T00:00:00.000Z", gate{"intake", "approved"}),
		plan("4-d", "2026-01-15T00:00:00.000Z", gate{"intake", "approved"}),
	)
	got, _ := run(t, root)
	eq(t, got, []string{"approve 1-a intake", "approve 2-b intake", "start 3-c research", "start 4-d research"})
}
