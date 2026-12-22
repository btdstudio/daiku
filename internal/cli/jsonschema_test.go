package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const schemaDir = "../../docs/json-schema"

// The runner's placeholders, replaced by valid samples.
var placeholders = strings.NewReplacer(
	"{TIMESTAMP}", "2026-01-02T03:04:05.000Z",
	"{ROOT}", "/tmp/daiku-root",
)

// prTemplateSchema stands in for a schema docs/json-schema/ doesn't have: none was
// ever exported for `pr --template`.
const prTemplateSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "type": "object",
  "required": ["schema", "data", "warnings"],
  "properties": {
    "data": {
      "type": "object",
      "required": ["origin", "path", "body"],
      "properties": {
        "origin": {"type": "string", "enum": ["workspace", "repo"]},
        "path": {"type": "string"},
        "body": {"type": "string"}
      }
    }
  }
}`

// caseArgs reads a JSON case's args line, which is also a JSON array.
func caseArgs(t *testing.T, toml string) []string {
	t.Helper()
	for _, line := range strings.Split(toml, "\n") {
		if rest, ok := strings.CutPrefix(line, "args = "); ok {
			var args []string
			if err := json.Unmarshal([]byte(rest), &args); err != nil {
				t.Fatalf("args %q: %v", rest, err)
			}
			return args
		}
	}
	t.Fatal("no args line")
	return nil
}

// caseStdout reads the expected stdout, a ”' literal.
func caseStdout(t *testing.T, toml string) string {
	t.Helper()
	_, rest, ok := strings.Cut(toml, "stdout = '''\n")
	if !ok {
		t.Fatal("no stdout literal")
	}
	out, _, ok := strings.Cut(rest, "'''")
	if !ok {
		t.Fatal("unterminated stdout literal")
	}
	return out
}

// schemaFor is the Success_* schema file for a read form, keyed like runJSON, or
// "" for an unknown form.
func schemaFor(args []string) string {
	var a []string
	for _, x := range args {
		if x != "--json" {
			a = append(a, x)
		}
	}
	at := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	switch at(0) {
	case "version", "--version", "-v":
		return "Success_Version.json"
	case "settings":
		return "Success_Loaded.json"
	case "read":
		return "Success_Read.json"
	case "artifacts":
		return "Success_ArtifactList.json"
	case "next":
		return "Success_NextList.json"
	case "view":
		return "Success_View.json"
	case "status":
		if len(a) == 2 {
			return "Success_PlanStatus.json"
		}
		return "Success_Status.json"
	case "switch":
		return "Success_KnownList.json"
	case "env":
		return "Success_EnvFlags.json"
	case "pr":
		return "pr"
	case "repo":
		return "Success_RepoList.json"
	case "tickets":
		return map[string]string{
			"check": "Success_TicketsCheck.json", "status": "Success_TicketsStatus.json",
			"list": "Success_TicketList.json", "order": "Success_TicketsOrder.json",
		}[at(1)]
	case "references":
		return "Success_ReferenceCheck.json"
	case "source":
		if at(1) == "show" {
			return "Success_Source.json"
		}
		return "Success_SourceList.json"
	case "adr":
		if at(1) == "show" {
			return "Success_Adr.json"
		}
		return "Success_AdrList.json"
	case "idea":
		if at(1) == "show" {
			return "Success_IdeaSummary.json"
		}
		return "Success_IdeaList.json"
	case "estimate":
		switch at(1) {
		case "show":
			return "Success_Estimate.json"
		case "history":
			return "Success_EstimateHistory.json"
		}
		return "Success_EstimateList.json"
	}
	return ""
}

func compile(t *testing.T, file string) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	if file == "pr" {
		doc, err := jsonschema.UnmarshalJSON(strings.NewReader(prTemplateSchema))
		if err != nil {
			t.Fatal(err)
		}
		if err := c.AddResource("mem:///pr.json", doc); err != nil {
			t.Fatal(err)
		}
		file = "mem:///pr.json"
	} else {
		abs, err := filepath.Abs(filepath.Join(schemaDir, file))
		if err != nil {
			t.Fatal(err)
		}
		file = abs
	}
	s, err := c.Compile(file)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return s
}

func validate(t *testing.T, s *jsonschema.Schema, doc string) error {
	t.Helper()
	v, err := jsonschema.UnmarshalJSON(strings.NewReader(doc))
	if err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	return s.Validate(v)
}

// Every JSON case's expected stdout validates against its schema. The Go
// binary's output equals that stdout byte for byte (the JSON ratchet), so this
// validates what Go prints.
func TestJSONCasesMatchTheirSchemas(t *testing.T) {
	dirs, err := filepath.Glob("../../fixtures/json-cases/*/case.toml")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases: %v", err)
	}
	failure := compile(t, "Failure.json")
	for _, f := range dirs {
		name := filepath.Base(filepath.Dir(f))
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			toml := string(raw)
			out := placeholders.Replace(caseStdout(t, toml))
			var probe map[string]json.RawMessage
			if err := json.Unmarshal([]byte(out), &probe); err != nil {
				t.Fatalf("stdout is not a JSON object: %v", err)
			}
			schema := failure
			if _, isError := probe["error"]; !isError {
				file := schemaFor(caseArgs(t, toml))
				if file == "" {
					t.Fatalf("no schema for args %v", caseArgs(t, toml))
				}
				schema = compile(t, file)
			}
			if err := validate(t, schema, out); err != nil {
				t.Errorf("does not validate: %v", err)
			}
		})
	}
}

// caseStdoutAny is the expected stdout of a go-case: a triple-quoted literal or
// a basic string (its escapes are JSON's).
func caseStdoutAny(t *testing.T, toml string) string {
	t.Helper()
	if strings.Contains(toml, "stdout = '''\n") {
		return caseStdout(t, toml)
	}
	for _, line := range strings.Split(toml, "\n") {
		if rest, ok := strings.CutPrefix(line, "stdout = "); ok {
			var s string
			if err := json.Unmarshal([]byte(rest), &s); err != nil {
				t.Fatalf("stdout %q: %v", rest, err)
			}
			return s
		}
	}
	t.Fatal("no stdout")
	return ""
}

// The read cases' JSON output validates: successes against
// Success_Read.json, failures (TooLarge with bytes included) against Failure.json.
func TestReadCasesMatchTheirSchemas(t *testing.T) {
	files, err := filepath.Glob("../../fixtures/cases/read-*/case.toml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no cases: %v", err)
	}
	failure, success := compile(t, "Failure.json"), compile(t, "Success_Read.json")
	checked := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		toml := string(raw)
		if !slices.Contains(caseArgs(t, toml), "--json") || !strings.Contains(toml, "stdout = ") {
			continue
		}
		name := filepath.Base(filepath.Dir(f))
		t.Run(name, func(t *testing.T) {
			out := caseStdoutAny(t, toml)
			var probe map[string]json.RawMessage
			if err := json.Unmarshal([]byte(out), &probe); err != nil {
				t.Fatalf("stdout is not a JSON object: %v", err)
			}
			schema := success
			if _, isError := probe["error"]; isError {
				schema = failure
			}
			if err := validate(t, schema, out); err != nil {
				t.Errorf("does not validate: %v", err)
			}
			if strings.Contains(out, `"TooLarge"`) && !strings.Contains(out, `"bytes": 2097152`) {
				t.Errorf("TooLarge without bytes: %s", out)
			}
		})
		checked++
	}
	if checked < 10 {
		t.Errorf("only %d read cases checked", checked)
	}
}

func TestReadSchemaRejectsMutations(t *testing.T) {
	good := `{"schema":1,"data":"x","warnings":[]}`
	s := compile(t, "Success_Read.json")
	if err := validate(t, s, good); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"data not a string": `{"schema":1,"data":{},"warnings":[]}`,
		"no warnings":       `{"schema":1,"data":"x"}`,
		"wrong schema":      `{"schema":2,"data":"x","warnings":[]}`,
	} {
		if err := validate(t, s, bad); err == nil {
			t.Errorf("%s: validated", name)
		}
	}
}

func TestWatchEventSchema(t *testing.T) {
	s := compile(t, "WatchEvent.json")
	for _, good := range []string{
		`{"schema":1,"data":{"changed":[],"reloadAll":true}}`,
		`{"schema":1,"data":{"changed":[{"kind":"state"},{"kind":"ticket","id":"S-1","change":null},{"kind":"adr"}],"reloadAll":false}}`,
	} {
		if err := validate(t, s, good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for name, bad := range map[string]string{
		"no reloadAll":    `{"schema":1,"data":{"changed":[]}}`,
		"extra data key":  `{"schema":1,"data":{"changed":[],"reloadAll":true,"x":1}}`,
		"extra top key":   `{"schema":1,"data":{"changed":[],"reloadAll":true},"warnings":[]}`,
		"unknown kind":    `{"schema":1,"data":{"changed":[{"kind":"nope"}],"reloadAll":false}}`,
		"changed missing": `{"schema":1,"data":{"reloadAll":false}}`,
		"wrong schema":    `{"schema":2,"data":{"changed":[],"reloadAll":false}}`,
	} {
		if err := validate(t, s, bad); err == nil {
			t.Errorf("%s: validated", name)
		}
	}
}

// The watch-json case's line, and the lines of a short live watch, validate.
func TestWatchLinesMatchWatchEvent(t *testing.T) {
	s := compile(t, "WatchEvent.json")
	raw, err := os.ReadFile("../../fixtures/cases/watch-json/case.toml")
	if err != nil {
		t.Fatal(err)
	}
	if err := validate(t, s, caseStdoutAny(t, string(raw))); err != nil {
		t.Errorf("watch-json case: %v", err)
	}

	root := newRoot(t)
	putFile(t, root, "plan/specs/1-x/tickets/S-1.md", []byte("a"))
	w := startWatch(t, root, "--json")
	lines := []string{w.next()}
	putFile(t, root, "plan/specs/1-x/tickets/S-1.md", []byte("b"))
	lines = append(lines, w.until(`"kind":"ticket"`))
	putFile(t, root, "STATE.json", []byte("{}"))
	lines = append(lines, w.until(`"kind":"state"`))
	if err := os.RemoveAll(filepath.Join(root, "plan", "specs")); err != nil {
		t.Fatal(err)
	}
	lines = append(lines, w.until(`"reloadAll":true`))
	w.finish()
	for _, l := range lines {
		if err := validate(t, s, l); err != nil {
			t.Errorf("%s: %v", l, err)
		}
	}
}

func TestSchemaTestRejectsAMutatedEnvelope(t *testing.T) {
	raw, err := os.ReadFile("../../fixtures/json-cases/json-version/case.toml")
	if err != nil {
		t.Fatal(err)
	}
	good := caseStdout(t, string(raw))
	s := compile(t, "Success_Version.json")
	if err := validate(t, s, good); err != nil {
		t.Fatalf("good envelope: %v", err)
	}
	for name, bad := range map[string]string{
		"wrong type":       strings.Replace(good, `"dev"`, `7`, 1),
		"missing field":    strings.Replace(good, `"version"`, `"versio"`, 1),
		"warnings missing": strings.Replace(good, `"warnings"`, `"warns"`, 1),
	} {
		if bad == good {
			t.Fatalf("%s: the mutation changed nothing", name)
		}
		if err := validate(t, s, bad); err == nil {
			t.Errorf("%s: validated", name)
		}
	}
	// A success envelope is not a failure.
	if err := validate(t, compile(t, "Failure.json"), good); err == nil {
		t.Error("a success validated as a Failure")
	}
}

// A Build row without change or changeClosed fails Success_View.json (AC2).
func TestViewRowNeedsChangeFields(t *testing.T) {
	raw, err := os.ReadFile("../../fixtures/json-cases/json-view-plans-closed-inbox/case.toml")
	if err != nil {
		t.Fatal(err)
	}
	out := placeholders.Replace(caseStdout(t, string(raw)))
	s := compile(t, "Success_View.json")
	if err := validate(t, s, out); err != nil {
		t.Fatalf("the case does not validate: %v", err)
	}
	for _, field := range []string{"change", "changeClosed"} {
		var doc map[string]any
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatal(err)
		}
		cols := doc["data"].(map[string]any)["build"].(map[string]any)["columns"].(map[string]any)
		n := 0
		for _, rows := range cols {
			for _, r := range rows.([]any) {
				delete(r.(map[string]any), field)
				n++
			}
		}
		if n == 0 {
			t.Fatal("the case has no rows")
		}
		broken, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := validate(t, s, string(broken)); err == nil {
			t.Errorf("rows without %q validate", field)
		}
	}
}
