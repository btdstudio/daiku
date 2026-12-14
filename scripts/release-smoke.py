#!/usr/bin/env python3
"""Smoke-test a release archive: check its checksum, unpack it, run `daiku version`,
`daiku-tui --version` and `daiku init`.

    release-smoke.py <folder holding the archive and sha256.sum> <tag> <os-arch>

For example `release-smoke.py dl v0.10.0 linux-amd64`. The os-arch is darwin-arm64,
darwin-amd64, linux-amd64 or windows-amd64. The release smoke workflow runs it on each
target's runner; the dry-run workflow runs it on a goreleaser snapshot. It uses only the
standard library, so it runs the same on Linux, macOS and Windows.
"""
import hashlib
import os
import pathlib
import re
import subprocess
import sys
import tarfile
import tempfile
import zipfile

# What `daiku init` must write into an empty folder (spec AC10).
INIT_FILES = [
    "AGENTS.md",
    "CLAUDE.md",
    "STATE.json",
    "REPOS.json",
    "sync.md",
    ".daiku/settings.json",
    ".daiku/manifest.json",
]


# Variables that can carry a credential. The binary under test hasn't passed yet, so it
# doesn't inherit them (the workflow gives only its download step a token; this is the
# second layer).
CREDENTIAL_NAMES = re.compile(
    r"^(GH_|GITHUB_|ACTIONS_|RUNNER_)|TOKEN|SECRET|PASSWORD|CREDENTIAL|API_?KEY", re.I
)


def clean_env(environ):
    """`environ` without any variable that looks like a credential."""
    return {k: v for k, v in environ.items() if not CREDENTIAL_NAMES.search(k)}


def fail(message):
    print(f"FAIL: {message}")
    sys.exit(1)


def main():
    if len(sys.argv) != 4:
        print(__doc__)
        sys.exit(2)
    folder, tag, target = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
    windows = target.startswith("windows")
    name = f"daiku-{target}.{'zip' if windows else 'tar.gz'}"
    archive = folder / name
    if not archive.is_file():
        fail(f"{archive} isn't there")

    # sha256.sum holds one `<sha256>  <archive name>` line per archive.
    sums = folder / "sha256.sum"
    if not sums.is_file():
        fail(f"{sums} isn't there")
    wants = []
    for line in sums.read_text().splitlines():
        digest, _, listed = line.partition("  ")
        if listed == name:
            wants.append(digest.lower())
    if len(wants) != 1:
        fail(f"{sums.name} has {len(wants)} lines for {name}, want 1")
    got = hashlib.new("sha256", archive.read_bytes()).hexdigest()
    if got != wants[0]:
        fail(f"{name} hashes to {got}, {sums.name} says {wants[0]}")
    print(f"ok   checksum of {name}")

    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        if windows:
            with zipfile.ZipFile(archive) as z:
                z.extractall(tmp)
        else:
            with tarfile.open(archive, "r:gz") as t:
                if hasattr(tarfile, "data_filter"):
                    # The safe filter; Python 3.14 applies it by default, and older
                    # versions warn without it.
                    t.extractall(tmp, filter="data")
                else:
                    t.extractall(tmp)
        # The archive's files sit at its top level.
        exe = "daiku.exe" if windows else "daiku"
        binary = tmp / exe
        if not binary.is_file():
            fail(f"the archive holds no {exe} at its top level")
        binary.chmod(0o755)
        print(f"ok   unpacked {binary.name}")

        env = clean_env(os.environ)
        env.update(
            {
                "GIT_AUTHOR_NAME": "smoke",
                "GIT_AUTHOR_EMAIL": "smoke@example.com",
                "GIT_COMMITTER_NAME": "smoke",
                "GIT_COMMITTER_EMAIL": "smoke@example.com",
            }
        )
        version = subprocess.run(
            [str(binary), "version"], capture_output=True, text=True, env=env
        )
        if version.returncode != 0 or version.stdout.strip() != f"daiku {tag}":
            fail(
                f"`daiku version` printed {version.stdout.strip()!r} "
                f"(exit {version.returncode}), want 'daiku {tag}'"
            )
        print(f"ok   daiku version is daiku {tag}")

        tui_exe = "daiku-tui.exe" if windows else "daiku-tui"
        tui = tmp / tui_exe
        if not tui.is_file():
            fail(f"the archive holds no {tui_exe} at its top level")
        tui.chmod(0o755)
        tui_version = subprocess.run(
            [str(tui), "--version"], capture_output=True, text=True, env=env
        )
        if tui_version.returncode != 0 or tui_version.stdout.strip() != tag:
            fail(
                f"`daiku-tui --version` printed {tui_version.stdout.strip()!r} "
                f"(exit {tui_version.returncode}), want {tag!r}"
            )
        print(f"ok   daiku-tui --version is {tag}")

        workspace = tmp / "workspace"
        workspace.mkdir()
        init = subprocess.run(
            [str(binary), "init"], cwd=workspace, capture_output=True, text=True, env=env
        )
        if init.returncode != 0:
            fail(f"`daiku init` exited {init.returncode}: {init.stderr.strip()}")
        missing = [f for f in INIT_FILES if not (workspace / f).is_file()]
        if missing:
            fail(f"`daiku init` wrote no {', '.join(missing)}")
        print(f"ok   daiku init wrote {len(INIT_FILES)} files")
    print(f"PASS {target} {tag}")


if __name__ == "__main__":
    main()
