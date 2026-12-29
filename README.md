# daiku (大工) 🪚: plan and build in one workspace

daiku is a spec-driven workspace for building software with AI coding agents. It
takes work from idea to pull request through gated phases, and a human approves
every gate. Plans, tickets and state are plain files, so you can bring whichever
agent you already use.

It scaffolds and maintains the workspace using the Interpretable Context
Methodology (ICM): folders and files tell the agent what to do, and a persona owns
each phase. A workspace has a room for each kind of work, created the first time
it's used:

- **plan**: initiatives that take weeks, often span many repos, and need
  research and architecture before anyone writes code. They end in tickets.
- **build**: one ticket in one repo, from requirements to a pull request.

The filesystem is the architecture; no framework or runtime is required after
scaffold.

![The daiku cycle: Ideas, Estimates, Plan, and Build in a clockwise loop](docs/daiku-cycle.svg)

## Attribution

The Interpretable Context Methodology (ICM) that daiku implements is inspired
by:

- **Jake Van Clief**, **David McDermott**: ["Interpretable Context Methodology:
  Folder Structure as Agentic Architecture"](https://arxiv.org/abs/2603.16021)

## Install

macOS and Linux:

```sh
curl --proto '=https' --tlsv1.2 -fsSL https://github.com/btdstudio/daiku/releases/latest/download/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/btdstudio/daiku/releases/latest/download/install.ps1 | iex
```

The installers check the archive's sha256 before installing. They put `daiku` and the
terminal viewer `daiku-tui` in the install folder.

| | macOS and Linux | Windows |
|---|---|---|
| Installs into | `~/.local/bin` | `%LOCALAPPDATA%\daiku\bin` |
| Platforms | macOS arm64 and amd64, Linux amd64 | Windows amd64 |

Environment variables, for both:

- `DAIKU_INSTALL_DIR`: an absolute folder to install into.
- `DAIKU_VERSION`: a tag such as `v0.10.0`. The default is the latest release.
- `DAIKU_DOWNLOAD_BASE`: a URL or folder holding the archive and `sha256.sum`, for
  mirrors and tests.
- `DAIKU_NO_MODIFY_PATH=1`: leave your shell files (or the Windows user `Path`) alone.

Each [release](https://github.com/btdstudio/daiku/releases) also has an archive per
platform, `sha256.sum`, and a signed build attestation.
[`docs/migration.md`](docs/migration.md) covers moving from the Rust CLI's install in
`~/.cargo/bin`.

daiku was written in Go up to `v0.2.0`, in Rust from `v0.3.0` to `v0.9.x`, and in Go
again from `v0.10.0`. `go install github.com/btdstudio/daiku/cmd/daiku@v0.2.0` still
installs the last release of the first Go CLI.

## Getting started

```sh
daiku init my-workspace        # root only: no room yet
cd my-workspace
daiku change new "Gateway"     # creates the plan room and a plan change
```

Or build straight away, without a plan:

```sh
daiku repo add api https://github.com/org/api --path ~/src/api
daiku tickets new task "Fix login" --repo api --inbox   # build/tickets/N-0001.md
daiku build new N-0001         # creates the build room and a build change
```

`AGENTS.md` names every way in: `daiku idea new`, `daiku change new` and
`daiku build new`. It gains a room's sections once that room exists.

## Commands

| Command | Purpose |
|---|---|
| `daiku init [dir] [--no-git] [--force]` | scaffold a daiku workspace, root only (`--no-git`: a local workspace, vcs: none; `--force`: overwrite existing files) |
| `daiku update` | refresh managed files to the installed version |
| `daiku status [<plan-change>]` | show the active change and every open change by room and repo, or a plan's tickets and their builds |
| `daiku artifacts <change>` | list a change's files by phase, then its other files |
| `daiku read [--change <change> \| --ticket] <path>` | print a workspace file, a change's file or a ticket, capped at 1 MiB |
| `daiku next` | list what is waiting on you: gates to approve, phases to start, tickets ready to build |
| `daiku watch --json` | stream workspace changes as JSON lines, for tools; stops when stdin closes |
| `daiku view --json` | print the Build and Plan views and the next step as JSON, for tools |
| `daiku tui [args]` | start the read-only terminal viewer, `daiku-tui`, in this folder |
| `daiku settings` | show/merge settings |
| `daiku switch [--all] [<change>]` | list changes (`--all` includes closed ones), or switch the active change |
| `daiku source new --title <t> [--repo <path>] [--rev <r>] [--body <b>]` | add an intake source to `plan/00_intake/` |
| `daiku source list` | list intake sources |
| `daiku source show <id>` | show an intake source |
| `daiku adr new --title <t> [--deciders <d>] [--context <c>] [--decision <d>] [--consequences <c>] [--file <path>]` | create an ADR in `plan/04_architecture/adr/` (`--file` reads the body from a file) |
| `daiku adr list` | list ADRs |
| `daiku adr show <number>` | show an ADR |
| `daiku build new <ticket-id> [--force]` | create a build change for a ticket, in its repo; creates `build/` the first time (`--force`: build a closed or blocked ticket, or one from a closed plan, logged) |
| `daiku change new <title> [--repo <name\|path>]... [--rev <r>] [--body <b>]` | create a plan change + intake + switch; creates `plan/` the first time |
| `daiku change close <change> --reason <r>` | close a change |
| `daiku gate <phase> <status> [--reason <r>] [--force]` | advance the active change's gate (earlier phases must be approved or skipped); `skipped` needs a reason |
| `daiku reopen <phase> --reason <r> [--force]` | move back to a phase and clear later approvals; for a build, `--force` overrides the repo lock |
| `daiku tickets new <type> <title> [--parent <id>] [--repo <name>] [--depends <id,id>] [--requirements <id,id>] [--inbox]` | create a ticket in the active change, citing the spec's requirements; with `--inbox`, or no open plan change, an `N-` task in `build/tickets/` |
| `daiku tickets pull <file>` | record a ticket an agent fetched from a PM tool (through `sync.md`) as `build/tickets/X-<pm-id>.md`; pulling the same item again replaces it |
| `daiku tickets check` | validate every ticket: schema, parents, cycles, repos, readiness, drift. Errors (`✗`) exit 1; warnings (`!`) don't |
| `daiku tickets status` | list tickets by draft, ready, published and drifted |
| `daiku tickets list` | list every ticket with its status and repo, from every plan and the inbox |
| `daiku tickets order` | list tickets in publish order |
| `daiku tickets ready <id>... \| --all [--force]` | ready draft tickets once breakdown is approved, all or none |
| `daiku tickets mark-published <id> --external <tool>=<item-id> [--force]` | record a PM tool's id and freeze the ticket; needs publish in-progress (`--force` overrides only that), a valid ready mark, and published predecessors |
| `daiku tickets unfreeze <id> --reason <r>` | clear a ticket's freeze, so the next sync updates it |
| `daiku overview [<change>] [--check] [--stdout]` | write or check `plan/specs/<change>/README.md`: the narrative region is yours, the generated region is rewritten; `--check` exits 1 if it's out of date |
| `daiku idea new <title>` | create an idea in `ideas/`, from the summary template |
| `daiku idea list` | list ideas with their status, and the reason for a parked or dropped one |
| `daiku idea show <id>` | print an idea's summary and status |
| `daiku idea park <id> --reason <r>` | set an open idea aside, with a reason |
| `daiku idea drop <id> --reason <r>` | drop an open idea, with a reason; its folder stays |
| `daiku idea reopen <id> --reason <r>` | reopen a parked or dropped idea, with a reason |
| `daiku idea promote <id> --title <t> [--repo <name\|path>]... [--rev <r>]` | start a plan change from an idea: its intake is the idea's summary, and an idea can be promoted more than once |
| `daiku estimate new <title> [--idea <id>]` | create a first estimate in `estimates/`; creates the room the first time |
| `daiku estimate set <id> [--repo <name> \| --no-repo] [--pieces <n\|low-high> \| --days <n>] [--days-per-week <1-7>] [--start <YYYY-MM-DD> \| --no-start] [--wait <name>=<days>]... [--no-wait] [--buffer <days>] [--range <low>/<likely>/<high> --reason <r>] [--piece <name>=<ticket>,<ticket>]...` | answer an estimate's questions, calculate its range and write it into the document |
| `daiku estimate give <id>` | lock an estimate once you hand it over; refuses ticket ids, the word daiku and unfilled slots |
| `daiku estimate revise <id> --reason <r> [--plan <change>]` | start a new version of an estimate; with `--plan`, the range comes from that plan's tickets and the document gets a road map |
| `daiku estimate export <id> [--out <path>]` | write an estimate as one HTML page to print or save as PDF; replaces only an unchanged page of its own |
| `daiku estimate compare <id> [--days <n>] [--plan <change>]` | compare an estimate's given versions with its plan once every ticket has shipped |
| `daiku estimate list` | list estimates with their ranges |
| `daiku estimate show <id>` | show an estimate's answers, range and wording |
| `daiku estimate history` | list finished projects and each repo's past work |
| `daiku references check` | warn about unindexed files in `references/` and index entries that lack a file or a field |
| `daiku repo add <name> <remote> [--path <p>] [--branch <b>]` | register a repo this workspace works with |
| `daiku repo list` | list repos and their local paths |
| `daiku repo path <name> <path>` | set a repo's local path |
| `daiku repo doctor [--clone] [--into <dir>]` | check repos; `--clone` fetches missing ones |
| `daiku repo archive <name> [--reason <r>]` | mark a repo archived: it stays in `repo list`, but `repo doctor` doesn't clone it, and `change new` and `build new` refuse it; open builds can go on |
| `daiku repo unarchive <name>` | make an archived repo live again |
| `daiku env` | print harness flags (`--add-dir <path>`) for the active change's repos |
| `daiku commit [git commit args]` | commit what's staged in the active build's repo, one reviewed group at a time |
| `daiku pr [--template \| --body-file <path>] [title]` | open a pull request from the active build's repo, its body started from a PR template and linking its ticket; `--template` prints the template, `--body-file` takes the filled-in text |
| `daiku check` | validate the embedded scaffold, including that each room's docs use only their own loop's terms |
| `daiku version` | print the version |
| `daiku help [<command> [<verb>]]` | usage; `daiku <command> --help` (or `-h`) prints one command's usage |

`status`, `switch`, `gate`, `reopen`, `change close` and `env` act on the active
change, whichever room it's in. `commit` and `pr` act on the active build.

Every read command also accepts `--json`, and then writes one versioned JSON document
instead of its text, for scripts and tools. [`docs/json.md`](docs/json.md) describes it.

## The workspace

```
├── AGENTS.md          root map, assembled from the root and each room's sections
├── STATE.json         every change's loop, phase, gates, sources (committed under vcs: git)
├── LOG.md             gate history (committed under vcs: git)
├── REPOS.json         logical repos and remotes (committed under vcs: git)
├── .daiku/            settings + manifest (committed under vcs: git), active change + repo paths (local)
├── sync.md            how an agent talks to your PM tool: publish and fetch
├── sync-examples/     starters for sync.md
├── references/        reference files + your own index.md (daiku never edits it)
├── ideas/             ideas, one <n>-<slug>/ folder each (summary.md, log.md)
├── estimates/         the estimates room, once `daiku estimate new` has run
├── plan/              the plan room, once `daiku change new` has run
│   ├── 00_intake/ … 06_publish/
│   └── specs/         per-change artifacts and tickets (<n>-<slug>/)
└── build/             the build room, once `daiku build new` has run
    ├── tickets/       the inbox: N- and X- tickets
    ├── 01_design/ … 04_refactoring/
    └── <repo>/changes/<ticket-id>/   one folder per build
```

`daiku references check` warns about unindexed files in `references/`.

## The plan loop

`intake → [research] → [explore] → [synthesis] → spec → architecture → breakdown → publish`

Research, explore and synthesis are skippable, with a reason. Breakdown writes
stories and tasks as ticket files, each one repo's work in one reviewable PR;
features and epics only where grouping helps. Publishing is agent work:
`sync.md`, at the workspace root, tells an agent how to talk to your PM tool, and
the CLI never calls one. Each change has a one-page overview,
`plan/specs/<change>/README.md`, that `daiku overview` keeps current. Its
generated **Builds** section lists the plan's tickets with their repo and build
phase; a build's gate, reopen and close rewrite it, and commit it with the
transition, when the plan is in the workspace.

## The build loop

`ticket → requirements → design → tasks → implement → test → review → security → ship`

A build takes one ticket into one repo and ends in a pull request. `daiku build new
<ticket-id>` names the build by its ticket and reads the ticket where it is: a ready
or published ticket in `plan/specs/<change>/tickets/`, or one in the inbox,
`build/tickets/`. The inbox holds native tickets (`N-`, from `daiku tickets new …
--inbox`) and tickets pulled from a PM tool (`X-<pm-id>`, from `daiku tickets pull`
after an agent fetches the item through `sync.md`). Security is skippable, with a
reason; implement and ship are run phases.

Only one build per repo is in implement, test, review, security or ship at a time:
gating another into implement fails, naming the holder, until it's closed, its ship
is complete, or it's reopened to tasks. `--force` overrides and is logged. `daiku
commit` and `daiku pr` run in the build's repo, and the pull request links the
ticket and its external items. Its body starts from a template: the repo's own
`pull_request_template.md`, else the workspace's
`build/05_ship/templates/pull-request.md`, which you can edit, else daiku's default.

## Where things stand

Bare `daiku status` shows the active change (its room, repo, phase, gates,
initiative and code path), then every open plan, then every open build grouped
by repo, with the active one marked `*` and each repo's lock holder named. A
build that has shipped but isn't closed shows as done and holds nothing.
`daiku status <plan-change>` lists that plan's tickets with their repo and
build phase, or "not started". Both only read.

## Ideas

Before a change, you can work an idea through in `ideas/`. `daiku idea new "Title"`
makes a folder with a summary and a log, a facilitator persona works it with you in a
fixed order, and `daiku idea promote <id> --title <t>` starts a plan change whose
intake is the idea's summary. An idea can be promoted more than once to split it, and
it can be parked or dropped, never deleted. It's optional, and ideas have no gates.

## Version control

The `vcs` setting in `.daiku/settings.json` (or `~/.config/daiku/settings.json`)
says whether a workspace lives in git: `git` (the default) commits state on every
transition; `none` never runs git. `daiku init --no-git` makes a `vcs: none`
workspace.

## Development

daiku is a Go module, with a desktop app beside it:

| Path | What it is |
|---|---|
| `apps/daiku` | The `daiku` binary: argument parsing and printing. |
| `internal/` | The library packages: workspaces, changes, gates, tickets. They return data and never print, so any client (the CLI, the desktop app) can use them. |
| `apps/daiku-fixtures` | A test tool, not released. It runs any `daiku` binary against the golden fixture cases. |
| `apps/daiku-desktop` | The desktop app (Go on Wails). See its README. |

```sh
go build ./apps/daiku
gofmt -l apps/daiku apps/daiku-fixtures internal
go vet ./apps/daiku/... ./apps/daiku-fixtures/... ./internal/...
go tool staticcheck ./apps/daiku/... ./apps/daiku-fixtures/... ./internal/...
go test ./apps/daiku/... ./apps/daiku-fixtures/... ./internal/...
```

`git config core.hooksPath .githooks` turns on a pre-commit check that fails a commit when
Go code isn't formatted (`gofmt -l`). It checks the files on disk, not only
what's staged. Skip it with `--no-verify`.

The fixture cases live in `fixtures/cases/` and `fixtures/json-cases/`.
[`AGENTS.md`](AGENTS.md) has the rules for changing the code, and covers how to check,
capture and measure the fixtures.

## Releasing

[goreleaser](https://goreleaser.com) builds each release when a `v*` tag is pushed:
archives for macOS, Linux and Windows, `sha256.sum`, attestations and the two
installers, with the matching `CHANGELOG.md` section as the notes. A smoke check then
installs and runs each one. The steps are in [`AGENTS.md`](AGENTS.md#releases).

## Licence

MIT. See [`LICENSE`](LICENSE).
