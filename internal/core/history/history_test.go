package history

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
)

// stateJSON records S-9001 to S-9003 in app, S-9004 in web, X-ABC-7 in app,
// S-9005 with two repos, S-9006 with none, and one plan change in app.
const stateJSON = `{"changes":{
 "S-9001":{"loop":"build","repos":["app"]},
 "S-9002":{"loop":"build","repos":["app"]},
 "S-9003":{"loop":"build","repos":["app"]},
 "S-9004":{"loop":"build","repos":["web"]},
 "X-ABC-7":{"loop":"build","repos":["app"]},
 "S-9005":{"loop":"build","repos":["app","web"]},
 "S-9006":{"loop":"build"},
 "1-thing":{"loop":"plan","repos":["app"]}
}}`

// workspace is a temp workspace. An empty string leaves that file out.
func workspace(t *testing.T, state, log string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{"STATE.json": state, "LOG.md": log} {
		if body == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func lines(l ...string) string { return strings.Join(l, "\n") + "\n" }

func load(t *testing.T, root, repo string, loc *time.Location) History {
	t.Helper()
	h, err := Load(root, repo, loc)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// texts is each event as "day build text", in UTC.
func texts(h History) []string {
	var out []string
	for _, e := range h.Events {
		out = append(out, e.At.Format("01-02")+" "+e.Build+" "+e.Text)
	}
	return out
}

func check(t *testing.T, h History, shipped int, daily []int, events ...string) {
	t.Helper()
	if h.Shipped != shipped {
		t.Errorf("Shipped = %d, want %d", h.Shipped, shipped)
	}
	if !reflect.DeepEqual(h.Daily, daily) {
		t.Errorf("Daily = %v, want %v", h.Daily, daily)
	}
	if got := texts(h); !reflect.DeepEqual(got, events) {
		t.Errorf("Events = %q, want %q", got, events)
	}
}

func TestLoadSortsAndSkips(t *testing.T) {
	log := lines(
		"# Log",
		"- 2001-03-03T10:00:00.000Z S-9001: ship → complete",
		"",
		"- 2001-03-01T10:00:00.000Z S-9001: created",
		"- not-a-time S-9001: created",
		"- 2001-13-01T10:00:00.000Z S-9001: created",
		"- 2001-03-02T10:00:00.000Z a note with no name",
		"- 2001-03-02T10:00:00.000Z",
		"2001-03-02T10:00:00.000Z S-9001: created",
		"- 2001-03-02T10:00:00.000Z S-9999: created",
		"- 2001-03-02T10:00:00.000Z 1-thing: intake → approved",
		"- 2001-03-02T10:00:00.000Z S-9002: closed",
	)
	h := load(t, workspace(t, stateJSON, log), "app", time.UTC)
	check(t, h, 1, []int{0, 0, 1},
		"03-01 S-9001 created", "03-02 S-9002 closed", "03-03 S-9001 ship → complete")
	if h.Events[0].At.Location() != time.UTC {
		t.Errorf("At is in %v, want UTC", h.Events[0].At.Location())
	}
}

func TestLoadCRLF(t *testing.T) {
	log := "- 2001-03-01T10:00:00.000Z S-9001: ship → complete\r\n" +
		"- 2001-03-02T10:00:00.000Z S-9002: created\r\n"
	h := load(t, workspace(t, stateJSON, log), "app", time.UTC)
	check(t, h, 1, []int{1, 0}, "03-01 S-9001 ship → complete", "03-02 S-9002 created")
}

func TestLoadShipsOnce(t *testing.T) {
	log := lines(
		"- 2001-03-04T10:00:00.000Z S-9001: ship → complete",
		"- 2001-03-01T10:00:00.000Z S-9001: ship → complete",
		"- 2001-03-02T10:00:00.000Z S-9001: reopened to implement (a test failed)",
		"- 2001-03-05T10:00:00.000Z S-9001: closed",
	)
	h := load(t, workspace(t, stateJSON, log), "app", time.UTC)
	check(t, h, 1, []int{1, 0, 0, 0},
		"03-01 S-9001 ship → complete", "03-02 S-9001 reopened to implement (a test failed)",
		"03-04 S-9001 ship → complete", "03-05 S-9001 closed")
}

func TestLoadShippedText(t *testing.T) {
	log := lines(
		"- 2001-03-01T10:00:00.000Z S-9001: ship → complete (merged by hand)",
		"- 2001-03-02T10:00:00.000Z S-9002: ship → completed",
		"- 2001-03-03T10:00:00.000Z S-9003: ship → in-progress",
		"- 2001-03-04T10:00:00.000Z X-ABC-7: ship → complete",
	)
	h := load(t, workspace(t, stateJSON, log), "app", time.UTC)
	if h.Shipped != 2 || !reflect.DeepEqual(h.Daily, []int{1, 0, 0, 1}) {
		t.Errorf("Shipped = %d, Daily = %v", h.Shipped, h.Daily)
	}
}

func TestLoadPerRepo(t *testing.T) {
	log := lines(
		"- 2001-03-01T10:00:00.000Z S-9001: ship → complete",
		"- 2001-03-02T10:00:00.000Z S-9004: ship → complete",
		"- 2001-03-03T10:00:00.000Z S-9005: ship → complete",
		"- 2001-03-04T10:00:00.000Z S-9006: ship → complete",
		"- 2001-03-05T10:00:00.000Z 1-thing: ship → complete",
	)
	root := workspace(t, stateJSON, log)
	check(t, load(t, root, "app", time.UTC), 1, []int{1}, "03-01 S-9001 ship → complete")
	check(t, load(t, root, "web", time.UTC), 1, []int{1}, "03-02 S-9004 ship → complete")
	if h := load(t, root, "other", time.UTC); !reflect.DeepEqual(h, History{}) {
		t.Errorf("unknown repo: %+v", h)
	}
}

func TestLoadEqualTimesKeepFileOrder(t *testing.T) {
	log := lines(
		"- 2001-03-02T10:00:00.000Z S-9001: third",
		"- 2001-03-01T10:00:00.000Z S-9002: first",
		"- 2001-03-01T10:00:00.000Z S-9001: second",
	)
	h := load(t, workspace(t, stateJSON, log), "app", time.UTC)
	check(t, h, 0, []int{0, 0}, "03-01 S-9002 first", "03-01 S-9001 second", "03-02 S-9001 third")
}

func TestLoadDaysFollowTheZone(t *testing.T) {
	log := lines(
		"- 2001-03-01T12:00:00.000Z S-9001: created",
		"- 2001-03-01T23:30:00.000Z S-9001: ship → complete",
		"- 2001-03-02T12:00:00.000Z S-9002: ship → complete",
	)
	root := workspace(t, stateJSON, log)
	for _, c := range []struct {
		loc  *time.Location
		want []int
	}{
		{time.UTC, []int{1, 1}},
		{time.FixedZone("east", 2*60*60), []int{0, 2}},
	} {
		if h := load(t, root, "app", c.loc); !reflect.DeepEqual(h.Daily, c.want) {
			t.Errorf("%v: Daily = %v, want %v", c.loc, h.Daily, c.want)
		}
	}
}

func TestLoadNoLog(t *testing.T) {
	h := load(t, workspace(t, stateJSON, ""), "app", time.UTC)
	if !reflect.DeepEqual(h, History{}) {
		t.Errorf("History = %+v, want empty", h)
	}
}

func TestLoadAll(t *testing.T) {
	log := lines(
		"- 2001-03-03T10:00:00.000Z S-9001: ship → complete",
		"- 2001-03-02T10:00:00.000Z S-9004: ship → complete",
		"- 2001-03-01T10:00:00.000Z S-9002: created",
		"- 2001-03-04T10:00:00.000Z S-9005: ship → complete",
		"- 2001-03-05T10:00:00.000Z 1-thing: ship → complete",
	)
	all, err := LoadAll(workspace(t, stateJSON, log), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("repos = %+v, want app and web", all)
	}
	check(t, all["app"], 1, []int{0, 1}, "03-01 S-9002 created", "03-03 S-9001 ship → complete")
	check(t, all["web"], 1, []int{1}, "03-02 S-9004 ship → complete")
}

func TestLoadNoState(t *testing.T) {
	root := workspace(t, "", lines("- 2001-03-01T10:00:00.000Z S-9001: ship → complete"))
	if h := load(t, root, "app", time.UTC); !reflect.DeepEqual(h, History{}) {
		t.Errorf("Load = %+v, want empty", h)
	}
	all, err := LoadAll(root, time.UTC)
	if err != nil || len(all) != 0 {
		t.Errorf("LoadAll = %+v, %v, want empty", all, err)
	}
}

func wantKind(t *testing.T, err error, kind string, parts ...string) {
	t.Helper()
	if got, _ := errs.KindOf(err); got != kind {
		t.Fatalf("error %v has kind %q, want %q", err, got, kind)
	}
	for _, p := range append(parts, "; ") {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("error %q lacks %q", err, p)
		}
	}
}

func TestLoadUnreadableLog(t *testing.T) {
	root := workspace(t, stateJSON, "")
	if err := os.Mkdir(filepath.Join(root, "LOG.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root, "app", time.UTC)
	wantKind(t, err, "Io", "LOG.md")
}

func TestLoadNilZone(t *testing.T) {
	_, err := Load(workspace(t, stateJSON, ""), "app", nil)
	wantKind(t, err, "History", "nil")
}

func TestLoadBadState(t *testing.T) {
	_, err := Load(workspace(t, "{", ""), "app", time.UTC)
	if got, _ := errs.KindOf(err); got != "StateParse" {
		t.Errorf("error %v has kind %q, want StateParse", err, got)
	}
}

// Events is every line that parses, whatever it names. STATE.json plays no part.
func TestEvents(t *testing.T) {
	log := lines(
		"# Log",
		"- 2001-03-03T10:00:00.000Z S-9001: ship → complete",
		"- 2001-03-01T10:00:00.000Z 1-thing: created",
		"- not-a-time S-9001: created",
		"- 2001-03-02T10:00:00.000Z S-9999: third",
		"- 2001-03-01T10:00:00.000Z S-9005: second",
		"- 2001-03-02T10:00:00.000Z S-9006: fourth\r",
	)
	root := workspace(t, "{", log)
	events, err := Events(root)
	if err != nil {
		t.Fatal(err)
	}
	check(t, History{Events: events}, 0, nil,
		"03-01 1-thing created", "03-01 S-9005 second", "03-02 S-9999 third",
		"03-02 S-9006 fourth", "03-03 S-9001 ship → complete")
}

func TestEventsNoLog(t *testing.T) {
	events, err := Events(workspace(t, stateJSON, ""))
	if err != nil || len(events) != 0 {
		t.Errorf("Events = %+v, %v, want none", events, err)
	}
}

func TestEventsUnreadableLog(t *testing.T) {
	root := workspace(t, stateJSON, "")
	if err := os.Mkdir(filepath.Join(root, "LOG.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, got := Events(root)
	wantKind(t, got, "Io", "LOG.md")
	if _, want := LoadAll(root, time.UTC); want == nil || got.Error() != want.Error() {
		t.Errorf("Events = %v, LoadAll = %v", got, want)
	}
}

// A log that says nothing about a repo still gives an empty map, and no log
// gives a nil one.
func TestLoadAllEmpty(t *testing.T) {
	for log, isNil := range map[string]bool{"": true, "# Log\n": false} {
		all, err := LoadAll(workspace(t, stateJSON, log), time.UTC)
		if err != nil || len(all) != 0 || (all == nil) != isNil {
			t.Errorf("log %q: LoadAll = %#v, %v", log, all, err)
		}
	}
}

func TestCreated(t *testing.T) {
	for text, want := range map[string]bool{
		"created": true, "created by hand": false, "intake → created": false, "closed": false, "": false,
	} {
		if got := (Event{Text: text}).Created(); got != want {
			t.Errorf("Created(%q) = %v", text, got)
		}
	}
}
