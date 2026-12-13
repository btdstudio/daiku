# Moving to the Go daiku

From `v0.10.0`, daiku is written in Go again, and has its own installer. Workspaces
need no change. This note moves a machine off the Rust CLI in `~/.cargo/bin`.

## 1. Install

macOS and Linux:

```sh
curl --proto '=https' --tlsv1.2 -fsSL https://github.com/btdstudio/daiku/releases/latest/download/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/btdstudio/daiku/releases/latest/download/install.ps1 | iex
```

- `daiku` goes into `~/.local/bin` on macOS and Linux, and `%LOCALAPPDATA%\daiku\bin`
  on Windows. `DAIKU_INSTALL_DIR` picks another absolute folder.
- The installer adds that folder to your `PATH`: a line in your shell's startup file,
  or the user `Path` on Windows. `DAIKU_NO_MODIFY_PATH=1` leaves them alone.
- `DAIKU_VERSION=v0.10.0` installs a given tag instead of the latest.
- `DAIKU_DOWNLOAD_BASE` names a URL or folder that holds the archive and `sha256.sum`,
  for mirrors.
- Both installers check the archive's sha256 first.

## 2. Remove the old binary

The Rust installer put `daiku` in `~/.cargo/bin` (`%USERPROFILE%\.cargo\bin` on
Windows), and that folder is usually first on `PATH`. It shadows the new `daiku` until
you remove it by hand:

```sh
rm ~/.cargo/bin/daiku
command -v daiku                 # ~/.local/bin/daiku
daiku version                    # daiku v0.10.0 or later
```

PowerShell: `Remove-Item $HOME\.cargo\bin\daiku.exe`, then `Get-Command daiku -All`.

Open a new terminal first, so the new `PATH` takes effect. The `~/.cargo/env` line the
Rust installer added to your shell's startup file is harmless. Remove it if you like.

## What no longer exists

The cargo-dist installer is gone, with its names and variables:

- `daiku-cli-installer.sh` and `daiku-cli-installer.ps1`, and the `daiku-cli-<target>`
  archives with their `.sha256` files. Releases from `v0.10.0` have `install.sh`,
  `install.ps1`, `daiku-<os>-<arch>` archives and one `sha256.sum`.
- `DAIKU_CLI_NO_MODIFY_PATH`: use `DAIKU_NO_MODIFY_PATH=1`.
- `DAIKU_CLI_UNMANAGED_INSTALL`: use `DAIKU_INSTALL_DIR` with `DAIKU_NO_MODIFY_PATH=1`.
- `CARGO_HOME`: the installer no longer reads it.

## `go install`

`go install github.com/btdstudio/daiku/cmd/daiku@v0.2.0` still installs the last
release of the first Go CLI. For anything newer, use the installer above.
