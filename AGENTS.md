# AGENTS.md: daiku

The daiku CLI, in Go. It was Go up to `v0.2.0` (`5aa7a78`), Rust from `v0.3.0` to
`v0.9.x`, and is Go again from `v0.10.0`; both earlier CLIs are in this repo's history.
No Rust is left. The fixture cases in `fixtures/cases/`
are the CLI's expected behaviour, and CI requires every one to pass. Read this before
changing code.

## Layout

- `go.mod`, `apps/daiku` and `internal/`: the Go CLI. `apps/daiku` is the binary: it
  parses arguments, calls the library packages and prints. `internal/core/...` and the
  packages beside it hold the behaviour.
- `apps/daiku-fixtures`: the golden fixture runner, in Go (`go run ./apps/daiku-fixtures`).
  It imports only the standard library and `github.com/BurntSushi/toml`; a test
  enforces that.
- `fixtures/cases/`: fixture cases, first captured from the Go CLI at `5aa7a78`
  (`v0.2.0`), now daiku's expected behaviour.
- `fixtures/json-cases/`: `--json` cases, run against the CLI
  (`docs/json.md`).
- `fixtures/workspaces/`: shared starting workspaces the cases build on.
- `fixtures/ERROR-PATHS.md`: which error classes each command has, and the case for
  each. A self-test keeps it in step with `fixtures/cases/`.
- `fixtures/usage.txt`: `daiku help`'s expected output, the command list that
  coverage measures against.
- `.goreleaser.yaml`: the release config. See Releases below.
- `.github/workflows/release.yml`: a `v*` tag push builds and publishes the release.
  `scripts/release-check.py` asserts its shape; `release-dry-run.yml` proves the
  pipeline on pull requests, and when started by hand.
- `.github/workflows/release-smoke.yml` and `scripts/release-smoke.py`: after a
  release, download each target's archive, check it and its attestation, run
  `daiku version` and `daiku init`, and install through the release's own installer.
- `CHANGELOG.md`: one `## <version>` section per release; the release uses it as its
  notes (`scripts/changelog-section.py`).
- `docs/migration.md`: moving a machine from the Rust CLI's `~/.cargo/bin` install to the new one.
- `docs/json.md`: the `--json` contract.
- `docs/app/design.md`: the desktop app's design (stack, architecture, screens, the
  terminal, and its interfaces).
- `apps/daiku-desktop`: the desktop app, Go on Wails v3 with purego (no cgo), around a
  Vite and React page. It runs the `daiku` binary as a sidecar for reads and watches
  in process. The Go packages are `main` and `backend/...`. Build tags: `purego` (the
  default build), `production` (the bundle and the check script), `check` (the AC4
  self-test) and `measure` (the measure bundle, for `scripts/measure.sh`). Name the
  packages `./apps/daiku-desktop` and `./apps/daiku-desktop/backend/...`, never
  `./apps/daiku-desktop/...` (`node_modules` holds a Go package).
  `internal/deps_test.go` has a `desktop` kind for them. See
  `apps/daiku-desktop/README.md`.
- `apps/daiku-tui`: the read-only terminal viewer (Bubble Tea v2, Lip Gloss v2). See
  The terminal viewer below.
- `scripts/tui-pty-check.py`: the pty harness for `daiku-tui` (stdlib Python).

## Rules for the core packages

`internal/core/...` and the packages beside it (everything under `internal/` except
`internal/cli` and `internal/watch`) are the library.

- **Core prints nothing.** It returns data. Only `internal/cli` prints.
- **Errors** are `errs.Error` values (`internal/core/errs`): a kind, and a message that
  is the text the CLI prints. Operations return a value plus warnings; they don't
  print warnings. A new message is a new error with the same style as its neighbours.
- **Import allowlist (ADR-0019).** `internal/deps_test.go` enforces it: core imports the
  standard library and itself only. `internal/watch` and `internal/cli` may add
  `fsnotify`. Adding a dependency needs an ADR. ADR-0023 amends this for the `desktop`
  kind (`apps/daiku-desktop`), which has its own module list in the same test.
- **Where the import rules run.** `go test ./internal` runs them on any OS. They list
  the packages as Linux, macOS and Windows see them (the desktop as macOS and Windows
  only). In CI they run on Linux only, and skip elsewhere when `CI` is set. If they
  report a Go file that no configuration compiles (a new build tag or CPU suffix), add
  a configuration to `ruleConfigs` or `desktopConfigs`.
- **No process state in core.** Time, processes and directories come through the `Env`
  the caller passes in (`internal/core/env`), so tests and other clients can replace
  them. Core never reads the process environment or the clock, and never spawns a
  process itself.
- **Workspace files are read and written through `internal/core/workspace`**, which
  refuses pipes, sockets and devices. `internal/fileaccess_test.go` checks it.
- **Every write goes through `internal/core/workspace`** (`WriteFile`, `MkdirAll`),
  which refuses paths outside the workspace or through a symlink. The one exception is
  `estimate export --out`: the person names the path, which may be outside the workspace.
- **Transitions go through `internal/state`**, which saves `STATE.json`, appends
  `LOG.md`, refreshes the plan overview, and commits through `Env.Process` in a
  git workspace (never under `vcs: none`). Rules that decide whether a transition
  may happen (order, artifacts, the repo lock, the `gates` policy) live in the
  change code, not the CLI.
- The fixtures runner imports only the standard library and `github.com/BurntSushi/toml`,
  so the library never depends on it.

## The terminal viewer

`apps/daiku-tui` draws `viewrules.Compute` in a terminal. It only reads the workspace.
Its packages are `internal/shown` (terminal text and the theme), `internal/ui` (the
model) and `main`.

- **Import rule (ADR-0020, amended by S-0048).** `internal/deps_test.go` has a `tui`
  kind. A `tui` package may import, directly, the standard library, `internal/core/{viewrules,
  views,next,artifacts,workspace,env,version,outcome,errs}`, `internal/text`,
  `internal/watch` and itself. Never `internal/cli`, `internal/state` or another package
  that writes. The third-party modules it reaches are a named allowlist in the test.
  Core, cli and watch may not import Charm modules. A new module needs an ADR.
- **Escaping by type.** Every piece of terminal text is a `shown.Shown`. Workspace data
  goes through `shown.Show` (escaped); chrome goes through `shown.Lit`, with a string
  literal or a const only. `ui` never formats terminal text with `string`s.
- **`apps/daiku-tui/lint_test.go`** enforces this on the sources, build tags ignored:
  `Lit` gets literals or consts; `ui` funcs take no plain `string` (allowlist entries
  need a reason); lipgloss, `x/ansi` and `internal/text` are imported only in
  `internal/shown`; no `os.Stdout`, `os.Stderr` or `fmt.Print*` outside `main.go`;
  `Frame` is called only in `ui/view.go`; `Plain` only in tests, `Fprintln` only in
  `main.go`, `Panic` only in `ui`'s `rethrow`; no non-test string literal outside
  `internal/shown` holds an OSC introducer (`ESC ]`). Each rule has a planted-violation case.
- **Links (S-0056).** OSC 8 is the one non-SGR sequence the viewer writes, and only
  `internal/shown` writes it (`Linked`, and `filterSGR` rewriting Glamour's links). Links
  cover `https:` markdown links and the file path in a reading's title (`file://`, only for
  a regular, non-executable file with no symlink in its path, and on Windows only for the
  text types the opener takes, `winTextExts`). `main` decides once
  (`linksOn`, `Host.Links`): on for `TERM_PROGRAM` `rex`, `ghostty`, `iTerm.app`, `WezTerm`
  or `vscode`, or `KITTY_WINDOW_ID` or `WT_SESSION` set; off under tmux or zellij.
  `DAIKU_TUI_LINKS=1` forces them on, `0` off; any other value counts as unset. Links off
  means byte-identical output. Bubble Tea's renderer re-encodes the pair with BEL on the
  wire, so the pty harness accepts BEL or ST.
- **Settings (`tui.json`).** `ui.loadSettings` reads `$XDG_CONFIG_HOME/daiku/tui.json`
  (`~/.config/daiku/` when that is unset or relative), then `<workspace>/.daiku/tui.json`,
  which overrides it. Keys: `layout` (`left`, `right`, `top`), `maxWidth` (the widest a
  file is drawn, centred in its pane: columns from 20, `0` for no limit, default 100) and
  `editor` (the command `e` runs, before `$NVIM`, `$VISUAL` and `$EDITOR`). `editor` is read only from the global
  file, because a workspace can be someone else's repo. A bad file or value is skipped
  with a warning on the status line. The viewer never writes the file.
- **Goldens** are in `internal/ui/testdata/golden/`, ANSI stripped, over copies of
  `fixtures/workspaces` and a fixed clock. `go test ./apps/daiku-tui/internal/ui -update`
  rewrites them; read the diff before committing. `.gitattributes` keeps them `-text`.
- **Pty harness.** `python3 scripts/tui-pty-check.py --bin daiku-tui --panic-bin
  daiku-tui-panic --workspace <next-mixed tree>` runs start, quit, signals, panics and
  not-a-workspace in a pty and checks the terminal is restored. The `links-*` scenarios
  open a reading with an `https` link under `DAIKU_TUI_LINKS=1` (and `0`) and check every
  OSC 8 is allowed and closed before the screen is restored. The `resize` and
  `resize-top` scenarios press `w` in a 100x30 pty (`resize-top` with
  `{"layout":"top"}` in its temp copy's `.daiku/tui.json`) and check the cue appears
  and the arrow and Enter redraw. Build the panic binary
  with `-tags panictest`; only that tag compiles the `DAIKU_TUI_PANIC` trigger. macOS and
  Linux only; Windows runs the unit tests and goldens.
- Build the workspace for the harness from a copy of `fixtures/workspaces`
  (`daiku-fixtures workspaces --workspaces <copy> next-mixed`), never in the tree.

## The scaffold

`internal/scaffold/files/` is the workspace scaffold `daiku init` writes. The binary embeds it
(`internal/scaffold`). It came from Go daiku at `5aa7a78` byte for byte.
Its manifest hashes must match the golden manifest
(`internal/icm/testdata/golden-manifest.json`), which is updated in the same
change that edits the scaffold (`go test ./internal/icm -update`).

- `.gitattributes` marks it `-text`, so no checkout changes its line endings.
- Its own `root/.gitignore` and `root/.gitattributes` only apply under
  `scaffold/root/`, which holds none of the files they name; they hide nothing in
  this repo.
- Changing a scaffold file changes its manifest hash: update the golden manifest and
  say why in the change.

## Fixture cases

A case is a folder in `fixtures/cases/<name>/` holding `case.toml`: the inputs you
write, then the `[expect]` table that `capture` writes.

```toml
args = ["gate", "intake", "approved"]   # required
workspace = "plan-intake-draft"         # optional: a shared starting workspace
# env = { KEY = "{ROOT}/x" }            # extra variables (see the rules below)
# unordered_stdout = false              # compare stdout lines sorted
# git = false                           # run in a git repo, record git_log
# origin = "<url>"                      # git cases: the run's repo gets this origin
# skip_on = ["windows"]                 # macos, linux, windows
# tools = ["git"]                       # PATH holds only these, [] for none (Unix only)

[expect]
exit = 0
stdout = "1-auth-flow: intake = approved\n"
changes = [
  "~ f LOG.md",
  "~ f STATE.json",
  "+ f plan/specs/1-auth-flow/README.md",
]
```

`[expect]` holds `exit` and, when not empty, `stdout`, `stderr`, `changes` and
`git_log` (git cases). Output that isn't valid UTF-8 is stored as `stdout_bytes` or
`stderr_bytes` instead: the text as it is, with `\` written `\\` and each byte that
isn't part of valid UTF-8 written `\xNN`. A case sets one form or the other, never
both. Normalisation (`{ROOT}`, `{TODAY}` and the rest) applies to the valid UTF-8 runs
of output and files alike, and files that aren't valid UTF-8 compare byte for byte. It must be the last table: `capture` replaces everything from
its header on, keeps the lines above it exactly as written, and refuses if the
result wouldn't read back the same.

`changes` lists what the run did to the workspace, compared with its starting files:
`+ f path` added, `- f path` removed, `~ f path` changed (also `d` folders and
`l path -> target` links). Files the run didn't touch aren't stored, but they're still
checked: a change the expectation doesn't list fails the case.

Beside `case.toml`, only what a case needs:

```
before/     the starting workspace, or files added to or replacing the shared one;
            an empty `.fixture-keep` keeps an empty folder
config/     files for the run's global config folder (XDG_CONFIG_HOME), e.g.
            config/daiku/settings.json
stage/      git cases only: files added after the base commit and staged
            (`git add -A`), so the binary starts with staged changes
expect/     the files the run added or changed (`+ f` and `~ f` in `changes`), at
            their paths; absent when the run wrote no file
```

Fixture data never holds a file named `.gitignore` or `.gitattributes`, because git
would apply it to this repo (the daiku scaffold's `.gitignore` would hide
`.daiku/active`). Store them as `.gitignore.fixture` and `.gitattributes.fixture`; the
runner renames them on the way in and out, and refuses the real names.

The starting files are copied in this order: the workspace's `tree/` and `config/`,
then the case's `before/` and `config/`. A case file may replace a workspace file, and
a link in `before/` may replace a workspace file, but nothing may replace a folder.
`{ROOT}`, `{HOME}` and `{CONFIG}` expand in every UTF-8 starting file, which is how
`.daiku/paths.json` names the sandbox.

The case folder, `case.toml`, `before`, `config`, `stage` and `expect`, and a workspace's
folder and `tree`, may not be symlinks; nothing under `expect/` may be one; and a
symlink inside a starting folder must be relative, resolve to something that exists,
and stay inside that folder (also when followed through other links). The runner
refuses anything else, so a committed case can't pull files from outside the repo
into a run or into `expect/`.

Case data may not reach git's configuration, which can name commands for git to run:
every process in a run gets an empty global git config (`GIT_CONFIG_GLOBAL`) and
`GIT_CONFIG_NOSYSTEM=1`; a `config/` folder may not contain `git/`; no starting file
may be named `.git`; the one git setting a case can make is `origin`, which the
runner adds after the base commit and refuses when it's empty, starts with `-`,
holds a control character, or names a remote helper (`ext::…`); and a case's `env`
may not set `PATH`, `HOME`, `TZ`, `LANG`, `LC_ALL`, `USERPROFILE`, `SystemRoot`, or
anything starting with `XDG_`, `GIT_`, `LD_` or `DYLD_`.

The `tui-not-found` case fails if a `daiku-tui` sits beside the `--bin` daiku, so run
`check` with a daiku built into a folder that holds no `daiku-tui`.
`scripts/check-cli.sh` builds the viewer into a folder of its own for this reason.

A case that writes through a symlink, or uses `tools`, carries `skip_on = ["windows"]`.
`daiku pr` cases that get as far as running `gh` use `tools = ["git"]`, so `gh` is
never found and nothing reaches the network.

Each run gets fresh temp folders for the workspace (the cwd), `HOME` and
`XDG_CONFIG_HOME`; `TZ=UTC`, `LANG=C`, `LC_ALL=C`; and no other variable from your
environment except `PATH` (plus `USERPROFILE` and `SystemRoot` on Windows); git
reads no global or system config. Git cases
start from a commit of `before/` with a fixed author and date; `git-log` lists only the
commits the binary made.

Before comparing, run-specific values become tokens: `{TIMESTAMP}`, `{TODAY}`,
`{ROOT}`, `{HOME}`, `{CONFIG}` and `{COMMIT}`. `{ROOT}`, `{HOME}` and `{CONFIG}` also
expand in `args` and `env`. `.json` files compare by value; other files and outputs compare as
text with LF line endings.

```sh
# check a binary against every case (or name some)
go run ./apps/daiku-fixtures check --bin ./daiku [CASE...]
# write expect/ from a binary's run, for new or changed cases
go run ./apps/daiku-fixtures capture --bin ./daiku CASE...
# list the commands and verbs in fixtures/usage.txt that no case exercises
go run ./apps/daiku-fixtures coverage
```

`capture` rewrites a case's `[expect]` and `expect/`. Review the result before
committing: it is the contract. It warns (`warning: <case>: <file> contains today's
date <date>`) when a starting file holds the run's date, which `{TODAY}` would turn
into a token; use a fixed date in January 2026 instead.

### Shared workspaces

`fixtures/workspaces/<name>/recipe.toml` says how a workspace is made; `tree/` and
`config/` beside it are the result, written by the `workspaces` command. Don't edit
them by hand: change the recipe and rebuild.

```toml
from = "plan-intake-draft"        # optional parent, built first
git = false                       # run the steps in a git repo
steps = [["gate", "intake", "approved"]]   # daiku argument lists; each must exit 0
[[files]]                         # written after the steps
path = "plan/specs/1-auth-flow/functional-spec.md"   # under config/ → config folder
text = "..."
```

```sh
# rebuild every workspace (or name some; missing parents are built too)
go run ./apps/daiku-fixtures workspaces --bin ./daiku [NAME...]
```

Stored workspaces hold fixed values, not the build's: timestamps become
`2026-01-15T00:00:00.000Z`, dates `2026-01-15`, and sandbox paths `{ROOT}`, `{HOME}`
and `{CONFIG}`. `.git/` is dropped; a git case gets a fresh repo from `git = true`.
Rebuilding gives the same bytes, so after a rebuild `git status` shows only what the
recipe change meant to change.

Names say the state: `init`, `plan-intake-draft` through `plan-published`,
`build-ticket-draft`, `build-implement`, `build-ship`, a `git-` twin of each, and a few
for one purpose (`ideas`, `adrs`, `plan-closed-change`, `build-two-in-repo`). Cases are
named `<command>[-<verb>]-<situation>`; add each new case to `fixtures/ERROR-PATHS.md`.

## Verify

Before handing work back, from the repo root:

```sh
gofmt -l apps/daiku apps/daiku-fixtures apps/daiku-tui internal     # prints nothing
go vet ./apps/daiku/... ./apps/daiku-fixtures/... ./apps/daiku-tui/... ./internal/...
go tool staticcheck ./apps/daiku/... ./apps/daiku-fixtures/... ./apps/daiku-tui/... ./internal/...
go vet -tags panictest ./apps/daiku-tui/... && go tool staticcheck -tags panictest ./apps/daiku-tui/...
go test ./apps/daiku/... ./apps/daiku-fixtures/... ./apps/daiku-tui/... ./internal/...
```

The Windows files, from macOS or Linux (CI runs these on Linux; `GOOS=windows go tool
staticcheck` fails, as it builds the tool for Windows too):

```sh
GOOS=windows go vet ./apps/daiku/... ./apps/daiku-fixtures/... ./apps/daiku-tui/... ./internal/...
GOOS=windows go vet -tags panictest ./apps/daiku-tui/...
go tool staticcheck -matrix ./apps/daiku/... ./apps/daiku-fixtures/... ./apps/daiku-tui/... ./internal/... <<<'windows: GOOS=windows'
go tool staticcheck -matrix ./apps/daiku-tui/... <<<'windows: GOOS=windows -tags=panictest'
```

and the fixture checks, with the binary built outside the tree or ignored (the
examples call it `./daiku`):

```sh
CGO_ENABLED=0 go build -buildvcs=false -o ./daiku ./apps/daiku
go run ./apps/daiku-fixtures check --bin ./daiku
go run ./apps/daiku-fixtures check --bin ./daiku --cases fixtures/json-cases
go run ./apps/daiku-fixtures coverage
```

Changes to `apps/daiku-desktop` also run the page checks (`npm ci`, `npx tsc -b`, `npm run
lint`, `npm test`, `npm run build` in that folder) and the Go checks, with the page built
first (`go:embed` needs `dist/`):

```sh
export CGO_ENABLED=0
gofmt -l apps/daiku-desktop/*.go apps/daiku-desktop/backend     # prints nothing
go vet -tags purego ./apps/daiku-desktop ./apps/daiku-desktop/backend/...
go tool staticcheck -tags purego ./apps/daiku-desktop ./apps/daiku-desktop/backend/...
go test -tags purego ./apps/daiku-desktop ./apps/daiku-desktop/backend/...
# The Windows files (no purego tag).
GOOS=windows go vet ./apps/daiku-desktop ./apps/daiku-desktop/backend/...
go tool staticcheck -matrix ./apps/daiku-desktop ./apps/daiku-desktop/backend/... <<<'windows: GOOS=windows'
```

CI also vets and lints the `check` and `measure` tags. Never use `./apps/daiku-desktop/...`
(`node_modules` holds a Go package).

Changes to `apps/daiku-tui` also run the pty harness (see The terminal viewer).

Changes to `scripts/rerun-starved.py`, which decides what `rerun-macos.yml` reruns, also
run `python3 scripts/tests/rerun-starved-test.py`.

Changes to `scripts/already-tested.py`, which decides whether `ci.yml` and `app.yml` skip
their test jobs on a push to `main`, also run
`python3 scripts/tests/already-tested-test.py`.

CI (`ci.yml`) runs these checks for pull requests and pushes to `main` (see below for when
it skips them). Its `lint` job runs `gofmt`, `go vet` and staticcheck on Linux, after
checking with a planted file that `GO_PKGS` stays off `node_modules`. Its `go` job runs
the rest on Linux and Windows. The import rules run on Linux only. A case added to
`fixtures/cases/` is checked from then on; there's no list to add it to.

The macOS checks are in `macos.yml`, not in CI or App: macOS runners share a small pool and
can queue for an hour. It runs when a push to `main` changes `CHANGELOG.md`, which is how a
release starts, and by hand (`gh workflow run macOS --ref <branch>`, also to check a pull
request's branch). So a fault that shows only on macOS can sit on `main` until the next
release.

- `go (macos-latest)` runs `go test` for every package, the `internal/watch` race test,
  the fixture cases, their coverage and the pty harness.
- `app bundle (macos-latest)` builds `daiku.app`, runs `check-no-probe.sh` and
  `purego-check.sh --launches 3`, and runs the desktop's Go checks, because only macOS
  compiles the `_darwin.go` files.

- `scripts/check-cli.sh [cases] [tui]` builds the CLI and the viewer and checks them, for
  the `go` job and `check-macos.sh core`. `cases` checks both case folders and coverage.
  `tui` builds the viewer and, except on Windows, runs the pty harness. `scripts/step.sh`
  prints its lines and `check-macos.sh`'s.
- `scripts/check-macos.sh [core] [bundle] [desktop]` is what both macOS jobs run. With no
  argument it runs all three parts. `bundle` needs Node, and a screen that is awake and
  unlocked, because the app opens. `.githooks/pre-push` runs `core` and `desktop` on a Mac
  when a push changes Go code or fixtures, picking by path; `git push --no-verify` skips
  it. Turn the hooks on once per clone: `git config core.hooksPath .githooks`.
- `rerun-macos.yml` reruns the macOS jobs that GitHub cancelled because they had no
  runner, in macOS, Release dry run and Release smoke, except runs started by a pull
  request.
  - A macOS job is one with a `macos` runner label, whatever its name.
  - All starved jobs are rerun: at once, or one per attempt if another job didn't pass.
  - A run gets at most three reruns, shared by its starved jobs. A rerun by hand counts.
  - A job that got a runner and failed is never rerun.
  - Add a new workflow with macOS jobs to its `workflows` list.
- Windows is split into two jobs: `tui` (`apps/daiku-tui`) and `core` (the rest, with the
  fixture checks). `tui` runs its tests with `-count=1`, because caching the `ui` result
  is slow on Windows.
- Both Windows jobs keep temporary files (`TEMP`, `TMP`) on `D:`, which is faster.
- The `lint` job also checks the Windows files. No Windows job lints.
  `internal/workflows_test.go` checks that.
- `-race` runs on Linux, except for `apps/daiku-tui/internal/shown`, and on macOS for
  `internal/watch` only. If `shown` starts a goroutine, add it back.
- On Linux the `TestBound*` tests run without `-race`, which turns their time limits off.
  Only `apps/daiku-tui/internal/ui` has them: name no test `TestBound*` elsewhere, or
  Linux skips it.
- When only `apps/daiku-desktop`, `docs/app` or `CHANGELOG.md` change, a push to `main`
  doesn't start `ci.yml`. A pull request does, but skips its test jobs.
- On a push to `main`, `ci.yml` and `app.yml` skip their Linux and Windows jobs if the
  merged pull request's own run already passed them on the same files. The log of their
  `changes` job says what it decided and why (`scripts/already-tested.py`).
  - They run when in doubt, and when the push changes `go.mod`, `go.sum` or
    `apps/daiku-desktop/package-lock.json`.
  - To run everything on `main`, start the workflows by hand: `gh workflow run CI --ref main`,
    `gh workflow run App --ref main` and `gh workflow run macOS --ref main`. Rerunning
    the push's run of CI or App decides again, so it can skip them again.
  - That also saves the caches again. GitHub can evict a cache, and `main` may not save it
    again until the test jobs run there, which makes pull requests slower.
  - The script looks for the step `tested files are the pull request's own` in the job
    `changes`. Rename it in the script and both workflows together.
- `main` requires two checks: `CI result` (`ci.yml`) and `App result` (`app.yml`). Each
  covers its workflow's jobs and reports on every pull request.
  - A new job goes in the result job's `needs`.
  - The paths in a `changes` job match the workflow's `push` filter.
  - `internal/workflows_test.go` checks both.
  - Renaming a result job needs the `main` ruleset changed too, or no pull request can merge.
  - Changing a pull request's base branch doesn't run them again, and the old result still
    counts. After pointing one at `main`, push again or close and reopen it.
  - If CI itself is broken, an admin removes the two checks from the `main` ruleset,
    merges the repair, and puts them back.
- Every job has `timeout-minutes`, about three times its longest passing run or more, so
  only a hung one reaches it. `internal/workflows_test.go` checks that each has one. A
  job that times out fails its required check, and isn't rerun as a starved one.
- Every action in a workflow is pinned: `uses: owner/action@<full commit SHA> # v1.2.3`.
  `internal/workflows_test.go` checks it.
  Dependabot proposes updates weekly in one pull request, seven days after a release at
  the earliest. Pin an urgent fix by hand: GitHub raises no alerts for pinned actions.

`app.yml` runs the desktop's frontend, measure script checks, Go checks and
`go test ./internal` (the import rules) on Ubuntu, where it also builds the desktop for
Windows and vets and lints its Windows files, for pull requests and pushes to `main` that
change the desktop or what it builds on (the paths are under `on.push` in the file). On a push, that
job is skipped if the pull request already passed it (see above). The bundle and launch
checks are in `macos.yml`.

## Releases

goreleaser (`.goreleaser.yaml`) builds a GitHub release for each pushed `v<version>`
tag: archives for four targets (`daiku-<os>-<arch>.tar.gz`, `.zip` on Windows),
`sha256.sum`, and `install.sh` and `install.ps1`, with the matching `CHANGELOG.md`
section as the notes. A `-alpha.N` version makes a prerelease.

- To change how releases are built, edit `.goreleaser.yaml` or `release.yml`.
  `release-dry-run.yml` runs a goreleaser snapshot, the smoke script and both
  installers on pull requests that change what a release uses, so it proves the change
  before a tag. Its `paths` name each release script, so add a new one there. Go tests
  and Markdown don't start it.
  It doesn't run on a push to `main`. Start it by hand to check `main` or a branch:
  `gh workflow run "Release dry run" --ref <branch>`.
- To release:
  1. Add a `## <version>` section to `CHANGELOG.md` and merge it. This starts the `macOS`
     workflow on `main`.
  2. Don't tag until the macOS checks have passed on the commit to be tagged. Either of
     these is enough:
     - A green `macOS` run on that commit. A run for an older commit doesn't count. If
       `main` has moved on, start it again: `gh workflow run macOS --ref main`.
     - `scripts/check-macos.sh` passes on a Mac, in a clean clone of that commit. Use this
       when GitHub has no Mac. It needs Go, the Node version in
       `apps/daiku-desktop/.nvmrc`, and a screen that is awake and unlocked:

       ```sh
       dir=$(mktemp -d)
       git clone https://github.com/btdstudio/daiku "$dir"
       cd "$dir" && git switch --detach <commit> && scripts/check-macos.sh
       ```
  3. An admin pushes the tag `v<version>` on `main`. A tag creates a public release, so
     ask the owner first.
- `daiku version` prints the tag's version; a local build prints `dev`.
- A version's `CHANGELOG.md` section is published on its own as the release notes, and a
  release can't be changed once it's published (releases are immutable). So a section
  must not refer to the sections around it. Check it with
  `python3 scripts/changelog-section.py <version>` before tagging.
- The installers download from `https://github.com/btdstudio/daiku/releases` without
  logging in. `release-smoke.yml` runs them on every target after the release.
- Releases carry build attestations.
- Only admins can create, update or delete tags. A tag ruleset covers every tag.
- Pull requests are merged by rebase. The only merge commits on `main` are `bad8a89`,
  which brought in the Rust workspace's history from `btdstudio/daiku-next`, and
  `ad2fcd4`, PR #7, which carried it (S-0012).
