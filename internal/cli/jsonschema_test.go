package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// prTemplateSchema stands in for a schema docs/json-schema/ doesn't have: Rust
// exports none for `pr --template`.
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
	case "artifacts":
		return "Success_ArtifactList.json"
	case "next":
		return "Success_NextList.json"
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
