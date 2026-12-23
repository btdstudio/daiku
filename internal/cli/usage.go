package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// command is one daiku command's usage. Its synopsis is the one source of the
// command's flags: --help, `daiku help` and the usage errors all come from it.
// The text is Rust's usage table, copied.
type command struct {
	path     []string // {"adr", "new"}; a shorter shared prefix is a group
	synopsis string   // every flag the command's parser accepts
	summary  string
	notes    string // extra --help lines, such as what a flag means
}

var commands = []command{
	{path: []string{"init"}, synopsis: "daiku init [dir] [--no-git] [--force]", summary: "scaffold the planning ICM structure",
		notes: "  --no-git   a local workspace (vcs: none)\n  --force    overwrite files that already exist\n\nWrites the root only; a room's folders appear the first time it's used.\n"},
	{path: []string{"update"}, synopsis: "daiku update", summary: "refresh managed files to the installed version",
		notes: "Merges AGENTS.md: daiku's sections are refreshed; Tech stack & standards,\nModel routing and your own sections are kept.\n"},
	{path: []string{"status"}, synopsis: "daiku status [<plan-change>]", summary: "show the active change and the board, or a plan's tickets",
		notes: "Without <plan-change>: the active change, then every open change by room and\nrepo, and which build holds each repo. With one: the plan's tickets and how far\neach one's build has got.\n"},
	{path: []string{"artifacts"}, synopsis: "daiku artifacts <change>", summary: "list a change's files by phase, then its other files"},
	{path: []string{"read"}, synopsis: "daiku read [--change <change> | --ticket] <path>", summary: "print a workspace file, a change's file or a ticket, capped at 1 MiB",
		notes: "  --change   read a file of <change>; <path> is the path `daiku artifacts` shows\n  --ticket   read a ticket; <path> is the path `daiku tickets list` shows\n"},
	{path: []string{"next"}, synopsis: "daiku next", summary: "list what is waiting on you: gates to approve, phases to start, tickets ready to build"},
	{path: []string{"watch"}, synopsis: "daiku watch --json", summary: "stream workspace changes as JSON lines until stdin closes",
		notes: "  --json     required: watch writes JSON lines only\n  --escape   show control characters in every string as visible escapes\n\nIt stops when stdin reaches end of file.\n"},
	{path: []string{"view"}, synopsis: "daiku view --json", summary: "the Build and Plan views as JSON: placement, marks and the nudge",
		notes: "  --json     required: view writes JSON only\n  --escape   show control characters in every string as visible escapes\n\nIt reads the workspace and writes nothing.\n"},
	{path: []string{"tui"}, synopsis: "daiku tui [args]", summary: "start the terminal viewer, daiku-tui, in this folder",
		notes: "Runs the daiku-tui beside daiku, else the one on PATH, with the same\narguments. `daiku tui --help` prints the viewer's own help.\n"},
	{path: []string{"settings"}, synopsis: "daiku settings", summary: "show effective settings"},
	{path: []string{"switch"}, synopsis: "daiku switch [--all] [<change>]", summary: "list changes, or switch the active one",
		notes: "  --all      include closed changes in the list\n"},
	{path: []string{"source", "new"}, synopsis: "daiku source new --title <t> [--repo <path>] [--rev <r>] [--body <b>]", summary: "add an intake source to plan/00_intake/"},
	{path: []string{"source", "list"}, synopsis: "daiku source list", summary: "list intake sources (the default verb)"},
	{path: []string{"source", "show"}, synopsis: "daiku source show <id>", summary: "show an intake source"},
	{path: []string{"adr", "new"}, synopsis: "daiku adr new --title <t> [--deciders <d>] [--context <c>] [--decision <d>] [--consequences <c>] [--file <path>]", summary: "create an ADR in plan/04_architecture/adr/",
		notes: "  --file     read the ADR body from a file\n"},
	{path: []string{"adr", "list"}, synopsis: "daiku adr list", summary: "list ADRs (the default verb)"},
	{path: []string{"adr", "show"}, synopsis: "daiku adr show <number>", summary: "show an ADR"},
	{path: []string{"build", "new"}, synopsis: "daiku build new <ticket-id> [--force]", summary: "build a ticket in its repo; creates build/ the first time",
		notes: "Named by the ticket id, in its repo. The ticket is read in place:\nplan/specs/<n>-<slug>/tickets/ for a ready or published planned ticket, else\nbuild/tickets/.\n\n  --force    build a closed or blocked ticket, or one from a closed plan (logged); only when a human says so\n"},
	{path: []string{"change", "new"}, synopsis: "daiku change new <title> [--repo <name|path>]... [--rev <r>] [--body <b>]", summary: "create a plan change + intake + switch",
		notes: "Creates plan/ the first time.\n"},
	{path: []string{"change", "close"}, synopsis: "daiku change close <change> --reason <r>", summary: "close a change"},
	{path: []string{"gate"}, synopsis: "daiku gate <phase> <status> [--reason <r>] [--force]", summary: "advance the active change's gate",
		notes: "Earlier phases must be approved, skipped or complete.\n\n  --reason   why; required for skipped\n  --force    override the order check (logged); only when a human says so\n"},
	{path: []string{"reopen"}, synopsis: "daiku reopen <phase> --reason <r> [--force]", summary: "move back to a phase, clearing later approvals",
		notes: "Clears the approvals after that phase.\n\n  --force    for a build, override the repo lock\n"},
	{path: []string{"tickets", "new"}, synopsis: "daiku tickets new <type> <title> [--parent <id>] [--repo <name>] [--depends <id,id>] [--requirements <id,id>] [--inbox]", summary: "create a ticket in the active plan change, or with --inbox (or no open plan change) an N- task in build/tickets/",
		notes: "  --requirements   the spec's requirement ids the ticket cites\n"},
	{path: []string{"tickets", "pull"}, synopsis: "daiku tickets pull <file>", summary: "record a ticket fetched from a PM tool as X-<pm-id> in build/tickets/",
		notes: "<file> is a ticket fetched through sync.md. Pulling the same item again\nreplaces it.\n"},
	{path: []string{"tickets", "check"}, synopsis: "daiku tickets check", summary: "validate every ticket",
		notes: "Checks schema, parents, cycles, repos, readiness and drift. Errors (✗) exit 1;\nwarnings (!) don't.\n"},
	{path: []string{"tickets", "status"}, synopsis: "daiku tickets status", summary: "list tickets by draft, ready, published and drifted"},
	{path: []string{"tickets", "list"}, synopsis: "daiku tickets list", summary: "list every ticket with its fields, from every plan and the inbox"},
	{path: []string{"tickets", "order"}, synopsis: "daiku tickets order", summary: "list tickets in publish order"},
	{path: []string{"tickets", "ready"}, synopsis: "daiku tickets ready <id>... | --all [--force]", summary: "ready draft tickets once breakdown is approved",
		notes: "All or none: if one id can't be readied, none is.\n"},
	{path: []string{"tickets", "mark-published"}, synopsis: "daiku tickets mark-published <id> --external <tool>=<item-id> [--force]", summary: "record a PM tool's id and freeze the ticket",
		notes: "Needs publish in progress, a valid ready mark and published predecessors.\n\n  --force    overrides only the publish check\n"},
	{path: []string{"tickets", "unfreeze"}, synopsis: "daiku tickets unfreeze <id> --reason <r>", summary: "clear a ticket's freeze",
		notes: "The next sync updates it.\n"},
	{path: []string{"overview"}, synopsis: "daiku overview [<change>] [--check] [--stdout]", summary: "write or check the change's README overview",
		notes: "Writes plan/specs/<change>/README.md. The narrative region is yours; the\ngenerated region is rewritten.\n\n  --check    exit 1 if it's out of date\n  --stdout   print instead of writing\n"},
	{path: []string{"idea", "new"}, synopsis: "daiku idea new <title>", summary: "create an idea in ideas/, from the summary template"},
	{path: []string{"idea", "list"}, synopsis: "daiku idea list", summary: "list ideas with their status",
		notes: "A parked or dropped idea shows its reason.\n"},
	{path: []string{"idea", "show"}, synopsis: "daiku idea show <id>", summary: "print an idea's summary and status"},
	{path: []string{"idea", "park"}, synopsis: "daiku idea park <id> --reason <r>", summary: "set an open idea aside, with a reason"},
	{path: []string{"idea", "drop"}, synopsis: "daiku idea drop <id> --reason <r>", summary: "drop an open idea, with a reason (the folder stays)"},
	{path: []string{"idea", "reopen"}, synopsis: "daiku idea reopen <id> --reason <r>", summary: "reopen a parked or dropped idea, with a reason"},
	{path: []string{"idea", "promote"}, synopsis: "daiku idea promote <id> --title <t> [--repo <name|path>]... [--rev <r>]", summary: "start a plan change from an idea",
		notes: "Its intake is the idea's summary. An idea can be promoted more than once.\n"},
	{path: []string{"estimate", "new"}, synopsis: "daiku estimate new <title> [--idea <id>]", summary: "create a first estimate in estimates/",
		notes: "Creates estimates/ the first time.\n\n  --idea     the idea the estimate is for\n"},
	{path: []string{"estimate", "set"}, synopsis: "daiku estimate set <id> [--repo <name> | --no-repo] [--pieces <n|low-high> | --days <n>] [--days-per-week <1-7>] [--start <YYYY-MM-DD> | --no-start] [--wait <name>=<days>]... [--no-wait] [--buffer <days>] [--range <low>/<likely>/<high> --reason <r>] [--piece <name>=<ticket>,<ticket>]...", summary: "answer an estimate's questions and calculate its range",
		notes: "Only the answers named change. --pieces uses a repo's past work, --days judgment.\nA version made from a plan takes its range from the tickets: give --days only\nwhen past work can't, and group the tickets with --piece.\n\n  --no-repo  no repo's past work applies\n  --wait     time spent waiting, in weekdays; replaces every wait\n  --buffer   spare days of your own\n  --range    your own range in days of work, with --reason\n  --piece    one group of the road map, in order; replaces every piece\n"},
	{path: []string{"estimate", "give"}, synopsis: "daiku estimate give <id>", summary: "lock an estimate once you hand it over",
		notes: "Refuses a document with a ticket id, the word daiku or an unfilled slot.\nA given version can't be changed; revise starts a new one.\n"},
	{path: []string{"estimate", "revise"}, synopsis: "daiku estimate revise <id> --reason <r> [--plan <change>]", summary: "start a new version of an estimate",
		notes: "No earlier version changes. Without --plan the estimate must have been given,\nand the new version is the same kind as the last one.\n\n  --reason   why there is a new version\n  --plan     take the range from this plan change's tickets; its breakdown\n             must be approved\n"},
	{path: []string{"estimate", "export"}, synopsis: "daiku estimate export <id> [--out <path>]", summary: "write an estimate as a page to print",
		notes: "Writes one HTML file, vN-final.html in the estimate's folder.\nTo save it as a PDF, open it in a browser, choose Print, then Save as PDF,\nwith \"Headers and footers\" turned off.\n\n  --out      write here instead: a .html or .htm file in a folder that exists\n\nOnly a page daiku wrote and nobody has changed is replaced.\n"},
	{path: []string{"estimate", "compare"}, synopsis: "daiku estimate compare <id> [--days <n>] [--plan <change>]", summary: "compare an estimate with what happened",
		notes: "Every ticket of the plan must have shipped. Run it again to add the days.\n\n  --days     roughly how many days of work it took\n  --plan     the plan change, when the estimate doesn't know it\n"},
	{path: []string{"estimate", "list"}, synopsis: "daiku estimate list", summary: "list estimates with their ranges"},
	{path: []string{"estimate", "show"}, synopsis: "daiku estimate show <id>", summary: "show an estimate's answers, range and wording"},
	{path: []string{"estimate", "history"}, synopsis: "daiku estimate history", summary: "list finished projects and each repo's past work"},
	{path: []string{"references", "check"}, synopsis: "daiku references check", summary: "warn about unindexed files and bad index entries",
		notes: "Warns about files in references/ that index.md doesn't list, and entries that\nlack a file or a field.\n"},
	{path: []string{"repo", "add"}, synopsis: "daiku repo add <name> <remote> [--path <p>] [--branch <b>]", summary: "register a repo"},
	{path: []string{"repo", "list"}, synopsis: "daiku repo list", summary: "list repos and their local paths"},
	{path: []string{"repo", "path"}, synopsis: "daiku repo path <name> <path>", summary: "set a repo's local path"},
	{path: []string{"repo", "doctor"}, synopsis: "daiku repo doctor [--clone] [--into <dir>]", summary: "check repos; --clone fetches missing ones"},
	{path: []string{"repo", "archive"}, synopsis: "daiku repo archive <name> [--reason <r>]", summary: "mark a repo archived: no clones, no new builds",
		notes: "Kept for its history.\n"},
	{path: []string{"repo", "unarchive"}, synopsis: "daiku repo unarchive <name>", summary: "make an archived repo live again"},
	{path: []string{"env"}, synopsis: "daiku env", summary: "print harness flags for the active change's repos",
		notes: "Prints --add-dir <path> for each repo, for the harness.\n"},
	{path: []string{"commit"}, synopsis: "daiku commit [git commit args]", summary: "commit what's staged in the active build's repo",
		notes: "Work in reviewed micro-commits: propose the groups, stage one, commit it with a\nconventional message, repeat.\n"},
	{path: []string{"pr"}, synopsis: "daiku pr [--template | --body-file <path>] [title]", summary: "open a pull request from the active build's repo, linking its ticket",
		notes: "  --template   print the pull request template, with the links in place, and open nothing\n  --body-file  use the text in <path> as the body; the links block is refreshed or added\n\nThe body starts from the first template found: the repo's pull_request_template.md\n(.github/, the repo root, then docs/), the workspace's\nbuild/05_ship/templates/pull-request.md, then daiku's built-in copy.\n\nThe body links the ticket, its external ids, its plan folder, spec and ADRs.\ndaiku warns when the branch lacks the ticket id. Fill in --template's output,\nthen pass it back with --body-file.\n"},
	{path: []string{"check"}, synopsis: "daiku check", summary: "validate the embedded scaffold"},
	{path: []string{"version"}, synopsis: "daiku version", summary: "print the version"},
	{path: []string{"help"}, synopsis: "daiku help [<command> [<verb>]]", summary: "this help, or one command's"},
}

// summaryColumn is where listings start a command's summary.
const summaryColumn = 43

// listing is c's lines in the two-column `daiku help` layout.
func (c command) listing() string {
	line := "  " + c.synopsis
	if len(line) < summaryColumn {
		return line + strings.Repeat(" ", summaryColumn-len(line)) + c.summary + "\n"
	}
	return line + "\n" + strings.Repeat(" ", summaryColumn) + c.summary + "\n"
}

// Synopses lists every command's synopsis in `daiku help` order.
func Synopses() []string {
	var out []string
	for _, c := range commands {
		out = append(out, c.synopsis)
	}
	return out
}

// closing ends `daiku help`. The commands it names are the ones that take
// --json; keep them in step.
const closing = "\n" +
	"daiku <command> [<verb>] --help (or -h) prints one command's page, with its\n" +
	"notes. Read commands accept --json and print JSON instead of text: version,\n" +
	"settings, artifacts, next, status, env, repo list, tickets check, status, list\n" +
	"and order, read, references check, source and adr list and show, idea list and\n" +
	"show, and estimate list, show and history. switch takes it with --all, and\n" +
	"pr with --template. watch and view are JSON only. --escape with --json shows\n" +
	"control characters in every string as visible escapes.\n"

// PrintUsage prints the daiku usage summary.
func PrintUsage(w io.Writer) {
	fmt.Fprint(w, "daiku (folder-driven planning workspace)\n\nUsage:\n")
	for _, c := range commands {
		fmt.Fprint(w, c.listing())
	}
	fmt.Fprint(w, closing)
}

// group returns the commands under prefix, in table order.
func group(prefix []string) []command {
	var out []command
	for _, c := range commands {
		if len(c.path) >= len(prefix) && slices.Equal(c.path[:len(prefix)], prefix) {
			out = append(out, c)
		}
	}
	return out
}

// usageText is the usage for a command or group path: "usage: <synopsis>" for
// one command, or "usage:" and each command's listing for a group.
func usageText(path ...string) string {
	cmds := group(path)
	if len(cmds) == 1 && slices.Equal(cmds[0].path, path) {
		return "usage: " + cmds[0].synopsis + "\n"
	}
	var b strings.Builder
	b.WriteString("usage:\n")
	for _, c := range cmds {
		b.WriteString(c.listing())
	}
	return b.String()
}

// usageLine is usageText without its trailing newline, for errors.
func usageLine(path ...string) string {
	return strings.TrimSuffix(usageText(path...), "\n")
}

// helpText is what --help prints for path: its usage, and for one command its
// summary and notes too.
func helpText(path []string) string {
	text := usageText(path...)
	cmds := group(path)
	if len(cmds) == 1 && slices.Equal(cmds[0].path, path) {
		text += "\n" + cmds[0].summary + "\n"
		if cmds[0].notes != "" {
			text += "\n" + cmds[0].notes
		}
	}
	return text
}

// Help handles a help request: --help or -h anywhere before a "--", or the
// help command. It prints the usage of the command named by the leading words
// to stdout and returns 0, and ok is false when args aren't a help request or
// name no known command. It reads and writes nothing else, so a command asked
// for help never runs.
func Help(args []string, stdout io.Writer) (code int, ok bool) {
	defer Flush()
	help := false
	var words []string
	for i, a := range args {
		if a == "--" {
			break
		}
		if a == "--help" || a == "-h" || (i == 0 && a == "help") {
			help = true
			continue
		}
		words = append(words, a)
	}
	if !help {
		return 0, false
	}
	var path []string
	for _, w := range words {
		if strings.HasPrefix(w, "-") || len(group(append(slices.Clone(path), w))) == 0 {
			break
		}
		path = append(path, w)
	}
	if len(path) == 0 || slices.Equal(path, []string{"help"}) {
		if len(path) == 0 && len(words) > 0 && !strings.HasPrefix(words[0], "-") {
			if args[0] == words[0] {
				return 0, false // `daiku bogus --help`: dispatch reports it
			}
			fmt.Fprintf(Stderr, "daiku: unknown command %q\n", words[0])
			PrintUsage(Stderr)
			return 1, true
		}
		PrintUsage(stdout)
		return 0, true
	}
	fmt.Fprint(stdout, helpText(path))
	return 0, true
}
