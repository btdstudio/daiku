# `--json` output

Every read command accepts `--json` and then writes one JSON document to stdout,
instead of its text. This is the interface for scripts, mods and the app. It is
versioned and stable within a version (ADR-0004, amended 2026-11-21).

```sh
daiku status --json
daiku tickets check --json | jq '.data.errors'
```

`daiku help` doesn't mention `--json`; this page is the reference.

## The envelope

On success, the exit code is 0 (see [Exit codes](#exit-codes) for the one
exception), and stdout is:

```json
{
  "schema": 1,
  "data": { },
  "warnings": []
}
```

- **`schema`** is the contract's version, now `1`. A change that breaks a script
  bumps it. Adding a member doesn't.
- **`data`** is the value the command reads, with the same content its text form
  shows. Its shape is per command (see the table below), and field names are
  camelCase.
- **`warnings`** is always present. It holds what the text form prints to stderr
  as `warning: <message>`, without the prefix, in the same order. It is usually
  empty. `status`, for example, warns when a repo source's explore phase is
  skipped.

On failure, the exit code is 1, and stdout is:

```json
{
  "schema": 1,
  "error": {
    "kind": "SourceNotFound",
    "message": "daiku: source 9 not found at plan/00_intake/9.md"
  }
}
```

- **`kind`** is a stable name for the error. It is either the name of a daiku error
  (each area names its own kinds in its `errs.New` calls under `internal/`, see `internal/core/errs/errs.go`), or **`Usage`**
  when the arguments were wrong: a missing or extra argument, an id that doesn't
  parse, or a group with no verb.
- **`message`** is exactly what the command prints to stderr without `--json`,
  minus the trailing newline. For `Usage`, that's the usage line or block.

With `--json`, nothing is written to stderr, and a read never changes the
workspace.

## Commands

The schema files are generated from the code, and a test keeps them current.
`Success_Read.json`, `WatchEvent.json`, `Success_View.json` and the `strip`
part of `ArtifactList.json` are written by hand, and the Go tests validate the
output against them.

| Command | `data` | Schema |
|---|---|---|
| `status` | the active change, and the open plans and builds | [`Success_Status.json`](json-schema/Success_Status.json) |
| `status <plan-change>` | the plan and its tickets' builds | [`Success_PlanStatus.json`](json-schema/Success_PlanStatus.json) |
| `switch`, `switch --all` | the changes listed: open ones, or all with `--all` | [`Success_KnownList.json`](json-schema/Success_KnownList.json) |
| `settings` | `global`, `project`, `effective` and `vcs` (see [Settings](#settings)) | [`Success_Loaded.json`](json-schema/Success_Loaded.json) |
| `source list` (or `source`) | the intake sources | [`Success_SourceList.json`](json-schema/Success_SourceList.json) |
| `source show <id>` | one source | [`Success_Source.json`](json-schema/Success_Source.json) |
| `adr list` (or `adr`) | the ADRs, with each file's text in `raw` | [`Success_AdrList.json`](json-schema/Success_AdrList.json) |
| `adr show <number>` | one ADR | [`Success_Adr.json`](json-schema/Success_Adr.json) |
| `idea list` | the ideas | [`Success_IdeaList.json`](json-schema/Success_IdeaList.json) |
| `idea show <id>` | `{"summary": <the summary file's text>}` | [`Success_IdeaSummary.json`](json-schema/Success_IdeaSummary.json) |
| `estimate list` | each estimate's id, title, status, range, basis and `compareState` | [`Success_EstimateList.json`](json-schema/Success_EstimateList.json) |
| `estimate show <id>` | one estimate: answers, ranges, wording, document path, plan, tickets, road map, version history and comparison (see [`estimate show`](#estimate-show)) | [`Success_Estimate.json`](json-schema/Success_Estimate.json) |
| `estimate history` | the finished projects, and each repo's past work | [`Success_EstimateHistory.json`](json-schema/Success_EstimateHistory.json) |
| `tickets check` | `errors`, `warnings` and `count` | [`Success_TicketsCheck.json`](json-schema/Success_TicketsCheck.json) |
| `tickets status` | the buckets, and the tickets that couldn't be read | [`Success_TicketsStatus.json`](json-schema/Success_TicketsStatus.json) |
| `tickets order` | the tickets in publish order | [`Success_TicketsOrder.json`](json-schema/Success_TicketsOrder.json) |
| `repo list` | the registered repos and their local paths | [`Success_RepoList.json`](json-schema/Success_RepoList.json) |
| `references check` | what the check found | [`Success_ReferenceCheck.json`](json-schema/Success_ReferenceCheck.json) |
| `env` | `{"flags": <the harness flags>}` | [`Success_EnvFlags.json`](json-schema/Success_EnvFlags.json) |
| `version` (or `--version`, `-v`) | `{"version": "v<version>"}` for a release, or `"dev"` for a build from source | [`Success_Version.json`](json-schema/Success_Version.json) |
| `read [--change <change> \| --ticket] <path>` | the file's text, a string (see [`daiku read`](#daiku-read)) | [`Success_Read.json`](json-schema/Success_Read.json) |
| `artifacts <change>` | the change's files by phase, and its `strip` (see [The strip](#the-strip)) | [`Success_ArtifactList.json`](json-schema/Success_ArtifactList.json) |
| `view` | the Build and Plan views and the nudge (see [`daiku view`](#daiku-view)) | [`Success_View.json`](json-schema/Success_View.json) |
| `watch` | none: a stream of lines (see [`daiku watch`](#daiku-watch)) | [`WatchEvent.json`](json-schema/WatchEvent.json) |
| any failure | none | [`Failure.json`](json-schema/Failure.json) |

`--json` can go anywhere among the arguments. Text that isn't valid UTF-8 in your
files comes through as U+FFFD, since JSON strings can't hold raw bytes.

### `estimate show`

Most members describe the latest version. `plan`, `tickets` and `pieces` are for a
version made with `daiku estimate revise --plan`: otherwise `plan` is null and the
lists are empty. `versions` is there for every estimate. No list is ever null.

- `plan`: the plan change's name, or null.
- `tickets`: each with `id`, `repo` (null when it has none) and `path`, its file
  relative to the root.
- `pieces`: the road map in order, each with `name`, `tickets`, `weekdays`
  (`low` and `high`, from the start), `finish` (`low` and `high` dates, or null
  with no start date) and `words`, as the document says it.
- `versions`: every version, each with `version`, `created`, `reason` (or null)
  and `given` (a date, or null).

`correction` is null unless past comparisons scaled `range`. It has `direction`
(`"high"` when past estimates ran high, else `"low"`), `count` (how many were
used) and `likely`, the likely days of work before the correction. It is null for
a range you gave.

`compareState`, on each `estimate list` row too, is `"ready"` when `daiku estimate
compare <id>` would work now, `"compared"` once there is a comparison, and null
otherwise.

`comparison` is null until `daiku estimate compare` has run. It has `plan`,
`compared` (a date), `tickets` (how many were counted, or null), `days` (of work, or null), `activeDays` (or null),
`learnsFrom` (`"days"`, `"activeDays"`, or null when nothing is learned) and
`versions`, the compared ones. Each version has:

- `version`, `plan` (null for a first estimate), `given`, `basis` and `shipped`.
- `range`: its `low` and `high` length in weekdays.
- `from`, `to`, `weekdays` (the elapsed time) and `result` (`"inside"`,
  `"shorter"` or `"longer"`). All four are null when the time wasn't recorded.
- `scope`: null when no ticket list was recorded. Otherwise `added` and `removed`
  ticket ids, each empty when none were.
- `teaches`: whether later estimates learn from it.

### Which invocations are reads

- A read group named with no verb is a read: `tickets`, `idea`, `estimate`, `repo`
  and `references` with `--json` return a `Usage` error holding the group's usage
  block. `source` and `adr` with no verb list.
- On any other command, `--json` is an extra argument, and the output is text:
  - Commands that change files reject it as an unknown flag or a usage error, on
    stderr. `daiku tickets new … --json` writes nothing.
  - `switch <change> --json` switches, and ignores the extra argument.
  - An unknown verb, such as `tickets frob --json`, prints the group's usage on
    stderr.
- `--help` wins over `--json`: `daiku status --json --help` prints help as text.

## `--escape`

- A flag on any `--json` read form, anywhere among the arguments.
- Every string value and every object key in the output is shown as text, as the
  text form shows it (ADR-0008, Document mode). That includes `kind`, `message`
  and `warnings`.
- It escapes:
  - control characters, as `\x1b`, `\x7f` and so on (a tab, `\n` and a `\r`
    before `\n` are kept)
  - C1 controls, bidi overrides, U+200B and similar, as `\uNNNN`
  - U+2028 and U+2029, as that visible text, never a raw character
  - each byte of invalid UTF-8, as `\xNN`
- It leaves numbers, booleans, null and U+FFFD alone.
- The output stays valid JSON. Without `--escape` the output is unchanged.
- Without `--json`, `--escape` is an ordinary argument, as a stray `--json` is.

## `daiku read`

- `daiku read <path>`: the workspace file `<path>`, as given.
- `daiku read --change <change> <path>`: a file of the change.
- `daiku read --ticket <path>`: a ticket file.
- For `--change` and `--ticket`, `<path>` is the path as the page shows it
  (escaped). It is matched against a fresh `artifacts <change>` or tickets listing
  by comparing each raw path's escaped form. The one match is read by its raw path.
- A file is text when it is valid UTF-8 and at most 1,048,576 bytes. An empty file
  and a BOM are text. `data` is the text, `warnings` is empty.
- Without `--json`, the file is printed with controls shown as escapes, and a
  failure goes to stderr with exit 1.
- With `--json`, a failure is one envelope, exit 1, nothing on stderr:

| `kind` | When |
|---|---|
| `TooLarge` | Over the cap. `message` is `file too large to show (N.N MiB)`, and `error.bytes` is the size in bytes. The file is never read whole. |
| `NotText` | The bytes are not valid UTF-8. |
| `ReadOutside` | The path is absolute, or has a `.` or `..` part. Backslashes count as `/`. |
| `ReadThroughSymlink` | A component of the path is a symlink (or, on Windows, a junction). |
| `CannotRead` | Missing, unreadable, or not a regular file. |
| `NotAnArtifact`, `NotATicket` | No listed file shows as `<path>`. |
| `AmbiguousArtifact`, `AmbiguousTicket` | Two or more listed files show as `<path>`. |
| `Usage` | `--change` with `--ticket`, a missing path or an extra argument. |

An unknown change, or an unreadable state, is that command's own error.

## `daiku watch`

- `daiku watch --json` streams to stdout until stdin reaches EOF. `daiku watch`
  without `--json` is a `Usage` error.
- Each line is one compact object plus `\n`, written as soon as it is ready:
  `{"schema":1,"data":{"changed":[...],"reloadAll":false}}`. `changed` holds
  `Changed` values (see [`Changed.json`](json-schema/Changed.json)).
- The first line is `reloadAll: true` with an empty `changed`, written once the
  watches are registered.
- Events are debounced: 150 ms of quiet ends a batch, at most 1 s after its
  first event. A batch makes one line, with each distinct `Changed` once, in
  first-seen order. A batch that changes nothing the views show writes no line.
- `reloadAll: true` with an empty `changed` also means: events were lost, a
  watch failed or was lost, or a top-level folder (`plan`, `plan/specs`, `build`,
  `build/tickets`) or the workspace itself changed. Reload everything.
- A change in the ADR folder (from the settings) adds `{"kind":"adr"}`.
- With `--escape`, every string in every line is escaped.
- If the watcher can't start (the folder can't be resolved, or the OS refuses a
  watcher), one failure envelope, exit 1. A folder that isn't a workspace is
  watched like any other, as the other read forms treat it.
- When stdin closes, the process writes nothing more and exits 0. It also ends
  when stdout is closed. SIGINT and SIGTERM end the process.

## The strip

- `artifacts <change> --json` adds `data.strip`: one step per phase, in `phases`
  order. Other members are unchanged. `daiku artifacts` (text) is unchanged.
- A step is `{phase, gate, kind, icon, skipped, reason, current, files}`:
  - `gate` is the change's gate for the phase, or `not started`.
  - `kind` is `inBuild`, `ready`, `draft` or `done`, and `icon` is `half`, `open`,
    `dashed`, `check` or `slashed`. They are neutral names, which a client maps to
    its own symbols (`draft` and `in-progress` read as `inBuild`, `await-approval`
    as `ready`, `approved` and `complete` as `done`, `skipped` as `done` with
    `slashed`, anything else as `draft`).
  - `skipped` is true when `gate` is `skipped`, and `reason` says why (`""` when
    there is none).
  - `current` is true for the change's phase, or the first phase when it has
    none. Exactly one step is current.
  - `files` are the paths of the phase's `artifacts` entries, in order.

## `daiku view`

- `daiku view --json` is JSON only. Without `--json` it is a `Usage` error, as
  for `watch`; any extra argument is a `Usage` envelope.
- It reads the workspace and applies the view rules the desktop app and the TUI
  share. Its `data` has three parts:
  - `build`: `listOrder`, `boardOrder`, `columnKinds`, `columns` and `unreadable`.
    `columnKinds` gives each of the five columns, in board order, its `kind` and
    `icon` (`closed` reads `done` and `check`), so a header needs no rule of its
    own, even for an empty column. `columns` holds
    `draft`, `ready`, `inBuild`, `done` and `closed`, each an ordered array of
    rows (empty when none). A row holds `ticket` (its path), `id`, `column`,
    `kind`, `icon`, `holdsLock`, `title`, `type`, `repo`, `change` (the ticket's plan, empty for an inbox ticket),
    `changeClosed` (that plan is closed), `dependsOn`, `drifted`,
    `published` and `frozen`. A ticket with an open build adds `phase`, `gate`,
    `gateKind` and `buildRepo`. A ticket in no column is left out.
  - `plan`: `plans` (open plans by name, each with `phase`, `gate`, `gateKind`,
    `icon` and `column`), `ideas` (by id), `adrs` (newest first) and `phases`.
  - `next`: `ticket` (the path of the row marked as next) and `plan` (the plan
    marked as next), each omitted when none, and `nudge`: `long`, `short`,
    `since` and `target` (`{kind: "ticket", path}` or `{kind: "plan", name,
    phase}`), the last two omitted when none.
- `warnings` holds the sub-reads' warnings, in the order status, tickets, next,
  ideas, ADRs. A failing `status`, `tickets list` or `next` fails `view` with that
  read's error. A failing ideas or ADRs read is a warning, and its list is empty.
- The nudge's age (` · 25h`, ` · 3d`) is computed at read time, so it can
  go stale. Clients reload on a change and on their own timer.
- In a folder that is not a workspace, `view --json` returns empty columns and
  lists, no marks and the nudge `Nothing is waiting on you`, as `status` and
  `next` do.
- With `--escape`, every string in `data` and `warnings` is escaped.
- `DAIKU_NOW`, an RFC 3339 time, fixes the clock the nudge's age uses, and every
  other time the CLI reads. It is for tests only. An unparsable value is ignored.

## Exit codes

| Result | Exit |
|---|---|
| success | 0 |
| any error, including `Usage` | 1 |
| `tickets check` whose report has errors | 1, with the report in `data` |

`tickets check` returns its report as `data` even when the report has errors,
because the findings are what a script wants. The exit code still says whether
the tickets passed, as the text form's does.

## Two kinds of warnings

- **The envelope's `warnings`:** problems the operation noticed beside its
  result, which text prints to stderr.
- **Warnings inside `data`:** part of the result itself. `tickets check`'s
  `data.warnings` are the ticket findings that text prints to stdout as `!` lines.
  They don't fail the check.

## Settings

`settings --json` gives the merged settings in `effective`, and each settings file
in `global` and `project`, **unchanged**: its keys as written, including any daiku
doesn't use. An object is empty when its file doesn't exist. Don't keep anything in
a daiku settings file that you wouldn't want printed.

## Stability

- Within `schema: 1`, members may be added, but none is removed, renamed or
  retyped.
- A breaking change bumps `schema`, and shows in the diff of `docs/json-schema/`.
- Each release's notes (`CHANGELOG.md`) say what changed. `0.3.0-alpha.3` fixed
  alpha.2's first version of the contract.
