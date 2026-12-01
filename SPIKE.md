# Terminal engine spike: xterm.js in the daiku app

Throwaway. Branch `spike/terminal-engine`, never merged. It exists so N1 to N4
(see the functional spec) can be measured against native Ghostty.

## Build and open

```sh
cd apps/daiku-desktop
source ~/.nvm/nvm.sh && nvm use      # Node 26
npm ci
npm run tauri build -- --bundles app
open src-tauri/target/release/bundle/macos/daiku-spike.app
```

Open it from Finder or `open`, not from a terminal, so the PATH the shell gets is
the real one (the login shell must rebuild it from your profile).

- Own identity: product `daiku-spike`, id `com.btdstudio.daiku.spike`. Its view
  state lives in `~/Library/Application Support/com.btdstudio.daiku.spike/`, apart
  from your installed daiku, and both can run at once.
- The executable inside is still named `daiku-desktop`.
- First run shows the launch screen: open a workspace folder, then pick it in the
  rail. The terminal starts in that folder when it is first shown.

## What is implemented

- One login-shell PTY per open workspace root (`src-tauri/src/terminal.rs`),
  started lazily by `term_start`, only for a root that passes `refuse()`.
- `portable-pty` default prog (passwd shell, `-zsh` argv0), cwd = root,
  `TERM=xterm-256color`, `COLORTERM=truecolor`, `TERM_PROGRAM=daiku`.
- Output as raw bytes over a `tauri::ipc::Channel` (`InvokeResponseBody::Raw`).
- Coalescing: the first chunk after idle goes out at once; later chunks wait until
  4 ms after the previous send, up to 64 KiB per message.
- Flow control: the page acks each chunk after xterm parses it. The reader blocks
  at 100,000 unacked bytes and resumes below 10,000.
- Replay buffer: last 1.5 MB per session, sent on re-attach (page reload).
- Shell exit shows a notice; Enter starts a new shell.
- End: SIGHUP to the process group, SIGKILL after 400 ms, reap. Sessions end on
  `RunEvent::Exit` (Cmd+Q), when a root leaves the open set (`sync_sessions`,
  next to `sync_watchers`), and on `term_end`.
- Window: close (red button, Cmd+W) hides the window and still saves view state.
  Dock click shows it again. Cmd+Q quits and ends the shells.
  `backgroundThrottling: "disabled"` is set on the window (tauri-utils 2.10 and
  wry 0.57 support it; macOS 14+ only. The app's minimum is 13.3, where it is a
  no-op).
- xterm.js 6 with the WebGL addon (DOM renderer if the context is lost or WebGL
  fails), fit and unicode 11 addons. One instance per open workspace, mounted for
  the app's life, hidden (not unmounted) when inactive. Fit runs on show and on
  resize while shown, never while hidden. JetBrains Mono 12 px, loaded before the
  terminal is created. `macOptionIsMeta`, scrollback 10000, design-token colours.
- Terminal column between the rail and the viewer, in Split focus at the wide and
  folded folds (width at least 1000). The column is `minmax(380px, 40%)`.

## What is skipped

- The narrow layout, and the terminal in Board or Viewer focus (it stays mounted
  and hidden, so nothing is lost).
- No terminal header, tabs, search, links, or settings. No Ghostty config reading.
- Replay can cut an escape sequence in half at the buffer edge.
- No resize debounce beyond what fit does. No per-workspace restore of scrollback
  across an app quit (quit ends the shells).
- Paste goes through the Tauri clipboard plugin, not bracketed-paste tuning beyond
  what xterm does (`term.paste`).
- Nothing checks that an hour of Claude Code works: that is your test (step 4).

## Keys

Sent to the terminal: everything except the list below. Shift+Enter sends ESC CR
(`\x1b\r`), what Claude Code's `/terminal-setup` writes.

App shortcuts, never sent to the terminal:

| Key | Does |
| --- | --- |
| Cmd+Q | Quit, end all shells |
| Cmd+W | Hide the window (shells keep running) |
| Cmd+C | Copy the selection (nothing sent without one) |
| Cmd+V | Paste (xterm wraps it in bracketed paste when the program asks) |
| Cmd+Escape | Move focus out of the terminal, or back into it |
| Cmd+Shift+L | Start and stop the responsiveness logger |
| Any other Cmd chord | Swallowed (the menu bar keeps Cmd+M, Cmd+H and the rest) |

The macOS menu bar gets Cmd chords before the page does, so Cmd+Q, Cmd+W, Cmd+C
and Cmd+V reach the page only as menu actions. Cmd+A is the menu's Select All
(page selection), not the terminal's.

## CSP and capability changes

- CSP: none. The existing `default-src 'self'; ... style-src 'self' 'unsafe-inline';
  connect-src ipc: http://ipc.localhost` covers xterm's injected styles, the
  WebGL canvas, the bundled fonts and the channel fetches. (Checked by launching
  the built app: the shell started, so the webview created the terminal and
  invoked the session. Not checked: the console for CSP violations.)
- Capabilities (`src-tauri/capabilities/default.json`): added
  `clipboard-manager:allow-read-text` and `clipboard-manager:allow-write-text`.
  Everything else (the terminal commands) is app commands, which need no
  permission entry here.
- Config: window `backgroundThrottling: "disabled"`, product name and identifier
  (above).
- New crates: `portable-pty`, `libc`, `tauri-plugin-clipboard-manager`. New npm:
  `@xterm/xterm`, `@xterm/addon-webgl`, `@xterm/addon-fit`,
  `@xterm/addon-unicode11`, `@tauri-apps/plugin-clipboard-manager`.

## Measuring (N1 to N4)

Fixture, same for every column: one display and refresh mode, power adapter on,
no Low Power Mode, other apps quit, 90x30 cells, JetBrains Mono 12 px in Ghostty
too (for the test only), the same shell and prompt. Record the machine, macOS,
Ghostty and xterm.js versions, and the renderer (WebGL or DOM).

### N1 keystroke latency

1. Typometer (frarees fork, `xattr -dr com.apple.quarantine`; it needs screen
   recording and accessibility). Try detection on each target first.
2. Idle: 300 samples, synchronous mode, in Ghostty and in the daiku pane. Keep the
   median, p95, p99.
3. Loaded: repeat while `yes > /dev/null` runs in another tab or workspace.
4. Under one frame (16.7 ms at 60 Hz) is noise. If Typometer fails on a pane, use
   240 fps phone video, 20 presses per target, Ghostty first and last.

### N2 responsiveness under flood

1. `apps/daiku-desktop/scripts/spike/flood.sh` makes the two 100 MB files
   (plain, and long SGR-coloured lines) and prints the commands.
2. In the daiku window press Cmd+Shift+L (badge says recording), run
   `time cat <file>` in the daiku pane, press Cmd+Shift+L again. The badge and the
   console show p50, p95, p99 and max of the frame delta and the 10 ms timer
   drift. Bar: frame p99 under 50 ms. Click the badge to dismiss it.
   (`?perf=1` also starts it, but the built app has no URL bar.)
3. While it runs, scroll the viewer and type in the other panes.
4. `yes`, then Ctrl-C: output should stop within 200 ms.

### N3 throughput

In Ghostty and in the daiku pane: `time cat` of each flood file and
`time (yes | head -c 200M)`. Note whether the last line is on screen within 1 s
of the prompt returning. Optional: `vtebench` from alacritty.

### Hour of Claude Code

Real work in the daiku pane, once with fullscreen mode on and once off
(`CLAUDE_CODE_NO_FLICKER=1`, `/tui default`). Note by hand: flicker, scroll
jumps, broken redraw after resize, Shift+Enter, Option shortcuts, Cmd+C and
Cmd+V, mouse wheel and clicks, large pastes, IME if you use one, behaviour after
hiding and showing the window, behaviour when switching workspaces.

### N4 idle cost

1. Open the pane, run `claude`, leave it 5 minutes.
2. `apps/daiku-desktop/scripts/spike/idle-cost.sh 60` (Ghostty running too, same
   shell and `claude` idle in it). It sums CPU and RSS over the app and its
   WebKit helpers (matched by macOS's responsible pid) and Ghostty, and prints
   one `footprint` reading. Shells and `claude` inside are listed, not counted.
3. Repeat after the flood (settled memory), and after 10 hide and show cycles.
4. Energy Impact in Activity Monitor is the easy cross-check.

### Results

| Test | Ghostty | xterm.js (this spike) |
| --- | --- | --- |
| N1 idle latency p50 / p95 / p99 (ms) | | |
| N1 loaded latency p50 / p95 / p99 (ms) | | |
| N2 frame delta p50 / p99 / max under `cat` plain (ms) | n/a | |
| N2 frame delta p50 / p99 / max under `cat` SGR (ms) | n/a | |
| N2 timer drift p99 (ms) | n/a | |
| N2 Ctrl-C stops `yes` within (ms) | | |
| N3 `cat` plain 100 MB (s) | | |
| N3 `cat` SGR 100 MB (s) | | |
| N3 `yes \| head -c 200M` (s) | | |
| N3 last line within 1 s of prompt | | |
| N4 idle CPU avg (%) | | |
| N4 idle RSS avg (MiB) | | |
| N4 footprint (MB) | | |
| N4 RSS after flood (MiB) | | |
| N4 RSS after 10 hide/show (MiB) | | |
| Claude Code, fullscreen on: problems | | |
| Claude Code, fullscreen off: problems | | |
| Side by side feels the same? | | |

## Tunables

`COALESCE`, `MAX_CHUNK`, `HIGH_WATER`, `LOW_WATER` and `REPLAY_CAP` are consts at
the top of `apps/daiku-desktop/src-tauri/src/terminal.rs`. If `cat` is slow,
raise the watermarks first (the ack round trip can leave the pipe idle).

## Tests

`cargo test` in `src-tauri` has four session tests (output and exit code, input
round trip and process-group kill, the high watermark, replay). `npm test` covers
the key mapping and the percentile maths.
