package estimate

import (
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"
)

// planTicket writes a ticket into a plan's folder. extra is more frontmatter lines.
func planTicket(t *testing.T, root, plan, id string, extra ...string) {
	t.Helper()
	front := append([]string{"schema: 1", "id: " + id, "type: story", "title: A piece", "status: ready"}, extra...)
	write(t, root, "plan/specs/"+plan+"/tickets/"+id+".md", "---\n"+strings.Join(front, "\n")+"\n---\n\nBody.\n")
}

func planRecord(name string) string { return fmt.Sprintf(`%q: {"loop": "plan"}`, name) }

// buildRecord is a build in repo, with its ship gate at ship.
func buildRecord(id, repo, ship string) string {
	return fmt.Sprintf(`%q: {"loop": "build", "repos": [%q], "gates": {"ship": %q}}`, id, repo, ship)
}

func record(t *testing.T, root string, changes ...string) {
	t.Helper()
	write(t, root, "STATE.json", `{"changes": {`+strings.Join(changes, ",")+`}}`)
}

// logged writes LOG.md from "<day of March 2001> <hour> <build>: <text>" lines.
func logged(t *testing.T, root string, entries ...string) {
	t.Helper()
	log := "# Log\n"
	for _, e := range entries {
		var day, hour int
		if _, err := fmt.Sscanf(e, "%d %d", &day, &hour); err != nil {
			t.Fatal(err)
		}
		log += fmt.Sprintf("- 2001-03-%02dT%02d:00:00.000Z %s\n", day, hour, strings.SplitN(e, " ", 3)[2])
	}
	write(t, root, "LOG.md", log)
}

func projects(t *testing.T, root string, loc *time.Location) Past {
	t.Helper()
	before := tree(t, root)
	p, err := Projects(root, loc)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(tree(t, root), before) {
		t.Error("Projects changed the workspace")
	}
	return p
}

func wantProjects(t *testing.T, got []Project, want ...Project) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("projects = %s, want %s", shown(got), shown(want))
	}
}

func shown(all []Project) string {
	var out []string
	for _, p := range all {
		days := "unknown"
		if p.ActiveDays != nil {
			days = fmt.Sprint(*p.ActiveDays)
		}
		out = append(out, fmt.Sprintf("%s: %d tickets, %s days", p.Change, p.Tickets, days))
	}
	return "[" + strings.Join(out, "; ") + "]"
}

func TestProjectsLeavesOutUnfinished(t *testing.T) {
	root := newWorkspace(t)
	for plan, ids := range map[string][]string{
		"1-done":      {"S-9001"},
		"2-shipping":  {"S-9002", "S-9003"},
		"3-unbuilt":   {"S-9004", "S-9005"},
		"4-empty":     nil,
		"5-unwritten": {"S-9006"}, // no record in STATE.json
		"6-no-repo":   nil,
	} {
		for _, id := range ids {
			planTicket(t, root, plan, id, "repo: portal")
		}
	}
	planTicket(t, root, "6-no-repo", "E-9007")
	record(t, root,
		planRecord("1-done"), planRecord("2-shipping"), planRecord("3-unbuilt"),
		planRecord("4-empty"), planRecord("6-no-repo"), planRecord("7-no-folder"),
		buildRecord("S-9001", "portal", "complete"),
		buildRecord("S-9002", "portal", "complete"),
		buildRecord("S-9003", "portal", "in-progress"),
		buildRecord("S-9004", "portal", "complete"),
		buildRecord("S-9006", "portal", "complete"),
	)
	logged(t, root, "1 12 S-9001: ship → complete")
	wantProjects(t, projects(t, root, time.UTC).Projects, Project{Change: "1-done", Tickets: 1, ActiveDays: ptr(1)})
}

func TestProjectsSkipsSupersededAndRepoless(t *testing.T) {
	root := newWorkspace(t)
	planTicket(t, root, "1-done", "S-9001", "repo: portal")
	planTicket(t, root, "1-done", "S-9002", "repo: portal", "supersedes: S-9001")
	planTicket(t, root, "1-done", "E-9003")
	record(t, root, planRecord("1-done"), buildRecord("S-9002", "portal", "complete"))
	logged(t, root,
		"1 12 S-9001: created", // superseded, so its days don't count
		"2 12 S-9002: created",
		"3 12 S-9002: ship → complete",
	)
	wantProjects(t, projects(t, root, time.UTC).Projects, Project{Change: "1-done", Tickets: 1, ActiveDays: ptr(2)})
}

func TestProjectsMergesDaysAndStopsAtTheLastShip(t *testing.T) {
	root := newWorkspace(t)
	planTicket(t, root, "10-later", "S-9003", "repo: web")
	planTicket(t, root, "2-both", "S-9001", "repo: portal")
	planTicket(t, root, "2-both", "S-9002", "repo: web")
	record(t, root,
		planRecord("2-both"), planRecord("10-later"),
		buildRecord("S-9001", "portal", "complete"),
		buildRecord("S-9002", "web", "complete"),
		buildRecord("S-9003", "web", "complete"),
	)
	logged(t, root,
		"1 12 S-9001: created",
		"1 13 S-9002: created", // the same day in another repo
		"2 12 S-9001: ship → complete",
		"4 12 S-9003: ship → complete",
		"5 23 S-9002: ship → complete (forced)",
		"5 23 S-9001: closed", // the ship's instant, so the same day
		"7 12 S-9002: closed", // after the last ship
	)
	wantProjects(t, projects(t, root, time.UTC).Projects,
		Project{Change: "2-both", Tickets: 2, ActiveDays: ptr(3)},
		Project{Change: "10-later", Tickets: 1, ActiveDays: ptr(1)},
	)
	// Two hours east, the last ship and the close are on 6 March.
	east := time.FixedZone("east", 2*60*60)
	logged(t, root, "5 20 S-9001: created", "5 23 S-9002: ship → complete")
	wantProjects(t, projects(t, root, east).Projects[:1], Project{Change: "2-both", Tickets: 2, ActiveDays: ptr(2)})
}

func TestProjectsWithoutAShipInTheLogHasUnknownDays(t *testing.T) {
	root := newWorkspace(t)
	planTicket(t, root, "1-quiet", "S-9001", "repo: portal")
	planTicket(t, root, "2-started", "S-9002", "repo: portal")
	record(t, root, planRecord("1-quiet"), planRecord("2-started"),
		buildRecord("S-9001", "portal", "complete"), buildRecord("S-9002", "portal", "complete"))
	logged(t, root, "1 12 S-9002: created")
	wantProjects(t, projects(t, root, time.UTC).Projects,
		Project{Change: "1-quiet", Tickets: 1}, Project{Change: "2-started", Tickets: 1})
}

func TestProjectsRepoTotals(t *testing.T) {
	root := newWorkspace(t)
	ship(t, root, 10, "portal", "old")
	register(t, root, "web", "portal", "-old")
	want := []RepoHistory{
		{Repo: "old", Archived: true, Shipped: 10, ActiveDays: 10, Enough: true},
		{Repo: "portal", Shipped: 10, ActiveDays: 10, Enough: true},
		{Repo: "web"},
	}
	if got := projects(t, root, time.UTC).Repos; !reflect.DeepEqual(got, want) {
		t.Errorf("repos = %+v, want %+v", got, want)
	}
}

func TestProjectsWithoutState(t *testing.T) {
	root := newWorkspace(t)
	if got := projects(t, root, time.UTC); len(got.Projects) != 0 || len(got.Repos) != 0 {
		t.Errorf("past = %+v", got)
	}
	planTicket(t, root, "1-done", "S-9001", "repo: portal")
	register(t, root, "portal")
	got := projects(t, root, time.UTC)
	if len(got.Projects) != 0 || !reflect.DeepEqual(got.Repos, []RepoHistory{{Repo: "portal"}}) {
		t.Errorf("past = %+v", got)
	}
}

func TestProjectsRefusals(t *testing.T) {
	_, err := Projects(t.TempDir(), time.UTC)
	wantRefusal(t, err, "EstimateNoWorkspace", "daiku init")
	for name, kind := range map[string]string{"STATE.json": "EstimateState", "REPOS.json": "EstimateRepo"} {
		root := newWorkspace(t)
		write(t, root, name, "{")
		_, err := Projects(root, time.UTC)
		wantRefusal(t, err, kind, name, "; ")
	}
}
