# daiku app

> **Work in progress.** Nothing is released: the daiku releases ship only the CLI.
> Build from source only to work on the app.

The daiku app is a desktop window onto a daiku workspace. It reads the same folders
the CLI does, through `daiku-core`, and shows what the CLI's `--json` shows. See
[docs/app/design.md](../../docs/app/design.md) for what the app is meant to become.

The app is a Tauri 2 shell around a Vite, React and TypeScript frontend. Its Rust
crate, `src-tauri/`, is its own Cargo workspace, so the root `cargo` commands, CI and
releases don't build it.

## Prerequisites

- macOS 13.3 or later. Only macOS is supported for now.
- Command Line Tools (`xcode-select --install`). Xcode itself isn't needed.
- node 26 and npm 11, as `.nvmrc` says. Vite needs node 20.19 or 22.12 at least; an
  older node fails at `npm run dev` with an error about `styleText`. With nvm, run
  `nvm use` here (or `nvm install` first).
- Rust, at the version the repo's `rust-toolchain.toml` pins. `rustup` installs it.

## Build and run

From this folder:

```sh
npm ci
npm run tauri dev                          # run with hot reload
npm run tauri build -- --bundles app       # build an unsigned daiku.app
```

The `.app` lands in `src-tauri/target/release/bundle/macos/daiku.app`.

Other scripts: `npm run gen:types` writes `src/generated/` from
`docs/json-schema/`, `npm run lint`, `npm test` and `npm run build`. In `src-tauri/`,
use the usual `cargo fmt --check`, `cargo clippy --all-targets -- -D warnings` and
`cargo test`.

## First launch

The app isn't signed. The first time you open it, macOS blocks it. Open System
Settings, go to Privacy & Security, and choose Open Anyway next to daiku. Then click
"Open workspace…" and pick a workspace folder.

## macOS floor

`bundle.macOS.minimumSystemVersion` in `src-tauri/tauri.conf.json` is `13.3`. Tailwind
v4 needs Safari 16.4 or later ([Tailwind's compatibility notes](https://tailwindcss.com/docs/compatibility)).
[Tauri's webview versions page](https://v2.tauri.app/reference/webview-versions/) lists
macOS 13.3 with WebKit 615.1.26.11.22, which is Safari 16.4. So 13.3 meets the floor
and stays. Checked on 2026-11-23.

## App icon

- `app-icon.svg` is the source of truth: the btdstudio simple mark on the macOS icon
  grid, made from the btdstudio logo kit. The kit isn't needed to regenerate.
- Edit the SVG, then run these from this folder (macOS only, ADR-0010):

```sh
sips -s format png app-icon.svg --out app-icon.png
npm run tauri icon
rm -rf src-tauri/icons/android src-tauri/icons/ios
```

- Commit `app-icon.png` and `src-tauri/icons/`. The `rm` drops the Android and iOS
  icons, which the app doesn't use.
- `npm run tauri dev` bakes the icon into the binary when it compiles, but Cargo
  doesn't rebuild when only the icons change. Run
  `cargo clean -p daiku-desktop` in `src-tauri/` first, or dev keeps the old icon.

## Measurements

Targets come from the architecture: a cold start of 2 s and a watcher delay of 1 s.
A median worse than twice its target is called out here.

| What | Method | Machine | Date | Result | Target |
|---|---|---|---|---|---|
| Cold start (median of 5) | Release `.app` built with `--features measure`; time from just before launching the binary to the app printing `ready <ms> raf` once the first `status` data is rendered in a painted frame, with the workspace named by `DAIKU_APP_MEASURE_ROOT`. Runs: 551, 344, 333, 334, 349 ms | macOS 27.2.1, Apple M4 | 2026-11-28 | 344 ms | 2 s |
| Watcher delay (median of 10) | `src-tauri/examples/watch_probe.rs` (`notify`, recursive) on a copy of the workspace; `daiku gate` and `daiku reopen` alternate, 2 s apart; time from just before the command runs to the probe's `event` line. Runs: 25, 19, 17, 18, 20, 20, 20, 20, 17, 17 ms | macOS 27.2.1, Apple M4 | 2026-11-28 | 19 ms | 1 s |
| `.app` size | `du -sk` of `daiku.app`: default build 15828 KB, measure build 15824 KB | macOS 27.2.1, Apple M4 | 2026-11-28 | 15.5 MB | none |

Neither median is over twice its target. The watcher delay is timed from just before
`daiku gate` runs. This is the raw watcher; the production watcher (S-0019) adds its own
debounce on top. The bundle includes every subset of the Inter and JetBrains Mono fonts.

To measure again: `npm run measure -- <path to a daiku workspace>`. It reads that
workspace and changes only a copy of it.

- Each cold-start run is capped at 10 s.
- A run fails with a message if no frame paints (display asleep or locked): `ready <ms> timer`, or no `ready`.
- `scripts/cold-start.test.sh` checks the script's failure paths. The App workflow runs it.

The production watcher's figure (S-0019 AC1: `daiku gate` to the visible update,
target 1 s) is **unverified** as of 2026-11-24: it needs a release `.app` with a
window open and a person watching the view change, which a terminal-only
environment (macOS 27.2.1, Apple M4) cannot do. The method for that run: build with
`npm run tauri build -- --bundles app`, open a workspace at a plan phase awaiting
approval, run `daiku gate <phase> await-approval`, and time from the command's exit
to the status bar and the views showing the new gate state; 10 runs, median. Until
then the raw-watcher row above stays the recorded baseline, and it bounds the event
side: the 150 ms debounce, the IPC round trip and the refetch are what remain.
