# Changelog

Releases before 0.3.0 were the Go CLI, the last being `v0.2.0`; their notes are on
this repo's GitHub releases. The `0.3.0-alpha` prereleases were built in
`btdstudio/daiku-next` before it merged here.

## 0.19.0

`daiku init` tells you what to do next. In the desktop app, you can see which item is
open and close the groups you don't need.

### Commands

- **`daiku init` ends with next steps** in a new workspace: add a repo, fill in
  `AGENTS.md`, connect a PM tool (optional), and start an idea, a plan or a build. Each
  step names its command or file. Running `init` again on a workspace prints none.

### Working with agents

- **The agent text for tests and reviews is more consistent.** The test room's
  `context.md` no longer tells the tester to write tests that others already cover, and
  the reviewer also checks new files for skipped tests and loosened limits. Run
  `daiku update` in each workspace to get it. It skips personas you have edited.

### Desktop app

The app isn't part of the release. Build it from source on macOS.

- **The open item is marked** in the lists and on the board. The list scrolls to it when
  you open it, come back to the list or open its group. A live update never moves the
  list.
- **Groups open and close** from their headers, on Build and Plan. The app remembers the
  closed ones. "Show fewer" folds a long group again.
- **Tab reaches every button and link.** Option+Tab now skips them.
- **In a narrow window, clicking a list row shows the viewer.** Before, the item opened
  but you stayed on the list.

## 0.18.1

A security fix for the terminal viewer on Windows, and two smaller fixes. **If you use
`daiku-tui` on Windows, update.** macOS and Linux don't have the security fault.

### Terminal viewer

- **On Windows, `e` could run a program from the workspace.** With no editor set, a file
  that looked like a document but held a program was run, not opened. So opening
  `notes.md` in a workspace from someone else could run their code. Versions 0.11.0 to
  0.18.0 have this fault. The viewer no longer opens files through `cmd`.
- **On Windows, `e` without an editor now opens only text files:** `.md`, `.markdown`,
  `.txt`, `.json`, `.yaml`, `.yml` and `.toml`. **For any other type, set `EDITOR`.** An
  editor still opens every file.
- **On Windows, only those types get a clickable title.** Programs such as `.exe` and
  `.bat` files had a link too.
- **A title's link follows the execute bit** on macOS and Linux. A file that became
  executable kept its link until you pressed `r`, reopened it or its text changed.
- **A removed file says "No longer exists"** also when it had just become too large or
  stopped being text. It showed a red error with the full path.

## 0.18.0

Agents ask for better tests instead of more of them, and a build's review goes to a
reviewer that didn't write it. daiku also catches more passwords and tokens in repo
addresses, and commits everything a command creates.

**Run `daiku update` in each workspace** to get the new agent text. It skips personas you
have edited.

### Working with agents

- **Independent reviews.** If the session wrote any of a build's design, tasks or code, a
  new subagent that hasn't seen the conversation does the review. The session answers
  each finding, but is told never to remove or re-grade one. If no subagent can start,
  the agent asks you.
- **Better tests, not more.** The coder changes or adds a test only where none covers the
  change yet, and for a bug first sees a test fail. The tester breaks the code to see that
  the tests it relies on can fail, and fixes or deletes one that can't.
- **Stricter reviews.** The reviewer also looks for skipped tests, removed checks and
  loosened limits.
- **Clearer interviews.** The analyst and the idea facilitator ask one question at a time,
  then restate what was agreed and wait for a clear yes.

### Commands

- **`daiku build new` refuses a ticket that shouldn't be built**: one that is closed,
  waits on an unfinished ticket or belongs to a closed plan. `--force` builds it anyway
  and logs the reason. **A script that builds such tickets now needs `--force`.**
- **New rooms are committed with the change that creates them.** The first
  `daiku change new` or `daiku build new` left the room's files, `AGENTS.md` and the
  manifest uncommitted. If `AGENTS.md` already had your own uncommitted edits, it's left
  out, with a warning.
- **`daiku idea promote` commits the idea** together with its new change.
- **Passwords and tokens in more kinds of repo address.** `daiku repo add` refuses them in
  `git+https://` addresses, and in ones with extra slashes, quotes or no scheme.
  `daiku repo list` printed some of these in full, and now masks them. **If it shows `***`
  for a repo, that password or token may be committed in `REPOS.json`: replace it.**
- **No more hanging on special files.** A pipe or a device in place of a workspace file
  gives an error, where a command could wait for ever.

### Terminal viewer

- **The selected row stays on screen** after a zoom or a layout change.
- **New text stays.** After a resize, a slow render could put a file's old text back over
  its new text.
- **A "No preview" note is no longer red** when it follows a read error.

## 0.17.0

daiku estimates how long a project will take: a range, in a one-page document you can
hand over the same day. When the project ships, compare the range with what happened,
and later estimates learn from it.

### Estimates

- **A new room, `estimates/`.** The first `daiku estimate new` creates it, with an
  estimator persona for your agent. In an existing workspace, `daiku update` tells your
  agent about it in `AGENTS.md`.
- **Nine commands.** `daiku estimate new`, `set`, `revise`, `give`, `export`, `compare`,
  `list`, `show` and `history`. `list`, `show` and `history` take `--json`.
- **A range from past work or from judgment.** Give a number of pieces, and daiku uses a
  repo's shipped builds (at least 10, over at least 10 active days). Give your own likely
  days, and the range is 50% to 200% of them. You can override it, with a reason. The
  document says what the range is based on.
- **Calendar time.** Days per week, waits, a buffer and a start date turn work days into
  days, weeks or months, with dates once there's a start.
- **A lock.** `give` records the date and a hash of the document. It refuses ticket ids,
  the word daiku and unfilled slots. After it, daiku never changes that version's
  document, and `show` reports a hand edit.
- **Refine it from a plan.** `revise` starts a new version and leaves earlier ones as
  they were. With `--plan`, the range comes from the plan's tickets. Group them into
  pieces, and the document gets a road map with a window for each.
- **A printable page.** `export` writes the document as one HTML file, with its timeline
  drawn, to print or save as PDF from a browser.
- **Your output format.** `estimates/output.md` says how your agent delivers the
  document. By default it's a local file, and nothing is published.

### Comparing and learning

- **Compare with what happened.** Once every ticket of the plan has shipped,
  `daiku estimate compare` says whether each given version's range held, how long the
  work took and which tickets were added or removed. `--days` records the days of work.
- **A reminder.** `daiku status` says when an estimate is ready to compare.
- **Later estimates learn.** A new range is scaled by past comparisons on the same
  basis, past work or judgment. daiku tells you when past estimates ran high or low. The
  document doesn't mention it. A range you gave is never scaled.

## 0.16.0

Lists in the terminal viewer are tighter and laid out correctly, and long lines are easier
to read on a wide window.

### Terminal viewer

- **Tight lists.** List items follow each other with no blank line between them. A blank
  line still separates a list from the text around it.
- **Paragraphs in list items.** An item's second paragraph no longer runs into its first.
  Each later paragraph starts under the item's text, after a blank line.
- **Other blocks in list items.** Quotes, headings, horizontal rules, HTML blocks and
  tables get their own lines instead of joining the item's text. They, nested lists and
  code blocks all start under the item's text, after a bullet, number or task box alike.
- **Maximum width.** A file is at most 100 columns wide and centred in its pane, and
  shrinks with a narrower one. `"maxWidth"` in `tui.json` changes the limit: a whole
  number from 20, or `0` for no limit. **On a wide window, set `0` to keep files at full
  width.**
- **Space at the end.** A file scrolls one blank line past its end, so its last line
  doesn't touch the status line.
- **Rules and HTML outside lists.** A horizontal rule shrinks to fit a narrow pane, and
  an HTML block has a blank line on each side.
- **Large files with many lists render more slowly**, about half as fast in most cases. A
  file of roughly 700 KiB or more that is mostly lists may show as plain text, because a
  render stops after 2 seconds.

### Desktop app

- **The backend is Go, on Wails v3**, instead of Rust on Tauri. Building the app no longer
  needs a Rust toolchain. The app is still built from source and isn't in the release
  archives.

## 0.15.0

The terminal viewer's pane split can be resized from the keyboard.

### Terminal viewer

- **Resize mode.** `w` enters it whenever the body is split. Left/Right (`h`/`l`) move
  the separator the way the arrow points, in the `left` and `right` layouts; in the `top`
  layout, Up/Down (`k`/`j`) move the rule one row. Enter or Esc leaves.
- **Sizes last for the session.** Build and Plan share them, and a restart brings back the
  2/5 default. Nothing is written to `tui.json` or anywhere else.
- **Both panes stay usable.** Side by side each keeps 24 columns, and in `top` each keeps
  6 rows. The first press back from either end moves the boundary.
- **The mode shows itself.** The tab bar shows `[resize]` and the keys, shortened when the
  window is narrow, and help starts with a Resize section. The mode ends when the split
  goes away: zoom, a too-small window, or a resize below 80 columns side by side.
- **`PgDn/PgUp` share a help row**, so help still fits 80x24 with `w` added.

## 0.14.1

The terminal viewer's `editor` setting no longer comes from a workspace.

### Terminal viewer

- **`editor` comes only from the global `tui.json`.** A workspace's `.daiku/tui.json` can
  be committed and cloned, so it can no longer choose the command `e` runs. Setting it
  there shows a warning and is ignored. **An `editor` set in a workspace's `tui.json`
  needs moving to `~/.config/daiku/tui.json`.**
- **A bad `tui.json` value no longer hides the rest.** It is skipped with a warning, and
  the global value, or the default, stays.
- **Help fits 80x24 again.** `j`/`k` and `g`/`G` share a row each.
- **`z` only zooms a split body.** Below the split width it does nothing and shows no
  `[zoom]`, so `Esc` closes the file as before.
- **A relative `XDG_CONFIG_HOME` is ignored**, as the XDG spec says.

## 0.14.0

The terminal viewer can zoom a pane, change its layout and open files in a chosen editor.

### Terminal viewer

- **Zoomed panes.** `z` zooms the focused pane (list, board or viewer) to fill the space
  between the tab bar and the status line, and `[zoom]` shows in the tab bar. `z` or
  `Esc` restores the split.
- **Layout setting.** `"layout"` in `tui.json` places the list or board `"left"` of the
  viewer (the default), `"right"` of it, or `"top"`, above it. `L` cycles layouts for the
  session; it does not save.
- **Editor setting.** `"editor"` in `tui.json` is the command `e` runs, with the file's
  path appended, for example `"zed --wait"`. It takes precedence over `$NVIM`, `$VISUAL`
  and `$EDITOR`.
- **`tui.json`.** Read from `$XDG_CONFIG_HOME/daiku/tui.json` (or `~/.config/daiku/`),
  then `<workspace>/.daiku/tui.json`, which overrides it. A bad value shows a warning on
  the status line, and the default is used.

## 0.13.0

Markdown in the terminal viewer is easier to read.

### Terminal viewer

- **Padded files.** A file's path line and its text keep 2 blank cells on each side,
  for markdown, plain text and JSON. No padding below 40 columns.
- **Spaced list items.** A blank line comes before each list item, bullets, numbered,
  task and nested items alike.
- **Hanging indents.** A list item's wrapped lines start under its text, not at the
  list's edge.

## 0.12.0

The terminal viewer gains Build board filters, clickable links and scrolling help.

### Terminal viewer

- **Clickable links and paths.** In terminals known to support OSC 8 (Rex, Ghostty, iTerm2,
  WezTerm, VS Code, kitty, Windows Terminal), `https:` links in markdown and the file path
  in a reading's title are clickable. Only validated targets are linked, and nothing changes
  with links off. Off in tmux and zellij by default; `DAIKU_TUI_LINKS=1` or `0` overrides.
- **Help scrolls when it does not fit.** `j`/`k`, PgUp/PgDn and `g`/`G` move through
  it, and a dim marker shows where rows are hidden. The `s` help text is shorter.
- **Build board filters.** `p` cycles the plan filter and `f` the repo filter, each
  back to All; `x` clears both. They narrow every column, and the status line shows
  them. Filters apply to the Build board only and are not saved.

### Commands

- **`daiku view --json` Build rows add `change` and `changeClosed`.** They give the
  ticket's plan (empty for an inbox ticket) and whether that plan is closed.

## 0.11.0

A terminal viewer, `daiku-tui`, ships beside `daiku`. It shows the workspace's
Build and Plan views, read-only, and follows the files as they change.

### Terminal viewer

- **`daiku-tui` ships in every archive.** The installers put it beside `daiku`.
- **`daiku tui [args]`** starts the viewer in the current folder.
- **Lists and boards.** Tab switches Build and Plan; `v` flips between a list and a
  board, with `h` and `l` between columns. From 80 columns a detail pane shows the
  selected change's phase strip and files.
- **Files.** Markdown renders in the terminal's own colours; `.json` prints
  indented; other text shows as written. Escapes and control characters show as
  visible text, never as terminal codes.
- **Live.** The view re-reads when workspace files change, on `r`, and every ten
  minutes. The status line shows the next thing waiting on you and any warnings.
- **`e` opens the shown file in your editor.** In a Neovim `:terminal` it opens
  beside the viewer; otherwise `$VISUAL` or `$EDITOR` runs, else the system opener.
- **`s` opens a shell in the change's repo.** It opens a pane beside the viewer in tmux,
  zellij, Rex or WezTerm; otherwise the viewer suspends into `$SHELL` and resumes on exit.
- The viewer never writes to the workspace.

### Commands

- **`daiku view --json`** prints the Build and Plan views the desktop app and the
  terminal viewer show: columns, cards, gates and the nudge. See `docs/json.md`.
- **`daiku artifacts <change> --json`** adds `strip`: one step per phase, with its
  gate, whether it was skipped, and its files.

### Desktop app

- The Build and Plan views read `daiku view`, so the app and the terminal viewer
  place cards the same way.

## 0.10.0

daiku is a Go program again. The Rust CLI is gone. Workspaces need no change; see
`docs/migration.md` to move a machine off `~/.cargo/bin`.

### Install

- **Two new installers.** `install.sh` (macOS, Linux) and `install.ps1` (Windows)
  are release assets, and both check the archive's sha256 first.
- **Install folders.** `~/.local/bin` on macOS and Linux, `%LOCALAPPDATA%\daiku\bin`
  on Windows. The installer adds the folder to your `PATH`.
- **Variables.** `DAIKU_INSTALL_DIR` picks another folder, `DAIKU_VERSION` a tag,
  `DAIKU_NO_MODIFY_PATH=1` leaves `PATH` alone, and `DAIKU_DOWNLOAD_BASE` names a
  mirror.
- **Release assets.** Archives are `daiku-<os>-<arch>`, with one `sha256.sum`.

### Commands

- **`daiku read [--change <change> | --ticket] <path>`** prints a workspace file, a
  change's file or a ticket. It reads at most 1 MiB and refuses a file that is not
  text, a path outside the workspace and a path through a symlink.
- **`daiku watch --json`** prints a line when workspace files change, until stdin
  closes. It batches changes after 150 ms of quiet (at most 1 s). Without `--json`
  it is a usage error.
- **`--escape`** goes with any `--json` read form. It escapes control, bidi and
  separator characters in every string, as text output already does.
- **`daiku read` and `daiku watch` have help pages** and appear in `daiku help`.
  `--json` output for both has schemas in `docs/json-schema`.

### Behaviour

Two Unicode decisions differ from the Rust CLI:

- **A dotted capital I lower-cases to `i`.** `daiku adr new --title "İstanbul"`
  writes `0001-istanbul.md`.
- **A no-break space is not whitespace.** `daiku references check` reports an index
  field indented with one as missing.

### Breaking

- **The cargo-dist installer is gone.** `daiku-cli-installer.sh`,
  `daiku-cli-installer.ps1` and the `daiku-cli-<target>` archives are no longer
  published.
- **`DAIKU_CLI_NO_MODIFY_PATH` and `DAIKU_CLI_UNMANAGED_INSTALL` are gone.** Use
  `DAIKU_NO_MODIFY_PATH=1`, or `DAIKU_INSTALL_DIR` with it.
- **`~/.cargo/bin` is no longer used**, and the installer ignores `CARGO_HOME`.
  The old `daiku` there shadows the new one until you delete it.
- **The `daiku-core` Rust crate and the Rust CLI are removed** from the repo.

## 0.9.2

The last Rust release before the Go port. It ships two changes from `main`.

- **`daiku artifacts` lists a change's other files.** These are files in the
  change's own folders that no phase lists. Each prints as an `other  <path>` line
  after the phase lines. `--json` and `docs/json-schema/ArtifactList.json` gain
  `other`. Dot-entries and symlinks are skipped, and the list stops at 1000 files
  (or 10 000 entries) with a warning.
- **`daiku-core`'s `read_text_capped` reads at most cap + 1 bytes.** A regular file
  over the cap is refused without being read. `read_text` is unchanged.

## 0.9.1

No em-dashes in the scaffold or in daiku's messages.

- **Messages read "problem; remedy".** For example, `daiku: no active change; run
  `daiku switch <change>` first`. Each message keeps its prefix and its remedy;
  only the em-dash before the remedy became a semicolon. **A script that matches
  the old message text needs updating.** `daiku idea list` shows a parked or
  dropped idea's reason in parentheses: `3 [parked] Title (reason: why)`.
- **The scaffold's prose has no em-dashes.** Room and persona titles and the
  "term: description" lists take a colon; other sentences are rewritten.
  `daiku update` brings the new text into an existing workspace's files that you
  haven't edited, and skips the ones you have.
- **Formats daiku reads are unchanged.** The em-dash before a spec requirement's
  priority (`**must**`), in a spec's and an ADR's title, and in a references index
  entry stays, so existing files parse as before.

## 0.9.0

A shorter AGENTS.md, and three new read commands.

- **AGENTS.md no longer carries the command tables.** The `## Commands`,
  `## Plan commands` and `## Build commands` sections are gone, so a workspace with
  every room loads about 6 KB (some 1,500 tokens) less each session. A new first
  bullet in `## Workflow rules` points to `daiku help` and keeps the rules the
  tables' prose held. `daiku update` removes the old sections from an existing
  workspace and keeps your own sections.
- **`--help` carries what the tables said.** Each command's page has notes: `gate`'s
  order rule and `--force`, `reopen`'s repo lock, what `pr` links and warns about,
  `tickets mark-published`'s checks, and more. A blank line separates a page's
  summary from its notes. `daiku help` ends with a paragraph naming the read
  commands that accept `--json`. `repo` has a page per verb
  (`daiku help repo archive`), and every summary in the listing lines up.
- **No em-dashes in the help text or AGENTS.md.** `daiku update` brings the new text
  into an existing workspace; your title line and `## Tech stack & standards` stay as
  you wrote them.
- **`daiku artifacts <change>`** lists a change's files by phase, for a plan or a
  build.
- **`daiku tickets list`** lists every ticket, from every plan and the inbox, with its
  status, repo and title.
- **`daiku next`** lists what is waiting on you: gates to approve, phases to start
  and tickets ready to build.
- **`daiku status --json` gains `planPhases`** (the plan loop's phases, in order) and
  **`closedBuilds`** (closed build changes). The text output doesn't change. The three
  new commands take `--json` too.
- **Repo names Windows can't use as folders are refused:** reserved device names such
  as `con`, `nul` and `com1`, and a trailing `.`. `repo add` refuses them, and a
  `STATE.json` that names one can't make a build folder.
- **`daiku pr` reads at most 64 KB of a repo's PR template**, from the path it
  checked.

The desktop app's phase one is in `app/` (macOS, built from source). It isn't part of
this release.

## 0.8.0

A pull request template for `daiku pr`.

- **`daiku pr` builds its body from a PR template**: the repo's own
  `pull_request_template.md` (in `.github/`, the repo root or `docs/`), else the
  workspace's `build/05_ship/templates/pull-request.md`, else daiku's default. The
  ticket's links go where `{{links}}` is, or at the end. The workspace file is new
  in the build room, written by `daiku build new` and `daiku update`, and kept when
  you edit it.
- **`daiku pr --template`** prints the chosen template with the links in place (and
  with `--json`, its origin, path and body), and **`daiku pr --body-file <path>`**
  opens the pull request with the text you filled in, refreshing the links block.
  `daiku pr` now refuses an unknown flag or a second argument; both were ignored
  before. A repo template that is a symlink to a file outside the repo is ignored,
  with a warning, so a repo can't make the pull request carry another file.

Run `daiku update` in an existing workspace to add `build/05_ship/`, the new room that
holds the template and the ship guidance.

## 0.7.1

Remotes that can't leak their credentials.

- **`daiku repo add` refuses a password in a remote of any scheme**, not only
  `https://`. An `ssh://`, `git://` or `ftp://` remote with a password in its user
  part is refused, so the password never reaches the committed `REPOS.json`. A user
  with no password (`ssh://git@host/x`) and scp-style remotes (`git@host:org/x.git`)
  are accepted as before.
- **An `http(s)` remote with any user is refused, even when the URL is malformed.**
  A bare token in the user field, such as ` https://tok@host/x` (a leading space) or
  `https://tok@host name/x`, used to slip through because the URL didn't parse.
  `repo add` now refuses every `http(s)` remote that `repo list` would mask.
- **A remote holding an ASCII control character is refused**, tab, newline and CR
  included. A leading control character could hide a remote's scheme, and so its
  credentials, from both the check and the mask. A pasted remote with a trailing
  newline is refused too; git can't use one either.
- **Refusal messages mask credentials.** `invalid remote` and `remote helpers aren't
  allowed` show any userinfo after `://` as `***`, so a dash-led `ssh://` remote with
  a password prints as `-ssh://***@host/x`. That holds on the terminal, in `repo doctor --clone`'s
  report, and in the error `daiku-core` hands to other clients.
- **`repo list` masks more.** A stored remote whose scheme is hidden behind a `-`, a
  `helper::` prefix or a control character now shows its userinfo as `***`.
- **`repo doctor --clone` checks a remote before git runs.** A `REPOS.json` that
  arrives through a pull still loads, and its remotes list masked. But a remote that
  `repo add` would refuse is not cloned, and git never sees it.

`docs/migration.md` lists these as differences from the Go CLI, which accepts all of
these remotes.

## 0.7.0

Tagged, but published without binaries: the release notes held an example that
GitHub Actions took for a credential, so the build jobs never ran. Its changes ship in
0.7.1, unchanged.

## 0.6.0

Model routing that acts, and a `CLAUDE.md` that imports AGENTS.md.

- **`CLAUDE.md` imports AGENTS.md.** A new workspace's `CLAUDE.md` is the single line
  `@AGENTS.md`, so Claude Code loads AGENTS.md at the start of every session instead
  of being asked to read it. That loads the whole file, about 21 KB with every room
  present, each time. `daiku update` replaces an unedited `CLAUDE.md` and skips one
  you edited. A harness that doesn't expand `@` imports sees only that line.
- **A workflow rule routes model tiers to subagents.** AGENTS.md's `## Workflow
  rules` gains a rule: for a `fast` or `standard` task, when the session isn't on that
  tier's model, hand the work to a subagent on that model, briefed with the routing
  row's persona and `Read` and `Skip` lists. A subagent never runs `daiku gate`,
  `reopen`, `switch`, `change close`, `commit` or `pr`; it proposes, and the session
  runs them once you approve. `deep` tasks stay in the session, and the agent says so
  if the session isn't on the `deep` model. If a tier has no model mapped, or the
  harness can't set a subagent's model, the work stays in the session. `daiku update`
  adds the rule to an existing workspace.
- **New workspaces get a clearer `## Model routing` paragraph** and an intro that says
  `CLAUDE.md` imports AGENTS.md. Both are text you own, so `daiku update` leaves an
  existing workspace's as it is; edit yours by hand to match. To save usage, keep the
  session on your `standard` model and switch to the `deep` one for `deep` tasks.

## 0.5.0

Safer output from shared files, archived repos, and stricter checks on what a
workspace's files can make daiku do.

- **Printed text can't act on your terminal.** Text from workspace files (ticket
  titles, idea reasons, repo remotes and branches, paths, whole ADR, idea and source
  files) now shows control characters as visible escapes: ESC as `\x1b`, a carriage
  return as `\r`, NEL as `\u0085`, a bidi override as `\u202e`, and invisible tag
  characters as `\U000e0041`. Each byte that isn't valid UTF-8 shows as `\xNN`, where
  it used to be printed raw. Tabs, emoji and every script print as they are, and so do
  newlines in whole files. The files themselves keep their bytes, and `--json` output
  is unchanged. See
  [`docs/migration.md`](https://github.com/btdstudio/daiku/blob/v0.5.0/docs/migration.md#what-differs).
- **Archive a repo.** `daiku repo archive <name> [--reason <r>]` marks a repo in
  `REPOS.json` as archived, and `daiku repo unarchive <name>` makes it live again. An
  archived repo keeps its entry for its builds' history, but it's never cloned, and
  `build new`, `change new --repo` and `idea promote --repo` refuse new work on it.
  Existing builds on it still read and close. `repo list` shows the state, in text and
  in `--json` (`archived`, `archivedReason`). `repo doctor` skips what's expected of a
  retired repo, but still checks a checkout that's on disk for a changed remote. Older
  CLIs ignore the new fields.
- **Credentials in remotes are masked.** `repo doctor`'s remote-mismatch line and
  `repo list` replace the userinfo of an `http(s)://` remote with `***`, and do the
  same for other `scheme://` remotes that carry a password, so a token stored in a
  checkout's origin no longer reaches the terminal or CI logs. Comparison and cloning
  still use the real value.
- **Repo names in `REPOS.json` are checked when it's read.** A hand-edited name like
  `../outside` used to let `repo doctor --clone --into <dir>` clone outside `<dir>`.
  Now every command that reads the registry fails first, with
  `daiku: REPOS.json: invalid repo name "../outside" (…)`.
- **`--reason` stays on one line.** A reason with line breaks, given to `gate`,
  `reopen`, `change close` or `tickets unfreeze`, is folded to one line before it's
  stored, so it can't add a forged entry to `LOG.md` or the commit message. A reason
  that's only line breaks counts as missing.
- **A failed `repo` command no longer leaves `REPOS.json` half-written** when
  `.daiku/paths.json` is a symlink: both files are checked before either is written.
- **The desktop app's design** is in
  [`docs/app/design.md`](https://github.com/btdstudio/daiku/blob/v0.5.0/docs/app/design.md): Tauri 2 with a React frontend, a
  read-only viewer first.

## 0.4.0

Model tiers in a workspace's AGENTS.md, and the Rust CLI as its own reference.

- **Each routing row names a model tier.** The routing tables in AGENTS.md gain a
  `Model` column, giving every persona and activity a tier: `deep`, `standard` or
  `fast`. A new `## Model routing` section, after `## Tech stack & standards`, maps
  each tier to a model for your harness. It starts with `<FILL IN>` placeholders and
  an example line for Claude Code; it's yours to edit, and `daiku update` keeps it. A
  tier applies when an agent hands a phase to a subagent, or when you pick the model
  at the start of a phase. Reading AGENTS.md doesn't switch a session's model.
- **`daiku update` adds a missing section of yours.** An existing workspace gets
  `## Model routing` with its defaults on the next `update`, along with the new column.
  A section of yours that's present is still kept byte for byte. If you deleted
  `## Tech stack & standards`, `update` now puts its placeholder back; to opt out of a
  section, keep its heading and clear its text.
- **daiku no longer checks itself against the Go CLI.** CI checks the Rust CLI against
  its own fixture cases, and from this release on its behaviour may differ from the Go
  CLI's `v0.2.0`. Workspaces made by the Go CLI still work. See
  [`docs/migration.md`](https://github.com/btdstudio/daiku/blob/v0.4.0/docs/migration.md).
- **Docs match how releases ship:** the supported versions in `SECURITY.md`, a note
  that the PowerShell installer doesn't check checksums (with the checked route for
  Windows), and attestation checks pinned to the release workflow.

## 0.3.0

daiku is now written in Rust. This release replaces the Go CLI in this repository with
the Rust workspace, and brings in its history from `btdstudio/daiku-next`.

- **The same daiku.** Every Go command, verb, flag, output and exit code is ported. The
  Go CLI's golden fixture cases all pass against it on Linux, macOS and Windows.
  Workspaces made by the Go CLI work unchanged, and ticket hashes match Go's, so no
  ticket needs re-marking.
- **Install with one command.** Each release has a shell installer for macOS and Linux,
  and a PowerShell one for Windows, as well as an archive per platform with its
  checksum. See [`docs/migration.md`](https://github.com/btdstudio/daiku/blob/v0.3.0/docs/migration.md),
  which also covers moving from the Go binary.
- **Signed builds.** Every archive has a build attestation:
  `gh attestation verify <archive> --repo btdstudio/daiku`.
- **`--json` on every read command.** It writes one versioned document,
  `{"schema":1,"data":...,"warnings":[...]}`, or an error with exit 1. See
  [`docs/json.md`](https://github.com/btdstudio/daiku/blob/v0.3.0/docs/json.md). Since
  `0.3.0-alpha.3`:
  - `tickets`, `idea` and `repo` with `--json` and no verb return a `Usage` error;
  - `switch`'s listing comes from the core library;
  - a test checks each `--json` case against the Go CLI's case on the same inputs.
- **`go install` stops at `v0.2.0`.** This release has no Go module, so
  `go install github.com/btdstudio/daiku/cmd/daiku@latest` fails.
  `go install github.com/btdstudio/daiku/cmd/daiku@v0.2.0` still installs the last Go
  release.

See [`CHANGELOG.md`](https://github.com/btdstudio/daiku/blob/v0.3.0/CHANGELOG.md) for the alpha releases' details of the port.

## 0.3.0-alpha.3

Fixes to the `--json` contract that `0.3.0-alpha.2` shipped, before anything is built
on it. The contract stays `schema: 1`. It gains one member, and some field names and
one error kind are different, so a script written against alpha.2 may need updating.

- **Warnings are in the envelope.** A success is now
  `{"schema":1,"data":...,"warnings":[...]}`. `warnings` is always present, and holds
  what the text form prints to stderr as `warning: ...`. In alpha.2, `status --json`
  dropped the warning for a repo source whose explore phase is skipped. The error
  envelope is unchanged (ADR-0004, amended 2026-11-21).
- **A stray `--json` behaves as it does in Go.** In alpha.2, `--json` was removed from
  the arguments of every `tickets` and `repo` verb. So `daiku repo add --json …` and
  `daiku tickets new … --json` wrote files where Go stops with a usage error, and
  `switch <change> --json` failed where Go switches. Now only the read forms in spec
  R5 treat `--json` as the flag. Every other command sees its arguments as Go would.
  `source show <id> <extra>` and `adr show <n> <extra>` work again, as in Go.
- **Every failing read under `--json` writes the error envelope.** A usage error, or
  an id that doesn't parse, used to print text to stderr and leave stdout empty. It's
  now `{"schema":1,"error":{"kind":"Usage","message":...}}`, with the text the
  command prints without `--json` as `message`. `Usage` replaces alpha.2's
  `InvalidArgs`. Arguments the text form ignores, `--json` now ignores too, so
  `settings x --json` and `tickets check x --json` succeed as their text forms do.
- **Field names are camelCase everywhere,** as in Go's files. `noChanges`, and in
  `settings`' `effective`: `baseSource`, `sourceDir`, `adrDir` and `syncFile`. alpha.2
  wrote these in snake_case. The schemas in `docs/json-schema/` are regenerated.
- **Tested.** `fixtures/json-cases/` has 56 cases: a data case and an error case for
  every read form, all run in CI on Linux, macOS and Windows. A test checks that each
  case writes one envelope with the right exit code and nothing on stderr. Six new Go
  cases pin the stray-`--json` behaviour and `status`'s warning against the Go CLI.

**Installing from this release:** as for 0.3.0-alpha.2 below, with the tag
`v0.3.0-alpha.3`.

## 0.3.0-alpha.2

Full parity with the Go CLI plus `--json` on every read command, built from
`btdstudio/daiku-next` before it merges into `btdstudio/daiku`.

- **Every Go command is ported** and matches the Go CLI's behaviour. The 568 golden
  fixture cases were captured from the Go CLI, and all of them pass against it (Linux,
  macOS) and against the Rust CLI (Linux, macOS and Windows).
- **`--json` on every read command in spec R5.** `status` (and `status <plan-change>`),
  `switch` (listing), `settings`, `source list`/`show`, `adr list`/`show`,
  `idea list`/`show`, `tickets check`/`status`/`order`, `repo list`,
  `references check`, `env`, and `version` accept `--json` and emit one versioned
  envelope to stdout: `{"schema":1,"data":...}` on success, or
  `{"schema":1,"error":{"kind","message"}}` with exit 1 on failure. `data` is the
  serialised core read value (ADR-0004, R6).
- **Published schemas.** View and contract schemas are committed under
  `docs/json-schema/` and kept in step by a drift test (AC4).
- **Workspaces made by the Go CLI work unchanged.** File formats keep their meaning, and
  ticket hashes match Go's byte for byte, so no ticket needs re-marking.
- **Moving from the Go binary:** see
  [`docs/migration.md`](https://github.com/btdstudio/daiku-next/blob/v0.3.0-alpha.2/docs/migration.md).

**Installing from this release.** The repository is private until it merges, and the
install scripts below download without logging in, so use the archive download for now.
Download the archive for your platform with the GitHub CLI:

```sh
gh release download v0.3.0-alpha.2 -R btdstudio/daiku-next -p 'daiku-cli-<target>.*'
```

## 0.3.0-alpha.1

The first Rust prerelease of daiku, built from `btdstudio/daiku-next` before it merges
into `btdstudio/daiku`.

- **Every Go command is ported** and matches the Go CLI's behaviour. The 568 golden
  fixture cases were captured from the Go CLI, and all of them pass against it (Linux,
  macOS) and against the Rust CLI (Linux, macOS and Windows).
- **Workspaces made by the Go CLI work unchanged.** File formats keep their meaning, and
  ticket hashes match Go's byte for byte, so no ticket needs re-marking.
- **`--json` is not in this release.** It comes in a later alpha.
- **Moving from the Go binary:** see
  [`docs/migration.md`](https://github.com/btdstudio/daiku-next/blob/v0.3.0-alpha.1/docs/migration.md).

**Installing from this release.** The repository is private until it merges, and the
install scripts below download without logging in, so use the archive download for now.
Download the archive for your platform with the GitHub CLI:

```sh
gh release download v0.3.0-alpha.1 -R btdstudio/daiku-next -p 'daiku-cli-<target>.*'
```
