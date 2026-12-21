# daiku app

> **Work in progress.** Nothing is released: the daiku releases ship only the CLI.
> Build from source only to work on the app.

The daiku app is a desktop window onto a daiku workspace. It reads the same folders
the CLI does, through the `daiku` sidecar, and shows what the CLI's `--json` shows. See
[docs/app/design.md](../../docs/app/design.md) for what the app is meant to become.

The app is Go on Wails v3 (ADR-0023), around a Vite, React and TypeScript frontend. It
is part of the repo's Go module: the backend is `main.go` and `backend/`, and Go embeds
the built page from `dist/`. There is no cgo and no Rust. The CLI's releases don't
build or ship it.

## Prerequisites

- macOS 13.3 or later. macOS is the only platform that runs the app. Windows compiles
  in CI, but the app isn't run or packaged there yet. The terminal there is planned on
  ConPTY: see [Windows in the design](../../docs/app/design.md#windows-designed-not-yet-run).
- Go, at the version `go.mod` names. No Xcode is needed.
- node 26 and npm 11, as `.nvmrc` says. Vite needs node 20.19 or 22.12 at least; an
  older node fails at `npm run dev` with an error about `styleText`. With nvm, run
  `nvm use` here (or `nvm install` first).

## Build and run

Go embeds `dist/`, so build the page first, from this folder:

```sh
npm ci
npm run build
```

Always name the Go packages `./apps/daiku-desktop` and `./apps/daiku-desktop/backend/...`.
`./apps/daiku-desktop/...` reaches `node_modules`, which holds a Go package.

**Dev loop.** Run `npm run dev` in one shell. In another, from the repo root:

```sh
CGO_ENABLED=0 go build -o daiku ./apps/daiku
DAIKU_BIN="$PWD/daiku" DAIKU_APP_DEV_URL=http://localhost:1420 CGO_ENABLED=0 go run -tags purego ./apps/daiku-desktop
```

- `go run` has no `daiku` beside the app, so `DAIKU_BIN` must name a built one, as an
  absolute path.
- Without `DAIKU_APP_DEV_URL`, the app serves the embedded `dist/`.
- `DAIKU_APP_DEV_URL` is ignored in `production` builds (the bundle and the check script).
- Dev serves no CSP: Vite's React preamble is an inline script. `npm run dev` strips
  the CSP meta from `index.html`; the built page keeps it.
- HMR is best effort. Vite's client falls back to a direct socket.

**Bundle.** From this folder, `../../scripts/bundle-macos.sh` builds the page, the app and
the `daiku` sidecar into `apps/daiku-desktop/build/macos/daiku.app`. It is unsigned.
On first launch, use Open Anyway, as in First launch below.

- To build the app binary alone, use `CGO_ENABLED=0 go build -tags purego,production -o
  daiku-desktop ./apps/daiku-desktop`. Use `production` for any build you run as an
  app. Without it, Wails turns on the Web Inspector and loads the page from
  `FRONTEND_DEVSERVER_URL` when set.
- Measure bundle: `../../scripts/bundle-macos.sh --measure` adds the `measure` tag and
  writes to the same `build/macos/daiku.app`. Set `VITE_DAIKU_MEASURE=1` for the
  frame-time probe. Never ship it: `scripts/measure.sh` rebuilds the default bundle
  last, and `scripts/check-no-probe.sh [binary]` checks that a default build holds no
  probe.
- Purego check: `scripts/purego-check.sh [--cgo] [--launches N]` builds a `check` build,
  streams 100 MiB with credit, probes that the CSP blocks an inline script, checks
  the navigation guard (a navigation to https://example.com/ is refused), and
  cold-launches the app 50 times (or N). Run it on a Mac with an awake display. `--cgo`
  builds with cgo instead, the fallback if purego fails.

**Checks.** The App workflow runs these. From this folder:

```sh
npm run gen:types   # writes src/generated/ from docs/json-schema/
npx tsc -b
npm run lint
npm test
npm run build
```

From the repo root, with the page built:

```sh
export CGO_ENABLED=0
gofmt -l apps/daiku-desktop/*.go apps/daiku-desktop/backend     # prints nothing
go vet -tags purego ./apps/daiku-desktop ./apps/daiku-desktop/backend/...
go tool staticcheck -tags purego ./apps/daiku-desktop ./apps/daiku-desktop/backend/...
go test -tags purego ./apps/daiku-desktop ./apps/daiku-desktop/backend/...
```

CI also vets and lints the `purego,check` and `purego,measure` tags, and tests
`purego,measure`.

## First launch

The app isn't signed. The first time you open it, macOS blocks it. Open System
Settings, go to Privacy & Security, and choose Open Anyway next to daiku. Then click
"Open workspace…" and pick a workspace folder.

## macOS floor

`LSMinimumSystemVersion` in `../../scripts/bundle-macos.sh` is `13.3`. Tailwind v4
needs Safari 16.4 or later ([Tailwind's compatibility notes](https://tailwindcss.com/docs/compatibility)).
[Tauri's webview versions page](https://v2.tauri.app/reference/webview-versions/) lists
macOS 13.3 with WebKit 615.1.26.11.22, which is Safari 16.4. So 13.3 meets the floor
and stays. Checked on 2026-11-23.

## App icon

- `app-icon.svg` is the source of truth: the btdstudio simple mark on the macOS icon
  grid, made from the btdstudio logo kit. The kit isn't needed to regenerate.
- Edit the SVG, then run these from this folder (macOS only; `sips` and `iconutil` ship
  with macOS):

```sh
sips -s format png app-icon.svg --out app-icon.png
mkdir icon.iconset
for s in 16 32 128 256 512; do
  sips -z $s $s app-icon.png --out icon.iconset/icon_${s}x${s}.png
  sips -z $((s * 2)) $((s * 2)) app-icon.png --out icon.iconset/icon_${s}x${s}@2x.png
done
iconutil -c icns icon.iconset -o icon.icns
rm -r icon.iconset
```

- Commit `app-icon.png` and `icon.icns`. `../../scripts/bundle-macos.sh` copies `icon.icns`
  into the bundle.
- A Windows `.ico` is for later packaging: make it from `app-icon.png`.

## Measurements

The measure scripts measure the Go app. The Tauri app was removed in S-0068. The Tauri
rows below are its earlier recorded runs, and commit `feafe0ad` reproduces them. Each
Go row also gives a fresh Tauri figure, measured the same day from that commit, the
last one where the Tauri app runs (S-0066 moved the page to the Go backend).

To measure Tauri again, use that commit's own scripts:

```
git worktree add --detach <dir> feafe0ad
cd <dir>/apps/daiku-desktop && npm ci && npm run measure -- <workspace>
```

For the terminal measurements, build a default Tauri app in that worktree with
`npm run tauri build -- --bundles app`. Run `scripts/terminal/probe.sh <workspace>`
there for frame times.

Targets come from the architecture: a cold start of 2 s and a watcher delay of 1 s.
A median worse than twice its target is called out here.

| What | Method | Machine | Date | Result | Target |
|---|---|---|---|---|---|
| Cold start, Tauri (median of 5) | Release `.app` built with `--features measure`; time from just before launching the binary to the app printing `ready <ms> raf` once the first `status` data is rendered in a painted frame, with the workspace named by `DAIKU_APP_MEASURE_ROOT`. Runs: 551, 344, 333, 334, 349 ms | macOS 27.2.1, Apple M4 | 2026-11-28 | 344 ms | 2 s |
| Watcher delay, Tauri (median of 10) | `src-tauri/examples/watch_probe.rs` at `feafe0ad` (`notify`, recursive) on a copy of the workspace; `daiku gate` and `daiku reopen` alternate, 2 s apart; time from just before the command runs to the probe's `event` line. Runs: 25, 19, 17, 18, 20, 20, 20, 20, 17, 17 ms | macOS 27.2.1, Apple M4 | 2026-11-28 | 19 ms | 1 s |
| `.app` size, Tauri | `du -sk` of `daiku.app`: default build 15828 KB, measure build 15824 KB | macOS 27.2.1, Apple M4 | 2026-11-28 | 15.5 MB | none |
| Cold start, Go (median of 5) | `../../scripts/bundle-macos.sh --measure` bundle; same method as the Tauri row. Runs: 709, 381, 358, 363, 431 ms | macOS 27.3, Apple M4, built-in display at 120 Hz | 2026-12-20 | 381 ms (Tauri 373 ms, +2%) | 2 s |
| Watcher delay, Go (median of 10) | `backend/watchprobe` (`fsnotify`, raw, no debounce) on a copy of the workspace; same method as the Tauri row. Runs: 14, 14, 13, 15, 13, 14, 14, 14, 14, 15 ms | macOS 27.3, Apple M4, built-in display at 120 Hz | 2026-12-20 | 14 ms (Tauri 24 ms, -42%) | 1 s |
| `.app` size, Go | `du -sk` of `build/macos/daiku.app`, default build 28032 KB, measure build 28052 KB | macOS 27.3, Apple M4, built-in display at 120 Hz | 2026-12-20 | 27.4 MB (Tauri 22.9 MB) | none |

No median is over twice its target. The watcher delay is timed from just before
`daiku gate` runs. This is the raw watcher; the production watcher (S-0019) adds its own
debounce on top. The bundle includes every subset of the Inter and JetBrains Mono fonts.

To measure again: `npm run measure -- <path to a daiku workspace>`. It measures the
Go app. It reads that workspace and changes only a copy of it.

- The Go measure build is `../../scripts/bundle-macos.sh --measure`, at `build/macos/daiku.app`.
- The watcher probe is `backend/watchprobe` (`fsnotify`) for Go. The Tauri baseline
  used `src-tauri/examples/watch_probe.rs` at `feafe0ad` (`notify`). Both time the raw watcher.
  The app's in-view delay is about the raw delay plus 150 ms (the `Debounce` in
  `internal/watch`), plus the page's render.

- Each cold-start run is capped at 10 s.
- A run fails with a message if no frame paints (display asleep or locked): `ready <ms> timer`, or no `ready`.
- `scripts/cold-start.test.sh` checks the script's failure paths. The App workflow runs it.

The production watcher's figure (S-0019 AC1: `daiku gate` to the visible update,
target 1 s) is **unverified** as of 2026-11-24: it needs a release `.app` with a
window open and a person watching the view change, which a terminal-only
environment (macOS 27.2.1, Apple M4) cannot do. The method for that run: build the
Go bundle with `../../scripts/bundle-macos.sh`, open a workspace at a plan phase awaiting
approval, run `daiku gate <phase> await-approval`, and time from the command's exit
to the status bar and the views showing the new gate state; 10 runs, median. Until
then the raw-watcher row above stays the recorded baseline, and it bounds the event
side: the 150 ms debounce, the IPC round trip and the refetch are what remain.

### Terminal measurements

These check the built terminal pane against Ghostty (N1 to N4 of the terminal spec).
A person runs them: they need a display, Accessibility and Screen Recording
permissions, and Ghostty open beside the app. A miss is recorded below as a finding
and does not fail a PR. The spike's numbers are in ADR-0013 (`plan/04_architecture/adr/0013-daiku-app-s-terminal-engine-is-xterm-js.md` in the workspace).

Run conditions:

- The app is frontmost for every run (WebKit may slow frame callbacks in the background).
- Pane: 1448x480, JetBrains Mono 12px, as in the spike. Record the machine model, macOS and display refresh rate.
- The N1 bar is one display frame: 8.3 ms at 120 Hz, 16.7 ms at 60 Hz. State which applies.
- Use a default bundle (`../../scripts/bundle-macos.sh`, at `build/macos/daiku.app`) for latency, flood and idle cost. Only the probe needs a measure build. For the Tauri baseline, use a default build in the `feafe0ad` worktree.
- Re-measure Ghostty in the same session as both apps, on the same Mac. Don't reuse an old Ghostty figure.
- Compare footprint, not RSS (ADR-0013). Record RSS beside it.

`scripts/terminal/latency.sh [--samples N] [--label NAME] [--csv FILE] [--delay SECONDS]` (N1, keystroke latency):

- Run it from a Ghostty window that is not the target. That terminal needs Accessibility and Screen Recording.
- In the target, run `printf '\e[2 q'; cat >/dev/null` in Ghostty, or `printf '\e[2 q\e[?12l'; cat >/dev/null` in the daiku pane (steady cursor, no blink).
- Click the target during the countdown, then leave keyboard and mouse alone. Defaults: 300 samples, 5 s delay.
- Output: p50 and p95 per label. Bar: each within one frame of Ghostty's.
- Run it idle, and again with `yes` running in a hidden workspace (two workspaces open in the default build).

`scripts/terminal/flood.sh [dir]` (N2, throughput):

- Writes a 100 MB plain file and a 100 MB colour file, and prints the `time cat` commands.
- Run each 3 to 5 times in the pane and in Ghostty. Record the median, Ghostty's time and the ratio. For the Go app, record Tauri's time and ratio too.
- Bar: no slower than 1.4 s plain and 1.3 s coloured. Ghostty's and Tauri's times and the ratios are recorded, not gated.
- Ctrl+C during `yes`: output must stop within 200 ms.

`scripts/terminal/probe.sh <workspace> [--no-build]` (N2, frame times):

- Builds a measure build with the probe and runs it on the workspace with `DAIKU_APP_MEASURE_STAY=1`. That is `VITE_DAIKU_MEASURE=1 ../../scripts/bundle-macos.sh --measure`. It stays up after `ready`. Needs a terminal for stdin.
- Press Enter in that terminal to start recording, click daiku, run a `cat` flood while scrolling the ticket list, press Ctrl+C in the pane, then press Enter again to stop.
- Output on stdout, saved to a log it names: `probe frame n= p50= p95= p99= max= over50ms=`, a `probe timer` line and `probe bar frame p99 < 50 ms: PASS|FAIL`. Bar: frame p99 under 50 ms.
- The bundle is then a measure build at `build/macos/daiku.app`. Rebuild the default with `../../scripts/bundle-macos.sh`.
- A default build holds no probe: `scripts/check-no-probe.sh [binary]` checks the frontend bundle, and the binary if given (a Go binary is also searched for the Go measure names).

`scripts/terminal/idle-cost.sh <seconds> [daiku-path-substring] [ghostty-comm]` (N4, idle cost):

- Start `claude` idle in the pane. Run for 300 s. The default match is `daiku.app/Contents/MacOS/`, checked by `scripts/terminal/idle-cost.test.sh`. Both apps' bundles match it, so run one app at a time.
- Output: CPU and RSS averages per app, then a closing footprint reading. Footprint is the figure to use (N2 memory). Record RSS beside it.
- Compare with the app with no session on the same build. Bar: added CPU under 1% and added footprint under 150 MB.

Results:

| What | App | Method | Machine | Pane and font | Date | Result | Target |
|---|---|---|---|---|---|---|---|
| N1 keystroke latency, idle | Tauri | `latency.sh`, 300 samples, app and Ghostty | Mac16,1 (Apple M4), macOS 27.2.1, built-in display at 120 Hz; Ghostty 1.4.0, xterm.js 6.0 | about 102x70 cells (approximate), JetBrains Mono 12px | 2026-12-05 | daiku p50 28.4, p95 41.4 ms; Ghostty p50 27.8, p95 39.0 ms; +0.6 and +2.4 ms. Pass | p50 and p95 within one frame of Ghostty (8.3 ms at 120 Hz, 16.7 ms at 60 Hz) |
| N1 keystroke latency, idle | Go | as the Tauri row | Mac16,1 (Apple M4), macOS 27.3, built-in display at 120 Hz; Ghostty 1.4.0 | 720x925 pt window | 2026-12-20 | p50 21.0, p95 33.5 ms; Ghostty (714x925 pt) p50 27.0, p95 29.6 ms; -6.0 and +3.9 ms. Tauri p50 26.9, p95 35.8 ms. Pass | p50 and p95 within one frame of Ghostty (8.3 ms at 120 Hz, 16.7 ms at 60 Hz) |
| N1 keystroke latency, `yes` in a hidden workspace | Tauri | `latency.sh`, 300 samples, default build, two workspaces open | Mac16,1 (Apple M4), macOS 27.2.1, built-in display at 120 Hz; Ghostty 1.4.0, xterm.js 6.0 | about 102x70 cells (approximate), JetBrains Mono 12px | 2026-12-05 | p50 27.5, p95 39.3 ms; -0.3 and +0.3 ms against Ghostty idle. Pass | as above |
| N1 keystroke latency, `yes` in a hidden workspace | Go | as the Tauri row | Mac16,1 (Apple M4), macOS 27.3, built-in display at 120 Hz; Ghostty 1.4.0 | 720x925 pt window | 2026-12-20 | p50 18.5, p95 26.6 ms; -8.5 and -3.0 ms against Ghostty idle. Tauri p50 24.6, p95 33.0 ms. Pass | as above |
| N2 throughput, plain 100 MB | Tauri | `time cat`, median of 5; Ghostty's time and ratio recorded | Mac16,1 (Apple M4), macOS 27.2.1, built-in display at 120 Hz; Ghostty 1.4.0, xterm.js 6.0 | about 102x70 cells (approximate), JetBrains Mono 12px | 2026-12-05 | 1.219 s (runs 1.187 to 1.251). Ghostty 0.382 s, ratio 3.2x. Pass | 1.4 s |
| N2 throughput, plain 100 MB | Go | as the Tauri row | Mac16,1 (Apple M4), macOS 27.3, built-in display at 120 Hz; Ghostty 1.4.0 | 720x925 pt window | 2026-12-20 | 1.419 s (runs 1.400 to 1.441). Ghostty 0.374 s, ratio 3.8x. Tauri 1.393 s, ratio 1.02x. Miss by 19 ms, accepted for v1 | 1.4 s |
| N2 throughput, coloured 100 MB | Tauri | as above | Mac16,1 (Apple M4), macOS 27.2.1, built-in display at 120 Hz; Ghostty 1.4.0, xterm.js 6.0 | about 102x70 cells (approximate), JetBrains Mono 12px | 2026-12-05 | 1.269 s (runs 1.250 to 1.301). Ghostty 0.568 s, ratio 2.2x. Pass | 1.3 s |
| N2 throughput, coloured 100 MB | Go | as the Tauri row | Mac16,1 (Apple M4), macOS 27.3, built-in display at 120 Hz; Ghostty 1.4.0 | 720x925 pt window | 2026-12-20 | 1.282 s (runs 1.268 to 1.299). Ghostty 0.529 s, ratio 2.4x. Tauri 1.288 s, ratio 1.00x. Pass | 1.3 s |
| N2 frames and Ctrl+C | Tauri | `probe.sh` over 100.8 s while both floods ran and the ticket list scrolled; Ctrl+C on `yes` | Mac16,1 (Apple M4), macOS 27.2.1, built-in display at 120 Hz; Ghostty 1.4.0, xterm.js 6.0 | about 102x70 cells (approximate), JetBrains Mono 12px | 2026-12-05 | frame n=6043, p50 17.0, p95 18.0, p99 23.0, max 59.0 ms, 1 frame over 50 ms; timer drift p99 7.0 ms. Ctrl+C on `yes`: output stopped at once, by eye. Pass | frame p99 under 50 ms; output stops within 200 ms |
| N2 frames and Ctrl+C | Go | as the Tauri row | Mac16,1 (Apple M4), macOS 27.3, built-in display at 120 Hz; Ghostty 1.4.0 | 720x925 pt window | 2026-12-20 | frame n=5157, p50 17.0, p95 18.0, p99 18.0, max 36.0 ms, none over 50 ms; timer p99 6.0 ms. Tauri frame p99 18.0 and 20.0 ms (two recordings). Ctrl+C on `yes`: output stopped at once, by eye. Pass | frame p99 under 50 ms; output stops within 200 ms |
| N4 idle cost | Tauri | `claude` idle 5 min, `idle-cost.sh 300`, against the app with no session | Mac16,1 (Apple M4), macOS 27.2.1, built-in display at 120 Hz; Ghostty 1.4.0, xterm.js 6.0 | about 102x70 cells (approximate), JetBrains Mono 12px | 2026-12-05 | CPU 0.0% both; footprint 180 MB against 171 MB, +9 MB (RSS +41 MiB). Pass | CPU under 1%, footprint under 150 MB added |
| N4 idle cost | Go | as the Tauri row | Mac16,1 (Apple M4), macOS 27.3, built-in display at 120 Hz; Ghostty 1.4.0 | 720x925 pt window | 2026-12-20 | With `claude` idle and two workspaces open, after the floods: CPU 0.1%, footprint 367 MB, RSS 947 MiB. Tauri 0.0%, 341 MB, 858 MiB. The run with no session was not made, so the added cost is not known | CPU under 1%, footprint under 150 MB added |
| N3 an hour of Claude Code | Tauri | fullscreen mode on and off; notes on flicker, redraws, key, paste and mouse | Mac16,1 (Apple M4), macOS 27.2.1, built-in display at 120 Hz; Ghostty 1.4.0, xterm.js 6.0 | about 102x70 cells (approximate), JetBrains Mono 12px | 2026-12-05 | One hour: no slowness, stutter, flicker or mouse problems noted. Pass | no problems noted |

Notes on the 2026-12-20 runs (Go, with Tauri from `feafe0ad`):

- Plain throughput misses its 1.4 s bar by 19 ms. It is accepted for v1 and left for a later tuning round.
- Tauri's plain flood was also slower than on 2026-12-05 (1.393 s against 1.219 s), so compare figures from the same day.
- Still to measure: idle cost with no session.

Notes on the 2026-12-05 runs (Tauri):

- Every bar is met. Throughput is about 3x Ghostty's plain and 2x coloured, which N2 records but doesn't gate.
- The probe's frame p50 is 17 ms on a 120 Hz display: WebKit runs `requestAnimationFrame` at 60 Hz here. The bar is frame p99, which is 23 ms.
- Pane size is approximate: about 102 columns by 70 rows, read afterwards from a pane resized to match the runs. It is larger than the spike's 1448x480 pane.
