package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/fixtures"
)

// The --json contract (spec R5, ADR-0004), checked over every case in
// fixtures/json-cases/. The cases themselves run in CI against the Rust daiku only:
// Go has no --json.
//
// Each case's expected output must be one envelope with nothing on stderr: data and
// warnings with exit 0 (tickets check exits 1 when its report has errors), or an error
// with exit 1. Every read form must have a data case and an error case, so a form can't
// lose its --json path without a test noticing.
//
// Each case json-<name> uses the inputs of the Go case fixtures/cases/<name> plus
// --json, and is checked against it: the same exit code, an error message that is Go's
// stderr, and warnings that are Go's "warning: " lines (N-0002).

// forms are every read form in spec R5: its name, and why it has no data case or no
// error case, when it hasn't.
var forms = []struct{ name, noData, noError string }{
	{"status", "", ""},
	{"pr", "", ""},
	{"status <plan>", "", ""},
	{"switch", "", ""},
	{"settings", "", ""},
	{"artifacts", "", ""},
	{"next", "", ""},
	{"view", "", ""},
	{"source list", "", ""},
	{"source show", "", ""},
	{"adr list", "", ""},
	{"adr show", "", ""},
	{"idea list", "", "Go's idea list has no failing path (ERROR-PATHS.md)"},
	{"idea show", "", ""},
	{"estimate list", "", ""},
	{"estimate show", "", ""},
	{"estimate history", "", ""},
	{"tickets check", "", ""},
	{"tickets status", "", ""},
	{"tickets list", "", ""},
	{"tickets order", "", ""},
	{"repo list", "", ""},
	{"references check", "", ""},
	{"env", "", ""},
	{"version", "", "version can't fail"},
	// A group with no verb answers with its usage block (N-0002).
	{"tickets", "a bare group is only a usage error", ""},
	{"idea", "a bare group is only a usage error", ""},
	{"repo", "a bare group is only a usage error", ""},
	{"estimate", "a bare group is only a usage error", ""},
}

// noTwin are the JSON cases with no Go case of the same name, and the Go case whose
// starting files each one takes.
var noTwin = [][2]string{
	{"json-artifacts-usage", "artifacts-no-args"},
	{"json-next-usage", "next-extra-argument"},
	{"json-next-control-chars", "next"},
	{"json-tickets-list-usage", "tickets-list-extra-argument"},
	{"json-tickets-check-corrupt-state", "status-corrupt-state"},
	{"json-tickets-status-corrupt-state", "status-corrupt-state"},
	{"json-view-adrs", "adr-list"},
	{"json-view-build-implement", "status-build-archived-repo"},
	{"json-view-build-ship", "gate-build-ship-complete"},
	{"json-view-build-ticket-draft", "build-new-again"},
	{"json-view-build-two-in-repo", "gate-build-repo-held"},
	{"json-view-git-build-implement", "gate-git-build-implement"},
	{"json-view-git-build-ship", "gate-git-ship-complete"},
	{"json-view-git-build-ticket-draft", "view-no-json"},
	{"json-view-git-init", "change-new-git"},
	{"json-view-git-plan-architecture-approved", "gate-git-breakdown"},
	{"json-view-git-plan-breakdown-approved", "view-no-json"},
	{"json-view-git-plan-intake-draft", "status-git-workspace"},
	{"json-view-git-plan-publish-in-progress", "view-no-json"},
	{"json-view-git-plan-published", "build-new-git"},
	{"json-view-git-plan-spec-ready", "gate-git-spec"},
	{"json-view-ideas", "idea-drop"},
	{"json-view-init", "status-no-change"},
	{"json-view-next-mixed", "next"},
	{"json-view-plan-architecture-approved", "build-new-draft-ticket"},
	{"json-view-plan-breakdown-approved", "build-new-archived-repo"},
	{"json-view-plan-closed-change", "change-close-already-closed"},
	{"json-view-plan-intake-draft", "status-corrupt-state"},
	{"json-view-plan-publish-in-progress", "tickets-check-go-published-html"},
	{"json-view-plan-published", "artifacts-control-chars"},
	{"json-view-plan-spec-ready", "gate-architecture-no-diagrams"},
	{"json-view-outside-workspace", "view-no-json"},
	{"json-view-usage", "view-no-json"},
	{"json-view-unknown-flag", "view-no-json"},
	{"json-view-next-mixed-aged", "next"},
	{"json-view-plans-closed-inbox", "next"},
	{"json-view-idea-unreadable", "idea-list"},
	{"json-view-control-chars", "view-no-json"},
	{"json-artifacts-control-chars-escaped", "artifacts-control-chars"},
}

const fixturesDir = "../../fixtures"

func jsonCases(t *testing.T) []fixtures.Case {
	t.Helper()
	cases, err := fixtures.LoadCases(fixturesDir+"/json-cases", nil)
	if err != nil {
		t.Fatalf("load fixtures/json-cases: %v", err)
	}
	return cases
}

// form is the read form a case's arguments name.
func form(argv []string) string {
	var args []string
	for _, a := range argv {
		if a != "--json" {
			args = append(args, a)
		}
	}
	if len(args) == 0 {
		return ""
	}
	switch first := args[0]; {
	case first == "--version" || first == "-v" || first == "version":
		return "version"
	case first == "status" && len(args) == 2 && !strings.HasPrefix(args[1], "-"):
		return "status <plan>"
	case first == "references":
		return "references check"
	case (first == "source" || first == "adr") && len(args) > 1 && (args[1] == "list" || args[1] == "show"):
		return first + " " + args[1]
	case first == "source" || first == "adr":
		return first + " list"
	case (first == "idea" || first == "estimate" || first == "tickets" || first == "repo") && len(args) > 1:
		return first + " " + args[1]
	}
	return args[0]
}

// parseDoc reads stdout as one JSON document.
func parseDoc(s string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing characters")
	}
	return v, nil
}

func isString(v any) bool {
	_, ok := v.(string)
	return ok
}

func TestEveryCaseHoldsOneEnvelope(t *testing.T) {
	cases := jsonCases(t)
	if len(cases) == 0 {
		t.Fatal("fixtures/json-cases holds no cases")
	}
	var problems []string
	for _, c := range cases {
		name := c.Name
		expect := c.Spec.Expect
		if expect == nil {
			problems = append(problems, name+": not captured")
			continue
		}
		if !slices.Contains(c.Spec.Args, "--json") {
			problems = append(problems, name+": args lack --json")
		}
		if expect.Stderr != "" || expect.StderrBytes != "" {
			problems = append(problems, name+": writes to stderr")
		}
		if len(expect.Changes) != 0 {
			problems = append(problems, name+": a read changed the workspace")
		}
		doc, err := parseDoc(expect.Stdout)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: stdout isn't one JSON document: %v", name, err))
			continue
		}
		obj, ok := doc.(map[string]any)
		if !ok {
			problems = append(problems, name+": the envelope isn't an object")
			continue
		}
		if n, ok := obj["schema"].(json.Number); !ok || n.String() != "1" {
			problems = append(problems, name+": schema isn't 1")
		}
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		switch strings.Join(keys, ",") {
		case "data,schema,warnings":
			warnings, ok := obj["warnings"].([]any)
			allStrings := ok
			for _, w := range warnings {
				if !isString(w) {
					allStrings = false
				}
			}
			if !allStrings {
				problems = append(problems, name+": warnings isn't a list of strings")
			}
			hasErrors := false
			if data, ok := obj["data"].(map[string]any); ok {
				if errs, ok := data["errors"].([]any); ok && len(errs) > 0 {
					hasErrors = true
				}
			}
			want := int32(0)
			if form(c.Spec.Args) == "tickets check" && hasErrors {
				want = 1
			}
			if expect.Exit != want {
				problems = append(problems, fmt.Sprintf("%s: data with exit %d", name, expect.Exit))
			}
		case "error,schema":
			e, ok := obj["error"].(map[string]any)
			if !ok || len(e) != 2 || !isString(e["kind"]) || !isString(e["message"]) {
				problems = append(problems, name+": error isn't {kind, message}")
			}
			if expect.Exit != 1 {
				problems = append(problems, fmt.Sprintf("%s: error with exit %d", name, expect.Exit))
			}
		default:
			problems = append(problems, fmt.Sprintf("%s: envelope keys %q", name, keys))
		}
	}
	if len(problems) != 0 {
		t.Error(strings.Join(problems, "\n"))
	}
}

func TestEveryReadFormHasADataAndAnErrorCase(t *testing.T) {
	type seenForm struct{ data, err bool }
	seen := map[string]*seenForm{}
	for _, c := range jsonCases(t) {
		expect := c.Spec.Expect
		if expect == nil {
			continue
		}
		f := form(c.Spec.Args)
		if seen[f] == nil {
			seen[f] = &seenForm{}
		}
		if strings.Contains(expect.Stdout, `"error": {`) {
			seen[f].err = true
		} else {
			seen[f].data = true
		}
	}
	var problems []string
	for _, f := range forms {
		s := seen[f.name]
		if s == nil {
			s = &seenForm{}
		}
		delete(seen, f.name)
		if !s.data && f.noData == "" {
			problems = append(problems, f.name+": no data case")
		}
		if s.data && f.noData != "" {
			problems = append(problems, f.name+": a data case for a form that has none")
		}
		if !s.err && f.noError == "" {
			problems = append(problems, f.name+": no error case")
		}
	}
	var extra []string
	for f := range seen {
		extra = append(extra, f)
	}
	sort.Strings(extra)
	for _, f := range extra {
		problems = append(problems, f+": a case for a form that isn't in FORMS")
	}
	if len(problems) != 0 {
		t.Error(strings.Join(problems, "\n"))
	}
}

// stderrText is the Go case's stderr, as text.
func stderrText(t *testing.T, c fixtures.Case) string {
	t.Helper()
	b, err := c.Spec.Expect.StderrBytesValue()
	if err != nil {
		t.Fatal(err)
	}
	return string(bytes.ToValidUTF8(b, []byte("\xef\xbf\xbd")))
}

func TestEveryCaseAgreesWithItsGoTwin(t *testing.T) {
	goCases, err := fixtures.LoadCases(fixturesDir+"/cases", nil)
	if err != nil {
		t.Fatalf("load fixtures/cases: %v", err)
	}
	goByName := map[string]fixtures.Case{}
	for _, c := range goCases {
		goByName[c.Name] = c
	}
	json_ := jsonCases(t)
	var names []string
	for _, c := range json_ {
		names = append(names, c.Name)
	}
	var problems []string
	for _, nt := range noTwin {
		if !slices.Contains(names, nt[0]) {
			problems = append(problems, fmt.Sprintf("NO_TWIN names %s, which isn't a JSON case", nt[0]))
		}
		if _, ok := goByName[nt[1]]; !ok {
			problems = append(problems, fmt.Sprintf("NO_TWIN: %s's source %s isn't a Go case", nt[0], nt[1]))
		}
	}
	for _, c := range json_ {
		name := c.Name
		listed := slices.ContainsFunc(noTwin, func(nt [2]string) bool { return nt[0] == name })
		twin, hasTwin := goByName[strings.TrimPrefix(name, "json-")]
		if !strings.HasPrefix(name, "json-") {
			hasTwin = false
		}
		if !hasTwin {
			if !listed {
				problems = append(problems, name+": no Go twin, and not in NO_TWIN")
			}
			continue
		}
		if listed {
			problems = append(problems, fmt.Sprintf("%s: in NO_TWIN, but %s exists", name, twin.Name))
			continue
		}
		mine, theirs := c.Spec.Expect, twin.Spec.Expect
		if mine == nil || theirs == nil {
			problems = append(problems, name+": it or its twin isn't captured")
			continue
		}
		if mine.Exit != theirs.Exit {
			problems = append(problems, fmt.Sprintf("%s: exit %d where %s exits %d", name, mine.Exit, twin.Name, theirs.Exit))
		}
		doc, err := parseDoc(mine.Stdout)
		if err != nil {
			continue // TestEveryCaseHoldsOneEnvelope reports it
		}
		obj, _ := doc.(map[string]any)
		stderr := stderrText(t, twin)
		if e, ok := obj["error"].(map[string]any); ok && isString(e["message"]) {
			message := e["message"].(string)
			want := strings.TrimSuffix(stderr, "\n")
			if message != want {
				problems = append(problems, fmt.Sprintf("%s: message %q isn't %s's stderr %q", name, message, twin.Name, want))
			}
		} else if warnings, ok := obj["warnings"].([]any); ok {
			var got []string
			for _, w := range warnings {
				s, _ := w.(string)
				got = append(got, "warning: "+s)
			}
			var want []string
			for _, l := range strings.Split(stderr, "\n") {
				if strings.HasPrefix(l, "warning: ") {
					want = append(want, strings.TrimSuffix(l, "\r"))
				}
			}
			if !slices.Equal(got, want) {
				problems = append(problems, fmt.Sprintf("%s: warnings %q aren't %s's %q", name, got, twin.Name, want))
			}
		}
	}
	if len(problems) != 0 {
		t.Error(strings.Join(problems, "\n"))
	}
}
