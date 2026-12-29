# daiku-desktop design

`daiku-desktop` is a desktop app over a daiku workspace. This page is its technical
design for the first two phases, a read-only viewer and embedded terminals: the UI
stack, how the app is put together, what it shows, how the terminal works, and how it
runs `daiku`. The code is in
[`apps/daiku-desktop/`](../../apps/daiku-desktop/).

The filesystem stays the source of truth. The app is a view over files that agents
and the CLI are already changing, it keeps no workspace state of its own, and daiku
works the same without it.

Screens, below, gives the layout and the look of every view.

## Phases

1. **A read-only viewer** with a ticket board and live updates. Built.
2. **Embedded terminals** running the agent CLIs people already use. Built. This
   page covers phases one and two.
3. Editing: markdown, moving tickets and switching changes, written back through
   the CLI.
4. Whiteboards.
5. Chat through the Agent Client Protocol, only if terminals aren't enough.

## Stack

The app is built with **Wails v3** (Go) and a **React + TypeScript** frontend
(ADR-0023, which supersedes ADR-0007).

- **The `daiku` sidecar.** The app runs the `daiku` CLI as a subprocess for every
  read. `scripts/bundle-macos.sh` builds the CLI from the same commit (see The daiku
  sidecar). Live updates run in process, on the `internal/watch` package the CLI's
  `daiku watch` uses (see Live updates).
- **No cgo.** The app builds with `CGO_ENABLED=0` and `-tags purego`. The macOS hooks
  (navigation guard, traffic lights, CoreText fonts) call the system through purego.
- **Terminals.** xterm.js runs in the webview (ADR-0013). The shell runs in a PTY the
  app owns, through `backend/ptyx`, which uses `creack/pty` on Unix (see The terminal).
- **Later phases.** The webview also reaches the components phases 3 and 4 need:
  CodeMirror for markdown, and tldraw or Excalidraw for whiteboards. tldraw and
  Excalidraw are React components, which is why the frontend is React.
- **Components.** shadcn/ui on Tailwind v4: its source is copied into the app, with
  the design system's tokens as its CSS variables (ADR-0009). The source is ours to
  style, and there is no runtime CSS-in-JS. HeroUI is out because its resizable panes
  and segmented control are paid. Ant Design is out because of its strong dashboard
  look and styles generated at runtime.
- **Diagrams.** Mermaid draws the fenced `mermaid` blocks in markdown. It is imported
  on first use, so it stays out of the main bundle (ADR-0016). A diagram opens larger
  in a dialog (`src/components/ui/dialog.tsx`, over `radix-ui`).
- **Packaging.** Phase one ships as a local, unsigned macOS build:
  `scripts/bundle-macos.sh` makes `apps/daiku-desktop/build/macos/daiku.app`. The
  minimum is macOS 13.3 (`LSMinimumSystemVersion` in the script), which Tailwind v4
  needs. There is no signing, notarization, `.dmg`, updater or release. Other
  platforms are for later.

Rejected:

| Option | Why not |
|---|---|
| GPUI | Native and fast, but terminals, rich markdown editing and a whiteboard would all be built by hand. Its docs are thin, its API moves with Zed's, and its support outside macOS is younger. |
| Tauri 2 | The first build used it, and it was the last Rust in a Go project (ADR-0017). Wails v3 has Streams, close and quit hooks and a macOS backend without cgo, so the app moved to Go (ADR-0023). |
| Iced, egui, Slint | The same gaps as GPUI, with weaker text and editor widgets. |
| Electron | It ships its own browser engine and a Node backend. |
| Dioxus desktop | A system webview too, but the UI is written in Rust, so React components can't be used directly. |

The decision is worth reopening if GPUI gains reusable terminal and editor
components, or if WebKitGTK proves unusable on Linux for phases 2 to 4.

## Architecture

### Where the code lives

```
apps/daiku-desktop/      the React + TypeScript frontend (Vite) and the Go app
  src/frame/             title bar, workspaces rail, status bar, folding, view state,
                         and the panes: panes.ts (size rules), SplitPanes.tsx (seams)
  src/terminal/          the terminal pane, its controller and its keys
  src/build/             the Build list
  src/plan/              the Plan list, the phase strip, ideas and ADRs
  src/viewer/            markdown and tickets
  src/viewer/diagram/    Mermaid diagrams: render, theme mapping, the Diagram component
  src/board/             the two boards
  src/data/              queries and live invalidation
  src/theme/             design tokens
  src/assets/fonts/      the vendored Symbols Nerd Font Mono and its licences
  src/components/ui/     the shadcn/ui components
  src/lib/               the bridge to the Go methods (bridge.ts), the envelope types
                         and small helpers
  src/generated/         types generated from the JSON schemas
  main.go                Wails setup: the embedded page, middleware, window, quit hooks
  dev.go, prod.go        the `production` constant (the dev URL is honoured only when false)
  check.go, check/       the `check` build's self-test, run by scripts/purego-check.sh
  backend/app/           the bound `Desktop` service, window, menu, quit and close rules,
                         and the CSP and origin middleware
  backend/native/        macOS hooks through purego: navigation guard, traffic lights,
                         CoreText font lookup
  backend/ptyx/          the PTY behind an interface, and the hangup, grace, kill sequence
  backend/terminal/      sessions: flow control, hidden queue, replay, mode tracking
  backend/settings/      reads settings.json and watches it
  backend/sidecar/       finds and runs the daiku sidecar, and the envelopes the app makes
  backend/viewstate/     view-state.json and the open-root allowlist
  backend/watchers/      one supervised `internal/watch` run per open workspace
  backend/watchprobe/    times the raw OS watcher, for scripts/measure.sh
  scripts/               measure and check scripts (see the app README)
```

The desktop is part of the `daiku` Go module (ADR-0023, which amends ADR-0010 and
ADR-0012: there is no Cargo workspace, and the app is Go packages under
`apps/daiku-desktop/`). Only `main.go` and `backend/app` import Wails. Reads go through
the `daiku` binary. The app links only `internal/watch`, `internal/text` and
`internal/jsonout`. `internal/deps_test.go` gives the `desktop` kind its own module
list (ADR-0019, as amended by ADR-0023), and keeps core, the CLI and the TUI from
importing those modules. The CLI's releases build `apps/daiku` and `apps/daiku-tui`
only.

The app's CI is [`.github/workflows/app.yml`](../../.github/workflows/app.yml). Its jobs
run for pull requests and pushes to `main` that touch `apps/daiku-desktop/**`,
`apps/daiku/**`, `internal/**`, `fixtures/json-cases/**`, `go.mod`, `go.sum`,
`docs/json-schema/**`, `scripts/bundle-macos.sh`, `scripts/check-macos.sh`,
`scripts/step.sh` or the workflow. Every pull request starts the workflow, and
`App result` is its required check.
A push to `main` skips the Ubuntu job if the merged pull request already passed it on the
same files (`scripts/already-tested.py`). On Ubuntu it sets up Go and Node, then runs:

- **Frontend:** `npm ci`, regenerates the types and fails if they differ, then
  `tsc -b`, lint, tests and the build.
- **Measure script checks:** `cold-start.test.sh` and `check-no-probe.sh`.
- **Go app:** `gofmt`; `go vet` and staticcheck for the `purego`, `purego,check` and
  `purego,measure` tags; tests for `purego`, and `backend/app` again with
  `purego,measure`.
- **Windows:** the desktop is built for Windows, and its Windows files are vetted and
  linted, on Ubuntu.
- **Import rules:** `go test ./internal`, which includes the desktop's test in
  `internal/deps_test.go`. It checks the macOS and Windows configurations.

The macOS job is in [`.github/workflows/macos.yml`](../../.github/workflows/macos.yml).
It builds the bundle, runs `check-no-probe.sh` on the bundled binary and
`purego-check.sh --launches 3`, then repeats the vet, staticcheck and test steps, because
only macOS compiles the `_darwin.go` files. It runs when a push to `main` changes
`CHANGELOG.md`, and by hand (`gh workflow run macOS --ref <branch>`), because macOS
runners queue. On a Mac, `scripts/check-macos.sh bundle desktop` runs the same steps.
[`.github/workflows/ci.yml`](../../.github/workflows/ci.yml) skips its tests when only the
desktop changes.

### How the UI gets data

The frontend calls methods of the Go `Desktop` service (`backend/app`) through
`src/lib/bridge.ts`, which maps each page command, such as `tickets_list`, to its
method and arguments. A method that reads a workspace runs the `daiku` sidecar in that
workspace's folder and returns the envelope it prints (see The daiku sidecar).

| Method | Runs |
|---|---|
| `Status` | `daiku status --json --escape` |
| `TicketsList` | `daiku tickets list --json --escape` |
| `Next` | `daiku next --json --escape`; the page no longer calls it |
| `View` | `daiku view --json --escape` |
| `Artifacts(root, change)` | `daiku artifacts --json --escape <change>` |
| `IdeaList` | `daiku idea list --json --escape` |
| `AdrList` | `daiku adr list --json --escape` |
| `ReadText(root, rel)` | `daiku read --json --escape <rel>`; the frontend doesn't call it |
| `ReadArtifact(root, change, path)` | `daiku read --json --escape --change <change> <path>` |
| `ReadTicket(root, path)` | `daiku read --json --escape --ticket <path>` |

The frontend reads files only through `read_artifact` and `read_ticket`, so it can
name a file only as a listing shows it: the CLI matches the path against its own
listing. The reading commands refuse a file over 1 MiB. Every method in the table
reads only a workspace the person has opened, else it answers `NotOpen`. The other
methods serve the app itself: `ProbeWorkspace`, `ViewStateLoad`, `ViewStateSave`,
`SyncWatchers`, the settings and font methods, the terminal methods and the native
helpers (see Opening a workspace, View state, Live updates and Interfaces).

Each method in the table returns the `--json` envelope (see
[`--json` output](../json.md)), as the CLI printed it with every string and key
escaped (see Workspace text), or a `Failure` the app builds for its own kinds (see
Errors). The frontend holds the results in TanStack Query, keyed by workspace root,
command and arguments.

The frontend's TypeScript types are generated from the published schemas in
[`docs/json-schema/`](../json-schema/): `npm run gen:types` writes
`apps/daiku-desktop/src/generated/`, which is committed, and CI checks that it's current. A script or a mod
that reads `--json` can use the same types.

### The daiku sidecar

- **Built with the bundle.** `scripts/bundle-macos.sh` runs `go build` on `./apps/daiku`
  with `CGO_ENABLED=0` and writes `Contents/MacOS/daiku`, from the same commit as the
  app. The script stamps no version. A `go run` or dev build has no `daiku` beside it,
  so set `DAIKU_BIN` to a built one.
- **Found once.** `DAIKU_BIN` when set and not empty, else the `daiku` beside the
  app's executable (`Contents/MacOS/daiku` in the bundle, `daiku.exe` on Windows).
  `DAIKU_BIN` must be an absolute path, or every command fails with `Internal`. The app
  never searches `PATH`, so a `daiku` earlier on `PATH` can't stand in for it. A path
  that doesn't exist is kept, and each command then fails with `Internal`, naming it.
  Nothing is spawned at startup.
- **Run with an argument array.** `exec.CommandContext` with the workspace as the
  working directory, no stdin, and the environment inherited. Page strings are single
  elements, never joined into a shell line. Stdout and stderr are read into buffers.
  Stderr is never shown or logged.
- **Failures.** The app trusts only a valid envelope: one JSON value, `schema` 1, and
  `data` or an `error` with a string `kind`. Anything else is `Internal`, naming the
  cause and the process state: a start error, empty or non-JSON output, more than one
  value, or the wrong shape. A `Usage` failure is also `Internal`
  (`bad daiku command: ...`), because the app made the mistake. Any other valid
  envelope is returned unchanged, whatever the exit code.
- **Bounded.** A read gets 10 s. It is then killed and answers `Internal`
  (`daiku <command> timed out after 10 s`). After the child ends, the app waits at most
  1 s for its pipes. Other roots' reads aren't held up.
- **No version check.** The binary comes from the same build, so the app and the CLI
  can't drift. A `DAIKU_BIN` from another version is the person's choice.

### Threads

Wails runs each bound call on its own goroutine, so a slow read never blocks the UI
thread or another call. A panic inside a read becomes an `Internal` envelope.

### Errors

A `Failure` carries a `kind` and a message. The view that asked shows both inline and
keeps its last good data. The read runs again on the next change that affects it, or
when the window gets focus. The CLI's `warnings` come back in the envelope and are
shown with the data. The status bar shows the latest `view` failure as
`Kind: message` beside the nudge; a failed refetch keeps the last nudge.

The CLI's kinds are listed in [`--json` output](../json.md). The app adds two of its
own, `NotOpen` and `Internal`. The kinds the page handles for a read are:

| Kind | From | When |
|---|---|---|
| `NotOpen` | the app | the workspace isn't one the person opened |
| `TooLarge` | the CLI | the file is over 1 MiB; the error carries `bytes`, the file's size |
| `NotText` | the CLI | the file isn't UTF-8 text |
| `NotAnArtifact`, `NotATicket` | the CLI | the path isn't in the listing; the message starts `daiku:` for a ticket |
| `AmbiguousArtifact`, `AmbiguousTicket` | the CLI | two listed files show as the same path |
| `Internal` | the app | the sidecar is missing, failed, timed out or printed no valid envelope |

### Workspace text

Titles, names, reasons and file bodies are shown through the rule of ADR-0008, the
one the CLI applies to its output, so a control character or an invalid byte in a
workspace file shows as an escape in both clients and can't act on the view. The
CLI applies it, in document mode, to every string and key of the envelope with
`--escape`; newlines and tabs stay. The app applies the same rule
(`internal/jsonout`, called from `backend/sidecar`) to the envelopes it makes itself.

### Themes and settings

A theme is a set of token values. The person picks one, and a terminal font and size,
in `settings.json` (ADR-0015).

The terminal surface, cursor and selection follow each theme's upstream terminal port
(Ghostty), not the palette's darkest shade. The `daiku` theme keeps its own.

**The file.** `settings.json` sits in the app config folder, beside `view-state.json`:
the OS user config folder plus `com.btdstudio.daiku`, which on macOS is
`~/Library/Application Support/com.btdstudio.daiku/settings.json`. It is optional.
The app never creates or writes the file. Its watcher creates the folder if it is
missing. Every key is optional, and unknown keys
are ignored.

```json
{
  "theme": "tokyo-night",
  "terminal": { "fontFamily": "MesloLGL Nerd Font Mono", "fontSize": 13 }
}
```

| Key | Values | Default |
|---|---|---|
| `theme` | `daiku`, `tokyo-night`, `catppuccin-mocha`, `catppuccin-macchiato`, `catppuccin-frappe` | `daiku` |
| `terminal.fontFamily` | One installed family name, 1 to 128 characters | The bundled font |
| `terminal.fontSize` | A number from 8 to 32 | 12 |

**Fallbacks and warnings.** The Go backend reads and validates the file
(`backend/settings`). The page never reads it. Each key is checked alone, so a bad
value costs only that key.

- A missing file uses the defaults, silently.
- A file over 64 KiB, unreadable, not UTF-8, not valid JSON, or not an object uses all
  the defaults, with one warning that says why.
- An unknown `theme` uses `daiku`. The warning names the value and lists the valid ones.
- A `terminal` that is not an object is dropped with a warning, and the default
  terminal font stays.
- A `fontFamily` that is not a string, has a quote, backslash, semicolon, brace, angle
  bracket or control character, or is the wrong length (after trimming), is dropped
  with a warning.
- A `fontSize` that is not a number from 8 to 32 uses 12. The warning names the value.
- A font that CoreText can't find, or that is over the size caps, is dropped, and the
  warning names it.

Warnings show in the status bar, before the CLI's, with or without a workspace open. They
are text, with control characters made visible (ADR-0008), and
they clear when the file is fixed.

**Live reload.** A watcher on the config folder (not the file, because editors save by
rename) re-reads the file after a 150 ms debounce. It covers create, edit, rename-over
and delete. The page then sets `data-theme` on the root and gives every terminal, hidden
ones too, the new xterm theme. A changed family or size is applied once the font is
available. Active terminals refit and send the new size to their pty, and hidden ones
refit when shown. No session restarts and no scrollback is lost. The window applies the
saved theme before its first render.

**The terminal font.** `fontFamily` goes first in xterm's font list, quoted, followed by
the bundled fonts, so Nerd Font icons still render (ADR-0015).

- WKWebView hides user-installed fonts (`~/Library/Fonts`) from web content, so the
  backend finds the family's files through CoreText (`backend/native`, called through
  purego) and the page registers their bytes with `FontFace`. The page never sends a
  path.
- It takes the regular, bold, italic and bold italic faces the family has. Only `.ttf`,
  `.otf` and `.ttc` files are read: 16 MiB a file and 64 MiB a family at most.
- A font the page already sees is not loaded. Off macOS the lookup finds nothing, so
  only such a font works there.
- Faces load once per change of family. The terminal waits for them at start-up, and the
  window does not. A font that can't be found or loaded gives a warning that names it,
  and the bundled font is used.
- There is no `url()`, no `@font-face` text and no CSP change.

**What `terminal.fontSize` means** (N-0060).

- It is in CSS px, which on macOS equals points at 1x and 2x. 13 here is 13 pt in Rex
  or Ghostty.
- Cells use line height 1 and match native terminals in width. When the advance isn't a
  whole device px, xterm floors it, so the terminal adds 1 device px of letter spacing.
- Cells can be up to 2 device px taller than native ones. WebKit rounds the font's
  ascent and descent to whole CSS px, and xterm won't take a line height below 1.

**The themes.** Each non-default theme is `src/theme/themes/<name>.css`, a
`:root[data-theme="<name>"]` block that defines every colour token and sets
`color-scheme: dark`. `themes.json` lists the names, and the Go backend embeds it
(`main.go`) to validate `theme`. `src/theme/themes/README.md` records each palette's
source, commit and licence. Surfaces and ANSI colours are upstream's. Only the inks, `--status-*` and
`--attention-ink` may be nudged to pass the contrast tests, each with a comment giving
the upstream value, the new value and the ratio.

**How to add a theme.**

1. Fetch the upstream palette at a pinned commit. Don't use remembered values.
2. Write `src/theme/themes/<name>.css`, with a header naming the source URL, commit and
   the upstream's licence (read it from the upstream `LICENSE` file; don't assume MIT:
   Tokyo Night is Apache-2.0). Define every colour token from `tokens.css`, with `--ansi-3` and
   `--ansi-11` as literal hex.
3. Add the name to `themes.json`, and import the file in `src/index.css` after
   `tokens.css`.
4. Add a row to `src/theme/themes/README.md` and the upstream licence text beside it
   (`LICENSE-*.txt`). For Apache-2.0, say in the README that the values were remapped.
5. Run `themes.test.ts` and `contrast.test.ts`. List an `--ansi-*` exemption per theme
   in the test only where upstream fails (at most `ansi-0`, `ansi-8` and, for Frappe, `ansi-9`).

### View state

The app keeps only view state, in `view-state.json` in the app config folder (the same
folder as `settings.json`): the open workspaces (up to 32), up to 10 recent ones, the
selected one, the tab, the focus, the narrow window's pane, the window size, the
panes' saved widths and collapsed flags (see Panes and folds), and the collapsed list
groups. The app writes nothing under a workspace and never caches workspace data on disk.

- **Collapsed groups** are `collapsedGroups`, one list of names for both tabs and all
  workspaces: `inBuild`, `ready`, `draft`, `done`, `Plans`, `Ideas` and `ADRs`. A value
  that isn't a list of strings loads as empty and costs nothing else. Unknown names are
  kept and match nothing. An older app ignores the field and drops it on its next save.

- **Load** reads the file once and never writes. A file the app can't read or parse
  gives the defaults and is left as it is. A file the Tauri app saved still loads.
- **Saved roots start held.** A load probe checks each one: `.daiku/settings.json` is a
  regular file (no process starts). Probes share a 500 ms deadline. A root that passes
  is no longer held, and an open one can be read. One that fails is dropped. One that
  misses the deadline stays held: it is kept in the file, hidden from the page, until
  the person opens it or a later load checks it.
- **Save** replaces the state, except the window size. The page can't add trust: an open
  root is kept only if the person picked it this session or a probe passed it. Held
  roots keep their slots.
- **Writes** go to a temporary file that is renamed over the old one. The app saves
  when the page asks, and flushes when the window closes and on quit. A failed write
  is logged and ignored.

## What phase one shows

| View | Read | Shows |
|---|---|---|
| Workspaces | none (view state) | the open workspaces and recent ones; open one |
| Overview | `status()` | no view of its own: the status bar shows the active change and its phase, the Plan list the open plans and their phases, the Build list the builds and their repo locks |
| Board | `view()`, `tickets_list()`, `status()` (Plan only, for repos and update time) | on Build, every ticket in one of the five columns below, filtered by plan change and repo; on Plan, a column per phase and a card per open plan, with its repos, gate status and last update |
| Card | a `view` row, its `TicketView` | id, title, type, repo, `depends_on`; badges for drifted, published and frozen; the build's phase and status if one started |
| Ticket | a `view` row, its `TicketView`, `read_ticket` | its frontmatter fields and badges, its build's phase, status and repo lock, and its body as read-only markdown |
| Change | `artifacts()`, `read_artifact` | for a plan, each phase in order with its gate status and any skip reason, the chosen phase's files and one file as markdown. A build has no view of its own: its ticket shows its phase, status and lock |
| Ideas, ADRs | `view()` for the lists, `idea_list()` and `adr_list()` for the selected one | each idea's id, title and status; each ADR's number, title and status; the selected one's fields and body |
| Nudge | `view()` | the first thing waiting on the person (see The nudge) |

### Board columns

A ticket's own `status` field isn't updated when its build ships, so the column
comes from build state first. Core owns this rule (ADR-0021): the app reads `daiku view`
and joins each row to its ticket by path. A row with no ticket is left out. A header's
kind and icon come from `build.columnKinds`, so an empty column needs no rule in the
app. The folded rail's Build groups come from `view` too, so the rail shows none until
`view` first loads. For each ticket, from every plan change and the inbox:

| Column | Rule |
|---|---|
| Closed | the ticket's id is in `Status.closedBuilds`: its build change is closed |
| Done | an open build has the ticket's id and its `ship` gate is `complete` |
| In build | any other open build has the ticket's id |
| Ready | no build, and `status` is `ready` or `published` |
| Draft | no build, and `status` is `draft` |

The rules are checked in that order, so a ticket is in one column at most. A ticket
with no build and any other status is in none. Drifted, published and frozen are
badges on the card, not columns. The rule is a view rule, computed in the app from
`TicketView` and `Status`, not in the CLI.

## Screens

The window is quiet, dark and dense, a calm frame around the work. This section
gives the frame, the two tabs, the nudge, how the window folds, how a workspace
opens, and the look. The values are the starting design system. Its CSS variables are
in `apps/daiku-desktop/src/theme/tokens.css`.
The layout comes from the owner's wireframes and mockups, and the component kit from
a comparison of shadcn/ui, HeroUI and Ant Design. Those working files live outside
this repo.

### The frame

One frame serves both tabs. In List, left to right: the workspaces rail, the terminal,
the viewer and the list. In Board, the terminal sits left as its collapsed strip (or
open) and the board takes the rest. The panes share the width and run full height.

| Part | Size | What it holds |
|---|---|---|
| Title bar | 44px | The app name and the Plan/Build switch (centred). No focus switch |
| Workspaces rail | 52px | One chip per open workspace, and a "+" to open another |
| Terminal | 560px default, resizable | One terminal per open workspace (see The terminal) |
| Viewer | the remaining width | The open ticket, plan, idea or ADR |
| List | 340px default, resizable, on the right | Tickets on Build; plans, ideas and ADRs on Plan |
| Pane header | 36px | The pane's name or what's open in it, and its fill-the-window button |
| Status bar | 30px | Where you are, warnings, and the nudge |

- **Focus.** There is no focus switch. List (all panes, the internal `split` focus) is
  the default, and Board is reached by icon buttons: "Open board" (Kanban) in the
  list's header, "Open board" at the bottom of the list rail (wide with the list
  collapsed, and folded), and "Show list" (List icon) in Board's header, which returns
  to List. The viewer's and the terminal's fill buttons fill the window with that pane
  (`focus: viewer`, `focus: terminal`). Their Restore returns to List. Nothing opens
  a new window.
- **Board.** Wide and folded, the terminal stays on the left as its 16px strip, or open
  beside the board. Its state is `panes.board`, apart from List's terminal, and starts
  collapsed. Below 1000px the board fills the window with no strip. Clicking a card
  returns to List with the item open in the viewer (the Viewer tab when narrow). A
  list row opens the Viewer tab too when narrow.
- **Tab.** On macOS the app turns on Tab focus for buttons and links everywhere, which
  WebKit leaves off, and Option+Tab then skips them.
- **Window chrome.** The title bar is hidden, and the title bar and the app name are
  drag regions (`--wails-draggable`). The traffic lights sit at x 16, y 20, and the
  backend re-applies that inset on show, on resize and on leaving full screen.
- **No create actions.** Phase one has no "+" to create tickets, plans or ideas,
  because creating is a write (phase 3). The rail's "+" opens a workspace and is the
  exception.

### Build

The list holds tickets in four groups, in this order. Each header has a status mark,
drawn with its group's status colour (see The look, ADR-0014).

| Group | Mark | Colour |
|---|---|---|
| In build | half-filled circle | green |
| Ready | circle | amber |
| Draft | dashed circle | muted |
| Done | circle with a check | faint |

A row starts with its group's mark, then shows the ticket's id, title, repo and badges,
and in In build its build's phase and the repo lock if it holds it. Groups are sorted by
id, except Done, which puts the newest build first. The next ticket carries a neutral
"Next" badge, an outlined chip in secondary ink, beside its mark; the badge uses no
status colour. The list leaves out Closed, which isn't work. Board focus opens the
board, with all five columns of Board columns, each at least 200px wide, scrolling
sideways when they don't fit. Tickets that couldn't be read are listed above both.

A header opens and closes its group. A chevron points down when it's open and right when
it's closed, and a closed group shows only its header. Every group starts open, and the
choice is saved (see View state). A closed group stays closed when it gains an item, or
holds the next or the open one. An open group longer than eight rows shows eight and "N
more", which becomes "Show fewer". That isn't saved: the group folds again when the list
closes, or when the tab or workspace changes.

The open item's row has the Selected background, and on the board its card has it too,
with a lighter border that tells it from a hovered card. The row scrolls into view when
the item is opened, when the list appears and when its group is opened, unfolding the
group if the row is past eight. A live update only moves the mark.

### Plan

The list holds three groups, then a heading, in this order. Each has an icon.

| Group | Icon | Holds |
|---|---|---|
| Plans | bulleted list | open plans, by name |
| Ideas | bulb | every idea, by id |
| ADRs | scale | every ADR, newest first |
| References | book | nothing yet: a heading marked "later" |

The first three groups open, close and fold as on Build, and mark the open item the same
way, as the board does an open plan. References is only a heading.

The viewer shows a phase strip over the selected plan's files. Each phase has the
status mark and colour of its gate, with the gate's text beside it. A skipped phase is
marked with its reason. Board focus lays plans out by phase (columns of at least
200px), in the order of `Status.planPhases`: one card per open plan, in its current
phase.

Listing references needs a `daiku` command that doesn't exist yet. That is a follow-up.

### Where each view lives

Every view in "What phase one shows" has a place in the frame.

| View | Where it appears |
|---|---|
| Workspaces | The rail, and the launch screen when none is open |
| Overview | The status bar and the Plan list; builds and their repo locks in the Build list's In build group |
| Board | Board focus |
| Card | A row in the list, and a card on the board |
| Ticket | The viewer |
| Change | The viewer: for a plan, the phase strip; for a build, its ticket |
| Ideas, ADRs | Groups in the Plan list, and the viewer |
| Nudge | The status bar |

Closed builds aren't listed. Their tickets, named in `Status.closedBuilds`, show in the
Build board's Closed column.

### The nudge

The status bar carries the nudge: the first item of "what's next". It starts
"Next: …" and follows where you are, after a `·`, left-aligned. Where you are takes
at most half the bar, and warnings come after the nudge and give up their width
first, so neither a long change name nor a long warning can push the nudge out.
For example:

> Next: N-0020 is a draft. Start its build when you're ready.

> Next: 4-daiku-app-phase-one spec is waiting for your approval

> Next: start explore for 4-daiku-app-phase-one

In a narrow window it shortens:

> Next: N-0020 · draft

With nothing in the list it reads "Nothing is waiting on you". An item that has waited
more than 24 hours shows its age, such as "· 25h" or "· 3d". Clicking the nudge opens
the item: a plan on that phase, or a ticket (a build's item opens its ticket).

Amber means "ready for you": the nudge, the folded list rail's count for the group
holding the next item, and the Ready status (ADR-0014). The next item itself carries
the neutral "Next" badge on one ticket (the first ticket-to-build item) and on one plan
(the first plan item). Nothing decorative is amber.

**What's next** is a rule of the CLI, `daiku next` (ADR-0011). The app reads its result,
the marks and both texts from `daiku view`, so the app, the TUI and the CLI give the same
answer. Its order:

1. an `await-approval` gate in the active change;
2. the active change's next phase that hasn't started, once every earlier phase is
   approved, skipped or complete;
3. `await-approval` gates in other open changes, longest waiting first;
4. next phases not started in other open changes, longest waiting first;
5. tickets ready to build, in dependency order and then by id.

A change gives at most one item. A `draft` or `in-progress` phase, a closed change and
a finished change give none.

A ticket is ready to build when all of these hold:

- it passes ticket validation, and its id is unique and names its file, so `daiku build
  new` can find it;
- it has no build;
- its status allows it: a planned ticket is `ready` or `published`; an `N-` or `X-`
  ticket is anything but `closed`;
- its plan isn't closed;
- its repo is registered and not archived;
- every dependency is done: its build has `ship = complete`, or its ticket is `closed`.

### Panes and folds

The window folds at two widths. The window's minimum is 720px.

| Fold | Width | Layout |
|---|---|---|
| Wide | 1440px and up | The 52px workspaces rail, then the terminal, the viewer and the list, three resizable panes |
| Folded | 1000px to 1439px | The terminal and the viewer are resizable panes. The list is a 52px rail with counts, and clicking it opens the list over the viewer |
| Narrow | below 1000px | One pane, with Terminal, Viewer and List tabs. No seams, so nothing resizes |

In Board focus, wide and folded share one layout: the terminal pane and the board, with
one seam and no list rail. Narrow shows the full-window board.

The workspaces rail, the Plan/Build switch (centred at every width) and a shortened
status bar always stay.

The sizes come from `src/frame/panes.ts`, in logical pixels:

| Pane | Minimum | Collapsed | Default | Saved |
|---|---|---|---|---|
| Terminal | 360px | 16px | 560px when wide; 45% of the group when folded | width and collapsed flag |
| Viewer | 360px | 16px | the remainder | collapsed flag only |
| List | 260px | 52px | 340px | width and collapsed flag |
| Board | 360px | none | the remainder | none |
| Board's terminal | 360px | 16px | 560px when wide; 45% of the group when folded | width and collapsed flag, in `panes.board`; starts collapsed |

Board is the board pane beside Board's terminal, in the wide and folded folds. Its
terminal has the terminal's rules and writes only `panes.board`, so opening, collapsing
or resizing it in Board never changes List's terminal. Narrow Board has no strip.

- **The group** is the window minus the workspaces rail, and minus the list's 52px
  rail when folded. In the folded fold the list is not a pane and has no seam.
- **Resize.** Dragging a seam resizes the panes beside it. Dragging a pane below its
  minimum collapses it. A collapsed pane shows a handle, and clicking the handle
  restores the pane.
- **Never both.** The terminal and the viewer are never both collapsed.
- **Collapse keeps the width.** A collapsed pane keeps its saved width, so restoring
  it returns it to that width.
- **Give way.** When the saved widths don't fit, the list gives way first, then the
  terminal, each down to its minimum. The viewer is what is left.
- **Fill.** Filling a collapsed pane expands it first.
- **Keyboard.** With a seam focused, Left and Right move it 16px, or 64px with Shift.
  Each seam moves its fixed pane: the terminal, or the list (wide only). The viewer
  takes the rest. The seams are labelled "Resize terminal and viewer" and "Resize
  viewer and list".
- **Saved widths.** The terminal's and the list's widths and the three collapsed flags
  live in view state, with Board's terminal in `panes.board`. A file without
  `panes.board` loads it collapsed. They are saved when a drag is released or a key is
  pressed, never on every frame. `backend/viewstate` checks each field on load: a
  width is rounded to whole pixels and kept only from its minimum (360 terminal, 260
  list) to 4000, else it goes back to the fold's default. `normalizePanes` in
  `panes.ts` applies the same rules.
- **Shared widths.** Both resizable folds use the same saved widths. A change of fold
  mounts the split again (it is keyed by fold) and lays it out from the saved widths,
  and so does a resize of the window.

### Opening a workspace

- Several workspaces open in one window, one chip each in the rail.
- The rail's "+" opens the system folder picker.
- A workspace is a folder with `.daiku/settings.json`.
- On launch the app reopens every workspace that was open and selects the one last
  selected, or else the first. A folder that's no longer a workspace is dropped.
- With none open (first launch, or every one gone), a launch screen shows recent
  workspaces and "Open workspace…".
- A folder that isn't a workspace shows "This folder isn't a daiku workspace", with
  the `daiku init` command to copy. Phase one doesn't write.
- Dropping a folder on the window or the Dock icon is a nice-to-have, not built.
- Opening from the terminal (`daiku app`) is out for now.

### The look

Principles:

- Dark themes only for now, `daiku` by default (Themes and settings).
- Quiet and native, not a web dashboard.
- One accent, amber, meaning "ready for you". Work state has its own four colours:
  green, amber, muted and faint (ADR-0014).
- Blue is only for links, focus rings and the terminal prompt.
- Dense, and laptop first: every screen works at 1440x900.
- Nothing the folders don't say. Every label comes from the CLI's `--json`.
- The terminal gets out of the way. With focus, every keystroke goes to it, except the
  few app shortcuts in The terminal.

Colours (the `daiku` theme's values; the other themes set the same tokens):

| Role | Token | Hex | Use |
|---|---|---|---|
| Window | `surface-window` | #1a1a1c | The viewer, the board, empty space |
| Chrome | `surface-chrome` | #1d1d20 | Title bar, rails, list and status bar |
| Terminal | `surface-terminal` | #141416 | The terminal pane only |
| Raised | `surface-raised` | #26262a | Cards, the switch track, row hover |
| Selected | `surface-selected` | #3a3a40 | The active segment of a switch, the open item's row and card, card hover |
| Line | `line` | #2e2e33 | Pane borders and header hairlines |
| Ink | `ink` | #ececef | Primary text |
| Ink secondary | `ink-secondary` | #c9c9cf | Body text, list titles |
| Ink muted | `ink-muted` | #a4a4ab | Meta text, status bar text |
| Ink faint | `ink-faint` | #9a9aa2 | Group labels, counts, empty states |
| Attention | `attention` | #f0b45a | The one accent: something needs the person |
| Attention ink | `attention-ink` | #f0c27a | Attention as text, such as the nudge |
| On attention | `on-attention` | #1a1a1c | Text on an amber fill |
| In build | `status-in-build` | #8fcf8a | Status icon and label: work in progress (a gate in draft or in progress) |
| Ready | `status-ready` | #f0b45a | Status icon and label: ready for you (a gate awaiting approval) |
| Draft | `status-draft` | #a4a4ab | Status icon and label: not started |
| Done | `status-done` | #8a8a92 | Status icon and label: done, closed, approved, complete or skipped |
| Prompt | `prompt` | #7aa7ff | Links, focus rings and the terminal prompt |
| Terminal ink | `ink-terminal` | #ececef | Terminal text |
| Terminal cursor | `terminal-cursor` | #7aa7ff | The cursor, same as `prompt` |
| Terminal selection | `terminal-selection` | #7aa7ff55 | Selected text, 33% `prompt` |
| Black | `ansi-0` | #2e2e33 | ANSI black; a fill, equal to `line` |
| Red | `ansi-1` | #ef6b73 | ANSI red |
| Green | `ansi-2` | #8fcf8a | ANSI green |
| Yellow | `ansi-3` | #f0b45a | ANSI yellow |
| Blue | `ansi-4` | #7aa7ff | ANSI blue |
| Magenta | `ansi-5` | #c792ea | ANSI magenta |
| Cyan | `ansi-6` | #5fd0d6 | ANSI cyan |
| White | `ansi-7` | #c9c9cf | ANSI white |
| Bright black | `ansi-8` | #7e7e88 | ANSI bright black |
| Bright red | `ansi-9` | #f58a91 | ANSI bright red |
| Bright green | `ansi-10` | #a8e0a3 | ANSI bright green |
| Bright yellow | `ansi-11` | #f0c27a | ANSI bright yellow |
| Bright blue | `ansi-12` | #9bbcff | ANSI bright blue |
| Bright magenta | `ansi-13` | #d7aaf2 | ANSI bright magenta |
| Bright cyan | `ansi-14` | #84e0e5 | ANSI bright cyan |
| Bright white | `ansi-15` | #ececef | ANSI bright white |

Status colours sit on icons and header labels, never on row or card body text, and a
status is always also an icon and text. Plan gates map to them: `draft` and
`in-progress` to In build, `await-approval` to Ready, `approved` and `complete` to
Done, `skipped` to Done with a slashed circle, and no gate yet to Draft. They are
separate tokens from `attention` and the terminal's `ansi-*`, so a theme can set each
alone. Each is at least 4.5:1 on `surface-window` and `surface-chrome`, and 3:1 on
`surface-raised` and `surface-selected`; `src/theme/contrast.test.ts` enforces it, and
`src/colourAudit.test.ts` keeps amber and the status colours out of every file but the
status module, the status bar and the list rail. It also keeps `ansi-3` and `ansi-11`
literal, with no status or attention token in any `ansi-*`.

Every terminal colour is at least 4.5:1 on `surface-terminal`, except `ansi-0`
(1.36:1, a fill equal to `line`) and the exemptions listed per theme in `ANSI_EXEMPT`
in `src/theme/contrast.test.ts`, which enforces it. Terminal ink is also at least 4.5:1
on the selection.

The design system also has tokens for group bands (`surface-band`), the active
workspace chip (`surface-workspace`), more line weights (`line-band`, `line-control`,
`line-hover`), the outline and fill for a card or chip marked with attention
(`attention-line`, `attention-surface`) and link hover (`prompt-hover`). The app
doesn't define these yet.

Type uses two families: Inter (sans) and JetBrains Mono (mono). Ids, paths and
commands are always mono. Symbols Nerd Font Mono is the mono fallback for Nerd Font
icons (private-use code points only).

| Style | Family | Size | Weight |
|---|---|---|---|
| Title | sans | 20px | 600 |
| Body | sans | 13px | 400 |
| Lists and secondary | sans | 12px | 400 |
| Label | sans | 11px | 500, uppercase, 0.06em |
| Id | mono | 12px | 500 |
| Terminal | mono | 12px | 400, 700 for bold |

Fonts and licences:

- Inter (OFL 1.1) and JetBrains Mono (OFL 1.1), through fontsource.
- Symbols Nerd Font Mono (MIT, with icon sets under their own licences: CC BY 4.0,
  Apache 2.0, OFL 1.1), vendored in `apps/daiku-desktop/src/assets/fonts/`. Its README
  lists each set.

The spacing scale is 4, 8, 12, 16 and 24px. Radii are 4, 6 and 8px, and a pill. The
window keeps macOS's native corners. The app's own surfaces have no shadows. Icons
are lucide's outlines, at 1.8px stroke.

## Live updates

The watching is done in process. `backend/watchers` runs one `watch.Run` per open
workspace, the same watcher as the CLI's `daiku watch` (`internal/watch`), so the app
and the CLI agree on what a change means. The app only supervises it.

1. The frontend passes the open workspaces to `SyncWatchers`, which keeps one worker
   (a goroutine) for each, watching that workspace's folder. A root the person hasn't
   opened is dropped. A root that is already watched is left alone.
2. An agent or the CLI changes files. For example, gating a build rewrites
   `STATE.json` and `LOG.md`. `watch.Run` debounces (150 ms of quiet, at most 1 s) and
   reports one event per batch: `changed` and `reloadAll`.
3. The app turns each event into one `workspace-changed` event with the workspace's
   root and the `changed` values. Strings are escaped as `daiku watch --escape` does,
   and the root stays raw. The UI re-queries only what they affect:

   | `Changed` | Queries refreshed |
   |---|---|
   | `State` | `status`, `view`, `tickets_list`, `artifacts` |
   | `Ticket` | `status`, `tickets_list`, `view`, `read_ticket`; `artifacts` and `read_artifact` for the ticket's build and plan |
   | `PlanArtifact` | `status`, `tickets_list`, `view`, `read_ticket`; `artifacts` and `read_artifact` for that plan (an intake's number matches the plan named `<n>-…`) |
   | `BuildArtifact` | `artifacts` and `read_artifact` for that build |
   | `Idea` | `idea_list`, `view` |
   | `Adr` | `adr_list`, `view` |
   | `Repos` | `status`, `view` |
   | `Settings` | `status`, `adr_list`, `view` |
   | `Reference`, `Scaffold` | none |

4. The event asks for every query of the workspace to be refreshed instead (`reloadAll`)
   when a run starts (its first event always does), registers or loses a watched
   folder, reports lost events, or sees the root, `plan`, `plan/specs`, `build` or
   `build/tickets` created, removed or renamed.
5. A run that ends is started again after a backoff of 1 s, doubling to 30 s, and reset
   once a run that emitted has lasted 60 s. A run that fails before its first event
   gives one full refresh per streak of failures, then backs off.
6. Closing a workspace, or quitting, stops its worker. Nothing is emitted after that.
   Quitting waits up to 1 s for the workers. There is no child process to reap.
7. Bringing the window to the front also refetches the queries on screen.
8. daiku writes files in place, so a read can see a half-written file. A read that
   fails keeps the view's last data, shows the error, and runs again on the next
   change that affects it, or on focus.

```mermaid
sequenceDiagram
    participant Agent
    participant FS as Workspace files
    participant W as backend/watchers (internal/watch)
    participant App as Desktop service
    participant UI
    participant D as daiku sidecar
    Agent->>FS: write STATE.json and a ticket
    FS-->>W: file events
    W-->>App: one debounced event: changed State, Ticket{id}
    App-->>UI: workspace-changed {root, changed: State, Ticket}
    UI->>App: call the affected methods, such as Status, View, TicketsList
    App->>D: daiku status, view, tickets list (one run each)
    D-->>UI: Success envelope (or Failure)
```

## The terminal

The terminal sits left of the viewer. Each open workspace has one, in that
workspace's root. The shell is a real PTY the app owns, shown by xterm.js in the
webview. The Go side is `backend/terminal` (sessions) over `backend/ptyx` (the PTY).

### The pane

- It is the first pane of the split (see Panes and folds), with a pane header.
- The header's fill button fills the window with the terminal, and Restore returns to
  List. The view state's focus is `terminal`.
- In Board it is the strip on the left: a collapsed 16px handle, or open beside the
  board, with its own state in `panes.board`. Cmd+` opens the strip and focuses the
  terminal. Below 1000px Board has no strip.
- Below 1000px it is the Terminal tab.
- Switching workspace shows that workspace's terminal. The others keep running.
- Colours and fonts are in The look.

### Sessions

- **One session per open workspace root**, owned by the app. The PTY comes from
  `backend/ptyx` (`creack/pty` on Unix). The app doesn't use `herdr-core`.
- **Started** on the first show, by `TermStart`. **Kept** while the workspace is
  open. **Ended** by `SyncSessions` when the workspace leaves the open set, and by
  quitting the app.
- **When the shell exits** on its own, the backend emits `terminal-exit` with the root
  and the exit code (null when a signal killed it). The pane says "Session ended
  (exit N). Press Enter to start a new one."
- **Nothing is logged.** Input and output are never logged or written to disk.
- **The shell** is a login shell, started in the workspace root with `-` before its
  name in argv[0]. The program never comes from the workspace: it is `$SHELL` if it
  is an absolute path that `/etc/shells` lists, else `/bin/zsh` if that exists, else
  `/bin/sh`.
- **Environment:** the app's own, with `SHELL` set to the chosen shell, then
  `TERM=xterm-256color`, `COLORTERM=truecolor` and `TERM_PROGRAM=daiku`. It drops
  `DAIKU_BIN`, `FRONTEND_DEVSERVER_URL` and every `DAIKU_APP_*` variable.

### Commands

Each method acts only on an open workspace: `TermStart` returns an error ("not an open
workspace") for any other root, and the rest do nothing. The first three serve input;
the rest manage the session.

| Method | What it does |
|---|---|
| `TermStart(root, cols, rows, stream)` | starts the root's session, or re-attaches to it, streams its output to the connection that announced `stream`, and returns the session id |
| `TermWrite(root, data)` | sends typed or pasted text to the shell |
| `TermWriteBytes(root, data)` | sends raw bytes (xterm's binary input, such as legacy mouse reports); `data` is base64 on the wire, since Wails binds JSON |
| `TermResize(root, cols, rows)` | sets the PTY's columns and rows (0 means 80 by 24, and each is capped at 1000) |
| `TermAck(root, bytes)` | tells the backend how many output bytes the page has parsed |
| `TermSetHidden(root, hidden)` | tells the backend the terminal was shown or hidden |
| `SyncSessions(open)` | ends the sessions whose root is no longer open |

### Output and hidden sessions

- **One stream,** named `terminal`, serves every session. Its first frame is the hello:
  sid 0 and the stream id. The page passes that id to `TermStart`. Every later frame is
  `[u32 LE sid][bytes]`, and the sid says which session the bytes are for. When the
  stream closes, its sessions keep running and a later `TermStart` re-attaches them.
- **Flow control.** The reader goroutine queues output, and a sender goroutine sends it
  in frames of at most 262,144 bytes, at least 4 ms apart, so a flood coalesces and
  the first chunk after idle goes out at once. The page acks what it has parsed, through
  `TermAck`. The reader waits when queued plus sent-and-unacked bytes reach 1,000,000,
  and resumes once that falls to 250,000.
- **Hidden sessions** keep running, and the reader never blocks on them. A hidden
  session queues at most 8 MiB for the page. Past that, the queue is dropped.
- **Replay.** Each session keeps its recent output: at least 1.5 MB, cut back to that
  once it passes 3 MB. A cut can leave the replay starting mid-line, and the repaint
  then starts at the next line.
- **Repaint.** Showing a session whose queue was dropped repaints it: reset, replay,
  then the terminal modes the program had set (tracked in `backend/terminal/modes.go`).
  Then the program is told to redraw. Starting again on a live session (a re-attach)
  repaints it the same way.
- **While it repaints,** the page drops what xterm itself answers to the repainted
  output, so those answers don't reach the shell. The person's own input is never
  dropped.

### Closing the window

The lifecycle uses Wails' public API, and purego for the macOS hooks in
`backend/native`. Other platforms get no-op files.

- The window is created hidden at the saved size (1440 by 900 when there is none, and
  never under 720 by 480), and shown once the app has started.
- Closing the window hides it and hides every session. The shells keep running. It
  also records the size and flushes view state.
- Clicking the Dock icon shows the window again. The page then sends "shown" to the
  selected workspace's session, which was hidden on close.
- Cmd+Q ends the app and the shells. The terminal registry first refuses new starts
  and re-attaches, ends every shell (hangup, then a 400 ms grace, then kill), the
  workspace watchers stop, and view state flushes. Wails runs this in its shutdown hook
  before the process exits.

### Windows (designed, not yet run)

Designed from a spike, not yet run on a Windows host. The code compiles there
(`Start` returns "not supported"), and nothing else is claimed.

- **Shell order:** a settings override (an absolute `.exe`), then `pwsh.exe` on
  PATH, then `%COMSPEC%`, then `powershell.exe`. No login flag. The program never
  comes from the workspace.
- **Killing the tree:** the shell joins a Job Object made with
  `KILL_ON_JOB_CLOSE`. `TerminateJobObject` ends the shell and every job it started.
  A crash of the app ends them too.
- **Hangup:** closing the pseudoconsole, the nearest thing to SIGHUP. A program that
  ignores it is caught by the kill.
- **Redraw:** ConPTY has no signal. The terminal resizes to `cols+1`, then back, and
  ConPTY repaints.
- **Exit codes:** a normal exit reports its real code. `Signaled` is true only when
  our kill ended the shell, and then `Code` is -1.
- **Library:** `charmbracelet/x/conpty` is planned and will be pinned to a version.
  `UserExistsError/conpty` is the fallback.
- **Needs Windows 10 1809 or later,** the first release with ConPTY. The backend is to
  refuse older ones with a clear error.
- **A real Windows run comes first:** start, resize, redraw, and kill of the tree.
  Until then Windows is not claimed.
- **Packaging** is deferred. Only macOS has a bundle script. CI builds the
  desktop for Windows, and vets and lints its Windows files, on Ubuntu.

### Keys

The terminal takes every key except these:

| Key | What it does |
|---|---|
| Cmd+C | copies the selection (nothing without one) |
| Cmd+V | pastes |
| Cmd+A | selects all |
| Cmd+Q | app: quit |
| Cmd+W | app: close window |
| Cmd+H | app: hide |
| Cmd+M | app: minimize |
| `` Cmd+` `` | app: moves focus out of the terminal, or back (opens Board's terminal strip) |
| Shift+Enter | sends ESC CR |

- **Every other key** goes to the terminal, other Cmd chords included.
- **`` Cmd+` ``** was chosen because WebKit on macOS never delivers Cmd+Escape to the page.
- **Paste** strips the bracketed-paste markers (`ESC[200~` and `ESC[201~`) from the
  text, so pasted text can't end the paste early and run the rest as typed input.

The table is `SHORTCUTS` in `src/terminal/keys.ts`.

### The engine

- xterm.js in the webview, with the WebGL renderer, and a PTY the app owns behind the
  `Term*` methods (ADR-0013).
- The engine was spiked and measured against Ghostty before it was chosen. A native
  pane was not spiked: it needs Zig and full Xcode, and libghostty isn't meant for
  outside apps.
- ADR-0013 holds the measurements, and the owner's acceptance of the throughput miss.
  The scripts that took them (`latency.sh`, `flood.sh`, `idle-cost.sh`, `probe.sh`) are
  in [`apps/daiku-desktop/scripts/terminal/`](../../apps/daiku-desktop/scripts/terminal/).

## Interfaces

These are the app's own interfaces. The app reads every workspace shape from the
`daiku` sidecar, so it has no Go types for them. The shapes are in
[`--json` output](../json.md) and [`docs/json-schema/`](../json-schema/), and the code
that makes them is in `internal/core/` (`changed`, `ticket`, `next`, `artifacts`) and
`internal/watch`.

### Bound methods

The `Desktop` service in `backend/app`. Every exported method is bound, and
`src/lib/bridge.ts` calls them by name.

- **Reads** (see How the UI gets data): `Status(root)`, `TicketsList(root)`,
  `Next(root)`, `View(root)`, `IdeaList(root)`, `AdrList(root)`,
  `Artifacts(root, change)`, `ReadText(root, rel)`, `ReadArtifact(root, change, path)`
  and `ReadTicket(root, path)`. Each returns the envelope as raw JSON.
- **Workspaces and view state:** `ProbeWorkspace(root) (WorkspaceRef, error)`,
  `ViewStateLoad() LoadReply`, `ViewStateSave(state)` and `SyncWatchers(roots)`. The
  first three return plain values, not envelopes.
- **Settings and fonts:** `SettingsLoad() Loaded`, `FontFaces(family) ([]FaceInfo, error)`
  and `FontFace(family, index) ([]byte, error)`.
- **Terminal** (see The terminal): `TermStart(root, cols, rows, stream) (uint32, error)`,
  `TermWrite(root, data)`, `TermWriteBytes(root, data)`, `TermResize(root, cols, rows)`,
  `TermAck(root, bytes)`, `TermSetHidden(root, hidden)` and `SyncSessions(open)`.
- **Native helpers:** `OpenFolder() (string, error)` (the folder picker; "" when
  cancelled), `ClipboardRead() string`, `ClipboardWrite(text) error` and
  `OpenURL(url) error` (https links with a host only).
- **Measure builds:** `MeasureRoot`, `MeasureShown`, `MeasureReady`, `MeasureFailed` and
  `MeasureReport`. A default build answers `MeasureRoot` with nil and holds no probe
  (`scripts/check-no-probe.sh` checks that).

### The terminal stream

One Wails stream, `terminal`, carries output. The first frame is `[u32 LE 0][u32 LE
stream id]`. Every later frame is `[u32 LE sid][bytes]`. The page sends nothing on it.
Input, resize and acks are the bound methods above. `bridge.ts` routes frames to each
session's channel, and holds up to 1,762,144 bytes (the replay cap plus one chunk) for a
session whose `TermStart` hasn't returned.

### Events

| Event | Payload | When |
|---|---|---|
| `workspace-changed` | `{root, changed, reloadAll}` ([`WatchEvent`](../json-schema/WatchEvent.json) plus the root) | a watcher batch (see Live updates) |
| `settings-changed` | none | `settings.json` changed, after a 150 ms debounce |
| `terminal-exit` | `{root, code}` | a shell exited on its own; `code` is null if a signal killed it |

### Environment variables

| Variable | Read by | Meaning |
|---|---|---|
| `DAIKU_BIN` | the sidecar lookup | the `daiku` to run, an absolute path (see The daiku sidecar) |
| `DAIKU_APP_DEV_URL` | `main.go`, non-production builds only | the Vite dev server's URL. It becomes `FRONTEND_DEVSERVER_URL`. Its origin, and `wails://localhost:<port>` (where Wails loads the dev page from), join the allowed origins |
| `DAIKU_APP_CHECK` | `check` builds only | selects the self-test mode (`launch`, `transport` or `guard`) |
| `DAIKU_APP_MEASURE_ROOT`, `DAIKU_APP_MEASURE_STAY` | `measure` builds only | the workspace to open; and, when `1`, keep running after the ready line |

Shells the app starts don't get `DAIKU_BIN`, `FRONTEND_DEVSERVER_URL` or any
`DAIKU_APP_*` variable.

### What `classify` returns for an intake

`classify` (`changed.Classify`) depends on the path alone, so it's cheap to call on
every event and can be tested with a table of paths. A plan change's files live in more
than one room: its spec, architecture and tickets under `plan/specs/<change>/`, its
explore notes under `plan/02_explore/<change>/`, and its intake at
`plan/00_intake/<n>.md`. All of them are `PlanArtifact`, except tickets, which are
`Ticket`. An intake's path has only the change's number, so `classify` returns that
number as `change`, and the client matches it to the plan change whose name starts
with `<n>-`. Room files that belong to no change (`context.md`, `personas/`,
`templates/`) are `Scaffold`.

## Security notes

- **Page compromise is shell access.** `TermWrite` and `TermWriteBytes` type into
  the person's own shell, so script running in the page can run commands. Wails has no
  capability list for page calls, so the open-root check below is the whole boundary.
- **The CSP and the markdown rule are load-bearing.** Go sends the CSP as a header on
  every response of a built app (`CSPMiddleware`), and `index.html` carries the same
  string in a meta tag. The dev server gets neither, because Vite's refresh preamble is
  an inline script. The CSP allows no inline or eval script. Markdown is rendered
  without raw HTML (`skipHtml` in `Markdown.tsx`, and `rehype-raw` stays off). Neither
  may be loosened. The CSP also sets `base-uri` and
  `form-action` to `'none'`, since neither falls back to `default-src`, and narrows
  `object-src` from `default-src`'s `'self'` to `'none'`.
- **Diagram text becomes an inert image (ADR-0016).** Mermaid runs strict, with
  `htmlLabels` off and locked against a `%%{init}%%` directive. To measure text it
  draws the diagram once in a temporary node in the page, which it removes; there
  the CSP (no inline script or handlers, no remote loads) and its strict sanitizing
  cover it. The viewer then shows the SVG only as a `data:` image in `<img>`, where
  no script runs, no link works and nothing loads. `skipHtml` and `rehype-raw` are
  unchanged, and so is the CSP, which this now relies on.
- **Tests guard the CSP.** In `src/csp.test.ts`:
  - "has exactly one CSP meta, equal to the pinned policy" pins the exact string.
  - "allows no inline, eval or outside script" fails if a script policy (`script-src`,
    its `-elem` and `-attr` forms, or `worker-src`, each through its fallbacks) gains
    an `unsafe-` keyword or any host or scheme source (such as `https:`, `data:`,
    `blob:`, `cdn.example.com` or `*`). Only quoted keywords such as `'self'` pass.
    Style sources are not judged.
  - "sets base-uri, form-action and object-src to 'none'" fails if any of the three is
    dropped or given another source.

  In `backend/app/csp_test.go`:
  - `TestCSPMatchesIndexHTMLMeta` fails if the header and the meta differ, or if there
    isn't exactly one meta.
  - `TestCSPNoInlineScript` fails if the policy has `unsafe-eval` or a `script-src`, or
    if `'unsafe-inline'` is allowed anywhere but `style-src`.
  - `TestCSPHeaderOn` and `TestCSPHeaderOff` check that the middleware sets the header
    when on, and leaves it off for the dev server.
- **The window stays on the app's origin.** The navigation guard (`backend/native`) is a
  policy method added at run time to Wails' navigation delegate. It lets the web view
  go only to `wails://localhost`, plus, in a non-production build, the dev URL's origin
  and `wails://localhost:<dev port>`, matched exactly with no userinfo. Hash and
  history navigation still work. A navigation with no target frame (a new window) is
  refused. A refusal logs only the URL's scheme and host (with any explicit port) to
  stderr. The guard relies on the delegate class of Wails `v3.1.0`, so the `check`
  build's `guard` mode tests it in CI (`scripts/purego-check.sh`).
- **Page requests need an allowed origin.** `OriginMiddleware` refuses requests to
  `/wails/runtime` and `/wails/stream/*` with 403 unless their `Origin` is one of the
  same allowed origins. WKWebView sends no `Origin` on `wails://`, so a request without
  one passes only when its `Referer` is on an allowed origin.
- **Roots are allow-listed.** Reads, terminal methods and watchers act only on a
  root the person opened this session, or a saved root that a load probe passed and
  that is still open (`Store.Allows`). The shell is their login shell, never a
  program from the workspace.
- **Links open only as https.** `OpenURL` refuses any other scheme, a missing host and
  userinfo.

## A Herdr mod

[Herdr](https://herdr.dev/app)'s desktop app runs JavaScript mods that can run
commands and watch folders. A daiku mod could read `daiku … --json` and use
`watchFolder` for live updates, sharing the TypeScript types generated from
`docs/json-schema/`. It would be a separate client from `daiku-desktop`, and it isn't
designed here.

## Later phases

Choices here that later phases rely on:

- Writes (phase 3) go through the CLI, never straight to files from the frontend.
- Terminals are built with xterm.js and a PTY the app owns (`backend/ptyx`), with no
  `herdr-core`.
- Whiteboard files (phase 4) live in the workspace, so agents can read them.

Open questions, left for those phases:

- The whiteboard file format (Excalidraw or tldraw JSON) and its folder.
- Whether starting an agent from a ticket creates a git worktree per ticket, and
  how that works across repos in `REPOS.json`.
- How early to test WebKitGTK on Linux for xterm.js and canvas performance.
- Whether daiku should write files atomically, so a watcher never sees half a file.
