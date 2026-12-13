package viewrules

import "github.com/btdstudio/daiku/internal/core/views"

// Builders mirror board/fixtures.ts:55-135.

var planPhases = []string{"intake", "research", "explore", "synthesis", "spec", "architecture", "breakdown", "publish"}

func tk(id string, over ...func(*views.TicketView)) views.TicketView {
	t := views.TicketView{
		Change: "4-plan", Path: "plan/specs/4-plan/tickets/" + id + ".md", Repo: "daiku",
		Status: "draft", Title: "Title " + id, Type: "story", ID: id,
		DependsOn: []string{},
	}
	for _, o := range over {
		o(&t)
	}
	return t
}

func bd(name string, over ...func(*views.Change)) views.Change {
	c := views.Change{
		Gates: map[string]string{}, Loop: "build", Name: name, Phase: "implement",
		Reasons: map[string]string{}, Repos: []string{"daiku"}, Sources: []string{},
		Status: "in-progress", UpdatedAt: "2026-01-01T00:00:00.000Z",
	}
	for _, o := range over {
		o(&c)
	}
	return c
}

func pl(name string, over ...func(*views.Change)) views.Change {
	c := views.Change{
		Gates: map[string]string{}, Loop: "plan", Name: name,
		Reasons: map[string]string{}, Repos: []string{}, Sources: []string{},
		Status: "in-progress", UpdatedAt: "2026-01-01T00:00:00.000Z",
	}
	for _, o := range over {
		o(&c)
	}
	return c
}

type group struct {
	repo   string
	holder string
	builds []views.Change
}

func status(groups []group, closed ...string) views.Board {
	b := views.Board{ClosedBuilds: closed, PlanPhases: planPhases, Plans: []views.Change{}}
	for _, g := range groups {
		rb := views.RepoBuilds{Repo: g.repo, Builds: g.builds}
		if g.holder != "" {
			h := g.holder
			rb.Holder = &h
		}
		b.Builds = append(b.Builds, rb)
	}
	return b
}

func ids(rows []Row) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func withStatus(s string) func(*views.TicketView) { return func(t *views.TicketView) { t.Status = s } }
func shipped() func(*views.Change) {
	return func(c *views.Change) { c.Gates["ship"] = "complete" }
}
