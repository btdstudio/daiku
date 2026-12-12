//! The usage table: the one source of `daiku help`, every `help <command> [<verb>]`
//! page and every usage line (R3, D10). Ported from Go's `internal/cli/usage.go`;
//! the table's text is copied from it.

use std::io::Write;

/// One command or verb.
pub struct Command {
    /// `["adr", "new"]`; a shorter shared prefix is a group.
    pub path: &'static [&'static str],
    /// Every flag the command's parser accepts.
    pub synopsis: &'static str,
    pub summary: &'static str,
    /// Extra `--help` lines, such as what a flag means.
    pub notes: &'static str,
}

pub const COMMANDS: &[Command] = &[
    Command {
        path: &["init"],
        synopsis: "daiku init [dir] [--no-git] [--force]",
        summary: "scaffold the planning ICM structure",
        notes: "  --no-git   a local workspace (vcs: none)\n  --force    overwrite files that already exist\n\nWrites the root only; a room's folders appear the first time it's used.\n",
    },
    Command {
        path: &["update"],
        synopsis: "daiku update",
        summary: "refresh managed files to the installed version",
        notes: "Merges AGENTS.md: daiku's sections are refreshed; Tech stack & standards,\nModel routing and your own sections are kept.\n",
    },
    Command {
        path: &["status"],
        synopsis: "daiku status [<plan-change>]",
        summary: "show the active change and the board, or a plan's tickets",
        notes: "Without <plan-change>: the active change, then every open change by room and\nrepo, and which build holds each repo. With one: the plan's tickets and how far\neach one's build has got.\n",
    },
    Command {
        path: &["artifacts"],
        synopsis: "daiku artifacts <change>",
        summary: "list a change's files by phase, then its other files",
        notes: "",
    },
    Command {
        path: &["read"],
        synopsis: "daiku read [--change <change> | --ticket] <path>",
        summary: "print a workspace file, a change's file or a ticket, capped at 1 MiB",
        notes: "  --change   read a file of <change>; <path> is the path `daiku artifacts` shows\n  --ticket   read a ticket; <path> is the path `daiku tickets list` shows\n",
    },
    Command {
        path: &["next"],
        synopsis: "daiku next",
        summary: "list what is waiting on you: gates to approve, phases to start, tickets ready to build",
        notes: "",
    },
    Command {
        path: &["watch"],
        synopsis: "daiku watch --json",
        summary: "stream workspace changes as JSON lines until stdin closes",
        notes: "  --json     required: watch writes JSON lines only\n  --escape   show control characters in every string as visible escapes\n\nIt stops when stdin reaches end of file.\n",
    },
    Command {
        path: &["settings"],
        synopsis: "daiku settings",
        summary: "show effective settings",
        notes: "",
    },
    Command {
        path: &["switch"],
        synopsis: "daiku switch [--all] [<change>]",
        summary: "list changes, or switch the active one",
        notes: "  --all      include closed changes in the list\n",
    },
    Command {
        path: &["source", "new"],
        synopsis: "daiku source new --title <t> [--repo <path>] [--rev <r>] [--body <b>]",
        summary: "add an intake source to plan/00_intake/",
        notes: "",
    },
    Command {
        path: &["source", "list"],
        synopsis: "daiku source list",
        summary: "list intake sources (the default verb)",
        notes: "",
    },
    Command {
        path: &["source", "show"],
        synopsis: "daiku source show <id>",
        summary: "show an intake source",
        notes: "",
    },
    Command {
        path: &["adr", "new"],
        synopsis: "daiku adr new --title <t> [--deciders <d>] [--context <c>] [--decision <d>] [--consequences <c>] [--file <path>]",
        summary: "create an ADR in plan/04_architecture/adr/",
        notes: "  --file     read the ADR body from a file\n",
    },
    Command {
        path: &["adr", "list"],
        synopsis: "daiku adr list",
        summary: "list ADRs (the default verb)",
        notes: "",
    },
    Command {
        path: &["adr", "show"],
        synopsis: "daiku adr show <number>",
        summary: "show an ADR",
        notes: "",
    },
    Command {
        path: &["build", "new"],
        synopsis: "daiku build new <ticket-id>",
        summary: "build a ticket in its repo; creates build/ the first time",
        notes: "Named by the ticket id, in its repo. The ticket is read in place:\nplan/specs/<n>-<slug>/tickets/ for a ready or published planned ticket, else\nbuild/tickets/.\n",
    },
    Command {
        path: &["change", "new"],
        synopsis: "daiku change new <title> [--repo <name|path>]... [--rev <r>] [--body <b>]",
        summary: "create a plan change + intake + switch",
        notes: "Creates plan/ the first time.\n",
    },
    Command {
        path: &["change", "close"],
        synopsis: "daiku change close <change> --reason <r>",
        summary: "close a change",
        notes: "",
    },
    Command {
        path: &["gate"],
        synopsis: "daiku gate <phase> <status> [--reason <r>] [--force]",
        summary: "advance the active change's gate",
        notes: "Earlier phases must be approved, skipped or complete.\n\n  --reason   why; required for skipped\n  --force    override the order check (logged); only when a human says so\n",
    },
    Command {
        path: &["reopen"],
        synopsis: "daiku reopen <phase> --reason <r> [--force]",
        summary: "move back to a phase, clearing later approvals",
        notes: "Clears the approvals after that phase.\n\n  --force    for a build, override the repo lock\n",
    },
    Command {
        path: &["tickets", "new"],
        synopsis: "daiku tickets new <type> <title> [--parent <id>] [--repo <name>] [--depends <id,id>] [--requirements <id,id>] [--inbox]",
        summary: "create a ticket in the active plan change, or with --inbox (or no open plan change) an N- task in build/tickets/",
        notes: "  --requirements   the spec's requirement ids the ticket cites\n",
    },
    Command {
        path: &["tickets", "pull"],
        synopsis: "daiku tickets pull <file>",
        summary: "record a ticket fetched from a PM tool as X-<pm-id> in build/tickets/",
        notes: "<file> is a ticket fetched through sync.md. Pulling the same item again\nreplaces it.\n",
    },
    Command {
        path: &["tickets", "check"],
        synopsis: "daiku tickets check",
        summary: "validate every ticket",
        notes: "Checks schema, parents, cycles, repos, readiness and drift. Errors (✗) exit 1;\nwarnings (!) don't.\n",
    },
    Command {
        path: &["tickets", "status"],
        synopsis: "daiku tickets status",
        summary: "list tickets by draft, ready, published and drifted",
        notes: "",
    },
    Command {
        path: &["tickets", "list"],
        synopsis: "daiku tickets list",
        summary: "list every ticket with its fields, from every plan and the inbox",
        notes: "",
    },
    Command {
        path: &["tickets", "order"],
        synopsis: "daiku tickets order",
        summary: "list tickets in publish order",
        notes: "",
    },
    Command {
        path: &["tickets", "ready"],
        synopsis: "daiku tickets ready <id>... | --all [--force]",
        summary: "ready draft tickets once breakdown is approved",
        notes: "All or none: if one id can't be readied, none is.\n",
    },
    Command {
        path: &["tickets", "mark-published"],
        synopsis: "daiku tickets mark-published <id> --external <tool>=<item-id> [--force]",
        summary: "record a PM tool's id and freeze the ticket",
        notes: "Needs publish in progress, a valid ready mark and published predecessors.\n\n  --force    overrides only the publish check\n",
    },
    Command {
        path: &["tickets", "unfreeze"],
        synopsis: "daiku tickets unfreeze <id> --reason <r>",
        summary: "clear a ticket's freeze",
        notes: "The next sync updates it.\n",
    },
    Command {
        path: &["overview"],
        synopsis: "daiku overview [<change>] [--check] [--stdout]",
        summary: "write or check the change's README overview",
        notes: "Writes plan/specs/<change>/README.md. The narrative region is yours; the\ngenerated region is rewritten.\n\n  --check    exit 1 if it's out of date\n  --stdout   print instead of writing\n",
    },
    Command {
        path: &["idea", "new"],
        synopsis: "daiku idea new <title>",
        summary: "create an idea in ideas/, from the summary template",
        notes: "",
    },
    Command {
        path: &["idea", "list"],
        synopsis: "daiku idea list",
        summary: "list ideas with their status",
        notes: "A parked or dropped idea shows its reason.\n",
    },
    Command {
        path: &["idea", "show"],
        synopsis: "daiku idea show <id>",
        summary: "print an idea's summary and status",
        notes: "",
    },
    Command {
        path: &["idea", "park"],
        synopsis: "daiku idea park <id> --reason <r>",
        summary: "set an open idea aside, with a reason",
        notes: "",
    },
    Command {
        path: &["idea", "drop"],
        synopsis: "daiku idea drop <id> --reason <r>",
        summary: "drop an open idea, with a reason (the folder stays)",
        notes: "",
    },
    Command {
        path: &["idea", "reopen"],
        synopsis: "daiku idea reopen <id> --reason <r>",
        summary: "reopen a parked or dropped idea, with a reason",
        notes: "",
    },
    Command {
        path: &["idea", "promote"],
        synopsis: "daiku idea promote <id> --title <t> [--repo <name|path>]... [--rev <r>]",
        summary: "start a plan change from an idea",
        notes: "Its intake is the idea's summary. An idea can be promoted more than once.\n",
    },
    Command {
        path: &["references", "check"],
        synopsis: "daiku references check",
        summary: "warn about unindexed files and bad index entries",
        notes: "Warns about files in references/ that index.md doesn't list, and entries that\nlack a file or a field.\n",
    },
    Command {
        path: &["repo", "add"],
        synopsis: "daiku repo add <name> <remote> [--path <p>] [--branch <b>]",
        summary: "register a repo",
        notes: "",
    },
    Command {
        path: &["repo", "list"],
        synopsis: "daiku repo list",
        summary: "list repos and their local paths",
        notes: "",
    },
    Command {
        path: &["repo", "path"],
        synopsis: "daiku repo path <name> <path>",
        summary: "set a repo's local path",
        notes: "",
    },
    Command {
        path: &["repo", "doctor"],
        synopsis: "daiku repo doctor [--clone] [--into <dir>]",
        summary: "check repos; --clone fetches missing ones",
        notes: "",
    },
    Command {
        path: &["repo", "archive"],
        synopsis: "daiku repo archive <name> [--reason <r>]",
        summary: "mark a repo archived: no clones, no new builds",
        notes: "Kept for its history.\n",
    },
    Command {
        path: &["repo", "unarchive"],
        synopsis: "daiku repo unarchive <name>",
        summary: "make an archived repo live again",
        notes: "",
    },
    Command {
        path: &["env"],
        synopsis: "daiku env",
        summary: "print harness flags for the active change's repos",
        notes: "Prints --add-dir <path> for each repo, for the harness.\n",
    },
    Command {
        path: &["commit"],
        synopsis: "daiku commit [git commit args]",
        summary: "commit what's staged in the active build's repo",
        notes: "Work in reviewed micro-commits: propose the groups, stage one, commit it with a\nconventional message, repeat.\n",
    },
    Command {
        path: &["pr"],
        synopsis: "daiku pr [--template | --body-file <path>] [title]",
        summary: "open a pull request from the active build's repo, linking its ticket",
        notes: "  --template   print the pull request template, with the links in place, and open nothing\n  --body-file  use the text in <path> as the body; the links block is refreshed or added\n\nThe body starts from the first template found: the repo's pull_request_template.md\n(.github/, the repo root, then docs/), the workspace's\nbuild/05_ship/templates/pull-request.md, then daiku's built-in copy.\n\nThe body links the ticket, its external ids, its plan folder, spec and ADRs.\ndaiku warns when the branch lacks the ticket id. Fill in --template's output,\nthen pass it back with --body-file.\n",
    },
    Command {
        path: &["check"],
        synopsis: "daiku check",
        summary: "validate the embedded scaffold",
        notes: "",
    },
    Command {
        path: &["version"],
        synopsis: "daiku version",
        summary: "print the version",
        notes: "",
    },
    Command {
        path: &["help"],
        synopsis: "daiku help [<command> [<verb>]]",
        summary: "this help, or one command's",
        notes: "",
    },
];

/// Where summaries start in a listing.
const SUMMARY_COLUMN: usize = 43;

impl Command {
    /// The command's lines in a listing. Widths count bytes, as Go's `len` does.
    fn listing(&self) -> String {
        let line = format!("  {}", self.synopsis);
        if line.len() < SUMMARY_COLUMN {
            return format!(
                "{line}{}{}\n",
                " ".repeat(SUMMARY_COLUMN - line.len()),
                self.summary
            );
        }
        format!("{line}\n{}{}\n", " ".repeat(SUMMARY_COLUMN), self.summary)
    }

    fn is(&self, path: &[&str]) -> bool {
        self.path == path
    }
}

/// The paragraph that ends `daiku help`. The commands it lists are the ones
/// `json::run` handles; keep them in step.
const CLOSING: &str = "\n\
daiku <command> [<verb>] --help (or -h) prints one command's page, with its\n\
notes. Read commands accept --json and print JSON instead of text: version,\n\
settings, artifacts, next, status, env, repo list, tickets check, status, list\n\
and order, read, references check, source and adr list and show, and idea list\n\
and show. switch takes it with --all, and pr with --template. watch takes only\n\
--json. --escape with --json shows control characters in every string as\n\
visible escapes.\n";

/// The full usage, as `daiku help` prints it.
pub fn usage() -> String {
    let mut out = String::from("daiku (folder-driven planning workspace)\n\nUsage:\n");
    for c in COMMANDS {
        out.push_str(&c.listing());
    }
    out.push_str(CLOSING);
    out
}

/// The commands whose path starts with `prefix`.
pub fn group(prefix: &[&str]) -> Vec<&'static Command> {
    COMMANDS
        .iter()
        .filter(|c| c.path.len() >= prefix.len() && c.path[..prefix.len()] == *prefix)
        .collect()
}

/// `usage: <synopsis>` for one command, or `usage:` and a listing for a group.
pub fn usage_text(path: &[&str]) -> String {
    let cmds = group(path);
    if cmds.len() == 1 && cmds[0].is(path) {
        return format!("usage: {}\n", cmds[0].synopsis);
    }
    let mut out = String::from("usage:\n");
    for c in cmds {
        out.push_str(&c.listing());
    }
    out
}

/// [`usage_text`] without its final newline. Argument errors print it; the parsers
/// that need it are ported from S-0004 on.
#[allow(dead_code)]
pub fn usage_line(path: &[&str]) -> String {
    usage_text(path).trim_end_matches('\n').to_string()
}

/// A command's `--help` page: its usage, then its summary and notes.
pub fn help_text(path: &[&str]) -> String {
    let mut text = usage_text(path);
    let cmds = group(path);
    if cmds.len() == 1 && cmds[0].is(path) {
        text.push_str(&format!("\n{}\n", cmds[0].summary));
        if !cmds[0].notes.is_empty() {
            text.push_str(&format!("\n{}", cmds[0].notes));
        }
    }
    text
}

/// Go's `cli.Help`: answers `--help`, `-h` (anywhere before `--`) or `help` as the
/// first word, printing to `stdout` (or the unknown-command error to `stderr`).
/// `None` when `args` isn't a help request, or is `daiku bogus --help`, which
/// dispatch then reports as an unknown command.
pub fn help(args: &[String], stdout: &mut impl Write, stderr: &mut impl Write) -> Option<u8> {
    let mut asked = false;
    let mut words: Vec<&str> = Vec::new();
    for (i, a) in args.iter().enumerate() {
        if a == "--" {
            break;
        }
        if a == "--help" || a == "-h" || (i == 0 && a == "help") {
            asked = true;
            continue;
        }
        words.push(a);
    }
    if !asked {
        return None;
    }
    let mut path: Vec<&str> = Vec::new();
    for w in &words {
        let mut next = path.clone();
        next.push(w);
        if w.starts_with('-') || group(&next).is_empty() {
            break;
        }
        path = next;
    }
    if path.is_empty() || path == ["help"] {
        if path.is_empty() && !words.is_empty() && !words[0].starts_with('-') {
            if args[0] == words[0] {
                return None; // `daiku bogus --help`: dispatch reports it
            }
            let _ = write!(
                stderr,
                "daiku: unknown command {}\n{}",
                daiku_core::gofmt::quote(words[0]),
                usage()
            );
            return Some(1);
        }
        let _ = stdout.write_all(usage().as_bytes());
        return Some(0);
    }
    let _ = stdout.write_all(help_text(&path).as_bytes());
    Some(0)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn listing_matches_usage_txt() {
        let usage_txt = include_str!("../../../fixtures/usage.txt");
        assert_eq!(usage(), usage_txt);
    }

    #[test]
    fn listing_aligns() {
        let pad = " ".repeat(SUMMARY_COLUMN);
        for c in COMMANDS {
            let listing = c.listing();
            let lines: Vec<&str> = listing.lines().collect();
            let head = format!("  {}", c.synopsis);
            match lines.as_slice() {
                [one] => {
                    assert_eq!(&one[..SUMMARY_COLUMN].trim_end(), &head, "{:?}", c.path);
                    assert_eq!(&one[SUMMARY_COLUMN..], c.summary, "{:?}", c.path);
                }
                [first, second] => {
                    assert_eq!(*first, head, "{:?}", c.path);
                    assert_eq!(*second, format!("{pad}{}", c.summary), "{:?}", c.path);
                }
                _ => panic!("{:?}: unexpected listing {listing:?}", c.path),
            }
        }
    }

    /// Detail the AGENTS.md command tables used to carry (N-0027): each page must
    /// still say it.
    #[test]
    fn help_covers_the_removed_rows() {
        let rows: &[(&[&str], &[&str])] = &[
            (&["init"], &["Writes the root only"]),
            (
                &["update"],
                &[
                    "to the installed version",
                    "Merges AGENTS.md",
                    "Tech stack & standards,\nModel routing and your own sections are kept",
                ],
            ),
            (
                &["status"],
                &[
                    "every open change by room and\nrepo",
                    "the plan's tickets and how far\neach one's build has got",
                ],
            ),
            (
                &["gate"],
                &[
                    "Earlier phases must be approved, skipped or complete.",
                    "required for skipped",
                    "override the order check (logged)",
                    "only when a human says so",
                ],
            ),
            (
                &["reopen"],
                &[
                    "Clears the approvals after that phase.",
                    "for a build, override the repo lock",
                ],
            ),
            (
                &["idea", "list"],
                &["A parked or dropped idea shows its reason."],
            ),
            (
                &["idea", "promote"],
                &[
                    "start a plan change",
                    "Its intake is the idea's summary.",
                    "An idea can be promoted more than once.",
                ],
            ),
            (
                &["references", "check"],
                &["unindexed files", "entries that\nlack a file or a field"],
            ),
            (&["repo", "archive"], &["Kept for its history"]),
            (&["env"], &["--add-dir <path> for each repo"]),
            (
                &["change", "new"],
                &["create a plan change", "Creates plan/ the first time."],
            ),
            (&["tickets", "new"], &["the spec's requirement ids"]),
            (
                &["tickets", "check"],
                &[
                    "schema, parents, cycles, repos, readiness and drift",
                    "Errors (\u{2717}) exit 1;\nwarnings (!) don't.",
                ],
            ),
            (&["tickets", "ready"], &["All or none"]),
            (
                &["tickets", "mark-published"],
                &[
                    "Needs publish in progress, a valid ready mark and published predecessors.",
                    "overrides only the publish check",
                ],
            ),
            (&["tickets", "unfreeze"], &["The next sync updates it."]),
            (
                &["overview"],
                &[
                    "plan/specs/<change>/README.md",
                    "The narrative region is yours; the\ngenerated region is rewritten.",
                    "exit 1 if it's out of date",
                    "print instead of writing",
                ],
            ),
            (
                &["build", "new"],
                &[
                    "Named by the ticket id",
                    "The ticket is read in place",
                    "plan/specs/<n>-<slug>/tickets/",
                    "build/tickets/",
                ],
            ),
            (
                &["tickets", "pull"],
                &[
                    "through sync.md",
                    "Pulling the same item again\nreplaces it.",
                ],
            ),
            (
                &["commit"],
                &["Work in reviewed micro-commits", "conventional message"],
            ),
            (
                &["pr"],
                &[
                    "links the ticket, its external ids, its plan folder, spec and ADRs",
                    "warns when the branch lacks the ticket id",
                    "Fill in --template's output,\nthen pass it back with --body-file.",
                ],
            ),
        ];
        assert!(usage().contains("--help (or -h)"));
        for (path, phrases) in rows {
            let page = help_text(path);
            for phrase in *phrases {
                assert!(
                    page.contains(phrase),
                    "`daiku {} --help` lacks {phrase:?}:\n{page}",
                    path.join(" ")
                );
            }
        }
    }

    fn run(args: &[&str]) -> (Option<u8>, String, String) {
        let args: Vec<String> = args.iter().map(|s| s.to_string()).collect();
        let (mut out, mut err) = (Vec::new(), Vec::new());
        let code = help(&args, &mut out, &mut err);
        (
            code,
            String::from_utf8(out).unwrap(),
            String::from_utf8(err).unwrap(),
        )
    }

    #[test]
    fn help_pages() {
        assert_eq!(run(&["status"]).0, None);
        assert_eq!(run(&["help"]).1, usage());
        assert_eq!(
            run(&["gate", "--help"]).1,
            "usage: daiku gate <phase> <status> [--reason <r>] [--force]\n\nadvance the active change's gate\n\nEarlier phases must be approved, skipped or complete.\n\n  --reason   why; required for skipped\n  --force    override the order check (logged); only when a human says so\n"
        );
        assert!(
            run(&["help", "tickets"])
                .1
                .starts_with("usage:\n  daiku tickets new")
        );
        assert!(
            run(&["help", "repo"])
                .1
                .starts_with("usage:\n  daiku repo add")
        );
        assert!(
            run(&["help", "repo", "add"])
                .1
                .starts_with("usage: daiku repo add")
        );
        assert_eq!(run(&["bogus", "--help"]).0, None);
        let (code, out, err) = run(&["help", "bogus"]);
        assert_eq!((code, out.as_str()), (Some(1), ""));
        assert!(err.starts_with(
            "daiku: unknown command \"bogus\"\ndaiku (folder-driven planning workspace)"
        ));
        assert_eq!(run(&["--", "--help"]).0, None);
        assert_eq!(
            run(&["tickets", "ready", "S-1", "-h"]).1,
            help_text(&["tickets", "ready"])
        );
    }

    #[test]
    fn json_note() {
        let page = usage();
        assert!(page.ends_with(CLOSING));
        for name in [
            "version",
            "settings",
            "artifacts",
            "next",
            "status",
            "env",
            "repo list",
            "tickets check",
            "list",
            "order",
            "references check",
            "source",
            "adr",
            "idea",
            "switch",
            "--all",
            "pr",
            "--template",
        ] {
            assert!(page.contains(name), "help page lacks {name}");
        }
        assert!(!help_text(&["tickets", "list"]).contains("--json"));
    }

    #[test]
    fn no_em_dash_in_help() {
        assert!(!usage().contains('\u{2014}'));
        for c in COMMANDS {
            assert!(!help_text(c.path).contains('\u{2014}'), "{:?}", c.path);
        }
    }

    #[test]
    fn usage_lines() {
        assert_eq!(
            usage_line(&["idea", "new"]),
            "usage: daiku idea new <title>"
        );
        assert!(usage_text(&["idea"]).starts_with("usage:\n  daiku idea new <title>"));
    }
}
