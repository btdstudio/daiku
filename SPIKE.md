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

1. `apps/daiku-desktop/scripts/spike/latency.sh --label <name>`, from a Ghostty
   window that isn't the target. In the target, run
   `printf '\e[2 q\e[?12l'; cat >/dev/null` first (steady cursor, tty echo; the `?12l` is needed in the daiku pane or xterm.js keeps blinking). The
   script's header has the details. It replaces Typometer (no Java), so name it
   in the ADR. One sample is only as precise as one display frame.
2. Idle: 300 samples, in Ghostty and in the daiku pane. Keep the
   median, p95, p99.
3. Loaded: repeat while `yes` runs, printing, in a hidden tab (Ghostty) or
   workspace (daiku). The spec's load is another program flooding output, so
   don't redirect it. Run one `yes` at a time.
4. Under one frame (16.7 ms at 60 Hz) is noise. If the tool fails on a pane, use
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

In Ghostty and in the daiku pane: `time cat` of each flood file. Note whether the
last line is on screen within 1 s of the prompt returning. `yes | head -c` was
dropped: 200 MiB of 2-byte lines is 105 million scrolls, and Ghostty had not
finished after 85 s (the laptop fans ran), so it measures line scrolling, not
throughput. Optional: `vtebench` from alacritty.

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

**Variants** (N3 `time cat`, 100 MB; Ghostty 0.313 s plain, 0.495 s SGR):

| Variant | plain (s) | SGR (s) | vs Ghostty | N1 loaded p50 / p95 / p99 (ms) |
| --- | --- | --- | --- | --- |
| baseline (100000 / 10000) | 6.781 | 6.741 | 21.7x / 13.6x | 33.4 / 40.5 / 42.4 (3 runs) |
| V1 (1000000 / 250000) | 1.510 | 1.288 | 4.8x / 2.6x | |
| V2 (4000000 / 1000000) | 1.835 | 1.540 | 5.9x / 3.1x | |
| V3 (1000000 / 250000, chunk 262144) | 1.337 | 1.174 | 4.3x / 2.4x | 54.0 / 69.9 / 80.2 (1 run) |
| baseline settings, same window 1448x480 (control, label `daiku-base-loaded-ctrl`) | | | | 34.3 / 42.0 / 44.0 (1 run) |
| V3 idle, same window (control, label `daiku-v3-idle-1`) | | | | 26.1 / 33.6 / 38.3 (1 run, no load) |
| H (V3 settings plus hidden pause) | 1.334 | 1.204 | 4.3x / 2.4x | 22.1 / 30.3 / 30.7, 22.3 / 29.7 / 36.7 (2 runs) |

The 2x limit is 0.63 s plain and 1.0 s SGR.

| Test | Ghostty | xterm.js (this spike) |
| --- | --- | --- |
| N1 idle latency p50 / p95 / p99 (ms), 2 x 300, 120 Hz ProMotion | 26.8 / 39.0 / 39.8, 26.5 / 38.9 / 39.8 | 25.6 / 33.2 / 38.6, 26.2 / 34.2 / 39.6 |
| N1 loaded latency p50 / p95 / p99 (ms), `yes` printing in a hidden tab or workspace | 23.6 / 29.5 / 35.8, 25.1 / 29.5 / 37.0, 24.6 / 28.3 / 36.8, 24.4 / 27.9 / 37.6 (4 runs; 3 and 4 bracket daiku run 3) | 33.7 / 39.4 / 42.2, 33.3 / 41.1 / 42.7, 33.1 / 41.1 / 42.3 (3 runs) |
| N2 frame delta p50 / p99 / max under `cat` plain (ms) | n/a | 17 / 18 / 19 (run order assumed: plain first) |
| N2 frame delta p50 / p99 / max under `cat` SGR (ms) | n/a | 17 / 18 / 23 |
| N2 timer drift p99 (ms) | n/a | 3 (max 9) |
| N2 viewer scroll during both floods | n/a | no stutter (by eye; typing in other panes not reported) |
| N2 Ctrl-C stops `yes` within (ms) | | stopped immediately (by eye, not timed) |
| N3 `cat` plain 100 MB (s) | 0.313 | 6.781 (21.7x) |
| N3 `cat` SGR 100 MB (s) | 0.495 | 6.741 (13.6x) |
| N3 `yes \| head -c 209715200` (s) | dropped: not finished in 85 s | not run |
| N3 last line within 1 s of prompt | | yes (plain.txt; the screen kept up, so the `time` figure is the real delay) |
| N4 baseline, no session (60 s): CPU % / RSS MiB / footprint MB | n/a | 0.0 / 280.5 / 191 (second reading after a relaunch: 0.0 / 281.0 / 191; the first printed the Dirty column, 187, by mistake) |
| N4 idle CPU avg (%) | 0.2 | 0.0 (claude idle 5+ min) |
| N4 idle RSS avg (MiB) | 90.4 | 341.6 (+61.1 over baseline) |
| N4 footprint (MB) | 88 to 141 | 172 (-19 vs baseline; WebContent footprint swings 114 to 180 MB on its own; see the N4 notes under variant H for why footprint, not RSS, is the figure) |
| N4 RSS after flood (MiB) | n/a | 375.8 (+95 over baseline; footprint 240 MB; app relaunched, new pid) |
| N4 RSS after 10 hide/show (MiB) | n/a | 389.6 (+109 over baseline; footprint 216 MB; CPU 0.0%) |
| Claude Code, fullscreen on: problems | | none noticed (about 1.5 h of real daiku work in the pane; the person's summary, not a per-feature checklist, and fullscreen on/off was not split) |
| Claude Code, fullscreen off: problems | | see the row above (not split) |
| Side by side feels the same? | | |

**Variant H** (V3 settings plus the hidden-session pause), against Ghostty:

| Test | Ghostty | xterm.js, variant H |
| --- | --- | --- |
| N1 loaded latency p50 / p95 / p99 (ms), `yes` in a hidden workspace | 24.4 / 28.8 / 36.8 (mean of the 4 runs above; p50 23.6 to 25.1, p95 27.9 to 29.5) | 22.1 / 30.3 / 30.7, 22.3 / 29.7 / 36.7 (2 runs of 30 samples, not 300). Within one frame at p50 and p95, but provisional: see the bug note below |
| N2 frame delta p50 / p95 / p99 / max, `cat` plain with `yes` hidden (ms) | n/a | 17.0 / 19.0 / 21.0 / 25.0, none over 50 ms: pass |
| N2 frame delta, `yes` off (ms) | n/a | 17.0 / 18.0 / 20.0 / 47.0, none over 50 ms: pass (the 47 ms max is one frame) |
| N2 timer drift p99 / max (ms) | n/a | 8 / 10 with `yes`, 7 / 11 without |
| N2 Ctrl-C stops `yes` | | stopped immediately (by eye, not timed) |
| N3 `cat` plain / SGR 100 MB (s) | 0.313 / 0.495 | 1.334 / 1.204 (4.3x / 2.4x): still over the 2x bar |
| Hidden `claude` printing every second for 30 s | | intact and still printing on show |
| Hidden 100 MB `cat`, over the 8 MiB cap | | reset and replay on show, last line visible at once, prompt normal |
| N4 idle: CPU % / footprint MB | 0.2 / 141 | 0.0 / 175 |
| N4 after hidden flood: CPU % / footprint MB | 0.2 / 140 | 0.1 / 223 (222 on a second reading) |
| N4 after 10 hide and show: CPU % / footprint MB | 0.2 / 143 | 0.0 / 227 |

N4 reading notes:

- Footprint is the memory the app owns. Use it, not RSS. RSS read 308, 567 and
  579 MiB across the three rows, but `vmmap` on WebContent showed WebKit Malloc
  at 236 MB resident and only 69 MB dirty (freed pages the OS had not taken
  back), plus 520 MB of shared read-only library pages that the 280 MiB
  baseline also counts. This replaces the earlier note to use RSS.
- Settled cost: 227 MB is +36 MB over the 191 MB no-session baseline and +84 MB
  over Ghostty, under the 150 MB bar.
- WebContent's peak footprint was 366 MB during the flood, then fell to 172 MB.
  Ghostty stays near 140 MB. Say so in the ADR.
- The app process stays at 22 to 25 MB, so the 8 MiB hidden queue is not a cost.

Bug found in review (2026-12-02, after these runs): a session flooding while
shown stayed blocked at the high watermark after it was hidden, because the
reader's wait ignored `hidden`. So the hidden `yes` in the N1 runs above was
probably paused, and the hidden-flood checks may have been too. Fixed in
`read_loop`, with the test `hiding_a_session_blocked_at_the_high_water_unblocks_it`.
Rerun on the fixed build, 300 samples each, `yes` checked running (77% CPU,
app backend 53%): `daiku-h2-loaded-1` 24.6 / 31.1 / 33.6, `-2` 23.0 / 29.9 /
33.6. Pass (limits 32.7 / 37.1).

Open: N3 is the one must bar still missed (4.3x plain, 2.4x SGR against 2x).
Tuning has flattened (V1 to V3), so the remaining gap is parse and render speed
in xterm.js, not delivery.

## Tunables

`COALESCE`, `MAX_CHUNK`, `HIGH_WATER`, `LOW_WATER` and `REPLAY_CAP` are consts at
the top of `apps/daiku-desktop/src-tauri/src/terminal.rs`. The first four are
defaults (the values the first measurements used) that env vars override, read
once at startup, so a variant needs no rebuild:

```sh
open --env DAIKU_SPIKE_HIGH_WATER=1000000 --env DAIKU_SPIKE_LOW_WATER=250000 \
  apps/daiku-desktop/src-tauri/target/release/bundle/macos/daiku-spike.app
```

Names: `DAIKU_SPIKE_HIGH_WATER`, `_LOW_WATER`, `_MAX_CHUNK` (bytes), `_COALESCE_MS`.
The app logs the values it uses to stderr at the first session start.

Why watermarks first: the reader blocks at 100 KB and resumes at 10 KB, with
64 KB chunks, so about one chunk is in flight and the pipe waits for each ack.
Both flood files took the same 6.7 s (about 15.5 MB/s, about 4.2 ms per chunk)
whatever their parse cost, which points at that round trip. Bigger watermarks
keep several chunks in flight.

Variants to run (one at a time, the full N2/N3 `cat` pair and N1 loaded for each):

| Variant | HIGH_WATER | LOW_WATER | Other |
| --- | --- | --- | --- |
| baseline (the table above) | 100000 | 10000 | |
| V1 | 1000000 | 250000 | |
| V2 | 4000000 | 1000000 | |
| V3 | 1000000 | 250000 | `DAIKU_SPIKE_MAX_CHUNK=262144` |

Watch for the trade: a faster flood also parses faster in a hidden workspace,
which can raise the loaded-latency p95 (the page's main thread is shared). If
throughput improves and loaded latency worsens, that is a finding for the ADR,
not a pass.

## Hidden-session pause (variant H)

Why: V3 made `cat` 5x faster but raised loaded typing latency (p50 34 to 54 ms),
because a flooding hidden workspace is parsed by the same webview main thread.
Fix: a workspace whose terminal is not shown is not sent output.

- The page calls `term_set_hidden` when a terminal's active flag changes
  (`controller.ts` `setActive`). Hidden covers an unselected workspace and the
  terminal column being off screen (Board or Viewer focus).
- Backend (`terminal.rs`): while hidden the sender sends nothing, and the reader
  keeps reading (the program is never blocked) and queues output in order, up to
  `DAIKU_SPIKE_HIDDEN_CAP` (8 MiB). Past it the queue is dropped and an overflow
  flag set.
- On show: the queue is flushed in order. After an overflow the page gets an
  in-band reset (`ESC c`) and then the replay buffer (last 1.5 MB), so a big
  hidden flood costs only a repaint. The replay can cut an escape sequence at its
  start, and scrollback older than the replay is lost after an overflow.
- `DAIKU_SPIKE_HIDDEN_PAUSE=0` turns it off, so the same build gives both columns.
- Known costs: with no flow control while hidden, a hidden flood runs the reader
  thread flat out (one core, Rust side). The flush on show is not paced.

Run (launch with the V3 settings plus the pause, which is on by default):

```sh
open --env DAIKU_SPIKE_HIGH_WATER=1000000 --env DAIKU_SPIKE_LOW_WATER=250000 \
  --env DAIKU_SPIKE_MAX_CHUNK=262144 \
  apps/daiku-desktop/src-tauri/target/release/bundle/macos/daiku-spike.app
```

1. N1 loaded as before (`yes` in a second workspace, steady cursor in the first),
   twice, labels `daiku-h-loaded-1` and `-2`. Pass: within one frame (8.3 ms) of
   Ghostty loaded (p50 24.4, p95 28.8), or at least back to the baseline's 34 / 42.
2. Switch to the `yes` workspace after a minute: it should repaint (a screen of
   `y`, a prompt after Ctrl+C) and not freeze.
3. Hide a workspace running `claude` or a build, wait, show it: the screen should
   match what a shown one would have. Look for a broken redraw after an overflow.
4. N4 idle cost again with the pause on (the reader runs unthrottled while hidden).

## Tests

`cargo test` in `src-tauri` has four session tests (output and exit code, input
round trip and process-group kill, the high watermark, replay). `npm test` covers
the key mapping and the percentile maths.
