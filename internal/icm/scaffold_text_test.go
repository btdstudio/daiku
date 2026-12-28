package icm

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/scaffold"
)

// Scaffold text for diagrams, the narrative and requirement citations (S-0030).

// AC3: a fresh workspace's architecture template has ## Diagrams right after
// the Overview section, and each required diagram precedes a mermaid fence.
func TestScaffoldArchitectureTemplateDiagrams(t *testing.T) {
	dir := t.TempDir()
	if _, err := Scaffold(dir, Options{NoGit: true}, "none"); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureRoom(dir, PlanRoom); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "plan", "04_architecture", "templates", "architecture.md"))
	if err != nil {
		t.Fatal(err)
	}
	var h2 []string
	lines := strings.Split(string(data), "\n")
	for _, l := range lines {
		if strings.HasPrefix(l, "## ") {
			h2 = append(h2, l)
		}
	}
	if len(h2) < 2 || h2[0] != "## Overview" || h2[1] != "## Diagrams" {
		t.Fatalf("sections = %q, want ## Overview then ## Diagrams", h2)
	}
	for _, heading := range []string{"### Context", "### Layers", "### Flow:"} {
		found := false
		for i, l := range lines {
			if !strings.HasPrefix(l, heading) {
				continue
			}
			for _, next := range lines[i+1:] {
				if strings.HasPrefix(next, "#") {
					break
				}
				if next == "```mermaid" {
					found = true
					break
				}
			}
		}
		if !found {
			t.Errorf("%s has no mermaid fence", heading)
		}
	}
}

// AC5: the personas, contexts, spec template and AGENTS.md carry the new
// guidance.
func TestScaffoldGuidanceText(t *testing.T) {
	for _, tc := range []struct{ file, want string }{
		{"04_architecture/templates/architecture.md", "Use standard `mermaid`"},
		{"04_architecture/templates/architecture.md", "about 15 nodes per diagram"},
		{"04_architecture/templates/architecture.md", "Every repo in the change appears in Layers"},
		{"04_architecture/templates/architecture.md", "in backticks"},
		{"04_architecture/personas/architect.md", "Draw the `## Diagrams`"},
		{"04_architecture/context.md", "`<!-- daiku:narrative -->`"},
		{"04_architecture/context.md", "about 250 words"},
		{"04_architecture/context.md", "run `daiku overview` first"},
		{"05_breakdown/context.md", "refresh the narrative"},
		{"05_breakdown/personas/architect.md", "[--requirements <id,...>]"},
		{"05_breakdown/personas/architect.md", "cites the requirements it satisfies"},
		{"05_breakdown/personas/architect.md", "stories and tasks with no parent"},
		{"05_breakdown/personas/architect.md", "one reviewable PR"},
		{"05_breakdown/personas/architect.md", "too large to review"},
		{"05_breakdown/personas/architect.md", "ship at different times"},
		{"05_breakdown/personas/architect.md", "A repo's only story drops the template's split-reason line"},
		{"05_breakdown/personas/architect.md", "more than 8 stories"},
		{"05_breakdown/personas/architect.md", "Never add an epic or feature to group one"},
		{"05_breakdown/personas/architect.md", "There are no release tickets"},
		{"05_breakdown/personas/architect.md", "its last story"},
		{"05_breakdown/personas/architect.md", "a native ticket in the build room's inbox"},
		{"05_breakdown/personas/architect.md", "Tickets, not file-scoped tasks"},
		{"05_breakdown/personas/architect.md", "Never set `status: ready`"},
		{"05_breakdown/personas/architect.md", "publish target groups tickets"},
		{"05_breakdown/personas/architect.md", "Add an epic only above two or more features"},
		{"05_breakdown/personas/architect.md", "it isn't a target"},
		{"05_breakdown/personas/architect.md", "Use a task for work in one repo"},
		{"05_breakdown/personas/architect.md", "`depends_on` the last story of the repo it bumps"},
		{"05_breakdown/personas/architect.md", "A story lands in one repo"},
		{"05_breakdown/templates/ticket.md", "too large to review as one PR"},
		{"05_breakdown/context.md", "features and epics only where grouping helps"},
		{"AGENTS.md", "features and epics only where grouping helps"},
		{"AGENTS.md", "Edits inside daiku's `##` sections are overwritten by `daiku update`"},
		{"AGENTS.md", "Any phase may also open a file listed in `references/index.md`"},
		{"AGENTS.md", "references/ # reference files + your own index.md (daiku never edits it)"},
		{"references/context.md", "`purpose`, `from` and `added` are required"},
		{"references/context.md", "`summary` is optional, but required when an agent may not be able to read the format"},
		{"references/context.md", "start it with `AI chat`"},
		{"references/context.md", "`index.md` is yours: daiku never creates, edits or overwrites it"},
		{"references/context.md", "`daiku references check` warns about"},
		{"references/context.md", "A folder isn't an entry: list each file in it separately"},
		{"ideas/context.md", "An idea isn't a change"},
		{"ideas/context.md", "Ideas are dropped, never deleted"},
		{"ideas/context.md", "`daiku idea new` uses a built-in copy of `templates/summary.md`"},
		{"ideas/context.md", "An idea can be promoted more than once, to split it"},
		{"ideas/context.md", "Promote only when the person asks"},
		{"ideas/context.md", "goes in that idea's log"},
		{"ideas/context.md", "a `from` that starts with `AI chat`"},
		{"ideas/personas/facilitator.md", "Draw out the person's options before offering your own"},
		{"ideas/personas/facilitator.md", "Label who raised each option in the log: person or agent"},
		{"ideas/personas/facilitator.md", "Skip a step only by noting the skip and the reason in the log"},
		{"ideas/personas/facilitator.md", "Write the session's entry in `log.md` before you stop"},
		{"ideas/personas/facilitator.md", "Append to the log, never rewrite it"},
		{"ideas/personas/facilitator.md", "Never write intakes, specs or tickets. Never promote an idea unless the person asks"},
		{"ideas/personas/facilitator.md", "a `from` that starts with `AI chat`"},
		{"ideas/templates/log-entry.md", "**Questions asked**"},
		{"ideas/templates/log-entry.md", "<option> (person)"},
		{"ideas/templates/log-entry.md", "<option> (agent)"},
		{"ideas/templates/log-entry.md", "**Choice**"},
		{"ideas/templates/log-entry.md", "**Reason**"},
		{"AGENTS.md", "| Work an idea | `ideas/` | facilitator | `deep` | `ideas/context.md`, `ideas/<n>-<slug>/*`, `references/index.md` | `plan/specs/*`, the repos |"},
		{"AGENTS.md", "**Think an idea through**: `daiku idea new \"Title\"`"},
		{"AGENTS.md", "- Ideas: `ideas/<n>-<slug>/summary.md|log.md`"},
		{"AGENTS.md", "ideas/ # ideas, one <n>-<slug>/ folder each (summary.md, log.md)"},
		{"AGENTS.md", "estimates/ # the estimates room, once `daiku estimate new` has run"},
		{"sync.md", "only for a ticket that has a parent"},
		{"sync-examples/github.md", "needed only when the change has epics or features"},
		{"sync.md", "Its parent (if it has one)"},
		{"sync-examples/github.md", "Its parent (if it has one)"},
		{"sync-examples/github.md", "Only for a ticket that has a parent"},
		{"sync-examples/github.md", "needs no planning repo"},
		{"03_spec/personas/analyst.md", "on one line"},
		{"03_spec/templates/functional-spec.md", "all on one line"},
		{"AGENTS.md", "and where the diff is, not your view of the change"},
		{"AGENTS.md", "It never hands the review on"},
		{"AGENTS.md", "The session answers under each finding, and never removes or re-grades one"},
		{"AGENTS.md", "it asks the person: a new session, or here, marked not independent"},
		{"AGENTS.md", "This overrides `## Model routing`"},
		{"AGENTS.md", "run `deep` tasks in the session, except some build reviews"},
		{"build/04_refactoring/personas/reviewer.md", "Look for faults, not for confirmation"},
		{"build/04_refactoring/personas/reviewer.md", "Check each finding against the code before you report it"},
		{"build/04_refactoring/personas/reviewer.md", "No findings is a valid result"},
		{"build/04_refactoring/personas/reviewer.md", "Run tests and trial breaks in a copy with all uncommitted changes and new files"},
		{"build/04_refactoring/personas/reviewer.md", "who reviewed (a subagent, a new session or the same session), on which model, and whether they wrote any of the design, tasks or code"},
		{"build/04_refactoring/personas/reviewer.md", "A later review keeps the earlier findings and their answers"},
		{"AGENTS.md", "Except some build reviews, a `deep` task runs in the session: if the session isn't on the `deep` model"},
		{"AGENTS.md", "A session the person opens to review a build does it itself. Otherwise, if the session or its subagents wrote any of the build's design, tasks or code, or it can't tell, the `review` phase goes to a new subagent that hasn't seen the conversation"},
		{"AGENTS.md", "Use the `deep` model, else the session's, and say so"},
		{"build/04_refactoring/personas/reviewer.md", "Leave the answers to the session that asked for the review"},
		{"build/04_refactoring/personas/reviewer.md", "try one of your own on the riskiest behaviour"},
		{"build/04_refactoring/personas/reviewer.md", "one that can't fail and one that repeats another are findings"},
		{"build/04_refactoring/personas/reviewer.md", "Look in the diff and new files for a lowered bar"},
		{"build/04_refactoring/personas/reviewer.md", "the reason names what still covers the behaviour"},
		{"build/03_testing/personas/qa.md", "Write a new test only for a criterion that no existing test covers"},
		{"build/03_testing/personas/qa.md", "see it fail when what it's cited for is broken"},
		{"build/03_testing/personas/qa.md", "a test that stays green isn't evidence"},
		{"build/03_testing/personas/qa.md", "never in the build repo"},
		{"build/03_testing/personas/qa.md", "Fix or delete a test that stays green when what it claims to check is broken"},
		{"build/03_testing/personas/qa.md", "Where no break can be tried, say why"},
		{"build/02_implementation/personas/coder.md", "Where none covers it yet, change or extend an existing one before adding one"},
		{"build/02_implementation/personas/coder.md", "Test each behaviour once, at the cheapest level that can catch the fault"},
		{"build/02_implementation/personas/coder.md", "first see a test fail because of it"},
		{"build/02_implementation/personas/coder.md", "fix the cause, not the symptom"},
		{"build/01_design/personas/analyst.md", "Ask one question at a time, each with your best guess"},
		{"build/01_design/personas/analyst.md", "get a clear yes"},
		{"build/01_design/personas/analyst.md", "return your questions and guesses"},
		{"03_spec/personas/analyst.md", "Ask one question at a time, each with your best guess"},
		{"03_spec/personas/analyst.md", "get a clear yes"},
		{"03_spec/personas/analyst.md", "return your questions and guesses"},
		{"ideas/personas/facilitator.md", "Ask one question at a time"},
		{"ideas/personas/facilitator.md", "get a clear yes"},
		// The `daiku tickets new ...` usage line moved into daiku help (N-0027).
	} {
		data := scaffoldText(t, tc.file)
		// Whitespace is collapsed, so rewrapping a paragraph can't hide a phrase.
		if !strings.Contains(strings.Join(strings.Fields(data), " "), tc.want) {
			t.Errorf("%s lacks %q", tc.file, tc.want)
		}
	}
}

// AC4: no description of breakdown in the scaffold says it always produces epics
// and features. Whitespace is collapsed, so a rewrap can't hide it. (The repo
// README's wording is checked in the daiku package.)
func TestBreakdownWordingIsNotAlwaysEpics(t *testing.T) {
	for name, text := range scaffoldMarkdown(t) {
		flat := strings.Join(strings.Fields(text), " ")
		for _, old := range []string{"epics, features, stories and tasks", "epics, then features"} {
			if strings.Contains(flat, old) {
				t.Errorf("%s still says %q", name, old)
			}
		}
	}
}

// AC4: every routing row can read the references index.
func TestRoutingRowsReadTheReferencesIndex(t *testing.T) {
	rows := 0
	inTable := false
	for _, line := range strings.Split(scaffoldText(t, "AGENTS.md"), "\n") {
		switch {
		case strings.HasPrefix(line, "| Task / Intent"):
			inTable = true
		case inTable && strings.HasPrefix(line, "|---"):
		case inTable && strings.HasPrefix(line, "| "):
			rows++
			cells := strings.Split(line, "|")
			if len(cells) != 8 || !strings.Contains(cells[5], "`references/index.md`") {
				t.Errorf("a routing row's Read column lacks references/index.md: %s", line)
			}
		default:
			inTable = false
		}
	}
	if rows < 8 {
		t.Errorf("found %d routing rows, want at least 8", rows)
	}
}

// N3: the references guide names no third-party tool.
func TestReferencesGuideNamesNoTools(t *testing.T) {
	text := strings.ToLower(scaffoldText(t, "references/context.md"))
	for _, tool := range []string{"obsidian", "notion", "confluence", "chatgpt", "claude", "gemini", "copilot", "slack", "github", "google", "onenote", "evernote"} {
		if strings.Contains(text, tool) {
			t.Errorf("references/context.md names %q", tool)
		}
	}
}

// AC10: the facilitator works in five ordered steps.
func TestFacilitatorStepsAreInOrder(t *testing.T) {
	text := strings.Join(strings.Fields(scaffoldText(t, "ideas/personas/facilitator.md")), " ")
	last := -1
	for n, step := range []string{
		"1. **Clarify the problem.**",
		"2. **Let it grow.**",
		"3. **Challenge it with a pre-mortem.**",
		"4. **Cut scope.**",
		"5. **Update the summary.**",
	} {
		i := strings.Index(text, step)
		if i < 0 {
			t.Fatalf("step %d, %q, isn't in the persona", n+1, step)
		}
		if i < last {
			t.Errorf("step %d, %q, comes before an earlier step", n+1, step)
		}
		if strings.Count(text, step) != 1 {
			t.Errorf("step %d, %q, appears more than once", n+1, step)
		}
		last = i
	}
	if strings.Contains(text, "6. **") {
		t.Error("the persona has more than five numbered steps")
	}
	// A cut becomes a no-go or a parked idea.
	for _, want := range []string{"as a no-go in the summary", "a new idea that you park"} {
		if !strings.Contains(text, want) {
			t.Errorf("step 4 lacks %q", want)
		}
	}
}

// N4: the ideas room names no third-party tool.
func TestIdeasRoomNamesNoTools(t *testing.T) {
	for _, rel := range []string{"ideas/context.md", "ideas/personas/facilitator.md", "ideas/templates/log-entry.md", "ideas/templates/summary.md"} {
		text := strings.ToLower(scaffoldText(t, rel))
		for _, tool := range []string{"obsidian", "notion", "confluence", "chatgpt", "claude", "gemini", "copilot", "slack", "github", "google", "miro", "figma", "jira"} {
			if strings.Contains(text, tool) {
				t.Errorf("%s names %q", rel, tool)
			}
		}
	}
}

// AC10 / spec R28: the scaffold ships one sync.md, at the workspace root, and the
// plan room's publisher reads it.
func TestOneSyncFileAtTheRoot(t *testing.T) {
	var found []string
	for path := range scaffoldMarkdown(t) {
		if filepath.Base(path) == "sync.md" {
			found = append(found, path)
		}
	}
	if len(found) != 1 || found[0] != "sync.md" {
		t.Fatalf("sync.md files = %v, want only the root one", found)
	}
	if !strings.Contains(scaffoldText(t, "06_publish/personas/publisher.md"), "the workspace's `sync.md`") {
		t.Error("the publisher doesn't point at the root sync.md")
	}
	if text := scaffoldText(t, "sync.md"); !strings.Contains(text, "## fetch") || !strings.Contains(text, "## push") {
		t.Error("sync.md doesn't define both push and fetch")
	}
}

// S-0070 R20, R22: the first estimate template has its six sections in order,
// daiku's two blocks in the answer and timeline, slots for the rest, and a label
// that promises nothing about the range.
func TestFirstEstimateTemplate(t *testing.T) {
	data, err := fs.ReadFile(scaffold.EstimatesFS, "templates/first.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	lines := strings.Split(text, "\n")
	if lines[0] != "# <title>" || !strings.Contains(text, "<date>") {
		t.Error("the template lacks `# <title>` or `<date>`")
	}
	last := -1
	for _, want := range []string{
		"## The answer", "<!-- daiku:answer", "<!-- /daiku:answer",
		"## Scope",
		"## Timeline", "<!-- daiku:timeline", "<!-- /daiku:timeline",
		"## Assumptions", "## Exclusions", "## What would change the range",
	} {
		var at []int
		for i, l := range lines {
			if strings.HasPrefix(l, want) {
				at = append(at, i)
			}
		}
		if len(at) != 1 || at[0] <= last {
			t.Fatalf("%q is on lines %v, want once, after line %d", want, at, last)
		}
		last = at[0]
		if strings.HasPrefix(want, "<!--") && !strings.HasSuffix(lines[last], "-->") {
			t.Errorf("marker line %q doesn't end at its -->", lines[last])
		}
	}
	if h := strings.Count(text, "\n## "); h != 6 {
		t.Errorf("%d sections, want 6", h)
	}
	flat := strings.Join(strings.Fields(text), " ")
	for _, want := range []string{"first estimate", "refine it once the work is broken into pieces", "[FILL IN: "} {
		if !strings.Contains(flat, want) {
			t.Errorf("the template lacks %q", want)
		}
	}
	// The reader sees everything but the marker lines.
	reader := regexp.MustCompile(`(?m)^<!-- .*-->$`).ReplaceAllString(text, "")
	if m := regexp.MustCompile(`(?i)\b(daiku|gates?|phases?|intake|breakdown|tickets?|rooms?|narrow\w*)\b|\{\{|<!--`).FindString(reader); m != "" {
		t.Errorf("the reader's text has %q", m)
	}
	if words := len(strings.Fields(reader)); words > 300 {
		t.Errorf("%d words, too long for one page", words)
	}
}

// S-0070 D3, D4: context.md says new uses the built-in template and a given
// version is locked, and the room has no engine template syntax.
func TestEstimatesContext(t *testing.T) {
	data, err := fs.ReadFile(scaffold.EstimatesFS, "context.md")
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{
		"`daiku estimate new` and `revise` use built-in copies of `templates/first.md` and `templates/refined.md`",
		"daiku estimate revise <id> --reason <r> [--plan <change>]", `--piece "<name>=<ticket>,<ticket>"`,
		"vN.md", "road map",
		"A given version is locked",
		"estimate.json", "v1.md", "vcs: git",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("context.md lacks %q", want)
		}
	}
	for _, stale := range []string{"the two blocks", "writes two files"} {
		if strings.Contains(flat, stale) {
			t.Errorf("context.md still says %q", stale)
		}
	}
}

// estimateDoc is an estimates room file with its whitespace collapsed, so
// rewrapping a paragraph can't hide a phrase.
func estimateDoc(t *testing.T, rel string) string {
	t.Helper()
	data, err := fs.ReadFile(scaffold.EstimatesFS, rel)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(data)), " ")
}

// estimatorSteps splits the persona into its numbered steps.
func estimatorSteps(t *testing.T) []string {
	t.Helper()
	data, err := fs.ReadFile(scaffold.EstimatesFS, "personas/estimator.md")
	if err != nil {
		t.Fatal(err)
	}
	_, how, ok := strings.Cut(string(data), "\n## Steps\n")
	if !ok {
		t.Fatal("the persona has no ## Steps")
	}
	how, _, _ = strings.Cut(how, "\n## ")
	steps := regexp.MustCompile(`(?m)^\d+\. `).Split(how, -1)[1:]
	if len(steps) == 0 {
		t.Fatal("the persona has no numbered steps")
	}
	return steps
}

// stepWith is the number of the first step that holds want.
func stepWith(t *testing.T, steps []string, want string) int {
	t.Helper()
	for i, s := range steps {
		if strings.Contains(strings.Join(strings.Fields(s), " "), want) {
			return i
		}
	}
	t.Fatalf("no step has %q", want)
	return 0
}

// S-0070 R31: at most six questions, all skippable.
func TestEstimatorAsksAtMostSixQuestions(t *testing.T) {
	steps := estimatorSteps(t)
	ask := steps[stepWith(t, steps, "at most six questions")]
	var got []string
	for _, m := range regexp.MustCompile(`(?m)^\s+- \*\*([^*]+)\.\*\*`).FindAllStringSubmatch(ask, -1) {
		got = append(got, m[1])
	}
	if want := "Scope|Similar work|Familiarity|Outside dependencies|Availability|Start date"; strings.Join(got, "|") != want {
		t.Errorf("questions = %q, want %q", got, want)
	}
	if !strings.Contains(ask, "skip") {
		t.Error("the questions aren't said to be skippable")
	}
}

// S-0070 R31: the hoped-for date comes after the range, and never moves it.
func TestEstimatorAsksTheHopedForDateAfterTheRange(t *testing.T) {
	steps := estimatorSteps(t)
	set, hoped := stepWith(t, steps, "daiku estimate set <id>"), stepWith(t, steps, "hoped-for date")
	if hoped <= set {
		t.Errorf("the hoped-for date is in step %d, set in step %d", hoped+1, set+1)
	}
	if strings.Contains(strings.ToLower(strings.Join(steps[:hoped], "")), "hope") {
		t.Error("a step before the range mentions the hoped-for date")
	}
	if !strings.Contains(steps[hoped], "never") {
		t.Error("the step doesn't say what the date never changes")
	}
}

// S-0070 R35: give is run once, after the check, and only when told to.
func TestEstimatorGivesOnlyWhenToldTo(t *testing.T) {
	steps := estimatorSteps(t)
	give := stepWith(t, steps, "daiku estimate give <id>")
	if give != len(steps)-1 || !strings.Contains(strings.Join(strings.Fields(steps[give]), " "), "only when the person says so") {
		t.Errorf("give is in step %d of %d:\n%s", give+1, len(steps), steps[give])
	}
	check := stepWith(t, steps, "against `vN.md`")
	if check >= give {
		t.Error("the check against vN.md comes after give")
	}
	for _, want := range []string{"dates", "range", "assumptions", "exclusions", "before"} {
		if !strings.Contains(steps[check], want) {
			t.Errorf("the check step lacks %q", want)
		}
	}
}

// S-0070 R16, R23, R32, R33, R35: the persona names its commands, with flags
// that exist, and covers what the requirements ask of the agent.
func TestEstimatorCovers(t *testing.T) {
	text := estimateDoc(t, "personas/estimator.md")
	for _, want := range []string{
		"daiku estimate new", "daiku estimate set <id>", "daiku estimate history", "daiku estimate give <id>",
		"--no-repo", "--pieces", "--days <n>", "your own judgment", "Assumptions", "Exclusions",
		"What would change the range", "unfamiliar", "--range <low>/<likely>/<high> --reason",
		"`estimates/output.md`", "the reader", "plain",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the persona lacks %q", want)
		}
	}
	flags := []string{"--idea", "--repo", "--no-repo", "--pieces", "--days", "--days-per-week",
		"--start", "--no-start", "--wait", "--no-wait", "--buffer", "--range", "--reason",
		"--plan", "--piece"}
	for _, f := range regexp.MustCompile(`--[a-z][a-z-]*`).FindAllString(text, -1) {
		if !slices.Contains(flags, f) {
			t.Errorf("the persona names %s, which estimate doesn't take", f)
		}
	}
}

// S-0072 R25, R30: the persona covers each step of refining.
func TestEstimatorRefines(t *testing.T) {
	data, err := fs.ReadFile(scaffold.EstimatesFS, "personas/estimator.md")
	if err != nil {
		t.Fatal(err)
	}
	_, part, ok := strings.Cut(string(data), "\n## Refine an estimate\n")
	if !ok {
		t.Fatal("the persona has no ## Refine an estimate")
	}
	part, _, _ = strings.Cut(part, "\n## ")
	text := strings.Join(strings.Fields(part), " ")
	for _, want := range []string{
		// When to revise, and with what.
		"daiku estimate revise <id> --reason", "Once the work is broken down, add `--plan <change>`",
		"Without `--plan`, it revises a given estimate",
		// Pieces.
		"Propose pieces", "plain words", "let the person correct them", "one after another",
		"no ticket id and not the word daiku", `--piece "<name>=<ticket>,<ticket>"`,
		"past work falls short, ask the person", "`--days <n>`",
		// Scope that no ticket holds, what a new version keeps, and the new range.
		"in no ticket, ask whether it is still in", "Never drop or keep it silently",
		"keeps days a week, the start date, waits and spare days", "Read them back", "ask what has changed",
		"new range next to the earlier one", "moved a lot", "ask them to check it",
		// The document.
		"**What changed and why**", "for the reader", "only what still holds",
		"the waiting may fall at any point", "work already finished",
		"**What would change the range**", "unfamiliar codebase", "two pages at most",
		// Finish, check and give.
		"`estimates/output.md`",
		"range, dates, road map, assumptions and exclusions against `vN.md`",
		"Fix differences", "only when the person says so",
		// A changed plan.
		"warns that the plan changed, tell the person", "revise again",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the refining part lacks %q", want)
		}
	}
	if strings.Index(text, "new range next to the earlier one") > strings.Index(text, "**Write.**") {
		t.Error("the new range is told after the document is written")
	}
	if strings.Contains(string(data), "need a new estimate") {
		t.Error("the persona still says a later change needs a new estimate")
	}
}

// S-0073 R36, D15: the persona covers each step of comparing.
func TestEstimatorCompares(t *testing.T) {
	data, err := fs.ReadFile(scaffold.EstimatesFS, "personas/estimator.md")
	if err != nil {
		t.Fatal(err)
	}
	_, part, ok := strings.Cut(string(data), "\n## Compare with what happened\n")
	if !ok {
		t.Fatal("the persona has no ## Compare with what happened")
	}
	part, _, _ = strings.Cut(part, "\n## ")
	text := strings.Join(strings.Fields(part), " ")
	for _, want := range []string{
		"`daiku status` says an estimate is ready", "when the person asks",
		"Ask once", "how many days of work it took", "all of it", "skip",
		"daiku estimate compare <id> --days <n>", "without `--days`",
		"doesn't know the plan, ask which", "`--plan <change>`",
		"each version's result in plain words", "shorter", "longer", "inside",
		"Mondays to Fridays from start to finish", "weekend work can make a project read short",
		"run it again",
		"finished outside daiku", "superseded",
		"for the person, not the client", "Nothing in a given document changes",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the comparing part lacks %q", want)
		}
	}
}

// S-0073 R29, R36, D15: after a correction the person is told, the document
// isn't, and a size it states is the corrected one.
func TestEstimatorSaysACorrection(t *testing.T) {
	steps := estimatorSteps(t)
	calculate := strings.Join(strings.Fields(steps[stepWith(t, steps, "daiku estimate set <id>")]), " ")
	for _, want := range []string{"past estimates ran high or low", "tell the person", "already allows for it", "Never put it in the document"} {
		if !strings.Contains(calculate, want) {
			t.Errorf("the calculating step lacks %q", want)
		}
	}
	write := strings.Join(strings.Fields(steps[stepWith(t, steps, "**Write the document.**")]), " ")
	if want := "use the corrected most likely days"; !strings.Contains(write, want) {
		t.Errorf("the writing step lacks %q", want)
	}
	text := estimateDoc(t, "personas/estimator.md")
	_, refine, _ := strings.Cut(text, "## Refine an estimate")
	refine, _, _ = strings.Cut(refine, "## Compare with what happened")
	for _, want := range []string{"past estimates ran high or low", "out of the document", "use the corrected most likely days"} {
		if !strings.Contains(refine, want) {
			t.Errorf("the refining part lacks %q", want)
		}
	}
}

// S-0073 R37: context.md covers the comparison and what learns from it.
func TestEstimatesContextCompares(t *testing.T) {
	text := estimateDoc(t, "context.md")
	for _, want := range []string{
		"`comparison`", "`correction`", "daiku estimate compare <id> [--days <n>] [--plan <change>]",
		"first given version of each compared estimate", "same basis", "active days", "never scaled",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("context.md lacks %q", want)
		}
	}
}

// S-0070 R34: output.md writes a local file and publishes nothing unasked.
func TestEstimatesOutput(t *testing.T) {
	text := estimateDoc(t, "output.md")
	for _, want := range []string{"local file", "Publish nothing unless the person asks", "output-examples/", "hidden comment lines"} {
		if !strings.Contains(text, want) {
			t.Errorf("output.md lacks %q", want)
		}
	}
	starter := estimateDoc(t, "output-examples/claude-artifact.md")
	for _, want := range []string{"Claude", "artifact", "private", "Sharing", "hidden comment lines"} {
		if !strings.Contains(starter, want) {
			t.Errorf("the starter lacks %q", want)
		}
	}
}

// S-0071 R22: vN-final.md stays the default, and the four files name export
// for a printable page or a PDF that no document tool can make.
func TestEstimatesRoomNamesExport(t *testing.T) {
	for rel, wants := range map[string][]string{
		"output.md":             {"document tool", "headers and footers turned off"},
		"personas/estimator.md": {"document tool", "headers and footers turned off"},
		"context.md": {"document tool", "[--out <path>]", "vN-final.html",
			"italics, nested lists, code or images", "page someone has edited"},
		"output-examples/claude-artifact.md": {"can't publish artifacts", "headers and footers turned off"},
	} {
		text := estimateDoc(t, rel)
		for _, want := range append(wants, "daiku estimate export <id>", "printable page", "PDF") {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", rel, want)
			}
		}
	}
	output := estimateDoc(t, "output.md")
	md, export := strings.Index(output, "vN-final.md"), strings.Index(output, "daiku estimate export")
	if md < 0 || export < md {
		t.Error("output.md doesn't put vN-final.md before export")
	}
}

// S-0071 D23: the persona exports before give, and checks the page.
func TestEstimatorExportsBeforeGive(t *testing.T) {
	steps := estimatorSteps(t)
	export := stepWith(t, steps, "daiku estimate export <id>")
	if give := stepWith(t, steps, "daiku estimate give <id>"); export >= give {
		t.Errorf("export is in step %d, give in step %d", export+1, give+1)
	}
	check := strings.Join(strings.Fields(steps[stepWith(t, steps, "against `vN.md`")]), " ")
	for _, want := range []string{"page from `export`", "export again"} {
		if !strings.Contains(check, want) {
			t.Errorf("the check step lacks %q", want)
		}
	}
}

// S-0070 R34: third-party tool names appear only in output-examples/.
func TestEstimatesRoomNamesToolsOnlyInExamples(t *testing.T) {
	files := map[string]string{}
	err := fs.WalkDir(scaffold.EstimatesFS, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(rel, "output-examples/") {
			return err
		}
		data, err := fs.ReadFile(scaffold.EstimatesFS, rel)
		files[rel] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	section, err := fs.ReadFile(scaffold.AgentsFS, "estimates.md")
	if err != nil {
		t.Fatal(err)
	}
	files["agents/estimates.md"] = string(section)
	for rel, text := range files {
		for _, tool := range []string{"obsidian", "notion", "confluence", "chatgpt", "claude", "gemini", "copilot", "slack", "github", "google", "miro", "figma", "jira"} {
			if strings.Contains(strings.ToLower(text), tool) {
				t.Errorf("%s names %q", rel, tool)
			}
		}
	}
}

// S-0070: the routing row names the persona and what it reads.
func TestEstimatesRoutingNamesTheEstimator(t *testing.T) {
	text := scaffoldText(t, "AGENTS.md")
	want := "| Make a first estimate | `estimates/` | estimator | `standard` | `estimates/context.md`, `estimates/output.md`,"
	if !strings.Contains(text, want) {
		t.Errorf("AGENTS.md lacks %q", want)
	}
}

// S-0072 R31: refining has its own row, which reads the plan's tickets.
func TestEstimatesRoutingRefines(t *testing.T) {
	text := scaffoldText(t, "AGENTS.md")
	for _, want := range []string{
		"| Refine an estimate from a plan | `estimates/` | estimator | `standard` | `estimates/context.md`, `estimates/output.md`, `estimates/<n>-<slug>/*`, `plan/specs/<n>-<slug>/tickets/*`, `references/index.md` | the repos |",
		"`daiku estimate revise <id> --reason <r>`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
}

// S-0072 AC26: update on a workspace from before refining keeps an edited room
// file and adds the refined template.
func TestUpdateAddsTheRefinedTemplate(t *testing.T) {
	dir := scaffoldWorkspace(t)
	if _, err := EnsureRoom(dir, EstimatesRoom); err != nil {
		t.Fatal(err)
	}
	const rel = "estimates/templates/refined.md"
	refined := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.Remove(refined); err != nil {
		t.Fatal(err)
	}
	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	delete(m.Files, rel)
	if err := WriteManifest(dir, m); err != nil {
		t.Fatal(err)
	}
	persona := filepath.Join(dir, "estimates", "personas", "estimator.md")
	if err := os.WriteFile(persona, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Update(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !exists(refined) {
		t.Error("update didn't add the refined template")
	}
	if got, _ := os.ReadFile(persona); string(got) != "mine\n" || !slices.Contains(rep.Skipped, "estimates/personas/estimator.md") {
		t.Errorf("estimator.md = %q, report = %+v", got, rep)
	}
}

// S-0070 N2, AC10: update keeps an edited output.md.
func TestUpdateKeepsAnEditedOutputFile(t *testing.T) {
	dir := scaffoldWorkspace(t)
	if _, err := EnsureRoom(dir, EstimatesRoom); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "estimates", "output.md")
	if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Update(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "mine\n" || !slices.Contains(rep.Skipped, "estimates/output.md") {
		t.Errorf("output.md = %q, report = %+v", got, rep)
	}
}

// S-0073 R37: comparing has its own routing row, which reads no plan's tickets.
func TestEstimatesRoutingCompares(t *testing.T) {
	text := scaffoldText(t, "AGENTS.md")
	for _, want := range []string{
		"| Compare an estimate with what happened | `estimates/` | estimator | `standard` | `estimates/context.md`, `estimates/<n>-<slug>/*`, `references/index.md` | `plan/specs/*`, the repos |",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
}
