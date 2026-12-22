package views

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/plan/estimate"
)

// estimates is a workspace with one estimate, set to days of work when days is
// above 0.
func estimates(t *testing.T, days int) string {
	t.Helper()
	root := t.TempDir()
	if _, err := icm.Scaffold(root, icm.Options{}, "none"); err != nil {
		t.Fatal(err)
	}
	if _, err := estimate.New(root, "Portal", 0, "2026-01-05"); err != nil {
		t.Fatal(err)
	}
	if days > 0 {
		if _, err := estimate.Set(root, 1, estimate.Change{Days: &days}, time.UTC); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// markGiven marks the version in the record as given, with doc's hash.
func markGiven(t *testing.T, root, doc string) {
	t.Helper()
	data, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(root, "estimates", "1-portal", "estimate.json")
	old, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	given := strings.NewReplacer(`"given_at": ""`, `"given_at": "2026-01-06"`,
		`"hash": ""`, fmt.Sprintf(`"hash": "%x"`, sha256.Sum256(data))).Replace(string(old))
	if err := os.WriteFile(record, []byte(given), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEstimateViewsOfADraftWithNoRange(t *testing.T) {
	root := estimates(t, 0)
	rows, warns, err := EstimateList(root, env.Env{})
	if err != nil || len(warns) != 0 {
		t.Fatal(warns, err)
	}
	want := `[{"id":1,"title":"Portal","status":"draft","range":null,"basis":null,"shipped":null}]`
	if got := marshal(t, rows); got != want {
		t.Errorf("list = %s, want %s", got, want)
	}
	e, _, err := EstimateShow(root, env.Env{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	want = `{"id":1,"title":"Portal","status":"draft","range":null,"basis":null,"shipped":null,` +
		`"idea":null,"version":1,"given":null,` +
		`"answers":{"repo":null,"repoChoice":null,"pieceCount":null,"days":null,"daysPerWeek":5,"start":null,"waits":[],"buffer":0},` +
		`"calculated":null,"override":null,"wording":null,"document":"estimates/1-portal/v1.md","documentState":null}`
	if got := marshal(t, e); got != want {
		t.Errorf("show = %s\nwant %s", got, want)
	}
}

func TestEstimateViewsOfARangeAndALock(t *testing.T) {
	root := estimates(t, 8)
	e, _, err := EstimateShow(root, env.Env{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := marshal(t, e)
	for _, has := range []string{
		`"range":{"low":4,"likely":8,"high":16}`, `"basis":"judgment"`, `"shipped":null`,
		`"calculated":{"low":4,"likely":8,"high":16,"basis":"judgment","shipped":null}`,
		`"days":8`, `"wording":"**About `,
	} {
		if !strings.Contains(got, has) {
			t.Errorf("show lacks %s: %s", has, got)
		}
	}

	doc := filepath.Join(root, "estimates", "1-portal", "v1.md")
	markGiven(t, root, doc)
	for _, step := range []struct {
		state string
		do    func() error
	}{
		{"unchanged", func() error { return nil }},
		{"edited", func() error { return os.WriteFile(doc, []byte("other\n"), 0o644) }},
		{"missing", func() error { return os.Remove(doc) }},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		e, _, err := EstimateShow(root, env.Env{}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if e.Status != "given" || e.Given == nil || *e.Given != "2026-01-06" || e.DocumentState == nil || *e.DocumentState != step.state {
			t.Errorf("%s: %s", step.state, marshal(t, e))
		}
	}
}

func TestEstimateHistoryViewNeverHasANullList(t *testing.T) {
	root := estimates(t, 0)
	e := env.Env{Now: func() time.Time { return time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC) }}
	h, warns, err := EstimateHistoryOf(root, e)
	if err != nil || len(warns) != 0 {
		t.Fatal(warns, err)
	}
	if got := marshal(t, h); got != `{"projects":[],"repos":[]}` {
		t.Errorf("history = %s", got)
	}
}

func TestEstimateHistoryViewOfUnknownDays(t *testing.T) {
	root := estimates(t, 0)
	write := func(rel, text string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("REPOS.json", `{"repos": {"portal": {"remote": "git@example.com:x/portal.git", "defaultBranch": "main"}}}`)
	write("STATE.json", `{"changes": {"1-shop": {"loop": "plan"}, "S-9001": {"loop": "build", "repos": ["portal"], "gates": {"ship": "complete"}}}}`)
	write("plan/specs/1-shop/tickets/S-9001.md", "---\nschema: 1\nid: S-9001\ntype: story\ntitle: A piece\nstatus: ready\nrepo: portal\n---\n")
	h, _, err := EstimateHistoryOf(root, env.Env{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"projects":[{"change":"1-shop","tickets":1,"activeDays":null}],` +
		`"repos":[{"repo":"portal","archived":false,"shipped":0,"activeDays":0,"enough":false}]}`
	if got := marshal(t, h); got != want {
		t.Errorf("history = %s\nwant %s", got, want)
	}
}
